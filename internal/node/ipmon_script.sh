#!/usr/bin/env bash
#=================================================
#	System Required: CentOS 7+/Debian 8+/Ubuntu 16.04+
#	Description: Per-IP inbound connection and traffic monitor (Managed by VPanel)
#	Version: 3.2.0
#=================================================
set -uo pipefail

IPMON_DIR="${IPMON_DIR:-/var/lib/ipmon}"
IPMON_DAILY_DIR="${IPMON_DIR}/daily"
IPMON_MONTHLY_DIR="${IPMON_DIR}/monthly"
IPMON_STATE_DIR="${IPMON_DIR}/state"
IPMON_LIVE_STATE="${IPMON_STATE_DIR}/live.tsv"
IPMON_LOG="${IPMON_DIR}/ipmon.log"
IPMON_LOCK="${IPMON_STATE_DIR}/daemon.lock"
IPMON_DATA_LOCK="${IPMON_STATE_DIR}/data.lock"
IPMON_LISTEN_HISTORY="${IPMON_STATE_DIR}/listening_ports"
IPMON_RMEM_ORIG="${IPMON_STATE_DIR}/rmem_default.orig"
IPMON_RMEM_MAX_ORIG="${IPMON_STATE_DIR}/rmem_max.orig"
IPMON_HEALTH_LOG="${IPMON_STATE_DIR}/health.tsv"
IPMON_HEALTH_LOCK="${IPMON_STATE_DIR}/health.lock"
IPMON_INTERVAL="${IPMON_INTERVAL:-60}"
IPMON_KEEP_DAYS="${IPMON_KEEP_DAYS:-90}"
IPMON_GEO_REMOTE="${IPMON_GEO_REMOTE:-1}"
IPMON_EVENT_BUFFER=16777216
IPMON_DEFAULT_RMEM=4194304
IPMON_SERVICE="/etc/systemd/system/ipmon.service"
IPMON_SYSCTL="/etc/sysctl.d/98-ipmon-conntrack-acct.conf"
IPMON_NFT_TABLE="ipmon_conntrack"

Green="\033[32m" && Red="\033[31m" && Yellow="\033[33m" && Reset="\033[0m"
Info="${Green}[信息]${Reset}"
Error="${Red}[错误]${Reset}"
Tip="${Yellow}[注意]${Reset}"

ipmon_fmt_bytes() {
	awk -v b="${1:-0}" 'BEGIN {
		split("B KiB MiB GiB TiB PiB", u, " ")
		i = 1
		while (b >= 1024 && i < 6) { b /= 1024; i++ }
		if (i == 1) printf "%d %s\n", b, u[i]
		else printf "%.2f %s\n", b, u[i]
	}'
}

ipmon_sum_totals() {
	awk -F'\t' 'NF { in_b += $2; out_b += $3; n++ } END { printf "%d\t%d\t%d\n", in_b + 0, out_b + 0, n + 0 }'
}

ipmon_pct() {
	awk -v part="${1:-0}" -v total="${2:-0}" 'BEGIN {
		if (total + 0 == 0) { print "0.0%"; exit }
		printf "%.1f%%\n", part * 100 / total
	}'
}

