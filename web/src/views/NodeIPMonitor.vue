<template>
  <div class="node-ip-monitor-page">
    <AdminStickyChrome>
      <div class="page-header">
        <div class="page-heading">
          <h1 class="page-title">
            节点监控
          </h1>
          <p class="page-subtitle">
            实时查看节点入站连接、按日 / 按月来源 IP 流量排行、应用大类流量与域名请求。
          </p>
        </div>
        <div class="page-actions">
          <el-select
            v-model="selectedNodeId"
            placeholder="选择节点"
            filterable
            style="width: 240px"
            :loading="nodesLoading"
            @change="handleNodeChange"
          >
            <el-option
              v-for="item in nodes"
              :key="item.id"
              :label="`${item.name} (${item.status === 'online' ? '在线' : '离线'})`"
              :value="item.id"
            />
          </el-select>
          <el-button
            :loading="refreshing"
            :disabled="!selectedNodeId"
            @click="refreshAll"
          >
            刷新
          </el-button>
          <el-button
            v-if="status && !status.service_running"
            type="primary"
            :loading="installing"
            :disabled="!selectedNodeId"
            @click="handleInstall"
          >
            安装并启动采集
          </el-button>
          <el-button
            v-else-if="status && status.service_running"
            type="danger"
            plain
            :loading="uninstalling"
            :disabled="!selectedNodeId"
            @click="handleUninstall"
          >
            卸载采集服务
          </el-button>
        </div>
      </div>
    </AdminStickyChrome>

    <div class="admin-page-body">
      <el-alert
        v-if="errorMessage"
        type="error"
        show-icon
        :closable="false"
        class="ipmon-alert"
        :title="errorMessage"
      />

      <el-skeleton v-if="selectedNodeId && !status && statusLoading" :rows="4" animated />
      <div
        v-if="selectedNodeId && status"
        v-loading="statusLoading"
        class="status-grid"
      >
        <div class="status-card">
          <span class="status-card__label">采集服务</span>
          <strong :class="['status-card__value', status?.service_running ? 'is-success' : 'is-muted']">
            {{ status?.service_running ? '运行中 (ipmon)' : (status?.installed ? '已停止' : '未安装') }}
          </strong>
          <span class="status-card__sub">
            conntrack 字节计数：{{ status?.acct_enabled ? '已开启' : '未开启' }}
          </span>
        </div>

        <div class="status-card">
          <span class="status-card__label">当前采集健康</span>
          <strong :class="['status-card__value', healthClass(status?.health_status)]">
            {{ healthLabel(status?.health_status) }}
          </strong>
          <span class="status-card__sub">
            {{ status?.health_reason || '实时连接查询无需安装采集服务' }}
          </span>
        </div>

        <div class="status-card">
          <span class="status-card__label">今日数据覆盖</span>
          <strong :class="['status-card__value', qualityClass(status?.today_quality)]">
            {{ qualityLabel(status?.today_quality) }}
          </strong>
          <span class="status-card__sub">
            最近快照：{{ formatEpoch(status?.last_snapshot_at) }}
          </span>
        </div>

        <div class="status-card">
          <span class="status-card__label">{{ activeSummaryLabel }}</span>
          <strong class="status-card__value is-primary">
            {{ activeSummaryValue }}
          </strong>
          <span class="status-card__sub">
            {{ activeSummarySub }}
          </span>
        </div>
      </div>

      <el-card
        v-if="selectedNodeId"
        shadow="never"
        class="ipmon-card"
      >
        <p class="mobile-scroll-hint">左右滑动标签栏或点两侧箭头查看更多统计</p>
        <el-tabs
          v-model="activeTab"
          @tab-change="handleTabChange"
        >
          <el-tab-pane
            label="实时入站连接"
            name="live"
          >
            <div class="tab-toolbar">
              <el-input
                v-model="liveFilter"
                placeholder="筛选来源 IP / 端口 / 归属地 / 运营商"
                clearable
                style="max-width: 320px"
              />
              <el-button
                size="small"
                :loading="liveLoading"
                @click="loadLive"
              >
                刷新实时连接
              </el-button>
            </div>

            <el-table
              class="mobile-records mobile-sortable"
              v-loading="liveLoading"
              :data="filteredLiveRows"
              stripe
              empty-text="当前没有已建立的入站 TCP 连接"
              :cell-style="mobileCellStyle"
            >
              <el-table-column
                label="来源 IP"
                min-width="200"
              >
                <template #default="{ row }">
                  <el-button
                    link
                    type="primary"
                    class="ip-link"
                    @click="inspectSingleIP(row.ip)"
                  >
                    <code>{{ row.ip }}</code>
                  </el-button>
                </template>
              </el-table-column>
              <el-table-column
                prop="connections"
                label="连接数"
                width="100"
                sortable
              />
              <el-table-column
                prop="ports"
                label="命中端口"
                min-width="140"
              >
                <template #default="{ row }">
                  <code>{{ row.ports || '-' }}</code>
                </template>
              </el-table-column>
              <el-table-column
                prop="location"
                label="归属地"
                min-width="180"
              >
                <template #default="{ row }">
                  {{ row.location || '-' }}
                </template>
              </el-table-column>
              <el-table-column
                prop="isp"
                label="运营商"
                min-width="180"
              >
                <template #default="{ row }">
                  {{ row.isp || '-' }}
                </template>
              </el-table-column>
              <el-table-column
                label="操作"
                width="96"
                :fixed="isMobile ? false : 'right'"
              >
                <template #default="{ row }">
                  <el-button
                    link
                    type="primary"
                    size="small"
                    @click="inspectIPApps(row.ip)"
                  >
                    查应用
                  </el-button>
                </template>
              </el-table-column>
            </el-table>
          </el-tab-pane>

          <el-tab-pane
            label="按日流量排行"
            name="day"
          >
            <div class="tab-toolbar">
              <div class="tab-toolbar__group">
                <el-select
                  v-model="selectedDay"
                  filterable
                  allow-create
                  placeholder="选择或输入日期 (YYYY-MM-DD)"
                  style="width: 210px"
                  @change="loadDay"
                >
                  <el-option
                    v-for="day in dayOptions"
                    :key="day"
                    :label="day"
                    :value="day"
                  />
                </el-select>
                <el-button
                  size="small"
                  :loading="dayLoading"
                  @click="loadDay"
                >
                  查询
                </el-button>
              </div>
              <span
                v-if="dayReport?.quality_label"
                class="quality-note"
              >
                {{ dayReport.quality_label }}
              </span>
            </div>

            <el-table
              class="mobile-records"
              v-loading="dayLoading"
              :data="dayReport?.rows || []"
              stripe
              empty-text="该日期暂无记录（需先安装并运行采集服务，历史流量无法补录）"
              :cell-style="mobileCellStyle"
            >
              <el-table-column
                prop="rank"
                label="#"
                width="60"
              />
              <el-table-column
                label="来源 IP"
                min-width="190"
              >
                <template #default="{ row }">
                  <el-button
                    link
                    type="primary"
                    class="ip-link"
                    @click="inspectSingleIP(row.ip)"
                  >
                    <code>{{ row.ip }}</code>
                  </el-button>
                </template>
              </el-table-column>
              <el-table-column
                label="入站"
                width="120"
              >
                <template #default="{ row }">
                  {{ formatBytes(row.inbound) }}
                </template>
              </el-table-column>
              <el-table-column
                label="出站"
                width="120"
              >
                <template #default="{ row }">
                  {{ formatBytes(row.outbound) }}
                </template>
              </el-table-column>
              <el-table-column
                label="合计"
                width="120"
              >
                <template #default="{ row }">
                  <strong>{{ formatBytes(row.total) }}</strong>
                </template>
              </el-table-column>
              <el-table-column
                label="占比"
                width="140"
              >
                <template #default="{ row }">
                  <div class="share-cell">
                    <el-progress
                      :percentage="Math.min(100, Number(row.share_pct) || 0)"
                      :show-text="false"
                      :stroke-width="6"
                    />
                    <span>{{ (Number(row.share_pct) || 0).toFixed(1) }}%</span>
                  </div>
                </template>
              </el-table-column>
              <el-table-column
                label="归属地"
                min-width="160"
              >
                <template #default="{ row }">
                  {{ row.location || '-' }}
                </template>
              </el-table-column>
              <el-table-column
                prop="last_seen"
                label="最后活动"
                min-width="165"
              />
              <el-table-column
                label="操作"
                width="96"
                :fixed="isMobile ? false : 'right'"
              >
                <template #default="{ row }">
                  <el-button
                    link
                    type="primary"
                    size="small"
                    @click="inspectIPApps(row.ip)"
                  >
                    查应用
                  </el-button>
                </template>
              </el-table-column>
            </el-table>
          </el-tab-pane>

          <el-tab-pane
            label="按月流量排行"
            name="month"
          >
            <div class="tab-toolbar">
              <div class="tab-toolbar__group">
                <el-select
                  v-model="selectedMonth"
                  filterable
                  allow-create
                  placeholder="选择或输入月份 (YYYY-MM)"
                  style="width: 190px"
                  @change="loadMonth"
                >
                  <el-option
                    v-for="month in monthOptions"
                    :key="month"
                    :label="month"
                    :value="month"
                  />
                </el-select>
                <el-button
                  size="small"
                  :loading="monthLoading"
                  @click="loadMonth"
                >
                  查询
                </el-button>
              </div>
              <span
                v-if="monthReport?.quality_label"
                class="quality-note"
              >
                {{ monthReport.quality_label }}
              </span>
            </div>

            <el-table
              class="mobile-records"
              v-loading="monthLoading"
              :data="monthReport?.rows || []"
              stripe
              empty-text="该月份暂无流量记录"
              :cell-style="mobileCellStyle"
            >
              <el-table-column
                prop="rank"
                label="#"
                width="60"
              />
              <el-table-column
                label="来源 IP"
                min-width="190"
              >
                <template #default="{ row }">
                  <el-button
                    link
                    type="primary"
                    class="ip-link"
                    @click="inspectSingleIP(row.ip)"
                  >
                    <code>{{ row.ip }}</code>
                  </el-button>
                </template>
              </el-table-column>
              <el-table-column
                label="入站"
                width="120"
              >
                <template #default="{ row }">
                  {{ formatBytes(row.inbound) }}
                </template>
              </el-table-column>
              <el-table-column
                label="出站"
                width="120"
              >
                <template #default="{ row }">
                  {{ formatBytes(row.outbound) }}
                </template>
              </el-table-column>
              <el-table-column
                label="合计"
                width="120"
              >
                <template #default="{ row }">
                  <strong>{{ formatBytes(row.total) }}</strong>
                </template>
              </el-table-column>
              <el-table-column
                label="占比"
                width="140"
              >
                <template #default="{ row }">
                  <div class="share-cell">
                    <el-progress
                      :percentage="Math.min(100, Number(row.share_pct) || 0)"
                      :show-text="false"
                      :stroke-width="6"
                    />
                    <span>{{ (Number(row.share_pct) || 0).toFixed(1) }}%</span>
                  </div>
                </template>
              </el-table-column>
              <el-table-column
                label="归属地"
                min-width="160"
              >
                <template #default="{ row }">
                  {{ row.location || '-' }}
                </template>
              </el-table-column>
              <el-table-column
                prop="last_seen"
                label="最后活动"
                min-width="165"
              />
              <el-table-column
                label="操作"
                width="96"
                :fixed="isMobile ? false : 'right'"
              >
                <template #default="{ row }">
                  <el-button
                    link
                    type="primary"
                    size="small"
                    @click="inspectIPApps(row.ip)"
                  >
                    查应用
                  </el-button>
                </template>
              </el-table-column>
            </el-table>
          </el-tab-pane>

          <el-tab-pane
            label="单 IP 历史明细"
            name="ip"
          >
            <div class="tab-toolbar">
              <div class="tab-toolbar__group">
                <el-input
                  v-model="queryIP"
                  placeholder="输入来源 IPv4 或 IPv6 地址"
                  clearable
                  style="width: min(280px, 100%)"
                  @keyup.enter="loadIPHistory"
                />
                <el-button
                  type="primary"
                  size="small"
                  :loading="ipLoading"
                  @click="loadIPHistory"
                >
                  查询明细
                </el-button>
                <el-button
                  v-if="queryIP.trim()"
                  size="small"
                  plain
                  @click="inspectIPApps(queryIP.trim())"
                >
                  查看该 IP 访问的应用
                </el-button>
              </div>
              <span
                v-if="ipReport"
                class="quality-note"
              >
                归属地：{{ ipReport.location || '-' }} · 运营商：{{ ipReport.isp || '-' }} · 累计：{{ formatBytes(ipReport.total_bytes) }}
              </span>
            </div>

            <el-table
              class="mobile-records"
              v-loading="ipLoading"
              :data="ipReport?.rows || []"
              stripe
              empty-text="请输入 IP 查询，或从实时连接 / 排行表点击任意 IP"
              :cell-style="mobileCellStyle"
            >
              <el-table-column
                prop="date"
                label="日期"
                width="160"
              />
              <el-table-column
                label="入站"
                min-width="140"
              >
                <template #default="{ row }">
                  {{ formatBytes(row.inbound) }}
                </template>
              </el-table-column>
              <el-table-column
                label="出站"
                min-width="140"
              >
                <template #default="{ row }">
                  {{ formatBytes(row.outbound) }}
                </template>
              </el-table-column>
              <el-table-column
                label="合计"
                min-width="140"
              >
                <template #default="{ row }">
                  <strong>{{ formatBytes(row.total) }}</strong>
                </template>
              </el-table-column>
            </el-table>
          </el-tab-pane>

          <el-tab-pane
            label="应用与域名请求"
            name="apps"
          >
            <div class="tab-toolbar">
              <div class="tab-toolbar__group">
                <el-select
                  v-model="appsWindow"
                  style="width: 150px"
                  @change="loadApps"
                >
                  <el-option
                    label="最近 15 分钟"
                    :value="15"
                  />
                  <el-option
                    label="最近 1 小时"
                    :value="60"
                  />
                  <el-option
                    label="最近 24 小时"
                    :value="1440"
                  />
                  <el-option
                    label="全部已扫描日志"
                    :value="0"
                  />
                </el-select>
                <el-select
                  v-model="appsFilterUserID"
                  placeholder="按用户筛选"
                  clearable
                  filterable
                  style="width: 170px"
                  @change="loadApps"
                >
                  <el-option
                    v-for="u in appsUserOptions"
                    :key="u.user_id"
                    :label="`${u.username || `用户#${u.user_id}`} (${u.requests})`"
                    :value="u.user_id"
                  />
                </el-select>
                <el-input
                  v-model="appsFilterIP"
                  placeholder="可选：按来源 IP 筛选"
                  clearable
                  style="width: 190px"
                  @keyup.enter="loadApps"
                  @clear="loadApps"
                />
                <el-input
                  v-model="appsSearch"
                  placeholder="搜索域名 / 应用"
                  clearable
                  style="width: 180px"
                />
                <el-button
                  type="primary"
                  size="small"
                  :loading="appsLoading"
                  @click="loadApps"
                >
                  查询应用
                </el-button>
                <el-button
                  v-if="selectedApp"
                  size="small"
                  plain
                  @click="selectedApp = ''"
                >
                  清除应用筛选：{{ selectedApp }}
                </el-button>
              </div>
              <span
                v-if="appsReport"
                class="quality-note"
              >
                基于节点 Xray 访问日志统计请求分布（共 {{ appsReport.total_requests }} 次请求 · {{ appsReport.unique_domains }} 个域名 · {{ appsReport.unique_ips }} 个来源 IP）
              </span>
            </div>

            <div
              v-loading="appsLoading"
              class="apps-pane"
            >
              <div
                v-if="appsReport?.category_traffic?.length"
                class="cat-traffic-box"
              >
                <div class="cat-traffic-box__header">
                  <strong>软件与网盘实时流量（Xray 精确字节统计，按下载量排序）</strong>
                  <span
                    v-if="!appsReport.category_stats_sync"
                    class="quality-note"
                  >
                    提示：请先在「节点运维」对该节点点一次「同步配置」，即可按 YouTube / TikTok / Netflix / 各大网盘 / Steam / GitHub / AI 等精确统计 MB/GB。
                  </span>
                  <span
                    v-else-if="appsFilterIP.trim() || appsFilterUserID"
                    class="quality-note"
                  >
                    全节点汇总（Xray 出口字节不按来源 IP 拆分；下方软件与域名明细已按当前 IP/用户过滤）
                  </span>
                  <span
                    v-else
                    class="quality-note"
                  >
                    自 Xray 本次启动以来的累计精确字节数（仅展示已产生流量的软件）
                  </span>
                </div>
                <div class="cat-traffic-grid">
                  <div
                    v-for="cat in appsReport.category_traffic"
                    :key="cat.tag"
                    class="cat-traffic-card"
                  >
                    <div class="cat-traffic-card__top">
                      <strong>{{ cat.label }}</strong>
                      <span class="app-stat-card__pct">{{ (Number(cat.share_pct) || 0).toFixed(1) }}%</span>
                    </div>
                    <div class="cat-traffic-card__bytes">
                      <span>下载 <strong>{{ formatBytes(cat.download) }}</strong></span>
                      <span>上传 {{ formatBytes(cat.upload) }}</span>
                    </div>
                    <el-progress
                      :percentage="Math.min(100, Number(cat.share_pct) || 0)"
                      :show-text="false"
                      :stroke-width="6"
                    />
                  </div>
                </div>
              </div>

              <div
                v-if="appsReport?.apps?.length"
                class="apps-grid"
              >
                <div
                  v-for="item in appsReport.apps.slice(0, 12)"
                  :key="item.app"
                  :class="['app-stat-card', { 'is-active': selectedApp === item.app }]"
                  @click="toggleSelectedApp(item.app)"
                >
                  <div class="app-stat-card__top">
                    <div class="app-stat-card__name">
                      <strong>{{ item.app }}</strong>
                      <el-tag
                        size="small"
                        effect="plain"
                      >
                        {{ item.category }}
                      </el-tag>
                    </div>
                    <span class="app-stat-card__pct">{{ (Number(item.share_pct) || 0).toFixed(1) }}%</span>
                  </div>
                  <el-progress
                    :percentage="Math.min(100, Number(item.share_pct) || 0)"
                    :show-text="false"
                    :stroke-width="6"
                  />
                  <div class="app-stat-card__meta">
                    <span>{{ item.requests }} 次请求 · {{ item.unique_ips }} IP</span>
                    <span
                      v-if="item.usernames?.length"
                      class="app-stat-card__users"
                      :title="item.usernames.join(', ')"
                    >
                      · {{ item.usernames.slice(0, 2).join(', ') }}<template v-if="item.usernames.length > 2"> +{{ item.usernames.length - 2 }}</template>
                    </span>
                  </div>
                  <div
                    v-if="item.top_domains?.length"
                    class="app-stat-card__domains"
                    :title="item.top_domains.join(', ')"
                  >
                    {{ item.top_domains.join(' · ') }}
                  </div>
                </div>
              </div>

              <el-table
                class="mobile-records mobile-sortable"
                :data="filteredAppDomains"
                stripe
                empty-text="该筛选条件下暂无代理请求日志"
                :cell-style="mobileCellStyle"
              >
                <el-table-column
                  prop="rank"
                  label="#"
                  width="60"
                />
                <el-table-column
                  prop="domain"
                  label="目标域名 / 主机"
                  min-width="220"
                >
                  <template #default="{ row }">
                    <code>{{ row.domain }}</code>
                  </template>
                </el-table-column>
                <el-table-column
                  label="识别应用"
                  width="160"
                >
                  <template #default="{ row }">
                    <el-tag
                      size="small"
                      :type="row.category === 'AI' ? 'success' : (row.category === '流媒体' ? 'warning' : 'info')"
                      effect="plain"
                    >
                      {{ row.app }}
                    </el-tag>
                  </template>
                </el-table-column>
                <el-table-column
                  prop="requests"
                  label="请求次数"
                  width="110"
                  sortable
                />
                <el-table-column
                  label="占比"
                  width="140"
                >
                  <template #default="{ row }">
                    <div class="share-cell">
                      <el-progress
                        :percentage="Math.min(100, Number(row.share_pct) || 0)"
                        :show-text="false"
                        :stroke-width="6"
                      />
                      <span>{{ (Number(row.share_pct) || 0).toFixed(1) }}%</span>
                    </div>
                  </template>
                </el-table-column>
                <el-table-column
                  prop="unique_ips"
                  label="来源 IP 数"
                  width="100"
                />
                <el-table-column
                  label="活跃用户"
                  min-width="140"
                >
                  <template #default="{ row }">
                    <span
                      v-if="row.usernames?.length"
                      :title="row.usernames.join(', ')"
                    >
                      {{ row.usernames.slice(0, 2).join(', ') }}<template v-if="row.usernames.length > 2"> +{{ row.usernames.length - 2 }}</template>
                    </span>
                    <span v-else>-</span>
                  </template>
                </el-table-column>
                <el-table-column
                  prop="last_seen"
                  label="最近请求"
                  min-width="165"
                />
              </el-table>
            </div>
          </el-tab-pane>
        </el-tabs>
      </el-card>

      <el-collapse
        v-if="actionLogs"
        v-model="logPanels"
        class="ipmon-log-collapse"
      >
        <el-collapse-item
          name="log"
          title="安装 / 卸载执行日志"
        >
          <pre class="ipmon-log-pre">{{ actionLogs }}</pre>
        </el-collapse-item>
      </el-collapse>
    </div>
  </div>
