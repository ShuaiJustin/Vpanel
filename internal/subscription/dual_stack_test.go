package subscription

import (
	"context"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
	"testing"
	"v/internal/database/repository"
	"v/internal/subscription/generators"
)

func TestClashMetaDualStack(t *testing.T) {
	db := setupTestDB(t)
	require.NoError(t, db.AutoMigrate(&repository.Node{}))
	svc := createTestService(t, db).WithNodeRepository(repository.NewNodeRepository(db))
	user := createTestUser(t, db, "dual-stack-user")
	n := &repository.Node{Name: "test", Address: "edge.example.com", IPv6Address: "2001:db8::2", Token: "token", Status: repository.NodeStatusOnline, SyncStatus: repository.NodeSyncStatusSynced}
	require.NoError(t, db.Create(n).Error)
	p := &repository.Proxy{UserID: user, NodeID: &n.ID, Name: "test", Protocol: "vless", Host: n.Address, Port: 443, Enabled: true, Settings: map[string]any{"external_host": n.Address, "uuid": "12345678-1234-1234-1234-123456789012", "security": "reality", "sni": "example.org"}}
	require.NoError(t, db.Create(p).Error)
	read := func() generators.ClashMetaConfig {
		data, _, _, err := svc.GenerateContent(context.Background(), user, FormatClashMeta, nil)
		require.NoError(t, err)
		var c generators.ClashMetaConfig
		require.NoError(t, yaml.Unmarshal(data, &c))
		return c
	}
	c := read()
	require.Len(t, c.Proxies, 1)
	require.Equal(t, n.Address, c.Proxies[0]["server"])
	require.Equal(t, "test", c.Proxies[0]["name"])
	require.Equal(t, "example.org", c.Proxies[0]["servername"])
	for _, g := range c.ProxyGroups[1:] {
		require.Equal(t, []string{"test"}, g.Proxies)
	}
}
