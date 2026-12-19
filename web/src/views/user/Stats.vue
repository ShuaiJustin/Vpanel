<template>
  <div class="stats-page">
    <!-- 页面标题 -->
    <div class="page-header">
      <div class="header-content">
        <h1 class="page-title">
          使用统计
        </h1>
        <p class="page-subtitle">
          查看所选时间范围内的流量历史汇总；这与首页显示的本月套餐流量口径不同
        </p>
        <p class="page-hint">
          {{ statsRefreshHint }}
        </p>
      </div>
      <el-button
        :loading="exporting"
        :class="{ 'full-width-btn': isMobile }"
        @click="exportData"
      >
        <el-icon><Download /></el-icon>
        导出数据
      </el-button>
    </div>

    <!-- 时间范围选择 -->
    <div class="time-selector">
      <el-radio-group
        v-model="presetTimeRange"
        @change="handlePresetRangeChange"
      >
        <el-radio-button value="day">
          今日
        </el-radio-button>
        <el-radio-button value="week">
          本周
        </el-radio-button>
        <el-radio-button value="month">
          本月
        </el-radio-button>
        <el-radio-button value="year">
          本年
        </el-radio-button>
      </el-radio-group>

      <el-date-picker
        v-model="customRange"
        type="daterange"
        :style="{ width: customRangeWidth }"
        value-format="YYYY-MM-DD"
        range-separator="至"
        start-placeholder="开始日期"
        end-placeholder="结束日期"
        :shortcuts="dateShortcuts"
        @change="handleCustomRange"
      />
    </div>

    <!-- 统计概览 -->
    <el-row
      :gutter="20"
      class="stats-overview"
    >
      <el-col
        :xs="24"
        :sm="12"
        :lg="6"
      >
        <div class="stat-card">
          <div class="stat-icon upload">
            <el-icon><Upload /></el-icon>
          </div>
          <div class="stat-content">
            <div class="stat-label">
              上传流量
            </div>
            <div class="stat-value">
              {{ formatTraffic(stats.upload) }}
            </div>
          </div>
        </div>
      </el-col>

      <el-col
        :xs="24"
        :sm="12"
        :lg="6"
      >
        <div class="stat-card">
          <div class="stat-icon download">
            <el-icon><Download /></el-icon>
          </div>
          <div class="stat-content">
            <div class="stat-label">
              下载流量
            </div>
            <div class="stat-value">
              {{ formatTraffic(stats.download) }}
            </div>
          </div>
        </div>
      </el-col>

      <el-col
        :xs="24"
        :sm="12"
        :lg="6"
      >
        <div class="stat-card">
          <div class="stat-icon total">
            <el-icon><DataLine /></el-icon>
          </div>
          <div class="stat-content">
            <div class="stat-label">
              总流量
            </div>
            <div class="stat-value">
              {{ formatTraffic(stats.total) }}
            </div>
          </div>
        </div>
      </el-col>

      <el-col
        :xs="24"
        :sm="12"
        :lg="6"
      >
        <div class="stat-card">
          <div class="stat-icon connections">
            <el-icon><Connection /></el-icon>
          </div>
          <div class="stat-content">
            <div class="stat-label">
              使用节点
            </div>
            <div class="stat-value">
              {{ stats.nodes }}
            </div>
          </div>
        </div>
      </el-col>
    </el-row>

    <!-- 流量图表 -->
    <el-card
      class="chart-card"
      shadow="never"
    >
      <template #header>
        <div class="card-header">
          <span>流量趋势</span>
          <el-radio-group
            v-model="chartType"
            size="small"
          >
            <el-radio-button value="line">
              折线图
            </el-radio-button>
            <el-radio-button value="bar">
              柱状图
            </el-radio-button>
          </el-radio-group>
        </div>
      </template>

      <div
        v-if="loading"
        class="chart-loading"
      >
        <el-icon class="loading-icon">
          <Loading />
        </el-icon>
        <p>加载数据中...</p>
      </div>

      <div
        v-else
        class="chart-container"
      >
        <div
          ref="trafficChart"
          style="width: 100%; height: 100%;"
        />
      </div>
    </el-card>

    <!-- 节点使用统计 -->
    <el-row :gutter="20">
      <el-col
        :xs="24"
        :lg="12"
      >
        <el-card
          class="usage-card"
          shadow="never"
        >
          <template #header>
            <span>节点使用排行</span>
          </template>

          <div
            v-if="nodeUsage.length === 0"
            class="empty-state"
          >
            暂无数据
          </div>

          <div
            v-else
            class="usage-list"
          >
            <div 
              v-for="(item, index) in nodeUsage" 
              :key="item.node_id"
              class="usage-item"
            >
              <div class="usage-rank">
                {{ index + 1 }}
              </div>
              <div class="usage-info">
                <div class="usage-name">
                  {{ item.node_name }}
                </div>
                <el-progress 
                  :percentage="item.percentage" 
                  :stroke-width="8"
                  :show-text="false"
                />
              </div>
              <div class="usage-value">
                {{ formatTraffic(item.traffic) }}
              </div>
            </div>
          </div>
        </el-card>
      </el-col>

      <el-col
        :xs="24"
        :lg="12"
      >
        <el-card
          class="usage-card"
          shadow="never"
        >
          <template #header>
            <span>协议使用分布</span>
          </template>

          <div
            v-if="protocolUsage.length === 0"
            class="empty-state"
          >
            暂无数据
          </div>

          <div
            v-else
            class="protocol-chart"
          >
            <div
              ref="protocolChart"
              style="width: 100%; height: 100%;"
            />
          </div>
        </el-card>
      </el-col>
    </el-row>

    <!-- 详细记录 -->
    <el-card
      class="records-card"
      shadow="never"
    >
      <template #header>
        <span>每日汇总</span>
      </template>

      <div class="table-wrap">
        <el-table
          class="mobile-records"
          :data="records"
          stripe
          :cell-style="mobileCellStyle"
        >
          <el-table-column
            label="日期"
            prop="date"
            width="120"
          />
          <el-table-column
            label="上传"
            width="120"
          >
            <template #default="{ row }">
              {{ formatTraffic(row.upload) }}
            </template>
          </el-table-column>
          <el-table-column
            label="下载"
            width="120"
          >
            <template #default="{ row }">
              {{ formatTraffic(row.download) }}
            </template>
          </el-table-column>
          <el-table-column
            label="总计"
            width="120"
          >
            <template #default="{ row }">
              {{ formatTraffic(row.total) }}
            </template>
          </el-table-column>
        </el-table>
      </div>
    </el-card>
  </div>
