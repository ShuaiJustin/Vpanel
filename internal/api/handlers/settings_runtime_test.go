package handlers

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	gormlog "gorm.io/gorm/logger"

	"v/internal/config"
	"v/internal/database"
	"v/internal/database/repository"
	"v/internal/logger"
	"v/internal/settings"
)

func setupRuntimeHandler(t *testing.T) *SettingsHandler {
	t.Helper()
	path := filepath.Join(t.TempDir(), "panel.db")
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: gormlog.Discard})
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { pool.Close() })
	if err := db.AutoMigrate(&repository.Setting{}); err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{}
	cfg.Server.Host = "::"
	cfg.Server.Port = 9350
	cfg.Server.BasePath = "/panel"
	cfg.Log.Output = "stdout"
	return NewSettingsHandler(logger.NewNopLogger(), settings.NewService(repository.NewSettingsRepository(db))).WithSourceDB(db).WithRuntimePanelConfig(cfg).WithRuntimeDatabaseConfig("sqlite", path, path)
}

func callRuntime(t *testing.T, fn gin.HandlerFunc, raw string, expect int) map[string]any {
	t.Helper()
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/settings", strings.NewReader(raw))
	c.Request.Header.Set("Content-Type", "application/json")
	fn(c)
	if w.Code != expect {
		t.Fatalf("status %d, want %d: %s", w.Code, expect, w.Body.String())
	}
	var data map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestSettingsRuntimeIsolation(t *testing.T) {
	h := setupRuntimeHandler(t)
	ctx := context.Background()
	initial := callRuntime(t, h.GetSettings, "", 200)["data"].(map[string]any)
	if initial["panel_port"] != float64(9350) || initial["panel_base_path"] != "/panel" {
		t.Fatal("startup defaults missing")
	}
	rev := initial["revision"].(string)
	data := callRuntime(t, h.UpdateSettings, fmt.Sprintf(`{"revision":%q,"panel_port":9443}`, rev), 200)["data"].(map[string]any)
	panel := data["runtime_panel"].(map[string]any)
	if panel["listen_port"] != float64(9350) || data["panel_port"] != float64(9443) || fmt.Sprint(panel["restart_required"]) != "[panel_port]" {
		t.Fatal(panel)
	}
	callRuntime(t, h.UpdateSettings, fmt.Sprintf(`{"revision":%q,"panel_port":7777}`, rev), 409)
	raw, err := h.settingsService.GetAll(ctx)
	if err != nil || len(raw) != 1 || raw["panel_port"] != "9443" {
		t.Fatalf("unrelated writes: %v %v", raw, err)
	}
	callRuntime(t, h.UpdateSettings, fmt.Sprintf(`{"revision":%q,"site_description":"","log_level":"warn"}`, data["revision"]), 200)
	read := callRuntime(t, h.GetSettings, "", 200)["data"].(map[string]any)
	if read["site_description"] != "" || read["log_level"] != "warn" {
		t.Fatal("lost intentional edit")
	}
	for _, bad := range []string{`{"panel_port":0}`, `{"log_level":"other"}`, `{"log_retention_days":0}`, `{"panel_base_path":"/*path"}`, `{"panel_cert_path":"/no/such/cert","panel_key_path":"/no/such/key"}`, `{"panel_access_ip":"https://host"}`} {
		callRuntime(t, h.UpdateSettings, bad, 400)
	}
	first, _ := h.settingsService.GetSystemSettings(ctx)
	first.SiteName = "poison"
	delete(first.Auth.OAuth.Providers, "github")
	second, _ := h.settingsService.GetSystemSettings(ctx)
	if _, ok := second.Auth.OAuth.Providers["github"]; !ok || second.SiteName == "poison" {
		t.Fatal("cache returned mutable alias")
	}
	second.Auth.OAuth.ProviderOrder[0] = "poison"
	third, _ := h.settingsService.GetSystemSettings(ctx)
	if third.Auth.OAuth.ProviderOrder[0] == "poison" {
		t.Fatal("cache nested alias")
	}
}

func TestSettingsApplyRollback(t *testing.T) {
	h := setupRuntimeHandler(t)
	var applied []int
	h.WithAfterSaveHook(func(ctx context.Context, s *settings.SystemSettings) error {
		applied = append(applied, s.PanelPort)
		if s.PanelPort == 9999 {
			return errors.New("deliberate hook failure")
		}
		return nil
	})
	callRuntime(t, h.UpdateSettings, `{"panel_port":9999,"site_name":"new"}`, 500)
	raw, err := h.settingsService.GetAll(context.Background())
	if err != nil || len(raw) != 0 || fmt.Sprint(applied) != "[9999 9350]" {
		t.Fatal(raw, err, applied)
	}
}

func TestSettingsSMTPDraft(t *testing.T) {
	h := setupRuntimeHandler(t)
	if err := h.settingsService.SetMultiple(context.Background(), map[string]string{"smtp_host": "mail.example.org", "smtp_user": "a@example.org", "smtp_password": "old"}); err != nil {
		t.Fatal(err)
	}
	var used string
	h.WithTestEmailHook(func(_ context.Context, s *settings.SystemSettings, _ string) error {
		used = s.SMTPPassword
		return nil
	})
	for _, body := range []string{`{"smtp_port":0}`, `{"smtp_port":465}`, `{"smtp_user":"b@example.org"}`, `{"smtp_host":"other.example.org"}`} {
		callRuntime(t, h.TestEmail, body, 400)
		callRuntime(t, h.UpdateSettings, body, 400)
	}
	if used != "" {
		t.Fatal("secret reused outside the configured endpoint")
	}
	callRuntime(t, h.TestEmail, `{"smtp_host":"other.example.org","smtp_password":" draft "}`, 200)
	if used != " draft " {
		t.Fatal("password modified")
	}
	callRuntime(t, h.TestEmail, `{"smtp_password":""}`, 200)
	if used != "old" {
		t.Fatal("test changed live settings")
	}
}

func TestSettingsProtocolAtomic(t *testing.T) {
	h := setupRuntimeHandler(t)
	callRuntime(t, h.UpdateProtocolSettings, `{"protocols":{"vmess":false},"transports":{"grpc":false}}`, 200)
	old := callRuntime(t, h.GetProtocolSettings, "", 200)
	rev := old["revision"].(string)
	callRuntime(t, h.UpdateProtocolSettings, `{"protocols":{"vless":false},"protocol_priority":["trojan","trojan","shadowsocks","vless"]}`, 400)
	body := fmt.Sprintf(`{"revision":%q,"protocols":{"socks":true},"protocol_priority":["trojan","shadowsocks","vmess","vless"]}`, rev)
	result := callRuntime(t, h.UpdateProtocolSettings, body, 200)
	got := callRuntime(t, h.GetProtocolSettings, "", 200)
	flags := got["protocols"].(map[string]any)
	if flags["vless"] != true || flags["vmess"] != false || flags["socks"] != true || got["transports"].(map[string]any)["grpc"] != false || got["revision"] != result["revision"] || got["protocol_priority"].([]any)[0] != "trojan" {
		t.Fatal(got)
	}
	callRuntime(t, h.UpdateProtocolSettings, body, 409)
}

func TestSettingsDatabasePreflight(t *testing.T) {
	h := setupRuntimeHandler(t)
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "new.db")
	cfg := &database.Config{Driver: "sqlite", DSN: path}
	if err := h.checkMigrationTarget(ctx, cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("test created database")
	}
	if err := os.Link(h.runtimeDBPath, path); err != nil {
		t.Fatal(err)
	}
	if err := h.checkMigrationTarget(ctx, cfg); err == nil {
		t.Fatal("hardlink accepted")
	}
	result := callRuntime(t, h.BackupDatabase, "", 200)
	if result["verified"] != true || result["backup_bytes"].(float64) == 0 {
		t.Fatal(result)
	}
	cfg.DSN = result["backup_path"].(string)
	if err := h.checkMigrationTarget(ctx, cfg); err == nil {
		t.Fatal("backup accepted as target")
	}
	for _, driver := range []string{"postgres", "mysql"} {
		cfg, err := buildDatabaseTestConfig(TestDatabaseRequest{DBType: driver, DBHost: "2001:db8::1", DBUser: "admin", DBPassword: "edit me@tcp(test)/secret", DBName: "vpanel"})
		if err == nil && !(strings.Contains(cfg.DSN, "tls=true") || strings.Contains(cfg.DSN, "sslmode=verify-full")) {
			t.Fatal("missing verified TLS", driver)
		}
		if err != nil || !strings.Contains(cfg.DSN, "[2001:db8::1]") || strings.Contains(buildCutoverInstruction(cfg)["V_DB_DSN"], "secret") {
			t.Fatal("invalid or exposed DSN", driver, err)
		}
	}
	if strings.Contains(maskDSN("host=db password='two words' dbname=v"), "words") {
		t.Fatal("unmasked password")
	}
}

