package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"v/internal/logger"
	"v/internal/monitor"
	"v/internal/node"
	"v/internal/settings"
	"v/pkg/errors"
)

type nodeDNSProvider struct {
	client          *http.Client
	baseURL         string
	token           string
	zoneID          string
	writes          chan struct{}
	settingsService *settings.Service
}

func (h *NodeHandler) WithCloudflareNodeDNS() *NodeHandler {
	token := strings.TrimSpace(os.Getenv("CF_Token"))
	zoneID := strings.TrimSpace(os.Getenv("CF_Zone_ID"))
	if h.nodeDNS == nil {
		if token != "" && zoneID != "" {
			h.nodeDNS = &nodeDNSProvider{
				client: h.httpClient, baseURL: "https://api.cloudflare.com/client/v4",
				token: token, zoneID: zoneID, writes: make(chan struct{}, 1),
			}
		}
	} else if token != "" && zoneID != "" {
		h.nodeDNS.token = token
		h.nodeDNS.zoneID = zoneID
	}
	return h
}

// WithCloudflareSettingsService enables live reading of Cloudflare DNS credentials
// from system settings (with automatic fallback to CF_Token / CF_Zone_ID env vars).
func (h *NodeHandler) WithCloudflareSettingsService(svc *settings.Service) *NodeHandler {
	if svc == nil {
		return h
	}
	if h.nodeDNS == nil {
		h.nodeDNS = &nodeDNSProvider{
			client:          h.httpClient,
			baseURL:         "https://api.cloudflare.com/client/v4",
			writes:          make(chan struct{}, 1),
			settingsService: svc,
		}
	} else {
		h.nodeDNS.settingsService = svc
	}
	return h
}

func (p *nodeDNSProvider) resolveCredentials(ctx context.Context) (token, zoneID string) {
	if p == nil {
		return "", ""
	}
	if p.settingsService != nil {
		if sys, err := p.settingsService.GetSystemSettings(ctx); err == nil && sys != nil {
			token = strings.TrimSpace(sys.CloudflareAPIToken)
			zoneID = strings.TrimSpace(sys.CloudflareZoneID)
		}
	}
	envToken, envZoneID, _ := settings.BootCloudflareEnv()
	if token == "" {
		token = strings.TrimSpace(p.token)
	}
	if token == "" {
		token = envToken
	}
	if zoneID == "" {
		zoneID = strings.TrimSpace(p.zoneID)
	}
	if zoneID == "" {
		zoneID = envZoneID
	}
	return token, zoneID
}

type nodeDNSRecord struct {
	ID      string `json:"id,omitempty"`
	Type    string `json:"type"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Proxied bool   `json:"proxied"`
	TTL     int    `json:"ttl,omitempty"`
	Comment string `json:"comment,omitempty"`
}

func (p *nodeDNSProvider) request(ctx context.Context, method, path string, record *nodeDNSRecord, result any) error {
	token, zoneID := p.resolveCredentials(ctx)
	if token == "" || zoneID == "" {
		return errors.NewBadRequestError("面板尚未配置 Cloudflare 自动 DNS（请在 系统设置 → Cloudflare 中配置 API Token 与 Zone ID）")
	}
	var body []byte
	if record != nil {
		body, _ = json.Marshal(record)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.baseURL+"/zones/"+url.PathEscape(zoneID)+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if record != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := p.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var envelope struct {
		Success bool            `json:"success"`
		Result  json.RawMessage `json:"result"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(nil, resp.Body, 1<<20)).Decode(&envelope); err != nil {
		return fmt.Errorf("invalid Cloudflare response (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode >= 300 || !envelope.Success {
		return fmt.Errorf("Cloudflare DNS API request failed (HTTP %d)", resp.StatusCode)
	}
	if result != nil {
		if err := json.Unmarshal(envelope.Result, result); err != nil {
			return fmt.Errorf("invalid Cloudflare result (HTTP %d)", resp.StatusCode)
		}
	}
	return nil
}

