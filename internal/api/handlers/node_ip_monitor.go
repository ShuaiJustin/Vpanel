package handlers

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"v/internal/database/repository"
	"v/internal/ip"
	"v/internal/logger"
	"v/internal/monitor"
	"v/internal/node"
)

// NodeIPMonitorHandler exposes per-node inbound IP connection and conntrack traffic monitoring.
type NodeIPMonitorHandler struct {
	nodeRepo      repository.NodeRepository
	userRepo      repository.UserRepository
	deployService *node.RemoteDeployService
	geoService    *ip.GeolocationService
	auditService  monitor.AuditService
	logger        logger.Logger
}

// NewNodeIPMonitorHandler creates a new NodeIPMonitorHandler.
func NewNodeIPMonitorHandler(
	nodeRepo repository.NodeRepository,
	deployService *node.RemoteDeployService,
	geoService *ip.GeolocationService,
	log logger.Logger,
) *NodeIPMonitorHandler {
	return &NodeIPMonitorHandler{
		nodeRepo:      nodeRepo,
		deployService: deployService,
		geoService:    geoService,
		logger:        log,
	}
}

// WithUserRepository wires user lookup so app/domain requests display panel usernames.
func (h *NodeIPMonitorHandler) WithUserRepository(userRepo repository.UserRepository) *NodeIPMonitorHandler {
	h.userRepo = userRepo
	return h
}

// WithAuditService wires audit logging for install/uninstall actions.
func (h *NodeIPMonitorHandler) WithAuditService(auditSvc monitor.AuditService) *NodeIPMonitorHandler {
	h.auditService = auditSvc
	return h
}

// GetStatus returns ipmon collector health and available daily/monthly periods.
// GET /api/admin/nodes/:id/ip-monitor/status
func (h *NodeIPMonitorHandler) GetStatus(c *gin.Context) {
	nodeData, cfg, ok := h.resolveNodeAndSSH(c)
	if !ok {
		return
	}
	status, err := h.deployService.GetIPMonitorStatus(c.Request.Context(), cfg)
	if err != nil {
		h.logger.Warn("Get node IP monitor status failed", logger.F("node_id", nodeData.ID), logger.Err(err))
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"node_id": nodeData.ID,
		"status":  status,
	})
}

