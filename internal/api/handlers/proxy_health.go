package handlers

import (
	"encoding/json"
	"os"
	"time"

	"v/internal/database/repository"
)

type protocolSample struct {
	NodeID    int64          `json:"node_id"`
	UserID    int64          `json:"user_id"`
	Port      int            `json:"port"`
	Primary   string         `json:"primary,omitempty"`
	CheckedAt time.Time      `json:"checked_at"`
	Samples   map[string]int `json:"samples"`
}

func protocolReport() map[int64]protocolSample {
	var data map[int64]protocolSample
	b, err := os.ReadFile("/app/data/protocol-health.json")
	if err != nil || json.Unmarshal(b, &data) != nil {
		return nil
	}
	return data
}

func (r *ProxyResponse) applyHealth(n *repository.Node, sample protocolSample, now time.Time) {
	r.Health = "unknown"
	switch {
	case !r.Enabled:
		r.Health = "disabled"
	case r.NodeID == nil || n == nil:
		return
	case n.Status != repository.NodeStatusOnline:
		r.Health = "node_down"
	case n.SyncStatus != repository.NodeSyncStatusSynced:
		r.Health = "pending"
	case !n.XrayRunning:
		r.Health = "node_down"
	case n.LastSeenAt == nil || now.Sub(*n.LastSeenAt) > 5*time.Minute:
		r.Health = "stale"
	case sample.UserID != r.UserID || sample.NodeID != n.ID || sample.Port != r.Port || sample.CheckedAt.IsZero():
		return
	default:
		r.Probe = &sample
		if now.Sub(sample.CheckedAt) > 12*time.Minute || sample.CheckedAt.After(now.Add(time.Minute)) {
			r.Health = "stale"
			return
		}
		keys := []string{"v4"}
		if n.IPv6Address != "" {
			keys = append(keys, "v6")
		}
		if sample.Primary != "" {
			keys = append(keys, "q4")
			if n.IPv6Address != "" {
				keys = append(keys, "q6")
			}
		}
		good := 0
		for _, key := range keys {
			ms, ok := sample.Samples[key]
			if !ok {
				return
			}
			if ms >= 0 {
				good++
			}
		}
		switch good {
		case 0:
			r.Health = "failed"
		case len(keys):
			r.Health = "healthy"
		default:
			r.Health = "partial"
		}
	}
}
