package node

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// NetworkQualityResult contains measurements collected without changing node
// status, proxy configuration, or protocol settings.
type NetworkQualityResult struct {
	Status           string    `json:"status"`
	Source           string    `json:"source"`
	CheckedAt        time.Time `json:"checked_at"`
	IPv4LossPercent  float64   `json:"ipv4_loss_percent"`
	IPv6LossPercent  float64   `json:"ipv6_loss_percent"`
	IPv4LatencyMs    float64   `json:"ipv4_latency_ms"`
	IPv6LatencyMs    float64   `json:"ipv6_latency_ms"`
	MTUv4            int       `json:"mtu_v4"`
	MTUv6            int       `json:"mtu_v6"`
	SingleStreamMbps float64   `json:"single_stream_mbps"`
	MultiStreamMbps  float64   `json:"multi_stream_mbps"`
	Message          string    `json:"message"`
	Logs             string    `json:"logs"`
}

var qualityMetricPattern = regexp.MustCompile(`^VPANEL_QUALITY_([A-Z0-9_]+)=(.*)$`)

// CollectNetworkQuality performs read-only diagnostics on the node over SSH.
// The script uses short bounded probes and never writes sysctl, firewall, or
// Xray configuration.
func (s *RemoteDeployService) CollectNetworkQuality(ctx context.Context, config *DeployConfig) (*NetworkQualityResult, error) {
	if err := validateNetworkOptimizationConfig(config); err != nil {
		return nil, err
	}
	client, err := s.connectSSH(config)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	stdout, stderr, err := s.executeCommandOutput(ctx, client, networkQualityProbeScriptForHost(config.Host), 90*time.Second)
	logs := strings.TrimSpace(strings.Join(filterNonEmptyStrings(stdout, stderr), "\n"))
	result := &NetworkQualityResult{Status: "failed", Source: "ssh", CheckedAt: time.Now().UTC(), Logs: logs}
	values := make(map[string]string)
	for _, line := range strings.Split(stdout, "\n") {
		match := qualityMetricPattern.FindStringSubmatch(strings.TrimSpace(line))
		if len(match) == 3 {
			values[match[1]] = strings.TrimSpace(match[2])
		}
	}
	result.IPv4LossPercent = parseQualityFloat(values["IPV4_LOSS"])
	result.IPv6LossPercent = parseQualityFloat(values["IPV6_LOSS"])
	result.IPv4LatencyMs = parseQualityFloat(values["IPV4_LATENCY"])
	result.IPv6LatencyMs = parseQualityFloat(values["IPV6_LATENCY"])
	result.MTUv4 = parseQualityInt(values["MTU4"])
	result.MTUv6 = parseQualityInt(values["MTU6"])
	result.SingleStreamMbps = parseQualityFloat(values["SINGLE_MBPS"])
	result.MultiStreamMbps = parseQualityFloat(values["MULTI_MBPS"])
	result.Message = values["MESSAGE"]
	if err != nil {
		if result.Message == "" {
			result.Message = err.Error()
		}
		return result, err
	}
	if result.IPv4LatencyMs > 0 || result.IPv6LatencyMs > 0 || result.SingleStreamMbps > 0 || result.MultiStreamMbps > 0 {
		result.Status = "success"
	} else {
		result.Status = "partial"
	}
	return result, nil
}

func parseQualityFloat(value string) float64 {
	number, _ := strconv.ParseFloat(strings.TrimSpace(value), 64)
	return number
}

func parseQualityInt(value string) int {
	number, _ := strconv.Atoi(strings.TrimSpace(value))
	return number
}

func networkQualityProbeScriptForHost(host string) string {
	return fmt.Sprintf(`
set +e
export LC_ALL=C
HOST=%s
PING_BIN=$(command -v ping 2>/dev/null || true)
CURL_BIN=$(command -v curl 2>/dev/null || true)
probe_ping() {
  family="$1"
  if [ -z "$PING_BIN" ]; then printf '0 0'; return; fi
  out=$($PING_BIN "$family" -n -c 5 -W 2 "$HOST" 2>/dev/null)
  loss=$(printf '%%s\n' "$out" | sed -n 's/.*\\([0-9.]*\\)%% \\+packet loss.*/\\1/p' | tail -1)
  avg=$(printf '%%s\n' "$out" | sed -n 's/.*= [^/]*\/\([^/]*\)\/.* ms/\1/p' | tail -1)
  printf '%%s %%s' "${loss:-100}" "${avg:-0}"
}
probe_mtu() {
  family="$1"; base=1472
  [ "$family" = "-6" ] && base=1452
  if [ -z "$PING_BIN" ]; then printf '0'; return; fi
  size=$base
  while [ "$size" -ge 1200 ]; do
    mtu_args=""
    # iputils ping supports -M do for IPv4. IPv6 PMTUD uses the kernel's
    # route/packet handling and many distributions reject -M with -6.
    [ "$family" = "-4" ] && mtu_args="-M do"
    if $PING_BIN "$family" -n -c 1 -W 2 $mtu_args -s "$size" "$HOST" >/dev/null 2>&1; then
      printf '%%s' "$((size + 28))"; return
    fi
    size=$((size - 10))
  done
  printf '0'
}
V4=$(probe_ping -4); V6=$(probe_ping -6)
printf 'VPANEL_QUALITY_IPV4_LOSS=%%s\n' "$(printf '%%s' "$V4" | awk '{print $1}')"
printf 'VPANEL_QUALITY_IPV4_LATENCY=%%s\n' "$(printf '%%s' "$V4" | awk '{print $2}')"
printf 'VPANEL_QUALITY_IPV6_LOSS=%%s\n' "$(printf '%%s' "$V6" | awk '{print $1}')"
printf 'VPANEL_QUALITY_IPV6_LATENCY=%%s\n' "$(printf '%%s' "$V6" | awk '{print $2}')"
printf 'VPANEL_QUALITY_MTU4=%%s\n' "$(probe_mtu -4)"
printf 'VPANEL_QUALITY_MTU6=%%s\n' "$(probe_mtu -6)"
if [ -n "$CURL_BIN" ]; then
  speed=$($CURL_BIN -4 -L --connect-timeout 5 --max-time 15 -o /dev/null -sS -w '%%{speed_download}' 'https://speed.cloudflare.com/__down?bytes=2000000' 2>/dev/null)
  multi_tmp=$(mktemp 2>/dev/null || true)
  if [ -n "$multi_tmp" ]; then
    : > "$multi_tmp"
    for stream in 1 2 3 4; do
      ($CURL_BIN -4 -L --connect-timeout 5 --max-time 20 -o /dev/null -sS -w '%%{speed_download}\n' 'https://speed.cloudflare.com/__down?bytes=4000000' 2>/dev/null || printf '0\n') >> "$multi_tmp" &
    done
    wait
    multi=$(awk '{sum += $1} END {print sum+0}' "$multi_tmp")
    rm -f "$multi_tmp"
  else
    multi=0
  fi
  awk -v s="${speed:-0}" 'BEGIN { printf "VPANEL_QUALITY_SINGLE_MBPS=%%.3f\n", s*8/1000000 }'
  awk -v s="${multi:-0}" 'BEGIN { printf "VPANEL_QUALITY_MULTI_MBPS=%%.3f\n", s*8/1000000 }'
else
  printf 'VPANEL_QUALITY_SINGLE_MBPS=0\nVPANEL_QUALITY_MULTI_MBPS=0\n'
fi
printf 'VPANEL_QUALITY_MESSAGE=read-only SSH probes completed\n'
`, qualityShellQuote(host))
}

func qualityShellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}
