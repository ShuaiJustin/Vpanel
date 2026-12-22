package node

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestParseIPQualityOutput_StandardJSON(t *testing.T) {
	raw := `some banner text
---VPANEL-IPQUALITY-JSON-START---
{
  "Head": {
    "IP": "176.122.*.*",
    "Version": "v2026-11-07"
  },
  "IP": {
    "Query": "176.122.142.188",
    "Version": "IPv4"
  },
  "Info": {
    "ASN": "25820",
    "Organization": "IT7 Networks Inc",
    "TimeZone": "America/Los_Angeles",
    "City": {"Name": "Los Angeles"},
    "Region": {"Code": "US", "Name": "United States"}
  },
  "Type": {
    "Usage": {"IPinfo": "hosting", "AbuseIPDB": "Data Center"},
    "Company": {"IPinfo": "hosting"}
  },
  "Score": {
    "SCAMALYTICS": "12",
    "AbuseIPDB": "0",
    "ipapi": "0.5%"
  },
  "Media": {
    "ChatGPT": "Available",
    "Netflix": "Unlock",
    "DisneyPlus": "No",
    "YouTube": "Premium/Unlock"
  },
  "Mail": {
    "Gmail": true,
    "Outlook": false
  },
  "Blacklist": {
    "TotalChecked": 412,
    "ListedCount": 0,
    "Details": {"Spamhaus": false, "Barracuda": false}
  }
}
---VPANEL-IPQUALITY-JSON-END---`

	now := time.Now()
	report := ParseIPQualityOutput("ipv4", raw, now, 12345)

	if report.Mode != "ipv4" {
		t.Fatalf("mode = %q, want ipv4", report.Mode)
	}
	if report.IP != "176.122.142.188" {
		t.Fatalf("ip = %q, want 176.122.142.188", report.IP)
	}
	if report.ASN != "25820" || report.Organization != "IT7 Networks Inc" {
		t.Fatalf("unexpected info: asn=%q org=%q", report.ASN, report.Organization)
	}
	if report.Summary.RiskLevel != "low" {
		t.Fatalf("risk level = %q, want low", report.Summary.RiskLevel)
	}
	if report.Summary.UnlockedCount != 3 || report.Summary.TotalMediaCount != 4 {
		t.Fatalf("media unlocked = %d/%d, want 3/4", report.Summary.UnlockedCount, report.Summary.TotalMediaCount)
	}
	if len(report.Mail) != 2 {
		t.Fatalf("mail len = %d, want 2", len(report.Mail))
	}
	if report.Blacklist.TotalChecked != 412 || report.Blacklist.ListedCount != 0 {
		t.Fatalf("unexpected blacklist: %+v", report.Blacklist)
	}
}

func TestParseIPQualityOutput_FallbackRawText(t *testing.T) {
	raw := "---VPANEL-IPQUALITY-JSON-START---\nplain text output without json\n---VPANEL-IPQUALITY-JSON-END---"
	report := ParseIPQualityOutput("dual", raw, time.Now(), 500)
	if len(report.RawJSON) != 0 {
		t.Fatalf("expected empty RawJSON, got %s", string(report.RawJSON))
	}
	if report.RawOutput != "plain text output without json" {
		t.Fatalf("unexpected RawOutput: %q", report.RawOutput)
	}
	if report.Summary.RiskLevel != "unknown" {
		t.Fatalf("expected unknown risk level, got %q", report.Summary.RiskLevel)
	}
}

