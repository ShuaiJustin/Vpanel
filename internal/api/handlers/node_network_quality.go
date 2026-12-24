package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"v/internal/database/repository"
	"v/internal/logger"
	"v/internal/node"
)

// NodeNetworkQualityHandler exposes read-only network diagnostics. It never
// changes node status or proxy configuration.
type NodeNetworkQualityHandler struct {
	nodeRepo        repository.NodeRepository
	measurementRepo repository.NodeNetworkMeasurementRepository
	deployService   *node.RemoteDeployService
	httpClient      *http.Client
	logger          logger.Logger
}

func NewNodeNetworkQualityHandler(nodeRepo repository.NodeRepository, measurementRepo repository.NodeNetworkMeasurementRepository, deployService *node.RemoteDeployService, log logger.Logger) *NodeNetworkQualityHandler {
	return &NodeNetworkQualityHandler{
		nodeRepo: nodeRepo, measurementRepo: measurementRepo, deployService: deployService,
		httpClient: &http.Client{Timeout: 15 * time.Second}, logger: log,
	}
}

type networkQualityResponse struct {
	ID               int64   `json:"id,omitempty"`
	NodeID           int64   `json:"node_id"`
	Status           string  `json:"status"`
	Source           string  `json:"source"`
	CheckedAt        string  `json:"checked_at"`
	IPv4LossPercent  float64 `json:"ipv4_loss_percent"`
	IPv6LossPercent  float64 `json:"ipv6_loss_percent"`
	IPv4LatencyMs    float64 `json:"ipv4_latency_ms"`
	IPv6LatencyMs    float64 `json:"ipv6_latency_ms"`
	MTUv4            int     `json:"mtu_v4"`
	MTUv6            int     `json:"mtu_v6"`
	SingleStreamMbps float64 `json:"single_stream_mbps"`
	MultiStreamMbps  float64 `json:"multi_stream_mbps"`
	BGPPath          string  `json:"bgp_path,omitempty"`
	AtlasSummary     string  `json:"atlas_summary,omitempty"`
	Message          string  `json:"message"`
}

func toNetworkQualityResponse(row *repository.NodeNetworkMeasurement) *networkQualityResponse {
	if row == nil {
		return nil
	}
	return &networkQualityResponse{
		ID: row.ID, NodeID: row.NodeID, Status: row.Status, Source: row.Source,
		CheckedAt: row.CheckedAt.Format(time.RFC3339), IPv4LossPercent: row.IPv4LossPercent,
		IPv6LossPercent: row.IPv6LossPercent, IPv4LatencyMs: row.IPv4LatencyMs,
		IPv6LatencyMs: row.IPv6LatencyMs, MTUv4: row.MTUv4, MTUv6: row.MTUv6,
		SingleStreamMbps: row.SingleStreamMbps, MultiStreamMbps: row.MultiStreamMbps,
		BGPPath: row.BGPPath, AtlasSummary: row.AtlasSummary, Message: row.Message,
	}
}

func (h *NodeNetworkQualityHandler) getNode(c *gin.Context) (*repository.Node, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid node ID"})
		return nil, false
	}
	row, err := h.nodeRepo.GetByID(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Node not found"})
		return nil, false
	}
	return row, true
}