// GetLive returns currently established inbound TCP connections grouped by remote IP.
// GET /api/admin/nodes/:id/ip-monitor/live?limit=50
func (h *NodeIPMonitorHandler) GetLive(c *gin.Context) {
	nodeData, cfg, ok := h.resolveNodeAndSSH(c)
	if !ok {
		return
	}
	limit := parsePositiveIntQuery(c, "limit", 50, 200)
	report, err := h.deployService.GetIPMonitorLive(c.Request.Context(), cfg, limit)
	if err != nil {
		h.logger.Warn("Get node live IP connections failed", logger.F("node_id", nodeData.ID), logger.Err(err))
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	h.enrichLiveGeo(c.Request.Context(), report)
	c.JSON(http.StatusOK, gin.H{
		"node_id": nodeData.ID,
		"report":  report,
	})
}

// GetDay returns per-IP traffic totals for a YYYY-MM-DD date.
// GET /api/admin/nodes/:id/ip-monitor/day?date=YYYY-MM-DD&limit=50
func (h *NodeIPMonitorHandler) GetDay(c *gin.Context) {
	nodeData, cfg, ok := h.resolveNodeAndSSH(c)
	if !ok {
		return
	}
	day := strings.TrimSpace(c.Query("date"))
	limit := parsePositiveIntQuery(c, "limit", 50, 200)
	report, err := h.deployService.GetIPMonitorDay(c.Request.Context(), cfg, day, limit)
	if err != nil {
		h.logger.Warn("Get node daily IP traffic failed", logger.F("node_id", nodeData.ID), logger.F("day", day), logger.Err(err))
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	h.enrichTrafficGeo(c.Request.Context(), report)
	c.JSON(http.StatusOK, gin.H{
		"node_id": nodeData.ID,
		"report":  report,
	})
}

// GetMonth returns aggregated per-IP traffic totals for a YYYY-MM month.
// GET /api/admin/nodes/:id/ip-monitor/month?month=YYYY-MM&limit=50
func (h *NodeIPMonitorHandler) GetMonth(c *gin.Context) {
	nodeData, cfg, ok := h.resolveNodeAndSSH(c)
	if !ok {
		return
	}
	month := strings.TrimSpace(c.Query("month"))
	limit := parsePositiveIntQuery(c, "limit", 50, 200)
	report, err := h.deployService.GetIPMonitorMonth(c.Request.Context(), cfg, month, limit)
	if err != nil {
		h.logger.Warn("Get node monthly IP traffic failed", logger.F("node_id", nodeData.ID), logger.F("month", month), logger.Err(err))
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	h.enrichTrafficGeo(c.Request.Context(), report)
	c.JSON(http.StatusOK, gin.H{
		"node_id": nodeData.ID,
		"report":  report,
	})
}

// GetIPHistory returns daily traffic history for a single remote IP on the node.
// GET /api/admin/nodes/:id/ip-monitor/ip?ip=<addr>
func (h *NodeIPMonitorHandler) GetIPHistory(c *gin.Context) {
	nodeData, cfg, ok := h.resolveNodeAndSSH(c)
	if !ok {
		return
	}
	targetIP := strings.TrimSpace(c.Query("ip"))
	if targetIP == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请提供要查询的 IP 地址"})
		return
	}
	report, err := h.deployService.GetIPMonitorIPHistory(c.Request.Context(), cfg, targetIP)
	if err != nil {
		h.logger.Warn("Get node single IP history failed", logger.F("node_id", nodeData.ID), logger.F("ip", targetIP), logger.Err(err))
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	if h.geoService != nil {
		geoCtx, cancel := context.WithTimeout(c.Request.Context(), 3*time.Second)
		if info, geoErr := h.geoService.LookupFast(geoCtx, report.IP); geoErr == nil && info != nil {
			report.Location = formatGeoLocation(info)
			report.ISP = strings.TrimSpace(info.ISP)
		}
		cancel()
	}
	c.JSON(http.StatusOK, gin.H{
		"node_id": nodeData.ID,
		"report":  report,
	})
}

// GetApps returns application and destination-domain request breakdown from the node's Xray access log.
// GET /api/admin/nodes/:id/ip-monitor/apps?window=60&ip=&user_id=&limit=50
func (h *NodeIPMonitorHandler) GetApps(c *gin.Context) {
	nodeData, cfg, ok := h.resolveNodeAndSSH(c)
	if !ok {
		return
	}
	windowMinutes := 60
	if rawWin := strings.TrimSpace(c.Query("window")); rawWin != "" {
		if parsed, err := strconv.Atoi(rawWin); err == nil && parsed >= 0 && parsed <= 10080 {
			windowMinutes = parsed
		}
	}
	filterIP := strings.TrimSpace(c.Query("ip"))
	var filterUserID int64
	if rawUID := strings.TrimSpace(c.Query("user_id")); rawUID != "" {
		if parsed, err := strconv.ParseInt(rawUID, 10, 64); err == nil && parsed > 0 {
			filterUserID = parsed
		}
	}
	limit := parsePositiveIntQuery(c, "limit", 100, 200)

	report, err := h.deployService.GetIPMonitorApps(c.Request.Context(), cfg, windowMinutes, filterIP, filterUserID, limit)
	if err != nil {
		h.logger.Warn("Get node app/domain requests failed", logger.F("node_id", nodeData.ID), logger.Err(err))
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	h.enrichAppsUsers(c.Request.Context(), report)
	c.JSON(http.StatusOK, gin.H{
		"node_id": nodeData.ID,
		"report":  report,
	})
}

func (h *NodeIPMonitorHandler) enrichAppsUsers(ctx context.Context, report *node.IPMonitorAppsReport) {
	if h.userRepo == nil || report == nil {
		return
	}
	nameCache := make(map[int64]string)
	resolve := func(uid int64) string {
		if uid <= 0 {
			return ""
		}
		if name, ok := nameCache[uid]; ok {
			return name
		}
		u, err := h.userRepo.GetByID(ctx, uid)
		if err == nil && u != nil && strings.TrimSpace(u.Username) != "" {
			nameCache[uid] = strings.TrimSpace(u.Username)
		} else {
			nameCache[uid] = fmt.Sprintf("用户#%d", uid)
		}
		return nameCache[uid]
	}

	for i := range report.Users {
		report.Users[i].Username = resolve(report.Users[i].UserID)
	}
	for i := range report.Apps {
		if len(report.Apps[i].UserIDs) == 0 {
			continue
		}
		names := make([]string, 0, len(report.Apps[i].UserIDs))
		for _, uid := range report.Apps[i].UserIDs {
			names = append(names, resolve(uid))
		}
		report.Apps[i].Usernames = names
	}
	for i := range report.Domains {
		if len(report.Domains[i].UserIDs) == 0 {
			continue
		}
		names := make([]string, 0, len(report.Domains[i].UserIDs))
		for _, uid := range report.Domains[i].UserIDs {
			names = append(names, resolve(uid))
		}
		report.Domains[i].Usernames = names
	}
}

// Install deploys vpanel-ipmon.sh and enables ipmon.service on the target node.
// POST /api/admin/nodes/:id/ip-monitor/install
func (h *NodeIPMonitorHandler) Install(c *gin.Context) {
	nodeData, cfg, ok := h.resolveNodeAndSSH(c)
	if !ok {
		return
	}
	status, logs, err := h.deployService.InstallIPMonitor(c.Request.Context(), cfg)
	if err != nil {
		h.logger.Warn("Install node IP monitor failed", logger.F("node_id", nodeData.ID), logger.Err(err))
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error(), "logs": logs})
		return
	}
	emitAudit(c, h.auditService, monitor.AuditEntry{
		Action:       "node_ip_monitor_install",
		ResourceType: "node",
		ResourceID:   strconv.FormatInt(nodeData.ID, 10),
		Details:      map[string]interface{}{"ssh_host": cfg.Host},
	})
	c.JSON(http.StatusOK, gin.H{
		"message": "节点 IP 流量采集服务已安装并启动",
		"status":  status,
		"logs":    logs,
	})
}

// Uninstall stops and removes ipmon.service on the target node (keeps historical data).
// POST /api/admin/nodes/:id/ip-monitor/uninstall
func (h *NodeIPMonitorHandler) Uninstall(c *gin.Context) {
	nodeData, cfg, ok := h.resolveNodeAndSSH(c)
	if !ok {
		return
	}
	status, logs, err := h.deployService.UninstallIPMonitor(c.Request.Context(), cfg)
	if err != nil {
		h.logger.Warn("Uninstall node IP monitor failed", logger.F("node_id", nodeData.ID), logger.Err(err))
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error(), "logs": logs})
		return
	}
	emitAudit(c, h.auditService, monitor.AuditEntry{
		Action:       "node_ip_monitor_uninstall",
		ResourceType: "node",
		ResourceID:   strconv.FormatInt(nodeData.ID, 10),
		Details:      map[string]interface{}{"ssh_host": cfg.Host},
	})
	c.JSON(http.StatusOK, gin.H{
		"message": "节点 IP 流量采集服务已卸载（历史数据已保留）",
		"status":  status,
		"logs":    logs,
	})
}

