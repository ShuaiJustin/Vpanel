// Package main is the entry point for the V Panel application.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"v/internal/auth"
	"v/internal/backup"
	"v/internal/config"
	"v/internal/database"
	"v/internal/database/repository"
	logservice "v/internal/log"
	"v/internal/logger"
	"v/internal/proxy"
	"v/internal/proxy/protocols/shadowsocks"
	"v/internal/proxy/protocols/trojan"
	"v/internal/proxy/protocols/vless"
	"v/internal/proxy/protocols/vmess"
	"v/internal/server"
	"v/internal/settings"
	pkgerrors "v/pkg/errors"
)

var (
	version   = "dev"
	buildTime = "unknown"
	gitCommit = "unknown"
)

func main() {
	// Parse command line flags
	configPath := flag.String("config", "configs/config.yaml", "path to config file")
	showVersion := flag.Bool("version", false, "show version information")
	flag.Parse()
	if err := validateStartupArguments(flag.Args()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	// Show version and exit
	if *showVersion {
		fmt.Printf("V Panel %s\n", version)
		fmt.Printf("Build Time: %s\n", buildTime)
		fmt.Printf("Git Commit: %s\n", gitCommit)
		os.Exit(0)
	}

	// Load configuration
	cfg, err := config.Load(*configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to load config: %v\n", err)
		os.Exit(1)
	}
	cfg.Version = version

	// SECURITY: refuse to start in release mode with default/insecure
	// credentials. Without this check a fresh deployment that forgets to
	// set V_JWT_SECRET / V_ADMIN_PASS would silently come up with
	// admin/admin123 and a publicly known JWT signing secret.
	if cfg.Server.Mode == "release" {
		if err := cfg.ValidateForProduction(); err != nil {
			fmt.Fprintf(os.Stderr, "production configuration validation failed:\n%v\n", err)
			fmt.Fprintln(os.Stderr, "refusing to start: set a strong V_JWT_SECRET and V_ADMIN_PASS (or set V_SERVER_MODE=development for local testing)")
			os.Exit(1)
		}
	}

	// Initialize logger
	log := logger.New(logger.Config{
		Level:  cfg.Log.Level,
		Format: cfg.Log.Format,
		Output: cfg.Log.Output,
	})

	log.Info("starting V Panel",
		logger.F("version", version),
		logger.F("config", *configPath),
	)

	// Initialize database
	db, err := database.New(&database.Config{
		Driver: cfg.Database.Driver,
		DSN:    cfg.Database.DSN,
	})
	if err != nil {
		log.Error("failed to initialize database", logger.F("error", err))
		os.Exit(1)
	}
	defer db.Close()

	if err := snapshotBeforeSQLiteMigration(db); err != nil {
		log.Error("failed to snapshot database before migration", logger.Err(err))
		os.Exit(1)
	}
	// Run migrations
	if err := db.AutoMigrate(); err != nil {
		log.Error("failed to run migrations", logger.F("error", err))
		os.Exit(1)
	}
	if err := markSQLiteSchemaVersion(db); err != nil {
		log.Error("failed to record database schema version", logger.Err(err))
		os.Exit(1)
	}

	// Initialize repositories
	repos := repository.NewRepositories(db.DB())

	// Apply startup-time overrides from the settings DB. Admin UI writes
	// fields like panel_port / log_level / timezone into the settings table;
	// without this step those fields are ignored. config.yaml still acts as
	// the fallback (only set fields override).
	previousOutput := cfg.Log.Output
	panelSettings := settings.NewService(repos.Settings)
	applyStartupOverridesFromSettings(cfg, panelSettings, log)
	if cfg.Log.Output != previousOutput {
		log = logger.New(logger.Config{Level: cfg.Log.Level, Format: cfg.Log.Format, Output: cfg.Log.Output})
	} else {
		log.SetLevel(logger.ParseLevel(cfg.Log.Level))
	}

	// Report fallback to standard output when an invalid legacy file path
	// could not be opened, so the panel does not claim file logging is active.
	if sink, ok := log.(interface{ GetOutput() io.Writer }); ok && sink.GetOutput() == os.Stdout {
		if cfg.Log.Output != "" && !strings.EqualFold(cfg.Log.Output, "stdout") {
			cfg.Log.UnavailableOutput = cfg.Log.Output
			log.Warn("log file unavailable, using stdout")
		}
		cfg.Log.Output = "stdout"
	}

	// Initialize log service
	logService := logservice.NewService(repos.Log, log, logservice.Config{
		DatabaseEnabled: cfg.Log.DatabaseEnabled,
		DatabaseLevel:   cfg.Log.DatabaseLevel,
		RetentionDays:   cfg.Log.RetentionDays,
		BufferSize:      cfg.Log.BufferSize,
		BatchSize:       cfg.Log.BatchSize,
		FlushInterval:   cfg.Log.FlushInterval,
	})

	// Prepare background-worker context, but do not start any worker until the
	// HTTP listener is bound successfully.
	cleanupCtx, cleanupCancel := context.WithCancel(context.Background())

	log.Info("log service initialized",
		logger.F("database_enabled", cfg.Log.DatabaseEnabled),
		logger.F("database_level", cfg.Log.DatabaseLevel),
		logger.F("retention_days", cfg.Log.RetentionDays),
	)

	// Initialize auth service
	authService := auth.NewService(auth.Config{
		JWTSecret:          cfg.Auth.JWTSecret,
		TokenExpiry:        cfg.Auth.TokenExpiry,
		RefreshTokenExpiry: cfg.Auth.RefreshTokenExpiry,
	}).WithUserRepository(repos.User)
	sessionStore, err := auth.NewDatabaseSessionStore(repos.DB())
	if err != nil {
		log.Error("failed to initialize authentication sessions", logger.F("error", err))
		os.Exit(1)
	}
	authService.WithSessionStore(sessionStore)

	// Ensure system roles exist
	if err := repos.Role.EnsureSystemRoles(context.Background()); err != nil {
		log.Error("failed to ensure system roles", logger.F("error", err))
		os.Exit(1)
	}

	// Ensure default admin user exists
	if err := ensureAdminUser(repos.User, authService, cfg, log); err != nil {
		log.Error("failed to ensure admin user", logger.F("error", err))
		os.Exit(1)
	}

	// Initialize proxy manager
	proxyManager := proxy.NewManager(repos.Proxy)

	// Register protocols
	proxyManager.RegisterProtocol(vmess.New())
	proxyManager.RegisterProtocol(vless.New())
	proxyManager.RegisterProtocol(trojan.New())
	proxyManager.RegisterProtocol(shadowsocks.New())

	// Create and start server
	srv := server.New(cfg, log, authService, proxyManager, repos, logService)

	endpoint := settings.PanelEndpoint(cfg.Server)
	startErr := endpoint.Validate()
	if startErr == nil {
		startErr = srv.Start()
	}
	recovered := false
	if startErr != nil {
		log.Error("panel listener failed", logger.Err(startErr))
		prior, ok := panelSettings.LastHealthyEndpoint(cleanupCtx)
		if !ok || prior == endpoint {
			cleanupCancel()
			os.Exit(1)
		}
		prior.Apply(&cfg.Server)
		cfg.Server.RecoveryNotice = "新监听配置未通过启动检查，已自动恢复上次正常配置。请核对监听地址、端口和证书。"
		srv = server.New(cfg, log, authService, proxyManager, repos, logService)
		if err := srv.Start(); err != nil {
			cleanupCancel()
			log.Error("previous listener failed", logger.Err(err))
			os.Exit(1)
		}
		recovered = true
		endpoint = prior
		log.Warn("restored last healthy panel endpoint")
	}
	if err := panelSettings.RecordEndpoint(cleanupCtx, endpoint, recovered); err != nil {
		log.Error("failed to persist healthy endpoint", logger.Err(err))
	}

	logService.StartCleanupScheduler(cleanupCtx)

	// Daily DB snapshot scheduler (SQLite only). Gated by VPANEL_BACKUP_ENABLED so ops
	// can opt out if they're running their own backup tooling (Litestream,
	// volume snapshots, etc.).
	if os.Getenv("VPANEL_BACKUP_ENABLED") != "0" && (cfg.Database.Driver == "" || strings.EqualFold(cfg.Database.Driver, "sqlite")) {
		retention := backup.RetentionDays()
		dbPath := os.Getenv("V_DB_PATH")
		if dbPath == "" {
			dbPath = cfg.Database.DSN
		}
		backup.New(dbPath, retention, 3, log).Start(cleanupCtx)
	}

	log.Info("server started",
		logger.F("address", fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)),
	)

	// Wait for shutdown signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	sig := <-quit

	log.Info("shutdown signal received", logger.F("signal", sig.String()))

	// Stop cleanup scheduler
	cleanupCancel()

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Stop(ctx); err != nil {
		log.Error("server shutdown error", logger.F("error", err))
		os.Exit(1)
	}

	// Close log service (flushes remaining logs)
	if err := logService.Close(); err != nil {
		log.Error("log service shutdown error", logger.F("error", err))
	}

	log.Info("server stopped gracefully")
}

