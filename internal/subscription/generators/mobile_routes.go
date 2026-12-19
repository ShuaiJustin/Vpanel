package generators

import (
	"encoding/json"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"v/internal/database/repository"
)

// Private, operator-provisioned QUIC listeners using an existing VLESS account.
// The map key is the source proxy ID. Never share a listener by hostname alone.
type mobileRoute struct {
	UserID     int64  `json:"user_id"`
	NodeID     int64  `json:"node_id"`
	SourceUUID string `json:"source_uuid"`
	SourcePort int    `json:"source_port"`
	Server     string `json:"server"`
	Protocol   string `json:"type"`
	Port       int    `json:"port"`
	UUID       string `json:"uuid"`
	Password   string `json:"password"`
}

// WithRoutesFile leaves the ordinary subscription intact if the optional file
// is absent or invalid. A new generator is created per request.
func (g *ShadowrocketGenerator) WithRoutesFile(path string, userID int64) *ShadowrocketGenerator {
	g.routes = loadRoutes(userID, path)
	return g
}

// The first file takes precedence. Never reuse routes across users.
func loadRoutes(userID int64, paths ...string) map[int64]mobileRoute {
	out := make(map[int64]mobileRoute)
	for _, path := range paths {
		data, err := os.ReadFile(path)
		var routes map[int64]mobileRoute
		if err != nil || json.Unmarshal(data, &routes) != nil {
			continue
		}
		for id, r := range routes {
			if _, exists := out[id]; !exists && r.UserID == userID {
				out[id] = r
			}
		}
	}
	return out
}

func (g *ShadowrocketGenerator) LoadRoutes(userID int64, paths ...string) {
	g.routes = loadRoutes(userID, paths...)
}

func (g *ClashMetaGenerator) LoadRoutes(userID int64, paths ...string) {
	g.routes = loadRoutes(userID, paths...)
}

func (r mobileRoute) link(p *repository.Proxy, info *ProxyInfo) string {
	if !p.Enabled || p.ID <= 0 || r.UserID <= 0 || r.UserID != p.UserID || p.NodeID == nil || r.NodeID != *p.NodeID ||
		r.SourcePort != info.Port || r.Server == "" || r.Server != info.Server || r.SourceUUID == "" || r.SourceUUID != GetSettingString(info.Settings, "uuid", "") ||
		r.Password == "" || r.Port < 1 || r.Port > 65535 {
		return ""
	}
	q := url.Values{"sni": {r.Server}, "alpn": {"h3"}, "allow_insecure": {"0"}}
	name := strings.TrimSuffix(info.Name, "-vless")
	u := url.URL{Scheme: r.Protocol, Host: net.JoinHostPort(r.Server, strconv.Itoa(r.Port))}
	switch r.Protocol {
	case "tuic":
		if _, err := uuid.Parse(r.UUID); err != nil {
			return ""
		}
		u.User = url.UserPassword(r.UUID, r.Password)
		q.Set("congestion_control", "bbr")
		q.Set("udp_relay_mode", "native")
		u.Fragment = name + "-TUIC"
	case "hysteria2":
		u.User = url.User(r.Password)
		u.Fragment = name + "-Hysteria2"
	default:
		return ""
	}
	u.RawQuery = q.Encode()
	return u.String()
}