func (h *NodeIPMonitorHandler) resolveNodeAndSSH(c *gin.Context) (*repository.Node, *node.DeployConfig, bool) {
	if h.deployService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "SSH deploy service unavailable"})
		return nil, nil, false
	}
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid node ID"})
		return nil, nil, false
	}
	nodeData, err := h.nodeRepo.GetByID(c.Request.Context(), id)
	if err != nil || nodeData == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Node not found"})
		return nil, nil, false
	}
	cfg, err := buildNodeDeployConfig(nodeData, nil)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("该节点尚未配置可用 SSH 凭据：%s", err.Error())})
		return nil, nil, false
	}
	return nodeData, cfg, true
}

func (h *NodeIPMonitorHandler) enrichLiveGeo(ctx context.Context, report *node.IPMonitorLiveReport) {
	if h.geoService == nil || report == nil || len(report.Rows) == 0 {
		return
	}
	ips := make([]string, 0, len(report.Rows))
	for _, r := range report.Rows {
		ips = append(ips, r.IP)
	}
	geoCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	results, err := h.geoService.LookupBatch(geoCtx, ips)
	if err != nil || len(results) == 0 {
		return
	}
	for i := range report.Rows {
		if info := results[report.Rows[i].IP]; info != nil {
			report.Rows[i].Location = formatGeoLocation(info)
			report.Rows[i].ISP = strings.TrimSpace(info.ISP)
		}
	}
}

func (h *NodeIPMonitorHandler) enrichTrafficGeo(ctx context.Context, report *node.IPMonitorTrafficReport) {
	if h.geoService == nil || report == nil || len(report.Rows) == 0 {
		return
	}
	ips := make([]string, 0, len(report.Rows))
	for _, r := range report.Rows {
		ips = append(ips, r.IP)
	}
	geoCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	results, err := h.geoService.LookupBatch(geoCtx, ips)
	if err != nil || len(results) == 0 {
		return
	}
	for i := range report.Rows {
		if info := results[report.Rows[i].IP]; info != nil {
			report.Rows[i].Location = formatGeoLocation(info)
			report.Rows[i].ISP = strings.TrimSpace(info.ISP)
		}
	}
}

func formatGeoLocation(info *ip.GeoInfo) string {
	if info == nil {
		return ""
	}
	var parts []string
	seen := make(map[string]struct{}, 3)
	for _, raw := range []string{info.Country, info.Region, info.City} {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		parts = append(parts, s)
	}
	return strings.Join(parts, " ")
}

func parsePositiveIntQuery(c *gin.Context, key string, def, max int) int {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return def
	}
	val, err := strconv.Atoi(raw)
	if err != nil || val <= 0 {
		return def
	}
	if val > max {
		return max
	}
	return val
}
