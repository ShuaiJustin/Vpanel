package node

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"math"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

//go:embed ipmon_script.sh
var embeddedIPMonScript []byte

const (
	ipMonScriptRemotePath = "/usr/local/bin/vpanel-ipmon.sh"
	ipMonDataDir          = "/var/lib/ipmon"
	ipMonQueryTimeout     = 20 * time.Second
	ipMonInstallTimeout   = 180 * time.Second
)

var (
	ipMonDayPattern   = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])-(0[1-9]|[12]\d|3[01])$`)
	ipMonMonthPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)
)

// IPMonitorStatus describes the collector health and available periods on a node.
type IPMonitorStatus struct {
	Installed       bool     `json:"installed"`
	ServiceRunning  bool     `json:"service_running"`
	AcctEnabled     bool     `json:"acct_enabled"`
	HealthStatus    string   `json:"health_status"` // normal, failed, unknown
	HealthReason    string   `json:"health_reason"`
	LastSnapshotAt  int64    `json:"last_snapshot_at"`
	TodayQuality    string   `json:"today_quality"` // normal, partial, unknown
	TodayReason     string   `json:"today_reason"`
	TodayLabel      string   `json:"today_label"`
	AvailableDays   []string `json:"available_days"`
	AvailableMonths []string `json:"available_months"`
	DataDir         string   `json:"data_dir"`
}

// IPMonitorLiveRow represents one remote IP with active established inbound TCP connections.
type IPMonitorLiveRow struct {
	IP          string `json:"ip"`
	Connections int    `json:"connections"`
	Ports       string `json:"ports"`
	Location    string `json:"location,omitempty"`
	ISP         string `json:"isp,omitempty"`
}

// IPMonitorLiveReport is the live established inbound TCP summary for a node.
type IPMonitorLiveReport struct {
	TotalIPs         int                `json:"total_ips"`
	TotalConnections int                `json:"total_connections"`
	Rows             []IPMonitorLiveRow `json:"rows"`
}

// IPMonitorTrafficRow represents per-IP traffic totals over a day or month.
type IPMonitorTrafficRow struct {
	Rank      int     `json:"rank"`
	IP        string  `json:"ip"`
	Inbound   int64   `json:"inbound"`
	Outbound  int64   `json:"outbound"`
	Total     int64   `json:"total"`
	SharePct  float64 `json:"share_pct"`
	Samples   int64   `json:"samples"`
	FirstSeen string  `json:"first_seen,omitempty"`
	LastSeen  string  `json:"last_seen,omitempty"`
	Location  string  `json:"location,omitempty"`
	ISP       string  `json:"isp,omitempty"`
}

// IPMonitorTrafficReport is a daily or monthly top-IP traffic report.
type IPMonitorTrafficReport struct {
	Period       string                `json:"period"`
	PeriodType   string                `json:"period_type"` // day, month
	DaysWithData int                   `json:"days_with_data,omitempty"`
	TotalIPs     int                   `json:"total_ips"`
	TotalIn      int64                 `json:"total_in"`
	TotalOut     int64                 `json:"total_out"`
	TotalBytes   int64                 `json:"total_bytes"`
	QualityLabel string                `json:"quality_label,omitempty"`
	Rows         []IPMonitorTrafficRow `json:"rows"`
}

// IPMonitorIPDayRow represents one day of traffic for a single IP.
type IPMonitorIPDayRow struct {
	Date     string `json:"date"`
	Inbound  int64  `json:"inbound"`
	Outbound int64  `json:"outbound"`
	Total    int64  `json:"total"`
}

// IPMonitorIPHistoryReport is the multi-day history for a single remote IP on a node.
type IPMonitorIPHistoryReport struct {
	IP         string              `json:"ip"`
	Location   string              `json:"location,omitempty"`
	ISP        string              `json:"isp,omitempty"`
	TotalIn    int64               `json:"total_in"`
	TotalOut   int64               `json:"total_out"`
	TotalBytes int64               `json:"total_bytes"`
	Rows       []IPMonitorIPDayRow `json:"rows"`
}

// IPMonitorAppRow aggregates proxy requests attributed to a recognized application/service.
type IPMonitorAppRow struct {
	Rank       int      `json:"rank"`
	App        string   `json:"app"`
	Category   string   `json:"category"`
	Requests   int64    `json:"requests"`
	SharePct   float64  `json:"share_pct"`
	UniqueIPs  int      `json:"unique_ips"`
	UserIDs    []int64  `json:"user_ids,omitempty"`
	Usernames  []string `json:"usernames,omitempty"`
	TopDomains []string `json:"top_domains,omitempty"`
	LastSeen   string   `json:"last_seen,omitempty"`
}

// IPMonitorDomainRow aggregates proxy requests for a destination domain or host.
type IPMonitorDomainRow struct {
	Rank      int      `json:"rank"`
	Domain    string   `json:"domain"`
	App       string   `json:"app"`
	Category  string   `json:"category"`
	Requests  int64    `json:"requests"`
	SharePct  float64  `json:"share_pct"`
	UniqueIPs int      `json:"unique_ips"`
	UserIDs   []int64  `json:"user_ids,omitempty"`
	Usernames []string `json:"usernames,omitempty"`
	LastSeen  string   `json:"last_seen,omitempty"`
}

// IPMonitorAppUserRow summarizes request counts per panel user in the selected window.
type IPMonitorAppUserRow struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username,omitempty"`
	Requests int64  `json:"requests"`
}

// IPMonitorCategoryTrafficRow holds exact Xray outbound byte counters for an application category.
type IPMonitorCategoryTrafficRow struct {
	Tag      string  `json:"tag"`
	Label    string  `json:"label"`
	Upload   int64   `json:"upload"`
	Download int64   `json:"download"`
	Total    int64   `json:"total"`
	SharePct float64 `json:"share_pct"`
}

// IPMonitorAppsReport summarizes which applications and domains are generating proxy traffic.
type IPMonitorAppsReport struct {
	WindowMinutes     int                           `json:"window_minutes"`
	FilterIP          string                        `json:"filter_ip,omitempty"`
	FilterUserID      int64                         `json:"filter_user_id,omitempty"`
	LogAvailable      bool                          `json:"log_available"`
	CategoryStatsSync bool                          `json:"category_stats_sync"`
	TotalRequests     int64                         `json:"total_requests"`
	UniqueDomains     int                           `json:"unique_domains"`
	UniqueIPs         int                           `json:"unique_ips"`
	CategoryTraffic   []IPMonitorCategoryTrafficRow `json:"category_traffic,omitempty"`
	Users             []IPMonitorAppUserRow         `json:"users,omitempty"`
	Apps              []IPMonitorAppRow             `json:"apps"`
	Domains           []IPMonitorDomainRow          `json:"domains"`
}