</template>

<script setup>
import { mobileCellStyle } from '@/utils/mobileTable'
import { ref, reactive, onMounted, onBeforeUnmount, nextTick, watch, computed } from 'vue'
import { ElMessage } from 'element-plus'
import { 
  Download, Upload, DataLine, Connection, Loading 
} from '@element-plus/icons-vue'
import { usePortalStatsStore } from '@/stores/portalStats'
import * as echarts from 'echarts/core'
import { BarChart, LineChart, PieChart } from 'echarts/charts'
import { GridComponent, LegendComponent, TooltipComponent } from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import { extractErrorMessage } from '@/utils/entitlement'
import { useViewport } from '@/composables/useViewport'
import { buildPortalStatsParams, formatTrafficBytes } from '@/utils/traffic'

echarts.use([
  BarChart,
  LineChart,
  PieChart,
  GridComponent,
  LegendComponent,
  TooltipComponent,
  CanvasRenderer,
])

const statsStore = usePortalStatsStore()
const { isMobile } = useViewport()

// 引用
const trafficChart = ref(null)
const protocolChart = ref(null)
let trafficChartInstance = null
let protocolChartInstance = null

// 状态
import { useTheme } from '@/composables/useTheme'
const { isDark } = useTheme()
const legendColor = computed(() => isDark.value ? '#e2e8f0' : '#334155')
watch(legendColor, () => {
  renderTrafficChart()
  renderProtocolChart()
}, { flush: 'post' })
const loading = ref(false)
const exporting = ref(false)
const presetTimeRange = ref('week')
const customRange = ref(null)
const chartType = ref('line')
const statsUpdatedAt = ref(null)
const statsRefreshInFlight = ref(false)
const STATS_REFRESH_INTERVAL = 30 * 1000
let statsRefreshTimer = null

