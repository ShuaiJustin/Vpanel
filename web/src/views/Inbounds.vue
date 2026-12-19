<template>
  <div class="inbounds-page">
    
    <AdminStickyChrome>
      <div class="page-header">
            <div class="page-heading">
              <div class="title">
                代理服务
              </div>
              <div class="page-subtitle">
                每 5 分钟从面板发起代理请求，显示请求总耗时。超过 12 分钟的结果标为过期。
              </div>
            </div>
            <div class="header-actions">
              <el-button v-if="canViewSystem" @click="configPreviewVisible = true">
                生成配置预览
              </el-button>
              <el-button v-if="canManageAutoProxy" @click="openAutoProxyDialog">
                <el-icon class="el-icon--left">
                  <Setting />
                </el-icon>
                自动生成协议
              </el-button>
              <el-button
                type="primary"
                class="add-btn"
                v-if="canManageProxies"
                @click="openAddInboundDialog"
              >
                <el-icon class="el-icon--left">
                  <Plus />
                </el-icon> 添加代理
              </el-button>
            </div>
          </div>

          <div class="overview-strip">
            <div class="overview-card">
              <span class="overview-label">当前匹配</span>
              <strong class="overview-value">{{ loading || loadFailed ? "—" : filteredInbounds.length }}</strong>
            </div>
            <div class="overview-card">
              <span class="overview-label">实测正常</span>
              <strong class="overview-value is-success">{{ loading || loadFailed ? "—" : healthyCount }}</strong>
            </div>
            <div class="overview-card">
              <span class="overview-label">需要关注</span>
              <strong class="overview-value is-danger">{{ loading || loadFailed ? "—" : attentionCount }}</strong>
            </div>
            <div class="overview-card">
              <span class="overview-label">已停用</span>
              <strong class="overview-value">{{ loading || loadFailed ? "—" : disabledInboundCount }}</strong>
            </div>
          </div>

          <div class="toolbar-card">
            <div class="toolbar-filters">
              <el-input
                v-model="filters.keyword"
                clearable
                class="toolbar-search"
                placeholder="搜索名称、节点、地址或端口"
              />
              <el-select
                v-model="filters.nodeId"
                clearable
                filterable
                placeholder="部署节点"
              >
                <el-option
                  label="未绑定节点"
                  value="__none__"
                />
                <el-option
                  v-for="node in nodeList"
                  :key="node.id"
                  :label="node.name"
                  :value="String(node.id)"
                />
              </el-select>
              <el-select
                v-model="filters.owner"
                clearable
                placeholder="代理归属"
              >
                <el-option
                  label="共享代理"
                  value="shared"
                />
                <el-option
                  label="自动分配"
                  value="auto"
                />
                <el-option
                  label="用户专属"
                  value="user"
                />
              </el-select>
              <el-select
                v-model="filters.protocol"
                clearable
                placeholder="协议类型"
              >
                <el-option
                  v-for="option in protocolOptions"
                  :key="option.value"
                  :label="option.label"
                  :value="option.value"
                />
              </el-select>
              <el-select
                v-model="filters.status"
                clearable
                placeholder="运行状态"
              >
                <el-option v-for="(name,key) in healthLabels" :key="key" :value="key" :label="name" />
              </el-select>
              <el-button @click="resetFilters">
                重置
              </el-button>
              <el-button @click="refreshAll">
                刷新
              </el-button>
            </div>
            <div class="toolbar-actions">
              <span class="toolbar-summary">
                共 {{ loading || loadFailed ? "—" : total }} 条，已选 {{ selectedInboundIds.length }} 条
              </span>
              <el-button
                class="toolbar-batch-btn toolbar-batch-btn--success"
                :disabled="!selectedInboundIds.length"
                :loading="batchLoading === 'enable'"
                v-if="canManageProxies"
                @click="runBatchOperation('enable')"
              >
                批量启用
              </el-button>
              <el-button
                class="toolbar-batch-btn toolbar-batch-btn--warning"
                :disabled="!selectedInboundIds.length"
                :loading="batchLoading === 'disable'"
                v-if="canManageProxies"
                @click="runBatchOperation('disable')"
              >
                批量停用
              </el-button>
              <el-button
                class="toolbar-batch-btn toolbar-batch-btn--danger"
                :disabled="!selectedInboundIds.length"
                :loading="batchLoading === 'delete'"
                v-if="canManageProxies"
                @click="runBatchOperation('delete')"
              >
                批量删除
              </el-button>
            </div>
          </div>
    </AdminStickyChrome>
    <div class="admin-page-body">

    <el-dialog
      :append-to-body="compact"
      v-model="autoProxyDialogVisible"
      title="默认自动生成协议"
      width="520px"
      :close-on-click-modal="false"
    >
      <el-form
        label-width="92px"
        class="auto-proxy-form"
      >
        <el-form-item label="优先级">
          <div
            v-loading="autoProxySettingsLoading"
            class="auto-proxy-priority"
          >
            <div
              v-for="(protocol, index) in autoProxySettings.protocolPriority"
              :key="index"
              class="priority-row"
            >
              <span class="priority-index">第 {{ index + 1 }} 优先</span>
              <el-select
                v-model="autoProxySettings.protocolPriority[index]"
                class="priority-select"
                :disabled="autoProxySettingsLoading || autoProxySettingsSaving"
                @change="ensureAutoProxyPriority"
              >
                <el-option
                  v-for="option in autoProxyProtocolOptions"
                  :key="option.value"
                  :label="option.label"
                  :value="option.value"
                />
              </el-select>
            </div>
          </div>
          <div class="form-tips">
            新用户或重建自动代理时按这个顺序选择协议；节点只配置单一协议时仍使用该协议。
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <div class="dialog-footer">
          <el-button @click="autoProxyDialogVisible = false">
            取消
          </el-button>
          <el-button
            type="primary"
            :loading="autoProxySettingsSaving"
            @click="saveAutoProxySettings"
          >
            保存
          </el-button>
        </div>
      </template>
    </el-dialog>

    <el-alert v-if="loadFailed" type="error" :closable="false" title="代理列表加载失败，请刷新重试" />
    <el-table
      ref="inboundsTableRef"
      v-loading="loading"
      :data="paginatedInbounds"
      border
      stripe
      class="inbounds-table"
      row-key="id"
      :empty-text="loading ? '加载中…' : loadFailed ? '数据暂不可用' : filteredInbounds.length ? '当前页暂无数据' : (hasActiveFilters ? '暂无匹配的代理服务' : '暂无代理服务')"
      @selection-change="handleSelectionChange"
    >
      <el-table-column
        v-if="canManageProxies"
        type="selection"
        width="48"
        reserve-selection
      />
      <el-table-column
        label="代理服务"
        :min-width="compact ? 220 : 300"
      >
        <template #default="{ row }">
          <div class="service-cell">
            <div class="service-cell__header">
              <span
                class="service-name"
                :title="getInboundName(row)"
              >{{ getInboundName(row) }}</span>
              <span :class="['protocol-tag', normalizeProtocol(row.protocol)]">
                {{ formatProtocolLabel(row.protocol) }}
              </span>
            </div>
            <div class="service-cell__meta">
              <span>节点：{{ getInboundNodeLabel(row) }}</span>
              <el-tag v-if="row.node_id" size="small" :type="getNodeSyncStatusType(getInboundNode(row)?.sync_status)">
                {{ getNodeSyncStatusText(getInboundNode(row)?.sync_status) }}
              </el-tag>
              <el-tag v-if="getInboundNode(row)?.ipv6_address" size="small" type="info" effect="plain">
                双栈 IPv6
              </el-tag>
              <span>端口：{{ row.port || '-' }}</span>
              <el-tag v-if="row.probe?.primary" size="small" type="info">{{ primaryLabel(row) }}</el-tag>
              <el-tag size="small" :type="getInboundOwnerTagType(row)" effect="plain">
                {{ getInboundOwnerLabel(row) }}
              </el-tag>
              <el-popover
                trigger="click"
                width="220"
                @show="loadProxyStats(row.id)"
              >
                <template #reference>
                  <el-button link type="primary" size="small">
                    流量统计
                  </el-button>
                </template>
                <div v-if="proxyStatsLoading[row.id]" style="font-size: 12px; color: var(--el-text-color-secondary)">
                  加载中...
                </div>
                <div v-else-if="proxyStatsMap[row.id]" style="font-size: 12px; line-height: 1.8">
                  <div>上传：{{ formatTraffic(proxyStatsMap[row.id].upload) }}</div>
                  <div>下载：{{ formatTraffic(proxyStatsMap[row.id].download) }}</div>
                  <div>总计：{{ formatTraffic(proxyStatsMap[row.id].total) }}</div>
                </div>
                <div v-else style="font-size: 12px; color: var(--el-text-color-secondary)">
                  暂无流量记录
                </div>
              </el-popover>
            </div>
            <div
              v-if="getInboundServerDisplay(row)"
              class="service-cell__server"
              :title="getInboundServerDisplay(row)"
            >
              分享地址：{{ getInboundServerDisplay(row) }}
            </div>
          </div>
        </template>
      </el-table-column>

      <el-table-column
        label="生命周期"
        min-width="240"
      >
        <template #default="{ row }">
          <div class="detail-cell">
            <div class="detail-item">
              <span class="detail-label">创建时间</span>
              <span class="detail-value">{{ row.created_at_display || '-' }}</span>
            </div>
            <div class="detail-item">
              <span class="detail-label">到期时间</span>
              <span class="detail-value">{{ row.expires_at_display || '未设置' }}</span>
            </div>
            <div
              v-if="row.expiry_source_label"
              class="detail-tags"
            >
              <el-tag
                size="small"
                effect="plain"
              >
                {{ row.expiry_source_label }}
              </el-tag>
            </div>
          </div>
        </template>
      </el-table-column>

      <el-table-column
        label="限制与状态"
        min-width="220"
      >
        <template #default="{ row }">
          <div class="detail-cell">
            <div class="detail-item">
              <span class="detail-label">流量限制</span>
              <span class="detail-value">{{ row.traffic_limit_display || '不限制' }}</span>
            </div>
            <div class="detail-item detail-item--status">
              <span class="detail-label">运行状态</span>
              <el-tag :type="healthType(row)">{{ healthLabels[healthOf(row)] }}</el-tag>
            </div>
            <div v-if="row.probe" class="probe-report">
              <span v-for="line in probeLines(row)" :key="line">{{ line }}</span>
              <small>检测于 {{ formatDateTime(row.probe.checked_at) }}</small>
            </div>
            <div
              v-if="row.traffic_limit_source_label"
              class="detail-tags"
            >
              <el-tag
                size="small"
                effect="plain"
                type="warning"
              >
                {{ row.traffic_limit_source_label }}
              </el-tag>
            </div>
          </div>
        </template>
      </el-table-column>

      <el-table-column
        label="操作"
        width="196"
        align="right"
      >
        <template #default="{ row }">
          <div class="action-owner">{{ getInboundNodeLabel(row) }} · #{{ row.id }}</div>
          <div class="operation-btns">
            <el-button
              size="small"
              class="row-action row-action--primary"
              @click="copyLink(row)"
            >
              链接
            </el-button>

            <el-button
              size="small"
              class="row-action"
              :class="row.enable ? 'row-action--warning' : 'row-action--success'"
              v-if="canManageProxies"
              @click="toggleStatus(row)"
            >
              {{ row.enable ? '停用' : '启用' }}
            </el-button>

            <el-dropdown
              trigger="click"
              @command="(command) => handleRowCommand(command, row)"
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
                  <el-dropdown-item command="qr">
                    二维码
                  </el-dropdown-item>
                  <el-dropdown-item v-if="canManageProxies" command="edit">
                    编辑
                  </el-dropdown-item>
                  <el-dropdown-item
                    v-if="canManageProxies"
                    command="delete"
                    divided
                  >
                    删除
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <!-- 分页控件 -->
    <div class="pagination-container">
      <el-pagination
        v-model:current-page="currentPage"
        v-model:page-size="pageSize"
        :page-sizes="[10, 20, 50, 100]"
        :layout="compact ? 'prev, pager, next' : 'total, sizes, prev, pager, next, jumper'" :pager-count="5"
        :total="filteredInbounds.length"
        @size-change="handleSizeChange"
        @current-change="handleCurrentChange"
      />
    </div>

    <!-- 添加入站对话框 -->
    <el-dialog
      :append-to-body="compact"
      v-model="addInboundDialogVisible"
      :title="dialogMode === 'edit' ? '编辑协议' : '添加协议'"
      width="560px"
      destroy-on-close
      :close-on-click-modal="false"
    >
      <el-form
        ref="inboundFormRef"
        v-loading="dialogLoading"
        :model="inboundForm"
        :rules="rules"
        label-width="100px"
        label-position="left"
      >
        <el-form-item
          label="协议"
          prop="protocol"
        >
          <el-select
            v-model="inboundForm.protocol"
            style="width: 100%"
            :disabled="dialogMode === 'edit'"
          >
            <el-option
              v-for="option in protocolOptions"
              :key="option.value"
              :label="isProtocolEnabledInSettings(option.value) ? option.label : `${option.label}（已在系统设置中禁用）`"
              :value="option.value"
              :disabled="dialogMode === 'add' && !isProtocolEnabledInSettings(option.value)"
            />
          </el-select>
        </el-form-item>
        
        <el-form-item
          label="备注"
          prop="remark"
        >
          <el-input
            v-model="inboundForm.remark"
            placeholder="请输入备注"
          />
        </el-form-item>
        
        <el-form-item
          label="部署节点"
          prop="node_id"
        >
          <el-select 
            v-model="inboundForm.node_id"
            popper-class="inbound-node-options"
            placeholder="选择节点" 
            clearable
            filterable
            style="width: 100%"
          >
            <el-option 
              v-for="node in nodeList" 
              :key="node.id" 
              :label="node.name" 
              :value="node.id"
            >
              <span>{{ node.name }}</span>
              <span class="inbound-node-meta">
                {{ node.access_domain || node.address }}{{ node.ipv6_address ? ' · 双栈' : '' }} · {{ node.status === 'online' ? '在线' : '离线' }}
              </span>
            </el-option>
          </el-select>
          <div class="form-tip">
            建议绑定到具体在线节点；选择节点时会自动带入该节点已配置的 TLS 域名。
          </div>
        </el-form-item>
        
        <el-form-item
          label="IP监听"
          prop="listen"
        >
          <el-input
            v-model="inboundForm.listen"
            placeholder="留空使用默认地址"
          />
          <div class="form-tip">
            双栈和 IPv6 节点默认监听 ::，IPv4 节点默认监听 0.0.0.0。
          </div>
        </el-form-item>
        
        <el-form-item
          label="端口"
          prop="port"
        >
          <el-input-number 
            v-model="inboundForm.port" 
            :min="1" 
            :max="65535" 
            style="width: 100%" 
            controls-position="right"
          />
          <el-button 
            size="small" 
            type="primary" 
            style="margin-left: 10px" 
            @click="inboundForm.port = generateRandomPort()"
          >
            随机端口
          </el-button>
        </el-form-item>
        
        <!-- VMess 特有设置 -->
        <template v-if="inboundForm.protocol === 'vmess'">
          <el-form-item
            label="用户ID"
            prop="vmess_id"
          >
            <el-input
              v-model="inboundForm.vmess_id"
              placeholder="UUID格式"
            />
            <el-button 
              size="small" 
              type="primary" 
              style="margin-left: 10px" 
              @click="inboundForm.vmess_id = generateUUID()"
            >
              随机UUID
            </el-button>
          </el-form-item>
          
          <el-form-item
            label="额外ID"
            prop="vmess_aid"
          >
            <el-input-number 
              v-model="inboundForm.vmess_aid" 
              :min="0" 
              :max="65535" 
              style="width: 100%" 
              controls-position="right"
            />
          </el-form-item>
        </template>
        
        <!-- VLESS 特有设置 -->
        <template v-if="inboundForm.protocol === 'vless'">
          <el-form-item
            label="用户ID"
            prop="vless_id"
          >
            <el-input
              v-model="inboundForm.vless_id"
              placeholder="UUID格式"
            />
            <el-button 
              size="small" 
              type="primary" 
              style="margin-left: 10px" 
              @click="inboundForm.vless_id = generateUUID()"
            >
              随机UUID
            </el-button>
          </el-form-item>
          
          <el-form-item
            label="流控"
            prop="vless_flow"
          >
            <el-select
              v-model="inboundForm.vless_flow"
              style="width: 100%"
            >
              <el-option
                label="无流控"
                value="none"
              />
              <el-option
                label="xtls-rprx-vision"
                value="xtls-rprx-vision"
              />
              <el-option
                label="xtls-rprx-vision-udp443"
                value="xtls-rprx-vision-udp443"
              />
            </el-select>
            <div class="form-tip">
              VLESS 的 XTLS/Vision 由这里的流控值决定；下方 TLS 只负责证书与 SNI。
            </div>
          </el-form-item>
        </template>
        
        <!-- Trojan 特有设置 -->
        <template v-if="inboundForm.protocol === 'trojan'">
          <el-form-item
            label="密码"
            prop="trojan_password"
          >
            <el-input
              v-model="inboundForm.trojan_password"
              placeholder="请输入密码"
            />
            <el-button 
              size="small" 
              type="primary" 
              style="margin-left: 10px" 
              @click="generateRandomPassword()"
            >
              随机密码
            </el-button>
          </el-form-item>
        </template>
        
        <!-- Shadowsocks 特有设置 -->
        <template v-if="inboundForm.protocol === 'shadowsocks'">
          <el-form-item
            label="加密方式"
            prop="ss_method"
          >
            <el-select
              v-model="inboundForm.ss_method"
              style="width: 100%"
            >
              <el-option
                label="2022-blake3-aes-128-gcm（推荐 SS-2022）"
                value="2022-blake3-aes-128-gcm"
              />
              <el-option
                label="2022-blake3-aes-256-gcm（推荐 SS-2022）"
                value="2022-blake3-aes-256-gcm"
              />
              <el-option
                label="2022-blake3-chacha20-poly1305"
                value="2022-blake3-chacha20-poly1305"
              />
              <el-option
                label="aes-256-gcm"
                value="aes-256-gcm"
              />
              <el-option
                label="aes-128-gcm"
                value="aes-128-gcm"
              />
              <el-option
                label="chacha20-ietf-poly1305"
                value="chacha20-ietf-poly1305"
              />
            </el-select>
          </el-form-item>
          
          <el-form-item
            label="密码 / 密钥"
            prop="ss_password"
          >
            <el-input
              v-model="inboundForm.ss_password"
              placeholder="请输入密码（SS-2022 需对应长度的 Base64 密钥）"
            />
            <el-button 
              size="small" 
              type="primary" 
              style="margin-left: 10px" 
              @click="generateRandomPassword()"
            >
              {{ isSS2022Method(inboundForm.ss_method) ? '生成 SS-2022 密钥' : '随机密码' }}
            </el-button>
          </el-form-item>

          <el-form-item
            label="网络"
            prop="network"
          >
            <el-select
              v-model="inboundForm.network"
              style="width: 100%"
            >
              <el-option
                label="TCP+UDP"
                value="tcp,udp"
              />
              <el-option
                label="TCP"
                value="tcp"
              />
              <el-option
                label="UDP"
                value="udp"
              />
            </el-select>
          </el-form-item>
        </template>
        
        <template v-if="inboundForm.protocol !== 'shadowsocks'">
        <el-divider content-position="left">
          传输设置
        </el-divider>
        
        <el-form-item label="传输协议">
          <el-select
            v-model="inboundForm.stream_settings.network"
            style="width: 100%"
          >
            <el-option
              label="TCP"
              value="tcp"
              :disabled="dialogMode === 'add' && !isTransportEnabledInSettings('tcp')"
            />
            <el-option
              label="WebSocket"
              value="ws"
              :disabled="dialogMode === 'add' && !isTransportEnabledInSettings('ws')"
            />
            <el-option
              label="HTTP/2"
              value="http"
              :disabled="dialogMode === 'add' && !isTransportEnabledInSettings('http')"
            />
            <el-option
              label="QUIC"
              value="quic"
              :disabled="dialogMode === 'add' && !isTransportEnabledInSettings('quic')"
            />
            <el-option
              label="gRPC"
              value="grpc"
              :disabled="dialogMode === 'add' && !isTransportEnabledInSettings('grpc')"
            />
          </el-select>
        </el-form-item>
        
        <!-- TCP 设置 -->
        <template v-if="inboundForm.stream_settings.network === 'tcp'">
          <el-form-item label="伪装">
            <el-switch
              v-model="inboundForm.stream_settings.tcp_settings.is_http"
              active-text="HTTP伪装"
              inactive-text="不伪装"
            />
          </el-form-item>
          
          <template v-if="inboundForm.stream_settings.tcp_settings.is_http">
            <el-form-item label="域名">
              <el-input
                v-model="inboundForm.stream_settings.tcp_settings.http_settings.host"
                placeholder="请输入域名，多个域名用逗号分隔"
              />
            </el-form-item>
            
            <el-form-item label="路径">
              <el-input
                v-model="inboundForm.stream_settings.tcp_settings.http_settings.path"
                placeholder="请输入路径，例如: /api"
              />
            </el-form-item>
          </template>
        </template>
        
        <!-- WebSocket 设置 -->
        <template v-if="inboundForm.stream_settings.network === 'ws'">
          <el-form-item label="路径">
            <el-input
              v-model="inboundForm.stream_settings.ws_settings.path"
              placeholder="请输入路径，例如: /ws"
            />
          </el-form-item>
          
          <el-form-item label="域名">
            <el-input
              v-model="inboundForm.stream_settings.ws_settings.host"
              placeholder="请输入域名"
            />
          </el-form-item>
        </template>
        
        <!-- HTTP/2 设置 -->
        <template v-if="inboundForm.stream_settings.network === 'http'">
          <el-form-item label="域名">
            <el-input
              v-model="inboundForm.stream_settings.http_settings.host"
              placeholder="请输入域名，多个域名用逗号分隔"
            />
          </el-form-item>
          
          <el-form-item label="路径">
            <el-input
              v-model="inboundForm.stream_settings.http_settings.path"
              placeholder="请输入路径，例如: /h2"
            />
          </el-form-item>
        </template>
        
        <!-- gRPC 设置 -->
        <template v-if="inboundForm.stream_settings.network === 'grpc'">
          <el-form-item label="服务名称">
            <el-input
              v-model="inboundForm.stream_settings.grpc_settings.service_name"
              placeholder="请输入服务名称"
            />
          </el-form-item>

          <el-form-item label="多路复用">
            <el-switch
              v-model="inboundForm.stream_settings.grpc_settings.multi_mode"
              active-text="开启"
              inactive-text="关闭"
            />
            <div class="form-tip">
              对应 Xray 的 gRPC `multiMode`，仅在客户端也开启时生效。
            </div>
          </el-form-item>
        </template>

        <!-- QUIC 设置 -->
        <template v-if="inboundForm.stream_settings.network === 'quic'">
          <el-form-item label="加密方式">
            <el-select
              v-model="inboundForm.stream_settings.quic_settings.security"
              style="width: 100%"
            >
              <el-option
                label="none"
                value="none"
              />
              <el-option
                label="aes-128-gcm"
                value="aes-128-gcm"
              />
              <el-option
                label="chacha20-poly1305"
                value="chacha20-poly1305"
              />
            </el-select>
          </el-form-item>

          <el-form-item label="密钥">
            <el-input
              v-model="inboundForm.stream_settings.quic_settings.key"
              placeholder="请输入 QUIC 密钥；加密方式为 none 时可留空"
            />
          </el-form-item>

          <el-form-item label="头类型">
            <el-select
              v-model="inboundForm.stream_settings.quic_settings.header_type"
              style="width: 100%"
            >
              <el-option
                label="none"
                value="none"
              />
              <el-option
                label="srtp"
                value="srtp"
              />
              <el-option
                label="utp"
                value="utp"
              />
              <el-option
                label="wechat-video"
                value="wechat-video"
              />
              <el-option
                label="dtls"
                value="dtls"
              />
              <el-option
                label="wireguard"
                value="wireguard"
              />
            </el-select>
          </el-form-item>

          <div class="form-tip">
            QUIC 会直接写入 `quicSettings`，不再依赖扁平参数。
          </div>
        </template>
        
        <el-divider content-position="left">
          安全设置
        </el-divider>

        <el-form-item
          v-if="supportsReality"
          label="安全协议"
        >
          <el-select
            v-model="securityMode"
            style="width: 100%"
          >
            <el-option
              label="无"
              value="none"
            />
            <el-option
              label="TLS"
              value="tls"
            />
            <el-option
              label="Reality"
              value="reality"
            />
          </el-select>
        </el-form-item>

        <el-form-item
          v-else
          label="TLS"
        >
          <el-switch v-model="tlsEnabled" />
        </el-form-item>
        
        <template v-if="tlsSettingsEnabled">
          <el-form-item label="域名">
            <el-select
              v-model="inboundForm.stream_settings.tls_settings.server_name"
              filterable
              allow-create
              default-first-option
              clearable
              :loading="certificatesLoading"
              placeholder="选择证书域名，或输入泛域名证书覆盖的子域名（如 node-1.example.com）"
              style="width: 100%"
            >
              <el-option
                v-for="cert in availableCertificateOptions"
                :key="cert.id"
                :label="getCertificateOptionLabel(cert)"
                :value="cert.domain"
                :disabled="cert.disabled"
              />
            </el-select>
            <div class="form-tip">
              可直接选择已签发证书；若已签发泛域名证书（如 *.example.com），可直接输入具体子域名自动匹配。
            </div>
            <div
              v-if="selectedCertificateOption"
              class="form-tip"
            >
              当前证书：{{ selectedCertificateOption.domain }}<span v-if="selectedCertificateOption.expireDate && selectedCertificateOption.expireDate !== '-'">，到期 {{ selectedCertificateOption.expireDate }}</span>
            </div>
            <div
              v-else-if="!certificatesLoading && !availableCertificateOptions.length"
              class="form-tip"
            >
              当前没有可选证书，请先到“证书管理”申请或上传证书。
            </div>
            <div
              v-if="effectiveSNI"
              class="cert-input"
              style="margin-top: 8px"
            >
              <el-tag type="info">
                客户端连接预览
              </el-tag>
              <div
                v-if="effectiveServerAddress"
                class="form-tip"
              >
                服务器地址：{{ effectiveServerAddress }}<span v-if="effectiveServerAddressSource">（来源：{{ effectiveServerAddressSource }}）</span>
              </div>
              <div
                v-if="effectiveSNI"
                class="form-tip"
              >
                SNI：{{ effectiveSNI }}
              </div>
              <div class="form-tip">
                保存后，分享链接会优先使用这里展示的服务器地址与 SNI。
              </div>
            </div>
          </el-form-item>
          
          <el-form-item label="证书配置">
            <div class="cert-input">
              <el-tag type="success">
                自动匹配系统证书
              </el-tag>
              <div class="form-tip">
                保存后会按上面的域名，从“证书管理”里自动匹配已签发且可用的系统证书。
              </div>
            </div>
          </el-form-item>

          <el-form-item label="ALPN">
            <el-input
              v-model="inboundForm.stream_settings.tls_settings.alpn"
              placeholder="可选，例如: h2,http/1.1"
            />
            <div class="form-tip">
              多个值用逗号分隔，保存后会写入 TLS 的 ALPN 列表。
            </div>
          </el-form-item>
        </template>

        <template v-if="realitySettingsEnabled">
          <el-form-item label="目标地址">
            <el-input
              v-model="inboundForm.stream_settings.reality_settings.dest"
              placeholder="请输入 Reality dest，例如: www.microsoft.com:443"
            />
            <div class="form-tip">
              这是 Reality 服务端回落目标，会写入 `realitySettings.dest`。
            </div>
          </el-form-item>

          <el-form-item label="ServerNames">
            <el-input
              v-model="inboundForm.stream_settings.reality_settings.server_names"
              placeholder="请输入 Server Names，多个值用逗号分隔"
            />
            <div class="form-tip">
              第一个域名会同时作为分享链接的 SNI。
            </div>
          </el-form-item>

          <el-form-item label="私钥">
            <div style="width: 100%">
              <div style="margin-bottom: 8px; display: flex; gap: 8px">
                <el-button
                  size="small"
                  type="primary"
                  :loading="generatingRealityKeys"
                  @click="generateRealityKeypair"
                >
                  一键生成 X25519 密钥对 & ShortId
                </el-button>
                <el-button
                  size="small"
                  @click="generateRandomShortId"
                >
                  随机 ShortId
                </el-button>
              </div>
              <el-input
                v-model="inboundForm.stream_settings.reality_settings.private_key"
                type="textarea"
                :rows="2"
                placeholder="点击上方一键生成，或粘贴 xray x25519 生成的 private key"
              />
            </div>
            <div class="form-tip">
              保存时会根据私钥自动推导公钥，并同步到订阅导出字段。
            </div>
          </el-form-item>

          <el-form-item label="公钥">
            <el-input
              v-model="inboundForm.stream_settings.reality_settings.public_key"
              disabled
              placeholder="保存后自动生成"
            />
          </el-form-item>

          <el-form-item label="Short IDs">
            <el-input
              v-model="inboundForm.stream_settings.reality_settings.short_ids"
              placeholder="可选，多个值用逗号分隔；留空将使用空 shortId"
            />
          </el-form-item>

          <el-form-item label="Xver">
            <el-input-number
              v-model="inboundForm.stream_settings.reality_settings.xver"
              :min="0"
              :max="2"
              style="width: 100%"
              controls-position="right"
            />
          </el-form-item>
        </template>

        <template v-if="clientFingerprintVisible">
          <el-form-item label="客户端指纹">
            <el-select
              v-model="inboundForm.stream_settings.client_settings.fingerprint"
              style="width: 100%"
              filterable
              allow-create
              clearable
              default-first-option
              placeholder="可选，例如: chrome"
            >
              <el-option
                v-for="option in fingerprintOptions"
                :key="option"
                :label="option"
                :value="option"
              />
            </el-select>
            <div class="form-tip">
              这是客户端分享/订阅参数，不影响服务端入站监听。
            </div>
          </el-form-item>
        </template>

        <template v-if="allowInsecureVisible">
          <el-form-item label="跳过证书校验">
            <el-switch v-model="inboundForm.stream_settings.client_settings.allow_insecure" />
            <div class="form-tip">
              这是客户端参数，只会写进分享链接和订阅导出。
            </div>
          </el-form-item>
        </template>
        </template>
        
        <el-divider content-position="left">
          高级设置
        </el-divider>
        
        <el-form-item label="流量限制">
          <div class="expiry-readonly">
            <div class="expiry-readonly__value">
              {{ inboundForm.traffic_limit_display || '不适用' }}
            </div>
            <div
              v-if="inboundForm.traffic_limit_source_label"
              class="form-tip"
            >
              来源：{{ inboundForm.traffic_limit_source_label }}
            </div>
            <div class="form-tip">
              该额度跟随用户试用或订阅流量，不在代理协议里单独设置。
            </div>
          </div>
        </el-form-item>
        
        <el-form-item label="过期时间">
          <div class="expiry-readonly">
            <div class="expiry-readonly__value">
              {{ inboundForm.expires_at_display || '不适用' }}
            </div>
            <div
              v-if="inboundForm.expiry_source_label"
              class="form-tip"
            >
              来源：{{ inboundForm.expiry_source_label }}
            </div>
            <div class="form-tip">
              该时间跟随用户试用或订阅有效期，不在代理协议里单独设置。
            </div>
          </div>
        </el-form-item>
      </el-form>
      
      <template #footer>
        <div style="text-align: right">
          <el-button @click="addInboundDialogVisible = false">
            取消
          </el-button>
          <el-button
            type="primary"
            :loading="submitting"
            @click="saveInbound"
          >
            保存
          </el-button>
        </div>
      </template>
    </el-dialog>

    <!-- 二维码对话框 -->
    <el-dialog
      :append-to-body="compact"
      v-model="qrCodeDialogVisible"
      title="分享二维码"
      width="380px"
      destroy-on-close
      :close-on-click-modal="false"
    >
      <div class="qrcode-container">
        <div
          id="qrcode-display"
          class="qrcode"
        />
        <div class="protocol-name">
          {{ currentQrCodeInfo?.protocol?.toUpperCase() || '' }}
        </div>
        <div class="remark">
          {{ currentQrCodeInfo?.remark }}
        </div>
      </div>
      
      <template #footer>
        <div style="text-align: center">
          <el-button
            @click="copyCurrentQrLink"
          >
            复制链接
          </el-button>
          <el-button
            type="primary"
            @click="downloadQrCode"
          >
            下载二维码
          </el-button>
          <el-button @click="qrCodeDialogVisible = false">
            关闭
          </el-button>
        </div>
      </template>
    </el-dialog>
    <InboundConfigPreviewDialog v-model="configPreviewVisible" :nodes="nodeList" />
    </div>