const ipMonResolveScriptHelper = `
resolve_ipmon_script() {
  local preferred="$1"
  if [ -r "$preferred" ]; then
    printf '%s\n' "$preferred"
    return 0
  fi
  if [ -r /etc/systemd/system/ipmon.service ]; then
    local exec_line tok
    exec_line="$(awk -F= '/^ExecStart=/{sub(/^ExecStart=/,""); print; exit}' /etc/systemd/system/ipmon.service 2>/dev/null || true)"
    for tok in $exec_line; do
      tok="${tok%\"}"
      tok="${tok#\"}"
      case "$tok" in
        /*ipmon*|*.sh)
          if [ -r "$tok" ]; then
            printf '%s\n' "$tok"
            return 0
          fi
          ;;
      esac
    done
  fi
  local cand
  for cand in /usr/local/bin/ipmon.sh /usr/local/sbin/ipmon.sh /root/IP.sh /root/ip.sh; do
    if [ -r "$cand" ]; then
      printf '%s\n' "$cand"
      return 0
    fi
  done
  return 1
}
`

// GetIPMonitorStatus inspects ipmon installation, health, and available periods on the node.
func (s *RemoteDeployService) GetIPMonitorStatus(ctx context.Context, config *DeployConfig) (*IPMonitorStatus, error) {
	if err := validateNetworkOptimizationConfig(config); err != nil {
		return nil, err
	}
	client, err := s.connectSSH(config)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	return s.readIPMonitorStatus(ctx, client)
}

func (s *RemoteDeployService) readIPMonitorStatus(ctx context.Context, client *ssh.Client) (*IPMonitorStatus, error) {
	script := fmt.Sprintf(`bash <<'VPANEL_IPMON_EOF'
set -u
%s
SCRIPT="$(resolve_ipmon_script %q || true)"
DIR=%q
INSTALLED=0
systemctl is-enabled --quiet ipmon.service 2>/dev/null && INSTALLED=1
[ -f /etc/systemd/system/ipmon.service ] && INSTALLED=1
RUNNING=0
systemctl is-active --quiet ipmon.service 2>/dev/null && RUNNING=1
[ "$RUNNING" = "1" ] && INSTALLED=1
ACCT=0
[ -r /proc/sys/net/netfilter/nf_conntrack_acct ] && [ "$(cat /proc/sys/net/netfilter/nf_conntrack_acct 2>/dev/null)" = "1" ] && ACCT=1

echo "INSTALLED=$INSTALLED"
echo "RUNNING=$RUNNING"
echo "ACCT=$ACCT"

if [ -n "$SCRIPT" ] && grep -q 'IPMON_LIB_ONLY' "$SCRIPT" 2>/dev/null; then
  IPMON_LIB_ONLY=1 . "$SCRIPT" 2>/dev/null || true
  if declare -F ipmon_current_health >/dev/null 2>&1; then
    echo "HEALTH=$(ipmon_current_health 2>/dev/null || echo 'unknown	无法读取健康状态	0')"
  fi
  if declare -F ipmon_quality_day >/dev/null 2>&1; then
    TODAY="$(date +%%F)"
    echo "TODAY_QUALITY=$(ipmon_quality_day "$TODAY" 2>/dev/null || echo 'unknown	没有今日采集健康记录	0')"
    echo "TODAY_LABEL=$(ipmon_quality_day_label "$TODAY" 2>/dev/null || true)"
  fi
fi

echo "---DAYS---"
if [ -d "$DIR/daily" ]; then
  for f in "$DIR/daily"/????-??-??.tsv; do
    [ -s "$f" ] || continue
    b="${f##*/}"
    echo "${b%%.tsv}"
  done | sort -ru | head -n 90
fi
VPANEL_IPMON_EOF`, ipMonResolveScriptHelper, ipMonScriptRemotePath, ipMonDataDir)

	stdout, stderr, err := s.runRemoteCommand(ctx, client, script, ipMonQueryTimeout)
	if err != nil {
		return nil, fmt.Errorf("查询 IP 监控状态失败: %s", firstNonEmpty(strings.TrimSpace(stderr), err.Error()))
	}
	return parseIPMonitorStatus(stdout), nil
}

// GetIPMonitorLive queries established inbound TCP connections on the node using ss.
func (s *RemoteDeployService) GetIPMonitorLive(ctx context.Context, config *DeployConfig, limit int) (*IPMonitorLiveReport, error) {
	if err := validateNetworkOptimizationConfig(config); err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	client, err := s.connectSSH(config)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	script := fmt.Sprintf(`
set -u
LISTEN_NOW="$(ss -Hltn 2>/dev/null | awk '{p=$4; sub(/.*:/, "", p); if (p != "") print p}' | sort -un | tr '\n' ' ')"
LISTEN_HIST="$(cat %q/state/listening_ports 2>/dev/null || true)"
LISTENING="$LISTEN_NOW $LISTEN_HIST"
ss -Htn state established 2>/dev/null | awk -v listen_list="$LISTENING" '
BEGIN {
  n = split(listen_list, arr, /[ ,\n]+/)
  for (i = 1; i <= n; i++) if (arr[i] != "") listening[arr[i]] = 1
}
{
  localaddr = $3; peer = $4
  if (localaddr == "" || peer == "") next
  lport = localaddr; sub(/.*:/, "", lport)
  if (!(lport in listening)) next
  pip = peer; sub(/:[^:]*$/, "", pip); gsub(/[\[\]]/, "", pip)
  sub(/^::ffff:/, "", pip)
  if (pip == "" || pip ~ /^127\./ || pip == "::1") next
  if (!(pip in count)) order[++cnt] = pip
  count[pip]++
  if (!((pip SUBSEP lport) in portseen)) {
    portseen[pip SUBSEP lport] = 1
    ports[pip] = ports[pip] (ports[pip] == "" ? "" : " ") lport
  }
}
END {
  for (i = 1; i <= cnt; i++) {
    ip = order[i]
    m = split(ports[ip], plist, " ")
    for (a = 2; a <= m; a++) {
      v = plist[a]
      for (b = a - 1; b >= 1 && plist[b] + 0 > v + 0; b--) plist[b + 1] = plist[b]
      plist[b + 1] = v
    }
    shown = (m < 4) ? m : 4
    out = ""
    for (a = 1; a <= shown; a++) out = out (a > 1 ? "," : "") plist[a]
    if (m > shown) out = out " +" (m - shown)
    printf "%%s\t%%d\t%%s\n", ip, count[ip], out
  }
}'
`, ipMonDataDir)

	stdout, stderr, err := s.runRemoteCommand(ctx, client, script, ipMonQueryTimeout)
	if err != nil {
		return nil, fmt.Errorf("查询实时入站连接失败: %s", firstNonEmpty(strings.TrimSpace(stderr), err.Error()))
	}
	return parseIPMonitorLiveOutput(stdout, limit), nil
}

