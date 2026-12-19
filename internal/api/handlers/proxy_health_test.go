package handlers

import (
	"github.com/stretchr/testify/require"
	"testing"
	"time"
	"v/internal/database/repository"
)

func TestProxyHealthNeedsFreshProtocolEvidence(t *testing.T) {
	now := time.Now()
	n := &repository.Node{ID: 3, Status: "online", SyncStatus: "synced", XrayRunning: true, LastSeenAt: &now, IPv6Address: "::1"}
	s := protocolSample{UserID: 2, NodeID: 3, Port: 443, CheckedAt: now, Primary: "tuic", Samples: map[string]int{"v4": 123, "v6": 123, "q4": 123, "q6": 123}}
	check := func(want string) {
		r := ProxyResponse{Enabled: true, UserID: 2, NodeID: &n.ID, Port: 443}
		r.applyHealth(n, s, now)
		require.Equal(t, want, r.Health)
	}
	check("healthy")
	s.Samples["v6"] = -1
	check("partial")
	for k := range s.Samples {
		s.Samples[k] = -1
	}
	check("failed")
	s.CheckedAt = now.Add(-time.Hour)
	check("stale")
	s.UserID = 4
	check("unknown")
	n.SyncStatus = "pending"
	check("pending")
	n.Status = "unhealthy"
	check("node_down")
}
