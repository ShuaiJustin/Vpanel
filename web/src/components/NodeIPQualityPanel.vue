<template>
  <el-card
    shadow="never"
    class="info-card ipq-card"
  >
    <template #header>
      <PageSectionHeader
        title="IP 质量体检"
        subtitle="线路表现来自面板探测。出口信誉和平台可用性来自节点上的 IPQuality 检测。"
        align="center"
      >
        <div class="ipq-actions">
          <el-radio-group
            v-model="selectedMode"
            size="small"
            :disabled="isRunning"
          >
            <el-radio-button value="dual">
              双栈
            </el-radio-button>
            <el-radio-button value="ipv4">
              仅 IPv4
            </el-radio-button>
            <el-radio-button value="ipv6">
              仅 IPv6
            </el-radio-button>
          </el-radio-group>
          <el-button
            v-if="report"
            size="small"
            plain
            @click="handleCopySummary"
          >
            复制摘要
          </el-button>
          <el-button
            type="primary"
            size="small"
            :loading="isRunning || starting"
            @click="handleRun"
          >
            {{ isRunning ? `体检中 (${elapsedSeconds}s)` : (report ? '重新体检' : '开始体检') }}
          </el-button>
        </div>
      </PageSectionHeader>
    </template>

    <div
      v-loading="loading"
      class="ipq-body"
    >
      <section class="ipq-section ipq-route">
        <h3 class="ipq-section__title">
          面板到节点 · TCP 连接
          <el-button
            size="small"
            :loading="historyLoading"
            @click="fetchHistory"
          >
            刷新线路
          </el-button>
        </h3>
        <template v-if="route">
          <div class="ipq-route-data">
            <div>延迟中位数<strong>{{ route.median }}</strong></div>
            <div>95 分位延迟<strong>{{ route.p95 }}</strong></div>
            <div>超过 1 秒<strong>{{ route.slow }} 次</strong></div>
            <div>连接失败<strong>{{ route.failed }} / {{ route.total }}</strong></div>
          </div>
          <div class="ipq-suitability-card__note">
            最近 {{ route.total }} 次探测 · {{ route.latest }} 更新。延迟仅统计连接成功的有效样本，实际下载速度还受本地网络影响。
          </div>
        </template>
        <div
          v-else
          class="ipq-empty-inline"
        >
          {{ historyLoading ? '正在加载线路数据…' : historyError || '暂无线路探测数据' }}
        </div>
      </section>
      <el-alert
        v-if="isRunning"
        type="info"
        show-icon
        :closable="false"
        class="ipq-alert"
        :title="`正在通过 SSH 在目标节点执行 IPQuality 体检（${modeLabel(runningMode)}）...`"
        description="检测可能需要几分钟，完成后自动刷新。下方保留上次报告。"
      />

      <el-alert
        v-else-if="jobError"
        type="error"
        show-icon
        :closable="false"
        class="ipq-alert"
        title="最近一次体检失败"
        :description="jobError"
      />

      <el-alert
        v-else-if="missingSSHHint"
        type="warning"
        show-icon
        :closable="false"
        class="ipq-alert"
        title="尚未保存节点 SSH 凭据"
        description="请先在「网络优化」页保存该节点的 SSH 密码或私钥，之后即可一键执行 IP 质量体检。"
      />

      <template v-if="report">
        <div class="ipq-summary-bar">
          <div class="ipq-summary-bar__main">
            <strong class="ipq-summary-bar__headline">出口 IP 报告</strong>
            <el-radio-group
              v-if="savedReport?.alternate"
              v-model="showAlternate"
              size="small"
              aria-label="查看出口报告"
            >
              <el-radio-button :value="false">
                {{ savedReport.ip_version }}
              </el-radio-button>
              <el-radio-button :value="true">
                {{ savedReport.alternate.ip_version }}
              </el-radio-button>
            </el-radio-group>
            <span v-else-if="report.mode === 'dual'">
              双栈检测仅收到 {{ report.ip_version || '一份' }} 结果
            </span>
            <span v-else>{{ modeLabel(report.mode) }}</span>
          </div>
          <div class="ipq-summary-bar__meta">
            <span v-if="checkedAtDisplay">{{ checkedAtDisplay }}</span>
            <span v-if="report.duration_ms">耗时 {{ (report.duration_ms / 1000).toFixed(1) }} 秒</span>
            <span v-if="report.script_version">{{ report.script_version }}</span>
          </div>
          <div
            v-if="ageDays >= 1"
            class="ipq-age"
          >
            这是 {{ ageDays }} 天前的报告，出口信誉和站点结果可能已变化。
          </div>
        </div>

        <div
          v-if="suitabilityCards.length"
          class="ipq-suitability-grid"
        >
          <div
            v-for="item in suitabilityCards"
            :key="item.key"
            class="ipq-suitability-card"
          >
            <div class="ipq-suitability-card__top">
              <span class="ipq-suitability-card__title">{{ item.title }}</span>
              <span :class="['ipq-pill', `is-${item.level}`]">{{ item.verdict }}</span>
            </div>
            <div class="ipq-suitability-card__note">
              {{ item.note }}
            </div>
          </div>
        </div>

        <div class="ipq-grid">
          <section class="ipq-section">
            <h3 class="ipq-section__title">
              基础归属
            </h3>
            <div class="ipq-kv-list">
              <div class="ipq-kv">
                <span>出口 IP</span>
                <code>{{ report.ip || '-' }}</code>
              </div>
              <div
                v-if="report.ip_type"
                class="ipq-kv"
              >
                <span>IP 属性</span>
                <span class="ipq-pill is-low">{{ report.ip_type }}</span>
              </div>
              <div class="ipq-kv">
                <span>ASN</span>
                <strong>{{ report.asn ? `AS${String(report.asn).replace(/^AS/i, '')}` : '-' }}</strong>
              </div>
              <div class="ipq-kv">
                <span>组织 / ISP</span>
                <strong>{{ report.organization || '-' }}</strong>
              </div>
              <div class="ipq-kv">
                <span>地理位置</span>
                <strong>{{ locationText }}</strong>
              </div>
              <div class="ipq-kv">
                <span>时区</span>
                <strong>{{ report.timezone || '-' }}</strong>
              </div>
            </div>
          </section>

          <section class="ipq-section">
            <h3 class="ipq-section__title">
              IP 类型与属性
            </h3>
            <div
              v-if="usageEntries.length || companyEntries.length"
              class="ipq-type-groups"
            >
              <div
                v-if="usageEntries.length"
                class="ipq-type-group"
              >
                <div class="ipq-type-group__label">
                  使用类型
                </div>
                <div class="ipq-chip-list">
                  <span
                    v-for="[src, val] in usageEntries"
                    :key="`usage-${src}`"
                    class="ipq-chip"
                  >
                    <em>{{ src }}</em>
                    <strong>{{ val }}</strong>
                  </span>
                </div>
              </div>
              <div
                v-if="companyEntries.length"
                class="ipq-type-group"
              >
                <div class="ipq-type-group__label">
                  公司类型
                </div>
                <div class="ipq-chip-list">
                  <span
                    v-for="[src, val] in companyEntries"
                    :key="`company-${src}`"
                    class="ipq-chip"
                  >
                    <em>{{ src }}</em>
                    <strong>{{ val }}</strong>
                  </span>
                </div>
              </div>
            </div>
            <div
              v-else
              class="ipq-empty-inline"
            >
              暂无结构化类型数据
            </div>
          </section>

          <section class="ipq-section">
            <h3 class="ipq-section__title">
              风控评分
            </h3>
            <div
              v-if="displayRiskScores.length"
              class="ipq-score-list"
            >
              <div
                v-for="item in displayRiskScores"
                :key="item.source"
                class="ipq-score-row"
              >
                <span class="ipq-score-row__source">{{ item.source }}</span>
                <span :class="['ipq-pill', `is-${item.level || 'unknown'}`]">
                  {{ item.value }}
                </span>
              </div>
            </div>
            <div
              v-else
              class="ipq-empty-inline"
            >
              暂无风控评分数据
            </div>
          </section>

          <section class="ipq-section">
            <h3 class="ipq-section__title">
              黑名单与邮件端口
            </h3>
            <div class="ipq-kv-list">
              <div class="ipq-kv">
                <span>DNSBL 黑名单</span>
                <strong
                  v-if="report.blacklist?.total_checked || report.blacklist?.listed_count"
                  :class="report.blacklist?.listed_count > 0 ? 'is-danger-text' : 'is-success-text'"
                >
                  命中 {{ report.blacklist?.listed_count || 0 }}
                  <template v-if="report.blacklist?.marked_count"> · 标记 {{ report.blacklist.marked_count }}</template>
                  <template v-if="report.blacklist?.clean_count"> · 正常 {{ report.blacklist.clean_count }}</template>
                  <template v-if="report.blacklist?.total_checked"> / 共 {{ report.blacklist.total_checked }}</template>
                </strong>
                <span v-else>未检测</span>
              </div>
              <div
                v-if="report.port25_open !== undefined && report.port25_open !== null"
                class="ipq-kv"
              >
                <span>出站 TCP 25</span>
                <span :class="['ipq-pill', report.port25_open ? 'is-low' : 'is-high']">
                  {{ report.port25_open ? '可达' : '未连通' }}
                </span>
              </div>
              <div
                v-if="report.blacklist?.listed_sources?.length"
                class="ipq-kv"
              >
                <span>命中来源</span>
                <div class="ipq-chip-list">
                  <span
                    v-for="src in report.blacklist.listed_sources"
                    :key="src"
                    class="ipq-pill is-high"
                  >
                    {{ src }}
                  </span>
                </div>
              </div>
            </div>
            <div
              v-if="report.mail?.length"
              class="ipq-mail-grid"
            >
              <span
                v-for="item in report.mail"
                :key="item.provider"
                :class="['ipq-pill', item.reachable ? 'is-low' : 'is-high']"
              >
                {{ item.provider }}: {{ item.status || (item.reachable ? '可达' : '不可达') }}
              </span>
            </div>
          </section>

          <section
            v-if="displayFactors.length || displayCountryConsistency"
            class="ipq-section ipq-section--wide"
          >
            <h3 class="ipq-section__title">
              风险因子矩阵
              <span
                v-if="displayCountryConsistency"
                :class="['ipq-pill', displayCountryConsistency.consistent ? 'is-low' : 'is-medium']"
              >
                多库定位：{{ displayCountryConsistency.consistent ? `${displayCountryConsistency.checked_count}/${displayCountryConsistency.checked_count} 一致 (${displayCountryConsistency.primary_code})` : `存在漂移 (${displayCountryConsistency.primary_code})` }}
              </span>
            </h3>
            <div class="ipq-factor-grid">
              <div
                v-for="factor in displayFactors"
                :key="factor.key"
                class="ipq-factor-item"
                :title="formatFactorTooltip(factor)"
              >
                <span class="ipq-factor-item__label">{{ factor.label }}</span>
                <span :class="['ipq-pill', factorPillClass(factor)]">
                  {{ factor.flagged_count }} / {{ factor.checked_count }}
                </span>
              </div>
            </div>
          </section>

          <section class="ipq-section ipq-section--wide">
            <h3 class="ipq-section__title">
              流媒体与 AI 服务解锁
              <span
                v-if="report.media?.length"
                class="ipq-section__count"
              >
                已解锁 {{ report.summary?.unlocked_count || 0 }} / {{ report.media.length }}
              </span>
            </h3>
            <div
              v-if="report.media?.length"
              class="ipq-media-grid"
            >
              <div
                v-for="item in report.media"
                :key="item.name"
                class="ipq-media-item"
              >
                <span class="ipq-media-item__name">{{ item.name }}</span>
                <span :class="['ipq-pill', mediaLevelClass(item.level)]">
                  {{ item.status }}<template v-if="cleanField(item.region)"> ({{ cleanField(item.region) }})</template><template v-if="cleanField(item.type)"> · {{ cleanField(item.type) }}</template>
                </span>
              </div>
            </div>
            <div
              v-else
              class="ipq-empty-inline"
            >
              暂无流媒体与 AI 解锁数据
            </div>
          </section>
        </div>

        <el-collapse
          v-if="rawDisplayText"
          v-model="rawPanels"
          class="ipq-raw-collapse"
        >
          <el-collapse-item
            name="raw"
            title="查看原始 IPQuality JSON / 输出"
          >
            <pre class="ipq-raw-pre">{{ rawDisplayText }}</pre>
          </el-collapse-item>
        </el-collapse>
      </template>

      <el-empty
        v-else-if="!isRunning && !loading"
        description="该节点尚未执行 IP 质量体检，点击下方或右上角「开始体检」即可通过 SSH 一键检测。"
      >
        <el-button
          type="primary"
          :loading="starting"
          @click="handleRun"
        >
          开始体检
        </el-button>
      </el-empty>
    </div>
  </el-card>
