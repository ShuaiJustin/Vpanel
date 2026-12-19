package handlers

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"v/internal/config"
	"v/internal/settings"
)

func matchesRevision(c *gin.Context, revision, actual string) bool {
	if revision == "" || revision == actual {
		return true
	}
	c.JSON(http.StatusConflict, gin.H{"code": 409, "message": "配置已在其他窗口更新或服务已重启，请重新加载后核对修改。"})
	return false
}

// Capture startup-only settings once. A successful save does not rebind
// sockets, remount routes or replace the active TLS certificate.
func (h *SettingsHandler) WithRuntimePanelConfig(cfg *config.Config) *SettingsHandler {
	server := cfg.Server
	h.failedLogOutput = cfg.Log.UnavailableOutput
	h.recoveryNotice = cfg.Server.RecoveryNotice
	h.startupCertDigest = [32]byte{}
	if server.TLSCert != "" && server.TLSKey != "" {
		h.startupCertDigest, _ = panelCertDigest(server.TLSCert, server.TLSKey)
	}
	base, _ := normalizePanelBasePath(server.BasePath)
	origins, _ := normalizeCORSOrigins(strings.Join(server.CORSOrigins, ","))
	output := cfg.Log.Output
	if output == "" {
		output = "stdout"
	}
	h.runtime = &settings.SystemSettings{
		PanelAccessIP: server.Host, PanelPort: server.Port, PanelBasePath: base,
		PaymentAlipayEnabled: cfg.Payment.Alipay.Enabled, PaymentAlipaySandbox: cfg.Payment.Alipay.IsSandbox,
		PaymentWeChatEnabled: cfg.Payment.WeChat.Enabled, PaymentWeChatSandbox: cfg.Payment.WeChat.IsSandbox,
		PublicURL: strings.TrimRight(server.PublicURL, "/"), CORSOrigins: origins,
		PanelCertPath: server.TLSCert, PanelKeyPath: server.TLSKey, Timezone: time.Local.String(),
		LogLevel: cfg.Log.Level, LogRetentionDays: cfg.Log.RetentionDays, LogPath: output,
	}
	return h
}

func (h *SettingsHandler) effectiveSettings(values map[string]string) *settings.SystemSettings {
	s := settings.SystemSettingsFromValues(values)
	if r := h.runtime; r != nil {
		// Preserve configured gateways when the database has no payment overrides.
		if !hasPersistedPaymentSettings(values) {
			s.PaymentAlipayEnabled, s.PaymentAlipaySandbox = r.PaymentAlipayEnabled, r.PaymentAlipaySandbox
			s.PaymentWeChatEnabled, s.PaymentWeChatSandbox = r.PaymentWeChatEnabled, r.PaymentWeChatSandbox
		}
		if values["panel_access_ip"] == "" {
			s.PanelAccessIP = r.PanelAccessIP
		}
		if values["panel_port"] == "" {
			s.PanelPort = r.PanelPort
		}
		if _, ok := values["panel_base_path"]; !ok {
			s.PanelBasePath = r.PanelBasePath
		}
		if _, ok := values["public_url"]; !ok {
			s.PublicURL = r.PublicURL
		}
		if _, ok := values["cors_origins"]; !ok {
			s.CORSOrigins = r.CORSOrigins
		}
		if _, ok := values["panel_cert_path"]; !ok {
			s.PanelCertPath = r.PanelCertPath
		}
		if _, ok := values["panel_key_path"]; !ok {
			s.PanelKeyPath = r.PanelKeyPath
		}
		if values["timezone"] == "" {
			s.Timezone = r.Timezone
		}
		if values["log_path"] == "" {
			s.LogPath = r.LogPath
		}
		if values["log_level"] == "" && r.LogLevel != "" {
			s.LogLevel = r.LogLevel
		}
		if values["log_retention_days"] == "" && r.LogRetentionDays > 0 {
			s.LogRetentionDays = r.LogRetentionDays
		}
	}
	s.Revision = s.Version()
	return s
}