const sqliteSchemaVersion = 1

func snapshotBeforeSQLiteMigration(db *database.Database) error {
	if db.DB().Dialector.Name() != "sqlite" {
		return nil
	}
	var current int
	if err := db.DB().Raw("PRAGMA user_version").Scan(&current).Error; err != nil {
		return err
	}
	if current >= sqliteSchemaVersion || !db.DB().Migrator().HasTable(&repository.User{}) {
		return nil
	}
	var databases []struct {
		Name string
		File string
	}
	if err := db.DB().Raw("PRAGMA database_list").Scan(&databases).Error; err != nil {
		return err
	}
	for _, attached := range databases {
		if attached.Name != "main" || attached.File == "" {
			continue
		}
		snapshot := filepath.Join(filepath.Dir(attached.File), "backups",
			fmt.Sprintf("pre-migration-v%d-%d.db", sqliteSchemaVersion, time.Now().UnixNano()))
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return backup.CreateRecoverySnapshot(ctx, attached.File, snapshot)
	}
	return nil
}

func markSQLiteSchemaVersion(db *database.Database) error {
	if db.DB().Dialector.Name() != "sqlite" {
		return nil
	}
	var current int
	if err := db.DB().Raw("PRAGMA user_version").Scan(&current).Error; err != nil || current >= sqliteSchemaVersion {
		return err
	}
	return db.DB().Exec(fmt.Sprintf("PRAGMA user_version = %d", sqliteSchemaVersion)).Error
}