</template>

<script setup>
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import PageSectionHeader from '@/components/PageSectionHeader.vue'
import { nodesApi, nodeHealthApi } from '@/api'
import { copyText } from '@/utils/clipboard'
import { extractErrorMessage } from '@/utils/entitlement'

const props = defineProps({
  nodeId: {
    type: [Number, String],
    required: true
  },
  sshPayload: {
    type: Object,
    default: null
  }
})

const loading = ref(false)
const starting = ref(false)
const selectedMode = ref('dual')
const status = ref('idle')
const runningMode = ref('dual')
const startedAt = ref('')
const checkedAt = ref('')
const jobError = ref('')
const sshDefaults = ref(null)
const savedReport = ref(null)
const showAlternate = ref(false)
const report = computed(() => showAlternate.value && savedReport.value?.alternate
  ? savedReport.value.alternate
  : savedReport.value)
const ageDays = computed(() => {
  const checked = Date.parse(report.value?.checked_at || checkedAt.value)
  return Number.isFinite(checked) ? Math.floor((nowTick.value - checked) / 86400000) : 0
})
const historyLoading = ref(false)
const historyError = ref('')
const history = ref([])
const route = computed(() => {
  const rows = history.value
  if (!rows.length) return null
  const times = rows.filter(r => r.tcp_ok && Number.isFinite(r.latency) && r.latency > 0)
    .map(r => r.latency).sort((a, b) => a - b)
  const ms = n => Number.isFinite(n) ? n + ' ms' : '—'
  const mid = Math.floor(times.length / 2)
  const last = Date.parse(rows[0].checked_at)
  return {
    latest: Number.isFinite(last) ? new Date(last).toLocaleString('zh-CN') : '时间未知',
    median: ms(times.length % 2 ? times[mid] : (times[mid - 1] + times[mid]) / 2),
    p95: ms(times[Math.ceil(times.length * 0.95) - 1]),
    slow: times.filter(t => t > 1000).length,
    failed: rows.filter(r => r.tcp_ok === false).length,
    total: rows.length
  }
})

