// Package repository provides data access implementations.
package repository

import (
	"context"
	"net"
	"sort"
	"strings"
	"time"

	"gorm.io/gorm"

	"v/pkg/errors"
)

// Node represents a remote Xray node server in the database.
type Node struct {
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`
	ID                int64          `gorm:"primaryKey;autoIncrement"`
	Name              string         `gorm:"size:128;not null"`
	Address           string         `gorm:"size:256;not null"` // IP or domain
	IPv6Address       string         `gorm:"size:128"`          // Optional dual-stack IPv6 address (auto-detected or manual)
	Port              int            `gorm:"default:18443"`     // Agent port
	AccessDomain      string         `gorm:"size:253"`
	AccessDNSManaged  bool
	PanelURL          string     `gorm:"size:256"` // Panel server URL
	Token             string     `gorm:"size:64;uniqueIndex"`
	Status            string     `gorm:"size:32;default:offline;index"` // online, offline, unhealthy
	Tags              string     `gorm:"type:text"`                     // JSON array
	Region            string     `gorm:"size:64;index"`
	Weight            int        `gorm:"default:1"`
	MaxUsers          int        `gorm:"default:0"` // 0 = unlimited
	CurrentUsers      int        `gorm:"default:0"`
	Latency           int        `gorm:"default:0"` // milliseconds
	LastSeenAt        *time.Time `gorm:""`
	SyncStatus        string     `gorm:"size:32;default:pending"` // synced, pending, failed
	SyncedAt          *time.Time `gorm:""`
	ConfigVersion     string     `gorm:"size:64"`                    // hash of the config the agent last confirmed applying
	InstallStatus     string     `gorm:"size:32;default:idle;index"` // idle, queued, running, success, failed
	InstallMessage    string     `gorm:"size:255"`
	InstallSteps      string     `gorm:"type:text"`
	InstallLogs       string     `gorm:"type:text"`
	InstallStartedAt  *time.Time `gorm:""`
	InstallFinishedAt *time.Time `gorm:""`
	InstallUpdatedAt  *time.Time `gorm:""`
	IPWhitelist       string     `gorm:"type:text"` // JSON array of allowed IPs

	// 流量统计
	TrafficUp      int64      `gorm:"default:0"` // 上传流量 (bytes)
	TrafficDown    int64      `gorm:"default:0"` // 下载流量 (bytes)
	TrafficTotal   int64      `gorm:"default:0"` // 总流量 (bytes)
	TrafficLimit   int64      `gorm:"default:0"` // 流量限制 (bytes), 0 = 无限制
	TrafficResetAt *time.Time `gorm:""`          // 流量重置时间

	// 负载信息
	CPUUsage    float64 `gorm:"default:0"` // CPU 使用率 (0-100)
	MemoryUsage float64 `gorm:"default:0"` // 内存使用率 (0-100)
	DiskUsage   float64 `gorm:"default:0"` // 磁盘使用率 (0-100)
	NetSpeed    int64   `gorm:"default:0"` // 当前网速 (bytes/s)

	// 速率限制
	SpeedLimit int64 `gorm:"default:0"` // 速率限制 (bytes/s), 0 = 无限制

	// 协议支持
	Protocols string `gorm:"type:text"` // JSON array: ["vless", "vmess", "trojan", "shadowsocks"]

	// TLS 配置
	TLSEnabled  bool   `gorm:"default:false"`
	TLSDomain   string `gorm:"size:256"`
	TLSCertPath string `gorm:"size:512"`
	TLSKeyPath  string `gorm:"size:512"`

	// 节点分组
	GroupID *int64 `gorm:"index"` // 节点组 ID

	// 排序和优先级
	Priority int `gorm:"default:0"` // 优先级，数字越大优先级越高
	Sort     int `gorm:"default:0"` // 排序序号

	// 告警配置
	AlertTrafficThreshold float64 `gorm:"default:80"` // 流量告警阈值 (%)
	AlertCPUThreshold     float64 `gorm:"default:80"` // CPU 告警阈值 (%)
	AlertMemoryThreshold  float64 `gorm:"default:80"` // 内存告警阈值 (%)

	// 备注和描述
	Description string `gorm:"type:text"` // 节点描述
	Remarks     string `gorm:"type:text"` // 管理员备注

	// 网络优化配置
	NetworkOptimizationSettings string `gorm:"type:text"` // JSON encoded per-node optimization settings

	// IP 质量体检报告
	IPQualityReport    string     `gorm:"type:text"` // JSON encoded latest IPQuality report
	IPQualityCheckedAt *time.Time `gorm:""`          // Latest IPQuality check timestamp

	// Xray 状态
	XrayRunning bool   `gorm:"default:false"` // Xray 是否运行
	XrayVersion string `gorm:"size:64"`       // Xray 版本

	// 证书关联
	CertificateID *int64 `gorm:"index"` // 关联的证书 ID

	// SSH 配置（用于证书部署和远程管理）
	SSHHost     string `gorm:"size:256"`             // SSH 主机地址（默认使用 Address）
	SSHPort     int    `gorm:"default:22"`           // SSH 端口
	SSHUser     string `gorm:"size:64;default:root"` // SSH 用户名
	SSHPassword string `gorm:"size:256"`             // SSH 密码（加密存储）
	SSHKeyPath  string `gorm:"size:512"`             // SSH 私钥路径

	CreatedAt time.Time `gorm:"autoCreateTime"`
	UpdatedAt time.Time `gorm:"autoUpdateTime"`

	// Many-to-many relationship with NodeGroup through node_group_members
	Groups []*NodeGroup `gorm:"many2many:node_group_members;foreignKey:ID;joinForeignKey:NodeID;References:ID;joinReferences:GroupID"`
}

// TableName returns the table name for Node.
func (Node) TableName() string {
	return "nodes"
}

// NodeStatus constants
const (
	NodeStatusOnline    = "online"
	NodeStatusOffline   = "offline"
	NodeStatusUnhealthy = "unhealthy"
)

// NodeSyncStatus constants
const (
	NodeSyncStatusSynced  = "synced"
	NodeSyncStatusPending = "pending"
	NodeSyncStatusFailed  = "failed"
)

// NodeInstallStatus constants
const (
	NodeInstallStatusIdle    = "idle"
	NodeInstallStatusQueued  = "queued"
	NodeInstallStatusRunning = "running"
	NodeInstallStatusSuccess = "success"
	NodeInstallStatusFailed  = "failed"
)

// NodeFilter defines filter options for listing nodes.
type NodeFilter struct {
	Status  string
	Region  string
	Search  string
	Tags    []string
	GroupID *int64
	Limit   int
	Offset  int
}

// NodeRepository defines the interface for node data access.
type NodeRepository interface {
	// CRUD operations
	Create(ctx context.Context, node *Node) error
	GetByID(ctx context.Context, id int64) (*Node, error)
	GetByIDs(ctx context.Context, ids []int64) ([]*Node, error)
	Update(ctx context.Context, node *Node) error
	UpdateSettings(ctx context.Context, node *Node, previous *Node, addressChanged, domainChanged, trafficResetChanged bool) error
	SetGeneratedAccessDomain(ctx context.Context, id int64, address, previousDomain, domain string, previousManaged bool) error
	UpdateSSHConfig(ctx context.Context, id int64, fields map[string]any, previousKeyPath *string) error
	Delete(ctx context.Context, id int64) error
	List(ctx context.Context, filter *NodeFilter) ([]*Node, error)
	ListRegions(ctx context.Context) ([]string, error)
	Count(ctx context.Context, filter *NodeFilter) (int64, error)

	// Token operations
	GetByToken(ctx context.Context, token string) (*Node, error)
	UpdateToken(ctx context.Context, id int64, token string) error

	// Status operations
	UpdateStatus(ctx context.Context, id int64, status string) error
	UpdateLastSeen(ctx context.Context, id int64, lastSeen time.Time) error
	UpdateMetrics(ctx context.Context, id int64, latency int, currentUsers int) error
	UpdateLoadMetrics(ctx context.Context, id int64, cpuUsage, memoryUsage, diskUsage float64) error
	UpdateXrayStatus(ctx context.Context, id int64, xrayRunning bool, xrayVersion string) error
	UpdateInstallStatus(ctx context.Context, id int64, status, message, steps, logs string, startedAt, finishedAt, updatedAt *time.Time) error

	// Sync operations
	UpdateSyncStatus(ctx context.Context, id int64, status string, syncedAt *time.Time) error
	MarkConfigApplied(ctx context.Context, id int64, version string, appliedAt time.Time) error
	GetPendingSync(ctx context.Context) ([]*Node, error)

	// Query operations
	GetByStatus(ctx context.Context, status string) ([]*Node, error)
	GetByRegion(ctx context.Context, region string) ([]*Node, error)
	GetHealthy(ctx context.Context) ([]*Node, error)
	GetOnline(ctx context.Context) ([]*Node, error)
	GetAvailable(ctx context.Context) ([]*Node, error) // online and not at capacity

	// Duplicate checking
	CountByName(ctx context.Context, name string, excludeID int64) (int64, error)
	CountByAddressPort(ctx context.Context, address string, port int, excludeID int64) (int64, error)

	// Statistics
	CountByStatus(ctx context.Context) (map[string]int64, error)
	GetTotalUsers(ctx context.Context) (int64, error)

	// Transaction operations
	Transaction(ctx context.Context, fn func(txCtx context.Context) error) error
	DeleteInTx(ctx context.Context, id int64) error
	GetAvailableInTx(ctx context.Context) ([]*Node, error)

	// Batch update for heartbeat (atomic)
	UpdateHeartbeatBatch(ctx context.Context, id int64, status string, lastSeen time.Time, latency int, currentUsers int, cpuUsage, memoryUsage, diskUsage float64, xrayRunning bool, xrayVersion string) error
}

// nodeRepository implements NodeRepository.
type nodeRepository struct {
	db *gorm.DB
}

// NewNodeRepository creates a new node repository.
func NewNodeRepository(db *gorm.DB) NodeRepository {
	return &nodeRepository{db: db}
}

// Create creates a new node.
func (r *nodeRepository) Create(ctx context.Context, node *Node) error {
	result := r.db.WithContext(ctx).Create(node)
	if result.Error != nil {
		return errors.NewDatabaseError("failed to create node", result.Error)
	}
	return nil
}

// GetByID retrieves a node by ID.
func (r *nodeRepository) GetByID(ctx context.Context, id int64) (*Node, error) {
	var node Node
	result := r.db.WithContext(ctx).Preload("Groups").First(&node, id)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return nil, errors.NewNotFoundError("node", id)
		}
		return nil, errors.NewDatabaseError("failed to get node", result.Error)
	}
	return &node, nil
}

// GetByIDs retrieves multiple nodes by their IDs in a single query (batch operation).
func (r *nodeRepository) GetByIDs(ctx context.Context, ids []int64) ([]*Node, error) {
	if len(ids) == 0 {
		return []*Node{}, nil
	}

	var nodes []*Node
	result := r.db.WithContext(ctx).Preload("Groups").Where("id IN ?", ids).Find(&nodes)
	if result.Error != nil {
		return nil, errors.NewDatabaseError("failed to get nodes by IDs", result.Error)
	}
	return nodes, nil
}

// Update saves ordinary node fields without rewriting its connection settings.
func (r *nodeRepository) Update(ctx context.Context, node *Node) error {
	return r.update(ctx, node, nil, false, false, false)
}

// UpdateSettings compares connection settings and the traffic cycle before replacing them.
func (r *nodeRepository) UpdateSettings(ctx context.Context, node *Node, previous *Node, addressChanged, domainChanged, trafficResetChanged bool) error {
	return r.update(ctx, node, previous, addressChanged, domainChanged, trafficResetChanged)
}

func (r *nodeRepository) update(ctx context.Context, node *Node, previous *Node, addressChanged, domainChanged, trafficResetChanged bool) error {
	omitted := []string{
		"Token", "Status", "SSHHost", "SSHPort", "SSHUser", "SSHPassword", "SSHKeyPath",
		"CurrentUsers", "Latency", "LastSeenAt", "CPUUsage", "MemoryUsage", "DiskUsage", "NetSpeed", "XrayRunning", "XrayVersion",
		"SyncStatus", "SyncedAt", "ConfigVersion",
		"InstallStatus", "InstallMessage", "InstallSteps", "InstallLogs", "InstallStartedAt", "InstallFinishedAt", "InstallUpdatedAt",
		"TrafficUp", "TrafficDown", "TrafficTotal",
	}
	if !addressChanged {
		omitted = append(omitted, "Address")
	}
	if !domainChanged {
		omitted = append(omitted, "AccessDomain", "AccessDNSManaged")
	}
	if !trafficResetChanged {
		omitted = append(omitted, "TrafficResetAt")
	}
	query := r.db.WithContext(ctx).Model(node).Where("id = ?", node.ID)
	if previous != nil {
		query = query.Where("address = ? AND COALESCE(access_domain, '') = ? AND COALESCE(access_dns_managed, false) = ?",
			previous.Address, previous.AccessDomain, previous.AccessDNSManaged)
		if trafficResetChanged {
			if previous.TrafficResetAt == nil {
				query = query.Where("traffic_reset_at IS NULL")
			} else {
				query = query.Where("traffic_reset_at = ?", *previous.TrafficResetAt)
			}
		}
	}
	result := query.Select("*").Omit(omitted...).Updates(node)
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update node", result.Error)
	}
	if result.RowsAffected == 0 {
		if previous != nil {
			return errors.NewConflictError("node", "id", node.ID)
		}
		return errors.NewNotFoundError("node", node.ID)
	}
	return nil
}

// UpdateIPv6Address updates only the node's dual-stack IPv6 address column.
func (r *nodeRepository) UpdateIPv6Address(ctx context.Context, id int64, ipv6 string) error {
	result := r.db.WithContext(ctx).Model(&Node{}).
		Where("id = ?", id).
		Update("ipv6_address", strings.TrimSpace(ipv6))
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update node ipv6 address", result.Error)
	}
	return nil
}

// UpdateIPQualityReport updates only the node's cached IP quality report and check timestamp.
func (r *nodeRepository) UpdateIPQualityReport(ctx context.Context, id int64, reportJSON string, checkedAt time.Time) error {
	result := r.db.WithContext(ctx).Model(&Node{}).
		Where("id = ?", id).
		Updates(map[string]any{
			"ip_quality_report":     reportJSON,
			"ip_quality_checked_at": checkedAt,
		})
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update node ip quality report", result.Error)
	}
	return nil
}

// SetGeneratedAccessDomain applies a generated domain only to the configuration used to create it.
func (r *nodeRepository) SetGeneratedAccessDomain(ctx context.Context, id int64, address, previousDomain, domain string, previousManaged bool) error {
	result := r.db.WithContext(ctx).Model(&Node{}).
		Where("id = ? AND address = ? AND COALESCE(access_domain, '') = ? AND COALESCE(access_dns_managed, false) = ?",
			id, address, previousDomain, previousManaged).
		Updates(map[string]any{"access_domain": domain, "access_dns_managed": true})
	if result.Error != nil {
		return errors.NewDatabaseError("failed to store generated node access domain", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.NewConflictError("node", "id", id)
	}
	return nil
}

// UpdateSSHConfig updates only the supplied SSH fields. A key replacement must
// still see the path it read before installing the new key file.
func (r *nodeRepository) UpdateSSHConfig(ctx context.Context, id int64, fields map[string]any, previousKeyPath *string) error {
	query := r.db.WithContext(ctx).Model(&Node{}).Where("id = ?", id)
	if previousKeyPath != nil {
		query = query.Where("COALESCE(ssh_key_path, '') = ?", *previousKeyPath)
	}
	result := query.Updates(fields)
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update node SSH config", result.Error)
	}
	if result.RowsAffected == 0 {
		if previousKeyPath != nil {
			return &errors.AppError{Code: errors.ErrCodeConflict, Message: "node SSH key was changed concurrently"}
		}
		return errors.NewNotFoundError("node", id)
	}
	return nil
}

// Keep historical operations linked without leaving a usable agent identity.
func (n *Node) BeforeDelete(tx *gorm.DB) error {
	if n.ID == 0 {
		return nil
	}
	if tx.Migrator().HasTable("node_group_members") {
		if err := tx.Exec("DELETE FROM node_group_members WHERE node_id = ?", n.ID).Error; err != nil {
			return err
		}
	}
	return tx.Model(&Node{}).Where("id = ?", n.ID).UpdateColumns(map[string]any{
		"status": "archived", "sync_status": "archived", "token": nil, "ssh_password": "", "ssh_key_path": "",
		"access_dns_managed": false, "xray_running": false,
	}).Error
}

// Delete archives a node by ID.
func (r *nodeRepository) Delete(ctx context.Context, id int64) error {
	result := r.db.WithContext(ctx).Delete(&Node{ID: id})
	if result.Error != nil {
		return errors.NewDatabaseError("failed to delete node", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.NewNotFoundError("node", id)
	}
	return nil
}

// List retrieves nodes with filtering and pagination.
func (r *nodeRepository) List(ctx context.Context, filter *NodeFilter) ([]*Node, error) {
	var nodes []*Node
	query := r.db.WithContext(ctx).Model(&Node{}).Preload("Groups")

	if filter != nil {
		if filter.Status != "" {
			query = query.Where("status = ?", filter.Status)
		}
		if filter.Region != "" {
			query = query.Where("region = ?", filter.Region)
		}
		if filter.Search != "" {
			like := "%" + strings.ToLower(strings.TrimSpace(filter.Search)) + "%"
			query = query.Where("LOWER(name) LIKE ? OR LOWER(address) LIKE ? OR LOWER(region) LIKE ? OR LOWER(access_domain) LIKE ?", like, like, like, like)
		}
		if filter.GroupID != nil {
			query = query.Joins("JOIN node_group_members ON node_group_members.node_id = nodes.id").
				Where("node_group_members.group_id = ?", *filter.GroupID)
		}
		if filter.Limit > 0 {
			query = query.Limit(filter.Limit)
		}
		if filter.Offset > 0 {
			query = query.Offset(filter.Offset)
		}
	}

	result := query.Order("nodes.id").Find(&nodes)
	if result.Error != nil {
		return nil, errors.NewDatabaseError("failed to list nodes", result.Error)
	}
	return nodes, nil
}

func (r *nodeRepository) ListRegions(ctx context.Context) ([]string, error) {
	regions := []string{}
	err := r.db.WithContext(ctx).Model(&Node{}).Distinct("region").
		Where("region <> ''").Order("region").Pluck("region", &regions).Error
	if err != nil {
		return nil, errors.NewDatabaseError("failed to list node regions", err)
	}
	return regions, nil
}

// Count counts nodes with filtering.
func (r *nodeRepository) Count(ctx context.Context, filter *NodeFilter) (int64, error) {
	var count int64
	query := r.db.WithContext(ctx).Model(&Node{})

	if filter != nil {
		if filter.Status != "" {
			query = query.Where("status = ?", filter.Status)
		}
		if filter.Region != "" {
			query = query.Where("region = ?", filter.Region)
		}
		if filter.Search != "" {
			like := "%" + strings.ToLower(strings.TrimSpace(filter.Search)) + "%"
			query = query.Where("LOWER(name) LIKE ? OR LOWER(address) LIKE ? OR LOWER(region) LIKE ? OR LOWER(access_domain) LIKE ?", like, like, like, like)
		}
		if filter.GroupID != nil {
			query = query.Joins("JOIN node_group_members ON node_group_members.node_id = nodes.id").
				Where("node_group_members.group_id = ?", *filter.GroupID)
		}
	}

	result := query.Count(&count)
	if result.Error != nil {
		return 0, errors.NewDatabaseError("failed to count nodes", result.Error)
	}
	return count, nil
}

// GetByToken retrieves a node by its authentication token.
func (r *nodeRepository) GetByToken(ctx context.Context, token string) (*Node, error) {
	var node Node
	result := r.db.WithContext(ctx).Where("token = ?", token).First(&node)
	if result.Error != nil {
		if result.Error == gorm.ErrRecordNotFound {
			return nil, errors.NewNotFoundError("node", token)
		}
		return nil, errors.NewDatabaseError("failed to get node by token", result.Error)
	}
	return &node, nil
}

// UpdateToken updates a node's authentication token.
func (r *nodeRepository) UpdateToken(ctx context.Context, id int64, token string) error {
	// A revoked token has no value. The unique index allows multiple NULLs.
	var value any
	if token != "" {
		value = token
	}
	result := r.db.WithContext(ctx).Model(&Node{}).Where("id = ?", id).Update("token", value)
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update node token", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.NewNotFoundError("node", id)
	}
	return nil
}

// UpdateStatus updates a node's status.
func (r *nodeRepository) UpdateStatus(ctx context.Context, id int64, status string) error {
	result := r.db.WithContext(ctx).Model(&Node{}).Where("id = ?", id).Update("status", status)
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update node status", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.NewNotFoundError("node", id)
	}
	return nil
}

// UpdateLastSeen updates a node's last seen timestamp.
func (r *nodeRepository) UpdateLastSeen(ctx context.Context, id int64, lastSeen time.Time) error {
	result := r.db.WithContext(ctx).Model(&Node{}).Where("id = ?", id).Update("last_seen_at", lastSeen)
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update node last seen", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.NewNotFoundError("node", id)
	}
	return nil
}

// UpdateMetrics updates a node's metrics (latency and current users).
func (r *nodeRepository) UpdateMetrics(ctx context.Context, id int64, latency int, currentUsers int) error {
	result := r.db.WithContext(ctx).Model(&Node{}).Where("id = ?", id).Updates(map[string]interface{}{
		"latency":       latency,
		"current_users": currentUsers,
	})
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update node metrics", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.NewNotFoundError("node", id)
	}
	return nil
}

// UpdateLoadMetrics updates a node's load metrics (CPU, memory, disk usage).
func (r *nodeRepository) UpdateLoadMetrics(ctx context.Context, id int64, cpuUsage, memoryUsage, diskUsage float64) error {
	result := r.db.WithContext(ctx).Model(&Node{}).Where("id = ?", id).Updates(map[string]interface{}{
		"cpu_usage":    cpuUsage,
		"memory_usage": memoryUsage,
		"disk_usage":   diskUsage,
	})
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update node load metrics", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.NewNotFoundError("node", id)
	}
	return nil
}

// UpdateXrayStatus updates a node's Xray status and version.
func (r *nodeRepository) UpdateXrayStatus(ctx context.Context, id int64, xrayRunning bool, xrayVersion string) error {
	result := r.db.WithContext(ctx).Model(&Node{}).Where("id = ?", id).Updates(map[string]interface{}{
		"xray_running": xrayRunning,
		"xray_version": xrayVersion,
	})
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update node xray status", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.NewNotFoundError("node", id)
	}
	return nil
}

// UpdateInstallStatus updates a node's install status, progress and logs.
func (r *nodeRepository) UpdateInstallStatus(ctx context.Context, id int64, status, message, steps, logs string, startedAt, finishedAt, updatedAt *time.Time) error {
	updates := map[string]interface{}{
		"install_status":      status,
		"install_message":     message,
		"install_steps":       steps,
		"install_logs":        logs,
		"install_started_at":  startedAt,
		"install_finished_at": finishedAt,
		"install_updated_at":  updatedAt,
	}
	result := r.db.WithContext(ctx).Model(&Node{}).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update node install status", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.NewNotFoundError("node", id)
	}
	return nil
}

// UpdateSyncStatus updates a node's sync status.
func (r *nodeRepository) UpdateSyncStatus(ctx context.Context, id int64, status string, syncedAt *time.Time) error {
	updates := map[string]interface{}{
		"sync_status": status,
	}
	if syncedAt != nil {
		updates["synced_at"] = syncedAt
	}
	result := r.db.WithContext(ctx).Model(&Node{}).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update node sync status", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.NewNotFoundError("node", id)
	}
	return nil
}

// MarkConfigApplied records that the agent confirmed applying the config with
// the given version hash and marks the node synced.
func (r *nodeRepository) MarkConfigApplied(ctx context.Context, id int64, version string, appliedAt time.Time) error {
	result := r.db.WithContext(ctx).Model(&Node{}).Where("id = ?", id).Updates(map[string]interface{}{
		"sync_status":    NodeSyncStatusSynced,
		"synced_at":      appliedAt,
		"config_version": version,
	})
	if result.Error != nil {
		return errors.NewDatabaseError("failed to record applied node config", result.Error)
	}
	return nil
}

// GetPendingSync retrieves nodes with pending sync status.
func (r *nodeRepository) GetPendingSync(ctx context.Context) ([]*Node, error) {
	var nodes []*Node
	result := r.db.WithContext(ctx).Where("sync_status = ?", NodeSyncStatusPending).Find(&nodes)
	if result.Error != nil {
		return nil, errors.NewDatabaseError("failed to get pending sync nodes", result.Error)
	}
	return nodes, nil
}

// GetByStatus retrieves nodes by status.
func (r *nodeRepository) GetByStatus(ctx context.Context, status string) ([]*Node, error) {
	var nodes []*Node
	result := r.db.WithContext(ctx).Where("status = ?", status).Find(&nodes)
	if result.Error != nil {
		return nil, errors.NewDatabaseError("failed to get nodes by status", result.Error)
	}
	return nodes, nil
}

// GetByRegion retrieves nodes by region.
func (r *nodeRepository) GetByRegion(ctx context.Context, region string) ([]*Node, error) {
	var nodes []*Node
	result := r.db.WithContext(ctx).Where("region = ?", region).Find(&nodes)
	if result.Error != nil {
		return nil, errors.NewDatabaseError("failed to get nodes by region", result.Error)
	}
	return nodes, nil
}

// GetHealthy retrieves all healthy nodes (online status).
func (r *nodeRepository) GetHealthy(ctx context.Context) ([]*Node, error) {
	var nodes []*Node
	result := r.db.WithContext(ctx).Where("status = ?", NodeStatusOnline).Find(&nodes)
	if result.Error != nil {
		return nil, errors.NewDatabaseError("failed to get healthy nodes", result.Error)
	}
	return nodes, nil
}

// GetOnline retrieves all online nodes.
func (r *nodeRepository) GetOnline(ctx context.Context) ([]*Node, error) {
	var nodes []*Node
	result := r.db.WithContext(ctx).Where("status = ?", NodeStatusOnline).Find(&nodes)
	if result.Error != nil {
		return nil, errors.NewDatabaseError("failed to get online nodes", result.Error)
	}
	return nodes, nil
}

// GetAvailable retrieves nodes that are online, not at capacity, and still accept new assignments.
func (r *nodeRepository) GetAvailable(ctx context.Context) ([]*Node, error) {
	var nodes []*Node
	result := r.db.WithContext(ctx).
		Where("status = ?", NodeStatusOnline).
		Where("max_users = 0 OR current_users < max_users").
		Find(&nodes)
	if result.Error != nil {
		return nil, errors.NewDatabaseError("failed to get available nodes", result.Error)
	}
	return filterNodesAcceptingNewAssignments(nodes), nil
}

// CountByName counts nodes with the given name (case-insensitive), excluding a specific ID.
func (r *nodeRepository) CountByName(ctx context.Context, name string, excludeID int64) (int64, error) {
	var count int64
	query := r.db.WithContext(ctx).Model(&Node{}).Where("LOWER(name) = LOWER(?)", name)
	if excludeID > 0 {
		query = query.Where("id != ?", excludeID)
	}
	err := query.Count(&count).Error
	if err != nil {
		return 0, errors.NewDatabaseError("failed to count nodes by name", err)
	}
	return count, nil
}

// CountByAddressPort counts nodes with the given address and port (case-insensitive), excluding a specific ID.
func (r *nodeRepository) CountByAddressPort(ctx context.Context, address string, port int, excludeID int64) (int64, error) {
	var count int64
	query := r.db.WithContext(ctx).Model(&Node{}).Where("port = ?", port)
	if excludeID > 0 {
		query = query.Where("id != ?", excludeID)
	}
	if ip := net.ParseIP(address); ip != nil {
		// Compare parsed IPs to include legacy expanded and IPv4-mapped literals.
		var addresses []string
		if err := query.Pluck("address", &addresses).Error; err != nil {
			return 0, errors.NewDatabaseError("failed to list nodes by port", err)
		}
		for _, candidate := range addresses {
			if ip.Equal(net.ParseIP(candidate)) {
				count++
			}
		}
		return count, nil
	}
	query = query.Where("LOWER(address) = LOWER(?)", address)
	err := query.Count(&count).Error
	if err != nil {
		return 0, errors.NewDatabaseError("failed to count nodes by address and port", err)
	}
	return count, nil
}

// CountByStatus returns node counts grouped by status.
func (r *nodeRepository) CountByStatus(ctx context.Context) (map[string]int64, error) {
	type statusCount struct {
		Status string
		Count  int64
	}
	var results []statusCount
	err := r.db.WithContext(ctx).Model(&Node{}).
		Select("status, COUNT(*) as count").
		Group("status").
		Scan(&results).Error
	if err != nil {
		return nil, errors.NewDatabaseError("failed to count nodes by status", err)
	}

	counts := make(map[string]int64)
	for _, r := range results {
		counts[r.Status] = r.Count
	}
	return counts, nil
}

// GetTotalUsers returns the total number of users across all nodes.
func (r *nodeRepository) GetTotalUsers(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&Node{}).
		Select("COALESCE(SUM(current_users), 0)").
		Scan(&total).Error
	if err != nil {
		return 0, errors.NewDatabaseError("failed to get total users", err)
	}
	return total, nil
}

// Transaction executes a function within a database transaction.
// If the function returns an error, the transaction is rolled back.
// Otherwise, the transaction is committed.
func (r *nodeRepository) Transaction(ctx context.Context, fn func(txCtx context.Context) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Create a new context with the transaction
		txCtx := context.WithValue(ctx, "tx", tx)
		return fn(txCtx)
	})
}

// DeleteInTx deletes a node within a transaction.
func (r *nodeRepository) DeleteInTx(ctx context.Context, id int64) error {
	db := r.getDB(ctx)
	result := db.Delete(&Node{ID: id})
	if result.Error != nil {
		return errors.NewDatabaseError("failed to delete node in transaction", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.NewNotFoundError("node", id)
	}
	return nil
}

// GetAvailableInTx retrieves nodes that are online, not at capacity, and still accept new assignments within a transaction.
func (r *nodeRepository) GetAvailableInTx(ctx context.Context) ([]*Node, error) {
	db := r.getDB(ctx)
	var nodes []*Node
	result := db.
		Where("status = ?", NodeStatusOnline).
		Where("max_users = 0 OR current_users < max_users").
		Find(&nodes)
	if result.Error != nil {
		return nil, errors.NewDatabaseError("failed to get available nodes in transaction", result.Error)
	}
	return filterNodesAcceptingNewAssignments(nodes), nil
}

func filterNodesAcceptingNewAssignments(nodes []*Node) []*Node {
	filtered := make([]*Node, 0, len(nodes))
	for _, node := range nodes {
		if nodeAcceptsNewAssignments(node) {
			filtered = append(filtered, node)
		}
	}
	sortNodesForNewAssignments(filtered)
	return filtered
}

func sortNodesForNewAssignments(nodes []*Node) {
	sort.SliceStable(nodes, func(i, j int) bool {
		return shouldPreferNodeForNewAssignments(nodes[i], nodes[j])
	})
}

func shouldPreferNodeForNewAssignments(left, right *Node) bool {
	if left == nil {
		return false
	}
	if right == nil {
		return true
	}

	leftTrafficPressure := nodeTrafficAssignmentPressure(left)
	rightTrafficPressure := nodeTrafficAssignmentPressure(right)
	if leftTrafficPressure != rightTrafficPressure {
		return leftTrafficPressure < rightTrafficPressure
	}

	leftCapacityPressure := nodeCapacityAssignmentPressure(left)
	rightCapacityPressure := nodeCapacityAssignmentPressure(right)
	if leftCapacityPressure != rightCapacityPressure {
		return leftCapacityPressure < rightCapacityPressure
	}

	if left.CurrentUsers != right.CurrentUsers {
		return left.CurrentUsers < right.CurrentUsers
	}
	if left.Weight != right.Weight {
		return left.Weight > right.Weight
	}
	return left.ID < right.ID
}

func nodeAcceptsNewAssignments(node *Node) bool {
	if node == nil {
		return false
	}
	if node.Status != NodeStatusOnline {
		return false
	}
	if node.MaxUsers > 0 && node.CurrentUsers >= node.MaxUsers {
		return false
	}
	return !nodeReachedTrafficAssignmentThreshold(node)
}

func nodeReachedTrafficAssignmentThreshold(node *Node) bool {
	if node == nil || node.TrafficLimit <= 0 {
		return false
	}
	threshold := node.AlertTrafficThreshold
	if threshold <= 0 {
		return false
	}
	if threshold > 100 {
		threshold = 100
	}
	return float64(node.TrafficTotal)*100 >= float64(node.TrafficLimit)*threshold
}

func nodeTrafficAssignmentPressure(node *Node) float64 {
	if node == nil {
		return 1e9
	}
	if node.TrafficLimit <= 0 {
		return -1
	}
	threshold := node.AlertTrafficThreshold
	if threshold <= 0 || threshold > 100 {
		threshold = 100
	}
	return (float64(node.TrafficTotal) * 100 / float64(node.TrafficLimit)) / threshold
}

func nodeCapacityAssignmentPressure(node *Node) float64 {
	if node == nil {
		return 1e9
	}
	if node.MaxUsers <= 0 {
		return 0
	}
	return float64(node.CurrentUsers) / float64(node.MaxUsers)
}

// getDB returns the appropriate database connection (transaction or regular).
func (r *nodeRepository) getDB(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value("tx").(*gorm.DB); ok {
		return tx
	}
	return r.db.WithContext(ctx)
}

// UpdateHeartbeatBatch atomically updates all heartbeat-related fields in a single query.
func (r *nodeRepository) UpdateHeartbeatBatch(ctx context.Context, id int64, status string, lastSeen time.Time, latency int, currentUsers int, cpuUsage, memoryUsage, diskUsage float64, xrayRunning bool, xrayVersion string) error {
	updates := map[string]interface{}{
		// Agent reachability must not erase a health-check failure.
		"status":        gorm.Expr("CASE WHEN status = ? AND ? = ? THEN status ELSE ? END", NodeStatusUnhealthy, status, NodeStatusOnline, status),
		"last_seen_at":  lastSeen,
		"current_users": currentUsers,
		"cpu_usage":     cpuUsage,
		"memory_usage":  memoryUsage,
		"disk_usage":    diskUsage,
		"xray_running":  xrayRunning,
		"xray_version":  xrayVersion,
	}
	result := r.db.WithContext(ctx).Model(&Node{}).Where("id = ?", id).Updates(updates)
	if result.Error != nil {
		return errors.NewDatabaseError("failed to update heartbeat batch", result.Error)
	}
	if result.RowsAffected == 0 {
		return errors.NewNotFoundError("node", id)
	}
	return nil
}