func (h *NodeNetworkQualityHandler) Latest(c *gin.Context) {
	row, ok := h.getNode(c)
	if !ok {
		return
	}
	latest, err := h.measurementRepo.GetLatestByNodeID(c.Request.Context(), row.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if latest == nil {
		c.JSON(http.StatusOK, gin.H{"node_id": row.ID, "measurement": nil})
		return
	}
	c.JSON(http.StatusOK, gin.H{"node_id": row.ID, "measurement": toNetworkQualityResponse(latest)})
}

func (h *NodeNetworkQualityHandler) History(c *gin.Context) {
	row, ok := h.getNode(c)
	if !ok {
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "24"))
	if limit < 1 {
		limit = 24
	}
	if limit > 200 {
		limit = 200
	}
	rows, err := h.measurementRepo.ListByNodeID(c.Request.Context(), row.ID, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	out := make([]*networkQualityResponse, 0, len(rows))
	for _, item := range rows {
		out = append(out, toNetworkQualityResponse(item))
	}
	c.JSON(http.StatusOK, gin.H{"node_id": row.ID, "measurements": out})
}

type networkQualityRunRequest struct {
	SSH                *nodeNetworkOptimizationSSHInput `json:"ssh"`
	AtlasMeasurementID int64                            `json:"atlas_measurement_id"`
}

func (h *NodeNetworkQualityHandler) Run(c *gin.Context) {
	if h.deployService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "SSH deploy service unavailable"})
		return
	}
	row, ok := h.getNode(c)
	if !ok {
		return
	}
	var req networkQualityRunRequest
	if c.Request.ContentLength > 0 && c.ShouldBindJSON(&req) != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}
	cfg, err := buildNodeDeployConfig(row, req.SSH)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	result, runErr := h.deployService.CollectNetworkQuality(c.Request.Context(), cfg)
	if result == nil {
		result = &node.NetworkQualityResult{Status: "failed", Source: "ssh", CheckedAt: time.Now().UTC(), Message: "no result"}
	}
	bgp, bgpErr := h.fetchBGPPath(c.Request.Context(), row.Address)
	atlas, atlasErr := "", error(nil)
	if req.AtlasMeasurementID > 0 {
		atlas, atlasErr = h.fetchAtlasSummary(c.Request.Context(), req.AtlasMeasurementID)
	}
	message := result.Message
	if bgpErr != nil {
		message = strings.TrimSpace(strings.Join([]string{message, "BGP 查询失败: " + bgpErr.Error()}, " "))
	}
	if atlasErr != nil {
		message = strings.TrimSpace(strings.Join([]string{message, "RIPE Atlas 查询失败: " + atlasErr.Error()}, " "))
	}
	rowData := &repository.NodeNetworkMeasurement{NodeID: row.ID, Status: result.Status, Source: "ssh", CheckedAt: result.CheckedAt,
		IPv4LossPercent: result.IPv4LossPercent, IPv6LossPercent: result.IPv6LossPercent, IPv4LatencyMs: result.IPv4LatencyMs,
		IPv6LatencyMs: result.IPv6LatencyMs, MTUv4: result.MTUv4, MTUv6: result.MTUv6, SingleStreamMbps: result.SingleStreamMbps,
		MultiStreamMbps: result.MultiStreamMbps, BGPPath: bgp, AtlasSummary: atlas, Message: message}
	if bgp != "" {
		rowData.Source = "ssh,ripestat"
	}
	if atlas != "" {
		rowData.Source += ",ripe_atlas"
	}
	if err := h.measurementRepo.Create(c.Request.Context(), rowData); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	response := toNetworkQualityResponse(rowData)
	response.ID = rowData.ID
	if runErr != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": runErr.Error(), "measurement": response, "logs": result.Logs})
		return
	}
	c.JSON(http.StatusOK, gin.H{"measurement": response, "logs": result.Logs})
}

func (h *NodeNetworkQualityHandler) fetchBGPPath(ctx context.Context, target string) (string, error) {
	endpoint := "https://stat.ripe.net/data/looking-glass/data.json?resource=" + url.QueryEscape(strings.TrimSpace(target)) + "&look_back_limit=86400"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Data any `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", err
	}
	bytes, err := json.Marshal(payload.Data)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func (h *NodeNetworkQualityHandler) fetchAtlasSummary(ctx context.Context, measurementID int64) (string, error) {
	endpoint := fmt.Sprintf("https://atlas.ripe.net/api/v2/measurements/%d/latest/?versions=1", measurementID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return "", err
	}
	resp, err := h.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var rawPayload json.RawMessage
	if err := json.NewDecoder(resp.Body).Decode(&rawPayload); err != nil {
		return "", err
	}
	// The RIPE Atlas endpoint returns an array for the current API. Older
	// deployments/proxies may wrap the same probe results in an object keyed by
	// probe ID, so accept both shapes.
	var values []atlasProbeResult
	if err := json.Unmarshal(rawPayload, &values); err != nil {
		var wrapped map[string]json.RawMessage
		if wrapErr := json.Unmarshal(rawPayload, &wrapped); wrapErr != nil {
			return "", err
		}
		for _, raw := range wrapped {
			var item atlasProbeResult
			if json.Unmarshal(raw, &item) == nil {
				values = append(values, item)
			}
		}
	}
	total, success := 0, 0
	var rtt []float64
	for _, item := range values {
		total++
		if len(item.Result) > 0 {
			success++
			rtt = append(rtt, item.Result[0].Rtt)
		}
	}
	summary := map[string]any{"measurement_id": measurementID, "probes": total, "successful": success, "latencies_ms": rtt}
	bytes, err := json.Marshal(summary)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

type atlasProbeResult struct {
	Result []struct {
		Rtt float64 `json:"rtt"`
	} `json:"result"`
}