// GetIPMonitorDay returns the per-IP traffic report for a specific YYYY-MM-DD date.
func (s *RemoteDeployService) GetIPMonitorDay(ctx context.Context, config *DeployConfig, day string, limit int) (*IPMonitorTrafficReport, error) {
	if err := validateNetworkOptimizationConfig(config); err != nil {
		return nil, err
	}
	day = strings.TrimSpace(day)
	if day == "" {
		day = time.Now().Format("2006-01-02")
	}
	if !ipMonDayPattern.MatchString(day) {
		return nil, fmt.Errorf("日期格式应为 YYYY-MM-DD")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	client, err := s.connectSSH(config)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	script := fmt.Sprintf(`bash <<'VPANEL_IPMON_EOF'
set -u
%s
SCRIPT="$(resolve_ipmon_script %q || true)"
FILE=%q
QUALITY=""
if [ -n "$SCRIPT" ] && grep -q 'IPMON_LIB_ONLY' "$SCRIPT" 2>/dev/null; then
  IPMON_LIB_ONLY=1 . "$SCRIPT" 2>/dev/null || true
  if declare -F ipmon_quality_day_label >/dev/null 2>&1; then
    QUALITY="$(ipmon_quality_day_label %q 2>/dev/null || true)"
  fi
fi
echo "QUALITY=$QUALITY"
echo "---ROWS---"
if [ -s "$FILE" ]; then
  cat "$FILE"
fi
VPANEL_IPMON_EOF`, ipMonResolveScriptHelper, ipMonScriptRemotePath, fmt.Sprintf("%s/daily/%s.tsv", ipMonDataDir, day), day)

	stdout, stderr, err := s.runRemoteCommand(ctx, client, script, ipMonQueryTimeout)
	if err != nil {
		return nil, fmt.Errorf("查询按日流量失败: %s", firstNonEmpty(strings.TrimSpace(stderr), err.Error()))
	}
	return parseIPMonitorTrafficOutput(day, "day", 1, stdout, limit), nil
}

// GetIPMonitorMonth returns the aggregated per-IP traffic report for a YYYY-MM month.
func (s *RemoteDeployService) GetIPMonitorMonth(ctx context.Context, config *DeployConfig, month string, limit int) (*IPMonitorTrafficReport, error) {
	if err := validateNetworkOptimizationConfig(config); err != nil {
		return nil, err
	}
	month = strings.TrimSpace(month)
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	if !ipMonMonthPattern.MatchString(month) {
		return nil, fmt.Errorf("月份格式应为 YYYY-MM")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	client, err := s.connectSSH(config)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	script := fmt.Sprintf(`bash <<'VPANEL_IPMON_EOF'
set -u
%s
SCRIPT="$(resolve_ipmon_script %q || true)"
DIR=%q
MONTH=%q
QUALITY=""
if [ -n "$SCRIPT" ] && grep -q 'IPMON_LIB_ONLY' "$SCRIPT" 2>/dev/null; then
  IPMON_LIB_ONLY=1 . "$SCRIPT" 2>/dev/null || true
  if declare -F ipmon_quality_month_label >/dev/null 2>&1; then
    QUALITY="$(ipmon_quality_month_label "$MONTH" 2>/dev/null || true)"
  fi
fi
DAYS=$(find "$DIR/daily" -maxdepth 1 -name "${MONTH}-*.tsv" -type f -size +0c 2>/dev/null | wc -l)
echo "QUALITY=$QUALITY"
echo "DAYS=$DAYS"
echo "---ROWS---"
if [ "$DAYS" -gt 0 ]; then
  awk -F'\t' -v OFS='\t' '
    {
      ip = $1
      if (!(ip in seen)) { seen[ip] = 1; order[++cnt] = ip; first[ip] = $5 }
      in_b[ip] += $2; out_b[ip] += $3; samples[ip] += $4
      if ($5 != "" && ($5 < first[ip] || first[ip] == "")) first[ip] = $5
      if ($6 > last[ip]) last[ip] = $6
    }
    END {
      for (i = 1; i <= cnt; i++) {
        ip = order[i]
        print ip, in_b[ip], out_b[ip], samples[ip], first[ip], last[ip]
      }
    }
  ' "$DIR/daily/${MONTH}-"*.tsv
fi
VPANEL_IPMON_EOF`, ipMonResolveScriptHelper, ipMonScriptRemotePath, ipMonDataDir, month)

	stdout, stderr, err := s.runRemoteCommand(ctx, client, script, ipMonQueryTimeout)
	if err != nil {
		return nil, fmt.Errorf("查询按月流量失败: %s", firstNonEmpty(strings.TrimSpace(stderr), err.Error()))
	}
	return parseIPMonitorTrafficOutput(month, "month", 0, stdout, limit), nil
}

// GetIPMonitorIPHistory returns the daily traffic breakdown for one remote IP on a node.
func (s *RemoteDeployService) GetIPMonitorIPHistory(ctx context.Context, config *DeployConfig, targetIP string) (*IPMonitorIPHistoryReport, error) {
	if err := validateNetworkOptimizationConfig(config); err != nil {
		return nil, err
	}
	targetIP = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(targetIP), "::ffff:"))
	if net.ParseIP(targetIP) == nil {
		return nil, fmt.Errorf("请输入有效的 IPv4 或 IPv6 地址")
	}

	client, err := s.connectSSH(config)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	script := fmt.Sprintf(`
set -u
DIR=%q
TARGET=%q
if [ -d "$DIR/daily" ]; then
  for f in "$DIR/daily"/????-??-??.tsv; do
    [ -s "$f" ] || continue
    d="${f##*/}"
    d="${d%%.tsv}"
    awk -F'\t' -v ip="$TARGET" -v day="$d" '$1 == ip { printf "%%s\t%%s\t%%s\n", day, $2, $3 }' "$f"
  done
fi
`, ipMonDataDir, targetIP)

	stdout, stderr, err := s.runRemoteCommand(ctx, client, script, ipMonQueryTimeout)
	if err != nil {
		return nil, fmt.Errorf("查询单 IP 流量历史失败: %s", firstNonEmpty(strings.TrimSpace(stderr), err.Error()))
	}
	return parseIPMonitorIPHistory(targetIP, stdout), nil
}

// InstallIPMonitor uploads the managed ipmon script and installs/starts ipmon.service.
func (s *RemoteDeployService) InstallIPMonitor(ctx context.Context, config *DeployConfig) (*IPMonitorStatus, string, error) {
	if err := validateNetworkOptimizationConfig(config); err != nil {
		return nil, "", err
	}
	client, err := s.connectSSH(config)
	if err != nil {
		return nil, "", err
	}
	defer client.Close()

	sum := sha256.Sum256(embeddedIPMonScript)
	var logBuf bytes.Buffer
	if err := s.uploadFileSCP(ctx, client, embeddedIPMonScript, ipMonScriptRemotePath, hex.EncodeToString(sum[:]), &logBuf); err != nil {
		return nil, logBuf.String(), fmt.Errorf("上传 ipmon 脚本失败: %w", err)
	}

	installCmd := fmt.Sprintf(`SUDO=""; if [ "$(id -u)" -ne 0 ] && command -v sudo >/dev/null 2>&1; then SUDO="sudo"; fi; $SUDO bash %q install`, ipMonScriptRemotePath)
	stdout, stderr, err := s.runRemoteCommand(ctx, client, installCmd, ipMonInstallTimeout)
	logs := strings.TrimSpace(strings.Join([]string{logBuf.String(), stdout, stderr}, "\n"))
	if err != nil {
		return nil, logs, fmt.Errorf("安装 ipmon 采集服务失败: %s", firstNonEmpty(strings.TrimSpace(stderr), strings.TrimSpace(stdout), err.Error()))
	}

	status, err := s.readIPMonitorStatus(ctx, client)
	if err != nil {
		return nil, logs, err
	}
	if !status.ServiceRunning {
		return status, logs, fmt.Errorf("安装后采集服务未运行")
	}
	return status, logs, nil
}

