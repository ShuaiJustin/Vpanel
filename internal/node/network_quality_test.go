package node

import (
	"os/exec"
	"strings"
	"testing"
)

func TestNetworkQualityProbeScriptIsReadOnlyAndQuotesHost(t *testing.T) {
	script := networkQualityProbeScriptForHost("2001:db8::1' && touch /tmp/should-not-exist")
	if !strings.Contains(script, "HOST='2001:db8::1'\"'\"' && touch /tmp/should-not-exist'") {
		t.Fatalf("host must be shell quoted, script was: %s", script)
	}
	for _, forbidden := range []string{"systemctl", "sysctl", "iptables", "nft ", "xray", "wg-quick", "/etc/"} {
		if strings.Contains(strings.ToLower(script), forbidden) {
			t.Fatalf("read-only probe contains configuration command %q", forbidden)
		}
	}
	for _, required := range []string{"ping", "curl", "VPANEL_QUALITY_MTU4", "VPANEL_QUALITY_MTU6", "VPANEL_QUALITY_SINGLE_MBPS", "VPANEL_QUALITY_MULTI_MBPS"} {
		if !strings.Contains(script, required) {
			t.Fatalf("probe is missing %q", required)
		}
	}
}

func TestParseQualityMetrics(t *testing.T) {
	if got := parseQualityFloat(" 12.50 "); got != 12.5 {
		t.Fatalf("unexpected float: %v", got)
	}
	if got := parseQualityInt("1500"); got != 1500 {
		t.Fatalf("unexpected int: %v", got)
	}
	if got := parseQualityFloat("not-a-number"); got != 0 {
		t.Fatalf("invalid float should be zero, got %v", got)
	}
}

func TestNetworkQualityProbeScriptHasValidShellSyntax(t *testing.T) {
	cmd := exec.Command("sh", "-n")
	cmd.Stdin = strings.NewReader(networkQualityProbeScriptForHost("2001:db8::1"))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("probe shell syntax invalid: %v\n%s", err, output)
	}
}