</template>

<script setup>
import { useViewport } from '@/composables/useViewport'
import { mobileCellStyle } from '@/utils/mobileTable'
import { computed, onMounted, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import AdminStickyChrome from '@/components/AdminStickyChrome.vue'
import { nodesApi } from '@/api'
import { extractErrorMessage } from '@/utils/entitlement'

const { isMobile } = useViewport()

const todayStr = () => {
  const now = new Date()
  const y = now.getFullYear()
  const m = String(now.getMonth() + 1).padStart(2, '0')
  const d = String(now.getDate()).padStart(2, '0')
  return `${y}-${m}-${d}`
}
const currentMonthStr = () => todayStr().slice(0, 7)

const nodes = ref([])
const nodesLoading = ref(false)
const selectedNodeId = ref(null)
const activeTab = ref('live')
const refreshing = ref(false)
const statusLoading = ref(false)
const liveLoading = ref(false)
const dayLoading = ref(false)
const monthLoading = ref(false)
const ipLoading = ref(false)
const appsLoading = ref(false)
const installing = ref(false)
const uninstalling = ref(false)

const errorMessage = ref('')
const status = ref(null)
const liveReport = ref(null)
const dayReport = ref(null)
const monthReport = ref(null)
const ipReport = ref(null)
const appsReport = ref(null)
const actionLogs = ref('')
const logPanels = ref([])

const liveFilter = ref('')
const selectedDay = ref(todayStr())
const selectedMonth = ref(currentMonthStr())
const queryIP = ref('')
const appsWindow = ref(60)
const appsFilterIP = ref('')
const appsFilterUserID = ref(null)
const appsSearch = ref('')
const selectedApp = ref('')
const knownAppsUsers = ref([])

const appsUserOptions = computed(() => {
  if (appsReport.value?.users?.length && !appsFilterUserID.value) {
    return appsReport.value.users
  }
  return knownAppsUsers.value.length ? knownAppsUsers.value : (appsReport.value?.users || [])
})

const filteredAppDomains = computed(() => {
  let rows = appsReport.value?.domains || []
  if (selectedApp.value) {
    rows = rows.filter(r => r.app === selectedApp.value)
  }
  const q = appsSearch.value.trim().toLowerCase()
  if (q) {
    rows = rows.filter(r =>
      String(r.domain || '').toLowerCase().includes(q) ||
      String(r.app || '').toLowerCase().includes(q) ||
      (r.usernames || []).some(u => String(u).toLowerCase().includes(q))
    )
  }
  return rows
})

const toggleSelectedApp = (appName) => {
  selectedApp.value = selectedApp.value === appName ? '' : appName
}

const dayOptions = computed(() => {
  const list = status.value?.available_days || []
  const today = todayStr()
  return list.includes(today) ? list : [today, ...list]
})

const monthOptions = computed(() => {
  const list = status.value?.available_months || []
  const current = currentMonthStr()
  return list.includes(current) ? list : [current, ...list]
})

const filteredLiveRows = computed(() => {
  const rows = liveReport.value?.rows || []
  const q = liveFilter.value.trim().toLowerCase()
  if (!q) return rows
  return rows.filter(r =>
    String(r.ip || '').toLowerCase().includes(q) ||
    String(r.ports || '').toLowerCase().includes(q) ||
    String(r.location || '').toLowerCase().includes(q) ||
    String(r.isp || '').toLowerCase().includes(q)
  )
})

const activeSummaryLabel = computed(() => {
  if (activeTab.value === 'live') return '当前实时入站'
  if (activeTab.value === 'day') return `${selectedDay.value} 流量`
  if (activeTab.value === 'month') return `${selectedMonth.value} 流量`
  if (activeTab.value === 'apps') return '应用请求统计'
  return '单 IP 累计流量'
})

const activeSummaryValue = computed(() => {
  if (activeTab.value === 'live') {
    return `${liveReport.value?.total_ips ?? 0} IP / ${liveReport.value?.total_connections ?? 0} 连接`
  }
  if (activeTab.value === 'day') return formatBytes(dayReport.value?.total_bytes || 0)
  if (activeTab.value === 'month') return formatBytes(monthReport.value?.total_bytes || 0)
  if (activeTab.value === 'apps') return `${appsReport.value?.total_requests ?? 0} 次请求`
  return formatBytes(ipReport.value?.total_bytes || 0)
})

const activeSummarySub = computed(() => {
  if (activeTab.value === 'live') return '基于 ss 统计已建立的入站 TCP'
  if (activeTab.value === 'day') {
    const r = dayReport.value
    return r ? `IP 数 ${r.total_ips} · 入 ${formatBytes(r.total_in)} / 出 ${formatBytes(r.total_out)}` : '选择日期查询'
  }
  if (activeTab.value === 'month') {
    const r = monthReport.value
    return r ? `有效天数 ${r.days_with_data} · IP 数 ${r.total_ips}` : '选择月份查询'
  }
  if (activeTab.value === 'apps') {
    const topApp = appsReport.value?.apps?.[0]
    return topApp ? `最活跃：${topApp.app} (${Number(topApp.share_pct).toFixed(1)}%)` : '基于 Xray 访问日志识别'
  }
  return ipReport.value ? `共 ${ipReport.value.rows?.length || 0} 天有记录` : '点击任意 IP 查看趋势'
})

const formatBytes = (bytes) => {
  const value = Number(bytes) || 0
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']
  let idx = 0
  let num = value
  while (num >= 1024 && idx < units.length - 1) {
    num /= 1024
    idx++
  }
  return idx === 0 ? `${Math.round(num)} ${units[idx]}` : `${num.toFixed(2)} ${units[idx]}`
}

const formatEpoch = (epoch) => {
  const n = Number(epoch) || 0
  if (n <= 0) return '暂无'
  return new Date(n * 1000).toLocaleString('zh-CN')
}

const healthLabel = (s) => ({ normal: '正常', failed: '异常', unknown: '未启用' }[s] || '未知')
const healthClass = (s) => ({ normal: 'is-success', failed: 'is-danger', unknown: 'is-muted' }[s] || 'is-muted')
const qualityLabel = (s) => ({ normal: '无已知缺口', partial: '部分不完整', unknown: '暂无记录' }[s] || '未知')
const qualityClass = (s) => ({ normal: 'is-success', partial: 'is-warning', unknown: 'is-muted' }[s] || 'is-muted')

const loadNodes = async () => {
  nodesLoading.value = true
  try {
    const res = await nodesApi.list({ limit: 200 })
    const list = Array.isArray(res) ? res : (res?.nodes || res?.data || [])
    nodes.value = list
    if (list.length > 0) {
      const preferred = list.find(n => n.status === 'online') || list[0]
      selectedNodeId.value = preferred.id
      await refreshAll()
    }
  } catch (error) {
    errorMessage.value = extractErrorMessage(error) || '加载节点列表失败'
  } finally {
    nodesLoading.value = false
  }
}

const loadStatus = async () => {
  const nodeId = selectedNodeId.value
  if (!nodeId) return
  statusLoading.value = true
  try {
    const res = await nodesApi.getIPMonitorStatus(nodeId)
    if (selectedNodeId.value !== nodeId) return
    status.value = res?.status || null
    const availDays = status.value?.available_days || []
    if (availDays.length && !availDays.includes(selectedDay.value)) {
      selectedDay.value = availDays[0]
    }
    const availMonths = status.value?.available_months || []
    if (availMonths.length && !availMonths.includes(selectedMonth.value)) {
      selectedMonth.value = availMonths[0]
    }
    errorMessage.value = ''
  } catch (error) {
    if (selectedNodeId.value !== nodeId) return
    status.value = null
    errorMessage.value = extractErrorMessage(error) || '查询节点采集状态失败'
  } finally {
    if (selectedNodeId.value === nodeId) statusLoading.value = false
  }
}

const loadLive = async () => {
  const nodeId = selectedNodeId.value
  if (!nodeId) return
  liveLoading.value = true
  try {
    const res = await nodesApi.getIPMonitorLive(nodeId, { limit: 100 })
    if (selectedNodeId.value !== nodeId) return
    liveReport.value = res?.report || null
    errorMessage.value = ''
  } catch (error) {
    if (selectedNodeId.value !== nodeId) return
    liveReport.value = null
    errorMessage.value = extractErrorMessage(error) || '查询实时入站连接失败'
  } finally {
    if (selectedNodeId.value === nodeId) liveLoading.value = false
  }
}

const loadDay = async () => {
  const nodeId = selectedNodeId.value
  if (!nodeId) return
  dayLoading.value = true
  try {
    const res = await nodesApi.getIPMonitorDay(nodeId, { date: selectedDay.value, limit: 100 })
    if (selectedNodeId.value !== nodeId) return
    dayReport.value = res?.report || null
    errorMessage.value = ''
  } catch (error) {
    if (selectedNodeId.value !== nodeId) return
    dayReport.value = null
    errorMessage.value = extractErrorMessage(error) || '查询按日流量失败'
  } finally {
    if (selectedNodeId.value === nodeId) dayLoading.value = false
  }
}

const loadMonth = async () => {
  const nodeId = selectedNodeId.value
  if (!nodeId) return
  monthLoading.value = true
  try {
    const res = await nodesApi.getIPMonitorMonth(nodeId, { month: selectedMonth.value, limit: 100 })
    if (selectedNodeId.value !== nodeId) return
    monthReport.value = res?.report || null
    errorMessage.value = ''
  } catch (error) {
    if (selectedNodeId.value !== nodeId) return
    monthReport.value = null
    errorMessage.value = extractErrorMessage(error) || '查询按月流量失败'
  } finally {
    if (selectedNodeId.value === nodeId) monthLoading.value = false
  }
}

const loadIPHistory = async () => {
  const nodeId = selectedNodeId.value
  if (!nodeId) return
  const target = queryIP.value.trim()
  if (!target) {
    ElMessage.warning('请先输入要查询的 IP 地址')
    return
  }
  ipLoading.value = true
  try {
    const res = await nodesApi.getIPMonitorIPHistory(nodeId, { ip: target })
    if (selectedNodeId.value !== nodeId) return
    ipReport.value = res?.report || null
    errorMessage.value = ''
  } catch (error) {
    if (selectedNodeId.value !== nodeId) return
    ipReport.value = null
    ElMessage.error(extractErrorMessage(error) || '查询单 IP 流量明细失败')
  } finally {
    if (selectedNodeId.value === nodeId) ipLoading.value = false
  }
}

const loadApps = async () => {
  const nodeId = selectedNodeId.value
  if (!nodeId) return
  appsLoading.value = true
  try {
    const res = await nodesApi.getIPMonitorApps(nodeId, {
      window: appsWindow.value,
      ip: appsFilterIP.value.trim() || undefined,
      user_id: appsFilterUserID.value || undefined,
      limit: 150
    })
    if (selectedNodeId.value !== nodeId) return
    appsReport.value = res?.report || null
    if (!appsFilterUserID.value && res?.report?.users?.length) {
      knownAppsUsers.value = res.report.users
    }
    errorMessage.value = ''
  } catch (error) {
    if (selectedNodeId.value !== nodeId) return
    appsReport.value = null
    ElMessage.error(extractErrorMessage(error) || '查询应用与域名请求失败')
  } finally {
    if (selectedNodeId.value === nodeId) appsLoading.value = false
  }
}

const inspectSingleIP = async (ipAddr) => {
  queryIP.value = ipAddr
  activeTab.value = 'ip'
  await loadIPHistory()
}

const inspectIPApps = async (ipAddr) => {
  appsFilterIP.value = ipAddr
  appsFilterUserID.value = null
  selectedApp.value = ''
  if (appsWindow.value > 0 && appsWindow.value < 1440) {
    appsWindow.value = 1440
  }
  activeTab.value = 'apps'
  await loadApps()
}

const loadActiveTab = async () => {
  if (activeTab.value === 'live') await loadLive()
  else if (activeTab.value === 'day') await loadDay()
  else if (activeTab.value === 'month') await loadMonth()
  else if (activeTab.value === 'apps') await loadApps()
  else if (activeTab.value === 'ip' && queryIP.value.trim()) await loadIPHistory()
}

const refreshAll = async () => {
  if (!selectedNodeId.value) return
  refreshing.value = true
  try {
    await Promise.all([loadStatus(), loadActiveTab()])
  } finally {
    refreshing.value = false
  }
}

const handleNodeChange = async () => {
  status.value = null
  liveReport.value = null
  dayReport.value = null
  monthReport.value = null
  ipReport.value = null
  appsReport.value = null
  knownAppsUsers.value = []
  appsFilterUserID.value = null
  selectedApp.value = ''
  actionLogs.value = ''
  await refreshAll()
}

const handleTabChange = async () => {
  await loadActiveTab()
}

const handleInstall = async () => {
  if (!selectedNodeId.value || installing.value) return
  installing.value = true
  try {
    const res = await nodesApi.installIPMonitor(selectedNodeId.value)
    status.value = res?.status || status.value
    actionLogs.value = res?.logs || ''
    logPanels.value = actionLogs.value ? ['log'] : []
    ElMessage.success(res?.message || '节点 IP 流量采集服务已安装并启动')
  } catch (error) {
    actionLogs.value = error?.response?.data?.logs || ''
    logPanels.value = actionLogs.value ? ['log'] : []
    ElMessage.error(extractErrorMessage(error) || '安装采集服务失败')
  } finally {
    installing.value = false
  }
}

const handleUninstall = async () => {
  if (!selectedNodeId.value || uninstalling.value) return
  try {
    await ElMessageBox.confirm('确认卸载该节点的 ipmon 采集服务？历史流量数据会保留在节点 /var/lib/ipmon。', '卸载采集服务', {
      type: 'warning',
      confirmButtonText: '确认卸载',
      cancelButtonText: '取消'
    })
  } catch {
    return
  }
  uninstalling.value = true
  try {
    const res = await nodesApi.uninstallIPMonitor(selectedNodeId.value)
    status.value = res?.status || status.value
    actionLogs.value = res?.logs || ''
    ElMessage.success(res?.message || '采集服务已卸载')
  } catch (error) {
    actionLogs.value = error?.response?.data?.logs || ''
    ElMessage.error(extractErrorMessage(error) || '卸载采集服务失败')
  } finally {
    uninstalling.value = false
  }
}

onMounted(() => {
  loadNodes()
})
</script>

<style scoped>
.node-ip-monitor-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 14px;
}