func TestSettingsWhitelistAndRestore(t *testing.T) {
	h := setupRuntimeHandler(t)
	callRuntime(t, h.UpdateSettings, `{"enable_ip_whitelist":true,"ip_whitelist":"10.0.0.0/8"}`, 400)
	callRuntime(t, h.UpdateSettings, `{"enable_ip_whitelist":true,"ip_whitelist":"192.0.2.0/24"}`, 200)
	body, _ := json.Marshal(RestoreSettingsRequest{Backup: `{"ip_whitelist":"10.0.0.1","log_level":"debug"}`})
	callRuntime(t, h.RestoreSettings, string(body), 400)
	raw, _ := h.settingsService.GetAll(context.Background())
	if raw["ip_whitelist"] != "192.0.2.0/24" || raw["log_level"] != "" {
		t.Fatal("failed restore changed policy")
	}
}
func TestSettingsEnvironmentPaymentDefaults(t *testing.T) {
	h := setupRuntimeHandler(t)
	h.runtime.PaymentAlipayEnabled = true
	h.WithAfterSaveHook(func(_ context.Context, next *settings.SystemSettings) error {
		if !next.PaymentAlipayEnabled {
			t.Error("payment gateway lost on unrelated save")
		}
		return nil
	})
	callRuntime(t, h.UpdateSettings, `{"log_level":"warn"}`, 200)
	raw, _ := h.settingsService.GetAll(context.Background())
	if hasPersistedPaymentSettings(raw) {
		t.Fatal("wrote payment settings on log update")
	}
}