let generation = 0
const fetchHistory = async () => {
  if (!props.nodeId) return
  const current = generation
  historyLoading.value = true
  historyError.value = ''
  try {
    const res = await nodeHealthApi.getHistory(props.nodeId, { limit: 120 })
    if (current === generation) history.value = res?.history || []
  } catch {
    if (current === generation) {
      history.value = []
      historyError.value = '线路数据加载失败，请重试'
    }
  } finally {
    if (current === generation) historyLoading.value = false
  }
}
const rawPanels = ref([])
const nowTick = ref(Date.now())

let pollTimer = null
let clockTimer = null

const isRunning = computed(() => status.value === 'running')
const missingSSHHint = computed(() => {
  if (!sshDefaults.value) return false
  const hasSaved = Boolean(sshDefaults.value.has_saved_password || sshDefaults.value.has_saved_private_key)
  const hasDraft = Boolean(props.sshPayload?.password || props.sshPayload?.private_key)
  return !hasSaved && !hasDraft
})

const elapsedSeconds = computed(() => {
  if (!isRunning.value || !startedAt.value) return 0
  const startMs = new Date(startedAt.value).getTime()
  if (Number.isNaN(startMs)) return 0
  return Math.max(0, Math.floor((nowTick.value - startMs) / 1000))
})

