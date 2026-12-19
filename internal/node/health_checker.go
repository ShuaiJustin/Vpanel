// Package node provides node management functionality for multi-server management.
package node

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/http/httptrace"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"v/internal/database/repository"
	"v/internal/logger"
	"v/internal/notification"
	proxylib "v/internal/proxy"
	apperrors "v/pkg/errors"
)

// HealthCheckConfig holds configuration for the health checker.
type HealthCheckConfig struct {
	// Interval is the time between health checks (default: 30 seconds)
	Interval time.Duration
	// Timeout is the timeout for each health check (default: 10 seconds)
	Timeout time.Duration
	// UnhealthyThreshold is the number of consecutive failures before marking unhealthy
	UnhealthyThreshold int
	// HealthyThreshold is the number of consecutive successes before marking healthy
	HealthyThreshold int
	// RetentionDays is how many days to keep health check history
	RetentionDays int
	// MaxConcurrentChecks is the maximum number of concurrent health checks (default: 10)
	MaxConcurrentChecks int
}

// DefaultHealthCheckConfig returns the default health check configuration.
func DefaultHealthCheckConfig() *HealthCheckConfig {
	return &HealthCheckConfig{
		Interval:            30 * time.Second,
		Timeout:             10 * time.Second,
		UnhealthyThreshold:  3,
		HealthyThreshold:    5,
		RetentionDays:       7,
		MaxConcurrentChecks: 10,
	}
}

// HealthCheckResult represents the result of a health check.
type HealthCheckResult struct {
	NodeID         int64
	Status         string // healthy, unhealthy
	TCPOk          bool
	APIOk          bool
	XrayOk         bool
	Latency        int // milliseconds
	Message        string
	CheckedAt      time.Time
	degraded       bool
	qualitySampled bool
	syncGrace      bool
}

type certificateHealth struct {
	Message string
	Failed  bool
}

// HealthChecker performs periodic health checks on nodes.
type HealthChecker struct {
	// config is accessed concurrently by check goroutines and updated via
	// UpdateConfig; it must only be read through Load().
	config          atomic.Pointer[HealthCheckConfig]
	nodeRepo        repository.NodeRepository
	proxyRepo       repository.ProxyRepository
	certRepo        repository.CertificateRepository
	healthCheckRepo repository.HealthCheckRepository
	logger          logger.Logger
	httpClient      *http.Client
	notificationSvc *notification.Service

	// State tracking for consecutive failures/successes
	qualityWarnings      map[int64]qualityWindow
	consecutiveFailures  map[int64]int
	consecutiveSuccesses map[int64]int
	stateMu              sync.RWMutex
	pendingSince         map[int64]time.Time
	probeCursor          map[int64]int
	probeFailures        map[int64]map[int64]bool

	// Control
	ctx       context.Context
	cancel    context.CancelFunc
	configCh  chan struct{}
	wg        sync.WaitGroup
	running   bool
	runningMu sync.Mutex

	// Notification callback
	onStatusChange func(nodeID int64, oldStatus, newStatus string)

	// userAccessCheck mirrors the config generator's entitlement filter.
	userAccessCheck func(ctx context.Context, userID int64) error

	startedAt time.Time
}

const (
	// Agents report every 30s; ten missed reports mean the agent stopped talking
	// to the panel even if its port still answers.
	agentSilenceThreshold = 5 * time.Minute
	// After a panel restart agents reconnect with a backoff of up to 5 minutes,
	// so silence is only judged once they have had time to come back.
	agentSilenceStartupGrace = 10 * time.Minute
)

// agentSilent reports whether the node's agent stopped reporting. Such a node
// keeps serving its last config: users who lost access stay connected, new
// users cannot connect, and none of its traffic is billed.
func (hc *HealthChecker) agentSilent(node *repository.Node, now time.Time) bool {
	if hc.startedAt.IsZero() || now.Sub(hc.startedAt) < agentSilenceStartupGrace {
		return false
	}
	return node.LastSeenAt == nil || now.Sub(*node.LastSeenAt) > agentSilenceThreshold
}

// NewHealthChecker creates a new health checker.
func NewHealthChecker(
	config *HealthCheckConfig,
	nodeRepo repository.NodeRepository,
	proxyRepo repository.ProxyRepository,
	certRepo repository.CertificateRepository,
	healthCheckRepo repository.HealthCheckRepository,
	log logger.Logger,
) *HealthChecker {
	if config == nil {
		config = DefaultHealthCheckConfig()
	}

	hc := &HealthChecker{
		nodeRepo:             nodeRepo,
		proxyRepo:            proxyRepo,
		certRepo:             certRepo,
		healthCheckRepo:      healthCheckRepo,
		logger:               log,
		httpClient:           &http.Client{Timeout: config.Timeout},
		qualityWarnings:      make(map[int64]qualityWindow),
		consecutiveFailures:  make(map[int64]int),
		consecutiveSuccesses: make(map[int64]int),
		pendingSince:         make(map[int64]time.Time),
		probeCursor:          make(map[int64]int),
		probeFailures:        make(map[int64]map[int64]bool),
		configCh:             make(chan struct{}, 1),
	}
	hc.config.Store(config)
	return hc
}

// SetOnStatusChange sets the callback for node status changes.
func (hc *HealthChecker) SetOnStatusChange(callback func(nodeID int64, oldStatus, newStatus string)) {
	hc.onStatusChange = callback
}

// SetNotificationService sets the notification service for sending alerts.
func (hc *HealthChecker) SetNotificationService(svc *notification.Service) {
	hc.notificationSvc = svc
}

// Start starts the health checker.
func (hc *HealthChecker) Start(ctx context.Context) error {
	hc.runningMu.Lock()
	defer hc.runningMu.Unlock()

	if hc.running {
		return fmt.Errorf("health checker is already running")
	}

	hc.ctx, hc.cancel = context.WithCancel(ctx)
	hc.running = true
	hc.startedAt = time.Now()

	hc.wg.Add(1)
	go hc.runLoop()

	cfg := hc.config.Load()
	hc.logger.Info("Health checker started",
		logger.F("interval", cfg.Interval.String()),
		logger.F("unhealthy_threshold", cfg.UnhealthyThreshold),
		logger.F("healthy_threshold", cfg.HealthyThreshold))

	return nil
}