.page-title {
  margin: 0;
  font-size: 24px;
  font-weight: 700;
  color: var(--el-text-color-primary);
}

.page-subtitle {
  margin: 6px 0 0;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}

.page-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}

.ipmon-alert {
  margin-bottom: 12px;
}

.status-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 14px;
  margin-bottom: 16px;
}

.status-card {
  padding: 16px 18px;
  border-radius: 16px;
  border: 1px solid var(--el-border-color-lighter);
  background: var(--el-bg-color);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.status-card__label {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.status-card__value {
  font-size: 20px;
  font-weight: 700;
  color: var(--el-text-color-primary);
}

.status-card__value.is-success {
  color: var(--el-color-success);
}

.status-card__value.is-warning {
  color: var(--el-color-warning);
}

.status-card__value.is-danger {
  color: var(--el-color-danger);
}

.status-card__value.is-primary {
  color: var(--el-color-primary);
}

.status-card__value.is-muted {
  color: var(--el-text-color-secondary);
}

.status-card__sub {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  line-height: 1.4;
}

.ipmon-card {
  border-radius: 16px;
}

.tab-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  margin-bottom: 14px;
}

.tab-toolbar__group {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}

.quality-note {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.ip-link {
  padding: 0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}

.share-cell {
  display: flex;
  align-items: center;
  gap: 8px;
}

.share-cell :deep(.el-progress) {
  flex: 1;
}

.share-cell span {
  font-size: 12px;
  min-width: 42px;
  text-align: right;
  color: var(--el-text-color-secondary);
}

.ipmon-log-collapse {
  margin-top: 16px;
}

.ipmon-log-pre {
  margin: 0;
  padding: 12px;
  max-height: 320px;
  overflow: auto;
  border-radius: 10px;
  background: var(--el-fill-color-darker);
  color: var(--el-text-color-primary);
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  white-space: pre-wrap;
  word-break: break-all;
}

.apps-pane {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.cat-traffic-box {
  padding: 14px 16px;
  border-radius: 14px;
  border: 1px solid var(--el-border-color-lighter);
  background: var(--el-bg-color);
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.cat-traffic-box__header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 13px;
  color: var(--el-text-color-primary);
}

.cat-traffic-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(220px, 1fr));
  gap: 10px;
}

.cat-traffic-card {
  padding: 10px 12px;
  border-radius: 10px;
  border: 1px solid var(--el-border-color-lighter);
  background: var(--el-fill-color-light);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.cat-traffic-card__top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--el-text-color-primary);
}