const checkedAtDisplay = computed(() => {
  const raw = report.value?.checked_at || checkedAt.value
  if (!raw) return ''
  const dt = new Date(raw)
  return Number.isNaN(dt.getTime()) ? String(raw) : dt.toLocaleString('zh-CN')
})

const ansiColor = new RegExp(String.fromCharCode(27) + '\\[?[0-9;]*[a-zA-Z]', 'g')
const cleanField = (val) => {
  const s = String(val ?? '').replace(ansiColor, '').trim()
  return ['null', 'n/a', 'none', 'undefined', '-'].includes(s.toLowerCase()) ? '' : s
}

const locationText = computed(() => {
  if (!report.value) return '-'
  const parts = [report.value.country, report.value.region, report.value.city]
    .map(cleanField)
    .filter(Boolean)
  const deduped = [...new Set(parts)]
  return deduped.length ? deduped.join(' / ') : '-'
})

const displayRiskScores = computed(() =>
  (report.value?.risk_scores || []).filter(item => cleanField(item.value))
)

const parsedRawFactor = computed(() => {
  const raw = report.value?.raw_json
  if (!raw) return null
  try {
    const obj = typeof raw === 'string' ? JSON.parse(raw) : raw
    return obj?.Factor || obj?.factor || null
  } catch {
    return null
  }
})