// Stop stops the health checker.
func (hc *HealthChecker) Stop(ctx context.Context) error {
	hc.runningMu.Lock()
	if !hc.running {
		hc.runningMu.Unlock()
		return nil
	}
	hc.cancel()
	hc.running = false
	hc.runningMu.Unlock()

	// Wait for goroutine to finish with timeout
	done := make(chan struct{})
	go func() {
		hc.wg.Wait()
		close(done)
	}()

	select {
	case <-done:
		hc.logger.Info("Health checker stopped")
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// IsRunning returns whether the health checker is running.
func (hc *HealthChecker) IsRunning() bool {
	hc.runningMu.Lock()
	defer hc.runningMu.Unlock()
	return hc.running
}

// runLoop is the main loop that performs periodic health checks.
func (hc *HealthChecker) runLoop() {
	defer hc.wg.Done()

	ticker := time.NewTicker(hc.config.Load().Interval)
	defer ticker.Stop()

	// Run initial check immediately
	hc.checkAllNodes()

	for {
		select {
		case <-hc.ctx.Done():
			return
		case <-hc.configCh:
			if interval := hc.config.Load().Interval; interval > 0 {
				ticker.Reset(interval)
			}
		case <-ticker.C:
			hc.checkAllNodes()
		}
	}
}

// checkAllNodes performs health checks on all registered nodes.
// Uses a worker pool to limit concurrent checks and prevent resource exhaustion.
func (hc *HealthChecker) checkAllNodes() {
	nodes, err := hc.nodeRepo.List(hc.ctx, nil)
	if err != nil {
		hc.logger.Error("Failed to list nodes for health check", logger.Err(err))
		return
	}

	if len(nodes) == 0 {
		return
	}

	// Create a semaphore to limit concurrent checks
	maxConcurrent := hc.config.Load().MaxConcurrentChecks
	if maxConcurrent <= 0 {
		maxConcurrent = 10 // Default fallback
	}

	sem := make(chan struct{}, maxConcurrent)
	var wg sync.WaitGroup

	hc.logger.Debug("Starting health checks",
		logger.F("node_count", len(nodes)),
		logger.F("max_concurrent", maxConcurrent))

	for _, node := range nodes {
		wg.Add(1)

		// Acquire semaphore
		select {
		case sem <- struct{}{}:
			// Got a slot, proceed
		case <-hc.ctx.Done():
			// Context cancelled, stop spawning new checks
			wg.Done()
			continue
		}

		go func(n *repository.Node) {
			defer wg.Done()
			defer func() { <-sem }() // Release semaphore

			// Check for context cancellation
			select {
			case <-hc.ctx.Done():
				return
			default:
				hc.checkNode(n)
			}
		}(node)
	}

	wg.Wait()
	hc.flushQuality(time.Now())

	// Cleanup old health check records
	hc.cleanupOldRecords()
}

// checkNode performs a health check on a single node.
func (hc *HealthChecker) checkNode(node *repository.Node) {
	result := hc.performCheck(node)

	// Save health check record
	check := &repository.HealthCheck{
		NodeID:    node.ID,
		Status:    result.Status,
		Latency:   result.Latency,
		Message:   result.Message,
		TCPOk:     result.TCPOk,
		APIOk:     result.APIOk,
		XrayOk:    result.XrayOk,
		CheckedAt: result.CheckedAt,
	}

	if err := hc.healthCheckRepo.Create(hc.ctx, check); err != nil {
		hc.logger.Error("Failed to save health check record",
			logger.Err(err),
			logger.F("node_id", node.ID))
	}

	// Update consecutive counters and handle status transitions
	hc.handleCheckResult(node, result)
}

// performCheck performs the actual health check on a node.
func (hc *HealthChecker) performCheck(node *repository.Node) *HealthCheckResult {
	result := &HealthCheckResult{
		NodeID:    node.ID,
		CheckedAt: time.Now(),
	}

	tcpStart := time.Now()
	result.TCPOk = hc.checkTCP(node.Address, node.Port)
	result.Latency = int(time.Since(tcpStart).Milliseconds())
	if !result.TCPOk {
		result.Latency = -1
	}

	// Check API responsiveness
	if result.TCPOk {
		result.APIOk = hc.checkAPI(node.Address, node.Port)
	}

	// Check Xray status (via API)
	if result.APIOk {
		result.XrayOk = hc.checkXray(node.Address, node.Port)
	}

	// Check certificate expiration if node has a certificate
	certHealth := hc.checkCertificateExpiration(node)
	heartbeatHealthy := shouldTrustRecentHeartbeat(node, hc.config.Load().Interval, time.Now())
	// A missing agent and stale heartbeat already rule out recovery.
	// Keep the bounded dual-stack quality probes below, without serial port retries.
	var proxyHealth sampledProxyEndpointHealth
	if result.TCPOk || heartbeatHealthy || node.Status != repository.NodeStatusUnhealthy {
		proxyHealth = hc.checkReachableProxyEndpoint(node)
	}
	pendingGrace := hc.pendingSyncWithinGrace(node, time.Now())

	if nodeTrafficLimitExceeded(node) {
		result.Status = repository.HealthCheckStatusFailed
		result.Message = "Node traffic limit exceeded"
	} else if result.TCPOk && result.APIOk && hc.agentSilent(node, time.Now()) {
		result.Status = repository.HealthCheckStatusFailed
		result.Message = "Agent 端口可达，但已超过 5 分钟未向面板上报心跳：该节点的配置下发与流量统计已停止，请检查节点 Token 或重启 vpanel-agent"
	} else if sampledProxyEndpointHasTLSFailure(proxyHealth) {
		result.Status = repository.HealthCheckStatusFailed
		result.Message = sampledProxyEndpointTLSFailureMessage(proxyHealth)
	} else if result.TCPOk && result.APIOk && result.XrayOk && pendingGrace && shouldDeferProxyEndpointFailureForConfigSync(node, proxyHealth) {
		// Determine overall status
		result.Status = repository.HealthCheckStatusSuccess
		result.syncGrace = true
		result.Message = sampledProxyEndpointConfigPendingMessage(proxyHealth)
	} else if result.TCPOk && result.APIOk && result.XrayOk && sampledProxyEndpointsHealthyForPrimary(proxyHealth) {
		result.Status = repository.HealthCheckStatusSuccess
		result.Message = "All checks passed"
	} else if result.TCPOk && result.APIOk && result.XrayOk && proxyHealth.HasSampled && !proxyHealth.AllReachable {
		if proxyHealth.AnyReachable {
			result.Status = repository.HealthCheckStatusFailed
			result.Message = sampledProxyEndpointWarningMessage(proxyHealth)
		} else {
			result.Status = repository.HealthCheckStatusFailed
			result.Message = sampledProxyEndpointFailureMessage(proxyHealth)
		}
	} else if shouldAcceptHeartbeatFallback(heartbeatHealthy, proxyHealth.HasSampled, proxyHealth.AllReachable) {
		result.Status = repository.HealthCheckStatusSuccess
		result.Message = heartbeatFallbackMessage(proxyHealth.HasSampled)
	} else {
		result.Status = repository.HealthCheckStatusFailed
		if heartbeatHealthy && proxyHealth.HasSampled && !proxyHealth.AnyReachable {
			result.Message = "Recent heartbeat confirms Xray is running, but sampled proxy endpoints are unreachable from the panel"
		} else {
			result.Message = hc.buildFailureMessage(result)
		}
	}

	applyCertificateHealth(result, certHealth)
	hc.applyNetworkQuality(node, result)

	return result
}

// probeContext returns an active context for probes. When the background
// checker is stopped or not started yet, manual checks still succeed using
// context.Background() instead of failing with context.Canceled.
func (hc *HealthChecker) probeContext() context.Context {
	if hc != nil && hc.ctx != nil && hc.ctx.Err() == nil {
		return hc.ctx
	}
	return context.Background()
}

// Probe actual proxy TCP handshakes, not the agent's self-reported latency.
// This measures connection failure/slow rate, not ICMP packet loss.
func (hc *HealthChecker) applyNetworkQuality(node *repository.Node, result *HealthCheckResult) {
	if hc.proxyRepo == nil {
		return
	}
	ctx := hc.probeContext()
	proxies, err := hc.proxyRepo.GetByNodeID(ctx, node.ID)
	if err != nil {
		return
	}
	var target *repository.Proxy
	for _, p := range proxies {
		if p != nil && p.Enabled && p.Port > 0 && !hc.ownerDenied(ctx, p) {
			target = p
			break
		}
	}
	if target == nil {
		return
	}
	host := resolveHealthCheckProxyHost(node, target)
	if host == "" {
		return
	}
	address := net.JoinHostPort(host, strconv.Itoa(proxylib.ResolveServerPort(target.Port, target.Settings)))
	network := "tcp"
	v6 := proxylib.DualStackIPv6(node, target, host)
	var v6probe chan int
	if v6 != "" {
		network = "tcp4"
		v6probe = make(chan int, 3)
		for i := 0; i < 3; i++ {
			go func(delay time.Duration) {
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					v6probe <- -1
					return
				}
				start := time.Now()
				conn, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, "tcp6", net.JoinHostPort(v6, strconv.Itoa(target.Port)))
				if err != nil {
					v6probe <- -1
					return
				}
				conn.Close()
				v6probe <- max(1, int(time.Since(start).Milliseconds()))
			}(time.Duration(i) * 250 * time.Millisecond)
		}
	}
	const samples = 5
	type sample struct {
		ms, dns   int
		dnsFailed bool
	}
	durations := make(chan sample, samples)
	for i := 0; i < samples; i++ {
		go func() {
			start := time.Now()
			probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
			defer cancel()
			var d sample
			probeCtx = httptrace.WithClientTrace(probeCtx, &httptrace.ClientTrace{
				DNSDone: func(info httptrace.DNSDoneInfo) {
					d.dns = int(time.Since(start).Milliseconds())
					d.dnsFailed = info.Err != nil
				},
			})
			conn, err := (&net.Dialer{}).DialContext(probeCtx, network, address)
			if err != nil {
				d.ms = -1
				durations <- d
				return
			}
			conn.Close()
			ms := int(time.Since(start).Milliseconds()) - d.dns
			if ms < 1 {
				ms = 1
			}
			d.ms = ms
			durations <- d
		}()
	}
	values := make([]int, 0, samples)
	failed, slow, dnsErrors, dnsMax := 0, 0, 0, 0
	for i := 0; i < samples; i++ {
		d := <-durations
		dnsMax = max(dnsMax, d.dns)
		if d.dnsFailed {
			dnsErrors++
			continue
		}
		ms := d.ms
		if ms < 0 {
			failed++
			continue
		}
		values = append(values, ms)
		if ms >= 1000 {
			slow++
		}
	}
	result.Latency = -1
	if len(values) > 0 {
		sort.Ints(values)
		result.Latency = values[len(values)/2]
	}
	if net.ParseIP(host) == nil {
		result.Message += fmt.Sprintf("; DNS最大耗时 %dms，解析失败 %d/%d", dnsMax, dnsErrors, samples)
		result.degraded = dnsMax >= 1000 || dnsErrors > 0
	}
	if count := samples - dnsErrors; count > 0 {
		result.Message += fmt.Sprintf("; 线路探测 %s：TCP失败率 %d%%，慢连接率 %d%%，样本 %d，延迟 %dms（面板视角，非ICMP丢包率）", address, failed*100/count, slow*100/count, count, result.Latency)
	} else {
		result.Message += "; DNS解析失败，未执行TCP连接"
	}
	pingCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	output, _ := exec.CommandContext(pingCtx, "ping", "-n", "-c", "10", "-i", "0.2", "-W", "1", node.Address).CombinedOutput()
	if match := packetLossPattern.FindSubmatch(output); len(match) == 2 {
		loss, _ := strconv.ParseFloat(string(match[1]), 64)
		result.Message += fmt.Sprintf("; ICMP丢包率 %.0f%%（10包）", loss)
	} else {
		result.Message += "; ICMP丢包率未测得"
	}
	v6Reachable := false
	if v6probe != nil {
		ms, bad := summarizeIPv6([]int{<-v6probe, <-v6probe, <-v6probe})
		v6Reachable = ms > 0
		if ms < 0 {
			result.Message += "; IPv6 TCP 探测失败"
		} else {
			result.Message += fmt.Sprintf("; IPv6 TCP %dms", ms)
		}
		result.Message += fmt.Sprintf("（慢或失败 %d/3）", bad)
		result.degraded = result.degraded || bad >= 2
		if ms > 0 && failed >= 3 && result.Status == repository.HealthCheckStatusSuccess {
			result.Message += "; IPv4 异常，IPv6 可用"
			result.degraded = true
			result.Latency = ms
		}
	}
	result.qualitySampled = true
	recordTCPProbeQuality(result, failed, slow)
	// Concurrent dials can share one DNS lookup. Leave DNS-only outages
	// to the primary checks and warn separately on persistent resolver issues.
	if failed >= 3 && !result.syncGrace && !v6Reachable {
		result.Status = repository.HealthCheckStatusFailed
		result.Message = strings.Replace(result.Message, "All checks passed", "代理线路探测失败", 1)
	} else if result.degraded {
		result.Message = strings.Replace(result.Message, "All checks passed", "主服务可用，线路质量异常", 1)
	}
}