func validateStartupArguments(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("unexpected positional argument; use -version to display version information")
	}
	return nil
}

// applyStartupOverridesFromSettings reads system settings persisted in the
// database (managed via the admin UI) and overrides matching fields on cfg.
// This is what makes admin UI changes to "panel port", "log retention", etc.
// actually take effect on the next restart. Only values the admin has
// explicitly written are applied — defaults still defer to config.yaml. We
// detect "explicitly set" by reading the raw key/value map and checking
// presence, which is how GetAll() differs from GetSystemSettings() (the
// latter overlays defaults and would clobber config.yaml on a fresh install).
func applyStartupOverridesFromSettings(cfg *config.Config, svc *settings.Service, log logger.Logger) {
	if cfg == nil || svc == nil {
		return
	}

	raw, err := svc.GetAll(context.Background())
	if err != nil {
		log.Warn("startup: failed to load settings overrides, using config.yaml only",
			logger.F("error", err),
		)
		return
	}

	// Override runtime config from settings DB. Admin can change panel_port,
	// panel_access_ip, log_*, timezone, panel_base_path from the UI; we read
	// them here at startup so the next "重启面板" picks up the new values.
	// config.yaml / env vars remain the fallback (only set fields override).
	//
	// Caveat for port/host changes under Docker: the container port mapping
	// in docker-compose.yml is external to the panel. Admin who changes
	// panel_port via UI is expected to also update the compose port mapping;
	// the UI warns about this explicitly.
	if v, ok := raw["panel_access_ip"]; ok {
		if ip := strings.TrimSpace(v); ip != "" {
			cfg.Server.Host = ip
		}
	}
	if v, ok := raw["panel_port"]; ok {
		if p := strings.TrimSpace(v); p != "" {
			var port int
			if _, perr := fmt.Sscanf(p, "%d", &port); perr == nil && port > 0 && port < 65536 {
				cfg.Server.Port = port
			}
		}
	}
	if v, ok := raw["public_url"]; ok {
		if publicURL, valid := normalizeStartupPublicURL(v); valid {
			cfg.Server.PublicURL = publicURL
		} else {
			log.Warn("startup: invalid public URL in settings, keeping config value",
				logger.F("public_url", v),
			)
		}
	}
	if v, ok := raw["cors_origins"]; ok {
		if origins, valid := normalizeStartupCORSOrigins(v); valid {
			cfg.Server.CORSOrigins = origins
		} else {
			log.Warn("startup: invalid CORS origins in settings, keeping config value",
				logger.F("cors_origins", v),
			)
		}
	}

	// TLS overrides — the UI owns these values once either key has been
	// written. Empty values intentionally clear config.yaml/env TLS paths so
	// an admin can disable panel HTTPS from the UI and have it take effect on
	// the next restart.
	certPath, certPathSet := raw["panel_cert_path"]
	keyPath, keyPathSet := raw["panel_key_path"]
	if certPathSet || keyPathSet {
		certPath = strings.TrimSpace(certPath)
		keyPath = strings.TrimSpace(keyPath)
		cfg.Server.TLSCert = ""
		cfg.Server.TLSKey = ""
		if (certPath == "") != (keyPath == "") {
			log.Warn("startup: incomplete panel TLS override in settings, disabling panel TLS",
				logger.F("cert_path_set", certPath != ""),
				logger.F("key_path_set", keyPath != ""),
			)
			certPath = ""
			keyPath = ""
		}
		if certPath == "" || keyPath == "" {
			certPath = ""
			keyPath = ""
		}
	}
	if certPath != "" && keyPath != "" {
		cfg.Server.TLSCert = certPath
		cfg.Server.TLSKey = keyPath

		// When TLS is enabled by the admin via UI ("应用并保存"), automatically
		// upgrade PublicURL and CORS allowlist entries from http:// to https://
		// so that generated links (subscription URLs, password reset emails,
		// invite links) and CORS checks match the actual served scheme. This
		// removes the foot-gun of admin enabling HTTPS in UI but still serving
		// http:// links because .env was never touched.
		//
		// Reverse-proxy deployments (proxy terminates TLS, panel speaks HTTP
		// internally) are not affected: in those, panel_cert_path stays empty.
		if upgraded := upgradeURLToHTTPS(cfg.Server.PublicURL); upgraded != cfg.Server.PublicURL {
			log.Info("startup: PublicURL upgraded to https due to TLS being enabled",
				logger.F("before", cfg.Server.PublicURL),
				logger.F("after", upgraded))
			cfg.Server.PublicURL = upgraded
		}
		for i, o := range cfg.Server.CORSOrigins {
			cfg.Server.CORSOrigins[i] = upgradeURLToHTTPS(o)
		}
	}

	if v, ok := raw["log_level"]; ok && strings.TrimSpace(v) != "" {
		cfg.Log.Level = strings.TrimSpace(v)
	}
	if v, ok := raw["log_retention_days"]; ok && strings.TrimSpace(v) != "" {
		var days int
		if _, perr := fmt.Sscanf(v, "%d", &days); perr == nil && days > 0 {
			cfg.Log.RetentionDays = days
		}
	}
	if v, ok := raw["log_path"]; ok {
		if p := strings.TrimSpace(v); p != "" {
			cfg.Log.Output = p
		}
	}

	if v, ok := raw["timezone"]; ok {
		tz := strings.TrimSpace(v)
		if tz != "" {
			if loc, locErr := time.LoadLocation(tz); locErr == nil {
				time.Local = loc
				_ = os.Setenv("TZ", tz)
			} else {
				log.Warn("startup: invalid timezone in settings, keeping previous",
					logger.F("timezone", tz),
					logger.F("error", locErr),
				)
			}
		}
	}

	// Panel base path (e.g. "/vpanel") — mounts the entire UI + API under
	// this prefix. Useful for reverse-proxy scenarios where the proxy does
	// NOT strip the prefix. Normalize so downstream consumers see either
	// "" or a leading-slash, no-trailing-slash form. An explicit "/" in the
	// settings table clears any config.yaml/env prefix.
	if v, ok := raw["panel_base_path"]; ok {
		bp, bpOK := normalizeStartupBasePath(v)
		if !bpOK {
			log.Warn("startup: invalid panel base path in settings, keeping config value",
				logger.F("panel_base_path", v),
			)
		} else {
			cfg.Server.BasePath = bp
		}
	}

	settings.ApplyCloudflareProcessEnv(
		raw["cloudflare_api_token"],
		raw["cloudflare_zone_id"],
		raw["cloudflare_account_id"],
	)
}