// UninstallIPMonitor stops and removes ipmon.service while preserving historical TSV data.
func (s *RemoteDeployService) UninstallIPMonitor(ctx context.Context, config *DeployConfig) (*IPMonitorStatus, string, error) {
	if err := validateNetworkOptimizationConfig(config); err != nil {
		return nil, "", err
	}
	client, err := s.connectSSH(config)
	if err != nil {
		return nil, "", err
	}
	defer client.Close()

	cmd := fmt.Sprintf(`SUDO=""; if [ "$(id -u)" -ne 0 ] && command -v sudo >/dev/null 2>&1; then SUDO="sudo"; fi; if [ -x %q ]; then $SUDO bash %q uninstall; else $SUDO systemctl disable --now ipmon.service 2>/dev/null || true; $SUDO rm -f /etc/systemd/system/ipmon.service; $SUDO systemctl daemon-reload 2>/dev/null || true; fi`, ipMonScriptRemotePath, ipMonScriptRemotePath)
	stdout, stderr, err := s.runRemoteCommand(ctx, client, cmd, 60*time.Second)
	logs := strings.TrimSpace(strings.Join([]string{stdout, stderr}, "\n"))
	if err != nil {
		return nil, logs, fmt.Errorf("卸载 ipmon 采集服务失败: %s", firstNonEmpty(strings.TrimSpace(stderr), strings.TrimSpace(stdout), err.Error()))
	}

	status, err := s.readIPMonitorStatus(ctx, client)
	if err != nil {
		return nil, logs, err
	}
	if status.ServiceRunning || status.Installed {
		return status, logs, fmt.Errorf("卸载后采集服务仍存在")
	}
	return status, logs, nil
}

func parseIPMonitorStatus(raw string) *IPMonitorStatus {
	st := &IPMonitorStatus{
		HealthStatus:    "unknown",
		TodayQuality:    "unknown",
		AvailableDays:   []string{},
		AvailableMonths: []string{},
		DataDir:         ipMonDataDir,
	}
	inDays := false
	monthSet := make(map[string]struct{})
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if trimmed == "---DAYS---" {
			inDays = true
			continue
		}
		if inDays {
			if ipMonDayPattern.MatchString(trimmed) {
				st.AvailableDays = append(st.AvailableDays, trimmed)
				m := trimmed[:7]
				if _, ok := monthSet[m]; !ok {
					monthSet[m] = struct{}{}
					st.AvailableMonths = append(st.AvailableMonths, m)
				}
			}
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "INSTALLED="):
			st.Installed = strings.TrimPrefix(trimmed, "INSTALLED=") == "1"
		case strings.HasPrefix(trimmed, "RUNNING="):
			st.ServiceRunning = strings.TrimPrefix(trimmed, "RUNNING=") == "1"
		case strings.HasPrefix(trimmed, "ACCT="):
			st.AcctEnabled = strings.TrimPrefix(trimmed, "ACCT=") == "1"
		case strings.HasPrefix(trimmed, "HEALTH="):
			parts := strings.Split(strings.TrimPrefix(trimmed, "HEALTH="), "\t")
			if len(parts) >= 1 && parts[0] != "" {
				st.HealthStatus = parts[0]
			}
			if len(parts) >= 2 {
				st.HealthReason = parts[1]
			}
			if len(parts) >= 3 {
				st.LastSnapshotAt, _ = strconv.ParseInt(strings.TrimSpace(parts[2]), 10, 64)
			}
		case strings.HasPrefix(trimmed, "TODAY_QUALITY="):
			parts := strings.Split(strings.TrimPrefix(trimmed, "TODAY_QUALITY="), "\t")
			if len(parts) >= 1 && parts[0] != "" {
				st.TodayQuality = parts[0]
			}
			if len(parts) >= 2 {
				st.TodayReason = parts[1]
			}
		case strings.HasPrefix(trimmed, "TODAY_LABEL="):
			st.TodayLabel = strings.TrimPrefix(trimmed, "TODAY_LABEL=")
		}
	}
	if st.ServiceRunning {
		st.Installed = true
	}
	if !st.Installed {
		st.HealthStatus = "unknown"
		st.HealthReason = "尚未安装流量采集服务"
	} else if st.ServiceRunning && st.HealthStatus == "unknown" {
		if st.AcctEnabled {
			st.HealthStatus = "normal"
			st.HealthReason = "采集服务运行中（等待健康快照或为外部安装版本）"
		} else {
			st.HealthStatus = "degraded"
			st.HealthReason = "采集服务运行中，但 conntrack 字节计数未开启"
		}
	}
	return st
}

func parseIPMonitorLiveOutput(raw string, limit int) *IPMonitorLiveReport {
	report := &IPMonitorLiveReport{Rows: []IPMonitorLiveRow{}}
	var all []IPMonitorLiveRow
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 2 || parts[0] == "" {
			continue
		}
		conns, err := strconv.Atoi(strings.TrimSpace(parts[1]))
		if err != nil || conns <= 0 {
			continue
		}
		ports := ""
		if len(parts) >= 3 {
			ports = strings.TrimSpace(parts[2])
		}
		all = append(all, IPMonitorLiveRow{
			IP:          strings.TrimSpace(parts[0]),
			Connections: conns,
			Ports:       ports,
		})
		report.TotalConnections += conns
	}
	report.TotalIPs = len(all)
	sort.Slice(all, func(i, j int) bool {
		if all[i].Connections != all[j].Connections {
			return all[i].Connections > all[j].Connections
		}
		return all[i].IP < all[j].IP
	})
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	report.Rows = all
	return report
}

