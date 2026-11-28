package xray

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"v/internal/database/repository"
	"v/internal/logger"
	"v/internal/node"
)

func TestTLSHardeningDefaultsAndOverride(t *testing.T) {
	gen := NewConfigGenerator(nil, nil, nil, logger.NewNopLogger())

	stream := gen.generateStreamSettingsForNode(context.Background(), map[string]any{
		"network":     "ws",
		"security":    "tls",
		"server_name": "node.example.com",
	}, node.NetworkOptimizationSettings{}, nil)

	require.NotNil(t, stream.TLSSettings)
	assert.Equal(t, "1.2", stream.TLSSettings.MinVersion)
	assert.True(t, stream.TLSSettings.RejectUnknownSNI)
	assert.Equal(t, []string{"h2", "http/1.1"}, stream.TLSSettings.ALPN)

	custom := gen.generateStreamSettingsForNode(context.Background(), map[string]any{
		"network":            "tcp",
		"security":           "tls",
		"min_version":        "1.3",
		"reject_unknown_sni": false,
		"alpn":               []string{"h2"},
	}, node.NetworkOptimizationSettings{}, nil)
	require.NotNil(t, custom.TLSSettings)
	assert.Equal(t, "1.3", custom.TLSSettings.MinVersion)
	assert.False(t, custom.TLSSettings.RejectUnknownSNI)
	assert.Equal(t, []string{"h2"}, custom.TLSSettings.ALPN)
}

func TestRealityMaxTimeDiffDefaultAndOverride(t *testing.T) {
	rs := buildRealitySettings(map[string]any{
		"dest":       "www.cloudflare.com:443",
		"privateKey": "priv-key",
		"sni":        "www.cloudflare.com",
		"shortId":    "0123456789abcdef",
	})
	require.NotNil(t, rs)
	assert.Equal(t, 60000, rs["maxTimeDiff"])

	custom := buildRealitySettings(map[string]any{
		"dest":       "www.cloudflare.com:443",
		"privateKey": "priv-key",
		"reality_settings": map[string]any{
			"maxTimeDiff":  30000,
			"minClientVer": "1.8.0",
		},
	})
	require.NotNil(t, custom)
	assert.Equal(t, 30000, custom["maxTimeDiff"])
	assert.Equal(t, "1.8.0", custom["minClientVer"])
}

func TestBuildFallbacksFromDestAndList(t *testing.T) {
	fromDest := buildFallbacks(map[string]any{
		"fallback_dest": "127.0.0.1:80",
		"fallback_xver": 1,
	})
	require.Len(t, fromDest, 1)
	assert.Equal(t, "127.0.0.1:80", fromDest[0]["dest"])
	assert.Equal(t, 1, fromDest[0]["xver"])

	fromList := buildFallbacks(map[string]any{
		"fallbacks": []any{
			map[string]any{"dest": "127.0.0.1:8080", "alpn": "h2"},
		},
	})
	require.Len(t, fromList, 1)
	assert.Equal(t, "127.0.0.1:8080", fromList[0]["dest"])
	assert.Equal(t, "h2", fromList[0]["alpn"])

	empty := buildFallbacks(map[string]any{})
	assert.Empty(t, empty)
}

func TestGenerateOutboundsForNodeDomainStrategy(t *testing.T) {
	gen := NewConfigGenerator(nil, nil, nil, logger.NewNopLogger())

	ipv4Outbounds := gen.generateOutboundsForNode(&repository.Node{Address: "176.122.142.188"})
	require.NotEmpty(t, ipv4Outbounds)
	assert.Equal(t, "UseIPv4", ipv4Outbounds[0].Settings["domainStrategy"])

	dualStackOutbounds := gen.generateOutboundsForNode(&repository.Node{
		Address:     "176.122.142.188",
		IPv6Address: "2606:4700:4700::1111",
	})
	require.NotEmpty(t, dualStackOutbounds)
	assert.Equal(t, "UseIP", dualStackOutbounds[0].Settings["domainStrategy"])
}
