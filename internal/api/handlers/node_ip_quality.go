package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"v/internal/database/repository"
	"v/internal/logger"
	"v/internal/monitor"
	"v/internal/node"
)

type ipQualityJobState struct {
	Status     string     `json:"status"` // idle, running, completed, failed
	Mode       string     `json:"mode,omitempty"`
	StartedAt  *time.Time `json:"started_at,omitempty"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	Error      string     `json:"error,omitempty"`
}

// NodeIPQualityHandler manages asynchronous xykt/IPQuality checks over SSH.
type NodeIPQualityHandler struct {
	nodeRepo      repository.NodeRepository
	deployService *node.RemoteDeployService
	auditService  monitor.AuditService
	logger        logger.Logger

	mu   sync.Mutex
	jobs map[int64]*ipQualityJobState
}

// NewNodeIPQualityHandler creates a new NodeIPQualityHandler.
func NewNodeIPQualityHandler(
	nodeRepo repository.NodeRepository,
	deployService *node.RemoteDeployService,
	log logger.Logger,
) *NodeIPQualityHandler {
	return &NodeIPQualityHandler{
		nodeRepo:      nodeRepo,
		deployService: deployService,
		logger:        log,
		jobs:          make(map[int64]*ipQualityJobState),
	}
}

// WithAuditService wires the audit emitter for node IP quality checks.
func (h *NodeIPQualityHandler) WithAuditService(auditSvc monitor.AuditService) *NodeIPQualityHandler {
	h.auditService = auditSvc
	return h
}

type nodeIPQualityRunRequest struct {
	Mode string                           `json:"mode"`
	SSH  *nodeNetworkOptimizationSSHInput `json:"ssh"`
}

// Get returns the node's latest persisted IP quality report and live job status.
// GET /api/admin/nodes/:id/ip-quality
func (h *NodeIPQualityHandler) Get(c *gin.Context) {
	nodeData, err := h.getRepositoryNode(c)
	if err != nil {
		return
	}

	var report *node.IPQualityReport
	if nodeData.IPQualityReport != "" {
		var parsed node.IPQualityReport
		if unmarshalErr := json.Unmarshal([]byte(nodeData.IPQualityReport), &parsed); unmarshalErr == nil {
			report = &parsed
		}
	}

	job := h.getJobSnapshot(nodeData.ID)
	status := "idle"
	if job != nil && job.Status != "" {
		status = job.Status
	} else if report != nil {
		status = "completed"
	}

	defaultHost, defaultPort, defaultUser := defaultNodeSSH(nodeData)
	resp := gin.H{
		"node_id":    nodeData.ID,
		"status":     status,
		"report":     report,
		"checked_at": nodeData.IPQualityCheckedAt,
		"ssh_defaults": gin.H{
			"host":                  defaultHost,
			"port":                  defaultPort,
			"username":              defaultUser,
			"has_saved_password":    strings.TrimSpace(nodeData.SSHPassword) != "",
			"has_saved_private_key": strings.TrimSpace(nodeData.SSHKeyPath) != "",
		},
	}
	if job != nil {
		resp["mode"] = job.Mode
		resp["started_at"] = job.StartedAt
		resp["finished_at"] = job.FinishedAt
		resp["error"] = job.Error
	}

	c.JSON(http.StatusOK, resp)
}

// Run starts an asynchronous xykt/IPQuality check on the target node via SSH.
// POST /api/admin/nodes/:id/ip-quality/run
func (h *NodeIPQualityHandler) Run(c *gin.Context) {
	if h.deployService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "SSH deploy service unavailable"})
		return
	}

	nodeData, err := h.getRepositoryNode(c)
	if err != nil {
		return
	}

	var req nodeIPQualityRunRequest
	if err := bindOptionalJSON(c, &req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request body"})
		return
	}

	deployConfig, err := buildNodeDeployConfig(nodeData, req.SSH)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	mode := node.NormalizeIPQualityMode(req.Mode)
	now := time.Now()

	h.mu.Lock()
	if existing, ok := h.jobs[nodeData.ID]; ok && existing.Status == "running" {
		h.mu.Unlock()
		c.JSON(http.StatusConflict, gin.H{
			"error":      "该节点正在执行 IP 质量体检，请稍候完成后再试",
			"status":     "running",
			"mode":       existing.Mode,
			"started_at": existing.StartedAt,
		})
		return
	}
	h.jobs[nodeData.ID] = &ipQualityJobState{
		Status:    "running",
		Mode:      mode,
		StartedAt: &now,
	}
	h.mu.Unlock()

	emitAudit(c, h.auditService, monitor.AuditEntry{
		Action:       "node_ip_quality_run",
		ResourceType: "node",
		ResourceID:   strconv.FormatInt(nodeData.ID, 10),
		Details:      map[string]interface{}{"mode": mode, "ssh_host": deployConfig.Host, "ssh_port": deployConfig.Port},
	})

	go h.executeIPQualityCheck(nodeData.ID, deployConfig, mode)

	c.JSON(http.StatusAccepted, gin.H{
		"status":     "running",
		"mode":       mode,
		"started_at": now,
		"message":    "IP 质量体检已开始，通常需要 30–90 秒，请稍候",
	})
}

func (h *NodeIPQualityHandler) executeIPQualityCheck(nodeID int64, cfg *node.DeployConfig, mode string) {
	defer func() {
		if r := recover(); r != nil {
			h.logger.Error("IP quality check panicked", logger.F("node_id", nodeID), logger.F("panic", fmt.Sprint(r)))
			h.finishJob(nodeID, "failed", "体检任务异常中断，请查看面板日志")
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Second)
	defer cancel()

	report, err := h.deployService.RunIPQualityCheck(ctx, cfg, mode)
	if err != nil {
		h.logger.Warn("Node IP quality check failed",
			logger.F("node_id", nodeID),
			logger.F("mode", mode),
			logger.F("ssh_host", cfg.Host),
			logger.Err(err))
		h.finishJob(nodeID, "failed", err.Error())
		return
	}

	encoded, err := json.Marshal(report)
	if err != nil {
		h.logger.Error("Failed to marshal IP quality report", logger.F("node_id", nodeID), logger.Err(err))
		h.finishJob(nodeID, "failed", "序列化体检报告失败")
		return
	}

	if updater, ok := h.nodeRepo.(interface {
		UpdateIPQualityReport(ctx context.Context, id int64, reportJSON string, checkedAt time.Time) error
	}); ok {
		if err := updater.UpdateIPQualityReport(ctx, nodeID, string(encoded), report.CheckedAt); err != nil {
			h.logger.Error("Failed to persist IP quality report", logger.F("node_id", nodeID), logger.Err(err))
			h.finishJob(nodeID, "failed", "保存体检报告失败")
			return
		}
	}

	h.finishJob(nodeID, "completed", "")
}

func (h *NodeIPQualityHandler) finishJob(nodeID int64, status, errMsg string) {
	now := time.Now()
	h.mu.Lock()
	defer h.mu.Unlock()
	job, ok := h.jobs[nodeID]
	if !ok {
		job = &ipQualityJobState{}
		h.jobs[nodeID] = job
	}
	job.Status = status
	job.FinishedAt = &now
	job.Error = errMsg
}

func (h *NodeIPQualityHandler) getJobSnapshot(nodeID int64) *ipQualityJobState {
	h.mu.Lock()
	defer h.mu.Unlock()
	job, ok := h.jobs[nodeID]
	if !ok || job == nil {
		return nil
	}
	copied := *job
	return &copied
}

func (h *NodeIPQualityHandler) getRepositoryNode(c *gin.Context) (*repository.Node, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid node ID"})
		return nil, fmt.Errorf("invalid node id")
	}
	nodeData, err := h.nodeRepo.GetByID(c.Request.Context(), id)
	if err != nil || nodeData == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Node not found"})
		return nil, fmt.Errorf("node not found")
	}
	return nodeData, nil
}