</div>
</template>

<script setup>
import AdminStickyChrome from '@/components/AdminStickyChrome.vue'
import InboundConfigPreviewDialog from '@/components/InboundConfigPreviewDialog.vue'
import { ref, reactive, onMounted, onUnmounted, computed, nextTick, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Delete, MoreFilled, Setting } from '@element-plus/icons-vue'
import api from '@/api/index'
import QRCode from 'qrcode'
import { extractErrorMessage } from '@/utils/entitlement'
import { getNodeSyncStatusText, getNodeSyncStatusType } from '@/composables/useNodePresentation'
import { useUserStore } from '@/stores/user'

const route = useRoute()
const router = useRouter()
const userStore = useUserStore()
const canManageProxies = computed(() => userStore.can('proxy:write'))
const canManageAutoProxy = computed(() => userStore.can('system:write'))
const canViewSystem = computed(() => userStore.can('system:read'))

// 数据表格
const loading = ref(false)
const loadFailed = ref(false)
const compact = ref(window.innerWidth <= 900)
const resizeList = () => { compact.value = window.innerWidth <= 900 }
const clock = ref(Date.now())
let clockTimer
const healthLabels = { healthy: '实测正常', partial: '部分线路异常', failed: '协议检测失败', node_down: '节点异常', pending: '待同步', stale: '检测过期', unknown: '未检测', disabled: '已停用' }
const healthOf = row => {
  if (!row.enable) return 'disabled'
  if (row.probe && clock.value - Date.parse(row.probe.checked_at) > 720000) return 'stale'
  return row.health || 'unknown'
}
const healthType = row => ({ healthy: 'success', failed: 'danger', node_down: 'danger', partial: 'warning', pending: 'warning' }[healthOf(row)] || 'info')
const primaryLabel = row => row.probe?.primary === 'tuic' ? 'TUIC' : 'Hysteria2'
const probeLines = row => {
  const values = row.probe?.samples || {}
  const lines = []
  for (const [prefix, label] of [['v', 'VLESS'], ['q', primaryLabel(row)]]) {
    const timings = [4,6].filter(f => values[prefix+f] != null).map(f => {
      const ms = values[prefix+f]
      return 'IPv' + f + ' ' + (ms < 0 ? '失败' : ms + ' ms')
    })
    if (timings.length) lines.push(label + ' · ' + timings.join(' / '))
  }
  return lines
}
const refreshAll = () => Promise.all([loadInbounds(), canViewSystem.value && loadNodes()])