// 数据
const stats = reactive({
  upload: 0,
  download: 0,
  total: 0,
  nodes: 0
})

const nodeUsage = ref([])
const protocolUsage = ref([])
const records = ref([])
const chartData = ref({ labels: [], upload: [], download: [] })
const customRangeWidth = computed(() => (isMobile.value ? '100%' : '320px'))

// 日期快捷选项
const statsRefreshHint = computed(() => {
  const baseHint = '约每 30 秒自动刷新'
  if (!statsUpdatedAt.value) return baseHint

  const updatedAt = statsUpdatedAt.value instanceof Date
    ? statsUpdatedAt.value
    : new Date(statsUpdatedAt.value)

  if (Number.isNaN(updatedAt.getTime())) {
    return baseHint
  }

  return `${updatedAt.toLocaleTimeString('zh-CN', { hour12: false })} 更新 · ${baseHint}`
})

const dateShortcuts = [
  {
    text: '最近一周',
    value: () => {
      const end = new Date()
      const start = new Date()
      start.setTime(start.getTime() - 3600 * 1000 * 24 * 7)
      return [start, end]
    }
  },
  {
    text: '最近一月',
    value: () => {
      const end = new Date()
      const start = new Date()
      start.setTime(start.getTime() - 3600 * 1000 * 24 * 30)
      return [start, end]
    }
  },
  {
    text: '最近三月',
    value: () => {
      const end = new Date()
      const start = new Date()
      start.setTime(start.getTime() - 3600 * 1000 * 24 * 90)
      return [start, end]
    }
  }
]

// 方法
const formatTraffic = formatTrafficBytes

function buildStatsQueryParams() {
  return buildPortalStatsParams(presetTimeRange.value, customRange.value)
}

function handleCustomRange(range) {
  if (range?.length === 2) {
    loadStats()
    return
  }

  loadStats()
}

function handlePresetRangeChange() {
  customRange.value = null
  loadStats()
}

async function loadStats(options = {}) {
  if (statsRefreshInFlight.value) return

  const { silent = false } = options
  if (!silent) {
    loading.value = true
  }

  try {
    statsRefreshInFlight.value = true

    const params = buildStatsQueryParams()

    const data = await statsStore.fetchStats(params)

    stats.upload = data?.summary?.upload || 0
    stats.download = data?.summary?.download || 0
    stats.total = data?.summary?.total || 0
    stats.nodes = data?.summary?.nodes || 0

    nodeUsage.value = Array.isArray(data?.node_usage) ? data.node_usage : []
    protocolUsage.value = Array.isArray(data?.protocol_usage) ? data.protocol_usage : []
    records.value = Array.isArray(data?.records) ? data.records : []
    chartData.value = data?.chart_data || { labels: [], upload: [], download: [] }
    statsUpdatedAt.value = new Date()

    loading.value = false
    await nextTick()
    renderTrafficChart()
    renderProtocolChart()
  } catch (error) {
    console.error('加载统计数据失败:', error)
    if (!silent) {
      ElMessage.error(extractErrorMessage(error) || '加载统计数据失败，请稍后重试')
    }
  } finally {
    statsRefreshInFlight.value = false
    if (!silent) {
      loading.value = false
    }
  }
}

