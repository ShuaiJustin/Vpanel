package settings

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"v/internal/config"
)

const HealthyEndpointKey = "_last_healthy_panel_endpoint"

// V_SERVER_PORT is the destination of the host publication in Compose.
func MappedPort() int {
	if strings.TrimSpace(os.Getenv("VPANEL_PUBLISH_PORT")) == "" {
		return 0
	}
	port, _ := strconv.Atoi(os.Getenv("V_SERVER_PORT"))
	if port == 0 {
		port = 8080
	}
	return port
}
func CheckMapping(host string, port int) error {
	if target := MappedPort(); target != 0 {
		if target != port {
			return fmt.Errorf("Docker 只映射到容器端口 %d，请先同步调整部署配置和健康检查", target)
		}
		if host != "0.0.0.0" && host != "::" {
			return fmt.Errorf("Docker 端口发布需要监听 0.0.0.0 或 ::")
		}
	}
	return nil
}

// An empty pair means TLS terminates at the reverse proxy. A separately
// named HTTPS origin must be configured by the deployment, not by a browser.
func CheckOriginCertificate(certPath, keyPath, publicURL string) error {
	if certPath == "" && keyPath == "" {
		return nil
	}
	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil || len(pair.Certificate) == 0 {
		return fmt.Errorf("证书和私钥无法读取或不匹配")
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	now := time.Now()
	if err != nil || now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter) {
		return fmt.Errorf("证书已过期或尚未生效")
	}
	host := strings.TrimSpace(os.Getenv("VPANEL_ORIGIN_TLS_NAME"))
	if host == "" && publicURL != "" {
		parsed, err := url.Parse(publicURL)
		if err != nil || parsed.Hostname() == "" {
			return fmt.Errorf("请核对面板对外访问地址")
		}
		host = parsed.Hostname()
	}
	if host != "" && leaf.VerifyHostname(host) != nil {
		return fmt.Errorf("证书未覆盖面板域名 %s，请选择匹配的证书", host)
	}
	return nil
}

// Limit recovery to the listener and route. Never undo credentials, payments,
// subscriptions, security rules, protocol changes or other settings.
type Endpoint struct {
	Host                                    string
	Port                                    int
	BasePath, PublicURL, Cert, Key, Origins string
}

func PanelEndpoint(s config.ServerConfig) Endpoint {
	return Endpoint{s.Host, s.Port, s.BasePath, s.PublicURL, s.TLSCert, s.TLSKey, strings.Join(s.CORSOrigins, ",")}
}
func (e Endpoint) Validate() error {
	if e.Port < 1 || e.Port > 65535 || e.Host == "" {
		return fmt.Errorf("面板监听配置无效")
	}
	if err := CheckMapping(e.Host, e.Port); err != nil {
		return err
	}
	return CheckOriginCertificate(e.Cert, e.Key, e.PublicURL)
}
func (e Endpoint) Apply(s *config.ServerConfig) {
	s.Host, s.Port, s.BasePath, s.PublicURL, s.TLSCert, s.TLSKey = e.Host, e.Port, e.BasePath, e.PublicURL, e.Cert, e.Key
	s.CORSOrigins = nil
	if e.Origins != "" {
		s.CORSOrigins = strings.Split(e.Origins, ",")
	}
}
func (s *Service) LastHealthyEndpoint(ctx context.Context) (Endpoint, bool) {
	raw, err := s.Get(ctx, HealthyEndpointKey)
	var e Endpoint
	if err != nil || json.Unmarshal([]byte(raw), &e) != nil || e.Validate() != nil {
		return Endpoint{}, false
	}
	return e, true
}
func (s *Service) RecordEndpoint(ctx context.Context, e Endpoint, recovered bool) error {
	encoded, err := json.Marshal(e)
	if err != nil {
		return err
	}
	if !recovered {
		if last, err := s.Get(ctx, HealthyEndpointKey); err == nil && last == string(encoded) {
			return nil
		}
		return s.Set(ctx, HealthyEndpointKey, string(encoded))
	}
	base := e.BasePath
	if base == "" {
		base = "/"
	}
	return s.SetMultiple(ctx, map[string]string{HealthyEndpointKey: string(encoded),
		"panel_access_ip": e.Host, "panel_port": strconv.Itoa(e.Port), "panel_base_path": base,
		"public_url": e.PublicURL, "panel_cert_path": e.Cert, "panel_key_path": e.Key, "cors_origins": e.Origins})
}