const displayFactors = computed(() => {
  if (Array.isArray(report.value?.factors) && report.value.factors.length) {
    return report.value.factors
  }
  const rawFactor = parsedRawFactor.value
  if (!rawFactor) return []
  const defs = [
    ['Proxy', '代理 Proxy'],
    ['VPN', 'VPN'],
    ['Tor', 'Tor 出口'],
    ['Server', '机房 Server'],
    ['Abuser', '滥用 Abuser'],
    ['Robot', '机器人 Robot']
  ]
  const out = []
  for (const [key, label] of defs) {
    const sub = rawFactor[key]
    if (!sub || typeof sub !== 'object') continue
    const sources = {}
    let flagged = 0
    for (const [src, val] of Object.entries(sub)) {
      if (typeof val === 'boolean') {
        sources[src] = val
        if (val) flagged++
      }
    }
    const checked = Object.keys(sources).length
    if (checked > 0) {
      out.push({ key, label, flagged_count: flagged, checked_count: checked, sources })
    }
  }
  return out
})

const displayCountryConsistency = computed(() => {
  if (report.value?.country_consistency) return report.value.country_consistency
  const cc = parsedRawFactor.value?.CountryCode
  if (!cc || typeof cc !== 'object') return null
  const codes = {}
  const counts = {}
  for (const [src, val] of Object.entries(cc)) {
    const code = cleanField(val).toUpperCase()
    if (!code) continue
    codes[src] = code
    counts[code] = (counts[code] || 0) + 1
  }
  const checked = Object.keys(codes).length
  if (!checked) return null
  const sorted = Object.entries(counts).sort((a, b) => b[1] - a[1])
  return {
    consistent: sorted.length === 1,
    primary_code: sorted[0][0],
    checked_count: checked,
    codes
  }
})

const factorPillClass = (factor) => {
  if (!factor || !factor.checked_count) return 'is-unknown'
  if (factor.key === 'Server') {
    return factor.flagged_count > 0 ? 'is-medium' : 'is-low'
  }
  if (factor.flagged_count === 0) return 'is-low'
  return factor.flagged_count >= 2 ? 'is-high' : 'is-medium'
}

const formatFactorTooltip = (factor) => {
  const entries = Object.entries(factor?.sources || {})
  if (!entries.length) return ''
  return entries.map(([src, val]) => `${src}: ${val ? '是' : '否'}`).join(' | ')
}

const suitabilityCards = computed(() => {
  const r = report.value
  if (!r) return []
  const mediaList = r.media || []
  const chatgpt = mediaList.find(m => /chatgpt|openai/i.test(m.name))
  const risk = r.summary?.risk_level || 'unknown'
  const scores = displayRiskScores.value
  const abuse = displayFactors.value.find(f => f.key === 'Abuser')
  const proxyCard = {
    key: 'proxy', title: 'IP 风控', verdict: riskLevelLabel(risk), level: risk,
    note: [
      scores.length ? `${scores.length} 家评分，${scores.filter(s => s.level === 'high').length} 家偏高` : '暂无有效评分',
      abuse?.checked_count ? `滥用标记 ${abuse.flagged_count}/${abuse.checked_count}` : '无滥用检测数据'
    ].join(' · ')
  }
  const aiCard = {
    key: 'ai', title: 'ChatGPT', verdict: chatgpt?.status || '未检测',
    level: chatgpt?.level === 'unlocked' ? 'low' : chatgpt?.level === 'blocked' ? 'high' : chatgpt?.level === 'limited' ? 'medium' : 'unknown',
    note: chatgpt ? [cleanField(chatgpt.region), cleanField(chatgpt.type), '仅代表检测时的访问结果'].filter(Boolean).join(' · ') : '报告未提供此项'
  }
  const media = mediaList.filter(m => m !== chatgpt)
  const unlocked = media.filter(m => m.level === 'unlocked').length
  const blocked = media.filter(m => m.level === 'blocked').length
  const limited = media.filter(m => m.level === 'limited').length
  const unknown = media.length - unlocked - blocked - limited
  const mediaCard = {
    key: 'media', title: '其他平台', verdict: media.length ? `${unlocked}/${media.length} 解锁` : '未检测',
    level: unknown === media.length ? 'unknown' : unlocked === media.length ? 'low' : blocked === media.length ? 'high' : 'medium',
    note: media.length ? `受限 ${limited} · 屏蔽 ${blocked} · 未知 ${unknown}` : '暂无平台结果'
  }
  const listed = r.blacklist?.listed_count || 0
  const checked = r.blacklist?.total_checked || 0
  const mailCard = {
    key: 'mail', title: '邮件投递',
    verdict: r.port25_open == null ? '端口未检测' : r.port25_open ? '25 端口可达' : '25 端口未通',
    level: listed || r.port25_open === false ? 'medium' : r.port25_open && checked ? 'low' : 'unknown',
    note: (checked || listed ? `DNSBL 命中 ${listed}/${checked || '未知'}` : 'DNSBL 未检测') + '，仅用于邮件评估'
  }

  return [proxyCard, aiCard, mediaCard, mailCard]
})

