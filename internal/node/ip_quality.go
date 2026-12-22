package node

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var ansiEscapePattern = regexp.MustCompile(`\x1b\[?[0-9;]*[a-zA-Z]`)

const (
	ipQualityCommandTimeout = 180 * time.Second
	ipQualityJSONStartMark  = "---VPANEL-IPQUALITY-JSON-START---"
	ipQualityJSONEndMark    = "---VPANEL-IPQUALITY-JSON-END---"
)

// IPQualityScoreItem represents a single risk-database score entry.
type IPQualityScoreItem struct {
	Source string `json:"source"`
	Value  string `json:"value"`
	Level  string `json:"level"` // low, medium, high, unknown
}

// IPQualityMediaItem represents a single streaming/AI service unlock result.
type IPQualityMediaItem struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Region string `json:"region,omitempty"`
	Type   string `json:"type,omitempty"`
	Level  string `json:"level"` // unlocked, limited, blocked, unknown
}

// IPQualityMailItem represents reachability to a major mail provider.
type IPQualityMailItem struct {
	Provider  string `json:"provider"`
	Reachable bool   `json:"reachable"`
	Status    string `json:"status,omitempty"`
}

// IPQualityBlacklistSummary summarizes DNSBL blacklist checks.
type IPQualityBlacklistSummary struct {
	TotalChecked  int      `json:"total_checked"`
	CleanCount    int      `json:"clean_count,omitempty"`
	MarkedCount   int      `json:"marked_count,omitempty"`
	ListedCount   int      `json:"listed_count"`
	ListedSources []string `json:"listed_sources,omitempty"`
}

// IPQualitySummary provides high-level badges for quick scanning.
type IPQualitySummary struct {
	RiskLevel       string `json:"risk_level"` // low, medium, high, mixed, unknown
	IPType          string `json:"ip_type,omitempty"`
	Headline        string `json:"headline"`
	UnlockedCount   int    `json:"unlocked_count"`
	TotalMediaCount int    `json:"total_media_count"`
}

// IPQualityFactorItem summarizes one boolean risk factor across multiple databases.
type IPQualityFactorItem struct {
	Key          string          `json:"key"`
	Label        string          `json:"label"`
	FlaggedCount int             `json:"flagged_count"`
	CheckedCount int             `json:"checked_count"`
	Sources      map[string]bool `json:"sources,omitempty"`
}

// IPQualityCountryConsistency checks whether all risk databases agree on the IP's country code.
type IPQualityCountryConsistency struct {
	Consistent   bool              `json:"consistent"`
	PrimaryCode  string            `json:"primary_code,omitempty"`
	CheckedCount int               `json:"checked_count"`
	Codes        map[string]string `json:"codes,omitempty"`
}

// IPQualityReport stores normalized and raw results from xykt/IPQuality.
type IPQualityReport struct {
	Mode               string                       `json:"mode"`
	CheckedAt          time.Time                    `json:"checked_at"`
	DurationMs         int64                        `json:"duration_ms"`
	ScriptVersion      string                       `json:"script_version,omitempty"`
	IP                 string                       `json:"ip,omitempty"`
	IPVersion          string                       `json:"ip_version,omitempty"`
	IPType             string                       `json:"ip_type,omitempty"`
	ASN                string                       `json:"asn,omitempty"`
	Organization       string                       `json:"organization,omitempty"`
	Country            string                       `json:"country,omitempty"`
	Region             string                       `json:"region,omitempty"`
	City               string                       `json:"city,omitempty"`
	TimeZone           string                       `json:"timezone,omitempty"`
	Port25Open         *bool                        `json:"port25_open,omitempty"`
	UsageTypes         map[string]string            `json:"usage_types,omitempty"`
	CompanyTypes       map[string]string            `json:"company_types,omitempty"`
	RiskScores         []IPQualityScoreItem         `json:"risk_scores,omitempty"`
	Factors            []IPQualityFactorItem        `json:"factors,omitempty"`
	CountryConsistency *IPQualityCountryConsistency `json:"country_consistency,omitempty"`
	Media              []IPQualityMediaItem         `json:"media,omitempty"`
	Mail               []IPQualityMailItem          `json:"mail,omitempty"`
	Blacklist          IPQualityBlacklistSummary    `json:"blacklist"`
	Summary            IPQualitySummary             `json:"summary"`
	Alternate          *IPQualityReport             `json:"alternate,omitempty"`
	RawJSON            json.RawMessage              `json:"raw_json,omitempty"`
	RawOutput          string                       `json:"raw_output,omitempty"`
}