func recordTCPProbeQuality(result *HealthCheckResult, failed, slow int) {
	result.degraded = result.degraded || slow >= 3 || failed >= 2
	if slow >= 3 {
		result.Message += "; TCP 慢连接偏多"
	}
	if failed < 2 {
		return
	}
	result.Message += fmt.Sprintf("; TCP探测失败 %d次", failed)
}

var packetLossPattern = regexp.MustCompile(`([0-9.]+)% packet loss`)

// Heartbeats update Node.UpdatedAt, so track the beginning of pending separately.
func (hc *HealthChecker) pendingSyncWithinGrace(node *repository.Node, now time.Time) bool {
	hc.stateMu.Lock()
	defer hc.stateMu.Unlock()
	if node.SyncStatus != repository.NodeSyncStatusPending {
		delete(hc.pendingSince, node.ID)
		return false
	}
	since, exists := hc.pendingSince[node.ID]
	if !exists {
		hc.pendingSince[node.ID] = now
		return true
	}
	return now.Sub(since) < 2*time.Minute
}

func applyCertificateHealth(result *HealthCheckResult, health certificateHealth) {
	if result == nil || health.Message == "" {
		return
	}

	if health.Failed {
		if result.Status == repository.HealthCheckStatusSuccess || result.Message == "" {
			result.Message = health.Message
		} else {
			result.Message = fmt.Sprintf("%s. %s", result.Message, health.Message)
		}
		result.Status = repository.HealthCheckStatusFailed
		return
	}

	if result.Message == "" {
		result.Message = health.Message
	} else {
		result.Message = fmt.Sprintf("%s. %s", result.Message, health.Message)
	}
}