func (p *nodeDNSProvider) ensure(ctx context.Context, n *node.Node, primaryIP netip.Addr, secondaryIPs ...netip.Addr) (string, error) {
	var zone struct {
		Name string `json:"name"`
	}
	if err := p.request(ctx, http.MethodGet, "", nil, &zone); err != nil {
		return "", err
	}
	if !node.ValidateDomain(zone.Name) || zone.Name == "localhost" {
		return "", fmt.Errorf("Cloudflare DNS zone name is invalid")
	}
	name := fmt.Sprintf("node-%d.%s", n.ID, strings.ToLower(zone.Name))
	if n.AccessDomain != "" && !n.AccessDNSManaged && n.AccessDomain != name {
		return "", errors.NewConflictError("DNS record", "name", n.AccessDomain)
	}
	comment := fmt.Sprintf("V Panel node %d (%s)", n.ID, n.CreatedAt.UTC().Format(time.RFC3339Nano))

	desiredByType := make(map[string]struct {
		record nodeDNSRecord
		ip     netip.Addr
	}, 2)
	addDesired := func(addr netip.Addr) {
		if !addr.IsValid() {
			return
		}
		recType := "A"
		if addr.Is6() {
			recType = "AAAA"
		}
		if _, exists := desiredByType[recType]; exists {
			return
		}
		desiredByType[recType] = struct {
			record nodeDNSRecord
			ip     netip.Addr
		}{
			record: nodeDNSRecord{
				Type: recType, Name: name, Content: addr.String(), TTL: 1,
				Comment: comment,
			},
			ip: addr,
		}
	}
	addDesired(primaryIP)
	for _, sec := range secondaryIPs {
		addDesired(sec)
	}

	var existing []nodeDNSRecord
	path := "/dns_records?name=" + url.QueryEscape(name)
	if err := p.request(ctx, http.MethodGet, path, nil, &existing); err != nil {
		return "", err
	}

	existingByType := make(map[string]nodeDNSRecord, len(existing))
	for _, rec := range existing {
		if rec.ID == "" || rec.Comment != comment || rec.Proxied ||
			!strings.EqualFold(rec.Name, name) || (rec.Type != "A" && rec.Type != "AAAA") {
			return "", errors.NewConflictError("DNS record", "name", name)
		}
		if _, dup := existingByType[rec.Type]; dup {
			return "", errors.NewConflictError("DNS record", "name", name)
		}
		existingByType[rec.Type] = rec
	}

	// Single-record family switch (e.g. A -> AAAA) reuses existing record via PUT for compatibility.
	if len(desiredByType) == 1 && len(existing) == 1 {
		for _, want := range desiredByType {
			if existing[0].matches(want.record, want.ip) {
				return name, nil
			}
			writePath := "/dns_records/" + url.PathEscape(existing[0].ID)
			if err := p.request(ctx, http.MethodPut, writePath, &want.record, nil); err != nil {
				if lookupErr := p.request(ctx, http.MethodGet, path, nil, &existing); lookupErr == nil &&
					len(existing) == 1 && existing[0].Comment == comment && existing[0].matches(want.record, want.ip) {
					return name, nil
				}
				return "", err
			}
			return name, nil
		}
	}

	for _, recType := range []string{"A", "AAAA"} {
		want, needed := desiredByType[recType]
		cur, exists := existingByType[recType]
		if !needed {
			if exists {
				if err := p.request(ctx, http.MethodDelete, "/dns_records/"+url.PathEscape(cur.ID), nil, nil); err != nil {
					return "", err
				}
			}
			continue
		}
		if exists && cur.matches(want.record, want.ip) {
			continue
		}
		method, writePath := http.MethodPost, "/dns_records"
		if exists {
			method, writePath = http.MethodPut, "/dns_records/"+url.PathEscape(cur.ID)
		}
		if err := p.request(ctx, method, writePath, &want.record, nil); err != nil {
			if lookupErr := p.request(ctx, http.MethodGet, path, nil, &existing); lookupErr == nil {
				matched := false
				for _, rec := range existing {
					if rec.Comment == comment && rec.matches(want.record, want.ip) {
						matched = true
						break
					}
				}
				if matched {
					continue
				}
			}
			return "", err
		}
	}
	return name, nil
}

func (r nodeDNSRecord) matches(expected nodeDNSRecord, ip netip.Addr) bool {
	current, err := netip.ParseAddr(r.Content)
	return err == nil && current.Unmap() == ip && r.Type == expected.Type &&
		strings.EqualFold(r.Name, expected.Name) && !r.Proxied
}

var nonPublicNodeDNSNetworks = [...]netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("3fff::/20"),
}

func nodePublicIP(address string) (netip.Addr, bool) {
	ip, err := netip.ParseAddr(address)
	ip = ip.Unmap()
	if err != nil || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" {
		return ip, false
	}
	for _, prefix := range nonPublicNodeDNSNetworks {
		if prefix.Contains(ip) {
			return ip, false
		}
	}
	return ip, true
}