func (h *SettingsHandler) describeRuntime(info *settings.RuntimePanelInfo, s *settings.SystemSettings) {
	r := h.runtime
	if r == nil || s == nil {
		return
	}
	info.RecoveryNotice = h.recoveryNotice
	info.ContainerPort = settings.MappedPort()
	info.OriginTLSName = os.Getenv("VPANEL_ORIGIN_TLS_NAME")
	info.ListenHost, info.ListenPort = r.PanelAccessIP, r.PanelPort
	info.BasePath, info.Timezone, info.LogOutput = r.PanelBasePath, r.Timezone, r.LogPath
	info.TLSEnabled = r.PanelCertPath != "" && r.PanelKeyPath != ""
	info.RestartRequired = []string{}
	pending := func(field string, changed bool) {
		if changed {
			info.RestartRequired = append(info.RestartRequired, field)
		}
	}
	pending("panel_access_ip", r.PanelAccessIP != s.PanelAccessIP)
	pending("panel_port", r.PanelPort != s.PanelPort)
	pending("panel_base_path", r.PanelBasePath != s.PanelBasePath)
	tlsChanged := r.PanelCertPath != s.PanelCertPath || r.PanelKeyPath != s.PanelKeyPath
	if s.PanelCertPath != "" || s.PanelKeyPath != "" {
		digest, err := panelCertDigest(s.PanelCertPath, s.PanelKeyPath)
		if err == nil {
			err = settings.CheckOriginCertificate(s.PanelCertPath, s.PanelKeyPath, s.PublicURL)
		}
		if err != nil {
			info.TLSWarning = err.Error()
		} else {
			tlsChanged = tlsChanged || digest != h.startupCertDigest
		}
	}
	pending("tls", tlsChanged && info.TLSWarning == "")
	origins, _ := normalizeCORSOrigins(s.CORSOrigins)
	pending("cors_origins", r.CORSOrigins != origins)
	pending("timezone", r.Timezone != s.Timezone)
	info.LogFallback = h.failedLogOutput != "" && h.failedLogOutput == s.LogPath
	pending("log_path", r.LogPath != s.LogPath && !info.LogFallback)
}

func validateRuntimeChanges(before, next *settings.SystemSettings) error {
	if before.PanelAccessIP != next.PanelAccessIP && net.ParseIP(next.PanelAccessIP) == nil && next.PanelAccessIP != "localhost" {
		return fmt.Errorf("监听地址请填写 IPv4、IPv6 或 localhost")
	}
	if next.Timezone == "" {
		return fmt.Errorf("请选择有效时区")
	}
	if next.LogLevel != before.LogLevel {
		switch next.LogLevel {
		case "debug", "info", "warn", "error", "fatal":
		default:
			return fmt.Errorf("日志级别无效")
		}
	}
	if next.LogRetentionDays != before.LogRetentionDays && (next.LogRetentionDays < 1 || next.LogRetentionDays > 365) {
		return fmt.Errorf("日志保留时间应为 1 至 365 天")
	}
	if next.LogPath != before.LogPath && next.LogPath != "stdout" && next.LogPath != "stderr" {
		info, err := os.Stat(next.LogPath)
		dir, dirErr := os.Stat(filepath.Dir(next.LogPath))
		if next.LogPath == "" || dirErr != nil || !dir.IsDir() || (err == nil && !info.Mode().IsRegular()) || (err != nil && !os.IsNotExist(err)) {
			return fmt.Errorf("请填写日志文件路径，确保上级目录存在，或使用 stdout / stderr")
		}
	}
	if next.PanelCertPath != "" && (next.PanelCertPath != before.PanelCertPath || next.PanelKeyPath != before.PanelKeyPath) {
		return validatePanelKeyPair(next.PanelCertPath, next.PanelKeyPath)
	}
	return nil
}

// Probe the proposed endpoint before saving and immediately before stopping.
func (h *SettingsHandler) preflight(next *settings.SystemSettings) error {
	if err := settings.CheckOriginCertificate(next.PanelCertPath, next.PanelKeyPath, next.PublicURL); err != nil {
		return err
	}
	if err := settings.CheckMapping(next.PanelAccessIP, next.PanelPort); err != nil {
		return err
	}
	r := h.runtime
	if r == nil || r.PanelPort == next.PanelPort && r.PanelAccessIP == next.PanelAccessIP {
		return nil
	}
	if r.PanelPort == next.PanelPort {
		// A wildcard socket can cover the new address. A kernel-assigned port
		// checks whether the host is local without conflicting with our listener.
		if ip := net.ParseIP(r.PanelAccessIP); ip != nil && ip.IsUnspecified() {
			return probeBind(next.PanelAccessIP, 0)
		}
		if ip := net.ParseIP(next.PanelAccessIP); ip != nil && ip.IsUnspecified() {
			return probeBind(next.PanelAccessIP, 0)
		}
	}
	return probeBind(next.PanelAccessIP, next.PanelPort)
}
func probeBind(host string, port int) error {
	l, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("无法监听目标地址，请检查本机 IP、端口占用或权限")
	}
	return l.Close()
}
func (h *SettingsHandler) checkPanelChange(before, next *settings.SystemSettings) error {
	if err := validateRuntimeChanges(before, next); err != nil {
		return err
	}
	if next.PublicURL != before.PublicURL || next.PanelAccessIP != before.PanelAccessIP || next.PanelPort != before.PanelPort || next.PanelCertPath != before.PanelCertPath || next.PanelKeyPath != before.PanelKeyPath {
		return h.preflight(next)
	}
	return nil
}