func TestSettingsLogFallback(t *testing.T) {
	h := setupRuntimeHandler(t)
	h.failedLogOutput = "./logs"
	if err := h.settingsService.Set(context.Background(), "log_path", "./logs"); err != nil {
		t.Fatal(err)
	}
	panel := callRuntime(t, h.GetSettings, "", 200)["data"].(map[string]any)["runtime_panel"].(map[string]any)
	if panel["log_fallback"] != true || panel["log_output"] != "stdout" || fmt.Sprint(panel["restart_required"]) != "[]" {
		t.Fatal(panel)
	}
	read := callRuntime(t, h.UpdateSettings, `{"log_path":"stdout"}`, 200)["data"].(map[string]any)
	panel = read["runtime_panel"].(map[string]any)
	if panel["log_fallback"] != nil || fmt.Sprint(panel["restart_required"]) != "[]" {
		t.Fatal(panel)
	}
}

func TestSettingsRenewalAndRestartGuard(t *testing.T) {
	h := setupRuntimeHandler(t)
	dir := t.TempDir()
	cfg := &config.Config{}
	cfg.Server.TLSCert = filepath.Join(dir, "cert.pem")
	cfg.Server.TLSKey = filepath.Join(dir, "key.pem")
	cfg.Server.Port = 8080
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(cfg.Server.TLSKey, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		t.Fatal(err)
	}
	issue := func(n int64) {
		leaf := &x509.Certificate{SerialNumber: big.NewInt(n), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
		der, err := x509.CreateCertificate(rand.Reader, leaf, leaf, &key.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(cfg.Server.TLSCert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); err != nil {
			t.Fatal(err)
		}
	}
	issue(1)
	if err := settings.CheckOriginCertificate(cfg.Server.TLSCert, cfg.Server.TLSKey, "https://unrelated.invalid"); err == nil {
		t.Fatal("unrelated domain accepted")
	}
	h.WithRuntimePanelConfig(cfg)
	get := func() map[string]any { return callRuntime(t, h.GetSettings, "", 200)["data"].(map[string]any) }
	panel := func() map[string]any { return get()["runtime_panel"].(map[string]any) }
	if fmt.Sprint(panel()["restart_required"]) != "[]" {
		t.Fatal(panel())
	}
	issue(2)
	if fmt.Sprint(panel()["restart_required"]) != "[tls]" {
		t.Fatal(panel())
	}
	r := gin.New()
	restarts := 0
	r.POST("/", h.CheckRestart(), func(c *gin.Context) { restarts++; c.Status(204) })
	restart := func(revision string, want int) {
		w := httptest.NewRecorder()
		req := httptest.NewRequest("POST", "/", strings.NewReader(fmt.Sprintf(`{"revision":%q}`, revision)))
		r.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("got %v want %v", w.Code, want)
		}
	}
	rev := get()["revision"].(string)
	restart("stale", 409)
	h.databaseMu.Lock()
	restart(rev, 409)
	h.databaseMu.Unlock()
	restart(rev, 204)
	if err := os.Remove(cfg.Server.TLSKey); err != nil {
		t.Fatal(err)
	}
	if panel()["tls_warning"] == nil {
		t.Fatal("missing TLS warning")
	}
	restart(rev, 400)
	if restarts != 1 {
		t.Fatal("restarted after failed check")
	}
}

func TestSettingsListenPreflight(t *testing.T) {
	h := setupRuntimeHandler(t)
	h.runtime.PanelAccessIP = "127.0.0.1"
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	port := listener.Addr().(*net.TCPAddr).Port
	callRuntime(t, h.UpdateSettings, fmt.Sprintf(`{"panel_port":%d}`, port), 400)
	current := callRuntime(t, h.GetSettings, "", 200)["data"].(map[string]any)
	if current["panel_port"] != float64(9350) {
		t.Fatal("bad port saved")
	}
	t.Setenv("VPANEL_PUBLISH_PORT", "13212")
	t.Setenv("V_SERVER_PORT", "9350")
	h.runtime.PanelAccessIP = "0.0.0.0"
	callRuntime(t, h.UpdateSettings, `{"panel_port":9351}`, 400)
	callRuntime(t, h.UpdateSettings, `{"panel_access_ip":"localhost"}`, 400)
	callRuntime(t, h.UpdateSettings, `{"panel_port":9350,"panel_access_ip":"0.0.0.0"}`, 200)
}