func normalizeStartupBasePath(value string) (string, bool) {
	basePath := strings.TrimSpace(value)
	if basePath == "" || basePath == "/" {
		return "", true
	}
	if strings.Contains(basePath, "://") || strings.ContainsAny(basePath, " \t\r\n?#") {
		return "", false
	}
	if !strings.HasPrefix(basePath, "/") {
		basePath = "/" + basePath
	}
	basePath = strings.TrimRight(basePath, "/")
	if basePath == "" || basePath == "/" {
		return "", true
	}
	if strings.ContainsAny(basePath, "*:\\%") || strings.Contains("/"+basePath+"/", "/../") || strings.Contains("/"+basePath+"/", "/./") || strings.Contains(basePath, "//") {
		return "", false
	}
	return basePath, true
}

func normalizeStartupPublicURL(value string) (string, bool) {
	raw := strings.TrimSpace(value)
	if raw == "" {
		return "", true
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", false
	}
	if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return "", false
	}
	if parsed.Path != "" && parsed.Path != "/" {
		return "", false
	}
	return parsed.Scheme + "://" + parsed.Host, true
}

func normalizeStartupCORSOrigins(value string) ([]string, bool) {
	raw := strings.ReplaceAll(value, "\n", ",")
	parts := strings.Split(raw, ",")
	origins := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, part := range parts {
		origin := strings.TrimSpace(part)
		if origin == "" {
			continue
		}
		if origin == "*" {
			if _, ok := seen[origin]; !ok {
				seen[origin] = struct{}{}
				origins = append(origins, origin)
			}
			continue
		}
		normalized, ok := normalizeStartupPublicURL(origin)
		if !ok {
			return nil, false
		}
		if _, exists := seen[normalized]; exists {
			continue
		}
		seen[normalized] = struct{}{}
		origins = append(origins, normalized)
	}
	return origins, true
}