// NormalizeIPQualityMode normalizes the requested IP stack mode.
func NormalizeIPQualityMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "ipv4", "4":
		return "ipv4"
	case "ipv6", "6":
		return "ipv6"
	default:
		return "dual"
	}
}

func buildIPQualityScript(mode string) string {
	modeFlag := ""
	switch NormalizeIPQualityMode(mode) {
	case "ipv4":
		modeFlag = "-4"
	case "ipv6":
		modeFlag = "-6"
	}

	return fmt.Sprintf(`
set -u
export LC_ALL=C.UTF-8 2>/dev/null || export LC_ALL=C

if ! command -v curl >/dev/null 2>&1; then
  echo "节点未安装 curl，无法执行 IP 质量体检" >&2
  exit 1
fi
if ! command -v bash >/dev/null 2>&1; then
  echo "节点未安装 bash，无法执行 IP 质量体检" >&2
  exit 1
fi

TMP_DIR=$(mktemp -d /tmp/vpanel-ipq.XXXXXX)
TMP_SCRIPT="$TMP_DIR/ipquality.sh"
TMP_JSON="$TMP_DIR/report.json"
cleanup() {
  rm -rf "$TMP_DIR"
}
trap cleanup EXIT

if ! curl -fsSL --connect-timeout 15 --max-time 45 https://IP.Check.Place -o "$TMP_SCRIPT"; then
  echo "下载 IPQuality 脚本失败，请检查节点外网连通性" >&2
  exit 1
fi

STDOUT_TEXT=$(bash "$TMP_SCRIPT" -y -p -j %s -o "$TMP_JSON" </dev/null 2>&1 || true)

echo "%s"
if [ -s "$TMP_JSON" ]; then
  cat "$TMP_JSON"
else
  printf '%%s\n' "$STDOUT_TEXT"
fi
echo ""
echo "%s"
`, modeFlag, ipQualityJSONStartMark, ipQualityJSONEndMark)
}

// RunIPQualityCheck executes xykt/IPQuality on the target node over SSH and parses the report.
func (s *RemoteDeployService) RunIPQualityCheck(ctx context.Context, config *DeployConfig, mode string) (*IPQualityReport, error) {
	if err := validateNetworkOptimizationConfig(config); err != nil {
		return nil, err
	}

	normalizedMode := NormalizeIPQualityMode(mode)
	startedAt := time.Now()

	client, err := s.connectSSH(config)
	if err != nil {
		return nil, err
	}
	defer client.Close()

	stdout, stderr, err := s.runRemoteCommand(ctx, client, buildIPQualityScript(normalizedMode), ipQualityCommandTimeout)
	if err != nil {
		detail := strings.TrimSpace(stderr)
		if detail == "" {
			detail = strings.TrimSpace(stdout)
		}
		if detail != "" {
			return nil, fmt.Errorf("执行 IP 质量体检失败: %s", truncateString(detail, 300))
		}
		return nil, fmt.Errorf("执行 IP 质量体检失败: %w", err)
	}

	checkedAt := time.Now()
	report := ParseIPQualityOutput(normalizedMode, stdout, checkedAt, time.Since(startedAt).Milliseconds())
	if len(report.RawJSON) == 0 {
		return nil, fmt.Errorf("IPQuality 未返回有效报告，保留上次结果")
	}
	return report, nil
}