const inbounds = ref([])
const nodeList = ref([])  // 节点列表
const certificates = ref([])
const certificatesLoading = ref(false)
const inboundsTableRef = ref(null)
const configPreviewVisible = ref(false)
const batchLoading = ref('')
const selectedInboundIds = ref([])
const generatingRealityKeys = ref(false)
const proxyStatsMap = reactive({})
const proxyStatsLoading = reactive({})
const protocolSettings = reactive({
  protocols: {},
  transports: {}
})
const filters = reactive({
  keyword: '',
  nodeId: '',
  owner: '',
  protocol: '',
  status: ''
})

const defaultAutoProxyPriority = ['vless', 'trojan', 'vmess', 'shadowsocks']
const autoProxyProtocolOptions = [
  { label: 'Trojan', value: 'trojan' },
  { label: 'VMess', value: 'vmess' },
  { label: 'VLESS', value: 'vless' },
  { label: 'Shadowsocks', value: 'shadowsocks' }
]
const autoProxyDialogVisible = ref(false)
const autoProxySettingsLoading = ref(false)
const autoProxySettingsSaving = ref(false)
const autoProxySettings = reactive({
  protocolPriority: [...defaultAutoProxyPriority]
})

// 表单对话框
const addInboundDialogVisible = ref(false)
const inboundFormRef = ref(null)
const submitting = ref(false)
const dialogLoading = ref(false)
const dialogMode = ref('add')

// 二维码相关
const qrCodeDialogVisible = ref(false)
const currentQrCodeInfo = ref(null)
const currentQrCodeLink = ref('')

// 默认表单
const defaultInboundForm = {
  remark: '',
  enable: true,
  protocol: 'vmess',
  listen: '',
  port: null,
  node_id: null,  // 节点ID
  traffic_limit: 0,
  traffic_limit_display: '不适用',
  traffic_limit_source: '',
  traffic_limit_source_label: '',
  expires_at: '',
  expires_at_display: '不适用',
  expiry_source: '',
  expiry_source_label: '',
  vmess_id: '',  // vmess 特有
  vmess_aid: 0,  // vmess 特有
  vless_id: '',  // vless 特有
  vless_flow: 'none', // vless 特有
  trojan_password: '', // trojan 特有
  trojan_flow: 'none',  // trojan 特有
  trojan_fallbacks: [], // trojan 特有
  ss_method: 'aes-256-gcm', // shadowsocks 特有
  ss_password: '', // shadowsocks 特有
  dokodemo_address: '', // dokodemo-door 特有
  dokodemo_port: null, // dokodemo-door 特有
  network: 'tcp+udp',
  stream_settings: {
    network: 'tcp',
    security: '',
    tcp_settings: {
      is_http: false,
      http_settings: {
        host: '',
        path: '/'
      }
    },
    ws_settings: {
      path: '/',
      host: ''
    },
    http_settings: {
      host: '',
      path: '/'
    },
    quic_settings: {
      security: 'none',
      key: '',
      header_type: 'none'
    },
    grpc_settings: {
      service_name: '',
      multi_mode: false
    },
    tls_settings: {
      server_name: '',
      alpn: ''
    },
    reality_settings: {
      dest: '',
      server_names: '',
      private_key: '',
      public_key: '',
      short_ids: '',
      xver: 0,
      show: false
    },
    client_settings: {
      fingerprint: '',
      allow_insecure: false
    }
  },
  sniffing: {
    enabled: true,
    dest_override: ['http', 'tls', 'quic']
  }
}

// 当前表单
const inboundForm = reactive({...defaultInboundForm})

const unwrapApiData = (response) => response?.data ?? response ?? null
const normalizeStringValue = (value) => typeof value === 'string' ? value.trim() : ''
const normalizeProtocol = (value) => normalizeStringValue(value).toLowerCase()
const formatProtocolLabel = (value) => {
  const protocol = normalizeProtocol(value)
  const labelMap = {
    vmess: 'VMess',
    vless: 'VLESS',
    trojan: 'Trojan',
    shadowsocks: 'Shadowsocks',
    'dokodemo-door': 'Dokodemo'
  }
  return labelMap[protocol] || (protocol ? protocol.toUpperCase() : '-')
}
const protocolOptions = [
  { label: 'VLESS', value: 'vless' },
  { label: 'VMess', value: 'vmess' },
  { label: 'Trojan', value: 'trojan' },
  { label: 'Shadowsocks', value: 'shadowsocks' }
]
const isProtocolEnabledInSettings = (protocol) => {
  const key = normalizeProtocol(protocol)
  if (!key || !Object.keys(protocolSettings.protocols).length) return true
  return protocolSettings.protocols[key] !== false
}
const isTransportEnabledInSettings = (transport) => {
  const key = normalizeStringValue(transport).toLowerCase()
  const mappedKey = key === 'http' ? 'http2' : key
  if (!mappedKey || !Object.keys(protocolSettings.transports).length) return true
  return protocolSettings.transports[mappedKey] !== false
}
const isSS2022Method = (method) => String(method || '').startsWith('2022-blake3-')
const loadProtocolSettings = async () => {
  if (!canViewSystem.value) return
  try {
    const response = await api.get('/settings/protocols', { silent: true })
    const data = unwrapApiData(response) || {}
    if (data.protocols && typeof data.protocols === 'object') {
      Object.assign(protocolSettings.protocols, data.protocols)
    }
    if (data.transports && typeof data.transports === 'object') {
      Object.assign(protocolSettings.transports, data.transports)
    }
  } catch (error) {
    console.warn('加载协议管理开关失败:', error)
  }
}
const loadProxyStats = async (proxyId) => {
  if (!proxyId || proxyStatsLoading[proxyId]) return
  proxyStatsLoading[proxyId] = true
  try {
    const response = await api.get(`/proxies/${proxyId}/stats`, { silent: true })
    const data = unwrapApiData(response)
    proxyStatsMap[proxyId] = {
      upload: Number(data?.upload || 0),
      download: Number(data?.download || 0),
      total: Number(data?.total || 0)
    }
  } catch {
    proxyStatsMap[proxyId] = null
  } finally {
    proxyStatsLoading[proxyId] = false
  }
}
const normalizeAutoProxyPriority = (priority = []) => {
  const allowed = new Set(defaultAutoProxyPriority)
  const seen = new Set()
  const normalized = []
  for (const protocol of priority) {
    const value = String(protocol || '').trim().toLowerCase()
    if (!allowed.has(value) || seen.has(value)) continue
    seen.add(value)
    normalized.push(value)
  }
  for (const protocol of defaultAutoProxyPriority) {
    if (seen.has(protocol)) continue
    normalized.push(protocol)
  }
  return normalized.slice(0, defaultAutoProxyPriority.length)
}
const applyAutoProxySettings = (settings = {}) => {
  autoProxySettings.protocolPriority.splice(
    0,
    autoProxySettings.protocolPriority.length,
    ...normalizeAutoProxyPriority(settings?.protocol_priority || settings?.protocolPriority)
  )
}
const ensureAutoProxyPriority = () => {
  autoProxySettings.protocolPriority.splice(
    0,
    autoProxySettings.protocolPriority.length,
    ...normalizeAutoProxyPriority(autoProxySettings.protocolPriority)
  )
}
const loadAutoProxySettings = async () => {
  autoProxySettingsLoading.value = true
  try {
    const response = await api.get('/settings/auto-proxy')
    applyAutoProxySettings(response || {})
  } catch (error) {
    console.error('加载自动生成协议配置失败:', error)
    ElMessage.error(`加载自动生成协议配置失败: ${extractErrorMessage(error) || '未知错误'}`)
  } finally {
    autoProxySettingsLoading.value = false
  }
}
const openAutoProxyDialog = async () => {
  autoProxyDialogVisible.value = true
  await loadAutoProxySettings()
}
const saveAutoProxySettings = async () => {
  autoProxySettingsSaving.value = true
  try {
    ensureAutoProxyPriority()
    const response = await api.post('/settings/auto-proxy', {
      protocol_priority: autoProxySettings.protocolPriority
    })
    applyAutoProxySettings(response || {})
    ElMessage.success('默认自动生成协议已保存')
    autoProxyDialogVisible.value = false
  } catch (error) {
    console.error('保存自动生成协议配置失败:', error)
    ElMessage.error(`保存自动生成协议配置失败: ${extractErrorMessage(error) || '未知错误'}`)
  } finally {
    autoProxySettingsSaving.value = false
  }
}
const firstStringValue = (value) => Array.isArray(value) ? normalizeStringValue(value[0]) : normalizeStringValue(value)
const splitCommaValues = (value) => normalizeStringValue(value)
  .split(',')
  .map(item => normalizeStringValue(item))
  .filter(Boolean)