function renderTrafficChart() {
  if (!trafficChart.value) return

  if (trafficChartInstance) {
    trafficChartInstance.dispose()
  }

  trafficChartInstance = echarts.init(trafficChart.value)
  const isLine = chartType.value === 'line'
  trafficChartInstance.setOption({
    tooltip: {
      trigger: 'axis',
      formatter: (params) => {
        if (!Array.isArray(params) || !params.length) return ''
        const lines = [params[0].axisValueLabel || '']
        params.forEach((p) => {
          lines.push(`${p.marker}${p.seriesName}: ${formatTraffic(p.value)}`)
        })
        return lines.join('<br/>')
      }
    },
    legend: { top: 0, textStyle: { color: legendColor.value } },
    grid: { left: 16, right: 16, top: 36, bottom: 16, containLabel: true },
    xAxis: {
      type: 'category',
      data: chartData.value.labels,
      boundaryGap: !isLine
    },
    yAxis: {
      type: 'value',
      axisLabel: {
        formatter: (value) => formatTraffic(value)
      }
    },
    series: [
      {
        name: '上传',
        type: chartType.value,
        data: chartData.value.upload,
        smooth: isLine,
        itemStyle: { color: '#67c23a' },
        areaStyle: isLine ? { color: 'rgba(103, 194, 58, 0.12)' } : undefined
      },
      {
        name: '下载',
        type: chartType.value,
        data: chartData.value.download,
        smooth: isLine,
        itemStyle: { color: '#409eff' },
        areaStyle: isLine ? { color: 'rgba(64, 158, 255, 0.12)' } : undefined
      }
    ]
  })
}

function renderProtocolChart() {
  if (!protocolChart.value || protocolUsage.value.length === 0) {
    if (protocolChartInstance) {
      protocolChartInstance.dispose()
      protocolChartInstance = null
    }
    return
  }

  if (protocolChartInstance) {
    protocolChartInstance.dispose()
  }

  protocolChartInstance = echarts.init(protocolChart.value)
  protocolChartInstance.setOption({
    color: ['#409eff', '#67c23a', '#e6a23c', '#f56c6c', '#909399'],
    tooltip: {
      trigger: 'item',
      formatter: (p) => `${p.name}: ${formatTraffic(p.value)} (${p.percent}%)`
    },
    legend: {
      textStyle: { color: legendColor.value },
      orient: 'vertical',
      right: 8,
      top: 'middle'
    },
    series: [
      {
        type: 'pie',
        radius: ['48%', '74%'],
        center: ['36%', '50%'],
        label: { show: false },
        data: protocolUsage.value.map((p) => ({
          name: p.protocol,
          value: p.traffic
        }))
      }
    ]
  })
}

async function exportData() {
  exporting.value = true
  try {
    await statsStore.exportStats(buildStatsQueryParams())
    ElMessage.success('数据导出成功')
  } catch (error) {
    ElMessage.error(extractErrorMessage(error) || '导出失败')
  } finally {
    exporting.value = false
  }
}

function startStatsAutoRefresh() {
  stopStatsAutoRefresh()
  statsRefreshTimer = window.setInterval(() => {
    if (document.visibilityState === 'hidden') return
    loadStats({ silent: true })
  }, STATS_REFRESH_INTERVAL)
}

function stopStatsAutoRefresh() {
  if (statsRefreshTimer !== null) {
    clearInterval(statsRefreshTimer)
    statsRefreshTimer = null
  }
}

function handleVisibilityChange() {
  if (document.visibilityState === 'visible') {
    loadStats({ silent: true })
  }
}

// 监听图表类型变化
watch(chartType, () => {
  renderTrafficChart()
})

onMounted(() => {
  loadStats()
  startStatsAutoRefresh()
  document.addEventListener('visibilitychange', handleVisibilityChange)
})

onBeforeUnmount(() => {
  stopStatsAutoRefresh()
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  if (trafficChartInstance) {
    trafficChartInstance.dispose()
    trafficChartInstance = null
  }
  if (protocolChartInstance) {
    protocolChartInstance.dispose()
    protocolChartInstance = null
  }
})
</script>