// ParseIPQualityOutput extracts and normalizes xykt/IPQuality JSON output.
func ParseIPQualityOutput(mode, rawOutput string, checkedAt time.Time, durationMs int64) *IPQualityReport {
	// Some script versions emit consecutive JSON objects, others an array.
	// Keep each address family separate so one result cannot mask the other.
	payload := strings.TrimSpace(ansiEscapePattern.ReplaceAllString(extractMarkedPayload(rawOutput), ""))
	mode = NormalizeIPQualityMode(mode)
	var first *IPQualityReport
	for rest := payload; len(rest) > 0; {
		start := strings.IndexByte(rest, '{')
		if start < 0 {
			break
		}
		rest = rest[start:]
		dec := json.NewDecoder(strings.NewReader(rest))
		var root map[string]any
		if dec.Decode(&root) != nil {
			rest = rest[1:]
			continue
		}
		raw := rest[:dec.InputOffset()]
		rest = rest[dec.InputOffset():]
		r := parseIPQualityRecord(mode, root, raw, checkedAt, durationMs)
		if !r.hasEvidence() {
			continue
		}
		if mode != "dual" {
			if r.IPVersion != "" && !strings.EqualFold(mode, r.IPVersion) {
				continue
			}
			return r
		}
		if first == nil || (first.IPVersion == "" && r.IPVersion != "") {
			first = r
			continue
		}
		if r.IPVersion != "" && first.IPVersion != r.IPVersion {
			if r.IPVersion == "IPv4" {
				first, r = r, first
			}
			first.Alternate = r
			break
		}
	}
	if first != nil {
		return first
	}
	return &IPQualityReport{Mode: mode, CheckedAt: checkedAt, DurationMs: durationMs, RawOutput: truncateString(payload, 16000), Summary: IPQualitySummary{RiskLevel: "unknown", Headline: "未识别到有效 IP 体检报告"}}
}

func parseIPQualityRecord(mode string, root map[string]any, jsonText string, checkedAt time.Time, durationMs int64) *IPQualityReport {
	report := &IPQualityReport{Mode: mode, CheckedAt: checkedAt, DurationMs: durationMs, RawJSON: json.RawMessage(jsonText)}
	if head := mapAt(root, "Head", "head"); head != nil {
		report.ScriptVersion = stringAt(head, "Version", "version")
		if report.IP == "" {
			report.IP = stringAt(head, "IP", "ip")
		}
	}
	if ipObj := mapAt(root, "IP", "ip"); ipObj != nil {
		if q := stringAt(ipObj, "Query", "query", "Address", "address", "IP", "ip"); q != "" {
			report.IP = q
		}
		report.IPVersion = stringAt(ipObj, "Version", "version")
	}
	if info := mapAt(root, "Info", "info", "Basic", "basic"); info != nil {
		report.IPType = stringAt(info, "Type", "type")
		report.ASN = stringAt(info, "ASN", "asn")
		report.Organization = stringAt(info, "Organization", "organization", "Org", "org", "ISP", "isp")
		report.TimeZone = stringAt(info, "TimeZone", "timezone", "Time_Zone")
		report.Country = nestedNameAt(info, "Country", "country", "Region", "region")
		report.Region = nestedNameAt(info, "Subdivisions", "Region", "region", "Province")
		report.City = nestedNameAt(info, "City", "city")
	}

	if typeObj := mapAt(root, "Type", "type"); typeObj != nil {
		report.UsageTypes = stringMapAt(typeObj, "Usage", "usage")
		report.CompanyTypes = stringMapAt(typeObj, "Company", "company")
	}

	if scoreObj := mapAt(root, "Score", "score", "Risk", "risk"); scoreObj != nil {
		keys := sortedMapKeys(scoreObj)
		for _, k := range keys {
			val := stringifyAny(scoreObj[k])
			if val == "" {
				continue
			}
			report.RiskScores = append(report.RiskScores, IPQualityScoreItem{
				Source: k,
				Value:  val,
				Level:  classifyRiskScore(val),
			})
		}
	}

	if factorObj := mapAt(root, "Factor", "factor"); factorObj != nil {
		report.Factors, report.CountryConsistency = parseFactorMap(factorObj)
	}

	if mediaObj := mapAt(root, "Media", "media", "Streaming", "streaming"); mediaObj != nil {
		keys := sortedMapKeys(mediaObj)
		for _, k := range keys {
			item := parseMediaItem(k, mediaObj[k])
			if item.Status != "" {
				report.Media = append(report.Media, item)
			}
		}
	}

	if mailObj := mapAt(root, "Mail", "mail", "Email", "email"); mailObj != nil {
		parseIPQualityMail(report, mailObj)
	}

	if blObj := mapAt(root, "Blacklist", "blacklist"); blObj != nil {
		parseBlacklistMap(blObj, &report.Blacklist)
	}

	report.refreshSummary()
	return report
}