func parseIPMonitorTrafficOutput(period, periodType string, defaultDays int, raw string, limit int) *IPMonitorTrafficReport {
	report := &IPMonitorTrafficReport{
		Period:       period,
		PeriodType:   periodType,
		DaysWithData: defaultDays,
		Rows:         []IPMonitorTrafficRow{},
	}
	inRows := false
	var all []IPMonitorTrafficRow
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if trimmed == "---ROWS---" {
			inRows = true
			continue
		}
		if !inRows {
			if strings.HasPrefix(trimmed, "QUALITY=") {
				report.QualityLabel = strings.TrimPrefix(trimmed, "QUALITY=")
			} else if strings.HasPrefix(trimmed, "DAYS=") {
				if d, err := strconv.Atoi(strings.TrimPrefix(trimmed, "DAYS=")); err == nil {
					report.DaysWithData = d
				}
			}
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 || strings.TrimSpace(parts[0]) == "" {
			continue
		}
		inB, _ := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		outB, _ := strconv.ParseInt(strings.TrimSpace(parts[2]), 10, 64)
		total := inB + outB
		if total <= 0 {
			continue
		}
		row := IPMonitorTrafficRow{
			IP:       strings.TrimPrefix(strings.TrimSpace(parts[0]), "::ffff:"),
			Inbound:  inB,
			Outbound: outB,
			Total:    total,
		}
		if len(parts) >= 4 {
			row.Samples, _ = strconv.ParseInt(strings.TrimSpace(parts[3]), 10, 64)
		}
		if len(parts) >= 5 {
			row.FirstSeen = strings.TrimSpace(parts[4])
		}
		if len(parts) >= 6 {
			row.LastSeen = strings.TrimSpace(parts[5])
		}
		report.TotalIn += inB
		report.TotalOut += outB
		all = append(all, row)
	}
	report.TotalIPs = len(all)
	report.TotalBytes = report.TotalIn + report.TotalOut
	if report.TotalIPs == 0 && periodType == "day" {
		report.DaysWithData = 0
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].Total != all[j].Total {
			return all[i].Total > all[j].Total
		}
		return all[i].IP < all[j].IP
	})
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	for idx := range all {
		all[idx].Rank = idx + 1
		if report.TotalBytes > 0 {
			all[idx].SharePct = math.Round(float64(all[idx].Total)*1000/float64(report.TotalBytes)) / 10
		}
	}
	report.Rows = all
	return report
}