const handleCopySummary = async () => {
  if (!report.value) return
  const r = report.value
  const lines = [
    `【IP 质量体检摘要】`,
    `检测时间：${checkedAtDisplay.value || "未知"}`,
    `出口报告：${r.summary?.headline || riskLevelLabel(r.summary?.risk_level)}`,
    `出口 IP：${r.ip || '-'} | ASN：${r.asn ? `AS${String(r.asn).replace(/^AS/i, '')}` : '-'} | 组织：${r.organization || '-'}`,
    `归属地：${locationText.value}${r.ip_type ? ` | 属性：${r.ip_type}` : ''}`,
    displayRiskScores.value.length
      ? `风控分：${displayRiskScores.value.map(s => `${s.source}=${s.value}`).join(', ')}`
      : '',
    displayFactors.value.length
      ? `风险因子：${displayFactors.value.map(f => `${f.label} ${f.flagged_count}/${f.checked_count}`).join(' | ')}`
      : '',
    (r.media || []).length
      ? `流媒体/AI：${r.media.map(m => `${m.name}:${m.status}${cleanField(m.region) ? `(${cleanField(m.region)})` : ''}`).join(', ')}`
      : '',
    r.blacklist?.total_checked
      ? `DNSBL：黑名单 ${r.blacklist.listed_count} / 标记 ${r.blacklist.marked_count || 0} / 正常 ${r.blacklist.clean_count || 0} (共 ${r.blacklist.total_checked})`
      : ''
  ].filter(Boolean)
  try {
    await copyText(lines.join('\n'))
    ElMessage.success('体检摘要已复制到剪贴板')
  } catch {
    ElMessage.error('复制失败，请手动复制')
  }
}

const usageEntries = computed(() => Object.entries(report.value?.usage_types || {}))
const companyEntries = computed(() => Object.entries(report.value?.company_types || {}))

const rawDisplayText = computed(() => {
  if (!report.value) return ''
  if (report.value.raw_json) {
    try {
      const obj = typeof report.value.raw_json === 'string'
        ? JSON.parse(report.value.raw_json)
        : report.value.raw_json
      return JSON.stringify(obj, null, 2)
    } catch {
      return String(report.value.raw_json)
    }
  }
  return report.value.raw_output || ''
})

const modeLabel = (mode) => {
  if (mode === 'ipv4') return '仅 IPv4'
  if (mode === 'ipv6') return '仅 IPv6'
  return '双栈'
}

const riskLevelLabel = (level) => {
  const map = { low: '较低', medium: '需关注', mixed: '评分分歧', high: '偏高', unknown: '待评估' }
  return map[level] || '待评估'
}

const mediaLevelClass = (level) => {
  if (level === 'unlocked') return 'is-low'
  if (level === 'limited') return 'is-medium'
  if (level === 'blocked') return 'is-high'
  return 'is-unknown'
}

const stopPolling = () => {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
  if (clockTimer) {
    clearInterval(clockTimer)
    clockTimer = null
  }
}