func shouldDeferProxyEndpointFailureForConfigSync(node *repository.Node, proxyHealth sampledProxyEndpointHealth) bool {
	if node == nil || node.SyncStatus != repository.NodeSyncStatusPending {
		return false
	}
	return proxyHealth.HasSampled && !proxyHealth.AnyReachable && !proxyHealth.TLSFailure
}

type sampledProxyEndpointHealth struct {
	HasSampled             bool
	AnyReachable           bool
	AllReachable           bool
	CheckedCount           int
	FirstUnreachableTarget string
	FirstFailureReason     string
	TLSFailure             bool
}

func sampledProxyEndpointHasTLSFailure(proxyHealth sampledProxyEndpointHealth) bool {
	return proxyHealth.HasSampled && proxyHealth.TLSFailure
}

func sampledProxyEndpointsHealthyForPrimary(proxyHealth sampledProxyEndpointHealth) bool {
	return !proxyHealth.HasSampled || proxyHealth.AllReachable
}

func sampledProxyEndpointFailureMessage(proxyHealth sampledProxyEndpointHealth) string {
	if proxyHealth.FirstUnreachableTarget != "" {
		return formatSampledProxyEndpointFailure(
			"Agent and Xray checks passed, but sampled proxy endpoint %s is unhealthy from the panel: %s",
			proxyHealth,
		)
	}
	return "Agent and Xray checks passed, but sampled proxy endpoints are unreachable from the panel"
}

func sampledProxyEndpointTLSFailureMessage(proxyHealth sampledProxyEndpointHealth) string {
	if proxyHealth.FirstUnreachableTarget != "" {
		return formatSampledProxyEndpointFailure(
			"Sampled TLS proxy endpoint %s is unhealthy: %s",
			proxyHealth,
		)
	}
	return "A sampled TLS proxy endpoint is unhealthy"
}

func sampledProxyEndpointConfigPendingMessage(proxyHealth sampledProxyEndpointHealth) string {
	if proxyHealth.FirstUnreachableTarget != "" {
		return fmt.Sprintf("配置同步未完成，代理端口 %s 暂未从面板侧连通；等待 Agent 同步并重启 Xray 后复查", proxyHealth.FirstUnreachableTarget)
	}
	return "配置同步未完成，代理端口暂未从面板侧连通；等待 Agent 同步并重启 Xray 后复查"
}

func sampledProxyEndpointWarningMessage(proxyHealth sampledProxyEndpointHealth) string {
	if proxyHealth.FirstUnreachableTarget != "" {
		return formatSampledProxyEndpointFailure(
			"Agent and Xray checks passed, but sampled proxy endpoint %s is unhealthy while at least one sampled proxy endpoint is reachable: %s",
			proxyHealth,
		)
	}
	return "Agent and Xray checks passed, but some sampled proxy endpoints are unreachable"
}

func formatSampledProxyEndpointFailure(format string, health sampledProxyEndpointHealth) string {
	reason := strings.TrimSpace(health.FirstFailureReason)
	if reason == "" {
		reason = "connection failed"
	}
	return fmt.Sprintf(format, health.FirstUnreachableTarget, reason)
}