func parseIPMonitorIPHistory(targetIP, raw string) *IPMonitorIPHistoryReport {
	report := &IPMonitorIPHistoryReport{
		IP:   targetIP,
		Rows: []IPMonitorIPDayRow{},
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 3 {
			continue
		}
		inB, _ := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		outB, _ := strconv.ParseInt(strings.TrimSpace(parts[2]), 10, 64)
		total := inB + outB
		report.TotalIn += inB
		report.TotalOut += outB
		report.Rows = append(report.Rows, IPMonitorIPDayRow{
			Date:     strings.TrimSpace(parts[0]),
			Inbound:  inB,
			Outbound: outB,
			Total:    total,
		})
	}
	report.TotalBytes = report.TotalIn + report.TotalOut
	sort.Slice(report.Rows, func(i, j int) bool {
		return report.Rows[i].Date > report.Rows[j].Date
	})
	return report
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

var (
	xrayAccessLinePattern = regexp.MustCompile(`^(\d{4}/\d{2}/\d{2}\s+\d{2}:\d{2}:\d{2})(?:\.\d+)?\s+from\s+(?:tcp:|udp:)?\[?([0-9a-fA-F:.]+)\]?:\d+\s+accepted\s+(?:tcp|udp):\[?([^\]\s:]+)\]?:\d+`)
)

type appRule struct {
	App      string
	Category string
	Suffixes []string
}

var knownAppRules = []appRule{
	{App: "ChatGPT / OpenAI", Category: "AI", Suffixes: []string{"openai.com", "chatgpt.com", "oaistatic.com", "oaiusercontent.com"}},
	{App: "Claude", Category: "AI", Suffixes: []string{"anthropic.com", "claude.ai", "claudeusercontent.com"}},
	{App: "Gemini", Category: "AI", Suffixes: []string{"gemini.google.com", "generativelanguage.googleapis.com", "aistudio.google.com", "deepmind.com"}},
	{App: "Cursor / Copilot", Category: "AI", Suffixes: []string{"cursor.sh", "cursor.com", "githubcopilot.com", "codeium.com"}},
	{App: "YouTube", Category: "流媒体", Suffixes: []string{"youtube.com", "youtu.be", "googlevideo.com", "ytimg.com", "ggpht.com"}},
	{App: "Netflix", Category: "流媒体", Suffixes: []string{"netflix.com", "nflxvideo.net", "nflximg.net", "nflxso.net", "nflxext.com"}},
	{App: "TikTok", Category: "流媒体", Suffixes: []string{"tiktok.com", "tiktokv.com", "tiktokcdn.com", "byteoversea.com", "ibytedtos.com", "muscdn.com"}},
	{App: "Disney+", Category: "流媒体", Suffixes: []string{"disneyplus.com", "disney-plus.net", "bamgrid.com", "dssott.com"}},
	{App: "Spotify", Category: "流媒体", Suffixes: []string{"spotify.com", "scdn.co", "spotifycdn.com"}},
	{App: "Twitch", Category: "流媒体", Suffixes: []string{"twitch.tv", "ttvnw.net", "jtvnw.net"}},
	{App: "Bilibili", Category: "流媒体", Suffixes: []string{"bilibili.com", "bilivideo.com", "hdslb.com", "b23.tv"}},
	{App: "Telegram", Category: "通讯社交", Suffixes: []string{"telegram.org", "t.me", "telegra.ph", "tdesktop.com", "telesco.pe"}},
	{App: "Discord", Category: "通讯社交", Suffixes: []string{"discord.com", "discordapp.com", "discordapp.net", "discord.gg"}},
	{App: "X (Twitter)", Category: "通讯社交", Suffixes: []string{"x.com", "twitter.com", "twimg.com", "t.co"}},
	{App: "Facebook / Meta", Category: "通讯社交", Suffixes: []string{"facebook.com", "fbcdn.net", "fb.com", "messenger.com", "meta.com"}},
	{App: "Instagram", Category: "通讯社交", Suffixes: []string{"instagram.com", "cdninstagram.com"}},
	{App: "WhatsApp", Category: "通讯社交", Suffixes: []string{"whatsapp.com", "whatsapp.net"}},
	{App: "Reddit", Category: "通讯社交", Suffixes: []string{"reddit.com", "redd.it", "redditmedia.com", "redditstatic.com"}},
	{App: "LinkedIn", Category: "办公协作", Suffixes: []string{"linkedin.com", "licdn.com"}},
	{App: "Notion", Category: "办公协作", Suffixes: []string{"notion.so", "notion.site", "notion-static.com"}},
	{App: "Slack", Category: "办公协作", Suffixes: []string{"slack.com", "slack-edge.com", "slack-msgs.com"}},
	{App: "Zoom", Category: "办公协作", Suffixes: []string{"zoom.us", "zoomgov.com", "zoom.com"}},
	{App: "Google Drive", Category: "网盘下载", Suffixes: []string{"drive.google.com", "docs.google.com", "drive.usercontent.google.com"}},
	{App: "OneDrive", Category: "网盘下载", Suffixes: []string{"onedrive.live.com", "onedrive.com", "1drv.ms", "1drv.com", "sharepoint.com", "sharepointonline.com", "storage.live.com"}},
	{App: "MEGA", Category: "网盘下载", Suffixes: []string{"mega.nz", "mega.co.nz", "mega.io"}},
	{App: "Dropbox", Category: "网盘下载", Suffixes: []string{"dropbox.com", "dropboxapi.com", "dropboxstatic.com", "dropboxusercontent.com"}},
	{App: "PikPak / TeraBox", Category: "网盘下载", Suffixes: []string{"pikpak.me", "mypikpak.com", "terabox.com", "teraboxcdn.com"}},
	{App: "国内网盘 (百度/阿里/115/夸克)", Category: "网盘下载", Suffixes: []string{"baidupcs.com", "pan.baidu.com", "aliyundrive.com", "alipan.com", "115.com", "115cdn.com", "quark.cn"}},
	{App: "海外网盘 (MediaFire/Gofile/Box)", Category: "网盘下载", Suffixes: []string{"mediafire.com", "gofile.io", "pixeldrain.com", "pcloud.com", "box.com", "boxcdn.net", "rapidgator.net", "katfile.com"}},
	{App: "HuggingFace", Category: "开发与下载", Suffixes: []string{"huggingface.co", "hf.co"}},
	{App: "LINE", Category: "通讯社交", Suffixes: []string{"line.me", "line-scdn.net", "line-apps.com"}},
	{App: "GitHub", Category: "开发与云", Suffixes: []string{"github.com", "githubusercontent.com", "githubassets.com", "github.io"}},
	{App: "Docker / 镜像源", Category: "开发与云", Suffixes: []string{"docker.io", "docker.com", "ghcr.io", "gcr.io", "quay.io"}},
	{App: "npm / PyPI", Category: "开发与云", Suffixes: []string{"npmjs.org", "npmjs.com", "pypi.org", "pythonhosted.org"}},
	{App: "Speedtest", Category: "测速", Suffixes: []string{"speedtest.net", "ooklaserver.net", "fast.com"}},
	{App: "Apple / iCloud", Category: "系统服务", Suffixes: []string{"apple.com", "icloud.com", "icloud-content.com", "mzstatic.com", "cdn-apple.com"}},
	{App: "Google", Category: "系统服务", Suffixes: []string{"google.com", "googleapis.com", "gstatic.com", "googleusercontent.com", "gvt1.com", "gvt2.com"}},
	{App: "Microsoft", Category: "系统服务", Suffixes: []string{"microsoft.com", "live.com", "office.com", "office365.com", "windows.com", "windowsupdate.com", "msedge.net", "bing.com"}},
	{App: "Cloudflare", Category: "开发与云", Suffixes: []string{"cloudflare.com", "cloudflareclient.com", "cloudflare-dns.com", "1.1.1.1"}},
	{App: "Amazon / AWS", Category: "开发与云", Suffixes: []string{"amazonaws.com", "amazon.com", "cloudfront.net", "media-amazon.com"}},
	{App: "Steam", Category: "游戏", Suffixes: []string{"steampowered.com", "steamcommunity.com", "steamstatic.com", "steamcontent.com"}},
	{App: "Wikipedia", Category: "资讯", Suffixes: []string{"wikipedia.org", "wikimedia.org"}},
}

func classifyHostApp(host string) (string, string) {
	clean := strings.ToLower(strings.TrimSpace(strings.TrimSuffix(host, ".")))
	if clean == "" {
		return "未知", "其他"
	}
	if net.ParseIP(clean) != nil {
		return "直连 IP", "其他"
	}
	for _, rule := range knownAppRules {
		for _, suffix := range rule.Suffixes {
			if clean == suffix || strings.HasSuffix(clean, "."+suffix) {
				return rule.App, rule.Category
			}
		}
	}
	return "其他域名", "其他"
}

// GetIPMonitorApps pre-aggregates the node's Xray access log via awk over SSH
// and returns app, domain, and user request statistics.
func (s *RemoteDeployService) GetIPMonitorApps(ctx context.Context, config *DeployConfig, windowMinutes int, filterIP string, filterUserID int64, limit int) (*IPMonitorAppsReport, error) {
	if err := validateNetworkOptimizationConfig(config); err != nil {
		return nil, err
	}
	filterIP = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(filterIP), "::ffff:"))
	if filterIP != "" && net.ParseIP(filterIP) == nil {
		return nil, fmt.Errorf("筛选 IP 格式无效")
	}
	if windowMinutes < 0 {
		windowMinutes = 60
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}

	client, err := s.connectSSH(config)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	script := fmt.Sprintf(`bash <<'VPANEL_APPS_EOF'
set -u
XRAY_CONF=""
for cand in /usr/local/etc/xray/config.json /etc/xray/config.json; do
  if [ -f "$cand" ]; then
    XRAY_CONF="$cand"
    break
  fi
done
LOG_PATH="/tmp/vpanel-xray-access.log"
if [ ! -s "$LOG_PATH" ] && [ -n "$XRAY_CONF" ]; then
  DETECTED=$(sed -n 's/.*"access"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$XRAY_CONF" | head -n 1)
  if [ -n "$DETECTED" ] && [ "$DETECTED" != "none" ] && [ -s "$DETECTED" ]; then
    LOG_PATH="$DETECTED"
  fi
fi
WINDOW_MIN=%d
FILTER_IP=%q
FILTER_UID=%d
CUTOFF=""
if [ "$WINDOW_MIN" -gt 0 ]; then
  CUTOFF=$(date -d "-${WINDOW_MIN} minutes" '+%%Y/%%m/%%d %%H:%%M:%%S' 2>/dev/null || true)
fi
if [ -s "$LOG_PATH" ]; then
  echo "LOG_AVAILABLE=1"
  echo "---AGG---"
  tail -n 200000 "$LOG_PATH" 2>/dev/null | awk -v cutoff="$CUTOFF" -v fip="$FILTER_IP" -v fuid="$FILTER_UID" '
    index($0, " accepted ") == 0 { next }
    {
      ts = $1 " " substr($2, 1, 8)
      if (cutoff != "" && ts < cutoff) next

      src = ""; dest = ""; uid = 0
      for (i = 3; i <= NF; i++) {
        if ($i == "from" && i + 1 <= NF) {
          s = $(i + 1)
          sub(/^(tcp|udp):/, "", s)
          sub(/:[^:]*$/, "", s)
          gsub(/[\[\]]/, "", s)
          sub(/^::ffff:/, "", s)
          src = s
        } else if ($i == "accepted" && i + 1 <= NF) {
          d = $(i + 1)
          sub(/^(tcp|udp):/, "", d)
          sub(/:[^:]*$/, "", d)
          gsub(/[\[\]]/, "", d)
          dest = tolower(d)
        } else if ($i ~ /^user-[0-9]+-proxy-[0-9]+$/) {
          u = $i
          sub(/^user-/, "", u)
          sub(/-proxy-.*$/, "", u)
          uid = u + 0
        }
      }
      if (src == "" || dest == "" || src ~ /^127\./ || src == "::1") next
      if (fip != "" && tolower(src) != tolower(fip)) next
      if (fuid > 0 && uid != fuid) next

      k = dest "\t" src "\t" uid
      cnt[k]++
      if (ts > last[k]) last[k] = ts
    }
    END {
      for (k in cnt) {
        printf "%%s\t%%d\t%%s\n", k, cnt[k], last[k]
      }
    }
  '
else
  echo "LOG_AVAILABLE=0"
fi
echo "---OUTBOUND_STATS---"
API_PORT=""
if [ -n "$XRAY_CONF" ]; then
  if command -v python3 >/dev/null 2>&1; then
    API_PORT=$(python3 -c '
import json, sys
try:
    cfg = json.load(open(sys.argv[1]))
    for ib in cfg.get("inbounds") or []:
        if ib.get("tag") == "api" and ib.get("port"):
            print(ib["port"]); break
except Exception:
    pass
' "$XRAY_CONF" 2>/dev/null || true)
  fi
  if [ -z "$API_PORT" ]; then
    API_PORT=$(awk '
      /"tag"[[:space:]]*:[[:space:]]*"api"/ { in_api=1 }
      in_api && /"port"[[:space:]]*:/ {
        s=$0; sub(/.*"port"[[:space:]]*:[[:space:]]*/, "", s); sub(/[^0-9].*/, "", s)
        if (s != "") { print s; exit }
      }
      in_api && /}/ { in_api=0 }
    ' "$XRAY_CONF" 2>/dev/null || true)
  fi
fi
if [ -z "$API_PORT" ]; then
  API_PORT=$(ss -Hltpn 2>/dev/null | awk '/xray/ && /127\.0\.0\.1:/ { s=$4; sub(/.*:/, "", s); if (s ~ /^[0-9]+$/) { print s; exit } }' || true)
fi
XRAY_BIN=$(command -v xray 2>/dev/null || echo "/usr/local/bin/xray")
if [ ! -x "$XRAY_BIN" ] && [ -x /usr/bin/xray ]; then
  XRAY_BIN="/usr/bin/xray"
fi
if [ -n "$API_PORT" ] && [ -x "$XRAY_BIN" ]; then
  "$XRAY_BIN" api statsquery --server="127.0.0.1:${API_PORT}" -pattern "outbound>>>" 2>/dev/null || true
fi
VPANEL_APPS_EOF`, windowMinutes, filterIP, filterUserID)

	stdout, stderr, err := s.runRemoteCommand(ctx, client, script, ipMonQueryTimeout)
	if err != nil {
		return nil, fmt.Errorf("读取节点应用请求日志失败: %s", firstNonEmpty(strings.TrimSpace(stderr), err.Error()))
	}
	return parseIPMonitorAppsAggOutput(stdout, windowMinutes, filterIP, filterUserID, limit), nil
}

