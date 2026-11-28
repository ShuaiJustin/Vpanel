<template>
  <el-card
    shadow="never"
    class="info-card ipq-card"
  >
    <template #header>
      <PageSectionHeader
        title="IP 质量体检"
        subtitle="基于 xykt/IPQuality（IP.Check.Place）通过节点 SSH 检测出口归属、风控评分、流媒体 / AI 解锁与黑名单"
        align="center"
      >
        <div class="ipq-actions">
          <el-radio-group
            v-model="selectedMode"
            size="small"
            :disabled="isRunning"
          >
            <el-radio-button label="dual">
              双栈
            </el-radio-button>
            <el-radio-button label="ipv4">
              仅 IPv4
            </el-radio-button>
            <el-radio-button label="ipv6">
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
      <el-alert
        v-if="isRunning"
        type="info"
        show-icon
        :closable="false"
        class="ipq-alert"
        :title="`正在通过 SSH 在目标节点执行 IPQuality 体检（${modeLabel(runningMode)}）...`"
        description="全量检测包含风控库、流媒体/AI 解锁与 400+ DNSBL 黑名单，通常需要 30–90 秒，结果会自动刷新。"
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
            <span :class="['ipq-risk-badge', `is-${report.summary?.risk_level || 'unknown'}`]">
              {{ riskLevelLabel(report.summary?.risk_level) }}
            </span>
            <strong class="ipq-summary-bar__headline">
              {{ report.summary?.headline || '体检已完成' }}
            </strong>
          </div>
          <div class="ipq-summary-bar__meta">
            <span>检测模式：{{ modeLabel(report.mode) }}</span>
            <span v-if="report.duration_ms">耗时：{{ (report.duration_ms / 1000).toFixed(1) }}s</span>
            <span v-if="checkedAtDisplay">时间：{{ checkedAtDisplay }}</span>
            <span v-if="report.script_version">脚本：{{ report.script_version }}</span>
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
                <strong :class="report.blacklist?.listed_count > 0 ? 'is-danger-text' : 'is-success-text'">
                  黑名单 {{ report.blacklist?.listed_count || 0 }}
                  <template v-if="report.blacklist?.marked_count"> · 标记 {{ report.blacklist.marked_count }}</template>
                  <template v-if="report.blacklist?.clean_count"> · 正常 {{ report.blacklist.clean_count }}</template>
                  / 共 {{ report.blacklist?.total_checked || 0 }}
                </strong>
              </div>
              <div
                v-if="report.port25_open !== undefined && report.port25_open !== null"
                class="ipq-kv"
              >
                <span>本地 25 端口</span>
                <span :class="['ipq-pill', report.port25_open ? 'is-low' : 'is-high']">
                  {{ report.port25_open ? '开放' : '关闭 / 阻断' }}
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
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import PageSectionHeader from '@/components/PageSectionHeader.vue'
import { nodesApi } from '@/api'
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
const report = ref(null)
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

