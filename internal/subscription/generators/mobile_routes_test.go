package generators

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"v/internal/database/repository"
)

func TestShadowrocketPrivateRoutes(t *testing.T) {
	id := int64(3)
	p := &repository.Proxy{ID: 4, UserID: 2, NodeID: &id, Enabled: true, Name: "Seattle-vless", Host: "edge.example.org", Port: 443, Protocol: "vless", Settings: map[string]any{"uuid": "original"}}
	r := mobileRoute{UserID: 2, NodeID: 3, SourceUUID: "original", SourcePort: 443, Server: p.Host, Port: 8443, UUID: "1ae9b085-b77d-4451-96a1-8bb56cbce6c4", Password: "a@b#c:/?", Protocol: "tuic"}
	file := t.TempDir() + "/routes.json"
	read := func(uid int64) []string {
		g := NewShadowrocketGenerator().WithRoutesFile(file, uid)
		b, err := g.Generate([]*repository.Proxy{nil, p}, nil)
		require.NoError(t, err)
		decoded, err := base64.StdEncoding.DecodeString(string(b))
		require.NoError(t, err)
		return strings.Split(string(decoded), "\n")
	}
	original := read(2)
	require.Len(t, original, 1)
	require.True(t, strings.HasPrefix(original[0], "vless://"))
	for _, proto := range []string{"tuic", "hysteria2"} {
		r.Protocol = proto
		data, err := json.Marshal(map[int64]mobileRoute{4: r})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(file, data, 0600))
		lines := read(2)
		require.Len(t, lines, 2)
		require.Equal(t, original[0], lines[1])
		u, err := url.Parse(lines[0])
		require.NoError(t, err)
		require.Equal(t, proto, u.Scheme)
		require.Equal(t, p.Host+":8443", u.Host)
		require.Equal(t, p.Host, u.Query().Get("sni"))
		require.Equal(t, "h3", u.Query().Get("alpn"))
		if proto == "tuic" {
			pw, _ := u.User.Password()
			require.Equal(t, r.Password, pw)
			require.Equal(t, r.UUID, u.User.Username())
		} else {
			require.Equal(t, r.Password, u.User.Username())
		}
		require.Equal(t, original, read(7))
		p.UserID = 7
		require.Equal(t, original, read(2))
		p.UserID = 2
		p.Settings["uuid"] = "rotated"
		require.Len(t, read(2), 1)
		p.Settings["uuid"] = "original"
		p.Enabled = false
		require.Equal(t, original, read(2))
		p.Enabled = true
	}
	require.NoError(t, os.WriteFile(file, []byte("{"), 0600))
	require.Equal(t, original, read(2))
}