func parseIPQualityMail(report *IPQualityReport, mailObj map[string]any) {
	keys := sortedMapKeys(mailObj)
	for _, k := range keys {
		if strings.EqualFold(k, "DNSBlacklist") {
			if blSub, ok := mailObj[k].(map[string]any); ok {
				parseBlacklistMap(blSub, &report.Blacklist)
			}
			continue
		}
		if strings.EqualFold(k, "Port25") {
			reachable, status := parseMailStatus(mailObj[k])
			switch strings.ToLower(status) {
			case "false", "no", "failed", "fail", "closed", "blocked", "不可达", "关闭", "阻断":
				report.Port25Open = &reachable
			default:
				if reachable {
					report.Port25Open = &reachable
				}
			}
			continue
		}
		reachable, status := parseMailStatus(mailObj[k])
		report.Mail = append(report.Mail, IPQualityMailItem{
			Provider:  k,
			Reachable: reachable,
			Status:    status,
		})
	}
}

func extractMarkedPayload(raw string) string {
	startIdx := strings.Index(raw, ipQualityJSONStartMark)
	if startIdx >= 0 {
		rest := raw[startIdx+len(ipQualityJSONStartMark):]
		if endIdx := strings.Index(rest, ipQualityJSONEndMark); endIdx >= 0 {
			return strings.TrimSpace(rest[:endIdx])
		}
		return strings.TrimSpace(rest)
	}
	return strings.TrimSpace(raw)
}

func (r *IPQualityReport) hasEvidence() bool {
	return r.IP != "" || r.ASN != "" || r.Country != "" || len(r.Media)+len(r.RiskScores)+len(r.Factors)+len(r.Mail) > 0 ||
		r.Port25Open != nil || r.Blacklist.TotalChecked > 0 || r.Blacklist.ListedCount > 0
}

func (r *IPQualityReport) refreshSummary() {
	// Masked addresses in earlier reports may have no explicit family.
	switch strings.ToLower(r.IPVersion) {
	case "4", "v4", "ipv4":
		r.IPVersion = "IPv4"
	case "6", "v6", "ipv6":
		r.IPVersion = "IPv6"
	default:
		r.IPVersion = ""
		if strings.Contains(r.IP, ":") {
			r.IPVersion = "IPv6"
		} else if strings.Count(r.IP, ".") == 3 {
			r.IPVersion = "IPv4"
		}
	}
	r.Summary = buildIPQualitySummary(r)
}

func mapAt(m map[string]any, keys ...string) map[string]any {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if sub, ok := v.(map[string]any); ok {
				return sub
			}
		}
	}
	return nil
}

func stringAt(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s := stringifyAny(v); s != "" {
				return s
			}
		}
	}
	return ""
}

func nestedNameAt(m map[string]any, keys ...string) string {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch typed := v.(type) {
		case string:
			if s := strings.TrimSpace(typed); s != "" {
				return s
			}
		case map[string]any:
			name := stringAt(typed, "Name", "name", "En", "en", "Code", "code")
			code := stringAt(typed, "Code", "code")
			if name != "" && code != "" && !strings.EqualFold(name, code) {
				return fmt.Sprintf("%s (%s)", name, code)
			}
			if name != "" {
				return name
			}
			if code != "" {
				return code
			}
		}
	}
	return ""
}