ipmon_quality_day() {
	local day="$1" start end now max_gap
	start="$(date -d "${day} 00:00:00" +%s)" || return 1
	end="$(date -d "${day} next day" +%s)" || return 1
	now="$(date +%s)"
	(( end > now )) && end=$((now + 1))
	if (( end <= start )) || [[ ! -s "${IPMON_HEALTH_LOG}" ]]; then
		printf 'unknown\t没有该时段的采集健康记录\t0\n'
		return 0
	fi
	max_gap=$((IPMON_INTERVAL * 2 + 30))
	awk -F'\t' -v start="${start}" -v end="${end}" -v max_gap="${max_gap}" '
		function issue(message) {
			if (!(message in seen) && count < 6) {
				seen[message] = 1
				reasons = reasons (reasons == "" ? "" : "；") message
				count++
			}
		}
		function baseline() {
			checked = 1
			if (!daemon || !listener || !last_snapshot || start - last_snapshot > max_gap)
				issue("时段起点缺少连续采集证据")
		}
		{
			t = $1 + 0; kind = $2
			if (t >= end) next
			observed = 1
			if (t >= start && !checked) baseline()
			if (kind == "daemon_start") {
				if (t >= start) issue("采集或监听在时段内启动或重启")
				daemon = 1; listener = 0
			} else if (kind == "daemon_stop") {
				if (t >= start) issue("采集或监听中断")
				daemon = 0; listener = 0
			} else if (kind == "listener_start") {
				if (t >= start) issue("采集或监听在时段内启动或重启")
				listener = 1
			} else if (kind == "listener_stop") {
				if (t >= start) issue("采集或监听中断")
				listener = 0
			} else if (kind == "event_loss") {
				if (t >= start) issue("连接事件丢失")
			} else if (kind == "event_batch_fail") {
				if (t >= start) issue("连接事件写入失败")
			} else if (kind == "snapshot_fail") {
				if (t >= start) issue("连接快照失败")
			} else if (kind == "snapshot_ok") {
				if (t >= start && last_snapshot && t - last_snapshot > max_gap) issue("成功快照间隔过长")
				last_snapshot = t
			}
		}
		END {
			if (!observed) { print "unknown\t没有该时段的采集健康记录\t0"; exit }
			if (!checked) baseline()
			if (!last_snapshot || end - last_snapshot > max_gap) issue("时段末尾缺少近期快照")
			if (!daemon || !listener) issue("采集或事件监听未运行")
			if (reasons == "") print "normal\t未发现已知采集缺口\t" last_snapshot
			else print "partial\t" reasons "\t" last_snapshot
		}
	' "${IPMON_HEALTH_LOG}"
}

ipmon_quality_day_label() {
	local day="$1" status reason snapshot text
	IFS=$'\t' read -r status reason snapshot < <(ipmon_quality_day "${day}")
	case "${status}" in
		normal) text="采集状态: ${reason}；流量仅供趋势参考。" ;;
		partial) text="采集状态: 不完整（${reason}）；流量可能偏离实际。" ;;
		*) text="采集状态: 未知（${reason}）；无法判断流量是否完整。" ;;
	esac
	if (( ${snapshot:-0} > 0 )); then
		text+=" 最近成功快照: $(date -d "@${snapshot}" '+%F %T')。"
	fi
	printf '%s\n' "${text}"
}

ipmon_quality_month_label() {
	local month="$1" today day status reason snapshot index=0 total=0 normal=0 partial=0 unknown=0
	today="$(date +%F)"
	while :; do
		day="$(date -d "${month}-01 + ${index} days" +%F)" || return 1
		[[ "${day:0:7}" == "${month}" && ( "${day}" < "${today}" || "${day}" == "${today}" ) ]] || break
		IFS=$'\t' read -r status reason snapshot < <(ipmon_quality_day "${day}")
		case "${status}" in
			normal) normal=$((normal + 1)) ;;
			partial) partial=$((partial + 1)) ;;
			*) unknown=$((unknown + 1)) ;;
		esac
		total=$((total + 1))
		index=$((index + 1))
	done
	printf '采集覆盖: %d/%d 天未发现已知缺口，%d 天不完整，%d 天状态未知；流量仅供趋势参考。\n' \
		"${normal}" "${total}" "${partial}" "${unknown}"
}

