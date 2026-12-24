package repository

import (
	"context"
	"time"

	"gorm.io/gorm"
	"v/pkg/errors"
)

// NodeNetworkMeasurement stores an immutable network-quality sample for a node.
// It intentionally lives outside nodes and health_checks so diagnostic failures
// never change node availability or subscription assignment.
type NodeNetworkMeasurement struct {
	ID               int64     `gorm:"primaryKey;autoIncrement"`
	NodeID           int64     `gorm:"index;not null"`
	Status           string    `gorm:"size:24;index;not null"` // success, partial, failed
	Source           string    `gorm:"size:32;not null"`       // ssh, ripe_atlas, ripestat, mixed
	CheckedAt        time.Time `gorm:"index;not null"`
	IPv4LossPercent  float64   `gorm:"default:0"`
	IPv6LossPercent  float64   `gorm:"default:0"`
	IPv4LatencyMs    float64   `gorm:"default:0"`
	IPv6LatencyMs    float64   `gorm:"default:0"`
	MTUv4            int       `gorm:"default:0"`
	MTUv6            int       `gorm:"default:0"`
	SingleStreamMbps float64   `gorm:"default:0"`
	MultiStreamMbps  float64   `gorm:"default:0"`
	BGPPath          string    `gorm:"type:text"`
	AtlasSummary     string    `gorm:"type:text"`
	Message          string    `gorm:"size:1024"`
}

func (NodeNetworkMeasurement) TableName() string { return "node_network_measurements" }

type NodeNetworkMeasurementRepository interface {
	Create(context.Context, *NodeNetworkMeasurement) error
	ListByNodeID(context.Context, int64, int) ([]*NodeNetworkMeasurement, error)
	GetLatestByNodeID(context.Context, int64) (*NodeNetworkMeasurement, error)
}

type nodeNetworkMeasurementRepository struct{ db *gorm.DB }

func NewNodeNetworkMeasurementRepository(db *gorm.DB) NodeNetworkMeasurementRepository {
	return &nodeNetworkMeasurementRepository{db: db}
}

func (r *nodeNetworkMeasurementRepository) Create(ctx context.Context, measurement *NodeNetworkMeasurement) error {
	if measurement == nil || measurement.NodeID <= 0 {
		return errors.NewValidationError("network measurement requires a node", nil)
	}
	if err := r.db.WithContext(ctx).Create(measurement).Error; err != nil {
		return errors.NewDatabaseError("failed to create network measurement", err)
	}
	return nil
}

func (r *nodeNetworkMeasurementRepository) ListByNodeID(ctx context.Context, nodeID int64, limit int) ([]*NodeNetworkMeasurement, error) {
	var rows []*NodeNetworkMeasurement
	query := r.db.WithContext(ctx).Where("node_id = ?", nodeID).Order("checked_at DESC")
	if limit > 0 {
		query = query.Limit(limit)
	}
	if err := query.Find(&rows).Error; err != nil {
		return nil, errors.NewDatabaseError("failed to list network measurements", err)
	}
	return rows, nil
}

func (r *nodeNetworkMeasurementRepository) GetLatestByNodeID(ctx context.Context, nodeID int64) (*NodeNetworkMeasurement, error) {
	var row NodeNetworkMeasurement
	err := r.db.WithContext(ctx).Where("node_id = ?", nodeID).Order("checked_at DESC").First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, errors.NewDatabaseError("failed to get latest network measurement", err)
	}
	return &row, nil
}