func TestParseIPQualityOutput_ANSIAndMultiObject(t *testing.T) {
	raw := "---VPANEL-IPQUALITY-JSON-START---\n\x1b[32mRunning...\x1b[0m\n{\"IP\":{\"Query\":\"104.168.143.145\"},\"Info\":{\"Type\":\"原生IP\",\"City\":{\"Name\":\"null\"},\"Region\":{\"Code\":\"US\",\"Name\":\"美国\"}},\"Score\":{\"AbuseIPDB\":\"null\",\"SCAMALYTICS\":\"20\"},\"Factor\":{\"CountryCode\":{\"IPinfo\":\"US\",\"ipapi\":\"US\",\"DBIP\":null},\"Proxy\":{\"IPinfo\":false,\"ipapi\":false},\"Server\":{\"IPinfo\":true,\"ipapi\":true}},\"Media\":{\"Youtube\":{\"Status\":\"中国\",\"Region\":\"\x1b31mCN\x1b32m\",\"Type\":\"\"},\"ChatGPT\":{\"Status\":\"解锁\",\"Region\":\"US\",\"Type\":\"原生\"}},\"Mail\":{\"Port25\":false,\"Gmail\":false,\"DNSBlacklist\":{\"Total\":423,\"Clean\":416,\"Marked\":2,\"Blacklisted\":5}}}\n---VPANEL-IPQUALITY-JSON-END---"
	report := ParseIPQualityOutput("dual", raw, time.Now(), 1200)
	if report.IP != "104.168.143.145" {
		t.Fatalf("ip = %q, want 104.168.143.145", report.IP)
	}
	if report.IPType != "原生IP" {
		t.Fatalf("ip_type = %q, want 原生IP", report.IPType)
	}
	if report.City != "" {
		t.Fatalf("city = %q, want empty for literal null", report.City)
	}
	if len(report.RiskScores) != 1 || report.RiskScores[0].Source != "SCAMALYTICS" {
		t.Fatalf("expected null score filtered out, got %+v", report.RiskScores)
	}
	if len(report.Factors) != 2 {
		t.Fatalf("expected 2 factors (Proxy, Server), got %+v", report.Factors)
	}
	if report.CountryConsistency == nil || !report.CountryConsistency.Consistent || report.CountryConsistency.PrimaryCode != "US" || report.CountryConsistency.CheckedCount != 2 {
		t.Fatalf("unexpected country consistency: %+v", report.CountryConsistency)
	}
	if report.Port25Open == nil || *report.Port25Open {
		t.Fatalf("expected Port25Open=false, got %v", report.Port25Open)
	}
	if report.Blacklist.TotalChecked != 423 || report.Blacklist.CleanCount != 416 || report.Blacklist.MarkedCount != 2 || report.Blacklist.ListedCount != 5 {
		t.Fatalf("unexpected Mail.DNSBlacklist parse: %+v", report.Blacklist)
	}
	if len(report.Mail) != 1 || report.Mail[0].Provider != "Gmail" {
		t.Fatalf("expected DNSBlacklist and Port25 excluded from mail list, got %+v", report.Mail)
	}
	for _, m := range report.Media {
		if m.Name == "Youtube" && m.Region != "CN" {
			t.Fatalf("expected ANSI-cleaned Youtube region CN, got %q", m.Region)
		}
		if m.Name == "ChatGPT" && m.Type != "原生" {
			t.Fatalf("expected ChatGPT type 原生, got %q", m.Type)
		}
	}
}

func TestIPQualityReputationSeparateFromMail(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{`{"Score":{"one":3,"two":20,"three":"0.05%"},"Mail":{"DNSBlacklist":{"Total":423,"Blacklisted":5}}}`, "low"},
		{`{"Mail":{"DNSBlacklist":{"Total":423,"Blacklisted":0}}}`, "unknown"},
		{`{"Score":{"one":99,"two":5,"three":"0.05%"}}`, "mixed"},
		{`{"Score":{"one":95,"two":77}}`, "high"},
		{`{"Score":{"one":12,"two":45}}`, "medium"},
		{`{"Score":{"one":12},"Factor":{"Abuser":{"a":true,"b":true}}}`, "high"},
	} {
		r := ParseIPQualityOutput("dual", tc.input, time.Now(), 12)
		if r.Summary.RiskLevel != tc.want {
			t.Errorf("%s => %+v, want %s", tc.input, r.Summary, tc.want)
		}
	}
	raw := `{"mode":"dual","ip":"104.168.*.*","risk_scores":[{"level":"low","source":"one","value":"3"}],"blacklist":{"total_checked":423,"listed_count":5},"summary":{"risk_level":"high","headline":"高风险"}}`
	s := ExtractIPQualitySummary(raw)
	if s == nil || s.RiskLevel != "low" || !strings.Contains(s.Headline, "5/423") {
		t.Fatalf("cached summary %+v", s)
	}
}

func TestIPQualityStackResults(t *testing.T) {
	a := `{"Head":{"IP":"203.0.*.*"},"Score":{"a":"20"}}`
	b := `{"IP":{"Query":"2001:db8::1"},"Score":{"a":"90"}}`
	r := ParseIPQualityOutput("dual", a+"\n"+b, time.Now(), 123)
	if r.IPVersion != "IPv4" || r.Alternate == nil || r.Alternate.IPVersion != "IPv6" || r.Alternate.Summary.RiskLevel != "high" || r.Summary.RiskLevel != "low" {
		t.Fatalf("missing stack: %+v", r.Summary)
	}
	encoded, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	summary := ExtractIPQualitySummary(string(encoded))
	if summary == nil || !strings.Contains(summary.Headline, "IPv6") || summary.RiskLevel != "mixed" {
		t.Fatalf("cached dual stack: %+v", summary)
	}
	for _, s := range []string{"unknown", "Not tested", "未知"} {
		if classifyMediaStatus(s) != "unknown" {
			t.Errorf("misleading media status %q", s)
		}
	}
	r = ParseIPQualityOutput("dual", `{"Mail":{"Port25":"unknown","test":"不可达"}}`, time.Now(), 25)
	if r.Port25Open != nil || r.Mail[0].Reachable {
		t.Fatal("misleading mail status")
	}
}