ipmon_current_health() {
	local daemon listener snapshot now max_gap
	if ! systemctl is-active --quiet ipmon.service 2>/dev/null; then
		printf 'failed\t采集服务未运行\t0\n'
		return 0
	fi
	if [[ ! -s "${IPMON_HEALTH_LOG}" ]]; then
		printf 'unknown\t尚无采集健康记录\t0\n'
		return 0
	fi
	IFS=$'\t' read -r daemon listener snapshot < <(awk -F'\t' '
		$2 == "daemon_start" {daemon=1; listener=0}
		$2 == "daemon_stop" {daemon=0; listener=0}
		$2 == "listener_start" {listener=1}
		$2 == "listener_stop" {listener=0}
		$2 == "snapshot_ok" {snapshot=$1}
		END {printf "%d\t%d\t%d\n", daemon, listener, snapshot}
	' "${IPMON_HEALTH_LOG}")
	now="$(date +%s)"
	max_gap=$((IPMON_INTERVAL * 2 + 30))
	if (( daemon != 1 )); then
		printf 'failed\t采集守护进程已中断\t%s\n' "${snapshot}"
	elif (( listener != 1 )); then
		printf 'failed\t连接事件监听已中断\t%s\n' "${snapshot}"
	elif (( snapshot == 0 || now - snapshot > max_gap )); then
		printf 'failed\t最近成功快照已超时\t%s\n' "${snapshot}"
	else
		printf 'normal\t快照与事件监听正常\t%s\n' "${snapshot}"
	fi
}

ipmon_acct_enabled() {
	local path="${IPMON_ACCT_PATH:-/proc/sys/net/netfilter/nf_conntrack_acct}"
	[[ -r "${path}" ]] || return 1
	[[ "$(cat "${path}" 2>/dev/null)" == "1" ]]
}

ipmon_enable_tracking() {
	command -v nft >/dev/null || { echo "未找到 nft，请安装 nftables。" >&2; return 1; }

	if ! nft list table inet "${IPMON_NFT_TABLE}" >/dev/null 2>&1; then
		nft add table inet "${IPMON_NFT_TABLE}" || return 1
	fi
	if ! nft list chain inet "${IPMON_NFT_TABLE}" input >/dev/null 2>&1; then
		nft "add chain inet ${IPMON_NFT_TABLE} input { type filter hook input priority 0; policy accept; }" || return 1
	fi
	if ! nft list chain inet "${IPMON_NFT_TABLE}" input | grep -q 'ct state new counter'; then
		nft add rule inet "${IPMON_NFT_TABLE}" input ct state new counter || return 1
	fi
}

ipmon_enable_event_buffer() {
	local max default
	max="$(cat /proc/sys/net/core/rmem_max)" || return 1
	if (( max < IPMON_EVENT_BUFFER )); then
		if [[ ! -e "${IPMON_RMEM_MAX_ORIG}" ]]; then
			printf '%s\n' "${max}" >"${IPMON_RMEM_MAX_ORIG}" || return 1
		fi
		sysctl -q -w "net.core.rmem_max=${IPMON_EVENT_BUFFER}" || return 1
	fi
	default="$(cat /proc/sys/net/core/rmem_default)" || return 1
	if (( default < IPMON_DEFAULT_RMEM )); then
		if [[ ! -e "${IPMON_RMEM_ORIG}" ]]; then
			printf '%s\n' "${default}" >"${IPMON_RMEM_ORIG}" || return 1
		fi
		sysctl -q -w "net.core.rmem_default=${IPMON_DEFAULT_RMEM}" || return 1
	fi
}

ipmon_local_addrs() {
	ip -o addr show 2>/dev/null | awk '{for (i = 1; i <= NF; i++) if ($i == "inet" || $i == "inet6") {split($(i + 1), a, "/"); print a[1]}}'
}

ipmon_parse_conntrack() {
	local local_addrs="${1:-}"
	awk -v local_list="${local_addrs}" '
		BEGIN {
			n = split(local_list, arr, /[ ,\n]+/)
			for (i = 1; i <= n; i++) if (arr[i] != "") local_ip[arr[i]] = 1
		}
		{
			final = ($0 ~ /\[DESTROY\]/) ? 1 : 0

			proto = ""
			src = dst = ""; sport = dport = ""
			rsrc = rdst = ""; rsport = rdport = ""
			obytes = rbytes = ""
			icmp_type = icmp_code = icmp_id = ct_id = ""
			seen_id = 0
			seen_src = seen_dst = seen_sport = seen_dport = seen_bytes = 0

			for (i = 1; i <= NF; i++) {
				f = $i
				if (proto == "" && f ~ /^(tcp|udp|icmp|icmpv6|sctp|dccp|udplite|gre)$/) { proto = f; continue }
				if (f ~ /^src=/)   { v = substr(f, 5);  if (!seen_src++)   src = v;   else rsrc = v;   continue }
				if (f ~ /^dst=/)   { v = substr(f, 5);  if (!seen_dst++)   dst = v;   else rdst = v;   continue }
				if (f ~ /^sport=/) { v = substr(f, 7);  if (!seen_sport++) sport = v; else rsport = v; continue }
				if (f ~ /^dport=/) { v = substr(f, 7);  if (!seen_dport++) dport = v; else rdport = v; continue }
				if (f ~ /^bytes=/) { v = substr(f, 7);  if (!seen_bytes++) obytes = v; else rbytes = v; continue }
				if (f ~ /^type=/ && icmp_type == "") { icmp_type = substr(f, 6); continue }
				if (f ~ /^code=/ && icmp_code == "") { icmp_code = substr(f, 6); continue }
				if (f ~ /^id=/) { v = substr(f, 4); if (!seen_id++) icmp_id = v; ct_id = v; continue }
			}

			if (src == "" || dst == "" || obytes == "") next
			if (rbytes == "") rbytes = 0

			if (src in local_ip) next
			if (!(dst in local_ip)) next
			if (src ~ /^127\./ || src == "::1") next

			legacy_key = proto "|" src "|" sport "|" dst "|" dport
			key = legacy_key
			if (proto == "icmp" || proto == "icmpv6") key = key "|" icmp_type "|" icmp_code "|" icmp_id
			if (ct_id != "") key = key "|id=" ct_id
			printf "%s\t%s\t%s\t%s\t%d\t%s\n", key, src, obytes, rbytes, final, legacy_key
		}
	'
}

ipmon_delta() {
	local state="$1"
	local tmp
	tmp="$(mktemp "${state}.XXXXXX")" || return 1

	if ! awk -F'\t' -v state="${state}" -v out_state="${tmp}" -v now="$(date +%s)" '
		BEGIN {
			while ((getline line < state) > 0) {
				split(line, f, "\t")
				if (f[1] == "") continue
				prev_in[f[1]] = f[2] + 0
				prev_out[f[1]] = f[3] + 0
				last_seen[f[1]] = f[4] ? f[4] + 0 : now
			}
			close(state)
		}
		{
			key = $1; ip = $2; cin = $3 + 0; cout = $4 + 0; final = $5 + 0; legacy = $6
			if (!(key in prev_in) && legacy != key && (legacy in prev_in)) {
				prev_in[key] = prev_in[legacy]
				prev_out[key] = prev_out[legacy]
				delete prev_in[legacy]
				delete prev_out[legacy]
				delete last_seen[legacy]
			}

			if (key in prev_in) {
				din = cin - prev_in[key]
				dout = cout - prev_out[key]
				if (din < 0) din = cin
				if (dout < 0) dout = cout
			} else {
				din = cin
				dout = cout
			}

			sum_in[ip] += din
			sum_out[ip] += dout
			if (!(ip in seen)) { seen[ip] = 1; order[++cnt] = ip }

			if (final) {
				delete prev_in[key]
				delete prev_out[key]
				delete last_seen[key]
			} else {
				prev_in[key] = cin
				prev_out[key] = cout
				last_seen[key] = now
			}
		}
		END {
			for (k in prev_in) {
				if (now - last_seen[k] > 600) continue
				printf "%s\t%d\t%d\t%d\n", k, prev_in[k], prev_out[k], last_seen[k] > out_state
			}
			close(out_state)
			for (i = 1; i <= cnt; i++) {
				ip = order[i]
				printf "%s\t%d\t%d\n", ip, sum_in[ip], sum_out[ip]
			}
		}
	'; then
		rm -f "${tmp}"
		return 1
	fi

	mv -f "${tmp}" "${state}"
}

ipmon_merge_daily() {
	local daily="$1" stamp="$2"
	local tmp
	tmp="$(mktemp "${daily}.XXXXXX")" || return 1

	if ! awk -F'\t' -v OFS='\t' -v daily="${daily}" -v stamp="${stamp}" '
		BEGIN {
			while ((getline line < daily) > 0) {
				split(line, f, "\t")
				if (f[1] == "") continue
				if (!(f[1] in seen)) { seen[f[1]] = 1; order[++cnt] = f[1] }
				in_b[f[1]] = f[2] + 0
				out_b[f[1]] = f[3] + 0
				samples[f[1]] = f[4] + 0
				first[f[1]] = f[5]
				last[f[1]] = f[6]
			}
			close(daily)
		}
		{
			ip = $1; din = $2 + 0; dout = $3 + 0
			if (din <= 0 && dout <= 0) next
			if (!(ip in seen)) { seen[ip] = 1; order[++cnt] = ip; first[ip] = stamp }
			in_b[ip] += din
			out_b[ip] += dout
			samples[ip] += 1
			last[ip] = stamp
		}
		END {
			for (i = 1; i <= cnt; i++) {
				ip = order[i]
				print ip, in_b[ip] + 0, out_b[ip] + 0, samples[ip] + 0, first[ip], last[ip]
			}
		}
	' >"${tmp}"; then
		rm -f "${tmp}"
		return 1
	fi

	mv -f "${tmp}" "${daily}"
}

ipmon_aggregate_month() {
	local daily_dir="$1" month="$2"
	local files=("${daily_dir}/${month}-"*.tsv)
	[[ -e "${files[0]}" ]] || return 0

	awk -F'\t' -v OFS='\t' '
		{
			ip = $1
			if (!(ip in seen)) { seen[ip] = 1; order[++cnt] = ip; first[ip] = $5 }
			in_b[ip] += $2
			out_b[ip] += $3
			samples[ip] += $4
			if ($5 < first[ip]) first[ip] = $5
			if ($6 > last[ip]) last[ip] = $6
		}
		END {
			for (i = 1; i <= cnt; i++) {
				ip = order[i]
				print ip, in_b[ip], out_b[ip], samples[ip], first[ip], last[ip]
			}
		}
	' "${files[@]}"
}

ipmon_listening_ports() {
	ss -Hltn 2>/dev/null | awk '{p = $4; sub(/.*:/, "", p); if (p != "") print p}' | sort -un | tr '\n' ' '
}

ipmon_update_listening_history() {
	local current previous active tmp
	current="$(ipmon_listening_ports)"
	previous="$(cat "${IPMON_LISTEN_HISTORY}" 2>/dev/null || true)"
	active="$(ss -Htn state established 2>/dev/null | awk '{p = $3; sub(/.*:/, "", p); print p}' | sort -un | tr '\n' ' ')"
	tmp="$(mktemp "${IPMON_LISTEN_HISTORY}.XXXXXX")" || return 1
	awk -v current="${current}" -v previous="${previous}" -v active="${active}" '
		BEGIN {
			n = split(active, a, " "); for (i = 1; i <= n; i++) in_use[a[i]] = 1
			n = split(current, a, " "); for (i = 1; i <= n; i++) if (a[i] != "") keep[a[i]] = 1
			n = split(previous, a, " "); for (i = 1; i <= n; i++) if (a[i] != "" && (a[i] in in_use)) keep[a[i]] = 1
			for (p in keep) print p
		}
	' | sort -un | tr '\n' ' ' >"${tmp}"
	chmod 644 "${tmp}"
	mv -f "${tmp}" "${IPMON_LISTEN_HISTORY}"
}

ipmon_record_conntrack_unlocked() {
	local local_addrs="$1" stamp="${2:-$(date '+%FT%T')}"
	local day="${stamp:0:10}" daily state_work daily_work

	mkdir -p "${IPMON_DAILY_DIR}" "$(dirname "${IPMON_LIVE_STATE}")" || return 1
	touch "${IPMON_LIVE_STATE}" || return 1
	daily="${IPMON_DAILY_DIR}/${day}.tsv"
	state_work="$(mktemp "${IPMON_LIVE_STATE}.work.XXXXXX")" || return 1
	daily_work="$(mktemp "${daily}.work.XXXXXX")" || { rm -f "${state_work}"; return 1; }
	if ! cp "${IPMON_LIVE_STATE}" "${state_work}"; then
		rm -f "${state_work}" "${daily_work}"
		return 1
	fi
	if [[ -f "${daily}" ]] && ! cp "${daily}" "${daily_work}"; then
		rm -f "${state_work}" "${daily_work}"
		return 1
	fi
	if ! ipmon_parse_conntrack "${local_addrs}" \
		| ipmon_delta "${state_work}" \
		| ipmon_merge_daily "${daily_work}" "${stamp}"; then
		rm -f "${state_work}" "${daily_work}"
		return 1
	fi
	if ! mv -f "${daily_work}" "${daily}"; then
		rm -f "${state_work}" "${daily_work}"
		return 1
	fi
	mv -f "${state_work}" "${IPMON_LIVE_STATE}"
}

ipmon_log() {
	printf '%s %s\n' "$(date '+%F %T')" "$*" >>"${IPMON_LOG}"
}

ipmon_health_event() {
	local kind="$1" detail="${2:-}"
	mkdir -p "${IPMON_STATE_DIR}" || return 1
	(
		umask 077
		exec 7>"${IPMON_HEALTH_LOCK}" || exit 1
		flock -x 7 || exit 1
		printf '%s\t%s\t%s\n' "$(date +%s)" "${kind}" "${detail}" >>"${IPMON_HEALTH_LOG}"
	)
}

ipmon_require_root() {
	[[ ${EUID} -eq 0 ]] || { echo -e "${Error} 需要 root 权限，请使用 sudo 运行。"; exit 1; }
}

ipmon_collect_once() {
	local local_addrs stamp snapshot
	ipmon_enable_tracking >>"${IPMON_LOG}" 2>&1 || return 1
	ipmon_update_listening_history || return 1
	local_addrs="$(ipmon_local_addrs | tr '\n' ' ')"
	stamp="$(date '+%FT%T')"
	snapshot="$(mktemp "${IPMON_STATE_DIR}/snapshot.XXXXXX")" || return 1

	(
		flock -x 8 || exit 1
		if ! conntrack -L -o extended,id >"${snapshot}" 2> >(sed -u 's/^/[snapshot] /' >>"${IPMON_LOG}"); then
			ipmon_log "snapshot failed: conntrack -L returned an error"
			rm -f "${snapshot}"
			exit 1
		fi
		if ! ipmon_record_conntrack_unlocked "${local_addrs}" "${stamp}" <"${snapshot}"; then
			rm -f "${snapshot}"
			exit 1
		fi
		rm -f "${snapshot}"
		ipmon_health_event snapshot_ok
	) 8>"${IPMON_DATA_LOCK}"
}

ipmon_record_events() {
	local local_addrs="$1" stamp
	stamp="$(date '+%FT%T')"
	(
		flock -x 8 || exit 1
		ipmon_record_conntrack_unlocked "${local_addrs}" "${stamp}"
	) 8>"${IPMON_DATA_LOCK}"
}

ipmon_event_stderr() {
	local line
	while IFS= read -r line; do
		ipmon_log "[event] ${line}"
		if [[ "${line}" == *ENOBUFS* ]]; then
			ipmon_health_event event_loss 'netlink buffer overflow' || true
		fi
	done
}

ipmon_event_loop() {
	local local_addrs line batch count status pid pids="" workers=0
	local_addrs="$(ipmon_local_addrs | tr '\n' ' ')"

	stdbuf -oL conntrack -E -e DESTROY -o extended,id --buffer-size "${IPMON_EVENT_BUFFER}" 2> >(ipmon_event_stderr) \
		| {
			batch=""
			count=0
			while :; do
				if IFS= read -r -t 1 line; then
					[[ -n "${line}" ]] || continue
					batch+="${line}"$'\n'
					count=$((count + 1))
					(( count < 500 )) && continue
				else
					status=$?
					if (( status <= 128 )); then
						if [[ -n "${batch}" ]]; then
							ipmon_record_events "${local_addrs}" <<<"${batch}" &
							pids+="$! "
						fi
						break
					fi
					(( count > 0 )) || continue
				fi
				ipmon_record_events "${local_addrs}" <<<"${batch}" &
				pids+="$! "
				workers=$((workers + 1))
				if (( workers >= 8 )); then
					pid="${pids%% *}"
					wait "${pid}" || ipmon_health_event event_batch_fail 'worker exit' || true
					pids="${pids#* }"
					workers=$((workers - 1))
				fi
				batch=""
				count=0
			done
			for pid in ${pids}; do
				wait "${pid}" || ipmon_health_event event_batch_fail 'worker exit' || true
			done
		}
}

ipmon_event_supervisor() {
	while :; do
		ipmon_enable_event_buffer || {
			ipmon_log "cannot configure event socket buffer"
			ipmon_health_event listener_stop 'buffer configuration failed' || true
			sleep 2
			continue
		}
		ipmon_log "conntrack event listener started"
		ipmon_health_event listener_start || true
		ipmon_event_loop
		ipmon_health_event listener_stop 'listener exited' || true
		ipmon_log "conntrack event listener stopped unexpectedly; retrying in 2s"
		sleep 2
	done
}

ipmon_prune() {
	find "${IPMON_DAILY_DIR}" -name '*.tsv' -type f -mtime "+${IPMON_KEEP_DAYS}" -delete 2>/dev/null
}

ipmon_daemon() {
	ipmon_require_root
	mkdir -p "${IPMON_DAILY_DIR}" "${IPMON_MONTHLY_DIR}" "${IPMON_STATE_DIR}"
	touch "${IPMON_LIVE_STATE}"

	exec 9>"${IPMON_LOCK}"
	flock -n 9 || { echo -e "${Error} 采集进程已在运行。"; exit 1; }

	command -v conntrack >/dev/null || { echo -e "${Error} 未找到 conntrack，请先运行: $0 install"; exit 1; }
	ipmon_acct_enabled || { echo -e "${Error} conntrack 字节计数未开启，请先运行: $0 install"; exit 1; }
	ipmon_enable_tracking || { echo -e "${Error} 无法启用连接跟踪。"; exit 1; }
	ipmon_enable_event_buffer || { echo -e "${Error} 无法设置 conntrack 事件缓冲区。"; exit 1; }
	ipmon_update_listening_history || { echo -e "${Error} 无法记录监听端口。"; exit 1; }
	ipmon_health_event daemon_start || { echo -e "${Error} 无法写入采集健康记录。"; exit 1; }

	ipmon_log "daemon started, snapshot_interval=${IPMON_INTERVAL}s, events=DESTROY"
	ipmon_event_supervisor &
	local event_pid=$!

	ipmon_cleanup() {
		trap - TERM INT EXIT
		kill "${event_pid}" 2>/dev/null || true
		wait "${event_pid}" 2>/dev/null || true
		ipmon_health_event daemon_stop || true
		ipmon_log "daemon stopped"
	}
	trap 'ipmon_cleanup; exit 0' TERM INT
	trap ipmon_cleanup EXIT

	local last_prune=0 now
	while :; do
		if ! kill -0 "${event_pid}" 2>/dev/null; then
			ipmon_health_event listener_stop 'supervisor exited' || true
			ipmon_log 'event supervisor exited; restarting'
			wait "${event_pid}" 2>/dev/null || true
			ipmon_event_supervisor &
			event_pid=$!
		fi
		if ! ipmon_collect_once; then
			ipmon_health_event snapshot_fail 'snapshot or persistence failed' || true
			ipmon_log 'snapshot or persistence failed'
		fi
		now="$(date '+%s')"
		if (( now - last_prune > 86400 )); then
			ipmon_prune
			last_prune="${now}"
		fi
		sleep "${IPMON_INTERVAL}"
	done
}

ipmon_install_dependencies() {
	if command -v conntrack >/dev/null && command -v ip >/dev/null &&
		command -v ss >/dev/null && command -v nft >/dev/null; then
		return 0
	fi
	echo -e "${Info} 安装依赖 ..."
	if command -v dnf >/dev/null; then
		dnf install -y conntrack-tools iproute nftables >/dev/null || return 1
	elif command -v yum >/dev/null; then
		yum install -y conntrack-tools iproute nftables >/dev/null || return 1
	elif command -v apt-get >/dev/null; then
		apt-get update -qq && apt-get install -y conntrack iproute2 nftables >/dev/null || return 1
	else
		echo -e "${Error} 不支持的包管理器，请手动安装 conntrack。"; exit 1
	fi
}

ipmon_cmd_install() {
	ipmon_require_root
	if [[ ! "${IPMON_DIR}" =~ ^/[A-Za-z0-9_./-]+$ ]] ||
		[[ ! "${IPMON_INTERVAL}" =~ ^[1-9][0-9]*$ ]] ||
		[[ ! "${IPMON_KEEP_DAYS}" =~ ^[0-9]+$ ]]; then
		echo -e "${Error} IPMON_DIR 需为不含空格的绝对路径，采集间隔和保留天数需为整数。"
		return 1
	fi

	ipmon_install_dependencies || return 1

	echo -e "${Info} 开启 conntrack 字节计数 ..."
	if command -v modprobe >/dev/null 2>&1; then
		modprobe nf_conntrack 2>/dev/null || true
	fi
	ipmon_enable_tracking 2>/dev/null || true
	echo 'net.netfilter.nf_conntrack_acct = 1' >"${IPMON_SYSCTL}"
	sysctl -q -w net.netfilter.nf_conntrack_acct=1 2>/dev/null \
		|| echo -e "${Tip} 无法立即生效，重启后由 ${IPMON_SYSCTL} 接管。"

	mkdir -p "${IPMON_DAILY_DIR}" "${IPMON_MONTHLY_DIR}" "${IPMON_STATE_DIR}"

	local self
	self="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
	if [[ ! "${self}" =~ ^/[A-Za-z0-9_./-]+$ ]]; then
		echo -e "${Error} 脚本路径包含 systemd 服务不支持的字符。"
		return 1
	fi
	chmod u+x "${self}"

	echo -e "${Info} 写入 systemd 服务 ..."
	cat >"${IPMON_SERVICE}" <<EOF
[Unit]
Description=Per-IP inbound traffic monitor
After=network.target

[Service]
Type=simple
Environment=IPMON_DIR=${IPMON_DIR}
Environment=IPMON_INTERVAL=${IPMON_INTERVAL}
Environment=IPMON_KEEP_DAYS=${IPMON_KEEP_DAYS}
ExecStart=${self} daemon
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF

	systemctl daemon-reload || return 1
	systemctl enable ipmon.service || return 1
	systemctl restart ipmon.service || return 1
	echo -e "${Info} 安装完成，数据目录: ${IPMON_DIR}"
	systemctl --no-pager status ipmon.service | sed -n '1,5p'
}

ipmon_cmd_uninstall() {
	ipmon_require_root
	if [[ -f "${IPMON_SERVICE}" ]] && ! systemctl disable --now ipmon.service; then
		echo -e "${Error} 无法停止采集服务，已中止卸载。"
		return 1
	fi
	if [[ -f "${IPMON_RMEM_ORIG}" ]]; then
		if [[ "$(cat /proc/sys/net/core/rmem_default 2>/dev/null)" == "${IPMON_DEFAULT_RMEM}" ]]; then
			sysctl -q -w "net.core.rmem_default=$(cat "${IPMON_RMEM_ORIG}")" || true
		fi
		rm -f "${IPMON_RMEM_ORIG}"
	fi
	if [[ -f "${IPMON_RMEM_MAX_ORIG}" ]]; then
		if [[ "$(cat /proc/sys/net/core/rmem_max 2>/dev/null)" == "${IPMON_EVENT_BUFFER}" ]]; then
			sysctl -q -w "net.core.rmem_max=$(cat "${IPMON_RMEM_MAX_ORIG}")" || true
		fi
		rm -f "${IPMON_RMEM_MAX_ORIG}"
	fi
	if command -v nft >/dev/null; then
		nft delete table inet "${IPMON_NFT_TABLE}" 2>/dev/null || true
	fi
	if [[ -f "${IPMON_SYSCTL}" ]] && [[ "$(<"${IPMON_SYSCTL}")" == 'net.netfilter.nf_conntrack_acct = 1' ]]; then
		rm -f "${IPMON_SYSCTL}"
	fi
	rm -f "${IPMON_SERVICE}"
	systemctl daemon-reload
	echo -e "${Info} 服务已移除，历史数据保留在 ${IPMON_DIR}"
}

if [[ -n "${IPMON_LIB_ONLY:-}" ]]; then
	return 0 2>/dev/null || exit 0
fi

case "${1:-}" in
	daemon)    ipmon_daemon ;;
	install)   ipmon_cmd_install ;;
	uninstall) ipmon_cmd_uninstall ;;
	status)
		ipmon_current_health
		ipmon_quality_day "$(date +%F)"
		;;
	*)
		echo "Usage: $0 {daemon|install|uninstall|status}"
		exit 1
		;;
esac