const startPolling = () => {
  stopPolling()
  clockTimer = setInterval(() => {
    nowTick.value = Date.now()
  }, 1000)
  pollTimer = setInterval(() => {
    fetchIPQuality({ silent: true })
  }, 3000)
}

const fetchIPQuality = async ({ silent = false } = {}) => {
  if (!props.nodeId) return
  const current = generation
  if (!silent) loading.value = true
  const wasRunning = status.value === 'running'
  try {
    const res = await nodesApi.getIPQuality(props.nodeId)
    if (current !== generation) return
    status.value = res?.status || 'idle'
    runningMode.value = res?.mode || selectedMode.value
    startedAt.value = res?.started_at || ''
    checkedAt.value = res?.checked_at || ''
    jobError.value = res?.error || ''
    if (res?.ssh_defaults) {
      sshDefaults.value = res.ssh_defaults
    }
    savedReport.value = res?.report || null
    nowTick.value = Date.now()
    if (!savedReport.value?.alternate) showAlternate.value = false
    if (status.value === 'running') {
      if (!pollTimer) startPolling()
    } else {
      stopPolling()
      if (wasRunning && status.value === 'completed') {
        ElMessage.success('IP 质量体检已完成')
      } else if (wasRunning && status.value === 'failed' && jobError.value) {
        ElMessage.error(jobError.value)
      }
    }
  } catch (error) {
    if (current === generation && !silent) {
      ElMessage.error(extractErrorMessage(error) || '加载 IP 质量体检状态失败')
    }
  } finally {
    if (current === generation && !silent) loading.value = false
  }
}

const handleRun = async () => {
  if (!props.nodeId || isRunning.value || starting.value) return
  const current = generation
  starting.value = true
  jobError.value = ''
  try {
    const payload = { mode: selectedMode.value }
    if (props.sshPayload && props.sshPayload.host) {
      payload.ssh = props.sshPayload
    }
    const res = await nodesApi.runIPQuality(props.nodeId, payload)
    if (current !== generation) return
    status.value = res?.status || 'running'
    runningMode.value = res?.mode || selectedMode.value
    startedAt.value = res?.started_at || new Date().toISOString()
    nowTick.value = Date.now()
    ElMessage.success(res?.message || 'IP 质量体检已开始')
    startPolling()
  } catch (error) {
    if (current !== generation) return
    const msg = extractErrorMessage(error) || '启动 IP 质量体检失败'
    jobError.value = msg
    ElMessage.error(msg)
  } finally {
    if (current === generation) starting.value = false
  }
}

watch(() => props.nodeId, () => {
  stopPolling()
  generation++
  checkedAt.value = ''
  savedReport.value = null
  starting.value = false
  sshDefaults.value = null
  history.value = []
  showAlternate.value = false
  jobError.value = ''
  status.value = 'idle'
  fetchIPQuality()
  fetchHistory()
}, { immediate: true })

onBeforeUnmount(() => {
  generation++
  stopPolling()
})
</script>

<style scoped>
.ipq-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}

.ipq-body {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.ipq-alert {
  margin-bottom: 4px;
}

.ipq-summary-bar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  padding: 14px 16px;
  border-radius: 14px;
  border: 1px solid var(--el-border-color-lighter);
  background: var(--el-fill-color-light);
}

.ipq-summary-bar__main {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.ipq-summary-bar__headline {
  font-size: 15px;
  color: var(--el-text-color-primary);
}

.ipq-summary-bar__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.ipq-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px;
}

.ipq-suitability-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.ipq-suitability-card {
  padding: 12px 14px;
  border-radius: 12px;
  border: 1px solid var(--el-border-color-lighter);
  background: var(--el-bg-color);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.ipq-suitability-card__top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.ipq-suitability-card__title {
  font-size: 13px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.ipq-suitability-card__note {
  font-size: 12px;
  line-height: 1.45;
  color: var(--el-text-color-secondary);
}

.ipq-factor-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(175px, 1fr));
  gap: 10px;
}

.ipq-factor-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 12px;
  border-radius: 10px;
  background: var(--el-fill-color-light);
  border: 1px solid var(--el-border-color-lighter);
  font-size: 12px;
}