func parseIPMonitorAppsAggOutput(raw string, windowMinutes int, filterIP string, filterUserID int64, limit int) *IPMonitorAppsReport {
	report := &IPMonitorAppsReport{
		WindowMinutes: windowMinutes,
		FilterIP:      filterIP,
		FilterUserID:  filterUserID,
		Users:         []IPMonitorAppUserRow{},
		Apps:          []IPMonitorAppRow{},
		Domains:       []IPMonitorDomainRow{},
	}

	type appAgg struct {
		app      string
		category string
		requests int64
		ips      map[string]struct{}
		users    map[int64]struct{}
		domains  map[string]int64
		lastSeen string
	}
	type domainAgg struct {
		domain   string
		app      string
		category string
		requests int64
		ips      map[string]struct{}
		users    map[int64]struct{}
		lastSeen string
	}

	appsMap := make(map[string]*appAgg)
	domainsMap := make(map[string]*domainAgg)
	usersCount := make(map[int64]int64)
	allIPs := make(map[string]struct{})
	section := "head"
	var outboundStatsLines []string

	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if trimmed == "---AGG---" {
			section = "agg"
			continue
		}
		if trimmed == "---OUTBOUND_STATS---" {
			section = "outbound_stats"
			continue
		}
		if section == "head" {
			if strings.HasPrefix(trimmed, "LOG_AVAILABLE=") {
				report.LogAvailable = strings.TrimPrefix(trimmed, "LOG_AVAILABLE=") == "1"
			}
			continue
		}
		if section == "outbound_stats" {
			outboundStatsLines = append(outboundStatsLines, trimmed)
			continue
		}

		parts := strings.Split(line, "\t")
		if len(parts) < 4 {
			continue
		}
		destHost := strings.ToLower(strings.TrimSpace(parts[0]))
		srcIP := strings.TrimPrefix(strings.TrimSpace(parts[1]), "::ffff:")
		uid, _ := strconv.ParseInt(strings.TrimSpace(parts[2]), 10, 64)
		cnt, _ := strconv.ParseInt(strings.TrimSpace(parts[3]), 10, 64)
		lastSeen := ""
		if len(parts) >= 5 {
			lastSeen = strings.TrimSpace(parts[4])
		}
		if destHost == "" || srcIP == "" || cnt <= 0 {
			continue
		}

		appName, category := classifyHostApp(destHost)
		report.TotalRequests += cnt
		allIPs[srcIP] = struct{}{}
		if uid > 0 {
			usersCount[uid] += cnt
		}

		a, ok := appsMap[appName]
		if !ok {
			a = &appAgg{
				app:      appName,
				category: category,
				ips:      make(map[string]struct{}),
				users:    make(map[int64]struct{}),
				domains:  make(map[string]int64),
			}
			appsMap[appName] = a
		}
		a.requests += cnt
		a.ips[srcIP] = struct{}{}
		if uid > 0 {
			a.users[uid] = struct{}{}
		}
		a.domains[destHost] += cnt
		if lastSeen > a.lastSeen {
			a.lastSeen = lastSeen
		}

		d, ok := domainsMap[destHost]
		if !ok {
			d = &domainAgg{
				domain:   destHost,
				app:      appName,
				category: category,
				ips:      make(map[string]struct{}),
				users:    make(map[int64]struct{}),
			}
			domainsMap[destHost] = d
		}
		d.requests += cnt
		d.ips[srcIP] = struct{}{}
		if uid > 0 {
			d.users[uid] = struct{}{}
		}
		if lastSeen > d.lastSeen {
			d.lastSeen = lastSeen
		}
	}

	report.UniqueIPs = len(allIPs)
	report.UniqueDomains = len(domainsMap)

	userRows := make([]IPMonitorAppUserRow, 0, len(usersCount))
	for uid, cnt := range usersCount {
		userRows = append(userRows, IPMonitorAppUserRow{UserID: uid, Requests: cnt})
	}
	sort.Slice(userRows, func(i, j int) bool {
		if userRows[i].Requests != userRows[j].Requests {
			return userRows[i].Requests > userRows[j].Requests
		}
		return userRows[i].UserID < userRows[j].UserID
	})
	report.Users = userRows

	sortedInt64Keys := func(m map[int64]struct{}) []int64 {
		if len(m) == 0 {
			return nil
		}
		out := make([]int64, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
		return out
	}

	appRows := make([]IPMonitorAppRow, 0, len(appsMap))
	for _, a := range appsMap {
		type domCount struct {
			domain string
			count  int64
		}
		dcs := make([]domCount, 0, len(a.domains))
		for dom, cnt := range a.domains {
			dcs = append(dcs, domCount{domain: dom, count: cnt})
		}
		sort.Slice(dcs, func(i, j int) bool {
			if dcs[i].count != dcs[j].count {
				return dcs[i].count > dcs[j].count
			}
			return dcs[i].domain < dcs[j].domain
		})
		topDomains := make([]string, 0, 3)
		for i := 0; i < len(dcs) && i < 3; i++ {
			topDomains = append(topDomains, dcs[i].domain)
		}
		var share float64
		if report.TotalRequests > 0 {
			share = math.Round(float64(a.requests)*1000/float64(report.TotalRequests)) / 10
		}
		appRows = append(appRows, IPMonitorAppRow{
			App:        a.app,
			Category:   a.category,
			Requests:   a.requests,
			SharePct:   share,
			UniqueIPs:  len(a.ips),
			UserIDs:    sortedInt64Keys(a.users),
			TopDomains: topDomains,
			LastSeen:   a.lastSeen,
		})
	}
	sort.Slice(appRows, func(i, j int) bool {
		if appRows[i].Requests != appRows[j].Requests {
			return appRows[i].Requests > appRows[j].Requests
		}
		return appRows[i].App < appRows[j].App
	})
	for i := range appRows {
		appRows[i].Rank = i + 1
	}
	report.Apps = appRows

	domainRows := make([]IPMonitorDomainRow, 0, len(domainsMap))
	for _, d := range domainsMap {
		var share float64
		if report.TotalRequests > 0 {
			share = math.Round(float64(d.requests)*1000/float64(report.TotalRequests)) / 10
		}
		domainRows = append(domainRows, IPMonitorDomainRow{
			Domain:    d.domain,
			App:       d.app,
			Category:  d.category,
			Requests:  d.requests,
			SharePct:  share,
			UniqueIPs: len(d.ips),
			UserIDs:   sortedInt64Keys(d.users),
			LastSeen:  d.lastSeen,
		})
	}
	sort.Slice(domainRows, func(i, j int) bool {
		if domainRows[i].Requests != domainRows[j].Requests {
			return domainRows[i].Requests > domainRows[j].Requests
		}
		return domainRows[i].Domain < domainRows[j].Domain
	})
	if limit > 0 && len(domainRows) > limit {
		domainRows = domainRows[:limit]
	}
	for i := range domainRows {
		domainRows[i].Rank = i + 1
	}
	report.Domains = domainRows
	report.CategoryTraffic, report.CategoryStatsSync = parseXrayOutboundCategoryStats(strings.Join(outboundStatsLines, "\n"))

	return report
}