<style scoped>
.stats-page {
  padding: 0;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
  margin-bottom: 24px;
}

.page-title {
  font-size: 24px;
  font-weight: 600;
  color: var(--color-text-primary);
  margin: 0 0 8px 0;
}

.page-subtitle {
  font-size: 14px;
  color: #909399;
  margin: 0;
}

.page-hint {
  font-size: 12px;
  color: #909399;
  margin: 6px 0 0;
}

/* 时间选择器 */
.time-selector {
  display: flex;
  align-items: center;
  gap: 16px;
  margin-bottom: 20px;
  flex-wrap: wrap;
}

/* 统计概览 */
.stats-overview {
  margin-bottom: 20px;
}

.stat-card {
  display: flex;
  align-items: center;
  padding: 20px;
  background: var(--color-bg-card);
  border-radius: 8px;
  box-shadow: 0 2px 12px rgba(0, 0, 0, 0.04);
  margin-bottom: 20px;
}

.stat-icon {
  width: 48px;
  height: 48px;
  border-radius: 12px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 24px;
  margin-right: 16px;
}

.stat-icon.upload {
  background: rgba(103, 194, 58, 0.1);
  color: #67c23a;
}

.stat-icon.download {
  background: rgba(64, 158, 255, 0.1);
  color: #409eff;
}

.stat-icon.total {
  background: rgba(230, 162, 60, 0.1);
  color: #e6a23c;
}

.stat-icon.connections {
  background: rgba(144, 147, 153, 0.1);
  color: #909399;
}

.stat-label {
  font-size: 13px;
  color: #909399;
  margin-bottom: 4px;
}

.stat-value {
  font-size: 20px;
  font-weight: 600;
  color: var(--color-text-primary);
}

/* 图表卡片 */
.chart-card,
.usage-card,
.records-card {
  margin-bottom: 20px;
  border-radius: 8px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}

.chart-loading {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  height: 300px;
  color: #909399;
}

.loading-icon {
  font-size: 32px;
  animation: spin 1s linear infinite;
}

@keyframes spin {
  from { transform: rotate(0deg); }
  to { transform: rotate(360deg); }
}

.chart-container {
  height: 300px;
}

.chart-container canvas,
.protocol-chart canvas {
  max-width: 100%;
}

/* 使用统计 */
.empty-state {
  text-align: center;
  padding: 40px 0;
  color: #909399;
}

.usage-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.usage-item {
  display: flex;
  align-items: center;
  gap: 12px;
}

.usage-rank {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  background: var(--color-bg-page);
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 12px;
  font-weight: 600;
  color: #909399;
}

.usage-item:nth-child(1) .usage-rank {
  background: #ffd700;
  color: #fff;
}

.usage-item:nth-child(2) .usage-rank {
  background: #c0c0c0;
  color: #fff;
}

.usage-item:nth-child(3) .usage-rank {
  background: #cd7f32;
  color: #fff;
}

.usage-info {
  flex: 1;
}

.usage-name {
  font-size: 14px;
  color: var(--color-text-primary);
  margin-bottom: 4px;
}

.usage-value {
  font-size: 14px;
  font-weight: 500;
  color: var(--color-text-regular, #606266);
  min-width: 80px;
  text-align: right;
}

.protocol-chart {
  height: 250px;
}

.table-wrap {
  overflow-x: auto;
}

.table-wrap :deep(.el-table) {
  min-width: 580px;
}

.full-width-btn {
  width: 100%;
}

/* 响应式 */
@media (max-width: 768px) {
  .stats-page {
    padding: 12px;
  }

  .page-header {
    flex-direction: column;
    gap: 16px;
  }

  .time-selector {
    flex-direction: column;
    align-items: stretch;
  }

  .chart-container {
    height: 260px;
  }
}
</style>