.cat-traffic-card__bytes {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.cat-traffic-card__bytes strong {
  color: var(--el-color-primary);
}

.apps-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(230px, 1fr));
  gap: 12px;
}

.app-stat-card {
  padding: 12px 14px;
  border-radius: 12px;
  border: 1px solid var(--el-border-color-lighter);
  background: var(--el-fill-color-light);
  display: flex;
  flex-direction: column;
  gap: 8px;
  cursor: pointer;
  transition: border-color 0.15s ease, box-shadow 0.15s ease;
}

.app-stat-card:hover {
  border-color: var(--el-color-primary-light-5);
}

.app-stat-card.is-active {
  border-color: var(--el-color-primary);
  box-shadow: 0 0 0 2px var(--el-color-primary-light-8);
}

.app-stat-card__users {
  color: var(--el-text-color-regular);
}

.app-stat-card__top {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 8px;
}

.app-stat-card__name {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  font-size: 13px;
  color: var(--el-text-color-primary);
}

.app-stat-card__pct {
  font-size: 13px;
  font-weight: 700;
  color: var(--el-color-primary);
  white-space: nowrap;
}

.app-stat-card__meta {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.app-stat-card__domains {
  font-size: 11px;
  color: var(--el-text-color-secondary);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
}

@media (max-width: 1024px) {
  .status-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}

@media (max-width: 640px) {
  .status-grid {
    grid-template-columns: 1fr;
  }
}

@media (max-width: 768px) {
  .tab-toolbar__group, .quality-note {
    min-width: 0;
    max-width: 100%;
    overflow-wrap: anywhere;
  }
  .tab-toolbar__group .el-button { margin-left: 0; }
  .tab-toolbar .el-button { min-height: 40px; }
  .ip-link, .ip-link code {
    max-width: 100%;
    white-space: normal;
    overflow-wrap: anywhere;
    text-align: left;
  }
  .ip-link :deep(span) { min-width: 0; }
}
</style>