var xrayOutboundStatNamePattern = regexp.MustCompile(`"name"\s*:\s*"outbound>>>([^">]+)>>>traffic>>>(uplink|downlink)"`)
var xrayOutboundStatValPattern = regexp.MustCompile(`"value"\s*:\s*"?(\d+)"?`)

func parseXrayOutboundCategoryStats(raw string) ([]IPMonitorCategoryTrafficRow, bool) {
	labels := map[string]string{
		"direct-youtube":   "YouTube 视频",
		"direct-tiktok":    "TikTok 短视频",
		"direct-netflix":   "Netflix 奈飞",
		"direct-disney":    "Disney+ / Twitch / B站",
		"direct-gdrive":    "Google Drive 网盘",
		"direct-onedrive":  "OneDrive 网盘",
		"direct-netdisk":   "网盘下载 (MEGA/Dropbox/115等)",
		"direct-icloud":    "Apple / iCloud 下载",
		"direct-steam":     "Steam / 游戏下载",
		"direct-github":    "GitHub / 镜像 / HuggingFace",
		"direct-telegram":  "Telegram 电报",
		"direct-x":         "X / Instagram / Facebook",
		"direct-discord":   "Discord / WhatsApp",
		"direct-ai":        "AI 工具 (ChatGPT/Claude/Gemini)",
		"direct-speedtest": "测速工具 (Speedtest/Fast)",
		"direct-google":    "Google / Play 商店",
		// Legacy tags for nodes not yet re-synced
		"direct-streaming": "流媒体 (旧版分类)",
		"direct-social":    "通讯社交 (旧版分类)",
		"direct-dev":       "开发与下载 (旧版分类)",
		"direct":           "其他直连流量",
	}

	type counters struct {
		up   int64
		down int64
	}
	byTag := make(map[string]*counters)
	hasTaggedCategory := false

	var curTag, curDir string
	for _, line := range strings.Split(raw, "\n") {
		if m := xrayOutboundStatNamePattern.FindStringSubmatch(line); len(m) == 3 {
			curTag = m[1]
			curDir = m[2]
			if _, ok := labels[curTag]; ok {
				if _, exists := byTag[curTag]; !exists {
					byTag[curTag] = &counters{}
				}
				if curTag != "direct" {
					hasTaggedCategory = true
				}
			}
		}
		if curTag != "" {
			if m := xrayOutboundStatValPattern.FindStringSubmatch(line); len(m) == 2 {
				val, _ := strconv.ParseInt(m[1], 10, 64)
				if c, ok := byTag[curTag]; ok {
					if curDir == "uplink" {
						c.up += val
					} else {
						c.down += val
					}
				}
				curTag = ""
				curDir = ""
			}
		}
	}

	if len(byTag) == 0 {
		return nil, false
	}

	var totalAll int64
	rows := make([]IPMonitorCategoryTrafficRow, 0, len(byTag))
	for tag, c := range byTag {
		total := c.up + c.down
		totalAll += total
		rows = append(rows, IPMonitorCategoryTrafficRow{
			Tag:      tag,
			Label:    labels[tag],
			Upload:   c.up,
			Download: c.down,
			Total:    total,
		})
	}
	if totalAll > 0 {
		nonZero := rows[:0]
		for _, r := range rows {
			if r.Total > 0 {
				nonZero = append(nonZero, r)
			}
		}
		rows = nonZero
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Download != rows[j].Download {
			return rows[i].Download > rows[j].Download
		}
		if rows[i].Total != rows[j].Total {
			return rows[i].Total > rows[j].Total
		}
		return rows[i].Tag < rows[j].Tag
	})
	for i := range rows {
		if totalAll > 0 {
			rows[i].SharePct = math.Round(float64(rows[i].Total)*1000/float64(totalAll)) / 10
		}
	}
	return rows, hasTaggedCategory
}