// Test and save must have the same rules for reusing stored credentials.
func applySMTPFields(s *settings.SystemSettings, host *string, port *int, user, password, from, alert *string) error {
	oldHost, oldPort, oldUser := s.SMTPHost, s.SMTPPort, s.SMTPUser
	if host != nil {
		s.SMTPHost = strings.TrimSpace(*host)
	}
	if user != nil {
		s.SMTPUser = strings.TrimSpace(*user)
	}
	if from != nil {
		s.SMTPFrom = strings.TrimSpace(*from)
	}
	if alert != nil {
		s.SMTPAlertEmail = strings.TrimSpace(*alert)
	}
	if port != nil {
		if *port < 1 || *port > 65535 {
			return fmt.Errorf("SMTP 端口应为 1 至 65535")
		}
		s.SMTPPort = *port
	}
	if host != nil && (strings.ContainsAny(s.SMTPHost, "/ \t\r\n@") || strings.Contains(s.SMTPHost, ":") && net.ParseIP(s.SMTPHost) == nil) {
		return fmt.Errorf("SMTP 主机请单独填写域名或 IP 地址")
	}
	if password != nil && strings.TrimSpace(*password) != "" {
		s.SMTPPassword = *password
	} else if s.SMTPPassword != "" && (!strings.EqualFold(oldHost, s.SMTPHost) || oldPort != s.SMTPPort || oldUser != s.SMTPUser) {
		return fmt.Errorf("更改 SMTP 主机、端口或账号后，请重新输入授权码")
	}
	return nil
}

func mailTestHint(err error) string {
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "auth"), strings.Contains(msg, "535"):
		return "SMTP 认证失败，请检查账号、授权码和邮箱 SMTP 开关"
	case strings.Contains(msg, "timeout"), strings.Contains(msg, "deadline"):
		return "连接超时，请检查 SMTP 主机、端口和出站网络"
	case strings.Contains(msg, "tls"), strings.Contains(msg, "x509"):
		return "加密连接失败，请检查端口、服务器域名和证书"
	case strings.Contains(msg, "recipient"), strings.Contains(msg, "rcpt"), strings.Contains(msg, "alert email"):
		return "请核对收件地址及服务器收件限制"
	case strings.Contains(msg, "sender"), strings.Contains(msg, "from"):
		return "请检查发件地址及其发送权限"
	case strings.Contains(msg, "required"), strings.Contains(msg, "not configured"):
		return "请填写完整的 SMTP 主机、账号、端口及授权码"
	default:
		return "测试投递失败，请检查服务器地址、网络及邮箱服务状态"
	}
}

// Check exactly the address used by login and refresh, including trusted proxy handling.
func confirmWhitelistChange(c *gin.Context, before, next *settings.SystemSettings) bool {
	if next.EnableIPWhitelist && (!before.EnableIPWhitelist || before.IPWhitelist != next.IPWhitelist) && !isIPAllowedByWhitelist(c.ClientIP(), next.IPWhitelist) {
		c.JSON(http.StatusBadRequest, gin.H{"message": "白名单未包含当前登录 IP，保存后将无法登录，请先加入当前 IP 或所属网段。"})
		return false
	}
	return true
}

func validatePanelKeyPair(certPath, keyPath string) error {
	_, err := panelCertDigest(certPath, keyPath)
	return err
}

// ACME replaces a file in place. Compare the public certificate chain, not just paths.
func panelCertDigest(certPath, keyPath string) ([32]byte, error) {
	for _, path := range []string{certPath, keyPath} {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			return [32]byte{}, fmt.Errorf("请选择可读取的证书和私钥文件")
		}
	}
	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return [32]byte{}, fmt.Errorf("证书和私钥无法读取或不匹配，请检查文件路径和权限")
	}
	if !validCertificateDates(pair) {
		return [32]byte{}, fmt.Errorf("证书已过期或尚未生效")
	}
	hash := sha256.New()
	for _, der := range pair.Certificate {
		hash.Write(der)
	}
	var digest [32]byte
	copy(digest[:], hash.Sum(nil))
	return digest, nil
}

func validCertificateDates(pair tls.Certificate) bool {
	if len(pair.Certificate) == 0 {
		return false
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	now := time.Now()
	return err == nil && !now.Before(leaf.NotBefore) && now.Before(leaf.NotAfter)
}

// Guard the actual restart, including requests from stale browser tabs.
func (h *SettingsHandler) CheckRestart() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !h.databaseMu.TryLock() {
			c.AbortWithStatusJSON(http.StatusConflict, gin.H{"message": "数据库任务尚未完成，请稍后再重启"})
			return
		}
		defer h.databaseMu.Unlock()
		h.settingsMu.Lock()
		defer h.settingsMu.Unlock()
		values, err := h.settingsService.GetAll(c.Request.Context())
		if err != nil {
			c.AbortWithStatusJSON(http.StatusServiceUnavailable, gin.H{"message": "读取重启配置失败，请稍后重试"})
			return
		}
		next := h.effectiveSettings(values)
		var req struct {
			Revision string `json:"revision"`
		}
		if c.Request.ContentLength != 0 && c.ShouldBindJSON(&req) != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"message": "重启请求格式错误"})
			return
		}
		if !matchesRevision(c, req.Revision, next.Revision) {
			c.Abort()
			return
		}
		if err := h.preflight(next); err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"message": "已取消重启。" + err.Error()})
			return
		}
		c.Next()
	}
}