const joinCommaValues = (value) => {
  if (Array.isArray(value)) {
    return value
      .map(item => normalizeStringValue(item))
      .filter(Boolean)
      .join(', ')
  }
  return normalizeStringValue(value)
}
const preferStructuredValue = (value, fallback) => {
  if (Array.isArray(value)) {
    return value.some(item => normalizeStringValue(item)) ? value : fallback
  }
  return normalizeStringValue(value) ? value : fallback
}
const asObject = (value) => value && typeof value === 'object' && !Array.isArray(value) ? value : {}
const normalizeBooleanValue = (value) => value === true || value === 'true' || value === 1 || value === '1'
const cloneDefaultInboundForm = () => JSON.parse(JSON.stringify(defaultInboundForm))
const resetInboundForm = () => Object.assign(inboundForm, cloneDefaultInboundForm())
const fingerprintOptions = ['chrome', 'firefox', 'safari', 'ios', 'android', 'edge', '360', 'qq', 'randomized']
const formatCertificateDate = (value) => {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '-'
  return date.toISOString().slice(0, 10)
}
const formatDateTime = (value) => {
  if (!value) return ''
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return ''
  return date.toLocaleString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  })
}
const getExpirySourceLabel = (source) => {
  if (source === 'trial') return '试用'
  if (source === 'subscription') return '订阅'
  return ''
}
const formatProxyExpiryDisplay = (expiresAt, expirySource) => {
  if (expiresAt) return formatDateTime(expiresAt)
  if (expirySource === 'subscription') return '不限制'
  return '未设置'
}
const invalidShareHosts = new Set(['', '0.0.0.0', '::', '[::]', '0:0:0:0:0:0:0:0'])
const normalizeCertificatesResponse = (response) => {
  if (Array.isArray(response)) return response
  if (Array.isArray(response?.certificates)) return response.certificates
  if (Array.isArray(response?.data?.certificates)) return response.data.certificates
  if (Array.isArray(response?.data)) return response.data
  return []
}
const normalizeShareHost = (rawValue) => {
  const value = normalizeStringValue(rawValue)
  if (!value) return ''

  const stripBrackets = (host) => (host.startsWith('[') && host.endsWith(']') ? host.slice(1, -1) : host)
  try {
    const parsed = value.includes('://') ? new URL(value).hostname : new URL(`https://${value}`).hostname
    const bare = stripBrackets(parsed)
    return invalidShareHosts.has(bare.toLowerCase()) ? '' : bare
  } catch {
    const bare = stripBrackets(value)
    return invalidShareHosts.has(bare.toLowerCase()) ? '' : bare
  }
}
const encodeBase64UTF8 = (value) => {
  const text = String(value ?? '')
  if (typeof window !== 'undefined' && typeof window.btoa === 'function') {
    const bytes = new TextEncoder().encode(text)
    let binary = ''
    bytes.forEach((byte) => {
      binary += String.fromCharCode(byte)
    })
    return window.btoa(binary)
  }
  return text
}
const getCurrentAccessHost = () => {
  if (typeof window === 'undefined') return ''
  return normalizeShareHost(window.location.hostname)
}
const getSettingString = (settings = {}, ...keys) => {
  for (const key of keys) {
    const value = settings?.[key]
    if (typeof value === 'string' && value.trim()) {
      return value.trim()
    }
  }
  return ''
}
const nodesByID = computed(() => new Map(nodeList.value.map(node => [String(node.id), node])))
const getNodeAddressByID = nodeID => {
  const node = nodesByID.value.get(String(nodeID))
  return normalizeShareHost(node?.access_domain || node?.address)
}
const getInboundName = (row = {}) => normalizeStringValue(isAutoProvisionedInbound(row) ? row.name : (row.remark || row.name)) || `代理 #${row.id ?? '-'}`
const isAutoProvisionedInbound = (row = {}) => {
  const remark = normalizeStringValue(row.remark).toLowerCase()
  return remark === 'auto provisioned' || remark === 'auto-provisioned'
}
const getInboundOwnerLabel = (row = {}) => {
  if (!row.user_id || Number(row.user_id) === 0) return '共享代理'
  if (isAutoProvisionedInbound(row)) return `自动分配 · 用户 #${row.user_id}`
  return `用户 #${row.user_id}`
}
const getInboundOwnerTagType = (row = {}) => {
  if (!row.user_id || Number(row.user_id) === 0) return 'success'
  if (isAutoProvisionedInbound(row)) return 'info'
  return 'warning'
}
const getInboundClientCount = (row = {}) => {
  const value = Number(row.clientCount ?? row.client_count ?? 0)
  return Number.isFinite(value) ? value : 0
}
const getInboundNode = row => nodesByID.value.get(String(row.node_id))
const getInboundNodeLabel = row => row.node_id ? getInboundNode(row)?.name || `节点 #${row.node_id}` : '主服务器'
const getInboundServerDisplay = (row = {}) => {
  const settings = asObject(row.settings)
  const candidates = [
    row.host,
    getNodeAddressByID(row.node_id),
    getSettingString(settings, 'server', 'add', 'address'),
    row.server
  ]

  for (const candidate of candidates) {
    const normalized = normalizeShareHost(candidate)
    if (normalized) return normalized
  }

  return ''
}
const mapInboundRow = (proxy = {}) => {
  const expirySource = normalizeStringValue(proxy.expiry_source)
  const trafficLimitSource = normalizeStringValue(proxy.traffic_limit_source || proxy.traffic_source)

  return {
    ...proxy,
    protocol: normalizeProtocol(proxy.protocol),
    enable: proxy.enabled ?? proxy.enable ?? false,
    clientCount: getInboundClientCount(proxy),
    created_at_display: formatDateTime(proxy.created_at) || '-',
    traffic_limit_source: trafficLimitSource,
    traffic_limit_source_label: getExpirySourceLabel(trafficLimitSource),
    traffic_limit_display: formatProxyTrafficDisplay(proxy.traffic_limit),
    expiry_source: expirySource,
    expiry_source_label: getExpirySourceLabel(expirySource),
    expires_at_display: formatProxyExpiryDisplay(proxy.expires_at, expirySource)
  }
}
const filteredInbounds = computed(() => {
  const keyword = normalizeStringValue(filters.keyword).toLowerCase()

  return inbounds.value.filter((row) => {
    if (filters.nodeId === '__none__' && row.node_id) {
      return false
    }
    if (filters.nodeId && filters.nodeId !== '__none__' && String(row.node_id || '') !== filters.nodeId) {
      return false
    }
    if (filters.owner === 'shared' && Number(row.user_id || 0) !== 0) {
      return false
    }
    if (filters.owner === 'auto' && !isAutoProvisionedInbound(row)) {
      return false
    }
    if (filters.owner === 'user' && (Number(row.user_id || 0) === 0 || isAutoProvisionedInbound(row))) {
      return false
    }
    if (filters.protocol && normalizeProtocol(row.protocol) !== filters.protocol) {
      return false
    }

    if (filters.status && filters.status !== healthOf(row)) return false

    if (!keyword) {
      return true
    }

    const searchable = [
      getInboundName(row),
      formatProtocolLabel(row.protocol),
      getInboundNodeLabel(row),
      getInboundServerDisplay(row),
      getInboundOwnerLabel(row),
      row.created_at_display,
      row.expires_at_display,
      String(row.port ?? ''),
      healthLabels[healthOf(row)], row.probe?.primary
    ]

    return searchable.some((item) => String(item || '').toLowerCase().includes(keyword))
  })
})
const paginatedInbounds = computed(() => {
  const start = (currentPage.value - 1) * pageSize.value
  return filteredInbounds.value.slice(start, start + pageSize.value)
})
const healthyCount = computed(() => filteredInbounds.value.filter(row => healthOf(row) === 'healthy').length)
const disabledInboundCount = computed(() => filteredInbounds.value.filter(row => !row.enable).length)
const attentionCount = computed(() => filteredInbounds.value.length - healthyCount.value - disabledInboundCount.value)
const hasActiveFilters = computed(() => Boolean(
  normalizeStringValue(filters.keyword) || filters.nodeId || filters.owner || filters.protocol || filters.status
))
const availableCertificateOptions = computed(() => certificates.value)
const firstAvailableCertificateOption = computed(() => availableCertificateOptions.value.find((cert) => !cert.disabled) || null)
const findMatchingCertificate = (domain) => {
  const normalized = normalizeStringValue(domain).toLowerCase()
  if (!normalized) return null
  const exact = certificates.value.find((cert) => cert.domain.toLowerCase() === normalized)
  if (exact) return exact
  const dotIdx = normalized.indexOf('.')
  if (dotIdx > 0) {
    const wildcard = `*.${normalized.slice(dotIdx + 1)}`
    return certificates.value.find((cert) => cert.domain.toLowerCase() === wildcard && !cert.disabled) || null
  }
  return null
}
const selectedCertificateOption = computed(() => {
  return findMatchingCertificate(inboundForm.stream_settings.tls_settings.server_name)
})
const getCertificateOptionLabel = (cert) => {
  if (!cert) return ''
  const suffix = cert.statusLabel ? `，${cert.statusLabel}` : ''
  return cert.expireDate && cert.expireDate !== '-'
    ? `${cert.domain}（到期 ${cert.expireDate}${suffix}）`
    : `${cert.domain}${suffix ? `（${cert.statusLabel}）` : ''}`
}
const effectiveSNI = computed(() => normalizeStringValue(inboundForm.stream_settings.tls_settings.server_name))
const selectedNodeAddress = computed(() => getNodeAddressByID(inboundForm.node_id))
const resolveLocalFallbackServer = (row = {}) => {
  const candidates = [
    getInboundServerDisplay(row),
    getCurrentAccessHost()
  ]

  for (const candidate of candidates) {
    const normalized = normalizeShareHost(candidate)
    if (normalized) return normalized
  }

  return 'example.com'
}
const effectiveServerAddress = computed(() => {
  const candidates = [
    selectedNodeAddress.value,
    effectiveSNI.value,
    inboundForm.listen,
    getCurrentAccessHost()
  ]

  for (const candidate of candidates) {
    const normalized = normalizeShareHost(candidate)
    if (normalized) return normalized
  }

  return ''
})
const effectiveServerAddressSource = computed(() => {
  if (!effectiveServerAddress.value) return ''
  if (selectedNodeAddress.value && selectedNodeAddress.value === effectiveServerAddress.value) return '部署节点'
  if (effectiveSNI.value && normalizeShareHost(effectiveSNI.value) === effectiveServerAddress.value) return '证书域名'
  if (normalizeShareHost(inboundForm.listen) === effectiveServerAddress.value) return 'IP监听'
  if (getCurrentAccessHost() === effectiveServerAddress.value) return '当前访问地址'
  return ''
})

const supportsReality = computed(() => inboundForm.protocol === 'vless')
const tlsSettingsEnabled = computed(() => inboundForm.stream_settings.security === 'tls')
const realitySettingsEnabled = computed(() => supportsReality.value && inboundForm.stream_settings.security === 'reality')
const clientFingerprintVisible = computed(() => ['vmess', 'vless', 'trojan'].includes(inboundForm.protocol) && (tlsSettingsEnabled.value || realitySettingsEnabled.value))
const allowInsecureVisible = computed(() => ['vmess', 'vless', 'trojan'].includes(inboundForm.protocol) && tlsSettingsEnabled.value)
const securityMode = computed({
  get: () => {
    const security = normalizeStringValue(inboundForm.stream_settings.security)
    if (supportsReality.value) {
      if (security === 'reality') return 'reality'
      if (security === 'tls') return 'tls'
      return 'none'
    }
    return security === 'tls' ? 'tls' : 'none'
  },
  set: (value) => {
    if (value === 'tls') {
      inboundForm.stream_settings.security = 'tls'
      selectDefaultCertificateDomain()
      return
    }
    if (value === 'reality' && supportsReality.value) {
      inboundForm.stream_settings.security = 'reality'
      if (dialogMode.value === 'add') {
        const rs = inboundForm.stream_settings.reality_settings
        if (!normalizeStringValue(rs.dest)) rs.dest = 'www.microsoft.com:443'
        if (!normalizeStringValue(rs.server_names)) rs.server_names = 'www.microsoft.com'
        if (inboundForm.stream_settings.network === 'tcp' && (!inboundForm.vless_flow || inboundForm.vless_flow === 'none')) {
          inboundForm.vless_flow = 'xtls-rprx-vision'
        }
        if (!normalizeStringValue(inboundForm.stream_settings.client_settings.fingerprint)) {
          inboundForm.stream_settings.client_settings.fingerprint = 'chrome'
        }
      }
      return
    }
    inboundForm.stream_settings.security = ''
  }
})

const shouldAutoSelectCertificateDomain = () => dialogMode.value === 'add'
  && tlsSettingsEnabled.value
  && !normalizeStringValue(inboundForm.stream_settings.tls_settings.server_name)

const selectDefaultCertificateDomain = () => {
  if (!shouldAutoSelectCertificateDomain()) {
    return
  }

  const defaultCertificate = firstAvailableCertificateOption.value
  if (defaultCertificate?.domain) {
    inboundForm.stream_settings.tls_settings.server_name = defaultCertificate.domain
  }
}

// TLS开关
const tlsEnabled = computed({
  get: () => tlsSettingsEnabled.value,
  set: (value) => {
    if (!value) {
      inboundForm.stream_settings.security = ''
      return
    }
    if (!tlsSettingsEnabled.value) {
      inboundForm.stream_settings.security = 'tls'
      selectDefaultCertificateDomain()
    }
  }
})

