<template>
  <div class="admin-nodes-page">
    <AdminStickyChrome>
    <div class="page-header">
      <div class="page-heading">
        <h1 class="page-title">节点管理</h1>
        <p class="page-subtitle">
          统一查看节点接入、TLS 配置、负载表现和安装状态
        </p>
      </div>
      <div class="page-actions">
        <el-button @click="fetchNodes">
          <el-icon class="el-icon--left">
            <Refresh />
          </el-icon>
          刷新
        </el-button>
        <el-button v-if="canManageNodes" type="primary" @click="showCreateDialog">
          <el-icon class="el-icon--left">
            <Plus />
          </el-icon>
          添加节点
        </el-button>
      </div>
    </div>

    <div class="overview-strip">
      <div class="overview-card">
        <span class="overview-label">当前匹配</span>
        <strong class="overview-value">{{ filteredNodeCount }}</strong>
      </div>
      <div class="overview-card">
        <span class="overview-label">在线节点</span>
        <strong class="overview-value is-success">{{
          filteredOnlineCount
        }}</strong>
      </div>
      <div class="overview-card">
        <span class="overview-label">TLS 已启用</span>
        <strong class="overview-value is-primary">{{
          filteredTlsCount
        }}</strong>
      </div>
      <div class="overview-card">
        <span class="overview-label">当前页用户</span>
        <strong class="overview-value">{{ filteredUserCount }}</strong>
      </div>
      <div class="overview-card">
        <span class="overview-label">平均延迟</span>
        <strong class="overview-value is-warning"
          >{{ filteredAverageLatency }}ms</strong
        >
      </div>
      <div class="overview-card">
        <span class="overview-label">流量保护</span>
        <strong class="overview-value is-danger">{{
          filteredTrafficGuardCount
        }}</strong>
      </div>
    </div>

    </AdminStickyChrome>
    <div class="admin-page-body">
    <div class="toolbar-card">
      <div class="toolbar-main">
        <div class="toolbar-copy">
          <div class="toolbar-title">筛选工作区</div>
          <div class="toolbar-description">
            按关键词、状态和地区快速定位节点，再从列表直接进入部署、详情和运维动作。
          </div>
        </div>
        <div class="node-filters">
          <el-input
            v-model="nodeStore.filters.search"
            class="node-filter-search"
            placeholder="搜索节点名称、地址或地区"
            clearable
          >
            <template #prefix>
              <el-icon><Search /></el-icon>
            </template>
          </el-input>
          <el-select
            v-model="nodeStore.filters.status"
            placeholder="状态"
            clearable
            @change="handleFilterChange"
          >
            <el-option label="在线" value="online" />
            <el-option label="离线" value="offline" />
            <el-option label="不健康" value="unhealthy" />
          </el-select>
          <el-select
            v-model="nodeStore.filters.region"
            placeholder="地区"
            clearable
            @change="handleFilterChange"
          >
            <el-option
              v-for="region in regions"
              :key="region"
              :label="region"
              :value="region"
            />
          </el-select>
          <el-select v-model="trafficStateFilter" placeholder="流量状态" clearable>
            <el-option
              v-for="option in TRAFFIC_STATE_FILTER_OPTIONS"
              :key="option.value || 'all'"
              :label="option.label"
              :value="option.value"
            />
          </el-select>
          <el-button @click="resetFilters"> 重置 </el-button>
        </div>
      </div>
      <div class="toolbar-side">
        <span class="toolbar-summary">
          总记录 {{ nodeStore.total }} 条，当前页
          {{ nodeStore.nodeCount }} 条，筛选后 {{ filteredNodeCount }} 条
        </span>
        <div class="toolbar-chip-row">
          <span class="toolbar-chip">
            {{
              activeFilterCount
                ? `已启用 ${activeFilterCount} 个筛选`
                : "当前查看全部节点"
            }}
          </span>
          <span class="toolbar-chip toolbar-chip--primary">
            在线 {{ filteredOnlineCount }}
          </span>
          <button
            type="button"
            class="toolbar-chip toolbar-chip--warning toolbar-chip--button"
            @click="applyTrafficStateFilter('soft_capped')"
          >
            停新分配 {{ softCappedCount }}
          </button>
          <button
            type="button"
            class="toolbar-chip toolbar-chip--danger toolbar-chip--button"
            @click="applyTrafficStateFilter('hard_capped')"
          >
            已达上限 {{ hardCappedCount }}
          </button>
        </div>
      </div>
    </div>
    <div v-if="trafficLimitedNodeCount" class="traffic-workspace">
      <div class="traffic-workspace__header">
        <div>
          <div class="toolbar-title">节点流量风险工作台</div>
          <div class="toolbar-description">
            当前页自动按风险从高到低排序，优先处理已达上限、停止新分配和接近阈值的节点。
          </div>
        </div>
        <div class="toolbar-chip-row">
          <button
            type="button"
            class="toolbar-chip toolbar-chip--button"
            @click="applyTrafficStateFilter('')"
          >
            全部流量 {{ trafficLimitedNodeCount }}
          </button>
          <button
            type="button"
            class="toolbar-chip toolbar-chip--warning toolbar-chip--button"
            @click="applyTrafficStateFilter('soft_capped')"
          >
            停新分配 {{ softCappedCount }}
          </button>
          <button
            type="button"
            class="toolbar-chip toolbar-chip--danger toolbar-chip--button"
            @click="applyTrafficStateFilter('hard_capped')"
          >
            已达上限 {{ hardCappedCount }}
          </button>
        </div>
      </div>

      <div v-if="trafficRiskNodes.length" class="traffic-risk-grid">
        <div
          v-for="node in trafficRiskNodes"
          :key="node.id"
          class="traffic-risk-card"
        >
          <div class="traffic-risk-card__top">
            <div>
              <div class="traffic-risk-card__title">{{ node.name }}</div>
              <div class="metric-subtle">
                {{ formatNodeEndpoint(node.address, node.port) }} · {{ node.region || "未设置地区" }}
              </div>
            </div>
            <span :class="['metric-pill', getNodeTrafficPillClass(node)]">
              {{ getNodeTrafficStateText(node) }}
            </span>
          </div>

          <div class="traffic-risk-card__summary">
            <span>{{ formatNodeTrafficUsageSummary(node) }}</span>
            <span>剩余 {{ formatNodeTrafficRemaining(node) }}</span>
          </div>

          <el-progress
            v-if="hasNodeTrafficLimit(node)"
            :percentage="getNodeTrafficUsagePercent(node)"
            :stroke-width="8"
            :status="getNodeTrafficProgressStatus(node)"
          />

          <div class="traffic-risk-card__meta">
            <span>{{ getTrafficRiskHint(node) }}</span>
            <span v-if="hasNodeTrafficLimit(node)">
              重置 {{ formatNodeTrafficResetAt(node.traffic_reset_at) }}
            </span>
          </div>

          <div class="traffic-risk-card__actions">
            <el-button v-if="canManageNodes" size="small" @click="openNodeOperations(node)">
              运维
            </el-button>
            <el-button size="small" type="primary" plain @click="viewNodeDetail(node)">
              详情
            </el-button>
          </div>
        </div>
      </div>
      <div v-else class="metric-subtle">
        当前筛选范围内暂无需要优先处理的流量风险节点。
      </div>
    </div>

    <el-card shadow="never">
      <template #header>
        <div class="card-header">
          <div>
            <div class="section-title">节点列表</div>
            <div class="section-subtitle">
              集中处理详情、部署、Token 和脚本下载
            </div>
          </div>
        </div>
      </template>

      <div class="table-shell identity-table">
        <el-table
          v-loading="nodeStore.loading"
          :data="visibleNodes"
          border
          stripe
          row-key="id"
          class="nodes-table"
          :empty-text="hasActiveFilters ? '暂无匹配节点' : '暂无节点'"
        >
          <el-table-column label="节点对象" min-width="280">
            <template #default="{ row }">
              <div class="entity-cell">
                <div class="node-address" :title="getPrimaryNodeEndpoint(row)">
                  {{ getPrimaryNodeEndpoint(row) }}
                </div>
                <div
                  v-if="getNodeIPList(row).length"
                  class="node-ips"
                >
                  <div
                    v-for="item in getNodeIPList(row)"
                    :key="item.ip"
                    class="node-ip-row"
                  >
                    <span :class="['node-ip-tag', item.label === 'IPv6' ? 'is-ipv6' : 'is-ipv4']">{{ item.label }}</span>
                    <code :title="item.ip">{{ item.ip }}</code>
                  </div>
                </div>
                <div class="entity-cell__header">
                  <span class="entity-cell__title">{{ row.name }}</span>
                  <span
                    :class="['metric-pill', getStatusPillClass(row.status)]"
                  >
                    {{ getStatusText(row.status) }}
                  </span>
                </div>
                <div class="entity-cell__meta">
                  <span>ID：{{ row.id }}</span>
                  <span>地区：{{ row.region || "未设置" }}</span>
                  <span>权重：{{ row.weight }}</span>
                </div>
                <div
                  v-if="row.ip_quality_summary?.headline"
                  class="node-quality-pill"
                  :class="`is-${row.ip_quality_summary.risk_level || 'unknown'}`"
                  :title="row.ip_quality_summary.headline"
                >
                  {{ row.ip_quality_summary.headline }}
                </div>
                <div v-if="row.access_domain && getPrimaryNodeHost(row) !== row.access_domain" class="metric-subtle">
                  接入域名 {{ row.access_domain }}
                </div>
                <div v-if="parseTags(row.tags).length" class="stack-tags">
                  <el-tag
                    v-for="tag in parseTags(row.tags).slice(0, 3)"
                    :key="tag"
                    size="small"
                    effect="plain"
                  >
                    {{ tag }}
                  </el-tag>
                  <el-tag
                    v-if="parseTags(row.tags).length > 3"
                    size="small"
                    effect="plain"
                    type="info"
                  >
                    +{{ parseTags(row.tags).length - 3 }}
                  </el-tag>
                </div>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="TLS 与接入" min-width="200">
            <template #default="{ row }">
              <div class="stack-cell">
                <div class="stack-item stack-item--inline">
                  <span class="stack-label">TLS 状态</span>
                  <span
                    :class="['metric-pill', getTlsStatusPillClass(row)]"
                    :title="getTlsHint(row)"
                  >
                    {{ getTlsStatusText(row) }}
                  </span>
                </div>
                <div class="stack-item">
                  <span class="stack-label">TLS 域名</span>
                  <span class="stack-value">{{
                    row.tls_domain || "未配置"
                  }}</span>
                </div>
                <div class="stack-item">
                  <span class="stack-label">系统证书</span>
                  <span class="stack-value">{{
                    row.certificate_id
                      ? getAssignedCertificateDisplay(row.certificate_id)
                      : "未关联"
                  }}</span>
                </div>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="负载与同步" min-width="220">
            <template #default="{ row }">
              <strong v-if="isMobile" class="mobile-action-identity">{{ row.name }} · 负载与同步</strong>
              <div class="stack-cell">
                <div class="stack-item">
                  <span class="stack-label">用户负载</span>
                  <span class="stack-value is-strong"
                    >{{ row.current_users }}/{{ row.max_users || "∞" }}</span
                  >
                </div>
                <el-progress
                  v-if="row.max_users > 0"
                  :percentage="getLoadPercent(row)"
                  :stroke-width="6"
                  :show-text="false"
                  :status="getLoadStatus(row)"
                />
                <div class="stack-item">
                  <span class="stack-label" title="面板到代理端口的 TCP 连接中位数，不含 DNS 解析时间">面板 TCP 延迟</span>
                  <span
                    :class="['stack-value', getLatencyValueClass(row.latency)]"
                    >{{ row.latency > 0 ? row.latency + 'ms' : row.latency < 0 ? '探测失败' : '未测得' }}</span
                  >
                </div>
                <div class="stack-item">
                  <span class="stack-label">最后在线</span>
                  <span class="stack-value">{{ formatTime(row.last_seen_at) }}</span>
                </div>
                <div class="stack-item">
                  <span class="stack-label">最后同步</span>
                  <span class="stack-value">{{ formatTime(row.synced_at) }}</span>
                </div>
                <div class="stack-tags">
                  <span
                    :class="['metric-pill', getSyncPillClass(row.sync_status)]"
                  >
                    {{ getSyncStatusText(row.sync_status) }}
                  </span>
                  <span
                    :class="[
                      'metric-pill',
                      getInstallPillClass(row.install_status),
                    ]"
                  >
                    {{ getInstallStatusText(row.install_status) }}
                  </span>
                </div>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="月流量" min-width="240">
            <template #default="{ row }">
              <div class="stack-cell">
                <div class="stack-item">
                  <span class="stack-label">本周期</span>
                  <span class="stack-value is-strong">{{
                    formatNodeTrafficUsageSummary(row)
                  }}</span>
                </div>
                <el-progress
                  v-if="hasNodeTrafficLimit(row)"
                  :percentage="getNodeTrafficUsagePercent(row)"
                  :stroke-width="6"
                  :show-text="false"
                  :status="getNodeTrafficProgressStatus(row)"
                />
                <div class="stack-item">
                  <span class="stack-label">剩余额度</span>
                  <span class="stack-value">{{
                    formatNodeTrafficRemaining(row)
                  }}</span>
                </div>
                <div class="stack-tags">
                  <span :class="['metric-pill', getNodeTrafficPillClass(row)]">
                    {{ getNodeTrafficStateText(row) }}
                  </span>
                  <span v-if="hasNodeTrafficLimit(row)" class="metric-subtle">
                    重置 {{ formatNodeTrafficResetAt(row.traffic_reset_at) }}
                  </span>
                </div>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="操作" width="180" fixed="right" align="right">
            <template #default="{ row }">
              <strong v-if="isMobile" class="mobile-action-identity">{{ row.name }} · #{{ row.id }}</strong>
              <div class="operation-btns">
                <el-button
                  size="small"
                  type="primary"
                  class="row-action"
                  v-if="canManageNodes"
                  @click="openNodeOperations(row)"
                >
                  运维
                </el-button>
                <el-button
                  size="small"
                  class="row-action row-action--primary"
                  @click="viewNodeDetail(row)"
                >
                  详情
                </el-button>
                <el-dropdown
                  trigger="click"
                  @command="(command) => handleNodeCommand(command, row)"
                >
                  <el-button
                    size="small"
                    class="row-action row-action--more"
                    circle
                    title="更多操作"
                  >
                    <el-icon><MoreFilled /></el-icon>
                  </el-button>
                  <template #dropdown>
                    <el-dropdown-menu>
                      <el-dropdown-item v-if="canManageNodes" command="deploy">
                        远程部署
                      </el-dropdown-item>
                      <el-dropdown-item v-if="canManageNodes" command="operations">
                        进入运维
                      </el-dropdown-item>
                      <el-dropdown-item v-if="canManageNodes" command="edit">
                        编辑节点
                      </el-dropdown-item>
                      <el-dropdown-item v-if="canManageNodes" command="token">
                        Token 管理
                      </el-dropdown-item>
                      <el-dropdown-item v-if="canManageNodes" command="script">
                        下载脚本
                      </el-dropdown-item>
                      <el-dropdown-item command="progress">
                        安装进度
                      </el-dropdown-item>
                      <el-dropdown-item v-if="canManageNodes" command="delete" divided>
                        删除节点
                      </el-dropdown-item>
                    </el-dropdown-menu>
                  </template>
                </el-dropdown>
              </div>
            </template>
          </el-table-column>
        </el-table>
      </div>

      <div v-if="nodeStore.total > 0" class="pagination-container">
        <el-pagination
          v-model:current-page="pagination.page"
          v-model:page-size="pagination.pageSize"
          :total="nodeStore.total"
          :page-sizes="[10, 20, 50, 100]"
          :layout="
            isMobile ? 'total, prev, next' : 'total, sizes, prev, pager, next'
          "
          @size-change="handleSizeChange"
          @current-change="fetchNodes"
        />
      </div>
    </el-card>

    <!-- 创建/编辑对话框 -->
    <el-dialog
      v-model="dialogVisible"
      :title="isEdit ? '编辑节点' : '添加节点'"
      width="700px"
    >
      <el-form ref="formRef" :model="form" :rules="rules" label-width="120px">
        <el-divider content-position="left"> 节点信息 </el-divider>

        <el-form-item label="节点名称" prop="name">
          <el-input v-model="form.name" placeholder="请输入节点名称" />
        </el-form-item>

        <el-form-item label="地区" prop="region">
          <el-input v-model="form.region" placeholder="如：香港、日本、美国" />
        </el-form-item>

        <el-form-item label="权重" prop="weight">
          <el-input-number
            v-model="form.weight"
            :min="1"
            :max="100"
            style="width: 100%"
          />
          <span class="form-tip">负载均衡权重，数值越大分配用户越多</span>
        </el-form-item>

        <el-form-item label="最大用户数" prop="max_users">
          <el-input-number
            v-model="form.max_users"
            :min="0"
            style="width: 100%"
          />
          <span class="form-tip">0 表示无限制</span>
        </el-form-item>

        <el-form-item label="标签">
          <el-tag
            v-for="(tag, index) in form.tags"
            :key="index"
            closable
            style="margin-right: 8px; margin-bottom: 8px"
            @close="removeTag(index)"
          >
            {{ tag }}
          </el-tag>
          <el-input
            v-if="showTagInput"
            v-model="newTag"
            size="small"
            style="width: 120px"
            @keyup.enter="addTag"
            @blur="addTag"
          />
          <el-button v-else size="small" @click="showTagInput = true">
            + 添加标签
          </el-button>
        </el-form-item>

        <el-form-item label="IP 白名单">
          <el-input
            v-model="form.ip_whitelist_str"
            type="textarea"
            :rows="3"
            placeholder="每行一个 IP 地址，留空表示不限制"
          />
        </el-form-item>

        <el-divider content-position="left"> TLS 与证书 </el-divider>

        <el-form-item label="启用 TLS">
          <el-switch
            v-model="form.tls_enabled"
            active-text="开启"
            inactive-text="关闭"
          />
        </el-form-item>

        <el-form-item label="TLS 域名" prop="tls_domain">
          <el-input v-model="form.tls_domain" placeholder="如 jp.example.com" />
          <div class="form-tip-inline">
            用于节点 TLS 标识、健康检查和系统证书自动匹配。
          </div>
        </el-form-item>

        <el-form-item label="系统证书">
          <el-select
            v-model="form.certificate_id"
            filterable
            clearable
            :loading="certificatesLoading"
            placeholder="自动匹配或手动选择证书"
            style="width: 100%"
            @change="handleCertificateChange"
          >
            <el-option
              v-for="cert in certificates"
              :key="cert.id"
              :label="getCertificateOptionLabel(cert)"
              :value="cert.id"
            />
          </el-select>
          <div class="form-tip-inline">
            选择后会自动回填 TLS 域名，你仍可继续手动修改。
          </div>
          <div v-if="selectedCertificate" class="certificate-tip">
            当前证书：{{ selectedCertificate.domain }}
            <span
              v-if="
                selectedCertificate.expireDate &&
                selectedCertificate.expireDate !== '-'
              "
            >
              ，到期 {{ selectedCertificate.expireDate }}
            </span>
          </div>
        </el-form-item>

        <template v-if="!isEdit && form.installMethod === 'manual'">
          <el-divider content-position="left"> 节点连接信息 </el-divider>

          <el-alert type="info" :closable="false" style="margin-bottom: 16px">
            手动安装模式需要提供节点地址和 Agent 端口，用于后续连接
          </el-alert>

          <el-form-item label="节点地址" prop="address">
            <el-input v-model="form.address" placeholder="IP 地址或域名" />
          </el-form-item>

          <el-form-item label="Agent 端口" prop="port">
            <el-input-number
              v-model="form.port"
              :min="1"
              :max="65535"
              style="width: 100%"
            />
            <span class="form-tip"
              >Agent 监听端口，修改后需与面板记录和防火墙放行保持一致</span
            >
          </el-form-item>
        </template>

        <template v-if="!isEdit">
          <el-divider content-position="left"> 安装方式 </el-divider>

          <el-form-item label="安装方式">
            <el-radio-group v-model="form.installMethod">
              <el-radio label="manual"> 稍后手动安装 </el-radio>
              <el-radio label="auto"> 立即自动安装 </el-radio>
            </el-radio-group>
          </el-form-item>

          <template v-if="form.installMethod === 'auto'">
            <el-alert type="info" :closable="false" style="margin-bottom: 16px">
              通过 SSH 连接到服务器并自动安装 Agent 和 Xray
            </el-alert>

            <el-form-item label="Panel 地址" prop="panel_url">
              <el-input
                v-model="form.panel_url"
                placeholder="留空则使用系统公网地址"
              >
                <template #prepend>
                  <el-icon><Link /></el-icon>
                </template>
              </el-input>
              <span class="form-tip"
                >仅在需要覆盖系统公网地址时填写；Cloudflare 域名不要加未代理端口</span
              >
            </el-form-item>

            <el-form-item label="服务器地址" prop="ssh_host">
              <el-input v-model="form.ssh_host" placeholder="IP 地址或域名" />
            </el-form-item>

            <el-form-item label="SSH 端口" prop="ssh_port">
              <el-input-number
                v-model="form.ssh_port"
                :min="1"
                :max="65535"
                style="width: 100%"
              />
            </el-form-item>

            <el-form-item label="用户名" prop="ssh_username">
              <el-input
                v-model="form.ssh_username"
                placeholder="SSH 用户名 (通常为 root)"
              />
            </el-form-item>

            <el-form-item label="认证方式" prop="ssh_auth_method">
              <el-radio-group v-model="form.ssh_auth_method">
                <el-radio label="password"> 密码 </el-radio>
                <el-radio label="key"> 私钥 </el-radio>
              </el-radio-group>
            </el-form-item>

            <el-form-item
              v-if="form.ssh_auth_method === 'password'"
              label="密码"
              prop="ssh_password"
            >
              <el-input
                v-model="form.ssh_password"
                type="password"
                placeholder="SSH 密码"
                show-password
              />
            </el-form-item>

            <el-form-item
              v-if="form.ssh_auth_method === 'key'"
              label="私钥"
              prop="ssh_private_key"
            >
              <el-input
                v-model="form.ssh_private_key"
                type="textarea"
                :rows="6"
                placeholder="粘贴 SSH 私钥内容 (PEM 格式)"
              />
            </el-form-item>

            <el-form-item>
              <el-button
                :loading="testingConnection"
                @click="testSSHConnection"
              >
                <el-icon><Connection /></el-icon>
                测试连接
              </el-button>
              <span
                v-if="connectionTestResult"
                :style="{
                  marginLeft: '12px',
                  color: connectionTestResult.success
                    ? 'var(--el-color-success)'
                    : 'var(--el-color-danger)',
                }"
              >
                {{ connectionTestResult.message }}
              </span>
            </el-form-item>

            <el-alert
              v-if="connectionTestResult && !connectionTestResult.success"
              type="warning"
              :closable="false"
              style="margin-bottom: 16px"
            >
              <template #title> 常见问题排查 </template>
              <div style="font-size: 13px; line-height: 1.6">
                <p style="margin: 4px 0">
                  • 确认 SSH 服务正在运行: <code>systemctl status sshd</code>
                </p>
                <p style="margin: 4px 0">• 确认端口正确 (默认 22)</p>
                <p style="margin: 4px 0">• 确认防火墙允许 SSH 连接</p>
                <p style="margin: 4px 0">
                  • 如果使用密码认证，确认服务器允许:
                  <code>PasswordAuthentication yes</code>
                </p>
              </div>
            </el-alert>
          </template>
        </template>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false"> 取消 </el-button>
        <el-button type="primary" :loading="submitting" @click="submitForm">
          {{
            isEdit
              ? "保存"
              : form.installMethod === "auto"
                ? "添加并安装"
                : "添加节点"
          }}
        </el-button>
      </template>
    </el-dialog>

    <!-- Token 管理对话框 -->
    <el-dialog v-model="tokenDialogVisible" title="Token 管理" width="500px">
      <div v-if="tokenNode" class="token-dialog-content">
        <div class="token-info">
          <div class="token-label">节点名称</div>
          <div class="token-value">
            {{ tokenNode.name }}
          </div>
        </div>
        <div class="token-info">
          <div class="token-label">当前 Token</div>
          <div class="token-value token-text">
            <span v-if="currentToken">{{ showToken ? currentToken : '••••••••••••••••' }}</span>
            <span v-else>{{ hasToken === false ? '未配置' : hasToken ? '已配置' : '状态未知' }}</span>
            <el-button v-if="currentToken" link @click="showToken = !showToken">
              <el-icon><View v-if="!showToken" /><Hide v-else /></el-icon>
            </el-button>
            <el-button v-if="currentToken" link @click="copyToken">
              <el-icon><CopyDocument /></el-icon>
            </el-button>
          </div>
        </div>
        <div class="token-actions">
          <el-button
            v-if="hasToken !== true"
            type="primary"
            :loading="tokenLoading"
            @click="handleGenerateToken"
          >
            生成 Token
          </el-button>
          <el-button
            v-if="hasToken !== false"
            type="warning"
            :loading="tokenLoading"
            @click="handleRotateToken"
          >
            轮换 Token
          </el-button>
          <el-button
            v-if="hasToken !== false"
            type="danger"
            :loading="tokenLoading"
            @click="handleRevokeToken"
          >
            撤销 Token
          </el-button>
        </div>
        <el-alert
          v-if="currentToken"
          type="success"
          :closable="false"
          show-icon
          class="new-token-alert"
        >
          <template #title> 新 Token 已生成，请妥善保存： </template>
          <div class="new-token-text">
            {{ currentToken }}
          </div>
        </el-alert>
      </div>
    </el-dialog>

    <!-- 部署进度对话框 -->
    <el-dialog
      v-model="deployProgressDialogVisible"
      title="部署进度"
      width="800px"
      :close-on-click-modal="false"
      :close-on-press-escape="false"
    >
      <div class="deploy-progress">
        <div
          v-if="(deployProgressState === 'loading' || installInProgress) && deploySteps.length === 0 && !deployLogs"
          class="deploy-loading"
        >
          <el-icon class="is-loading" :size="40">
            <Loading />
          </el-icon>
          <p style="margin-top: 16px; color: #909399">
            {{ deployStatusMessage || (deployProgressState === "loading" ? "正在读取部署状态..." : "正在部署 Agent，请稍候...") }}
          </p>
        </div>
        <p v-if="deployProgressState === 'idle'">暂无安装任务</p>

        <!-- 步骤显示 -->
        <el-steps
          v-if="deploySteps.length > 0"
          :active="deployStepActive"
          finish-status="success"
          process-status="finish"
          align-center
        >
          <el-step
            v-for="(step, index) in deploySteps"
            :key="index"
            :title="step.name || step"
            :status="getStepStatus(step, index)"
          />
        </el-steps>

        <!-- 日志显示 -->
        <div v-if="deployLogs" class="deploy-logs">
          <div class="logs-header">
            <span>部署日志</span>
            <el-button link @click="copyDeployLogs">
              <el-icon><CopyDocument /></el-icon>
              复制日志
            </el-button>
          </div>
          <pre class="logs-content">{{ deployLogs }}</pre>
        </div>

        <!-- 结果提示 -->
        <el-alert
          v-if="deployResult"
          :type="deployResult.success ? 'success' : 'error'"
          :title="deployResult.message"
          :closable="false"
          show-icon
          style="margin-top: 20px"
        />
      </div>

      <template #footer>
        <el-button @click="closeDeployProgress">
          {{ installInProgress ? "后台继续安装" : "关闭" }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 部署到现有节点对话框 -->
    <el-dialog
      v-model="deployToNodeDialogVisible"
      title="部署 Agent 到节点"
      width="600px"
    >
      <el-alert type="info" :closable="false" style="margin-bottom: 20px">
        <template #title>
          将 Agent 部署到节点: {{ currentNode?.name }}
        </template>
      </el-alert>

      <el-form
        ref="deployFormRef"
        :model="deployForm"
        :rules="deployRules"
        :disabled="deploying"
        label-width="100px"
      >
        <el-form-item label="服务器地址" prop="host">
          <el-input v-model="deployForm.host" placeholder="IP 地址或域名" />
          <span class="form-tip">通常与节点地址相同</span>
        </el-form-item>

        <el-form-item label="SSH 端口" prop="port">
          <el-input-number
            v-model="deployForm.port"
            :min="1"
            :max="65535"
            style="width: 100%"
          />
        </el-form-item>

        <el-form-item label="用户名" prop="username">
          <el-input v-model="deployForm.username" placeholder="SSH 用户名" />
        </el-form-item>

        <el-form-item label="认证方式" prop="authMethod">
          <el-radio-group v-model="deployForm.authMethod">
            <el-radio label="password"> 密码 </el-radio>
            <el-radio label="key"> 私钥 </el-radio>
          </el-radio-group>
        </el-form-item>

        <el-form-item
          v-if="deployForm.authMethod === 'password'"
          label="密码"
          prop="password"
        >
          <el-input
            v-model="deployForm.password"
            type="password"
            placeholder="SSH 密码"
            show-password
          />
        </el-form-item>

        <el-form-item
          v-if="deployForm.authMethod === 'key'"
          label="私钥"
          prop="privateKey"
        >
          <el-input
            v-model="deployForm.privateKey"
            type="textarea"
            :rows="6"
            placeholder="粘贴 SSH 私钥内容"
          />
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="deployToNodeDialogVisible = false"> 取消 </el-button>
        <el-button type="primary" :loading="deploying" @click="submitDeploy">
          开始部署
        </el-button>
      </template>
    </el-dialog>

    <!-- 节点详情对话框 -->
    <el-dialog v-model="detailDialogVisible" title="节点详情" width="700px">
      <div v-if="currentNode" class="node-detail">
        <el-descriptions :column="2" border>
          <el-descriptions-item label="ID">
            {{ currentNode.id }}
          </el-descriptions-item>
          <el-descriptions-item label="名称">
            {{ currentNode.name }}
          </el-descriptions-item>
          <el-descriptions-item label="地址">
            {{ formatNodeEndpoint(currentNode.address, currentNode.port) }}
          </el-descriptions-item>
          <el-descriptions-item label="状态">
            <el-tag :type="getStatusType(currentNode.status)">
              {{ getStatusText(currentNode.status) }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="地区">
            {{ currentNode.region || "-" }}
          </el-descriptions-item>
          <el-descriptions-item label="权重">
            {{ currentNode.weight }}
          </el-descriptions-item>
          <el-descriptions-item label="当前用户">
            {{ currentNode.current_users }}
          </el-descriptions-item>
          <el-descriptions-item label="最大用户">
            {{ currentNode.max_users || "无限制" }}
          </el-descriptions-item>
          <el-descriptions-item label="月流量">
            {{ formatNodeTrafficUsageSummary(currentNode) }}
          </el-descriptions-item>
          <el-descriptions-item label="剩余额度">
            {{ formatNodeTrafficRemaining(currentNode) }}
          </el-descriptions-item>
          <el-descriptions-item label="流量状态">
            <el-tag :type="getNodeTrafficStateType(currentNode)">
              {{ getNodeTrafficStateText(currentNode) }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="周期重置">
            {{ formatNodeTrafficResetAt(currentNode.traffic_reset_at) }}
          </el-descriptions-item>
          <el-descriptions-item label="停新阈值">
            {{
              hasNodeTrafficLimit(currentNode)
                ? `${currentNode.alert_traffic_threshold || 100}%`
                : "不适用"
            }}
          </el-descriptions-item>
          <el-descriptions-item label="延迟">
            {{ currentNode.latency > 0 ? currentNode.latency + 'ms' : currentNode.latency < 0 ? '探测失败' : '未测得' }}
          </el-descriptions-item>
          <el-descriptions-item label="同步状态">
            <el-tag :type="getSyncStatusType(currentNode.sync_status)">
              {{ getSyncStatusText(currentNode.sync_status) }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="最后在线">
            {{ formatTime(currentNode.last_seen_at) }}
          </el-descriptions-item>
          <el-descriptions-item label="最后同步">
            {{ formatTime(currentNode.synced_at) }}
          </el-descriptions-item>
          <el-descriptions-item label="创建时间" :span="2">
            {{ formatTime(currentNode.created_at) }}
          </el-descriptions-item>
        </el-descriptions>
        <div
          v-if="currentNode.tags && currentNode.tags.length"
          class="detail-tags"
        >
          <span class="tags-label">标签：</span>
          <el-tag
            v-for="tag in parseTags(currentNode.tags)"
            :key="tag"
            size="small"
            style="margin-right: 8px"
          >
            {{ tag }}
          </el-tag>
        </div>
      </div>
    </el-dialog>
    </div>
  </div>
</template>

<script setup>
import AdminStickyChrome from '@/components/AdminStickyChrome.vue'
import { ref, reactive, computed, onMounted, onUnmounted, watch } from "vue";
import { useRouter } from "vue-router";
import { ElMessage, ElMessageBox } from "element-plus";
import {
  Plus,
  Refresh,
  Search,
  View,
  Hide,
  CopyDocument,
  Connection,
  Loading,
  MoreFilled,
} from "@element-plus/icons-vue";
import { useNodeStore } from "@/stores/node";
import { useUserStore } from "@/stores/user";
import { certificatesApi } from "@/api";
import { nodesApi } from "@/api/modules/nodes";
import { copyText } from "@/utils/clipboard";
import { debounce } from "@/utils/debounce";
import { useNodeTokenDialog } from "@/composables/useNodeTokenDialog";
import { useViewport } from "@/composables/useViewport";
import { extractErrorMessage } from "@/utils/entitlement";
import { isValidIPv4Address, isValidIPv6Address } from "@/utils/validators";
import {
  formatNodeEndpoint,
  formatNodeTrafficRemaining,
  formatNodeTrafficResetAt,
  formatNodeTrafficUsageSummary,
  getNodeTrafficStateKey,
  getNodeTrafficStateText,
  getNodeTrafficStateType,
  getNodeTrafficUsagePercent,
  hasNodeTrafficLimit,
} from "@/composables/useNodePresentation";

const nodeStore = useNodeStore();
const userStore = useUserStore();
const canManageNodes = computed(() => userStore.can('system:write'));
const router = useRouter();
const { isMobile } = useViewport();
const {
  tokenDialogVisible, tokenNode, tokenLoading, currentToken, showToken, hasToken,
  openTokenDialog, handleGenerateToken, handleRotateToken, handleRevokeToken, copyToken,
} = useNodeTokenDialog();

const pagination = reactive({ page: 1, pageSize: 10 });
const dialogVisible = ref(false);
const detailDialogVisible = ref(false);
const deployToNodeDialogVisible = ref(false);
const deployProgressDialogVisible = ref(false);
const isEdit = ref(false);
const submitting = ref(false);
const deploying = ref(false);
const testingConnection = ref(false);
const formRef = ref(null);
const deployFormRef = ref(null);
const showTagInput = ref(false);
const newTag = ref("");
const currentNode = ref(null);
const connectionTestResult = ref(null);
const deploySteps = ref([]);
const deployStepActive = ref(0);
const deployLogs = ref("");
const deployResult = ref(null);
const deployStatusMessage = ref("");
const deployProgressState = ref("idle");
const installInProgress = computed(() => ["queued", "running"].includes(deployProgressState.value));
const certificates = ref([]);
const certificatesLoading = ref(false);
const trafficStateFilter = ref("");

let installStatusTimer = null;
let installStatusRequest = 0;
let deployDialogRevision = 0;

const DEFAULT_TLS_DOMAIN = "";

const form = reactive({
  id: null,
  name: "",
  address: "",
  port: 18443,
  region: "",
  weight: 1,
  max_users: 0,
  tags: [],
  ip_whitelist_str: "",
  tls_enabled: false,
  tls_domain: DEFAULT_TLS_DOMAIN,
  certificate_id: null,
  // 安装方式
  installMethod: "manual",
  // Panel URL
  panel_url: "",
  // SSH 配置
  ssh_host: "",
  ssh_port: 22,
  ssh_username: "root",
  ssh_auth_method: "password",
  ssh_password: "",
  ssh_private_key: "",
});

const deployForm = reactive({
  host: "",
  port: 22,
  username: "root",
  authMethod: "password",
  password: "",
  privateKey: "",
});

const rules = {
  name: [{ required: true, message: "请输入节点名称", trigger: "blur" }],
  panel_url: [
    {
      validator: (rule, value, callback) => {
        if (value && !value.match(/^https?:\/\/.+/)) {
          callback(
            new Error("Panel 地址格式不正确，应以 http:// 或 https:// 开头"),
          );
        } else if (
          value &&
          (value.includes("localhost") || value.includes("127.0.0.1"))
        ) {
          callback(
            new Error(
              "Panel 地址不能使用 localhost 或 127.0.0.1，请使用服务器的实际 IP 或域名",
            ),
          );
        } else {
          callback();
        }
      },
      trigger: "blur",
    },
  ],
  ssh_host: [
    {
      validator: (rule, value, callback) => {
        if (form.installMethod === "auto" && !value) {
          callback(new Error("请输入服务器地址"));
        } else {
          callback();
        }
      },
      trigger: "blur",
    },
  ],
  ssh_username: [
    {
      validator: (rule, value, callback) => {
        if (form.installMethod === "auto" && !value) {
          callback(new Error("请输入用户名"));
        } else {
          callback();
        }
      },
      trigger: "blur",
    },
  ],
  ssh_password: [
    {
      validator: (rule, value, callback) => {
        if (
          form.installMethod === "auto" &&
          form.ssh_auth_method === "password" &&
          !value
        ) {
          callback(new Error("请输入密码"));
        } else {
          callback();
        }
      },
      trigger: "blur",
    },
  ],
  ssh_private_key: [
    {
      validator: (rule, value, callback) => {
        if (
          form.installMethod === "auto" &&
          form.ssh_auth_method === "key" &&
          !value
        ) {
          callback(new Error("请输入私钥"));
        } else {
          callback();
        }
      },
      trigger: "blur",
    },
  ],
  tls_domain: [{ validator: validateTLSDomain, trigger: "blur" }],
};

const deployRules = {
  host: [{ required: true, message: "请输入服务器地址", trigger: "blur" }],
  username: [{ required: true, message: "请输入用户名", trigger: "blur" }],
  password: [
    {
      validator: (rule, value, callback) => {
        if (deployForm.authMethod === "password" && !value) {
          callback(new Error("请输入密码"));
        } else {
          callback();
        }
      },
      trigger: "blur",
    },
  ],
  privateKey: [
    {
      validator: (rule, value, callback) => {
        if (deployForm.authMethod === "key" && !value) {
          callback(new Error("请输入私钥"));
        } else {
          callback();
        }
      },
      trigger: "blur",
    },
  ],
};

const normalizeText = (value) =>
  typeof value === "string" ? value.trim() : "";

const normalizeCertificateDomain = (domain) => {
  const normalized = normalizeText(domain).toLowerCase();
  if (!normalized) return "";
  return normalized.replace(/^\*\./, "");
};

const formatCertificateDate = (value) => {
  if (!value) return "-";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "-";
  return date.toISOString().slice(0, 10);
};

const normalizeCertificatesResponse = (response) => {
  if (Array.isArray(response)) return response;
  if (Array.isArray(response?.certificates)) return response.certificates;
  if (Array.isArray(response?.data?.certificates))
    return response.data.certificates;
  if (Array.isArray(response?.data)) return response.data;
  return [];
};

const selectedCertificate = computed(
  () =>
    certificates.value.find(
      (cert) => Number(cert.id) === Number(form.certificate_id),
    ) || null,
);

const TRAFFIC_STATE_FILTER_OPTIONS = Object.freeze([
  { value: "", label: "全部流量状态" },
  { value: "unlimited", label: "不限流量" },
  { value: "healthy", label: "可继续分配" },
  { value: "soft_capped", label: "停止新分配" },
  { value: "hard_capped", label: "已达上限" },
]);

const TRAFFIC_STATE_RISK_ORDER = Object.freeze({
  hard_capped: 0,
  soft_capped: 1,
  healthy: 2,
  unlimited: 3,
});

const visibleNodes = computed(() => {
  const nodes = nodeStore.nodes;
  if (!trafficStateFilter.value) return nodes;
  return nodes.filter(
    (node) => getNodeTrafficStateKey(node) === trafficStateFilter.value,
  );
});

const filteredNodeCount = computed(() => visibleNodes.value.length);
const filteredOnlineCount = computed(
  () => visibleNodes.value.filter((node) => node.status === "online").length,
);
const filteredTlsCount = computed(
  () => visibleNodes.value.filter((node) => node.tls_enabled).length,
);
const filteredUserCount = computed(() =>
  visibleNodes.value.reduce((sum, node) => sum + (node.current_users || 0), 0),
);
const filteredAverageLatency = computed(() => {
  const onlineWithLatency = visibleNodes.value.filter(
    (node) => node.status === "online" && node.latency > 0,
  );
  if (!onlineWithLatency.length) return 0;
  return Math.round(
    onlineWithLatency.reduce((sum, node) => sum + node.latency, 0) /
      onlineWithLatency.length,
  );
});
const filteredTrafficGuardCount = computed(
  () =>
    visibleNodes.value.filter((node) => {
      const state = getNodeTrafficStateKey(node);
      return state === "soft_capped" || state === "hard_capped";
    }).length,
);
const softCappedCount = computed(
  () =>
    visibleNodes.value.filter(
      (node) => getNodeTrafficStateKey(node) === "soft_capped",
    ).length,
);
const hardCappedCount = computed(
  () =>
    visibleNodes.value.filter(
      (node) => getNodeTrafficStateKey(node) === "hard_capped",
    ).length,
);
const trafficLimitedNodeCount = computed(
  () => visibleNodes.value.filter((node) => hasNodeTrafficLimit(node)).length,
);
const trafficRiskNodes = computed(() =>
  [...visibleNodes.value]
    .filter((node) => {
      if (!hasNodeTrafficLimit(node)) return false;
      const state = getNodeTrafficStateKey(node);
      return (
        state === "hard_capped" ||
        state === "soft_capped" ||
        getNodeTrafficUsagePercent(node) >= 60
      );
    })
    .sort((left, right) => {
      const leftState = getNodeTrafficStateKey(left);
      const rightState = getNodeTrafficStateKey(right);
      const leftOrder = TRAFFIC_STATE_RISK_ORDER[leftState] ?? 99;
      const rightOrder = TRAFFIC_STATE_RISK_ORDER[rightState] ?? 99;
      if (leftOrder !== rightOrder) return leftOrder - rightOrder;

      const usageDiff = getNodeTrafficUsagePercent(right) - getNodeTrafficUsagePercent(left);
      if (usageDiff !== 0) return usageDiff;

      const remainingDiff =
        Number(left.traffic_limit || 0) -
        Number(left.traffic_total || 0) -
        (Number(right.traffic_limit || 0) - Number(right.traffic_total || 0));
      if (remainingDiff !== 0) return remainingDiff;

      return Number(right.current_users || 0) - Number(left.current_users || 0);
    })
    .slice(0, 6),
);
const activeFilterCount = computed(
  () =>
    [
      normalizeText(nodeStore.filters.search),
      nodeStore.filters.status,
      nodeStore.filters.region,
      trafficStateFilter.value,
    ].filter(Boolean).length,
);
const hasActiveFilters = computed(() =>
  Boolean(
    normalizeText(nodeStore.filters.search) ||
    nodeStore.filters.status ||
    nodeStore.filters.region ||
    trafficStateFilter.value,
  ),
);

const fetchCertificates = async () => {
  certificatesLoading.value = true;
  try {
    const response = await certificatesApi.list();
    certificates.value = normalizeCertificatesResponse(response).map(
      (cert) => ({
        ...cert,
        expireDate: formatCertificateDate(cert.expires_at || cert.expiresAt),
      }),
    );
  } catch (e) {
    console.error("获取证书失败:", e);
    certificates.value = [];
  } finally {
    certificatesLoading.value = false;
  }
};

const getCertificateOptionLabel = (cert) => {
  if (!cert) return "";
  return cert.expireDate && cert.expireDate !== "-"
    ? `${cert.domain}（到期 ${cert.expireDate}）`
    : cert.domain;
};

const getAssignedCertificateDisplay = (certificateId) => {
  const certificate = certificates.value.find(
    (cert) => Number(cert.id) === Number(certificateId),
  );
  if (!certificate) return `#${certificateId}`;
  const state = getCertificateOperationalState(certificate);
  return state.key === "ready"
    ? certificate.domain
    : `${certificate.domain}（${state.label}）`;
};

const getCertificateOperationalState = (certificate) => {
  if (!certificate) {
    return { key: "missing", label: "证书不存在", detail: "节点关联的系统证书记录不存在。" };
  }

  const status = String(certificate.status || "").toLowerCase();
  const expiresAt = new Date(certificate.expires_at || certificate.expiresAt || "");
  const expiresAtMs = expiresAt.getTime();
  if (status === "expired" || (!Number.isNaN(expiresAtMs) && expiresAtMs <= Date.now())) {
    return {
      key: "expired",
      label: "证书过期",
      detail: `关联证书 ${certificate.domain} 已过期，请立即重新签发。`,
    };
  }
  if (status === "failed") {
    return {
      key: "failed",
      label: "证书异常",
      detail: certificate.error_message || certificate.errorMessage || `关联证书 ${certificate.domain} 状态异常。`,
    };
  }
  if (status === "pending") {
    return { key: "pending", label: "签发中", detail: `关联证书 ${certificate.domain} 正在签发。` };
  }
  if (!Number.isNaN(expiresAtMs) && expiresAtMs - Date.now() <= 30 * 24 * 60 * 60 * 1000) {
    return {
      key: "expiring",
      label: "即将过期",
      detail: `关联证书 ${certificate.domain} 将于 ${formatCertificateDate(expiresAt)} 过期。`,
    };
  }
  return { key: "ready", label: "已就绪", detail: `TLS 证书 ${certificate.domain} 有效。` };
};

const getNodeCertificateState = (node) => {
  if (!node?.certificate_id) return null;
  const certificate = certificates.value.find(
    (cert) => Number(cert.id) === Number(node.certificate_id),
  );
  if (!certificate && certificatesLoading.value) {
    return { key: "loading", label: "检查中", detail: "正在读取证书状态。" };
  }
  return getCertificateOperationalState(certificate);
};

const handleCertificateChange = (certificateId) => {
  if (!certificateId) return;
  const certificate = certificates.value.find(
    (cert) => Number(cert.id) === Number(certificateId),
  );
  if (!certificate) return;

  const suggestedDomain = normalizeCertificateDomain(certificate.domain);
  form.tls_enabled = true;
  if (suggestedDomain) {
    form.tls_domain = suggestedDomain;
  }
};

function validateTLSDomain(rule, value, callback) {
  const domain = normalizeText(value).toLowerCase();
  const domainRegex =
    /^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)+$/;

  if (form.tls_enabled && !domain) {
    callback(new Error("启用 TLS 时请输入 TLS 域名"));
    return;
  }

  if (domain && !domainRegex.test(domain)) {
    callback(new Error("请输入有效的 TLS 域名"));
    return;
  }

  callback();
}

const regions = computed(() => nodeStore.regions);

const getStatusType = (status) => {
  const types = { online: "success", offline: "info", unhealthy: "danger" };
  return types[status] || "info";
};

const getStatusText = (status) => {
  const texts = { online: "在线", offline: "离线", unhealthy: "不健康" };
  return texts[status] || status;
};

const getStatusPillClass = (status) => {
  const classes = {
    online: "is-success",
    offline: "is-muted",
    unhealthy: "is-danger",
  };
  return classes[status] || "is-muted";
};

const getSyncStatusType = (status) => {
  const types = { synced: "success", pending: "warning", failed: "danger" };
  return types[status] || "info";
};

const getSyncStatusText = (status) => {
  const texts = { synced: "已同步", pending: "待同步", failed: "同步失败" };
  return texts[status] || status;
};

const getSyncPillClass = (status) => {
  const classes = {
    synced: "is-success",
    pending: "is-warning",
    failed: "is-danger",
  };
  return classes[status] || "is-muted";
};

const getInstallStatusText = (status) => {
  const texts = {
    idle: "未安装",
    queued: "排队中",
    running: "安装中",
    success: "已完成",
    failed: "已失败",
  };
  return texts[status] || "未安装";
};

const getInstallPillClass = (status) => {
  const classes = {
    idle: "is-muted",
    queued: "is-warning",
    running: "is-warning",
    success: "is-success",
    failed: "is-danger",
  };
  return classes[status] || "is-muted";
};

const getLoadStatus = (node) => {
  if (!node.max_users) return "";
  const ratio = node.current_users / node.max_users;
  if (ratio >= 0.9) return "exception";
  if (ratio >= 0.7) return "warning";
  return "success";
};

const getLatencyValueClass = (latency) => {
  if (latency === -1) return "is-danger";
  if (!latency || latency <= 0) return "is-muted";
  if (latency < 100) return "is-success";
  if (latency < 300) return "is-warning";
  return "is-danger";
};

const getLoadPercent = (node) => {
  if (!node.max_users) return 0;
  return Math.min(100, Math.round((node.current_users / node.max_users) * 100));
};

const getTlsStatusText = (node) => {
  if (!node.tls_enabled) return "未启用";
  if (node.certificate_id) return getNodeCertificateState(node)?.label || "证书异常";
  if (node.tls_domain) return "缺证书";
  return "待补齐";
};

const getTlsStatusPillClass = (node) => {
  if (!node.tls_enabled) return "is-muted";
  if (node.certificate_id) {
    const state = getNodeCertificateState(node)?.key;
    if (state === "ready") return "is-success";
    if (state === "loading" || state === "pending" || state === "expiring") return "is-warning";
    return "is-danger";
  }
  if (node.tls_domain) return "is-warning";
  return "is-danger";
};

const getTlsHint = (node) => {
  if (!node.tls_enabled) {
    return "当前节点未启用 TLS，适合纯 IP 或内网场景。";
  }

  if (node.certificate_id) {
    return getNodeCertificateState(node)?.detail || "TLS 已启用，但无法读取关联证书状态。";
  }

  if (node.tls_domain) {
    return "TLS 已启用，但还未绑定系统证书。";
  }

  return "TLS 已启用，请补充域名和证书避免握手异常。";
};

const getNodeTrafficPillClass = (node) => {
  const classes = {
    unlimited: "is-muted",
    healthy: "is-success",
    soft_capped: "is-warning",
    hard_capped: "is-danger",
  };
  return classes[getNodeTrafficStateKey(node)] || "is-muted";
};

const getNodeTrafficProgressStatus = (node) => {
  const state = getNodeTrafficStateKey(node);
  if (state === "hard_capped") return "exception";
  if (state === "soft_capped") return "warning";
  return "success";
};

const getTrafficRiskHint = (node) => {
  const state = getNodeTrafficStateKey(node);
  const usagePercent = getNodeTrafficUsagePercent(node);
  if (state === "hard_capped") {
    return `当前已使用 ${usagePercent}%，节点入口已停止提供`;
  }
  if (state === "soft_capped") {
    return `当前已使用 ${usagePercent}%，系统已停止为新用户分配`;
  }
  return `当前已使用 ${usagePercent}%，建议提前准备替补节点`;
};

const applyTrafficStateFilter = (state) => {
  trafficStateFilter.value = state || "";
};

// 获取步骤状态（用于 el-steps 组件）
const getStepStatus = (step, index) => {
  // 如果 step 是对象（新格式），直接返回状态
  if (typeof step === "object" && step.status) {
    const statusMap = {
      success: "finish",
      failed: "error",
      running: "process",
      pending: "wait",
    };
    return statusMap[step.status] || "wait";
  }

  // 兼容旧格式（纯字符串）
  if (index < deployStepActive.value) {
    return "finish";
  } else if (index === deployStepActive.value) {
    return deployResult.value?.success === false ? "error" : "process";
  }
  return "wait";
};

const clearInstallStatusPolling = () => {
  installStatusRequest++;
  if (installStatusTimer) {
    clearTimeout(installStatusTimer);
    installStatusTimer = null;
  }
};

const resetDeployProgress = () => {
  clearInstallStatusPolling();
  deploySteps.value = [];
  deployStepActive.value = 0;
  deployLogs.value = "";
  deployResult.value = null;
  deployStatusMessage.value = "";
  deployProgressState.value = "idle";
};

const applyInstallStatus = (status) => {
  deployProgressState.value = status?.status || "idle";
  deployStatusMessage.value = status?.message || "";
  deploySteps.value = status?.steps || [];
  deployLogs.value = status?.logs || "";

  deployStepActive.value = deploySteps.value.findIndex(
    (step) =>
      (typeof step === "object" && step.status === "running") ||
      (typeof step === "object" && step.status === "failed"),
  );

  if (deployStepActive.value === -1 && deploySteps.value.length > 0) {
    deployStepActive.value =
      status?.status === "success"
        ? deploySteps.value.length
        : Math.max(0, deploySteps.value.length - 1);
  }

  if (status?.status === "success" || status?.status === "failed") {
    deployResult.value = {
      success: status.status === "success",
      message:
        status.message ||
        (status.status === "success" ? "Agent 部署成功" : "Agent 部署失败"),
    };
  } else {
    deployResult.value = null;
  }
};

const pollInstallStatus = async (nodeId) => {
  clearInstallStatusPolling();
  const request = installStatusRequest;

  const run = async () => {
    try {
      const status = await nodesApi.getInstallStatus(nodeId);
      if (request !== installStatusRequest) return;
      applyInstallStatus(status);

      if (installInProgress.value) {
        installStatusTimer = setTimeout(run, 2000);
        return;
      }

      clearInstallStatusPolling();
      if (status?.status === "success" || status?.status === "failed") {
        fetchNodes();
      }
    } catch (e) {
      if (request !== installStatusRequest) return;
      clearInstallStatusPolling();
      deployProgressState.value = "failed";
      deployResult.value = {
        success: false,
        message: extractErrorMessage(e) || "获取安装状态失败",
      };
    }
  };

  await run();
};

const formatTime = (time) => {
  if (!time) return "-";
  return new Date(time).toLocaleString("zh-CN");
};

const isLiteralNodeIP = (address) => {
  const host = String(address || "").trim().replace(/^\[(.*)\]$/, "$1");
  return isValidIPv4Address(host) || isValidIPv6Address(host);
};

const getPrimaryNodeHost = (row) => {
  if (!row) return "";
  const accessDomain = String(row.access_domain || "").trim();
  if (accessDomain) return accessDomain;
  return String(row.address || "").trim().replace(/^\[(.*)\]$/, "$1");
};

const getPrimaryNodeEndpoint = (row) =>
  formatNodeEndpoint(getPrimaryNodeHost(row), row?.port);

const getNodeIPList = (row) => {
  if (!row) return [];
  const seen = new Set();
  const items = [];
  const pushIP = (raw) => {
    const ip = String(raw || "").trim().replace(/^\[(.*)\]$/, "$1");
    if (!ip || (!isValidIPv4Address(ip) && !isValidIPv6Address(ip))) return;
    const key = ip.toLowerCase();
    if (seen.has(key)) return;
    seen.add(key);
    items.push({ label: ip.includes(":") ? "IPv6" : "IPv4", ip });
  };

  pushIP(row.address);
  if (Array.isArray(row.resolved_ips)) {
    for (const raw of row.resolved_ips) {
      pushIP(raw);
    }
  }
  pushIP(row.ipv6_address);

  // Put IPv4 before IPv6 for consistent ordering across all rows
  items.sort((a, b) => (a.label === "IPv4" ? 0 : 1) - (b.label === "IPv4" ? 0 : 1));
  return items;
};

const parseTags = (tags) => {
  if (Array.isArray(tags)) return tags;
  if (typeof tags === "string") {
    try {
      return JSON.parse(tags);
    } catch {
      return [];
    }
  }
  return [];
};

const fetchNodes = async () => {
  try {
    await nodeStore.fetchNodes({
      limit: pagination.pageSize,
      offset: (pagination.page - 1) * pagination.pageSize,
      resolve_ips: true,
      include_regions: true,
      status: nodeStore.filters.status || undefined,
      region: nodeStore.filters.region || undefined,
      search: normalizeText(nodeStore.filters.search) || undefined,
    });
  } catch (e) {
    ElMessage.error(e.message || "获取节点列表失败");
  }
};

const debouncedSearchNodes = debounce(async () => {
  await handleFilterChange();
}, 300);

const handleFilterChange = async () => {
  debouncedSearchNodes.cancel();
  pagination.page = 1;
  await fetchNodes();
};

const resetFilters = async () => {
  nodeStore.clearFilters();
  trafficStateFilter.value = "";
  await handleFilterChange();
};

const handleSizeChange = async (pageSize) => {
  pagination.page = 1;
  pagination.pageSize = pageSize;
  await fetchNodes();
};

const showCreateDialog = () => {
  router.push("/admin/nodes/new");
};

const openNodeOperations = (node) => {
  router.push(`/admin/nodes/${node.id}/operations`);
};

const editNode = (node) => {
  router.push(`/admin/nodes/${node.id}/edit`);
};

const submitForm = async () => {
  await formRef.value.validate();

  if (form.tls_enabled && !normalizeText(form.tls_domain)) {
    ElMessage.error("启用 TLS 时请输入 TLS 域名");
    return;
  }

  submitting.value = true;

  try {
    const ipWhitelist = form.ip_whitelist_str
      .split("\n")
      .map((s) => s.trim())
      .filter(Boolean);
    const data = {
      name: form.name,
      region: form.region,
      weight: form.weight,
      max_users: form.max_users,
      tags: form.tags,
      ip_whitelist: ipWhitelist,
      tls_enabled: form.tls_enabled,
      tls_domain: normalizeText(form.tls_domain).toLowerCase(),
      certificate_id: form.certificate_id || null,
    };

    // 如果是编辑模式
    if (isEdit.value) {
      // 编辑时需要地址和端口
      data.address = form.address;
      data.port = form.port;
      await nodeStore.updateNode(form.id, data);
      ElMessage.success("更新成功");
      dialogVisible.value = false;
      fetchNodes();
      return;
    }

    // 创建模式 - 如果选择自动安装
    if (form.installMethod === "auto") {
      // 使用 SSH 地址作为节点地址
      data.address = form.ssh_host;
      data.port = form.port || 18443; // Agent 默认端口

      // 添加 SSH 配置
      data.ssh = {
        host: form.ssh_host,
        port: form.ssh_port,
        username: form.ssh_username,
      };
      if (normalizeText(form.panel_url)) {
        data.ssh.panel_url = normalizeText(form.panel_url);
      }

      if (form.ssh_auth_method === "password") {
        data.ssh.password = form.ssh_password;
      } else {
        data.ssh.private_key = form.ssh_private_key;
      }

      dialogVisible.value = false;

      try {
        const result = await nodeStore.createNode(data);

        if (result.installing) {
          deployProgressDialogVisible.value = true;
          resetDeployProgress();
          deployStatusMessage.value =
            result.message || "节点创建成功，后台自动安装已开始";
          ElMessage.success(deployStatusMessage.value);
          fetchNodes();
          await pollInstallStatus(result.id);
        } else if (result.install_result) {
          deployProgressDialogVisible.value = true;
          deploySteps.value = result.install_result.steps || [];
          deployStepActive.value = deploySteps.value.findIndex(
            (s) =>
              (typeof s === "object" && s.status === "running") ||
              (typeof s === "object" && s.status === "failed"),
          );
          if (deployStepActive.value === -1) {
            deployStepActive.value = result.install_result.success
              ? deploySteps.value.length
              : 0;
          }
          deployLogs.value = result.install_result.logs || "";
          deployResult.value = result.install_result;

          if (result.install_result.success) {
            ElMessage.success("节点创建并安装成功");
            fetchNodes();
          } else {
            ElMessage.error(result.install_result.message || "安装失败");
          }
        } else {
          ElMessage.success("节点创建成功");
          fetchNodes();
        }
      } catch (e) {
        ElMessage.error(e.message || "创建失败");
      }
    } else {
      // 手动安装模式 - 需要用户提供地址和端口
      if (!form.address) {
        ElMessage.warning("手动安装模式需要填写节点地址");
        return;
      }
      data.address = form.address;
      data.port = form.port;

      await nodeStore.createNode(data);
      ElMessage.success("节点创建成功，请手动安装 Agent");
      dialogVisible.value = false;
      fetchNodes();
    }
  } catch (e) {
    ElMessage.error(e.message || "操作失败");
  } finally {
    submitting.value = false;
  }
};

const deleteNode = async (node) => {
  try {
    await ElMessageBox.confirm(
      `确定要删除节点 "${node.name}" 吗？该节点及其代理将被删除，用户优先迁移到其他可用节点；无可用节点时解除分配，保留用户账号。`,
      "删除确认",
      { type: "warning" },
    );
  } catch {
    return;
  }
  try {
    await nodeStore.deleteNode(node.id);
    ElMessage.success("删除成功");
    if (nodeStore.nodes.length === 0 && pagination.page > 1) pagination.page--;
    fetchNodes();
  } catch (e) {
    ElMessage.error(e.message || "删除失败");
  }
};

const viewNodeDetail = async (node) => {
  router.push(`/admin/nodes/${node.id}`);
};

const handleNodeCommand = (command, node) => {
  if (command === "deploy") {
    showDeployDialog(node);
    return;
  }

  if (command === "operations") {
    openNodeOperations(node);
    return;
  }

  if (command === "edit") {
    editNode(node);
    return;
  }

  if (command === "token") {
    openTokenDialog(node);
    return;
  }

  if (command === "script") {
    downloadDeployScript(node);
    return;
  }

  if (command === "progress") {
    viewInstallStatus(node);
    return;
  }

  if (command === "delete") {
    deleteNode(node);
  }
};

const addTag = () => {
  if (newTag.value.trim() && !form.tags.includes(newTag.value.trim())) {
    form.tags.push(newTag.value.trim());
  }
  newTag.value = "";
  showTagInput.value = false;
};

const removeTag = (index) => {
  form.tags.splice(index, 1);
};

const showDeployDialog = (node) => {
  deployDialogRevision++;
  currentNode.value = node;
  Object.assign(deployForm, {
    host: node.address,
    port: 22,
    username: "root",
    authMethod: "password",
    password: "",
    privateKey: "",
  });
  deployToNodeDialogVisible.value = true;
};

const viewInstallStatus = async (node) => {
  currentNode.value = node;
  deployProgressDialogVisible.value = true;
  resetDeployProgress();
  deployProgressState.value = "loading";
  const request = installStatusRequest;

  try {
    const status = await nodesApi.getInstallStatus(node.id);
    if (request !== installStatusRequest) return;
    applyInstallStatus(status);
    if (installInProgress.value) {
      await pollInstallStatus(node.id);
    }
  } catch (e) {
    if (request !== installStatusRequest) return;
    deployProgressState.value = "failed";
    deployResult.value = {
      success: false,
      message: extractErrorMessage(e) || "获取安装状态失败",
    };
  }
};

const submitDeploy = async () => {
  const nodeId = currentNode.value?.id;
  if (deploying.value || !nodeId || !deployToNodeDialogVisible.value) return;
  const revision = deployDialogRevision;
  deploying.value = true;

  try {
    const valid = await deployFormRef.value.validate().then(() => true).catch(() => false);
    if (!valid || revision !== deployDialogRevision || currentNode.value?.id !== nodeId) return;

    const deployData = {
      host: deployForm.host,
      port: deployForm.port,
      username: deployForm.username,
    };

    if (deployForm.authMethod === "password") {
      deployData.password = deployForm.password;
    } else {
      deployData.private_key = deployForm.privateKey;
    }

    // 显示部署进度对话框
    deployToNodeDialogVisible.value = false;
    deployProgressDialogVisible.value = true;
    resetDeployProgress();
    deployProgressState.value = "running";
    const request = installStatusRequest;

    const result = await nodesApi.deployAgent(nodeId, deployData);
    if (request !== installStatusRequest) return;
    applyInstallStatus(result);
    await pollInstallStatus(nodeId);
  } catch (e) {
    if (deployProgressDialogVisible.value) {
      deployProgressState.value = "failed";
      deployResult.value = { success: false, message: extractErrorMessage(e) || "提交部署任务失败" };
    }
  } finally {
    deploying.value = false;
  }
};

const closeDeployProgress = () => {
  deployProgressDialogVisible.value = false;
};

const copyDeployLogs = async () => {
  try {
    await copyText(deployLogs.value);
    ElMessage.success("已复制到剪贴板");
  } catch (error) {
    ElMessage.error(extractErrorMessage(error) || "复制失败");
  }
};

const downloadDeployScript = async (node) => {
  try {
    const blob = await nodesApi.getDeployScript(node.id);

    // 创建下载链接
    const url = window.URL.createObjectURL(blob);
    const link = document.createElement("a");
    link.href = url;
    link.download = `install-agent-${node.name}.sh`;
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    window.URL.revokeObjectURL(url);

    ElMessage.success("部署脚本已下载");
  } catch (e) {
    ElMessage.error(extractErrorMessage(e) || "下载失败");
  }
};

const testSSHConnection = async () => {
  // 验证必填字段
  if (!form.ssh_host) {
    ElMessage.error("请输入服务器地址");
    return;
  }
  if (form.ssh_auth_method === "password" && !form.ssh_password) {
    ElMessage.error("请输入 SSH 密码");
    return;
  }
  if (form.ssh_auth_method === "key" && !form.ssh_private_key) {
    ElMessage.error("请输入 SSH 私钥");
    return;
  }

  testingConnection.value = true;
  connectionTestResult.value = null;

  try {
    const res = await nodesApi.testConnection({
      host: form.ssh_host,
      port: form.ssh_port,
      username: form.ssh_username,
      password: form.ssh_auth_method === "password" ? form.ssh_password : "",
      private_key: form.ssh_auth_method === "key" ? form.ssh_private_key : "",
    });

    connectionTestResult.value = {
      success: res.success,
      message: res.success ? "SSH 连接测试成功" : extractErrorMessage(res?.message) || "SSH 连接失败",
    };

    if (res.success) {
      ElMessage.success("SSH 连接测试成功");
    } else {
      ElMessage.error(extractErrorMessage(res?.message) || "SSH 连接失败");
    }
  } catch (e) {
    connectionTestResult.value = {
      success: false,
      message: extractErrorMessage(e) || "SSH 连接测试失败",
    };
    ElMessage.error(extractErrorMessage(e) || "SSH 连接测试失败");
  } finally {
    testingConnection.value = false;
  }
};

onMounted(async () => {
  await Promise.all([fetchNodes(), fetchCertificates()]);
});

watch(
  () => nodeStore.filters.search,
  () => {
    debouncedSearchNodes();
  },
);

watch(deployProgressDialogVisible, (visible) => {
  if (!visible) resetDeployProgress();
}, { flush: "sync" });

watch(deployToNodeDialogVisible, (visible) => {
  if (!visible) deployDialogRevision++;
}, { flush: "sync" });

onUnmounted(() => {
  deployDialogRevision++;
  debouncedSearchNodes.cancel?.();
  clearInstallStatusPolling();
});
</script>

<style scoped>
.admin-nodes-page {
  padding: 20px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
  margin-bottom: 20px;
}

.pagination-container {
  margin-top: 20px;
  display: flex;
  justify-content: flex-end;
}

.nodes-table {
  width: 100%;
  min-width: 1120px;
}

.toolbar-main {
  display: flex;
  flex: 1 1 36rem;
  min-width: 0;
  flex-direction: column;
  gap: 14px;
}

.toolbar-copy {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.toolbar-title {
  font-size: 15px;
  font-weight: 700;
  color: var(--el-text-color-primary);
}

.toolbar-description {
  font-size: 12px;
  line-height: 1.6;
  color: var(--el-text-color-secondary);
}

.node-filters {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  align-items: center;
}

.node-filter-search {
  flex: 2 1 11rem;
}

.node-filters :deep(.el-select) {
  flex: 1 1 6rem;
  min-width: 0;
}

.toolbar-side {
  display: flex;
  min-width: 260px;
  flex-direction: column;
  align-items: flex-end;
  gap: 12px;
}

.toolbar-summary {
  font-size: 13px;
  line-height: 1.6;
  text-align: right;
  color: var(--el-text-color-secondary);
}

.toolbar-chip-row {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  gap: 8px;
}

.toolbar-chip {
  display: inline-flex;
  align-items: center;
  min-height: 28px;
  padding: 0 12px;
  border-radius: 999px;
  background: var(--el-fill-color-light);
  font-size: 12px;
  font-weight: 600;
  color: var(--el-text-color-regular);
}

.toolbar-chip--primary {
  color: var(--el-color-primary-dark-2);
  background: var(--el-color-primary-light-9);
}

.node-address {
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  padding: 6px 10px;
  border-radius: 12px;
  background: rgba(37, 99, 235, 0.08);
  color: #1d4ed8;
  font-size: 12px;
  font-weight: 700;
  line-height: 1.4;
  word-break: break-all;
}

.node-ips {
  display: flex;
  flex-direction: column;
  gap: 4px;
  color: var(--el-text-color-regular);
  font-size: 12px;
}

.node-ip-row {
  display: flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}

.node-ip-tag {
  flex-shrink: 0;
  min-width: 38px;
  padding: 1px 6px;
  border-radius: 6px;
  background: var(--el-fill-color-light, #f3f4f6);
  color: var(--el-text-color-secondary);
  font-size: 11px;
  font-weight: 600;
  line-height: 1.4;
  text-align: center;
  white-space: nowrap;
}

.node-ip-tag.is-ipv4 {
  background: rgba(59, 130, 246, 0.1);
  color: #2563eb;
}

.node-ip-tag.is-ipv6 {
  background: rgba(16, 185, 129, 0.12);
  color: #047857;
}

:global(html.dark) .node-ip-tag.is-ipv4 {
  background: rgba(59, 130, 246, 0.18);
  color: #93c5fd;
}

:global(html.dark) .node-ip-tag.is-ipv6 {
  background: rgba(16, 185, 129, 0.18);
  color: #6ee7b7;
}

.node-ips code {
  min-width: 0;
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  line-height: 1.4;
  overflow-wrap: anywhere;
  word-break: break-all;
}

.node-quality-pill {
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  padding: 2px 8px;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  line-height: 1.4;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.node-quality-pill.is-low {
  background: rgba(16, 185, 129, 0.12);
  color: #047857;
}

.node-quality-pill:is(.is-medium, .is-mixed) {
  background: rgba(245, 158, 11, 0.14);
  color: #b45309;
}

.node-quality-pill.is-high {
  background: rgba(239, 68, 68, 0.12);
  color: #b91c1c;
}

.node-quality-pill.is-unknown {
  background: var(--el-fill-color-light);
  color: var(--el-text-color-secondary);
}

html.dark .node-quality-pill.is-low {
  background: rgba(16, 185, 129, 0.2);
  color: #6ee7b7;
}

html.dark .node-quality-pill:is(.is-medium, .is-mixed) {
  background: rgba(245, 158, 11, 0.2);
  color: #fcd34d;
}

html.dark .node-quality-pill.is-high {
  background: rgba(239, 68, 68, 0.2);
  color: #fca5a5;
}

.page-actions {
  display: flex;
  gap: 12px;
}

.page-subtitle {
  margin: 8px 0 0;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
}

.admin-nodes-page :deep(.nodes-table td.el-table__cell),
.admin-nodes-page :deep(.nodes-table th.el-table__cell) {
  vertical-align: middle !important;
}

.admin-nodes-page :deep(.nodes-table .el-table__header-wrapper .cell) {
  display: flex;
  align-items: center;
  min-height: 52px;
}

.admin-nodes-page
  :deep(.nodes-table .el-table__body td.el-table__cell > .cell) {
  display: flex;
  align-items: center;
  min-height: 100%;
  padding-top: 14px;
  padding-bottom: 14px;
}

.admin-nodes-page :deep(.nodes-table .entity-cell),
.admin-nodes-page :deep(.nodes-table .stack-cell),
.admin-nodes-page :deep(.nodes-table .operation-btns) {
  width: 100%;
}

.admin-nodes-page :deep(.nodes-table .entity-cell),
.admin-nodes-page :deep(.nodes-table .stack-cell) {
  justify-content: center;
}

.admin-nodes-page :deep(.nodes-table .operation-btns) {
  align-items: center;
  gap: 8px;
  min-height: 100%;
}

.admin-nodes-page :deep(.row-action) {
  min-width: 54px;
}

.admin-nodes-page :deep(.row-action--more) {
  min-width: 0;
  width: 28px;
  height: 28px;
  padding: 0;
}

.admin-nodes-page :deep(.row-action--primary) {
  background: #eff6ff;
}

.overview-value.is-danger {
  color: var(--el-color-danger);
}

.metric-subtle {
  font-size: 12px;
  line-height: 1.5;
  color: var(--el-text-color-secondary);
}

.toolbar-chip--button {
  border: none;
  cursor: pointer;
}

.toolbar-chip--warning {
  color: var(--el-color-warning-dark-2);
  background: color-mix(in srgb, var(--el-color-warning) 12%, white);
}

.toolbar-chip--danger {
  color: var(--el-color-danger);
  background: color-mix(in srgb, var(--el-color-danger) 12%, white);
}

.traffic-workspace {
  margin: 18px 0;
  padding: 18px;
  border: 1px solid var(--el-border-color-light);
  border-radius: 18px;
  background: linear-gradient(180deg, var(--el-fill-color-extra-light), var(--el-bg-color));
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.traffic-workspace__header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
}

.traffic-risk-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(260px, 1fr));
  gap: 14px;
}

.traffic-risk-card {
  padding: 16px;
  border-radius: 16px;
  border: 1px solid var(--el-border-color-lighter);
  background: var(--el-bg-color-overlay);
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.traffic-risk-card__top,
.traffic-risk-card__summary,
.traffic-risk-card__meta,
.traffic-risk-card__actions {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
}

.traffic-risk-card__top {
  align-items: flex-start;
}

.traffic-risk-card__title {
  font-size: 15px;
  font-weight: 600;
  color: var(--el-text-color-primary);
}

.traffic-risk-card__summary {
  font-size: 13px;
  font-weight: 500;
  color: var(--el-text-color-primary);
}

.traffic-risk-card__meta {
  align-items: flex-start;
  font-size: 12px;
  line-height: 1.5;
  color: var(--el-text-color-secondary);
}

.traffic-risk-card__actions {
  justify-content: flex-end;
}

.form-tip {
  margin-left: 12px;
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.token-dialog-content {
  padding: 10px 0;
}

.token-info {
  display: flex;
  margin-bottom: 16px;
}

.token-label {
  width: 100px;
  color: var(--el-text-color-secondary);
}

.token-value {
  flex: 1;
}

.token-text {
  display: flex;
  align-items: center;
  gap: 8px;
  font-family: monospace;
}

.token-actions {
  display: flex;
  gap: 12px;
  margin-top: 20px;
}

.new-token-alert {
  margin-top: 20px;
}

.new-token-text {
  font-family: monospace;
  word-break: break-all;
  margin-top: 8px;
  padding: 8px;
  background: var(--el-fill-color-light);
  border-radius: 4px;
}

.node-detail {
  padding: 10px 0;
}

.detail-tags {
  margin-top: 16px;
  display: flex;
  align-items: center;
}

.tags-label {
  margin-right: 12px;
  color: var(--el-text-color-secondary);
}

.deploy-progress {
  padding: 20px 0;
}

.deploy-loading {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 60px 20px;
  color: var(--el-text-color-secondary);
}

.deploy-logs {
  margin-top: 30px;
  border: 1px solid var(--el-border-color);
  border-radius: 4px;
  overflow: hidden;
}

.logs-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 12px 16px;
  background: var(--el-fill-color-light);
  border-bottom: 1px solid var(--el-border-color);
  font-weight: 500;
}

.logs-content {
  padding: 16px;
  margin: 0;
  max-height: 400px;
  overflow-y: auto;
  background: var(--el-bg-color);
  font-family: "Courier New", Courier, monospace;
  font-size: 13px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-wrap: break-word;
}

.form-tip-inline {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  margin-top: 6px;
  line-height: 1.5;
}

.certificate-tip {
  margin-top: 8px;
  font-size: 12px;
  color: var(--el-color-primary);
}

@media (max-width: 768px) {
  .admin-nodes-page {
    padding: 12px;
  }

  .overview-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .nodes-table {
    min-width: 760px;
  }

  .page-header {
    flex-direction: column;
  }

  .toolbar-main {
    flex-basis: 100%;
  }

  .node-filters {
    display: grid;
    grid-template-columns: minmax(0, 1fr);
  }

  .toolbar-side {
    min-width: 0;
    align-items: flex-start;
  }

  .toolbar-summary {
    text-align: left;
  }

  .toolbar-chip-row {
    justify-content: flex-start;
  }

  .traffic-workspace__header,
  .traffic-risk-card__top,
  .traffic-risk-card__summary,
  .traffic-risk-card__meta,
  .traffic-risk-card__actions {
    flex-direction: column;
    align-items: flex-start;
  }

  .traffic-risk-card__actions {
    width: 100%;
  }

  .page-actions {
    width: 100%;
  }

  .page-actions :deep(.el-button) {
    flex: 1;
  }

  .card-header {
    flex-direction: column;
    align-items: flex-start;
  }
}

/* ── dark mode ── */
:global(.dark) .node-address {
  color: #93c5fd;
  background: rgba(59, 130, 246, 0.14);
}

:global(.dark) .toolbar-chip {
  background: rgba(100, 116, 139, 0.18);
  color: #94a3b8;
}

:global(.dark) .toolbar-chip--primary {
  color: #93c5fd;
  background: rgba(59, 130, 246, 0.16);
}

:global(.dark) .admin-nodes-page :deep(.row-action--primary) {
  background: rgba(59, 130, 246, 0.14);
}
</style>
