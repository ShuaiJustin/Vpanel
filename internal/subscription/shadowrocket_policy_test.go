package subscription

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	yamlv3 "gopkg.in/yaml.v3"
	"v/internal/config"
	"v/internal/database/repository"
)

func TestShadowrocketVLESSOnlyScopedToAccountAndFormat(t *testing.T) {
	db := setupTestDB(t)
	s := createTestService(t, db)
	alice := createTestUser(t, db, "alice")
	bob := createTestUser(t, db, "bob")
	s.routeFiles = []string{filepath.Join(t.TempDir(), "private.json"), filepath.Join(t.TempDir(), "managed.json")}
	for i, uid := range []int64{alice, bob} {
		routes := make(map[int64]any)
		for j, proto := range []string{"tuic", "tuic", "hysteria2"} {
			node := int64(j + 1)
			host := []string{"one.example.org", "two.example.org", "three.example.org"}[j]
			p := &repository.Proxy{
				UserID: uid, NodeID: &node, Name: host + "-vless", Protocol: "vless",
				Host: host, Port: 443, Enabled: true, Settings: map[string]any{"uuid": "test-source"},
			}
			require.NoError(t, db.Create(p).Error)
			routes[p.ID] = map[string]any{
				"user_id": uid, "node_id": node, "server": host, "type": proto, "source_port": 443,
				"source_uuid": "test-source", "port": 8443, "password": "test", "uuid": "1ae9b085-b77d-4451-96a1-8bb56cbce6c4",
			}
		}
		data, err := json.Marshal(routes)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(s.routeFiles[i], data, 0600))
	}

	generate := func(uid int64, format ClientFormat, opts *ContentOptions) string {
		t.Helper()
		b, _, _, err := s.GenerateContent(context.Background(), uid, format, opts)
		require.NoError(t, err)
		if format == FormatShadowrocket {
			b, err = base64.StdEncoding.DecodeString(string(b))
			require.NoError(t, err)
		}
		return string(b)
	}
	before := generate(alice, FormatShadowrocket, nil)
	require.Equal(t, 2, strings.Count(before, "tuic://"))
	require.Equal(t, 1, strings.Count(before, "hysteria2://"))
	require.Equal(t, 3, strings.Count(before, "vless://"))
	other := generate(bob, FormatShadowrocket, nil)
	require.Equal(t, before, other)
	desktop := generate(alice, FormatClashMeta, nil)
	require.Contains(t, desktop, "type: tuic")
	require.Contains(t, desktop, "type: hysteria2")

	s.WithShadowrocketVLESSOnlyUsers([]int64{alice})
	want := generate(alice, FormatShadowrocket, &ContentOptions{Protocols: []string{"vless"}})
	require.Len(t, strings.Split(want, "\n"), 3)
	require.Equal(t, 3, strings.Count(want, "vless://"))
	require.True(t, strings.HasSuffix(before, want))
	require.Equal(t, want, generate(alice, FormatShadowrocket, nil))
	opts := &ContentOptions{SubscriptionName: "test"}
	require.Equal(t, want, generate(alice, FormatShadowrocket, opts))
	require.Nil(t, opts.Protocols)
	require.Equal(t, other, generate(bob, FormatShadowrocket, nil))
	require.Equal(t, desktop, generate(alice, FormatClashMeta, nil))

	// A single saved URL must keep its YAML schema and desktop fallback
	// groups. Neither set of supplementary routes may leak into the phone.
	phone := &ContentOptions{DetectedClient: FormatShadowrocket}
	yaml := generate(alice, FormatClashMeta, phone)
	require.Equal(t, generate(alice, FormatClashMeta, &ContentOptions{Protocols: []string{"vless"}}), yaml)
	require.Equal(t, 3, strings.Count(yaml, "type: vless"))
	require.NotContains(t, yaml, "TUIC")
	require.NotContains(t, yaml, "Hysteria2")
	require.Nil(t, phone.Protocols)
	require.Equal(t, desktop, generate(alice, FormatClashMeta, &ContentOptions{DetectedClient: FormatClashMeta}))
	require.Equal(t, generate(bob, FormatClashMeta, nil), generate(bob, FormatClashMeta, phone))
	require.Equal(t, yaml, generate(alice, FormatClashMeta, phone))

	// Desktop-only defaults must not change a phone using the same YAML URL.
	s.WithShadowrocketVLESSOnlyUsers(nil).WithClashMetaVLESSOnlyUsers([]int64{alice})
	require.Equal(t, desktop, generate(alice, FormatClashMeta, phone))
	require.Equal(t, before, generate(alice, FormatShadowrocket, nil))
	require.Equal(t, yaml, generate(alice, FormatClashMeta, nil))
	require.Equal(t, desktop, generate(bob, FormatClashMeta, nil))

	s.WithShadowrocketVLESSOnlyUsers([]int64{alice})
	for _, client := range []ClientFormat{FormatShadowrocket, FormatClashMeta} {
		opts := &ContentOptions{DetectedClient: client}
		require.Equal(t, yaml, generate(alice, FormatClashMeta, opts))
		require.Nil(t, opts.Protocols)
		require.Equal(t, desktop, generate(bob, FormatClashMeta, opts))
	}
	require.Contains(t, yaml, "type: fallback")
	require.Contains(t, yaml, "type: url-test")
	s.WithClashRoutes(map[int64]config.ClashRoutePolicy{alice: {FallbackFirst: "two.example.org", PreferIPv6: []string{"three.example.org"}}})
	var got, expected map[string]any
	require.NoError(t, yamlv3.Unmarshal([]byte(yaml), &expected))
	require.NoError(t, yamlv3.Unmarshal([]byte(generate(alice, FormatClashMeta, nil)), &got))
	proxies := expected["proxies"].([]any)
	for _, proxy := range proxies {
		p := proxy.(map[string]any)
		if p["server"] == "three.example.org" {
			p["ip-version"] = "ipv6-prefer"
		}
	}
	for _, g := range expected["proxy-groups"].([]any) {
		group := g.(map[string]any)
		if group["type"] == "fallback" {
			order := group["proxies"].([]any)
			order[0], order[1] = order[1], order[0]
		}
	}
	require.Equal(t, expected, got)
	require.Equal(t, yaml, generate(alice, FormatClashMeta, phone))
	require.Equal(t, yaml, generate(alice, FormatClashMeta, &ContentOptions{Protocols: []string{"vless"}}))
	require.Equal(t, desktop, generate(bob, FormatClashMeta, nil))
	require.Equal(t, want, generate(alice, FormatShadowrocket, nil))
}
