package node

import (
	"os/exec"
	"testing"
)

func TestParseIPMonitorStatus(t *testing.T) {
	raw := "INSTALLED=1\nRUNNING=1\nACCT=1\nHEALTH=normal\t快照与事件监听正常\t1765272000\nTODAY_QUALITY=partial\t采集或监听在时段内启动或重启\t1765272000\nTODAY_LABEL=采集状态: 不完整\n---DAYS---\n2026-12-09\n2026-12-08\n2026-11-30\n"
	st := parseIPMonitorStatus(raw)
	if !st.Installed || !st.ServiceRunning || !st.AcctEnabled {
		t.Fatalf("unexpected flags: %+v", st)
	}
	if st.HealthStatus != "normal" || st.LastSnapshotAt != 1765272000 {
		t.Fatalf("unexpected health: %+v", st)
	}
	if st.TodayQuality != "partial" || len(st.AvailableDays) != 3 || len(st.AvailableMonths) != 2 {
		t.Fatalf("unexpected periods: %+v", st)
	}

	// Regression: externally installed ipmon.service running without vpanel-ipmon.sh
	ext := parseIPMonitorStatus("INSTALLED=0\nRUNNING=1\nACCT=1\n---DAYS---\n")
	if !ext.Installed || !ext.ServiceRunning || ext.HealthStatus != "normal" {
		t.Fatalf("expected running external ipmon to be treated as installed & normal: %+v", ext)
	}
}

func TestParseIPMonitorLiveOutput(t *testing.T) {
	raw := "1.2.3.4\t5\t443,18443\n8.8.8.8\t12\t443\n2606:4700::1\t2\t443\n"
	rep := parseIPMonitorLiveOutput(raw, 2)
	if rep.TotalIPs != 3 || rep.TotalConnections != 19 {
		t.Fatalf("unexpected totals: %+v", rep)
	}
	if len(rep.Rows) != 2 || rep.Rows[0].IP != "8.8.8.8" || rep.Rows[0].Connections != 12 {
		t.Fatalf("unexpected sorted rows: %+v", rep.Rows)
	}
}

func TestParseIPMonitorTrafficOutput(t *testing.T) {
	raw := "QUALITY=采集状态: 未发现已知缺口\nDAYS=5\n---ROWS---\n1.1.1.1\t1000\t3000\t10\t2026-12-09T01:00:00\t2026-12-09T12:00:00\n::ffff:2.2.2.2\t5000\t1000\t20\t2026-12-09T02:00:00\t2026-12-09T13:00:00\n"
	rep := parseIPMonitorTrafficOutput("2026-12", "month", 0, raw, 10)
	if rep.DaysWithData != 5 || rep.TotalIPs != 2 || rep.TotalBytes != 10000 {
		t.Fatalf("unexpected totals: %+v", rep)
	}
	if len(rep.Rows) != 2 || rep.Rows[0].IP != "2.2.2.2" || rep.Rows[0].SharePct != 60.0 {
		t.Fatalf("unexpected top row: %+v", rep.Rows)
	}
}

func TestParseIPMonitorIPHistory(t *testing.T) {
	raw := "2026-12-08\t100\t200\n2026-12-09\t400\t600\n"
	rep := parseIPMonitorIPHistory("1.2.3.4", raw)
	if rep.TotalBytes != 1300 || len(rep.Rows) != 2 || rep.Rows[0].Date != "2026-12-09" {
		t.Fatalf("unexpected history: %+v", rep)
	}
}

func TestParseIPMonitorAppsOutput(t *testing.T) {
	raw := "LOG_AVAILABLE=1\n---AGG---\nwww.youtube.com\t1.2.3.4\t1\t15\t2026/12/09 18:10:01\nrr1---sn.googlevideo.com\t1.2.3.4\t1\t25\t2026/12/09 18:11:02\napi.openai.com\t5.6.7.8\t2\t10\t2026/12/09 18:12:03\ndrive.google.com\t5.6.7.8\t2\t10\t2026/12/09 18:13:04\n---OUTBOUND_STATS---\n{\n  \"stat\": [\n    {\"name\": \"outbound>>>direct-youtube>>>traffic>>>downlink\", \"value\": \"104857600\"},\n    {\"name\": \"outbound>>>direct-youtube>>>traffic>>>uplink\", \"value\": \"1048576\"},\n    {\"name\": \"outbound>>>direct-netdisk>>>traffic>>>downlink\", \"value\": \"52428800\"},\n    {\"name\": \"outbound>>>direct-tiktok>>>traffic>>>downlink\", \"value\": \"0\"},\n    {\"name\": \"outbound>>>direct>>>traffic>>>downlink\", \"value\": \"20971520\"}\n  ]\n}\n"
	rep := parseIPMonitorAppsAggOutput(raw, 60, "", 0, 20)
	if !rep.LogAvailable || rep.TotalRequests != 60 || rep.UniqueIPs != 2 || rep.UniqueDomains != 4 {
		t.Fatalf("unexpected summary: %+v", rep)
	}
	if len(rep.Users) != 2 || rep.Users[0].UserID != 1 || rep.Users[0].Requests != 40 {
		t.Fatalf("unexpected users: %+v", rep.Users)
	}
	if len(rep.Apps) != 3 || rep.Apps[0].App != "YouTube" || rep.Apps[0].Requests != 40 {
		t.Fatalf("unexpected top app: %+v", rep.Apps)
	}
	if len(rep.Apps[0].UserIDs) != 1 || rep.Apps[0].UserIDs[0] != 1 {
		t.Fatalf("expected user_id=1 on YouTube app: %+v", rep.Apps[0])
	}
	if !rep.CategoryStatsSync || len(rep.CategoryTraffic) != 3 || rep.CategoryTraffic[0].Tag != "direct-youtube" || rep.CategoryTraffic[0].Download != 104857600 || rep.CategoryTraffic[1].Tag != "direct-netdisk" {
		t.Fatalf("unexpected category traffic: sync=%v rows=%+v", rep.CategoryStatsSync, rep.CategoryTraffic)
	}
}

func TestIPMonitorOfflineDependencies(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("requires bash")
	}
	cmd := exec.Command("bash", "-c", `
IPMON_LIB_ONLY=1 source ./ipmon_script.sh
PATH=/nonexistent
conntrack() { :; }
ip() { :; }
ss() { :; }
nft() { :; }
yum() { called=yes; return 1; }
called=no
ipmon_install_dependencies || exit 1
[[ $called == no ]] || exit 1
unset -f nft
if ipmon_install_dependencies; then exit 1; fi
[[ $called == yes ]]
`)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("dependency check: %v: %s", err, out)
	}
}