func (h *NodeHandler) provisionNodeDNS(ctx context.Context, n *node.Node) (string, error) {
	if n.AccessDomain != "" && !n.AccessDNSManaged {
		return n.AccessDomain, nil
	}
	if h.nodeDNS == nil {
		return "", errors.NewBadRequestError("面板尚未配置自动 DNS")
	}
	if tok, zid := h.nodeDNS.resolveCredentials(ctx); tok == "" || zid == "" {
		return "", errors.NewBadRequestError("面板尚未配置 Cloudflare 自动 DNS（请在 系统设置 → Cloudflare 中配置 API Token 与 Zone ID）")
	}
	ip, ok := nodePublicIP(n.Address)
	if !ok {
		return "", errors.NewBadRequestError("请先保存节点的公网 IPv4 或 IPv6 地址")
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	// One panel process serializes provider changes and rechecks the address
	// after taking the slot. Database updates still compare the saved address.
	if h.nodeDNS.writes != nil {
		select {
		case h.nodeDNS.writes <- struct{}{}:
			defer func() { <-h.nodeDNS.writes }()
		case <-ctx.Done():
			return "", ctx.Err()
		}
	}
	saved, err := h.nodeService.GetByID(ctx, n.ID)
	if err != nil {
		return "", err
	}
	if saved.Address != n.Address || saved.AccessDomain != n.AccessDomain || saved.AccessDNSManaged != n.AccessDNSManaged {
		return "", errors.NewConflictError("node", "id", n.ID)
	}
	var secondaryIPs []netip.Addr
	if ip.Is4() && strings.TrimSpace(saved.IPv6Address) != "" {
		if ipv6, ok := nodePublicIP(saved.IPv6Address); ok && ipv6.Is6() {
			secondaryIPs = append(secondaryIPs, ipv6)
		}
	}
	domain, err := h.nodeDNS.ensure(ctx, saved, ip, secondaryIPs...)
	if err != nil {
		return "", err
	}
	if err := h.nodeService.SetGeneratedAccessDomain(ctx, saved, domain); err != nil {
		return "", err
	}
	return domain, nil
}

// SyncNodeAccessDomain refreshes managed Cloudflare DNS records (including dual-stack AAAA)
// for a node, e.g. after an agent auto-reports its global IPv6 address.
func (h *NodeHandler) SyncNodeAccessDomain(ctx context.Context, nodeID int64) {
	if h == nil || h.nodeDNS == nil || h.nodeService == nil || nodeID <= 0 {
		return
	}
	n, err := h.nodeService.GetByID(ctx, nodeID)
	if err != nil || n == nil || !n.AccessDNSManaged {
		return
	}
	if _, err := h.provisionNodeDNS(ctx, n); err != nil {
		h.logger.Warn("Failed to sync dual-stack node access DNS after IPv6 update",
			logger.F("node_id", nodeID),
			logger.Err(err))
	}
}

func (h *NodeHandler) CreateAccessDomain(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "节点 ID 无效"})
		return
	}
	n, err := h.nodeService.GetByID(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "未找到节点"})
		return
	}
	domain, err := h.provisionNodeDNS(c.Request.Context(), n)
	if err != nil {
		h.logger.Warn("Failed to configure node access DNS", logger.F("node_id", id), logger.Err(err))
		status, message := http.StatusBadGateway, "DNS 创建失败，请检查 Cloudflare 配置后重试"
		if errors.IsConflict(err) {
			status, message = http.StatusConflict, "已有同名 DNS 记录或节点配置已变化，请刷新后检查"
		} else if appErr, ok := err.(*errors.AppError); ok && appErr.Code == errors.ErrCodeBadRequest {
			status, message = http.StatusBadRequest, appErr.Message
		}
		c.JSON(status, gin.H{"error": message})
		return
	}
	if n.AccessDomain == "" || n.AccessDNSManaged {
		emitAudit(c, h.auditService, monitor.AuditEntry{Action: monitor.ActionNodeUpdate, ResourceType: monitor.ResourceNode, ResourceID: strconv.FormatInt(id, 10), Details: map[string]any{"access_domain": domain}})
	}
	c.JSON(http.StatusOK, gin.H{"access_domain": domain, "access_dns_managed": n.AccessDomain == "" || n.AccessDNSManaged})
}

// resolveNodeListIPs resolves each hostname once, with a shared deadline for the page.
func resolveNodeListIPs(ctx context.Context, nodes []*NodeResponse) {
	byHost := make(map[string][]*NodeResponse)
	for _, n := range nodes {
		if ip, err := netip.ParseAddr(n.Address); err == nil {
			n.ResolvedIPs = []string{ip.Unmap().String()}
		} else {
			byHost[n.Address] = append(byHost[n.Address], n)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()

	jobs := make(chan string, len(byHost))
	for host := range byHost {
		jobs <- host
	}
	close(jobs)

	var workers sync.WaitGroup
	for range min(8, len(byHost)) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for host := range jobs {
				if ctx.Err() != nil {
					return
				}
				ips := resolveNodeIPs(ctx, host)
				for _, n := range byHost[host] {
					n.ResolvedIPs = ips
				}
			}
		}()
	}
	workers.Wait()
}

func resolveNodeIPs(ctx context.Context, address string) []string {
	if ip, err := netip.ParseAddr(address); err == nil {
		return []string{ip.Unmap().String()}
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", address)
	if err != nil {
		return nil
	}
	seen := make(map[string]struct{}, len(ips))
	out := make([]string, 0, len(ips))
	for _, ip := range ips {
		value := ip.Unmap().String()
		if _, exists := seen[value]; !exists {
			seen[value] = struct{}{}
			out = append(out, value)
		}
	}
	return out
}