const cleanField = (val) => {
  const s = String(val || '').replace(/\x1b\[?[0-9;]*[a-zA-Z]/g, '').trim()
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
  const unlocked = r.summary?.unlocked_count || 0
  const totalMedia = mediaList.length

  const aiCard = (() => {
    if (chatgpt?.level === 'unlocked' && risk !== 'high') {
      return { key: 'ai', title: 'AI 工具（ChatGPT）', verdict: '推荐', level: 'low', note: `已解锁${chatgpt.region ? ` (${cleanField(chatgpt.region)})` : ''}，风控表现良好` }
    }
    if (chatgpt?.level === 'unlocked') {
      return { key: 'ai', title: 'AI 工具（ChatGPT）', verdict: '可用', level: 'medium', note: '已解锁但部分库风控偏高，偶发验证' }
    }
    return { key: 'ai', title: 'AI 工具（ChatGPT）', verdict: chatgpt ? '受限' : '待评估', level: chatgpt ? 'high' : 'unknown', note: chatgpt ? `状态：${chatgpt.status}` : '未检测到 ChatGPT 项' }
  })()

  const mediaCard = (() => {
    if (!totalMedia) return { key: 'media', title: '流媒体解锁', verdict: '待评估', level: 'unknown', note: '暂无流媒体检测项' }
    const ratio = unlocked / totalMedia
    if (ratio >= 0.7) return { key: 'media', title: '流媒体解锁', verdict: '全面解锁', level: 'low', note: `已解锁 ${unlocked}/${totalMedia} 项主流平台` }
    if (unlocked > 0) return { key: 'media', title: '流媒体解锁', verdict: '部分解锁', level: 'medium', note: `已解锁 ${unlocked}/${totalMedia} 项，部分平台受限` }
    return { key: 'media', title: '流媒体解锁', verdict: '受限', level: 'high', note: `0/${totalMedia} 解锁，不适合流媒体` }
  })()

  const proxyCard = (() => {
    const abuser = displayFactors.value.find(f => f.key === 'Abuser')
    const proxyFlag = displayFactors.value.find(f => f.key === 'Proxy')
    if (risk === 'low' && (!abuser || abuser.flagged_count === 0) && (!proxyFlag || proxyFlag.flagged_count === 0)) {
      return { key: 'proxy', title: '日常代理 / 防盾', verdict: '纯净推荐', level: 'low', note: '低风控且无代理/滥用标记，适合日常使用' }
    }
    if (risk === 'high' || (abuser && abuser.flagged_count >= 2)) {
      return { key: 'proxy', title: '日常代理 / 防盾', verdict: '易触发验证', level: 'high', note: '高风险或存在滥用记录，访问敏感站点易弹盾' }
    }
    return { key: 'proxy', title: '日常代理 / 防盾', verdict: '良好', level: 'medium', note: '常规浏览与代理可用，个别站点可能需验证' }
  })()

  const mailCard = (() => {
    if (r.port25_open === true && (r.blacklist?.listed_count || 0) === 0) {
      return { key: 'mail', title: '邮件发信', verdict: '支持发信', level: 'low', note: '25 端口开放且无 DNSBL 黑名单命中' }
    }
    if (r.port25_open === false) {
      return { key: 'mail', title: '邮件发信', verdict: '25 端口阻断', level: 'medium', note: '机房默认封禁 25 端口，常规代理不受影响' }
    }
    return { key: 'mail', title: '邮件发信', verdict: '待评估', level: 'unknown', note: '未检测到 25 端口状态' }
  })()

  return [aiCard, mediaCard, proxyCard, mailCard]
})

const handleCopySummary = async () => {
  if (!report.value) return
  const r = report.value
  const lines = [
    `【IP 质量体检摘要】`,
    `综合评估：${r.summary?.headline || riskLevelLabel(r.summary?.risk_level)}`,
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
  const map = { low: '低风险', medium: '中等风险', high: '高风险', unknown: '待评估' }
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
  if (!silent) loading.value = true
  const wasRunning = status.value === 'running'
  try {
    const res = await nodesApi.getIPQuality(props.nodeId)
    status.value = res?.status || 'idle'
    runningMode.value = res?.mode || selectedMode.value
    startedAt.value = res?.started_at || ''
    checkedAt.value = res?.checked_at || ''
    jobError.value = res?.error || ''
    if (res?.ssh_defaults) {
      sshDefaults.value = res.ssh_defaults
    }
    if (res?.report) {
      report.value = res.report
    }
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
    if (!silent) {
      ElMessage.error(extractErrorMessage(error) || '加载 IP 质量体检状态失败')
    }
  } finally {
    if (!silent) loading.value = false
  }
}

const handleRun = async () => {
  if (!props.nodeId || isRunning.value || starting.value) return
  starting.value = true
  jobError.value = ''
  try {
    const payload = { mode: selectedMode.value }
    if (props.sshPayload && props.sshPayload.host) {
      payload.ssh = props.sshPayload
    }
    const res = await nodesApi.runIPQuality(props.nodeId, payload)
    status.value = res?.status || 'running'
    runningMode.value = res?.mode || selectedMode.value
    startedAt.value = res?.started_at || new Date().toISOString()
    nowTick.value = Date.now()
    ElMessage.success(res?.message || 'IP 质量体检已开始')
    startPolling()
  } catch (error) {
    const msg = extractErrorMessage(error) || '启动 IP 质量体检失败'
    jobError.value = msg
    ElMessage.error(msg)
  } finally {
    starting.value = false
  }
}

watch(() => props.nodeId, () => {
  stopPolling()
  report.value = null
  jobError.value = ''
  status.value = 'idle'
  fetchIPQuality()
})

onMounted(() => {
  fetchIPQuality()
})

onBeforeUnmount(() => {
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

.ipq-risk-badge {
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 700;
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
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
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

.ipq-pill,
.ipq-risk-badge {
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

.is-medium {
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

:global(html.dark) .is-low {
  background: rgba(16, 185, 129, 0.2);
  color: #6ee7b7;
}

:global(html.dark) .is-medium {
  background: rgba(245, 158, 11, 0.22);
  color: #fcd34d;
}

:global(html.dark) .is-high {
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

@media (max-width: 900px) {
  .ipq-grid,
  .ipq-suitability-grid {
    grid-template-columns: 1fr;
  }
}
</style>