// 表单验证规则
const rules = {
  remark: [
    { required: true, message: '请输入备注', trigger: 'blur' }
  ],
  protocol: [
    { required: true, message: '请选择协议', trigger: 'change' }
  ],
  port: [
    { required: true, message: '请输入端口', trigger: 'blur' },
    { type: 'number', min: 1, max: 65535, message: '端口范围 1-65535', trigger: 'blur' }
  ],
  ss_method: [
    { required: true, message: '请选择加密方式', trigger: 'change' }
  ],
  ss_password: [
    { required: true, message: '请输入密码', trigger: 'blur' }
  ],
  trojan_password: [
    { required: true, message: '请输入密码', trigger: 'blur' }
  ],
  vmess_id: [
    { required: true, message: '请输入ID', trigger: 'blur' }
  ],
  vless_id: [
    { required: true, message: '请输入ID', trigger: 'blur' }
  ],
  dokodemo_address: [
    { required: true, message: '请输入目标地址', trigger: 'blur' }
  ],
  dokodemo_port: [
    { required: true, message: '请输入目标端口', trigger: 'blur' },
    { type: 'number', min: 1, max: 65535, message: '端口范围 1-65535', trigger: 'blur' }
  ]
}

// 添加运行时验证
const validateTrojanForm = () => {
  if (inboundForm.protocol === 'trojan') {
    tlsEnabled.value = true
  }
  if (inboundForm.protocol !== 'vless' && inboundForm.stream_settings.security === 'reality') {
    inboundForm.stream_settings.security = ''
  }
}

// 监听协议变化
watch(() => inboundForm.protocol, (nextProtocol) => {
  validateTrojanForm()
  if (dialogMode.value !== 'add') return
  if (nextProtocol === 'vmess' && !inboundForm.vmess_id) {
    inboundForm.vmess_id = generateUUID()
  } else if (nextProtocol === 'vless' && !inboundForm.vless_id) {
    inboundForm.vless_id = generateUUID()
  } else if (nextProtocol === 'trojan' && !inboundForm.trojan_password) {
    inboundForm.trojan_password = generateRandomPassword()
  } else if (nextProtocol === 'shadowsocks' && !inboundForm.ss_password) {
    inboundForm.ss_password = generateRandomPassword()
  }
})

// 监听部署节点变化：添加模式下自动带入节点绑定的 TLS 域名或证书
watch(() => inboundForm.node_id, (nodeId) => {
  if (dialogMode.value !== 'add' || !nodeId) return
  const node = nodesByID.value.get(String(nodeId))
  if (!node) return
  if (node.tls_enabled && inboundForm.protocol !== 'shadowsocks' && !realitySettingsEnabled.value) {
    inboundForm.stream_settings.security = 'tls'
  }
  const preferredDomain = normalizeStringValue(node.tls_domain || node.access_domain)
  if (preferredDomain && tlsSettingsEnabled.value && findMatchingCertificate(preferredDomain)) {
    inboundForm.stream_settings.tls_settings.server_name = preferredDomain
  }
})

// 分页相关
const currentPage = ref(1)
const pageSize = ref(10)
const total = ref(0)

// 处理分页
const handleSizeChange = (size) => {
  pageSize.value = size
  currentPage.value = 1
}

const handleCurrentChange = (page) => {
  currentPage.value = page
}

const clearSelectionState = async () => {
  selectedInboundIds.value = []
  await nextTick()
  inboundsTableRef.value?.clearSelection()
}

const syncTableSelection = async () => {
  await nextTick()

  if (!inboundsTableRef.value) {
    return
  }

  const selectedIds = new Set(selectedInboundIds.value.map((id) => String(id)))
  inboundsTableRef.value.clearSelection()

  paginatedInbounds.value.forEach((row) => {
    if (selectedIds.has(String(row.id))) {
      inboundsTableRef.value.toggleRowSelection(row, true)
    }
  })
}

const handleSelectionChange = (rows) => {
  const currentPageIds = new Set(paginatedInbounds.value.map((row) => String(row.id)))
  const nextSelectedIds = selectedInboundIds.value.filter((id) => !currentPageIds.has(String(id)))

  rows.forEach((row) => {
    nextSelectedIds.push(row.id)
  })

  selectedInboundIds.value = Array.from(new Set(nextSelectedIds))
}

const resetFilters = () => {
  filters.keyword = ''
  filters.nodeId = ''
  filters.owner = ''
  filters.protocol = ''
  filters.status = ''
}

const runBatchOperation = async (operation) => {
  if (!selectedInboundIds.value.length || batchLoading.value) {
    return
  }

  const actionTextMap = {
    enable: '启用',
    disable: '停用',
    delete: '删除'
  }
  const actionText = actionTextMap[operation] || '处理'

  try {
    await ElMessageBox.confirm(
      `确定要${actionText}选中的 ${selectedInboundIds.value.length} 个代理服务吗？`,
      '批量操作确认',
      {
        confirmButtonText: '确定',
        cancelButtonText: '取消',
        type: operation === 'delete' ? 'warning' : 'info'
      }
    )
  } catch {
    return
  }

  batchLoading.value = operation
  try {
    await api.post('/proxies/batch', {
      ids: selectedInboundIds.value,
      operation
    }, { silent: true })
    ElMessage.success(`批量${actionText}成功`)
    await clearSelectionState()
    await Promise.all([loadInbounds(), loadNodes()])
  } catch (error) {
    console.error(`Failed to batch ${operation} inbounds:`, error)
    ElMessage.error(`批量${actionText}失败: ${extractErrorMessage(error) || '未知错误'}`)
  } finally {
    batchLoading.value = ''
  }
}

const handleRowCommand = (command, row) => {
  if (command === 'edit') {
    editInbound(row)
    return
  }
  if (command === 'qr') {
    showQrCode(row)
    return
  }
  if (command === 'delete') {
    deleteInbound(row)
  }
}

const consumeRoutePreset = async () => {
  const create = route.query.create === '1'
  const tlsDomain = normalizeStringValue(route.query.tls_domain)

  if (!create && !tlsDomain) {
    return
  }

  if (!addInboundDialogVisible.value || dialogMode.value !== 'add') {
    openAddInboundDialog()
  }

  if (tlsDomain) {
    inboundForm.stream_settings.security = 'tls'
    inboundForm.stream_settings.tls_settings.server_name = tlsDomain
  }

  await nextTick()

  const nextQuery = { ...route.query }
  delete nextQuery.create
  delete nextQuery.tls_domain
  router.replace({ path: route.path, query: nextQuery })
}

// 初始化
onUnmounted(() => {
  window.removeEventListener('resize', resizeList)
  clearInterval(clockTimer)
})
onMounted(() => {
  window.addEventListener('resize', resizeList)
  clockTimer = setInterval(() => {
    clock.value = Date.now()
    if (document.visibilityState === 'visible' && !loading.value && !selectedInboundIds.value.length && !addInboundDialogVisible.value && !batchLoading.value) {
      refreshAll()
    }
  }, 60000)
  loadInbounds()
  if (canViewSystem.value) {
    loadNodes()
    loadCertificates()
    loadProtocolSettings()
  }
})

watch(() => [route.query.create, route.query.tls_domain], () => {
  consumeRoutePreset()
}, { immediate: true })

watch(() => [filters.keyword, filters.nodeId, filters.owner, filters.protocol, filters.status], async () => {
  currentPage.value = 1
  await clearSelectionState()
})

watch(filteredInbounds, (rows) => {
  const maxPage = Math.max(1, Math.ceil(rows.length / pageSize.value))
  if (currentPage.value > maxPage) {
    currentPage.value = maxPage
  }
})

watch(paginatedInbounds, () => {
  syncTableSelection()
})

// 加载节点列表
const loadNodes = async () => {
  try {
    const nodes = []
    const limit = 500
    for (let offset = 0; ; offset += limit) {
      const response = await api.get('/admin/nodes', { params: { limit, offset }, silent: true })
      const data = unwrapApiData(response)
      const page = data.nodes || data.list || (Array.isArray(data) ? data : [])
      nodes.push(...page)
      if (page.length < limit || (Number.isFinite(data.total) && nodes.length >= data.total)) break
    }
    nodeList.value = nodes
  } catch (error) {
    console.error('加载节点列表失败:', error)
    nodeList.value = []
  }
}

const loadCertificates = async () => {
  if (!canViewSystem.value) return
  certificatesLoading.value = true
  try {
    const response = await api.get('/certificates', {
      params: {
        limit: 1000,
        offset: 0
      },
      silent: true
    })
    const normalized = normalizeCertificatesResponse(unwrapApiData(response))
    const now = Date.now()
    certificates.value = normalized
      .map((cert) => {
        const status = normalizeStringValue(cert.status || '').toLowerCase()
        const rawExpire = cert.expires_at || cert.expiresAt
        const expireMs = rawExpire ? new Date(rawExpire).getTime() : NaN
        const isExpiredByTime = Number.isFinite(expireMs) && expireMs <= now
        const isUsable = !['expired', 'failed', 'pending'].includes(status) && !isExpiredByTime
        const statusLabelMap = {
          active: '有效',
          valid: '有效',
          expiring: '即将过期',
          expired: '已过期',
          failed: '失败',
          pending: '处理中'
        }
        return {
          ...cert,
          domain: normalizeStringValue(cert.domain),
          expireDate: formatCertificateDate(rawExpire),
          status: isExpiredByTime ? 'expired' : status,
          statusLabel: isExpiredByTime ? '已过期' : (statusLabelMap[status] || ''),
          disabled: !isUsable
        }
      })
      .filter((cert) => cert.domain)
      .sort((left, right) => {
        if (left.disabled !== right.disabled) return left.disabled ? 1 : -1
        return left.domain.localeCompare(right.domain)
      })

    selectDefaultCertificateDomain()
  } catch (error) {
    console.error('加载证书列表失败:', error)
    certificates.value = []
  } finally {
    certificatesLoading.value = false
  }
}

// 加载入站列表
const loadInbounds = async () => {
  loading.value = true
  try {
    const allRows = []
    // Keep the full list for rich search and cross-page batch actions; use fewer requests.
    const pageLimit = 500
    let expectedTotal = 0
    loadFailed.value = false

    for (let offset = 0; ; offset += pageLimit) {
      const response = await api.get('/proxies', {
        params: {
          limit: pageLimit,
          offset
        }
      })
      const data = unwrapApiData(response)
      const list = Array.isArray(data) ? data : (data?.list || [])

      if (!Array.isArray(list) || list.length === 0) {
        if (!Array.isArray(data)) {
          expectedTotal = Number(data?.total || allRows.length)
        }
        break
      }

      allRows.push(...list)

      if (Array.isArray(data)) {
        if (list.length < pageLimit) {
          break
        }
      } else {
        expectedTotal = Number(data?.total || allRows.length)
        if (allRows.length >= expectedTotal || list.length < pageLimit) {
          break
        }
      }
    }

    const dedupedRows = Array.from(new Map(allRows.map((item) => [item.id, item])).values())
    inbounds.value = dedupedRows.map((p) => mapInboundRow({
      id: p.id,
      user_id: p.user_id,
      name: p.name,
      remark: p.remark,
      protocol: p.protocol,
      port: p.port,
      host: p.host || '',
      node_id: p.node_id ?? null,
      settings: p.settings || {},
      enabled: p.enabled,
      health: p.health,
      probe: p.probe,
      clientCount: p.clientCount ?? p.client_count ?? 0,
      created_at: p.created_at,
      traffic_limit: p.traffic_limit || 0,
      traffic_limit_source: p.traffic_limit_source || '',
      expires_at: p.expires_at || '',
      expiry_source: p.expiry_source || ''
    }))
    total.value = expectedTotal || dedupedRows.length
    selectedInboundIds.value = selectedInboundIds.value.filter((id) =>
      inbounds.value.some((row) => String(row.id) === String(id))
    )
  } catch (error) {
    loadFailed.value = !error?.silent
    inbounds.value = []
    total.value = 0
    await clearSelectionState()
  } finally {
    loading.value = false
    syncTableSelection()
  }
}

// 流量格式化
const formatTraffic = (bytes) => {
  const normalized = Number(bytes)
  if (!Number.isFinite(normalized) || normalized <= 0) return '0 B'
  if (normalized < 1) return `${normalized.toFixed(2)} B`
  
  const k = 1024
  const sizes = ['B', 'KB', 'MB', 'GB', 'TB', 'PB']
  const i = Math.floor(Math.log(normalized) / Math.log(k))

  return parseFloat((normalized / Math.pow(k, i)).toFixed(2)) + ' ' + sizes[i]
}

const formatProxyTrafficDisplay = (trafficLimit) => {
  if (!trafficLimit || trafficLimit <= 0) return '不限制'
  return formatTraffic(trafficLimit)
}

// 打开添加入站对话框
function openAddInboundDialog() {
  dialogMode.value = 'add'
  dialogLoading.value = false
  loadCertificates()
  // 重置表单
  resetInboundForm()
  // 优先选择系统设置中已启用的第一个协议
  const firstEnabled = protocolOptions.find((opt) => isProtocolEnabledInSettings(opt.value))
  if (firstEnabled) {
    inboundForm.protocol = firstEnabled.value
  }
  // 设置默认端口
  inboundForm.port = generateRandomPort()
  
  // 根据协议类型初始化特定字段
  if (inboundForm.protocol === 'vmess') {
    inboundForm.vmess_id = generateUUID()
  } else if (inboundForm.protocol === 'vless') {
    inboundForm.vless_id = generateUUID()
  } else if (inboundForm.protocol === 'trojan') {
    inboundForm.trojan_password = generateRandomPassword()
    tlsEnabled.value = true
  } else if (inboundForm.protocol === 'shadowsocks') {
    inboundForm.ss_password = generateRandomPassword()
  }
  
  // 验证表单
  validateTrojanForm()
  selectDefaultCertificateDomain()
  addInboundDialogVisible.value = true
}