// checkTCP checks TCP connectivity to the node.
func (hc *HealthChecker) checkTCP(address string, port int) bool {
	addr := net.JoinHostPort(address, strconv.Itoa(port))
	conn, err := net.DialTimeout("tcp", addr, hc.config.Load().Timeout)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// checkAPI checks the node agent API responsiveness.
func (hc *HealthChecker) checkAPI(address string, port int) bool {
	url := "http://" + net.JoinHostPort(address, strconv.Itoa(port)) + "/health"
	return hc.probeGet(url)
}

// checkXray checks the Xray process status via the node agent.
func (hc *HealthChecker) checkXray(address string, port int) bool {
	url := "http://" + net.JoinHostPort(address, strconv.Itoa(port)) + "/xray/status"
	return hc.probeGet(url)
}

// probeGet performs a GET request with a per-request timeout taken from the
// current config. The timeout is applied via the request context instead of
// mutating the shared http.Client, which would race in-flight requests.
func (hc *HealthChecker) probeGet(url string) bool {
	timeout := 30 * time.Second
	if cfg := hc.config.Load(); cfg != nil && cfg.Timeout > 0 {
		timeout = cfg.Timeout
	}
	ctx := hc.probeContext()
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	resp, err := hc.httpClient.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func shouldTrustRecentHeartbeat(node *repository.Node, interval time.Duration, now time.Time) bool {
	if node == nil || node.LastSeenAt == nil || !node.XrayRunning {
		return false
	}

	freshnessWindow := interval * 2
	if freshnessWindow <= 0 {
		freshnessWindow = time.Minute
	}

	return now.Sub(*node.LastSeenAt) <= freshnessWindow
}

func shouldAcceptHeartbeatFallback(heartbeatHealthy, hasSampledProxy, proxyReachable bool) bool {
	if !heartbeatHealthy {
		return false
	}
	if !hasSampledProxy {
		return true
	}
	return proxyReachable
}

func heartbeatFallbackMessage(hasSampledProxy bool) string {
	if hasSampledProxy {
		return "Recent heartbeat confirms Xray is running and at least one sampled proxy endpoint is reachable"
	}
	return "Recent heartbeat confirms Xray is running"
}

// SetUserAccessCheck makes the checker probe only ports the node is told to
// open. Pass the same check the config generator uses.
func (hc *HealthChecker) SetUserAccessCheck(check func(ctx context.Context, userID int64) error) {
	hc.userAccessCheck = check
}

// ownerDenied reports whether the proxy's owner is left out of the node's
// generated config. An over-quota, paused or expired user keeps their proxy
// rows while the generator drops their inbounds, so those ports are closed on
// purpose; counting them as failures marked every node of such a user unhealthy.
// Asked per probed proxy, so a check costs at most a few entitlement lookups.
func (hc *HealthChecker) ownerDenied(ctx context.Context, p *repository.Proxy) bool {
	if hc.userAccessCheck == nil || p == nil || p.UserID <= 0 {
		return false
	}
	return apperrors.IsForbidden(hc.userAccessCheck(ctx, p.UserID))
}

func (hc *HealthChecker) checkReachableProxyEndpoint(node *repository.Node) sampledProxyEndpointHealth {
	if hc == nil || hc.proxyRepo == nil || node == nil || node.ID <= 0 {
		return sampledProxyEndpointHealth{}
	}

	ctx := hc.probeContext()

	proxies, err := hc.proxyRepo.GetByNodeID(ctx, node.ID)
	if err != nil {
		hc.logger.Warn("Failed to load node proxies during heartbeat fallback health check",
			logger.Err(err),
			logger.F("node_id", node.ID))
		return sampledProxyEndpointHealth{}
	}
	if len(proxies) == 0 {
		return sampledProxyEndpointHealth{}
	}

	checkedTargets := map[string]struct{}{}
	health := sampledProxyEndpointHealth{AllReachable: true}
	const maxSampledProxyTargets = 3
	// Ports closed on purpose are skipped below; draw again so they do not use
	// up the sample. Four rounds bound a check to twelve entitlement lookups.
	const maxSampleRounds = 4
	allProxies := proxies

	for round := 0; round < maxSampleRounds && health.CheckedCount < maxSampledProxyTargets; round++ {
		// Rotate healthy targets and keep failures in the sample until they recover,
		// so an intermittent sampling window cannot reset consecutive failures.
		hc.stateMu.Lock()
		proxies, hc.probeCursor[node.ID] = selectProxySample(allProxies, hc.probeFailures[node.ID], hc.probeCursor[node.ID])
		hc.stateMu.Unlock()
		hc.probeSample(ctx, node, proxies, checkedTargets, &health, maxSampledProxyTargets)
		if len(allProxies) <= len(checkedTargets) {
			break
		}
	}

	health.HasSampled = health.CheckedCount > 0
	if !health.HasSampled {
		health.AllReachable = false
	}
	return health
}

func (hc *HealthChecker) probeSample(ctx context.Context, node *repository.Node, proxies []*repository.Proxy, checkedTargets map[string]struct{}, health *sampledProxyEndpointHealth, maxSampledProxyTargets int) {
	for _, proxyModel := range proxies {
		if proxyModel == nil || proxyModel.Port <= 0 {
			continue
		}
		host := resolveHealthCheckProxyHost(node, proxyModel)
		if host == "" {
			continue
		}
		target := net.JoinHostPort(host, strconv.Itoa(proxylib.ResolveServerPort(proxyModel.Port, proxyModel.Settings)))
		if _, exists := checkedTargets[target]; exists {
			continue
		}
		checkedTargets[target] = struct{}{}
		if hc.ownerDenied(ctx, proxyModel) {
			// Closed on purpose: neither a failure nor worth keeping pinned.
			hc.stateMu.Lock()
			delete(hc.probeFailures[node.ID], proxyModel.ID)
			hc.stateMu.Unlock()
			continue
		}
		health.CheckedCount++
		endpointHealth := hc.checkProxyEndpoint(node, proxyModel, host)
		if !endpointHealth.Reachable && !endpointHealth.TLSFailure {
			if alternate := proxylib.DualStackIPv6(node, proxyModel, host); alternate != "" {
				endpointHealth = hc.checkProxyEndpoint(node, proxyModel, alternate)
			}
		}
		hc.stateMu.Lock()
		if hc.probeFailures[node.ID] == nil {
			hc.probeFailures[node.ID] = make(map[int64]bool)
		}
		if endpointHealth.Reachable {
			delete(hc.probeFailures[node.ID], proxyModel.ID)
		} else {
			hc.probeFailures[node.ID][proxyModel.ID] = true
		}
		hc.stateMu.Unlock()
		if endpointHealth.Reachable {
			health.AnyReachable = true
		} else {
			health.AllReachable = false
			if endpointHealth.TLSFailure {
				health.TLSFailure = true
			}
			if health.FirstUnreachableTarget == "" {
				health.FirstUnreachableTarget = target
				health.FirstFailureReason = endpointHealth.Reason
			}
		}
		if health.CheckedCount >= maxSampledProxyTargets {
			break
		}
	}
}

func selectProxySample(proxies []*repository.Proxy, failed map[int64]bool, cursor int) ([]*repository.Proxy, int) {
	valid := make([]*repository.Proxy, 0, len(proxies))
	for _, p := range proxies {
		if p != nil && p.Port > 0 {
			valid = append(valid, p)
		}
	}
	sort.Slice(valid, func(i, j int) bool { return valid[i].ID < valid[j].ID })
	if len(valid) == 0 {
		return nil, 0
	}
	result := make([]*repository.Proxy, 0, 3)
	selected := make(map[int64]bool)
	for _, p := range valid {
		if failed[p.ID] && len(result) < 3 {
			result = append(result, p)
			selected[p.ID] = true
		}
	}
	for visited := 0; visited < len(valid) && len(result) < 3; visited++ {
		p := valid[cursor%len(valid)]
		cursor = (cursor + 1) % len(valid)
		if !selected[p.ID] {
			result = append(result, p)
			selected[p.ID] = true
		}
	}
	return result, cursor
}

type proxyEndpointHealth struct {
	Reachable  bool
	TLSFailure bool
	Reason     string
}

func (hc *HealthChecker) checkProxyEndpoint(node *repository.Node, proxyModel *repository.Proxy, host string) proxyEndpointHealth {
	port := proxylib.ResolveServerPort(proxyModel.Port, proxyModel.Settings)
	if !proxyUsesTLS(proxyModel) {
		if hc.checkTCP(host, port) {
			return proxyEndpointHealth{Reachable: true}
		}
		return proxyEndpointHealth{Reason: "TCP connection failed"}
	}

	identity := resolveHealthCheckProxyHost(node, proxyModel)
	if identity == "" {
		identity = host
	}
	serverName := resolveProxyTLSServerName(node, proxyModel, identity)
	address := net.JoinHostPort(host, strconv.Itoa(port))
	rawConn, err := net.DialTimeout("tcp", address, hc.config.Load().Timeout)
	if err != nil {
		return proxyEndpointHealth{Reason: fmt.Sprintf("TCP connection failed: %v", err)}
	}
	defer rawConn.Close()

	// The handshake is deliberately permissive so we can report the actual
	// certificate defect below instead of collapsing expiry/name/chain errors.
	tlsConn := tls.Client(rawConn, &tls.Config{ // #nosec G402 -- verified immediately below.
		ServerName:         serverName,
		InsecureSkipVerify: true,
	})
	ctx := hc.probeContext()
	handshakeCtx, cancel := context.WithTimeout(ctx, hc.config.Load().Timeout)
	defer cancel()
	if err := tlsConn.HandshakeContext(handshakeCtx); err != nil {
		return proxyEndpointHealth{TLSFailure: true, Reason: fmt.Sprintf("TLS handshake failed: %v", err)}
	}
	if err := verifyServedTLSCertificate(tlsConn.ConnectionState(), serverName, time.Now(), nil); err != nil {
		return proxyEndpointHealth{TLSFailure: true, Reason: err.Error()}
	}
	return proxyEndpointHealth{Reachable: true}
}

func proxyUsesTLS(proxyModel *repository.Proxy) bool {
	if proxyModel == nil {
		return false
	}
	settings := proxyModel.Settings
	if security := strings.ToLower(proxyStringSetting(settings, "security")); security != "" {
		return security == "tls"
	}
	if value, exists := settings["tls"]; exists {
		switch typed := value.(type) {
		case bool:
			return typed
		case string:
			normalized := strings.ToLower(strings.TrimSpace(typed))
			return normalized == "tls" || normalized == "true" || normalized == "1"
		default:
			return false
		}
	}
	if proxyStringSetting(settings, "server_name", "sni", "tls_domain") != "" {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(proxyModel.Protocol), "trojan")
}

func resolveProxyTLSServerName(node *repository.Node, proxyModel *repository.Proxy, fallback string) string {
	if proxyModel != nil {
		if value := proxyStringSetting(proxyModel.Settings, "server_name", "sni", "tls_domain"); value != "" {
			return value
		}
	}
	if node != nil && strings.TrimSpace(node.TLSDomain) != "" {
		return strings.TrimSpace(node.TLSDomain)
	}
	return strings.TrimSpace(fallback)
}

func proxyStringSetting(settings map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := settings[key].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func verifyServedTLSCertificate(state tls.ConnectionState, serverName string, now time.Time, roots *x509.CertPool) error {
	if len(state.PeerCertificates) == 0 {
		return fmt.Errorf("TLS peer did not provide a certificate")
	}
	leaf := state.PeerCertificates[0]
	if now.Before(leaf.NotBefore) {
		return fmt.Errorf("served TLS certificate is not valid before %s", leaf.NotBefore.UTC().Format(time.RFC3339))
	}
	if !now.Before(leaf.NotAfter) {
		return fmt.Errorf("served TLS certificate expired at %s", leaf.NotAfter.UTC().Format(time.RFC3339))
	}
	if serverName != "" {
		if err := leaf.VerifyHostname(serverName); err != nil {
			return fmt.Errorf("served TLS certificate does not match %s: %w", serverName, err)
		}
	}

	intermediates := x509.NewCertPool()
	for _, cert := range state.PeerCertificates[1:] {
		intermediates.AddCert(cert)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{
		DNSName:       serverName,
		Roots:         roots,
		Intermediates: intermediates,
		CurrentTime:   now,
	}); err != nil {
		return fmt.Errorf("served TLS certificate chain is invalid: %w", err)
	}
	return nil
}

func resolveHealthCheckProxyHost(node *repository.Node, proxyModel *repository.Proxy) string {
	if proxyModel == nil {
		return ""
	}
	if host := proxylib.ResolveNodeClientHost(node, proxyModel.Settings); host != "" {
		return host
	}

	if proxyModel.Settings != nil {
		if explicitServer, ok := proxyModel.Settings["server"].(string); ok {
			if normalized := proxylib.NormalizeShareHost(explicitServer); normalized != "" {
				return normalized
			}
		}
	}

	if normalized := proxylib.ResolveServerAddress(proxyModel.Host, proxyModel.Settings); normalized != "" {
		return normalized
	}
	return ""
}

// buildFailureMessage builds a failure message based on check results.
func (hc *HealthChecker) buildFailureMessage(result *HealthCheckResult) string {
	var failures []string
	if !result.TCPOk {
		failures = append(failures, "TCP connection failed")
	}
	if !result.APIOk {
		failures = append(failures, "API not responding")
	}
	if !result.XrayOk {
		failures = append(failures, "Xray not running")
	}
	if len(failures) == 0 {
		return "Unknown failure"
	}
	return fmt.Sprintf("Health check failed: %v", failures)
}

// handleCheckResult handles the result of a health check and updates node status.
func (hc *HealthChecker) handleCheckResult(node *repository.Node, result *HealthCheckResult) {
	hc.stateMu.Lock()
	defer hc.stateMu.Unlock()

	oldStatus := node.Status
	hc.observeQuality(node, result)
	// 总是更新延迟（无论健康检查是否成功）
	// 延迟反映的是网络连通性，即使服务不健康也应该记录
	if err := hc.nodeRepo.UpdateMetrics(hc.ctx, node.ID, result.Latency, node.CurrentUsers); err != nil {
		hc.logger.Error("Failed to update node metrics",
			logger.Err(err),
			logger.F("node_id", node.ID))
	} else {
		hc.logger.Debug("Updated node metrics",
			logger.F("node_id", node.ID),
			logger.F("latency", result.Latency),
			logger.F("current_users", node.CurrentUsers))
	}

	if result.Status == repository.HealthCheckStatusSuccess {
		// Reset failure counter, increment success counter
		hc.consecutiveFailures[node.ID] = 0
		hc.consecutiveSuccesses[node.ID]++

		// Check if we should transition to healthy
		if node.Status == repository.NodeStatusUnhealthy &&
			hc.consecutiveSuccesses[node.ID] >= hc.config.Load().HealthyThreshold {
			hc.transitionToHealthy(node, oldStatus)
		} else if node.Status == repository.NodeStatusOffline {
			// Node came online
			hc.transitionToOnline(node, oldStatus)
		}
	} else {
		// Reset success counter, increment failure counter
		hc.consecutiveSuccesses[node.ID] = 0
		hc.consecutiveFailures[node.ID]++

		// Check if we should transition to unhealthy
		if node.Status == repository.NodeStatusOnline &&
			hc.consecutiveFailures[node.ID] >= hc.config.Load().UnhealthyThreshold {
			hc.transitionToUnhealthy(node, oldStatus, result.Message)
		}
	}
}

// transitionToHealthy transitions a node to healthy (online) status.
func (hc *HealthChecker) transitionToHealthy(node *repository.Node, oldStatus string) {
	if err := hc.nodeRepo.UpdateStatus(hc.ctx, node.ID, repository.NodeStatusOnline); err != nil {
		hc.logger.Error("Failed to update node status to online",
			logger.Err(err),
			logger.F("node_id", node.ID))
		return
	}

	hc.logger.Info("Node recovered to healthy",
		logger.F("node_id", node.ID),
		logger.F("node_name", node.Name),
		logger.F("old_status", oldStatus))

	// Send notification
	hc.sendStatusChangeNotification(node, oldStatus, repository.NodeStatusOnline, "Node recovered after consecutive successful health checks")

	// Trigger notification callback
	if hc.onStatusChange != nil {
		hc.onStatusChange(node.ID, oldStatus, repository.NodeStatusOnline)
	}
}

// transitionToOnline transitions a node to online status.
func (hc *HealthChecker) transitionToOnline(node *repository.Node, oldStatus string) {
	if err := hc.nodeRepo.UpdateStatus(hc.ctx, node.ID, repository.NodeStatusOnline); err != nil {
		hc.logger.Error("Failed to update node status to online",
			logger.Err(err),
			logger.F("node_id", node.ID))
		return
	}

	hc.logger.Info("Node came online",
		logger.F("node_id", node.ID),
		logger.F("node_name", node.Name),
		logger.F("old_status", oldStatus))

	// Send notification
	hc.sendStatusChangeNotification(node, oldStatus, repository.NodeStatusOnline, "Node came online")

	// Trigger notification callback
	if hc.onStatusChange != nil {
		hc.onStatusChange(node.ID, oldStatus, repository.NodeStatusOnline)
	}
}

// transitionToUnhealthy transitions a node to unhealthy status.
func (hc *HealthChecker) transitionToUnhealthy(node *repository.Node, oldStatus string, reason string) {
	if err := hc.nodeRepo.UpdateStatus(hc.ctx, node.ID, repository.NodeStatusUnhealthy); err != nil {
		hc.logger.Error("Failed to update node status to unhealthy",
			logger.Err(err),
			logger.F("node_id", node.ID))
		return
	}

	hc.logger.Warn("Node became unhealthy",
		logger.F("node_id", node.ID),
		logger.F("node_name", node.Name),
		logger.F("old_status", oldStatus),
		logger.F("reason", reason),
		logger.F("consecutive_failures", hc.consecutiveFailures[node.ID]))

	// Send notification
	hc.sendStatusChangeNotification(node, oldStatus, repository.NodeStatusUnhealthy, reason)

	// Trigger notification callback
	if hc.onStatusChange != nil {
		hc.onStatusChange(node.ID, oldStatus, repository.NodeStatusUnhealthy)
	}
}

// cleanupOldRecords removes health check records older than retention period.
func (hc *HealthChecker) cleanupOldRecords() {
	cutoff := time.Now().AddDate(0, 0, -hc.config.Load().RetentionDays)
	deleted, err := hc.healthCheckRepo.DeleteOlderThan(hc.ctx, cutoff)
	if err != nil {
		hc.logger.Error("Failed to cleanup old health check records", logger.Err(err))
		return
	}
	if deleted > 0 {
		hc.logger.Debug("Cleaned up old health check records",
			logger.F("deleted", deleted),
			logger.F("cutoff", cutoff))
	}
}

// CheckNode performs a manual health check on a specific node.
func (hc *HealthChecker) CheckNode(ctx context.Context, nodeID int64) (*HealthCheckResult, error) {
	node, err := hc.nodeRepo.GetByID(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("node not found: %w", err)
	}

	result := hc.performCheck(node)

	// Save health check record
	check := &repository.HealthCheck{
		NodeID:    node.ID,
		Status:    result.Status,
		Latency:   result.Latency,
		Message:   result.Message,
		TCPOk:     result.TCPOk,
		APIOk:     result.APIOk,
		XrayOk:    result.XrayOk,
		CheckedAt: result.CheckedAt,
	}

	if err := hc.healthCheckRepo.Create(ctx, check); err != nil {
		hc.logger.Error("Failed to save health check record",
			logger.Err(err),
			logger.F("node_id", node.ID))
	}

	return result, nil
}

// CheckAll performs manual health checks on all nodes.
// Uses a worker pool to limit concurrent checks.
func (hc *HealthChecker) CheckAll(ctx context.Context) ([]*HealthCheckResult, error) {
	nodes, err := hc.nodeRepo.List(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to list nodes: %w", err)
	}

	if len(nodes) == 0 {
		return []*HealthCheckResult{}, nil
	}

	results := make([]*HealthCheckResult, 0, len(nodes))
	var mu sync.Mutex
	var wg sync.WaitGroup

	// Create a semaphore to limit concurrent checks
	maxConcurrent := hc.config.Load().MaxConcurrentChecks
	if maxConcurrent <= 0 {
		maxConcurrent = 10
	}
	sem := make(chan struct{}, maxConcurrent)

	for _, node := range nodes {
		wg.Add(1)

		// Acquire semaphore
		select {
		case sem <- struct{}{}:
			// Got a slot
		case <-ctx.Done():
			wg.Done()
			continue
		}

		go func(n *repository.Node) {
			defer wg.Done()
			defer func() { <-sem }()

			// Check for context cancellation
			select {
			case <-ctx.Done():
				return
			default:
			}

			result := hc.performCheck(n)

			// Save health check record
			check := &repository.HealthCheck{
				NodeID:    n.ID,
				Status:    result.Status,
				Latency:   result.Latency,
				Message:   result.Message,
				TCPOk:     result.TCPOk,
				APIOk:     result.APIOk,
				XrayOk:    result.XrayOk,
				CheckedAt: result.CheckedAt,
			}

			if err := hc.healthCheckRepo.Create(ctx, check); err != nil {
				hc.logger.Error("Failed to save health check record",
					logger.Err(err),
					logger.F("node_id", n.ID))
			}

			mu.Lock()
			results = append(results, result)
			mu.Unlock()
		}(node)
	}

	wg.Wait()
	return results, nil
}

// GetHistory retrieves health check history for a node.
func (hc *HealthChecker) GetHistory(ctx context.Context, nodeID int64, limit int) ([]*repository.HealthCheck, error) {
	return hc.healthCheckRepo.GetByNodeID(ctx, nodeID, limit)
}

// GetConsecutiveFailures returns the current consecutive failure count for a node.
func (hc *HealthChecker) GetConsecutiveFailures(nodeID int64) int {
	hc.stateMu.RLock()
	defer hc.stateMu.RUnlock()
	return hc.consecutiveFailures[nodeID]
}

// GetConsecutiveSuccesses returns the current consecutive success count for a node.
func (hc *HealthChecker) GetConsecutiveSuccesses(nodeID int64) int {
	hc.stateMu.RLock()
	defer hc.stateMu.RUnlock()
	return hc.consecutiveSuccesses[nodeID]
}

// UpdateConfig updates the health checker configuration. Safe to call while
// checks are running: the new config is published atomically and readers
// pick it up on their next Load. Passing nil is a no-op.
func (hc *HealthChecker) UpdateConfig(config *HealthCheckConfig) {
	if config == nil {
		return
	}
	hc.config.Store(config)
	if hc.configCh != nil {
		select {
		case hc.configCh <- struct{}{}:
		default:
		}
	}
}

// GetConfig returns a snapshot copy of the current health checker
// configuration. A copy is returned so callers can freely mutate it and pass
// the result to UpdateConfig without racing concurrent readers.
func (hc *HealthChecker) GetConfig() *HealthCheckConfig {
	if c := hc.config.Load(); c != nil {
		cp := *c
		return &cp
	}
	return DefaultHealthCheckConfig()
}

// sendStatusChangeNotification sends a notification when node status changes.
func (hc *HealthChecker) sendStatusChangeNotification(node *repository.Node, oldStatus, newStatus, reason string) {
	if hc.notificationSvc == nil {
		return
	}

	data := notification.NodeStatusChangeData{
		NodeID:    node.ID,
		NodeName:  node.Name,
		OldStatus: oldStatus,
		NewStatus: newStatus,
		Reason:    reason,
		Timestamp: time.Now(),
	}

	if err := hc.notificationSvc.NotifyNodeStatusChange(data); err != nil {
		hc.logger.Error("Failed to send node status change notification",
			logger.Err(err),
			logger.F("node_id", node.ID),
			logger.F("old_status", oldStatus),
			logger.F("new_status", newStatus))
	}
}

// checkCertificateExpiration 检查节点关联证书的过期状态
func (hc *HealthChecker) checkCertificateExpiration(node *repository.Node) certificateHealth {
	// A retained certificate association is not operational when node TLS is disabled.
	if !nodeUsesCertificate(node) {
		return certificateHealth{}
	}
	if hc.certRepo == nil {
		return certificateHealth{Message: "无法检查关联证书状态", Failed: true}
	}

	// 获取证书信息
	cert, err := hc.certRepo.GetByID(hc.probeContext(), *node.CertificateID)
	if err != nil {
		hc.logger.Warn("Failed to get certificate for health check",
			logger.F("node_id", node.ID),
			logger.F("cert_id", *node.CertificateID),
			logger.Err(err))
		return certificateHealth{
			Message: fmt.Sprintf("无法读取关联证书 #%d", *node.CertificateID),
			Failed:  true,
		}
	}

	health := evaluateCertificateHealth(cert, time.Now())
	if health.Failed {
		hc.logger.Error("Certificate is unusable",
			logger.F("node_id", node.ID),
			logger.F("node_name", node.Name),
			logger.F("domain", cert.Domain),
			logger.F("reason", health.Message))
	} else if health.Message != "" {
		hc.logger.Warn("Certificate expiring soon",
			logger.F("node_id", node.ID),
			logger.F("node_name", node.Name),
			logger.F("domain", cert.Domain),
			logger.F("reason", health.Message))
	}
	return health
}

func nodeUsesCertificate(node *repository.Node) bool {
	return node != nil && node.TLSEnabled && node.CertificateID != nil
}

func evaluateCertificateHealth(cert *repository.Certificate, now time.Time) certificateHealth {
	if cert == nil {
		return certificateHealth{Message: "关联证书不存在", Failed: true}
	}

	expiresAt := cert.ExpiresAt
	if cert.ExpireDate != nil {
		expiresAt = *cert.ExpireDate
	}
	if expiresAt.IsZero() {
		return certificateHealth{Message: "关联证书缺少有效期信息", Failed: true}
	}

	timeUntilExpiry := expiresAt.Sub(now)
	daysLeft := int(timeUntilExpiry.Hours() / 24)

	// 证书已过期
	if timeUntilExpiry <= 0 || cert.Status == "expired" {
		daysExpired := int(now.Sub(expiresAt).Hours() / 24)
		if daysExpired < 0 {
			daysExpired = 0
		}
		warning := "关联证书已过期"
		if daysExpired > 0 {
			warning = fmt.Sprintf("关联证书已过期 %d 天", daysExpired)
		}
		return certificateHealth{Message: warning, Failed: true}
	}

	// 证书即将过期（30天内）
	if daysLeft <= 30 {
		warning := fmt.Sprintf("证书将在 %d 天后过期", daysLeft)

		return certificateHealth{Message: warning}
	}

	return certificateHealth{}
}