func stringMapAt(m map[string]any, keys ...string) map[string]string {
	sub := mapAt(m, keys...)
	if len(sub) == 0 {
		return nil
	}
	out := make(map[string]string, len(sub))
	for k, v := range sub {
		if s := stringifyAny(v); s != "" {
			out[k] = s
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func intAt(m map[string]any, keys ...string) int {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch typed := v.(type) {
		case float64:
			return int(typed)
		case int:
			return typed
		case string:
			if n, err := strconv.Atoi(strings.TrimSpace(typed)); err == nil {
				return n
			}
		}
	}
	return 0
}

func cleanValueString(s string) string {
	cleaned := strings.TrimSpace(ansiEscapePattern.ReplaceAllString(s, ""))
	switch strings.ToLower(cleaned) {
	case "", "null", "n/a", "none", "undefined", "-":
		return ""
	default:
		return cleaned
	}
}

func parseBlacklistMap(blObj map[string]any, target *IPQualityBlacklistSummary) {
	if blObj == nil || target == nil {
		return
	}
	if total := intAt(blObj, "TotalChecked", "total_checked", "Total", "total", "Checked", "checked"); total > 0 {
		target.TotalChecked = total
	}
	if clean := intAt(blObj, "Clean", "clean"); clean > 0 {
		target.CleanCount = clean
	}
	if marked := intAt(blObj, "Marked", "marked"); marked > 0 {
		target.MarkedCount = marked
	}
	if listed := intAt(blObj, "ListedCount", "listed_count", "Listed", "listed", "Blacklisted", "blacklisted"); listed > 0 {
		target.ListedCount = listed
	}
	if details := mapAt(blObj, "Details", "details"); details != nil {
		for _, k := range sortedMapKeys(details) {
			if isListedValue(details[k]) {
				target.ListedSources = append(target.ListedSources, k)
			}
		}
		if target.TotalChecked == 0 {
			target.TotalChecked = len(details)
		}
		if target.ListedCount == 0 && len(target.ListedSources) > 0 {
			target.ListedCount = len(target.ListedSources)
		}
	}
}

func stringifyAny(v any) string {
	switch typed := v.(type) {
	case nil:
		return ""
	case string:
		return cleanValueString(typed)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case int:
		return strconv.Itoa(typed)
	case map[string]any:
		if s := stringAt(typed, "Score", "score", "Level", "level", "Status", "status", "Name", "name", "Value", "value"); s != "" {
			return s
		}
	}
	return ""
}

func sortedMapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func classifyRiskScore(raw string) string {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" || lower == "n/a" || lower == "-" || lower == "null" {
		return "unknown"
	}
	if strings.Contains(lower, "very low") || strings.Contains(lower, "low") || strings.Contains(lower, "低") || strings.Contains(lower, "极低") || strings.Contains(lower, "clean") {
		return "low"
	}
	if strings.Contains(lower, "high") || strings.Contains(lower, "very high") || strings.Contains(lower, "高") || strings.Contains(lower, "极高") {
		return "high"
	}
	if strings.Contains(lower, "medium") || strings.Contains(lower, "moderate") || strings.Contains(lower, "中") {
		return "medium"
	}

	cleaned := strings.TrimSuffix(strings.TrimSpace(strings.Split(lower, "|")[0]), "%")
	if num, err := strconv.ParseFloat(strings.TrimSpace(cleaned), 64); err == nil && num >= 0 && num <= 100 {
		switch {
		case num <= 25:
			return "low"
		case num <= 65:
			return "medium"
		default:
			return "high"
		}
	}
	return "unknown"
}

func parseMediaItem(name string, raw any) IPQualityMediaItem {
	item := IPQualityMediaItem{Name: name}
	switch typed := raw.(type) {
	case string:
		item.Status = cleanValueString(typed)
	case bool:
		if typed {
			item.Status = "Unlock"
		} else {
			item.Status = "No"
		}
	case map[string]any:
		item.Status = stringAt(typed, "Status", "status", "Result", "result", "Unlock", "unlock")
		item.Region = stringAt(typed, "Region", "region", "Country", "country")
		item.Type = stringAt(typed, "Type", "type")
	}
	item.Level = classifyMediaStatus(item.Status)
	return item
}

func classifyMediaStatus(status string) string {
	lower := strings.ToLower(strings.TrimSpace(status))
	if lower == "" || lower == "n/a" || lower == "-" || strings.Contains(lower, "unknown") || strings.Contains(lower, "timeout") || strings.Contains(lower, "检测失败") || strings.Contains(lower, "超时") || strings.Contains(lower, "未检测") {
		return "unknown"
	}
	if lower == "no" || strings.HasPrefix(lower, "not available") || strings.HasPrefix(lower, "not unlock") || strings.Contains(lower, "not supported") || strings.Contains(lower, "未解锁") || strings.Contains(lower, "不可用") || strings.Contains(lower, "block") || strings.Contains(lower, "unavailable") || strings.Contains(lower, "禁止") || strings.Contains(lower, "失败") || strings.Contains(lower, "屏蔽") {
		return "blocked"
	}
	if strings.Contains(lower, "original") || strings.Contains(lower, "limit") || strings.Contains(lower, "仅") || strings.Contains(lower, "自制") || strings.Contains(lower, "web") {
		return "limited"
	}
	if strings.Contains(lower, "unlock") || strings.Contains(lower, "yes") || strings.Contains(lower, "available") || strings.Contains(lower, "native") || strings.Contains(lower, "原生") || strings.Contains(lower, "解锁") || strings.Contains(lower, "可用") {
		return "unlocked"
	}
	return "unknown"
}

func parseMailStatus(raw any) (bool, string) {
	switch typed := raw.(type) {
	case bool:
		if typed {
			return true, "可达"
		}
		return false, "不可达"
	case string:
		s := strings.TrimSpace(typed)
		lower := strings.ToLower(s)
		reachable := lower == "true" || lower == "yes" || lower == "ok" || lower == "pass" || lower == "正常" || lower == "可达" || lower == "open"
		return reachable, s
	default:
		s := stringifyAny(raw)
		return strings.EqualFold(s, "true"), s
	}
}

func isListedValue(raw any) bool {
	switch typed := raw.(type) {
	case bool:
		return typed
	case string:
		lower := strings.ToLower(strings.TrimSpace(typed))
		return lower == "true" || lower == "listed" || lower == "yes" || lower == "blacklisted"
	default:
		return false
	}
}

func buildIPQualitySummary(r *IPQualityReport) IPQualitySummary {
	highCount, medCount, lowCount := 0, 0, 0
	for _, s := range r.RiskScores {
		switch s.Level {
		case "high":
			highCount++
		case "medium":
			medCount++
		case "low":
			lowCount++
		}
	}
	// DNSBL is reported under mail. Its count is not a web abuse score.
	abuse := 0
	for _, factor := range r.Factors {
		if strings.EqualFold(factor.Key, "Abuser") {
			abuse = factor.FlaggedCount
		}
	}
	riskLevel, riskText := "unknown", "IP 风控待评估"
	switch {
	case abuse >= 2:
		riskLevel, riskText = "high", "多库标记滥用"
	case highCount > 0 && lowCount > 0:
		riskLevel, riskText = "mixed", "风控评分分歧"
	case highCount > 0:
		riskLevel, riskText = "high", "风控评分偏高"
	case medCount > 0 || abuse > 0:
		riskLevel, riskText = "medium", "风控需关注"
	case lowCount > 0:
		riskLevel, riskText = "low", "风控评分较低"
	}

	unlocked := 0
	for _, m := range r.Media {
		if m.Level == "unlocked" {
			unlocked++
		}
	}

	if r.IPVersion != "" {
		riskText = r.IPVersion + " " + riskText
	}
	parts := []string{riskText}
	if r.IPType != "" {
		parts = append(parts, r.IPType)
	}
	if r.Country != "" {
		parts = append(parts, r.Country)
	}
	if len(r.Media) > 0 {
		parts = append(parts, fmt.Sprintf("流媒体/AI 解锁 %d/%d", unlocked, len(r.Media)))
	}
	if r.Blacklist.TotalChecked > 0 {
		parts = append(parts, fmt.Sprintf("邮件 DNSBL %d/%d", r.Blacklist.ListedCount, r.Blacklist.TotalChecked))
	} else if r.Blacklist.ListedCount > 0 {
		parts = append(parts, fmt.Sprintf("邮件 DNSBL 命中 %d", r.Blacklist.ListedCount))
	}

	return IPQualitySummary{
		RiskLevel:       riskLevel,
		IPType:          r.IPType,
		Headline:        strings.Join(parts, " · "),
		UnlockedCount:   unlocked,
		TotalMediaCount: len(r.Media),
	}
}

func parseFactorMap(factorObj map[string]any) ([]IPQualityFactorItem, *IPQualityCountryConsistency) {
	factorDefs := []struct {
		key   string
		label string
	}{
		{key: "Proxy", label: "代理 Proxy"},
		{key: "VPN", label: "VPN"},
		{key: "Tor", label: "Tor 出口"},
		{key: "Server", label: "机房 Server"},
		{key: "Abuser", label: "滥用 Abuser"},
		{key: "Robot", label: "机器人 Robot"},
	}

	var factors []IPQualityFactorItem
	for _, def := range factorDefs {
		sub := mapAt(factorObj, def.key, strings.ToLower(def.key))
		if len(sub) == 0 {
			continue
		}
		sources := make(map[string]bool)
		flagged := 0
		for _, src := range sortedMapKeys(sub) {
			if sub[src] == nil {
				continue
			}
			if val, ok := sub[src].(bool); ok {
				sources[src] = val
				if val {
					flagged++
				}
			}
		}
		if len(sources) > 0 {
			factors = append(factors, IPQualityFactorItem{
				Key:          def.key,
				Label:        def.label,
				FlaggedCount: flagged,
				CheckedCount: len(sources),
				Sources:      sources,
			})
		}
	}

	var consistency *IPQualityCountryConsistency
	if ccSub := mapAt(factorObj, "CountryCode", "country_code"); len(ccSub) > 0 {
		codes := make(map[string]string)
		counts := make(map[string]int)
		for _, src := range sortedMapKeys(ccSub) {
			code := strings.ToUpper(cleanValueString(stringifyAny(ccSub[src])))
			if code == "" {
				continue
			}
			codes[src] = code
			counts[code]++
		}
		if len(codes) > 0 {
			primary := ""
			maxCount := 0
			for code, cnt := range counts {
				if cnt > maxCount || (cnt == maxCount && code < primary) {
					primary = code
					maxCount = cnt
				}
			}
			consistency = &IPQualityCountryConsistency{
				Consistent:   len(counts) == 1,
				PrimaryCode:  primary,
				CheckedCount: len(codes),
				Codes:        codes,
			}
		}
	}

	return factors, consistency
}

// ReadIPQualityReport updates derived fields for cached reports without rewriting the source data.
func ReadIPQualityReport(raw string) *IPQualityReport {
	var r IPQualityReport
	if strings.TrimSpace(raw) == "" || json.Unmarshal([]byte(raw), &r) != nil {
		return nil
	}
	for _, item := range []*IPQualityReport{r.Alternate, &r} {
		if item == nil {
			continue
		}
		if !item.hasEvidence() {
			continue
		}
		if len(item.RawJSON) > 0 {
			var root map[string]any
			if json.Unmarshal(item.RawJSON, &root) == nil {
				if mail := mapAt(root, "Mail", "mail", "Email", "email"); mail != nil {
					item.Port25Open = nil
					item.Mail = nil
					item.Blacklist.ListedSources = nil
					parseIPQualityMail(item, mail)
					if bl := mapAt(root, "Blacklist", "blacklist"); bl != nil {
						parseBlacklistMap(bl, &item.Blacklist)
					}
				}
			}
		}
		for i := range item.Media {
			item.Media[i].Level = classifyMediaStatus(item.Media[i].Status)
		}
		item.refreshSummary()
	}
	if r.Summary.Headline == "" && r.Summary.RiskLevel == "" {
		return nil
	}
	return &r
}

func ExtractIPQualitySummary(raw string) *IPQualitySummary {
	r := ReadIPQualityReport(raw)
	if r == nil {
		return nil
	}
	summary := r.Summary
	if alt := r.Alternate; alt != nil {
		summary.Headline += " / " + alt.Summary.Headline
		if summary.RiskLevel != alt.Summary.RiskLevel {
			summary.RiskLevel = "mixed"
		}
	}
	return &summary
}

func truncateString(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