const normalizeProxyToInboundForm = (proxyData = {}) => {
  const settings = proxyData.settings || {}
  const form = cloneDefaultInboundForm()
  const wsSettings = asObject(settings.ws_settings)
  const wsHeaders = asObject(wsSettings.headers)
  const httpSettings = asObject(settings.http_settings)
  const grpcSettings = asObject(settings.grpc_settings)
  const quicSettings = asObject(settings.quic_settings)
  const quicHeader = asObject(quicSettings.header)
  const realitySettings = asObject(settings.reality_settings)
  const tcpSettings = asObject(settings.tcp_settings)
  const tcpHeader = asObject(tcpSettings.header)
  const tcpRequest = asObject(tcpHeader.request)
  const tcpRequestHeaders = asObject(tcpRequest.headers)

  form.id = proxyData.id || null
  form.remark = proxyData.name || proxyData.remark || ''
  form.enable = proxyData.enabled ?? true
  form.protocol = proxyData.protocol || form.protocol
  form.listen = proxyData.listen || ''
  form.port = proxyData.port || null
  form.node_id = proxyData.node_id ?? null
  form._initial_node_id = proxyData.node_id ?? null
  form._initial_listen = proxyData.listen || ''
  form.traffic_limit = Number(proxyData.traffic_limit || 0)
  form.traffic_limit_source = proxyData.traffic_limit_source || ''
  form.traffic_limit_source_label = getExpirySourceLabel(proxyData.traffic_limit_source)
  form.traffic_limit_display = formatProxyTrafficDisplay(proxyData.traffic_limit, proxyData.traffic_limit_source) || '不适用'
  form.expires_at = proxyData.expires_at || ''
  form.expiry_source = proxyData.expiry_source || ''
  form.expiry_source_label = getExpirySourceLabel(proxyData.expiry_source)
  form.expires_at_display = formatProxyExpiryDisplay(proxyData.expires_at, proxyData.expiry_source) || '不适用'

  const transportNetwork = settings.network || form.stream_settings.network
  form.stream_settings.network = transportNetwork

  const tlsDomain = normalizeStringValue(settings.server_name || settings.sni || settings.tls_domain)
  const hasLegacyCertificateMaterial = (normalizeStringValue(settings.cert_file) && normalizeStringValue(settings.key_file)) || (firstStringValue(settings.certificate) && firstStringValue(settings.key))
  const hasTLS = settings.security === 'tls' || settings.tls === true || !!tlsDomain || hasLegacyCertificateMaterial
  form.stream_settings.tls_settings.alpn = joinCommaValues(settings.alpn)
  form.stream_settings.client_settings.allow_insecure = normalizeBooleanValue(settings.allowInsecure)
  form.stream_settings.client_settings.fingerprint = normalizeStringValue(settings.fingerprint || settings.fp)

  if (settings.security === 'reality') {
    form.stream_settings.security = 'reality'
    form.stream_settings.reality_settings.dest = normalizeStringValue(realitySettings.dest || settings.dest)
    form.stream_settings.reality_settings.server_names = joinCommaValues(preferStructuredValue(realitySettings.serverNames, settings.server_name || settings.sni))
    form.stream_settings.reality_settings.private_key = normalizeStringValue(realitySettings.privateKey || settings.privateKey)
    form.stream_settings.reality_settings.public_key = normalizeStringValue(settings.publicKey || settings.pbk)
    form.stream_settings.reality_settings.short_ids = joinCommaValues(preferStructuredValue(realitySettings.shortIds, settings.shortId || settings.sid))
    form.stream_settings.reality_settings.xver = Number(realitySettings.xver ?? settings.xver ?? 0) || 0
  } else if (hasTLS) {
    form.stream_settings.security = 'tls'
    form.stream_settings.tls_settings.server_name = tlsDomain
  }

  switch (form.protocol) {
    case 'trojan':
      form.trojan_password = settings.password || ''
      form.trojan_flow = settings.flow || 'none'
      form.trojan_fallbacks = Array.isArray(settings.fallbacks) ? settings.fallbacks : []
      break
    case 'vless':
      form.vless_id = settings.uuid || ''
      form.vless_flow = settings.flow || 'none'
      break
    case 'vmess':
      form.vmess_id = settings.uuid || ''
      form.vmess_aid = Number(settings.alter_id ?? settings.alterId ?? 0)
      break
    case 'shadowsocks':
      form.ss_method = settings.method || form.ss_method
      form.ss_password = settings.password || ''
      form.network = settings.network || form.network
      break
    case 'dokodemo-door':
      form.dokodemo_address = settings.address || ''
      form.dokodemo_port = Number(settings.port || 0) || null
      form.network = settings.network || form.network
      break
  }

  switch (transportNetwork) {
    case 'ws':
      form.stream_settings.ws_settings.path = normalizeStringValue(wsSettings.path || settings.path) || '/'
      form.stream_settings.ws_settings.host = firstStringValue(wsHeaders.Host || wsSettings.host || settings.host)
      break
    case 'http':
      form.stream_settings.http_settings.path = normalizeStringValue(httpSettings.path || settings.path) || '/'
      form.stream_settings.http_settings.host = joinCommaValues(preferStructuredValue(httpSettings.host, settings.host))
      break
    case 'grpc':
      form.stream_settings.grpc_settings.service_name = normalizeStringValue(grpcSettings.serviceName || grpcSettings.service_name || settings.serviceName || settings.service_name)
      form.stream_settings.grpc_settings.multi_mode = normalizeBooleanValue(grpcSettings.multiMode ?? grpcSettings.multi_mode)
      break
    case 'quic':
      form.stream_settings.quic_settings.security = normalizeStringValue(quicSettings.security) || 'none'
      form.stream_settings.quic_settings.key = normalizeStringValue(quicSettings.key)
      form.stream_settings.quic_settings.header_type = normalizeStringValue(quicHeader.type || quicSettings.headerType) || 'none'
      break
    case 'tcp':
      if (tcpHeader.type === 'http' || settings.headerType === 'http') {
        form.stream_settings.tcp_settings.is_http = true
        form.stream_settings.tcp_settings.http_settings.path = firstStringValue(tcpRequest.path || settings.path) || '/'
        form.stream_settings.tcp_settings.http_settings.host = joinCommaValues(preferStructuredValue(tcpRequestHeaders.Host, settings.host))
      }
      break
  }

  return form
}

const buildTransportPayload = () => {
  const network = inboundForm.stream_settings.network || 'tcp'
  const payload = { network }

  if (network === 'ws') {
    const path = normalizeStringValue(inboundForm.stream_settings.ws_settings.path) || '/'
    const host = normalizeStringValue(inboundForm.stream_settings.ws_settings.host)
    payload.path = path
    if (host) payload.host = host
    payload.ws_settings = {
      path,
      ...(host ? { headers: { Host: host } } : {})
    }
  }

  if (network === 'http') {
    const path = normalizeStringValue(inboundForm.stream_settings.http_settings.path) || '/'
    const hostList = splitCommaValues(inboundForm.stream_settings.http_settings.host)
    payload.path = path
    if (hostList[0]) payload.host = hostList[0]
    payload.http_settings = {
      path,
      ...(hostList.length ? { host: hostList } : {})
    }
  }

  if (network === 'grpc') {
    const serviceName = normalizeStringValue(inboundForm.stream_settings.grpc_settings.service_name)
    const multiMode = !!inboundForm.stream_settings.grpc_settings.multi_mode
    if (serviceName) payload.serviceName = serviceName
    payload.grpc_settings = {
      ...(serviceName ? { serviceName } : {}),
      multiMode
    }
  }

  if (network === 'quic') {
    const security = normalizeStringValue(inboundForm.stream_settings.quic_settings.security) || 'none'
    const key = normalizeStringValue(inboundForm.stream_settings.quic_settings.key)
    const headerType = normalizeStringValue(inboundForm.stream_settings.quic_settings.header_type) || 'none'

    if (security !== 'none' && !key) {
      throw new Error('QUIC 开启加密时必须填写密钥')
    }

    payload.quic_settings = {
      security,
      ...(key ? { key } : {}),
      header: {
        type: headerType
      }
    }
  }

  if (network === 'tcp' && inboundForm.stream_settings.tcp_settings.is_http) {
    const path = normalizeStringValue(inboundForm.stream_settings.tcp_settings.http_settings.path) || '/'
    const hostList = splitCommaValues(inboundForm.stream_settings.tcp_settings.http_settings.host)
    payload.headerType = 'http'
    payload.path = path
    if (hostList[0]) payload.host = hostList[0]
    payload.tcp_settings = {
      header: {
        type: 'http',
        request: {
          path: [path],
          ...(hostList.length ? { headers: { Host: hostList } } : {})
        }
      }
    }
  }

  return payload
}

const buildClientSecurityPayload = () => {
  const payload = {}
  const fingerprint = normalizeStringValue(inboundForm.stream_settings.client_settings.fingerprint)
  if (clientFingerprintVisible.value && fingerprint) {
    payload.fingerprint = fingerprint
    payload.fp = fingerprint
  }

  if (allowInsecureVisible.value) {
    payload.allowInsecure = !!inboundForm.stream_settings.client_settings.allow_insecure
  }

  return payload
}

const buildTLSCertificatePayload = () => {
  if (!tlsSettingsEnabled.value) {
    return {}
  }

  const tlsSettings = inboundForm.stream_settings.tls_settings || {}
  const domain = normalizeStringValue(tlsSettings.server_name)
  if (!domain) {
    throw new Error('启用 TLS 时请选择证书域名')
  }

  const payload = {
    security: 'tls',
    sni: domain,
    server_name: domain,
    tls_domain: domain
  }

  const alpn = splitCommaValues(tlsSettings.alpn)
  if (alpn.length) {
    payload.alpn = alpn.join(',')
  }

  return payload
}

const buildRealityPayload = () => {
  if (!realitySettingsEnabled.value) {
    return {}
  }

  const realitySettings = inboundForm.stream_settings.reality_settings || {}
  const dest = normalizeStringValue(realitySettings.dest)
  const serverNames = splitCommaValues(realitySettings.server_names)
  const privateKey = normalizeStringValue(realitySettings.private_key)
  const publicKey = normalizeStringValue(realitySettings.public_key)
  const shortIds = splitCommaValues(realitySettings.short_ids)
  const xver = Number(realitySettings.xver || 0) || 0

  if (!dest) {
    throw new Error('Reality 需要填写目标地址')
  }
  if (!serverNames.length) {
    throw new Error('Reality 需要填写至少一个 Server Name')
  }
  if (!privateKey) {
    throw new Error('Reality 需要填写私钥')
  }
  for (const sid of shortIds) {
    if (!/^[0-9a-fA-F]{0,16}$/.test(sid) || sid.length % 2 !== 0) {
      throw new Error(`Reality Short ID "${sid}" 必须是偶数长度的 16 进制字符（最多 16 位）`)
    }
  }

  return {
    security: 'reality',
    sni: serverNames[0],
    server_name: serverNames[0],
    ...(publicKey ? { publicKey, pbk: publicKey } : {}),
    ...(shortIds[0] ? { shortId: shortIds[0], sid: shortIds[0] } : {}),
    privateKey,
    reality_settings: {
      show: !!realitySettings.show,
      dest,
      xver,
      serverNames,
      privateKey,
      shortIds: shortIds.length ? shortIds : ['']
    }
  }
}

const buildProxyPayload = () => {
  const isEdit = dialogMode.value === 'edit' && inboundForm.id
  const listenValue = normalizeStringValue(inboundForm.listen)
  const payload = {
    name: normalizeStringValue(inboundForm.remark),
    protocol: inboundForm.protocol,
    port: inboundForm.port,
    host: listenValue,
    node_id: inboundForm.node_id || null,
    enabled: inboundForm.enable,
    remark: normalizeStringValue(inboundForm.remark),
    settings: {}
  }
  if (isEdit && !inboundForm.node_id && inboundForm._initial_node_id) {
    payload.clear_node = true
  }
  if (isEdit && !listenValue && inboundForm._initial_listen) {
    payload.clear_host = true
  }

  const isSS = inboundForm.protocol === 'shadowsocks'
  const tlsPayload = isSS ? {} : buildTLSCertificatePayload()
  const realityPayload = isSS ? {} : buildRealityPayload()
  const clientSecurityPayload = isSS ? {} : buildClientSecurityPayload()
  const transportPayload = isSS ? {} : buildTransportPayload()

  switch (inboundForm.protocol) {
    case 'trojan':
      payload.settings = {
        password: inboundForm.trojan_password,
        ...transportPayload,
        ...clientSecurityPayload,
        tls: true,
        ...tlsPayload
      }
      break
    case 'vless': {
      const flow = inboundForm.vless_flow === 'none' ? '' : inboundForm.vless_flow
      const security = realitySettingsEnabled.value ? 'reality' : (tlsSettingsEnabled.value ? 'tls' : 'none')
      const network = inboundForm.stream_settings.network || 'tcp'
      if (flow && flow.startsWith('xtls-rprx-vision')) {
        if (network !== 'tcp' || (security !== 'tls' && security !== 'reality')) {
          throw new Error('xtls-rprx-vision 流控仅支持 TCP + TLS 或 Reality')
        }
      }
      payload.settings = {
        uuid: inboundForm.vless_id,
        flow,
        ...transportPayload,
        ...clientSecurityPayload,
        ...(realitySettingsEnabled.value ? realityPayload : {
          security,
          ...tlsPayload
        })
      }
      break
    }
    case 'vmess':
      payload.settings = {
        uuid: inboundForm.vmess_id,
        alter_id: inboundForm.vmess_aid,
        alterId: inboundForm.vmess_aid,
        ...transportPayload,
        ...clientSecurityPayload,
        security: tlsSettingsEnabled.value ? 'tls' : 'none',
        ...tlsPayload
      }
      break
    case 'shadowsocks':
      payload.settings = {
        method: inboundForm.ss_method,
        password: inboundForm.ss_password,
        network: String(inboundForm.network || 'tcp,udp').replace('+', ',')
      }
      break
    default:
      payload.settings = {
        ...transportPayload,
        ...(tlsSettingsEnabled.value ? tlsPayload : {})
      }
      break
  }

  return payload
}

// 添加fallback
const addFallback = () => {
  if (!inboundForm.trojan_fallbacks) {
    inboundForm.trojan_fallbacks = []
  }
  
  inboundForm.trojan_fallbacks.push({
    dest: '',
    port: null
  })
}

// 删除fallback
const removeFallback = (index) => {
  inboundForm.trojan_fallbacks.splice(index, 1)
}

// 保存入站
const saveInbound = async () => {
  if (!inboundFormRef.value) return
  
  await inboundFormRef.value.validate(async (valid) => {
    if (!valid) return
    
    submitting.value = true
    const isEdit = dialogMode.value === 'edit' && inboundForm.id
    try {
      const submittingData = buildProxyPayload()
      const response = isEdit
        ? await api.put(`/proxies/${inboundForm.id}`, submittingData, { silent: true })
        : await api.post('/proxies', submittingData, { silent: true })
      const result = unwrapApiData(response)

      if (result?.id || result?.port || result?.name) {
        ElMessage.success(submittingData.node_id
          ? '配置已保存，请查看节点同步状态'
          : isEdit ? '更新代理成功' : '添加代理成功')
        addInboundDialogVisible.value = false
        await Promise.all([loadInbounds(), loadNodes()])
      } else {
        ElMessage.error(result?.message || (isEdit ? '更新代理失败' : '添加代理失败'))
      }
    } catch (error) {
      console.error('Failed to save inbound:', error)
      const conflictName = error?.response?.data?.details?.conflicting_proxy_name || error?.details?.conflicting_proxy_name
      const baseMsg = extractErrorMessage(error) || '未知错误'
      const detailMsg = conflictName ? `${baseMsg}（冲突代理：${conflictName}）` : baseMsg
      ElMessage.error(`${isEdit ? '更新代理失败' : '添加代理失败'}: ${detailMsg}`)
    } finally {
      submitting.value = false
    }
  })
}