// ensureAdminUser creates the default admin user if it doesn't exist.
// Existing credentials are owned by the user, not by bootstrap configuration.
func ensureAdminUser(userRepo repository.UserRepository, authService *auth.Service, cfg *config.Config, log logger.Logger) error {
	ctx := context.Background()

	// Check if admin user exists
	_, err := userRepo.GetByUsername(ctx, cfg.Auth.AdminUsername)
	if err == nil {
		log.Info("admin user already exists", logger.F("username", cfg.Auth.AdminUsername))
		return nil
	}
	if !pkgerrors.IsNotFound(err) {
		return fmt.Errorf("lookup admin user: %w", err)
	}
	passwordHash, err := authService.HashPassword(cfg.Auth.AdminPassword)
	if err != nil {
		return fmt.Errorf("failed to hash admin password: %w", err)
	}

	// Create admin user
	adminUser := &repository.User{
		Username:     cfg.Auth.AdminUsername,
		PasswordHash: passwordHash,
		Email:        "",
		DisplayName:  "系统管理员", // Set default display name
		Role:         "admin",
		Enabled:      true,
	}

	if err := userRepo.Create(ctx, adminUser); err != nil {
		return fmt.Errorf("failed to create admin user: %w", err)
	}

	log.Info("admin user created", logger.F("username", cfg.Auth.AdminUsername))
	return nil
}

// upgradeURLToHTTPS rewrites a URL's scheme from http:// to https:// while
// keeping the rest of the URL intact. Empty / non-http inputs are returned
// unchanged. Used by applyStartupOverridesFromSettings so admin doesn't
// have to keep .env in sync with the UI "应用证书" action.
func upgradeURLToHTTPS(u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return u
	}
	if strings.HasPrefix(u, "http://") {
		return "https://" + strings.TrimPrefix(u, "http://")
	}
	return u
}