.ipq-factor-item__label {
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.ipq-section {
  padding: 16px;
  border-radius: 14px;
  border: 1px solid var(--el-border-color-lighter);
  background: var(--el-bg-color);
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.ipq-section--wide {
  grid-column: 1 / -1;
}

.ipq-section__title {
  margin: 0;
  font-size: 14px;
  font-weight: 700;
  color: var(--el-text-color-primary);
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.ipq-section__count {
  font-size: 12px;
  font-weight: 600;
  color: var(--el-text-color-secondary);
}

.ipq-kv-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.ipq-kv {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 12px;
  font-size: 13px;
}

.ipq-kv > span {
  color: var(--el-text-color-secondary);
  flex-shrink: 0;
}

.ipq-kv > strong,
.ipq-kv > code {
  color: var(--el-text-color-primary);
  text-align: right;
  word-break: break-all;
}

.ipq-type-groups {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.ipq-type-group__label {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  margin-bottom: 6px;
}

.ipq-chip-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.ipq-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 8px;
  border-radius: 8px;
  background: var(--el-fill-color-light);
  border: 1px solid var(--el-border-color-lighter);
  font-size: 12px;
}

.ipq-chip em {
  font-style: normal;
  color: var(--el-text-color-secondary);
}

.ipq-chip strong {
  color: var(--el-text-color-primary);
}

.ipq-score-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.ipq-score-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 10px;
  font-size: 13px;
}

.ipq-score-row__source {
  color: var(--el-text-color-regular);
}

.ipq-mail-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  padding-top: 6px;
  border-top: 1px solid var(--el-border-color-lighter);
}

.ipq-media-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(260px, 100%), 1fr));
  gap: 10px;
}

.ipq-media-item {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: 10px;
  background: var(--el-fill-color-light);
  border: 1px solid var(--el-border-color-lighter);
  font-size: 12px;
}

.ipq-media-item__name {
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.ipq-pill {
  display: inline-flex;
  align-items: center;
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}

.is-low {
  background: rgba(16, 185, 129, 0.14);
  color: #047857;
}

:is(.is-medium, .is-mixed) {
  background: rgba(245, 158, 11, 0.16);
  color: #b45309;
}

.is-high {
  background: rgba(239, 68, 68, 0.14);
  color: #b91c1c;
}

.is-unknown {
  background: var(--el-fill-color);
  color: var(--el-text-color-secondary);
}

html.dark .ipq-card .is-low {
  background: rgba(16, 185, 129, 0.2);
  color: #6ee7b7;
}

html.dark .ipq-card :is(.is-medium, .is-mixed) {
  background: rgba(245, 158, 11, 0.22);
  color: #fcd34d;
}

html.dark .ipq-card .is-high {
  background: rgba(239, 68, 68, 0.22);
  color: #fca5a5;
}

.is-success-text {
  color: var(--el-color-success) !important;
}

.is-danger-text {
  color: var(--el-color-danger) !important;
}

.ipq-empty-inline {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.ipq-raw-collapse {
  border-radius: 12px;
}

.ipq-raw-pre {
  margin: 0;
  padding: 12px;
  max-height: 360px;
  overflow: auto;
  border-radius: 10px;
  background: var(--el-fill-color-darker);
  color: var(--el-text-color-primary);
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  line-height: 1.5;
  white-space: pre-wrap;
  word-break: break-all;
}

.ipq-route-data {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  color: var(--el-text-color-secondary);
  font-size: 13px;
}

.ipq-route-data strong {
  display: block;
  color: var(--el-text-color-primary);
  font-size: 20px;
  font-variant-numeric: tabular-nums;
  margin-top: 4px;
}

.ipq-age {
  width: 100%;
  font-size: 13px;
  color: var(--el-color-warning);
}

.ipq-section__title, .ipq-media-item, .ipq-suitability-card__top, .ipq-kv {
  flex-wrap: wrap;
  gap: 8px;
}

.ipq-media-item, .ipq-section, .ipq-summary-bar__main {
  min-width: 0;
  overflow-wrap: anywhere;
}

@media (max-width: 900px) {
  .ipq-route-data { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .ipq-actions { width: 100%; }
  .ipq-actions .el-button { margin-left: 0; }
  .ipq-pill { white-space: normal; }
  .ipq-section { padding: 12px; }
  .ipq-media-grid { grid-template-columns: minmax(0, 1fr); }
  .ipq-grid,
  .ipq-suitability-grid {
    grid-template-columns: 1fr;
  }
}
</style>