// 编辑入站
const editInbound = async (row) => {
  dialogMode.value = 'edit'
  dialogLoading.value = true
  loadCertificates()
  resetInboundForm()
  addInboundDialogVisible.value = true

  try {
    const response = await api.get(`/proxies/${row.id}`)
    const proxyData = unwrapApiData(response)
    const normalized = normalizeProxyToInboundForm(proxyData)
    Object.assign(inboundForm, normalized)
    validateTrojanForm()
  } catch (error) {
    console.error('加载入站详情失败:', error)
    ElMessage.error(`加载入站详情失败: ${extractErrorMessage(error) || '未知错误'}`)
    addInboundDialogVisible.value = false
  } finally {
    dialogLoading.value = false
  }
}

// 切换状态
const toggleStatus = (row) => {
  const action = row.enable ? '停止' : '启动'
  ElMessageBox.confirm(`确定要${action}代理 #${row.id}（${getInboundNodeLabel(row)} · ${row.port}） 吗?`, '提示', {
    confirmButtonText: '确定',
    cancelButtonText: '取消',
    type: 'warning'
  }).then(async () => {
    try {
      const response = await api.post(`/proxies/${row.id}/toggle`, null, { silent: true })
      const result = unwrapApiData(response)
      if (typeof result?.enabled === 'boolean') {
        row.enable = result.enabled
        row.health = result.enabled ? 'pending' : 'disabled'
        row.probe = null
        ElMessage.success(`${action}代理成功`)
        if (row.node_id) {
          refreshAll()
        }
      } else {
        ElMessage.error(result?.message || `${action}代理失败`)
      }
    } catch (error) {
      console.error(`Failed to ${action} inbound:`, error)
      ElMessage.error(`${action}代理失败: ${extractErrorMessage(error) || '未知错误'}`)
    }
  }).catch(() => {
    // 取消操作
  })
}

// 删除入站
const deleteInbound = (row) => {
  ElMessageBox.confirm(`确定要删除代理 #${row.id}（${getInboundNodeLabel(row)} · ${row.port}） 吗?`, '警告', {
    confirmButtonText: '确定',
    cancelButtonText: '取消',
    type: 'warning'
  }).then(async () => {
    try {
      const response = await api.delete(`/proxies/${row.id}`)
      const result = unwrapApiData(response)
      if (result?.message || result === '' || result == null) {
        ElMessage.success('删除入站成功')
        await Promise.all([loadInbounds(), loadNodes()])
      } else {
        ElMessage.error(result?.message || '删除入站失败')
      }
    } catch (error) {
      console.error('Failed to delete inbound:', error)
      ElMessage.error(`删除入站失败: ${extractErrorMessage(error) || '未知错误'}`)
    }
  }).catch(() => {
    // 取消删除
  })
}

// 复制链接
const copyLink = async (row) => {
  try {
    // 获取链接
    let link = '';
    // 使用API获取实际链接
    try {
      const response = await api.get(`/proxies/${row.id}/link`)
      const result = unwrapApiData(response)
      if (result?.link) {
        link = result.link
      } else {
        throw new Error('API返回链接为空')
      }
    } catch (apiError) {
      console.error('API获取链接失败:', apiError);
      // 使用本地生成备用链接
      link = getLocalGeneratedLink(row);
      ElMessage.warning('使用本地生成的链接');
    }
    
    // 确保链接有效
    if (!link) {
      throw new Error('无法生成有效链接');
    }
    
    // 使用更可靠的剪贴板复制方法
    try {
      // 先尝试使用navigator.clipboard
      await navigator.clipboard.writeText(link);
    } catch (clipError) {
      console.error('剪贴板API失败，使用备用方法:', clipError);
      // 备用复制方法
      const textarea = document.createElement('textarea');
      textarea.value = link;
      textarea.style.position = 'fixed';
      document.body.appendChild(textarea);
      textarea.select();
      document.execCommand('copy');
      document.body.removeChild(textarea);
    }
    
    ElMessage.success('链接已复制到剪贴板');
  } catch (error) {
    console.error('复制链接失败:', error);
    ElMessage.error(`复制链接失败: ${extractErrorMessage(error) || '未知错误'}`);
  }
}

// 生成本地链接(备用)
const getLocalGeneratedLink = (row) => {
  const protocol = row.protocol
  const fallbackServer = resolveLocalFallbackServer(row)
  const linkHost = fallbackServer.includes(':') && !fallbackServer.startsWith('[')
    ? `[${fallbackServer}]`
    : fallbackServer
  const settings = row?.settings || {}
  const port = [settings.external_port, settings.externalPort, settings.server_port, settings.serverPort]
    .map(Number)
    .find(value => Number.isInteger(value) && value >= 1 && value <= 65535) ?? row.port
  let link = ''
  
  switch (protocol) {
    case 'vmess':
      {
        if (!settings.uuid) {
          ElMessage.warning('该入站缺少 UUID 凭据，无法生成分享链接')
          return ''
        }
        const fp = getSettingString(settings, 'fp', 'fingerprint')
        const alpn = getSettingString(settings, 'alpn')
        const vmessConfig = {
          v: '2',
          ps: getInboundName(row) || '',
          add: fallbackServer,
          port: String(port ?? ''),
          id: settings.uuid,
          aid: String(settings.alter_id ?? settings.alterId ?? 0),
          scy: getSettingString(settings, 'scy', 'cipher') || 'auto',
          net: settings.network || 'tcp',
          type: getSettingString(settings, 'type') || 'none',
          host: getSettingString(settings, 'host') || '',
          path: getSettingString(settings, 'path') || '',
          tls: settings.security === 'tls' || settings.tls === true ? 'tls' : '',
          sni: getSettingString(settings, 'sni', 'server_name'),
          alpn,
          fp
        }
        if (settings.allowInsecure === true) vmessConfig.allowInsecure = true
        link = `vmess://${encodeBase64UTF8(JSON.stringify(vmessConfig))}`
      }
      break;
    case 'vless':
      {
        if (!settings.uuid) {
          ElMessage.warning('该代理缺少 UUID 凭据，无法生成分享链接')
          return ''
        }
        const params = new URLSearchParams()
        const network = getSettingString(settings, 'network') || 'tcp'
        params.set('encryption', 'none')
        params.set('security', getSettingString(settings, 'security') || 'none')
        params.set('type', network)
        const sni = getSettingString(settings, 'sni', 'server_name')
        if (sni) params.set('sni', sni)
        const host = getSettingString(settings, 'host')
        if (host) params.set('host', host)
        const path = getSettingString(settings, 'path')
        if (path) params.set('path', path)
        if (network === 'grpc') {
          const serviceName = getSettingString(settings, 'serviceName')
          if (serviceName) params.set('serviceName', serviceName)
          params.set('mode', getSettingString(settings, 'mode') || 'gun')
        }
        const alpn = getSettingString(settings, 'alpn')
        if (alpn) params.set('alpn', alpn)
        const flow = getSettingString(settings, 'flow')
        if (flow) params.set('flow', flow)
        const pbk = getSettingString(settings, 'pbk', 'publicKey')
        if (pbk) params.set('pbk', pbk)
        const sid = getSettingString(settings, 'sid', 'shortId')
        if (sid) params.set('sid', sid)
        const fp = getSettingString(settings, 'fp', 'fingerprint')
        if (fp) params.set('fp', fp)
        if (settings.allowInsecure === true) params.set('allowInsecure', '1')
        link = `vless://${settings.uuid}@${linkHost}:${port}?${params.toString()}#${encodeURIComponent(getInboundName(row))}`
      }
      break;
    case 'trojan':
      {
        if (!settings.password) {
          ElMessage.warning('该代理缺少密码凭据，无法生成分享链接')
          return ''
        }
        const password = settings.password
        const network = getSettingString(settings, 'network') || 'tcp'
        let sni = fallbackServer
        if (getSettingString(settings, 'sni', 'server_name')) {
          sni = getSettingString(settings, 'sni', 'server_name')
        }

        // 标准Trojan链接格式
        const params = new URLSearchParams()
        params.set('security', getSettingString(settings, 'security') || 'tls')
        params.set('sni', sni)
        if (network !== 'tcp') {
          params.set('type', network)
          const host = getSettingString(settings, 'host')
          if (host) params.set('host', host)
          const path = getSettingString(settings, 'path')
          if (path) params.set('path', path)
          if (network === 'grpc') {
            const serviceName = getSettingString(settings, 'serviceName')
            if (serviceName) params.set('serviceName', serviceName)
            params.set('mode', getSettingString(settings, 'mode') || 'gun')
          }
        }
        const alpn = getSettingString(settings, 'alpn')
        if (alpn) params.set('alpn', alpn)
        const fp = getSettingString(settings, 'fp', 'fingerprint')
        if (fp) params.set('fp', fp)
        if (settings.allowInsecure === true) params.set('allowInsecure', '1')
        link = `trojan://${encodeURIComponent(password)}@${linkHost}:${port}?${params.toString()}#${encodeURIComponent(getInboundName(row))}`
      }
      break;
    case 'shadowsocks':
      {
        if (!settings.password) {
          ElMessage.warning('该代理缺少密码凭据，无法生成分享链接')
          return ''
        }
        const method = getSettingString(settings, 'method') || 'aes-256-gcm'
        const userinfo = encodeBase64UTF8(`${method}:${settings.password}`).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
        link = `ss://${userinfo}@${linkHost}:${port}#${encodeURIComponent(getInboundName(row))}`
      }
      break;
    default:
      link = `${protocol}://${linkHost}:${port}#${encodeURIComponent(getInboundName(row))}`
  }
  
  return link
}

const randomBytesBase64 = (byteLen) => {
  const bytes = new Uint8Array(byteLen)
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(bytes)
  } else {
    for (let i = 0; i < byteLen; i += 1) bytes[i] = Math.floor(Math.random() * 256)
  }
  let binary = ''
  bytes.forEach((b) => { binary += String.fromCharCode(b) })
  return window.btoa(binary)
}

// 生成随机密码 / SS-2022 Base64 密钥
const generateRandomPassword = () => {
  let result = ''
  if (inboundForm.protocol === 'shadowsocks' && isSS2022Method(inboundForm.ss_method)) {
    const keyBytes = inboundForm.ss_method === '2022-blake3-aes-128-gcm' ? 16 : 32
    result = randomBytesBase64(keyBytes)
  } else {
    const chars = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789'
    const length = 16
    const bytes = new Uint8Array(length)
    if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
      crypto.getRandomValues(bytes)
    }
    for (let i = 0; i < length; i++) {
      const idx = bytes[i] ? bytes[i] % chars.length : Math.floor(Math.random() * chars.length)
      result += chars.charAt(idx)
    }
  }
  
  if (inboundForm.protocol === 'shadowsocks') {
    inboundForm.ss_password = result
  } else if (inboundForm.protocol === 'trojan') {
    inboundForm.trojan_password = result
  }
  
  return result
}

const generateRandomShortId = () => {
  const bytes = new Uint8Array(8)
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(bytes)
  } else {
    for (let i = 0; i < bytes.length; i += 1) bytes[i] = Math.floor(Math.random() * 256)
  }
  const shortId = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
  inboundForm.stream_settings.reality_settings.short_ids = shortId
  return shortId
}

const generateRealityKeypair = async () => {
  generatingRealityKeys.value = true
  try {
    const response = await api.post('/proxies/reality-keypair', null, { silent: true })
    const data = unwrapApiData(response)
    if (!data?.private_key) {
      throw new Error('服务端未返回私钥')
    }
    inboundForm.stream_settings.reality_settings.private_key = data.private_key
    inboundForm.stream_settings.reality_settings.public_key = data.public_key || ''
    if (!normalizeStringValue(inboundForm.stream_settings.reality_settings.short_ids) && data.short_id) {
      inboundForm.stream_settings.reality_settings.short_ids = data.short_id
    }
    ElMessage.success('已生成 X25519 密钥对')
  } catch (error) {
    ElMessage.error(`生成 Reality 密钥对失败: ${extractErrorMessage(error) || '未知错误'}`)
  } finally {
    generatingRealityKeys.value = false
  }
}

const copyCurrentQrLink = async () => {
  if (!currentQrCodeLink.value) return
  try {
    await navigator.clipboard.writeText(currentQrCodeLink.value)
    ElMessage.success('已复制分享链接')
  } catch {
    ElMessage.error('复制失败，请手动复制')
  }
}

// 生成随机端口（避开已有代理端口与 Xray 内部 API 端口段）
const generateRandomPort = () => {
  const used = new Set(inbounds.value.map((item) => Number(item.port)).filter(Boolean))
  for (let attempt = 0; attempt < 200; attempt += 1) {
    const candidate = Math.floor(Math.random() * 50000) + 10000
    if (!used.has(candidate) && (candidate < 63000 || candidate > 65047)) {
      return candidate
    }
  }
  return Math.floor(Math.random() * 50000) + 10000
}

// 生成UUID
const generateUUID = () => {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, function(c) {
    const r = Math.random() * 16 | 0
    const v = c === 'x' ? r : (r & 0x3 | 0x8)
    return v.toString(16)
  })
}

// 获取分享链接
const getShareLink = async (row) => {
  try {
    const response = await api.get(`/proxies/${row.id}/link`)
    const result = unwrapApiData(response)
    if (result?.link) {
      return result.link
    }
    throw new Error('API返回链接为空')
  } catch (apiError) {
    console.error('API获取链接失败:', apiError)
    ElMessage.warning('使用本地生成的链接')
    return getLocalGeneratedLink(row)
  }
}

// 显示二维码
const showQrCode = async (row) => {
  try {
    // 获取链接
    const link = await getShareLink(row)
    currentQrCodeLink.value = link
    currentQrCodeInfo.value = row
    qrCodeDialogVisible.value = true
    
    // 等待DOM更新
    await nextTick()
    
    // 生成二维码
    const qrElement = document.getElementById('qrcode-display')
    if (qrElement) {
      // 清空已有内容
      qrElement.innerHTML = ''
      
      QRCode.toCanvas(link, {
        width: 256,
        margin: 1,
        color: {
          dark: '#000000',
          light: '#ffffff'
        }
      }).then(canvas => {
        qrElement.appendChild(canvas)
      }).catch(err => {
        console.error('QRCode generation error:', err)
        ElMessage.error(`生成二维码失败: ${extractErrorMessage(err) || '未知错误'}`)
      })
    }
  } catch (error) {
    console.error('Failed to show QR code:', error)
    ElMessage.error(`生成二维码失败: ${extractErrorMessage(error) || '未知错误'}`)
  }
}

// 下载二维码
const downloadQrCode = async () => {
  try {
    if (!currentQrCodeInfo.value) return
    
    // 获取QR码 canvas
    const qrCanvas = document.getElementById('qrcode-display')?.querySelector('canvas')
    if (!qrCanvas) {
      ElMessage.error('未找到二维码画布')
      return
    }
    
    // 创建临时canvas
    const canvas = document.createElement('canvas')
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('无法获取canvas上下文')
    
    // 设置画布大小
    canvas.width = 300
    canvas.height = 350
    
    // 填充白色背景
    ctx.fillStyle = '#ffffff'
    ctx.fillRect(0, 0, canvas.width, canvas.height)
    
    // 绘制二维码
    ctx.drawImage(qrCanvas, 22, 20, 256, 256)
    
    // 绘制协议名称
    ctx.font = 'bold 16px Arial'
    ctx.fillStyle = '#333333'
    ctx.textAlign = 'center'
    ctx.fillText(currentQrCodeInfo.value.protocol.toUpperCase(), canvas.width / 2, 296)
    
    // 绘制备注
    ctx.font = '14px Arial'
    ctx.fillStyle = '#666666'
    ctx.fillText(currentQrCodeInfo.value.remark, canvas.width / 2, 320)
    
    // 转换为图片并下载
    const link = document.createElement('a')
    link.download = `${currentQrCodeInfo.value.protocol}-${currentQrCodeInfo.value.remark}.png`
    link.href = canvas.toDataURL('image/png')
    link.click()
    
    ElMessage.success('二维码已下载')
  } catch (error) {
    console.error('Failed to download QR code:', error)
    ElMessage.error(`下载二维码失败: ${extractErrorMessage(error) || '未知错误'}`)
  }
}
</script>

<style scoped>
.inbounds-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
  padding: 18px 20px;
  background: linear-gradient(135deg, #ffffff 0%, #f7faff 100%);
  border-radius: 16px;
  box-shadow: 0 10px 30px rgba(15, 23, 42, 0.06);
  border: 1px solid rgba(148, 163, 184, 0.16);
}

.page-heading {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.title {
  font-size: 22px;
  font-weight: 700;
  color: var(--el-text-color-primary, #1f2937);
  letter-spacing: 0.02em;
}

.page-subtitle {
  font-size: 13px;
  color: var(--el-text-color-secondary, #6b7280);
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  justify-content: flex-end;
}

.header-actions :deep(.el-button + .el-button) {
  margin-left: 0;
}

.add-btn {
  font-size: 13px;
  padding: 10px 18px;
}

.auto-proxy-form :deep(.el-form-item__content) {
  align-items: flex-start;
}

.auto-proxy-priority {
  display: grid;
  grid-template-columns: repeat(2, minmax(180px, 1fr));
  gap: 12px;
  width: 100%;
  min-height: 94px;
}

.priority-row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.priority-index {
  width: 76px;
  flex: 0 0 auto;
  color: var(--color-text-regular, #606266);
  font-size: 13px;
  white-space: nowrap;
}

.priority-select {
  min-width: 0;
  flex: 1 1 auto;
}

.form-tips {
  width: 100%;
  margin-top: 8px;
  color: #909399;
  font-size: 12px;
  line-height: 1.6;
}

.overview-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.overview-card {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 16px 18px;
  border-radius: 14px;
  background: linear-gradient(180deg, rgba(255, 255, 255, 0.96) 0%, rgba(248, 250, 252, 0.96) 100%);
  border: 1px solid rgba(148, 163, 184, 0.14);
  box-shadow: 0 8px 24px rgba(15, 23, 42, 0.04);
}

.overview-label {
  font-size: 12px;
  color: var(--el-text-color-secondary, #6b7280);
}

.overview-value {
  font-size: 24px;
  font-weight: 700;
  color: var(--el-text-color-primary, #111827);
}

.overview-value.is-success {
  color: #16a34a;
}

.overview-value.is-danger {
  color: #dc2626;
}

.toolbar-card {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 16px;
  flex-wrap: wrap;
  padding: 16px 18px;
  border-radius: 14px;
  background: rgba(255, 255, 255, 0.96);
  border: 1px solid rgba(148, 163, 184, 0.14);
  box-shadow: 0 8px 24px rgba(15, 23, 42, 0.04);
}

.toolbar-filters {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.toolbar-filters .el-select {
  width: 124px;
}

.toolbar-search {
  width: 220px;
  flex: 1 1 200px;
  max-width: 240px;
}

.toolbar-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  flex-wrap: wrap;
}

.toolbar-summary {
  font-size: 12px;
  color: var(--el-text-color-secondary, #6b7280);
}

:deep(.toolbar-batch-btn.el-button) {
  height: 34px;
  margin: 0;
  padding: 0 14px !important;
  border-radius: 12px;
  border: 1px solid transparent;
  font-size: 12px;
}

:deep(.toolbar-batch-btn.el-button.is-disabled) {
  opacity: 0.5;
}

:deep(.toolbar-batch-btn--success.el-button) {
  color: #166534;
  background: #edfdf3;
  border-color: #bbf7d0;
  box-shadow: none;
}

:deep(.toolbar-batch-btn--warning.el-button) {
  color: #b45309;
  background: #fff7ed;
  border-color: #fed7aa;
  box-shadow: none;
}

:deep(.toolbar-batch-btn--danger.el-button) {
  color: #b91c1c;
  background: #fef2f2;
  border-color: #fecaca;
  box-shadow: none;
}

:deep(.inbounds-table.el-table) {
  width: 100%;
  table-layout: auto;
  background-color: var(--el-bg-color, #fff);
  border-radius: 18px;
  overflow: hidden;
  box-shadow: 0 16px 40px rgba(15, 23, 42, 0.05);
  font-size: 13px;
}

:deep(.inbounds-table.el-table--border) {
  border: 1px solid rgba(148, 163, 184, 0.16);
}

:deep(.inbounds-table .el-table__header th) {
  background: #f8fafc;
  font-weight: 600;
  color: #475569;
  font-size: 12px;
  letter-spacing: 0.02em;
}

:deep(.inbounds-table .el-table__cell) {
  vertical-align: top;
}

:deep(.inbounds-table .cell) {
  padding: 12px 12px;
  line-height: 1.4;
  white-space: normal;
  overflow: hidden;
  text-overflow: ellipsis;
}

:deep(.inbounds-table .el-table__body tr:hover > td) {
  background-color: #f8fbff;
}

:deep(.inbounds-table.el-table--striped .el-table__body tr.el-table__row--striped > td) {
  background-color: #fcfdff;
}

:deep(.el-button--small) {
  font-size: 12px;
}

.protocol-tag {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  padding: 4px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}

.protocol-tag.vmess {
  background-color: #eaf2ff;
  color: #3568d4;
}

.protocol-tag.vless {
  background-color: #eaf8ef;
  color: #23935a;
}

.protocol-tag.trojan {
  background-color: #fff4e5;
  color: #c97710;
}

.protocol-tag.shadowsocks {
  background-color: #ffecec;
  color: #dc4c64;
}

.protocol-tag.dokodemo-door {
  background-color: #f3f4f6;
  color: #4b5563;
}

.status-tag {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-height: 24px;
  padding: 3px 10px;
  border-radius: 999px;
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}

.status-tag.running {
  background-color: #edf9f0;
  color: #1f9d55;
}

.status-tag.stopped {
  background-color: #fef0f0;
  color: #d64545;
}

.service-cell {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}

.service-cell__header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.service-name {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 14px;
  font-weight: 600;
  color: var(--el-text-color-primary, #111827);
}

.service-cell__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 6px 12px;
  font-size: 12px;
  color: var(--el-text-color-secondary, #6b7280);
}

.service-cell__server {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 12px;
  color: #334155;
  background: #f8fafc;
  border: 1px solid rgba(148, 163, 184, 0.14);
  border-radius: 10px;
  padding: 6px 10px;
}

.detail-cell {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.detail-item {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.detail-item--status {
  align-items: center;
}

.detail-label {
  flex-shrink: 0;
  font-size: 12px;
  color: var(--el-text-color-secondary, #6b7280);
}

.detail-value {
  text-align: right;
  font-size: 13px;
  color: var(--el-text-color-primary, #334155);
  word-break: break-word;
}

.detail-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.operation-btns {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  flex-wrap: nowrap;
  gap: 6px;
  width: 100%;
}

.operation-btns .el-button {
  margin: 0 !important;
}

:deep(.operation-btns .el-button) {
  min-width: 0;
  height: 30px;
  padding: 0 11px !important;
  border-radius: 10px;
  box-shadow: none;
}

:deep(.operation-btns .row-action.el-button) {
  border: 1px solid transparent;
  font-size: 12px;
  font-weight: 600;
}

:deep(.operation-btns .row-action--primary.el-button) {
  color: #1d4ed8;
  background: #eff6ff;
  border-color: #bfdbfe;
}

:deep(.operation-btns .row-action--success.el-button) {
  color: #15803d;
  background: #f0fdf4;
  border-color: #bbf7d0;
}

:deep(.operation-btns .row-action--warning.el-button) {
  color: #b45309;
  background: #fffbeb;
  border-color: #fde68a;
}

:deep(.operation-btns .row-action--more.el-button) {
  width: 30px;
  min-width: 30px;
  padding: 0 !important;
  color: #475569;
  background: #f8fafc;
  border-color: rgba(148, 163, 184, 0.2);
}

.pagination-container {
  display: flex;
  justify-content: flex-end;
  margin-top: 4px;
}

:deep(.el-pagination) {
  padding: 10px 0;
  font-weight: normal;
}

:deep(.el-pagination button) {
  min-width: 30px;
  height: 30px;
}

:deep(.el-pagination .el-select .el-input) {
  width: 104px;
}

.inbound-node-meta {
  float: right;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.form-tip {
  line-height: 1.55;
  font-size: 12px;
  color: var(--el-text-color-secondary, #909399);
  margin-top: 4px;
}

.cert-input {
  margin-top: 10px;
  padding: 10px;
  border: 1px solid var(--el-border-color-lighter, #ebeef5);
  border-radius: 4px;
  background-color: var(--el-fill-color-lighter, #f9f9f9);
}

.expiry-cell {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 6px;
}

.expiry-readonly {
  width: 100%;
  padding: 10px 12px;
  border: 1px solid var(--el-border-color-lighter, #ebeef5);
  border-radius: 8px;
  background-color: var(--el-fill-color-lighter, #f9f9f9);
}

.expiry-readonly__value {
  font-size: 14px;
  font-weight: 600;
  color: var(--el-text-color-primary, #303133);
}

.fallback-item {
  display: flex;
  align-items: center;
  margin-bottom: 10px;
  border: 1px dashed var(--el-border-color, #dcdfe6);
  padding: 10px;
  border-radius: 4px;
}

.qrcode-container {
  display: flex;
  flex-direction: column;
  align-items: center;
  padding: 10px 0 15px;
}

.qrcode {
  margin-bottom: 15px;
  padding: 10px;
  background: var(--el-bg-color, white);
  border-radius: 4px;
  box-shadow: 0 2px 12px 0 rgba(0, 0, 0, 0.1);
  display: flex;
  justify-content: center;
  align-items: center;
}

.protocol-name {
  font-size: 16px;
  font-weight: bold;
  margin-bottom: 5px;
  color: var(--el-text-color-primary, #333);
}

.remark {
  font-size: 14px;
  color: var(--el-text-color-regular, #666);
  margin-bottom: 10px;
}

@media (max-width: 1280px) {
  .overview-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .toolbar-card {
    flex-direction: column;
    align-items: stretch;
  }

  .toolbar-actions {
    justify-content: flex-start;
  }

  .service-cell__header {
    flex-direction: column;
    align-items: flex-start;
  }
}

@media (max-width: 768px) {
  .page-header {
    flex-direction: column;
    align-items: stretch;
  }

  .header-actions,
  .header-actions :deep(.el-button) {
    width: 100%;
    justify-content: center;
  }

  :global(.inbound-node-options .el-select-dropdown__item) {
    height: auto;
    padding: 8px 14px;
    white-space: normal;
    overflow-wrap: anywhere;
    line-height: 1.6;
  }

  .inbound-node-meta {
    display: block;
    float: none;
  }

  .auto-proxy-priority {
    grid-template-columns: 1fr;
  }

  .overview-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .toolbar-filters {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
    width: 100%;
  }

  .toolbar-actions {
    width: 100%;
  }

  .toolbar-search {
    grid-column: 1 / -1;
    width: 100%;
    max-width: none;
  }

  .toolbar-filters .el-select,
  .toolbar-filters > .el-button {
    width: 100%;
    margin-left: 0;
  }

  :deep(.inbounds-table .cell) {
    padding: 12px 10px;
  }

  .detail-item {
    flex-direction: column;
    align-items: flex-start;
    gap: 4px;
  }

  .detail-value {
    text-align: left;
  }

  .operation-btns {
    justify-content: flex-start;
  }

  .pagination-container {
    justify-content: center;
    overflow-x: auto;
  }
}

.probe-report { display: grid; gap: 4px; color: var(--el-text-color-regular); font-size: 12px; overflow-wrap: anywhere; }
.probe-report small, .action-owner { color: var(--el-text-color-secondary); font-size: 12px; }
.action-owner { margin-bottom: 8px; }
@media (max-width: 900px) {
  .inbounds-page :deep(.admin-sticky-chrome) { position: static !important; }
  .inbounds-page :deep(.inbounds-table .el-table__header-wrapper) { display:none; }
  .inbounds-page :deep(.inbounds-table .el-table__body), .inbounds-page :deep(.inbounds-table tbody) {display:block; width:100% !important;}
  .inbounds-page :deep(.inbounds-table tr) {display:block; position:relative; border-bottom:8px solid var(--el-bg-color-page);}
  .inbounds-page :deep(.inbounds-table td.el-table__cell) {display:block; width:100% !important; padding:0; border-right:0;}
  .inbounds-page :deep(.inbounds-table td.el-table-column--selection) {position:absolute; right:0; top:0; width:46px !important; z-index:1;}
  .service-cell__header {padding-right:36px;}
  .detail-item {flex-direction:row; justify-content:space-between; flex-wrap:wrap;}
  .header-actions, .toolbar-actions {display:flex;flex-wrap:wrap;}
  .toolbar-summary {width:100%;}
  .toolbar-actions .el-button {margin:0; padding:0 8px !important;}
  .operation-btns .el-button {min-height:40px;min-width:44px;}
  .action-owner {text-align:left;}
}
</style>
