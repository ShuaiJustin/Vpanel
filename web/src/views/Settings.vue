<template>
  <div class="settings-container">
    <header class="settings-heading">
      <h1 v-if="!isMobile">
        系统设置
      </h1>
      <button
        v-else-if="generalState === 'ready'"
        type="button"
        class="summary-toggle"
        :aria-expanded="showSummary"
        @click="showSummary = !showSummary"
      >
        运行状态 <el-icon><ArrowDown /></el-icon>
      </button>
      <div class="refresh-row">
        <span v-if="generalState === 'ready'">{{
          dirtyLabels.length ? dirtyLabels.length + ' 个分区未保存' : '读取于 ' + readAt
        }}</span>
        <el-button
          :disabled="busy || generalState === 'loading'"
          :icon="Refresh"
          @click="reload"
        >
          重新加载
        </el-button>
      </div>
    </header>
    <el-skeleton
      v-if="generalState === 'loading'"
      :rows="7"
      animated
    />
    <el-alert
      v-else-if="generalState === 'error'"
      type="error"
      show-icon
      :closable="false"
      title="未能读取系统设置"
      description="请重新加载。读取成功前，暂时无法编辑配置。"
    />
    <template v-else>
      <el-alert
        v-if="!canWrite"
        title="当前账号只有查看权限"
        type="info"
        show-icon
        :closable="false"
      />
      <el-alert
        v-if="conflict"
        ref="conflictAlert"
        title="配置已更新，本次未覆盖其他人的修改。请复制需要保留的内容，再重新加载。"
        type="error"
        show-icon
        :closable="false"
      />
      <el-alert
        v-if="runtimePanel.recoveryNotice"
        type="warning"
        :title="runtimePanel.recoveryNotice"
        show-icon
        :closable="false"
      />
      <el-alert
        v-if="runtimePanel.tlsWarning"
        type="error"
        title="请先修复面板证书，再重启服务"
        :description="runtimePanel.tlsWarning"
        show-icon
        :closable="false"
      />
      <div
        v-if="pending.length"
        class="restart-note"
        role="status"
      >
        <el-icon><Warning /></el-icon>
        <span><strong>重启后生效</strong> {{ pending.join('、') }}</span>
        <el-button
          v-if="canWrite"
          :disabled="busy || dirtyLabels.length > 0 || !!runtimePanel.tlsWarning"
          @click="restartPanel"
        >
          重启面板
        </el-button>
      </div>
      <div
        ref="sheet"
        class="settings-layout"
      >
        <nav
          class="settings-nav"
          aria-label="设置分区"
        >
          <button
            v-for="item in sections"
            :key="item.key"
            type="button"
            :aria-current="activeName === item.key ? 'page' : undefined"
            :disabled="busy"
            @click="selectSection(item.key)"
          >
            <el-icon><component :is="item.icon" /></el-icon>
            <span>{{ isMobile ? item.title : item.label }}</span>
            <i
              v-if="dirty(item.key)"
              aria-label="未保存"
            />
          </button>
        </nav>

        <aside
          v-show="isMobile && showSummary"
          class="runtime-strip mobile-runtime"
        >
          <div
            v-for="item in indicators"
            :key="item.title"
          >
            <span>{{ item.title }}</span><strong>{{ item.value }}</strong>
          </div>
        </aside>
        <article
          class="settings-sheet"
          :class="'section-' + activeName"
        >
          <div
            v-if="!['server', 'email', 'db'].includes(activeName)"
            class="sheet-header"
          >
            <div>
              <h2>{{ selected.heading }}</h2>
              <p>{{ selected.note }}</p>
            </div>
          </div>
          <div
            :inert="busy"
            :aria-busy="busy"
          >
            <div
              v-show="activeName === 'server'"
              class="server-columns"
            >
              <el-form
                :model="serverForm"
                :disabled="!canWrite"
                label-position="top"
                class="settings-form server-form"
                @submit.prevent
              >
                <section class="form-block">
                  <h2>站点信息</h2>
                  <div class="field-pair">
                    <el-form-item label="站点名称">
                      <el-input
                        v-model="serverForm.siteName"
                        placeholder="V Panel"
                      />
                    </el-form-item>
                    <el-form-item label="服务时区">
                      <el-select
                        v-model="serverForm.timezone"
                        filterable
                        style="width: 100%"
                      >
                        <el-option
                          v-for="zone in timezones"
                          :key="zone"
                          :value="zone"
                          :label="zone === 'Local' ? '跟随服务器时区' : zone"
                        />
                      </el-select>
                    </el-form-item>
                  </div>
                  <el-form-item label="站点描述">
                    <el-input
                      v-model="serverForm.siteDescription"
                      placeholder="面板简介（可选）"
                    />
                  </el-form-item>
                </section>
                <section class="form-block">
                  <h2>访问地址</h2>
                  <div class="field-pair wide-first">
                    <el-form-item label="对外访问地址">
                      <el-input
                        v-model="serverForm.publicUrl"
                        placeholder="https://panel.example.com:13212"
                      />
                    </el-form-item>
                    <el-form-item label="URL 基础路径">
                      <el-input
                        v-model="serverForm.panelBasePath"
                        placeholder="/"
                      />
                    </el-form-item>
                  </div>
                  <p class="field-caption">
                    此地址用于订阅和邀请链接。反向代理的子路径请单独填写。
                  </p>
                  <el-form-item label="允许的浏览器来源">
                    <el-input
                      v-model="serverForm.corsOrigins"
                      type="textarea"
                      :rows="2"
                      placeholder="多个来源用逗号或换行分隔"
                    />
                  </el-form-item>
                  <el-collapse
                    v-model="serverAdvancedSections"
                    class="advanced-collapse"
                  >
                    <el-collapse-item name="listen">
                      <template #title>
                        <span class="advanced-collapse-title">监听地址与端口</span>
                      </template>
                      <div class="field-pair">
                        <el-form-item label="监听地址">
                          <el-input
                            v-model="serverForm.panelListenIP"
                            placeholder="0.0.0.0"
                          />
                        </el-form-item>
                        <el-form-item label="监听端口">
                          <el-input-number
                            v-model="serverForm.panelPort"
                            :min="1"
                            :max="65535"
                          />
                        </el-form-item>
                      </div>
                      <p class="form-tips">
                        <template v-if="runtimePanel.containerPort">
                          Docker 只转发到容器端口
                          {{ runtimePanel.containerPort }}。更换端口需先调整部署映射和健康检查。
                        </template>
                        <template v-else>
                          保存和重启时都会检查端口。修改前请同步核对反向代理配置。
                        </template>
                      </p>
                    </el-collapse-item>
                  </el-collapse>
                </section>
                <section class="form-block">
                  <h2>
                    面板证书
                    <span class="plain-note">由反向代理处理 HTTPS 时可留空</span>
                  </h2>
                  <el-form-item label="选择证书">
                    <div
                      v-if="certificateError"
                      class="retry-row"
                      role="alert"
                    >
                      <span>证书列表加载失败</span>
                      <el-button @click="fetchCertList">
                        重新获取
                      </el-button>
                    </div>
                    <div
                      v-else
                      class="cert-picker"
                    >
                      <el-select
                        v-model="serverForm.selectedCertId"
                        placeholder="从证书管理中选择已申请的证书"
                        clearable
                        filterable
                        :loading="certListLoading"
                        style="flex: 1"
                      >
                        <el-option
                          v-for="cert in availableCerts"
                          :key="cert.id"
                          :label="`${cert.domain}（${cert.expiresLabel}）`"
                          :value="cert.id"
                        />
                        <template #empty>
                          <div style="padding: 10px; color: var(--el-text-color-secondary); font-size: 13px">
                            {{ certListLoading ? '加载中...' : '暂无可用证书。请先到「证书管理」申请或上传' }}
                          </div>
                        </template>
                      </el-select>
                      <el-button
                        type="primary"
                        :loading="applyingCert"
                        :disabled="!serverForm.selectedCertId"
                        @click="applyCertificate"
                      >
                        应用并保存
                      </el-button>
                    </div>
                  </el-form-item>
                  <button
                    type="button"
                    class="manual-cert-toggle-link"
                    :aria-expanded="showManualCertPaths"
                    @click="showManualCertPaths = !showManualCertPaths"
                  >
                    {{ showManualCertPaths ? '收起手动路径' : '手动填写证书和私钥路径' }}
                  </button><template v-if="showManualCertPaths">
                    <el-form-item label="TLS 证书路径">
                      <el-input
                        v-model="serverForm.panelCertPath"
                        placeholder="/app/certs/fullchain.pem"
                      />
                    </el-form-item>
                    <el-form-item label="TLS 私钥路径">
                      <el-input
                        v-model="serverForm.panelKeyPath"
                        placeholder="/app/certs/privkey.pem"
                      />
                    </el-form-item>
                  </template>
                  <p class="form-tips">
                    证书和私钥需成对填写，保存并重启后生效。
                    <template v-if="runtimePanel.originTLSName || serverForm.publicUrl">
                      证书须覆盖
                      {{ runtimePanel.originTLSName || serverForm.publicUrl }}。
                    </template>
                  </p>
                </section>
              </el-form>
              <aside class="runtime-strip server-aside">
                <h2>
                  <el-icon><Monitor /></el-icon>当前运行状态
                </h2>
                <dl>
                  <div>
                    <dt>公开地址</dt>
                    <dd>{{ runtimePublicUrlLabel }}</dd>
                  </div>
                  <div>
                    <dt>监听地址</dt>
                    <dd>{{ runtimeListenLabel }}</dd>
                  </div>
                  <div>
                    <dt>端口映射</dt>
                    <dd>{{ runtimePortMappingLabel }}</dd>
                  </div>
                  <div>
                    <dt>基础路径</dt>
                    <dd>{{ runtimePanel.basePath }}</dd>
                  </div>
                  <div>
                    <dt>时区</dt>
                    <dd>{{ runtimePanel.timezone }}</dd>
                  </div>
                  <div>
                    <dt>面板直连</dt>
                    <dd>{{ indicators[1].value }}</dd>
                  </div>
                </dl>
                <button
                  class="jump-link"
                  type="button"
                  @click="selectSection('db')"
                >
                  <el-icon><Coin /></el-icon>数据库<strong>{{ runtimeDatabaseLabel }}</strong><el-icon><ArrowRight /></el-icon>
                </button>
                <button
                  class="jump-link"
                  type="button"
                  @click="selectSection('email')"
                >
                  <el-icon><Message /></el-icon>邮件通知<strong>{{ smtpConfigured ? '已配置' : '未配置' }}</strong><el-icon><ArrowRight /></el-icon>
                </button>
                <button
                  type="button"
                  class="jump-link"
                  @click="router.push('/admin/audit-logs')"
                >
                  <el-icon><Document /></el-icon>配置变更记录<strong>操作审计</strong><el-icon><ArrowRight /></el-icon>
                </button>
                <p class="form-tips">
                  修改监听、基础路径、跨域来源、时区或证书后，需要重启面板。
                </p>
                <el-button
                  v-if="canWrite && !pending.length"
                  :disabled="dirtyLabels.length > 0 || !!runtimePanel.tlsWarning"
                  @click="restartPanel"
                >
                  重启面板
                </el-button>
              </aside>
            </div>
            <div v-show="activeName === 'tunnel'">
              <el-form
                :model="tunnelForm"
                :disabled="!canWrite"
                :label-position="settingsLabelPosition"
                :label-width="settingsLabelWidth"
                class="settings-form"
              >
                <div class="connection-toggle">
                  <button
                    type="button"
                    :aria-pressed="cloudTab === 'dns'"
                    @click="cloudTab = 'dns'"
                  >
                    域名解析 DNS{{ changed('dns') ? ' •' : '' }}
                  </button>
                  <button
                    type="button"
                    :aria-pressed="cloudTab === 'tunnel'"
                    @click="cloudTab = 'tunnel'"
                  >
                    Cloudflare Tunnel{{ changed('tunnelOnly') ? ' •' : '' }}
                  </button>
                </div>
                <div v-show="cloudTab === 'tunnel'">
                  <p
                    v-if="runtimePanel.tls"
                    class="form-tips"
                  >
                    面板已启用 HTTPS，请核对隧道回源协议及证书域名。
                  </p>
                  <section class="settings-section">
                    <div class="settings-section__header">
                      <div>
                        <h3 class="settings-section__title">
                          当前配置与运行状态
                        </h3>
                        <p class="settings-section__description">
                          自动汇总已保存的 Tunnel 配置、环境变量 Token 与当前面板转发目标
                        </p>
                      </div>
                    </div>

                    <div class="runtime-summary-grid">
                      <div class="runtime-summary-item">
                        <span class="runtime-summary-label">Tunnel 状态</span>
                        <strong class="runtime-summary-value">{{ runtimeTunnelStatusLabel }}</strong>
                      </div>
                      <div class="runtime-summary-item">
                        <span class="runtime-summary-label">Token 状态（脱敏预览）</span>
                        <strong class="runtime-summary-value">{{ runtimeTunnelTokenLabel }}</strong>
                      </div>
                      <div class="runtime-summary-item">
                        <span class="runtime-summary-label">生效公网地址</span>
                        <strong class="runtime-summary-value">{{ runtimeTunnelPublicUrlLabel }}</strong>
                      </div>
                      <div class="runtime-summary-item">
                        <span class="runtime-summary-label">源站转发目标</span>
                        <strong class="runtime-summary-value">{{ runtimeTunnelOriginLabel }}</strong>
                      </div>
                    </div>
                  </section>

                  <section class="settings-section">
                    <div class="settings-section__header">
                      <div>
                        <h3 class="settings-section__title">
                          基础配置
                        </h3>
                        <p class="settings-section__description">
                          保存 Token 与公网域名，可选自动联动面板对外访问地址与 CORS 来源
                        </p>
                      </div>
                    </div>

                    <el-form-item label="启用 Cloudflare Tunnel">
                      <el-switch v-model="tunnelForm.enabled" />
                    </el-form-item>

                    <el-form-item label="运行模式">
                      <el-radio-group v-model="tunnelForm.mode">
                        <el-radio value="host">
                          宿主机 cloudflared 服务
                        </el-radio>
                        <el-radio value="docker">
                          Docker Compose Sidecar
                        </el-radio>
                      </el-radio-group>
                      <div class="form-tips">
                        宿主机模式指向
                        <code>http://127.0.0.1:{{ runtimePanel.publishPort || runtimePanel.listenPort || 8080 }}</code>；Docker Sidecar 模式指向
                        <code>http://v-panel:{{ runtimePanel.listenPort || 8080 }}</code>
                      </div>
                    </el-form-item>

                    <el-form-item label="隧道公网地址">
                      <el-input
                        v-model="tunnelForm.publicUrl"
                        placeholder="https://panel.example.com"
                      />
                      <div class="form-tips">
                        填写在 Cloudflare Zero Trust → Networks → Tunnels 中配置的 Public Hostname（必须为
                        https://，不含路径）
                      </div>
                    </el-form-item>

                    <el-form-item label="Tunnel Token">
                      <el-input
                        v-model="tunnelForm.token"
                        autocomplete="new-password"
                        type="password"
                        show-password
                        :placeholder="
                          tunnelForm.tokenConfigured
                            ? '已配置，留空则保持不变'
                            : runtimeTunnel.tokenSource === 'env'
                              ? '已由环境变量配置，如需在面板覆盖请在此填写'
                              : '粘贴 Cloudflare Tunnel Token（eyJhIjoi...）'
                        "
                      />
                      <div
                        v-if="tunnelForm.tokenConfigured"
                        class="form-tips"
                      >
                        <el-checkbox v-model="tunnelForm.clearToken">
                          清除已保存的 Tunnel Token
                        </el-checkbox>
                      </div>
                    </el-form-item>

                    <el-form-item label="自动联动公网地址">
                      <el-switch v-model="tunnelForm.autoSyncPublicUrl" />
                      <div class="form-tips">
                        启用 Tunnel 且填写公网地址时，保存后自动同步到「服务器配置 →
                        对外访问地址」并加入「允许的浏览器来源 (CORS)」
                      </div>
                    </el-form-item>
                  </section>

                  <el-divider />
                  <el-form-item class="form-actions-row">
                    <el-button
                      type="primary"
                      :loading="tunnelForm.saving"
                      :disabled="!changed('tunnelOnly')"
                      @click="saveTunnelSettings"
                    >
                      保存 Tunnel 配置
                    </el-button>
                    <el-button
                      type="success"
                      :loading="tunnelForm.testing"
                      @click="testTunnelConnection"
                    >
                      检测隧道连通性
                    </el-button>
                  </el-form-item>

                  <el-alert
                    v-if="tunnelProbeResult"
                    :type="
                      tunnelProbeResult.reachable && tunnelProbeResult.via_cloudflare
                        ? 'success'
                        : tunnelProbeResult.reachable
                          ? 'warning'
                          : 'error'
                    "
                    :closable="false"
                    show-icon
                    style="margin-bottom: 16px"
                  >
                    <template #title>
                      {{ tunnelProbeResult.message }}
                    </template>
                    <div style="font-size: 13px; line-height: 1.7">
                      <div>
                        检测地址：<code>{{ tunnelProbeResult.checked_url }}</code>
                      </div>
                      <div>
                        HTTP 状态码：<strong>{{ tunnelProbeResult.status_code || '-' }}</strong> · 延迟：<strong>{{ tunnelProbeResult.latency_ms }} ms</strong>
                      </div>
                      <div v-if="tunnelProbeResult.cf_ray">
                        CF-Ray：<code>{{ tunnelProbeResult.cf_ray }}</code>
                      </div>
                    </div>
                  </el-alert>

                  <section class="settings-section">
                    <div class="settings-section__header">
                      <div>
                        <h3 class="settings-section__title">
                          部署参考命令
                        </h3>
                        <p class="settings-section__description">
                          以下模板仅使用占位符，不包含明文 Token；复制后替换为你的 Tunnel Token 即可
                        </p>
                      </div>
                      <el-button
                        size="small"
                        @click="copyTunnelCommand"
                      >
                        复制命令
                      </el-button>
                    </div>
                    <pre class="tunnel-command-preview">{{ tunnelDeploySnippet }}</pre>
                  </section>
                </div>
                <section
                  v-show="cloudTab === 'dns'"
                  class="settings-section"
                >
                  <p class="connection-description">
                    为节点同步 A 和 AAAA 记录，也供证书申请使用。保存后立即生效。
                  </p>
                  <div
                    class="runtime-summary-grid"
                    style="margin-bottom: 18px"
                  >
                    <div class="runtime-summary-item">
                      <span class="runtime-summary-label">DNS 配置状态</span>
                      <strong class="runtime-summary-value">{{ runtimeCloudflareDNSStatusLabel }}</strong>
                    </div>
                    <div class="runtime-summary-item">
                      <span class="runtime-summary-label">API Token（脱敏预览）</span>
                      <strong class="runtime-summary-value">{{ runtimeCloudflareDNS.tokenMasked || '未配置' }}</strong>
                    </div>
                    <div class="runtime-summary-item">
                      <span class="runtime-summary-label">当前生效 Zone ID</span>
                      <strong class="runtime-summary-value">{{ runtimeCloudflareDNS.zoneId || '未配置' }}</strong>
                    </div>
                    <div class="runtime-summary-item">
                      <span class="runtime-summary-label">Account ID</span>
                      <strong class="runtime-summary-value">{{ runtimeCloudflareDNS.accountId || '未配置' }}</strong>
                    </div>
                  </div>

                  <el-form-item label="Cloudflare API Token">
                    <el-input
                      v-model="cloudflareDnsForm.apiToken"
                      autocomplete="new-password"
                      type="password"
                      show-password
                      :placeholder="
                        cloudflareDnsForm.apiTokenConfigured
                          ? '已保存，留空则保持不变'
                          : runtimeCloudflareDNS.source === 'env'
                            ? '已由环境变量 CF_Token 配置，如需在面板覆盖请填写'
                            : '需要 Zone:Read 与 DNS:Edit 权限'
                      "
                    />
                    <div
                      v-if="cloudflareDnsForm.apiTokenConfigured"
                      class="form-tips"
                    >
                      <el-checkbox v-model="cloudflareDnsForm.clearApiToken">
                        清除面板中保存的 API Token（回退使用环境变量）
                      </el-checkbox>
                    </div>
                  </el-form-item>

                  <el-form-item label="Zone ID">
                    <el-input
                      v-model="cloudflareDnsForm.zoneId"
                      placeholder="在 Cloudflare 域名首页右下角 API 区域获取 Zone ID"
                      clearable
                    />
                    <div class="form-tips">
                      更换主域名时只需修改此处 Zone ID（并确保 Token 对新域名有 DNS:Edit 权限），保存后立即生效
                    </div>
                  </el-form-item>

                  <el-form-item label="Account ID（可选）">
                    <el-input
                      v-model="cloudflareDnsForm.accountId"
                      placeholder="Cloudflare Account ID（ACME 证书申请共用）"
                      clearable
                    />
                  </el-form-item>

                  <el-form-item class="form-actions-row">
                    <el-button
                      type="primary"
                      :loading="cloudflareDnsForm.saving"
                      :disabled="!changed('dns')"
                      @click="saveCloudflareDnsSettings"
                    >
                      保存 DNS 配置
                    </el-button>
                    <el-button
                      type="success"
                      :loading="cloudflareDnsForm.testing"
                      @click="testCloudflareDnsConnection"
                    >
                      测试 DNS 连接
                    </el-button>
                  </el-form-item>

                  <el-alert
                    v-if="cloudflareDnsProbeResult"
                    :type="cloudflareDnsProbeResult.reachable ? 'success' : 'error'"
                    :closable="false"
                    show-icon
                  >
                    <template #title>
                      {{ cloudflareDnsProbeResult.message }}
                    </template>
                  </el-alert>
                </section>
              </el-form>
            </div>

            <DatabaseMaintenance
              v-show="activeName === 'db'"
              :runtime="runtimeDatabase"
              :label="runtimeDatabaseLabel"
              :busy="busy"
              :can-write="canWrite"
              @activity="dbActivity = $event"
            />
            <div v-show="activeName === 'log'">
              <el-form
                :model="logForm"
                :disabled="!canWrite"
                :label-position="settingsLabelPosition"
                :label-width="settingsLabelWidth"
                class="settings-form"
              >
                <el-form-item label="日志级别">
                  <el-select
                    v-model="logForm.logLevel"
                    style="width: 100%"
                  >
                    <el-option
                      label="DEBUG"
                      value="debug"
                    />
                    <el-option
                      label="INFO"
                      value="info"
                    />
                    <el-option
                      label="WARN"
                      value="warn"
                    />
                    <el-option
                      label="ERROR"
                      value="error"
                    />
                  </el-select>
                </el-form-item>
                <el-form-item label="日志保留天数">
                  <el-input-number
                    v-model="logForm.logRetentionDays"
                    :min="1"
                    :max="365"
                  />
                  <div class="form-tips">
                    仅清理超过保留天数的数据库日志，日志文件需单独轮转。
                  </div>
                </el-form-item>
                <el-alert
                  v-if="runtimePanel.logFallback"
                  title="日志文件打开失败，当前写入标准输出"
                  type="warning"
                  show-icon
                  :closable="false"
                >
                  请检查文件名和写入权限，或改用 stdout 并保存。只填目录无法写入。
                  <el-button
                    v-if="canWrite && logForm.logPath !== 'stdout'"
                    link
                    type="primary"
                    @click="logForm.logPath = 'stdout'"
                  >
                    填入 stdout
                  </el-button>
                </el-alert>
                <el-form-item label="日志输出">
                  <el-input v-model="logForm.logPath" />
                  <div class="form-tips">
                    当前输出为 {{ runtimePanel.logOutput }}。请填文件路径或 stdout、stderr，重启后生效。
                  </div>
                </el-form-item>
                <el-form-item label="启用访问日志">
                  <el-switch v-model="logForm.enableAccessLog" />
                  <div class="form-tips">
                    记录 HTTP 请求访问日志
                  </div>
                </el-form-item>
                <el-form-item label="启用操作日志">
                  <el-switch v-model="logForm.enableOperationLog" />
                  <div class="form-tips">
                    记录所有用户操作日志
                  </div>
                </el-form-item>
                <el-button
                  plain
                  type="danger"
                  @click="clearLogs"
                >
                  清理日志
                </el-button>
              </el-form>
            </div>

            <div v-show="activeName === 'email'">
              <el-form
                :model="emailForm"
                :disabled="!canWrite"
                label-position="top"
                class="settings-form mail-columns"
                @submit.prevent
              >
                <section>
                  <h2>
                    邮件服务器
                    <span class="plain-note">{{ smtpConfigured ? '已保存 SMTP 配置' : '尚未配置' }}</span>
                  </h2>
                  <div class="field-pair wide-first">
                    <el-form-item label="SMTP 服务器">
                      <el-input
                        v-model="emailForm.host"
                        placeholder="例如：smtp.qq.com"
                      />
                    </el-form-item>
                    <el-form-item label="SMTP 端口">
                      <el-input-number
                        v-model="emailForm.port"
                        :min="1"
                        :max="65535"
                      />
                    </el-form-item>
                  </div>
                  <p class="field-caption">
                    {{ emailForm.port === 465 ? '端口 465 使用 TLS 加密。' : '支持时使用 STARTTLS，常用端口为 587。' }}
                  </p>
                  <div class="field-pair">
                    <el-form-item label="SMTP 用户名">
                      <el-input
                        v-model="emailForm.user"
                        autocomplete="off"
                        placeholder="通常为邮箱地址"
                      />
                    </el-form-item>
                    <el-form-item label="密码或授权码">
                      <el-input
                        v-model="emailForm.password"
                        autocomplete="new-password"
                        type="password"
                        show-password
                        :placeholder="
                          emailForm.passwordConfigured ? '已配置，留空则保持不变' : '请输入 SMTP 密码或授权码'
                        "
                      />
                    </el-form-item>
                  </div>
                  <el-alert
                    v-if="smtpChanged && !emailForm.password"
                    title="SMTP 主机、端口或账号已变更，请重新输入授权码。"
                    type="warning"
                    :closable="false"
                  />

                  <h3 class="subhead">
                    发件与告警
                  </h3>
                  <div class="field-pair">
                    <el-form-item label="发件邮箱">
                      <el-input
                        v-model="emailForm.from"
                        placeholder="留空则默认使用 SMTP 用户名"
                      />
                    </el-form-item>
                    <el-form-item label="告警收件邮箱">
                      <el-input
                        v-model="emailForm.alertEmail"
                        placeholder="留空则默认发到 SMTP 用户名"
                      />
                    </el-form-item>
                  </div>
                  <p class="field-caption">
                    发件邮箱用于注册验证和密码重置。告警收件邮箱用于接收故障通知。
                  </p>
                  <details
                    ref="telegramSection"
                    class="optional-settings"
                  >
                    <summary>
                      Telegram 运维告警
                      <span>{{ emailForm.telegramBotTokenConfigured ? '已保存令牌' : '可选' }}</span>
                    </summary>
                    <el-form-item label="机器人用户名">
                      <el-input
                        v-model="emailForm.telegramBotUsername"
                        placeholder="@example_bot"
                      />
                      <div class="form-tips">
                        在
                        <a
                          href="https://t.me/BotFather"
                          target="_blank"
                          rel="noopener noreferrer"
                        >@BotFather</a>
                        用 /newbot 创建机器人。填写用户名后，用户可从通知设置打开机器人并发送 /start。
                        <a
                          v-if="/^@?[a-z0-9_]{2,29}bot$/i.test(emailForm.telegramBotUsername.trim())"
                          :href="'https://t.me/' + emailForm.telegramBotUsername.trim().replace(/^@/, '')"
                          target="_blank"
                          rel="noopener noreferrer"
                        >检查机器人链接</a>
                      </div>
                    </el-form-item>
                    <el-form-item label="Bot Token">
                      <el-input
                        v-model="emailForm.telegramBotToken"
                        autocomplete="new-password"
                        type="password"
                        show-password
                        :placeholder="
                          emailForm.telegramBotTokenConfigured ? '已配置，留空保留原令牌' : '填写 @BotFather 提供的令牌'
                        "
                      />
                    </el-form-item>
                    <el-form-item label="Chat ID">
                      <el-input
                        v-model="emailForm.telegramChatId"
                        placeholder="接收告警的个人或群组 Chat ID，例如 -1001234567890"
                      />
                      <div class="form-tips">
                        运维告警专用，可留空。个人接收请先发送
                        /start，群组接收请先邀请机器人并允许发言。清空此项停止运维推送，不影响个人绑定。
                      </div>
                    </el-form-item>
                  </details>
                </section>
                <aside class="server-aside">
                  <h2>
                    <el-icon><Message /></el-icon>测试投递
                  </h2>
                  <p>用当前表单发送一封测试邮件。测试不会保存修改或切换正式告警通道。</p>
                  <el-form-item label="测试收件邮箱">
                    <el-input
                      v-model="emailForm.testTo"
                      placeholder="可留空，使用下方默认地址"
                    />
                  </el-form-item>
                  <div class="recipient">
                    实际收件人<strong>{{
                      emailForm.testTo.trim() || emailForm.alertEmail.trim() || emailForm.user.trim() || '请填写邮箱'
                    }}</strong>
                  </div>
                  <el-button
                    type="primary"
                    plain
                    :loading="emailForm.testing"
                    @click="testEmailSettings"
                  >
                    发送测试邮件
                  </el-button>
                  <el-alert
                    v-if="mailResult"
                    :title="mailResult.text"
                    :type="mailResult.type"
                    :closable="false"
                    show-icon
                  />
                </aside>
              </el-form>
            </div>
            <div v-if="activeName === 'admin'">
              <el-form
                :model="adminForm"
                :label-position="settingsLabelPosition"
                :label-width="settingsLabelWidth"
                class="settings-form"
              >
                <el-alert
                  title="管理员账号安全提示"
                  type="warning"
                  description="修改管理员密码后，当前会话将被注销，需要重新登录。请确保记住新密码，否则可能无法访问系统。"
                  show-icon
                  :closable="false"
                  style="margin-bottom: 20px"
                />

                <el-form-item label="管理员用户名">
                  <el-input
                    v-model="adminForm.username"
                    autocomplete="username"
                    placeholder="当前管理员"
                    :disabled="true"
                  />
                  <div class="form-tips">
                    当前登录的管理员账号
                  </div>
                </el-form-item>
                <el-form-item label="当前密码">
                  <el-input
                    v-model="adminForm.currentPassword"
                    autocomplete="current-password"
                    type="password"
                    placeholder="当前密码"
                    show-password
                  />
                </el-form-item>
                <el-form-item label="新密码">
                  <el-input
                    v-model="adminForm.newPassword"
                    autocomplete="new-password"
                    type="password"
                    placeholder="新密码"
                    show-password
                  />
                </el-form-item>
                <el-form-item label="确认新密码">
                  <el-input
                    v-model="adminForm.confirmPassword"
                    autocomplete="new-password"
                    type="password"
                    placeholder="确认新密码"
                    show-password
                  />
                </el-form-item>

                <el-divider />
                <el-form-item class="form-actions-row">
                  <el-button
                    type="primary"
                    @click="changeAdminPassword"
                  >
                    修改密码
                  </el-button>
                  <el-button
                    type="warning"
                    @click="resetAdminPassword"
                  >
                    前往用户管理重置密码
                  </el-button>
                </el-form-item>
              </el-form>
            </div>

            <div v-show="activeName === 'security'">
              <el-form
                :model="securityForm"
                :disabled="!canWrite"
                :label-position="settingsLabelPosition"
                :label-width="settingsLabelWidth"
                class="settings-form security-form"
              >
                <el-form-item
                  label="会话超时时间"
                  class="security-inline-item"
                >
                  <div class="security-inline-control">
                    <el-input-number
                      v-model="securityForm.sessionTimeout"
                      :min="5"
                      :max="1440"
                    />
                  </div>
                  <div class="form-tips">
                    单位为分钟，下次登录时使用新的有效期。
                  </div>
                </el-form-item>
                <el-form-item label="启用 IP 白名单">
                  <el-switch v-model="securityForm.enableIpWhitelist" />
                </el-form-item>
                <el-form-item
                  v-if="securityForm.enableIpWhitelist"
                  label="IP 白名单"
                >
                  <el-input
                    v-model="securityForm.ipWhitelist"
                    type="textarea"
                    :rows="4"
                    placeholder="每行一个 IPv4、IPv6 或 CIDR 网段"
                  />
                  <div
                    v-if="clientIP"
                    class="form-tips"
                  >
                    当前登录 IP <code>{{ clientIP }}</code>
                    <el-button
                      link
                      type="primary"
                      @click="addCurrentIP"
                    >
                      加入当前 IP
                    </el-button>
                    <div>请核对服务端识别的地址。保存时会检查白名单是否包含当前 IP。</div>
                  </div>
                </el-form-item>
                <el-form-item
                  label="登录失败锁定"
                  class="security-inline-item"
                >
                  <div class="security-inline-control">
                    <el-switch v-model="securityForm.enableLoginLock" />
                  </div>
                  <div class="form-tips">
                    连续登录失败将暂时锁定账号
                  </div>
                </el-form-item>
                <el-form-item
                  v-if="securityForm.enableLoginLock"
                  label="失败尝试次数"
                >
                  <el-input-number
                    v-model="securityForm.maxLoginAttempts"
                    :min="3"
                    :max="10"
                  />
                </el-form-item>
                <el-form-item
                  v-if="securityForm.enableLoginLock"
                  label="锁定时间(分钟)"
                >
                  <el-input-number
                    v-model="securityForm.lockDuration"
                    :min="5"
                    :max="60"
                  />
                </el-form-item>
              </el-form>
            </div>

            <!-- 新增协议管理标签页 -->
            <div v-show="activeName === 'protocol'">
              <el-skeleton
                v-if="protocolState === 'loading'"
                :rows="4"
                animated
              />
              <div
                v-else-if="protocolState === 'error'"
                class="retry-row"
              >
                <span>无法读取协议配置，已暂停编辑。</span>
                <el-button @click="loadProtocolSettings">
                  重试
                </el-button>
              </div>
              <template v-else>
                <section
                  v-for="group in switchGroups"
                  :key="group.title"
                  class="switch-section"
                >
                  <h3>{{ group.title }}</h3>
                  <div class="switch-grid">
                    <div
                      v-for="[key, label] in group.options"
                      :key="key"
                      class="switch-item"
                    >
                      <span>{{ label }}</span>
                      <el-switch
                        v-model="group.form[key]"
                        :disabled="!canWrite"
                        :aria-label="label"
                      />
                    </div>
                  </div>
                </section>
                <section class="switch-section">
                  <h3>自动分配顺序</h3>
                  <p>选择新位置后自动交换顺序。分配时跳过未启用或节点不支持的协议。</p>
                  <div class="priority-grid">
                    <label
                      v-for="(choice, index) in autoProxySettings.protocolPriority"
                      :key="index"
                    >
                      优先级 {{ index + 1 }}
                      <el-select
                        :model-value="choice"
                        :disabled="!canWrite"
                        :aria-label="'优先级 ' + (index + 1)"
                        @change="swapPriority(index, $event)"
                      >
                        <el-option
                          v-for="item in autoProxyProtocolOptions"
                          :key="item.value"
                          :label="item.label"
                          :value="item.value"
                        />
                      </el-select>
                    </label>
                  </div>
                  <p>
                    当前候选顺序
                    <strong>{{ enabledPriority.join(' → ') || '没有可分配协议' }}</strong>
                  </p>
                </section>
              </template>
            </div>
          </div>
          <footer
            v-if="(activeSave && canWrite) || dirty(activeName)"
            class="save-strip"
            :class="{ edited: dirty(activeName) }"
          >
            <span
              v-if="dirty(activeName)"
              role="status"
              class="draft-mark"
            >{{ editSummary }}</span>
            <span
              v-else
              class="save-note"
            >当前分区没有修改</span>
            <el-button
              v-if="dirty(activeName)"
              :disabled="busy"
              @click="discardSection"
            >
              撤销修改
            </el-button>
            <el-button
              v-if="activeSave && canWrite"
              type="primary"
              :loading="saving || protocolsLoading"
              :disabled="busy || !dirty(activeName)"
              @click="activeSave.run()"
            >
              {{ activeSave.title }}
            </el-button>
          </footer>
        </article>
      </div>
    </template>
  </div>
</template>

<script setup>
import DatabaseMaintenance from './DatabaseMaintenance.vue'
import {
  ArrowDown,
  ArrowRight,
  Monitor,
  Connection,
  Coin,
  Message,
  Document,
  Lock,
  User,
  SetUp,
  Refresh,
  Warning,
  Key,
} from '@element-plus/icons-vue'
import { ref, reactive, nextTick, onMounted, onBeforeUnmount, computed, watch } from 'vue'
import { useRouter, onBeforeRouteLeave } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useUserStore } from '@/stores/user'
import api from '@/api/index'
import { useViewport } from '@/composables/useViewport'
import { extractErrorMessage } from '@/utils/entitlement'

// store
const userStore = useUserStore()
const router = useRouter()
const { isMobile } = useViewport()

// 当前活动标签页
const activeName = ref('server')
const cloudTab = ref('dns')
const showSummary = ref(false)
const sheet = ref(null)
function selectSection(key) {
  if (activeName.value === 'admin' && key !== 'admin' && !dirty('admin')) adminForm.currentPassword = ''
  activeName.value = key
  showSummary.value = false
  nextTick(() => {
    const content = sheet.value?.closest('.content')
    if (content) content.scrollTop = 0
    if (sheet.value?.getBoundingClientRect().top < 0) sheet.value.scrollIntoView({ block: 'start' })
  })
}
const settingsLabelPosition = computed(() => (isMobile.value ? 'top' : 'right'))
const settingsLabelWidth = computed(() => (isMobile.value ? 'auto' : '168px'))

// 表单数据
const serverForm = reactive({
  siteName: 'V Panel',
  siteDescription: '',
  panelListenIP: '0.0.0.0',
  panelPort: 8080,
  panelBasePath: '/',
  publicUrl: '',
  corsOrigins: '',
  panelCertPath: '',
  panelKeyPath: '',
  selectedCertId: null,
  proxyMode: 'compatible',
  timezone: 'Asia/Shanghai',
})

// HTTPS/TLS 证书选择相关
const availableCerts = ref([])
const certListLoading = ref(false)
const certificateError = ref(false)
const clientIP = ref('')
const applyingCert = ref(false)
const showManualCertPaths = ref(false)
const serverAdvancedSections = ref([])

const runtimeDatabase = reactive({
  driver: 'sqlite',
  path: '',
  dsnMasked: '',
})

const runtimePanel = reactive({
  listenHost: '0.0.0.0',
  listenPort: 8080,
  publicUrl: '',
  publicHost: '',
  publicPort: null,
  publishPort: null,
})

const runtimePublicUrlLabel = computed(() => runtimePanel.publicUrl || '未配置')
const runtimeListenLabel = computed(() => {
  const host = runtimePanel.listenHost || serverForm.panelListenIP || '0.0.0.0'
  const port = runtimePanel.listenPort || serverForm.panelPort || 8080
  return (host.includes(':') ? '[' + host + ']' : host) + ':' + port
})
const runtimePortMappingLabel = computed(() => {
  const publishPort = runtimePanel.publishPort
  const targetPort = runtimePanel.listenPort || serverForm.panelPort || 8080
  if (!publishPort) return '未提供宿主机映射'
  return `${publishPort} -> ${targetPort}`
})

const normalizeRuntimeDbDriver = (driver) => {
  const value = String(driver || '')
    .trim()
    .toLowerCase()
  if (value === 'sqlite3') return 'sqlite'
  if (value === 'postgresql') return 'postgres'
  return ['sqlite', 'mysql', 'postgres'].includes(value) ? value : 'sqlite'
}

const runtimeDatabaseLabel = computed(() => {
  const labels = {
    sqlite: 'SQLite',
    mysql: 'MySQL',
    postgres: 'PostgreSQL',
  }
  return labels[runtimeDatabase.driver] || runtimeDatabase.driver || 'SQLite'
})

const logForm = reactive({
  logLevel: 'info',
  logRetentionDays: 30,
  logPath: '/usr/local/v-panel/logs',
  enableAccessLog: true,
  enableOperationLog: true,
})

const emailForm = reactive({
  loading: false,
  saving: false,
  testing: false,
  host: '',
  port: 587,
  user: '',
  from: '',
  alertEmail: '',
  password: '',
  passwordConfigured: false,
  testTo: '',
  telegramBotUsername: '',
  telegramBotTokenConfigured: false,
  telegramBotToken: '',
  telegramChatId: '',
})

const adminForm = reactive({
  username: userStore.user?.username || userStore.username || 'admin',
  currentPassword: '',
  newPassword: '',
  confirmPassword: '',
})

const securityForm = reactive({
  sessionTimeout: 1440,
  enableIpWhitelist: false,
  ipWhitelist: '',
  enableLoginLock: false,
  maxLoginAttempts: 5,
  lockDuration: 10,
})

const securityState = reactive({
  loading: false,
  saving: false,
})

const tunnelForm = reactive({
  enabled: false,
  mode: 'host',
  token: '',
  tokenConfigured: false,
  clearToken: false,
  publicUrl: '',
  autoSyncPublicUrl: true,
  saving: false,
  testing: false,
})

const tunnelProbeResult = ref(null)

const runtimeTunnel = reactive({
  enabled: false,
  mode: 'host',
  tokenConfigured: false,
  tokenSource: 'none',
  tokenMasked: '',
  effectivePublicUrl: '',
  publicUrlSource: 'none',
  originTarget: '',
})

const runtimeTunnelStatusLabel = computed(() => {
  const modeLabel = runtimeTunnel.mode === 'docker' ? 'Docker Sidecar' : '宿主机 cloudflared'
  return runtimeTunnel.enabled ? `已启用（${modeLabel}）` : `未启用（${modeLabel}）`
})

const runtimeTunnelTokenLabel = computed(() => {
  if (!runtimeTunnel.tokenConfigured) return '未配置'
  const sourceLabel = runtimeTunnel.tokenSource === 'env' ? '环境变量' : '面板已保存'
  return runtimeTunnel.tokenMasked ? `${sourceLabel} · ${runtimeTunnel.tokenMasked}` : sourceLabel
})

const runtimeTunnelPublicUrlLabel = computed(() => {
  if (!runtimeTunnel.effectivePublicUrl) return '未配置'
  if (runtimeTunnel.publicUrlSource === 'panel') {
    return `${runtimeTunnel.effectivePublicUrl}（沿用对外访问地址）`
  }
  return runtimeTunnel.effectivePublicUrl
})

const runtimeTunnelOriginLabel = computed(() => {
  if (runtimeTunnel.originTarget) return runtimeTunnel.originTarget
  const publishPort = runtimePanel.publishPort || runtimePanel.listenPort || 8080
  const containerPort = runtimePanel.listenPort || 8080
  return tunnelForm.mode === 'docker' ? `http://v-panel:${containerPort}` : `http://127.0.0.1:${publishPort}`
})

const cloudflareDnsForm = reactive({
  apiToken: '',
  apiTokenConfigured: false,
  clearApiToken: false,
  zoneId: '',
  accountId: '',
  saving: false,
  testing: false,
})

const runtimeCloudflareDNS = reactive({
  configured: false,
  source: 'none',
  tokenMasked: '',
  zoneId: '',
  accountId: '',
})

const cloudflareDnsProbeResult = ref(null)

const runtimeCloudflareDNSStatusLabel = computed(() => {
  if (!runtimeCloudflareDNS.configured) return '未配置'
  if (runtimeCloudflareDNS.source === 'env') return '已生效（环境变量）'
  return '已生效（面板保存）'
})

const tunnelDeploySnippet = computed(() => {
  const publishPort = runtimePanel.publishPort || runtimePanel.listenPort || 8080
  const containerPort = runtimePanel.listenPort || 8080
  if (tunnelForm.mode === 'docker') {
    return `# 1. 在 deployments/docker/.env 中添加：\nCLOUDFLARED_TUNNEL_TOKEN=<YOUR_TUNNEL_TOKEN>\n\n# 2. 启动带 cloudflared sidecar 的编排：\ncd /root/Vpanel/deployments/docker && docker compose --profile tunnel up -d\n\n# 3. Cloudflare Zero Trust Public Hostname 指向：\n#    Service: http://v-panel:${containerPort}`
  }
  return `# 1. 宿主机安装并启动 cloudflared 服务：\ncloudflared service install <YOUR_TUNNEL_TOKEN>\nsystemctl enable --now cloudflared\n\n# 2. Cloudflare Zero Trust Public Hostname 指向：\n#    Service: http://127.0.0.1:${publishPort}`
})

const applyServerSettings = (settings) => {
  serverForm.siteName = settings?.site_name || 'V Panel'
  serverForm.siteDescription = settings?.site_description || ''
  serverForm.panelListenIP = settings?.panel_access_ip || '0.0.0.0'
  serverForm.panelPort = settings?.panel_port || 8080
  serverForm.panelBasePath = settings?.panel_base_path || '/'
  serverForm.publicUrl = settings?.public_url || ''
  serverForm.corsOrigins = settings?.cors_origins || ''
  serverForm.panelCertPath = settings?.panel_cert_path || ''
  serverForm.panelKeyPath = settings?.panel_key_path || ''
  serverForm.proxyMode = settings?.proxy_mode || 'compatible'
  serverForm.timezone = settings?.timezone || 'Asia/Shanghai'
}

const applyRuntime = (settings) => {
  clientIP.value = settings.client_ip || ''
  revision.value = settings.revision || ''
  smtpConfigured.value = Boolean(settings.smtp_host && settings.smtp_user && settings.smtp_password_configured)
  const runtime = settings?.runtime_panel || {}
  runtimePanel.basePath = runtime.base_path || settings.panel_base_path || '/'
  runtimePanel.tls = runtime.tls_enabled
  runtimePanel.timezone = runtime.timezone || settings.timezone || '未知'
  runtimePanel.recoveryNotice = runtime.recovery_notice || ''
  runtimePanel.containerPort = runtime.container_port || null
  runtimePanel.originTLSName = runtime.origin_tls_name || ''
  runtimePanel.tlsWarning = runtime.tls_warning || ''
  runtimePanel.logFallback = Boolean(runtime.log_fallback)
  runtimePanel.logOutput = runtime.log_output || settings.log_path || 'stdout'
  runtimePanel.pending = runtime.restart_required || []
  runtimePanel.listenHost = runtime.listen_host || settings.panel_access_ip || '0.0.0.0'
  runtimePanel.listenPort = runtime.listen_port || settings.panel_port || 8080
  runtimePanel.publicUrl = runtime.public_url || settings.public_url || ''
  runtimePanel.publicHost = runtime.public_host || ''
  runtimePanel.publicPort = runtime.public_port || null
  runtimePanel.publishPort = runtime.publish_port || null
}

const applyDbSettings = (settings) => {
  const runtime = settings?.runtime_database || {}
  runtimeDatabase.driver = normalizeRuntimeDbDriver(runtime.driver || settings?.db_type)
  runtimeDatabase.path = runtime.path || ''
  runtimeDatabase.lastBackup = runtime.last_verified_backup || ''
  runtimeDatabase.backupEnabled = runtime.backup_enabled
  runtimeDatabase.retention = runtime.backup_days
  runtimeDatabase.dsnMasked = runtime.dsn_masked || ''
}

const applyLogSettings = (settings) => {
  logForm.logLevel = settings?.log_level || 'info'
  logForm.logRetentionDays = settings?.log_retention_days || 30
  logForm.logPath = settings?.log_path || 'stdout'
  logForm.enableAccessLog = settings?.enable_access_log ?? true
  logForm.enableOperationLog = settings?.enable_operation_log ?? true
}

const applyTunnelSettings = (settings) => {
  const runtime = settings?.runtime_tunnel || {}
  runtimeTunnel.enabled = runtime.enabled ?? settings?.tunnel_enabled ?? false
  runtimeTunnel.mode = runtime.mode || settings?.tunnel_mode || 'host'
  runtimeTunnel.tokenConfigured = runtime.token_configured ?? settings?.tunnel_token_configured ?? false
  runtimeTunnel.tokenSource = runtime.token_source || (runtimeTunnel.tokenConfigured ? 'settings' : 'none')
  runtimeTunnel.tokenMasked = runtime.token_masked || ''
  runtimeTunnel.effectivePublicUrl = runtime.effective_public_url || settings?.tunnel_public_url || ''
  runtimeTunnel.publicUrlSource = runtime.public_url_source || (settings?.tunnel_public_url ? 'tunnel' : 'none')
  runtimeTunnel.originTarget = runtime.origin_target || ''

  tunnelForm.enabled = settings?.tunnel_enabled ?? false
  tunnelForm.mode = settings?.tunnel_mode || 'host'
  tunnelForm.token = ''
  tunnelForm.tokenConfigured = settings?.tunnel_token_configured ?? false
  tunnelForm.clearToken = false
  tunnelForm.publicUrl = settings?.tunnel_public_url || runtimeTunnel.effectivePublicUrl || ''
  tunnelForm.autoSyncPublicUrl = settings?.tunnel_auto_sync_public_url ?? true
}

const applyDNSSettings = (settings) => {
  const cfDns = settings?.runtime_cloudflare_dns || {}
  runtimeCloudflareDNS.configured = Boolean(cfDns.configured)
  runtimeCloudflareDNS.source = cfDns.source || 'none'
  runtimeCloudflareDNS.tokenMasked = cfDns.token_masked || ''
  runtimeCloudflareDNS.zoneId = cfDns.zone_id || settings?.cloudflare_zone_id || ''
  runtimeCloudflareDNS.accountId = cfDns.account_id || settings?.cloudflare_account_id || ''

  cloudflareDnsForm.apiToken = ''
  cloudflareDnsForm.apiTokenConfigured = settings?.cloudflare_api_token_configured ?? false
  cloudflareDnsForm.clearApiToken = false
  cloudflareDnsForm.zoneId = settings?.cloudflare_zone_id || cfDns.zone_id || ''
  cloudflareDnsForm.accountId = settings?.cloudflare_account_id || cfDns.account_id || ''
}

const generalState = ref('loading')
const loadGeneralSettings = async () => {
  const response = await api.get('/settings', { silent: true })
  const settings = response?.data
  if (!settings?.runtime_panel || !settings?.runtime_database) throw new Error('运行状态缺失')
  applyRuntime(settings)
  applyDNSSettings(settings)
  applyServerSettings(settings)
  applyTunnelSettings(settings)
  applyDbSettings(settings)
  applyLogSettings(settings)
  applyEmailSettings(settings)
  applySecuritySettings(settings)
  for (const key of Object.keys(forms)) if (key !== 'protocol') remember(key)
  readAt.value = new Date().toLocaleTimeString('zh-CN', { hour12: false })
  conflict.value = false
  return settings
}

// 协议设置
const protocolSettings = reactive({
  enableTrojan: true,
  enableVMess: true,
  enableVLESS: true,
  enableShadowsocks: true,
  enableSocks: false,
  enableHTTP: false,
})

const defaultAutoProxyPriority = ['vless', 'trojan', 'vmess', 'shadowsocks']
const autoProxyProtocolOptions = [
  { label: 'Trojan', value: 'trojan' },
  { label: 'VMess', value: 'vmess' },
  { label: 'VLESS', value: 'vless' },
  { label: 'Shadowsocks', value: 'shadowsocks' },
]
const autoProxySettings = reactive({
  protocolPriority: [...defaultAutoProxyPriority],
})

// 传输层设置
const transportSettings = reactive({
  enableTCP: true,
  enableWebSocket: true,
  enableHTTP2: true,
  enableGRPC: true,
  enableQUIC: false,
})

// 状态控制
const protocolsLoading = ref(false)
const sections = [
  {
    key: 'server',
    label: '面板配置',
    title: '面板',
    heading: '面板与访问',
    note: '查看运行值，管理站点、访问地址和 HTTPS。',
    icon: Monitor,
  },
  {
    key: 'db',
    label: '数据库',
    title: '数据库',
    heading: '数据库维护',
    note: '备份当前数据库，检查新库并迁移数据。',
    icon: Coin,
  },
  {
    key: 'email',
    label: '邮件通知',
    title: '通知',
    heading: '邮件与通知',
    note: '配置 SMTP 和 Telegram，单独测试邮件投递。',
    icon: Message,
  },
  {
    key: 'protocol',
    label: '协议管理',
    title: '协议',
    heading: '协议与传输',
    note: '管理新建代理和自动分配策略。不会改写已部署的 TUIC、Hysteria2 和 VLESS 或订阅地址。',
    icon: SetUp,
  },
  {
    key: 'log',
    label: '运行日志',
    title: '日志',
    heading: '运行日志',
    note: '日志级别、记录开关和保留时间保存后生效。',
    icon: Document,
  },
  {
    key: 'tunnel',
    label: '接入配置',
    title: '接入',
    heading: 'Cloudflare 接入',
    note: '域名解析和隧道使用独立凭据，请分别保存。',
    icon: Connection,
  },
  {
    key: 'security',
    label: '安全设置',
    title: '安全',
    heading: '访问安全',
    note: '管理会话时限、登录锁定和 IP 白名单。',
    icon: Lock,
  },
  {
    key: 'admin',
    label: '管理员账号',
    title: '账号',
    heading: '管理员账号',
    note: '修改当前管理员的登录密码。',
    icon: User,
  },
]
const timezones = [
  ...new Set([
    'Local',
    'Asia/Shanghai',
    'UTC',
    'Asia/Hong_Kong',
    'Asia/Tokyo',
    'America/Los_Angeles',
    'America/New_York',
    'Europe/London',
    ...(Intl.supportedValuesOf?.('timeZone') || []),
  ]),
]
const selected = computed(() => sections.find((s) => s.key === activeName.value))
const revision = ref('')
const readAt = ref('')
const conflict = ref(false)
const conflictAlert = ref(null)
function showSaveError(error, fallback) {
  if (error.status === 409) {
    conflict.value = true
    nextTick(() => conflictAlert.value?.$el?.scrollIntoView?.({ block: 'center' }))
    return
  }
  ElMessage.error(extractErrorMessage(error) || fallback)
}
const smtpConfigured = ref(false)
const telegramSection = ref(null)
function telegramWarning(message) {
  if (telegramSection.value) {
    telegramSection.value.open = true
    telegramSection.value.scrollIntoView?.({ block: 'center' })
  }
  ElMessage.warning(message)
}
const mailResult = ref(null)
const dbActivity = ref('')
const saving = ref(false)
const protocolState = ref('loading')
const protocolRevision = ref('')
const canWrite = computed(() => userStore.can('system:write'))
const restarting = ref(false)
const busy = computed(() =>
  Boolean(
    restarting.value ||
    saving.value ||
    applyingCert.value ||
    dbActivity.value ||
    emailForm.testing ||
    protocolsLoading.value ||
    tunnelForm.testing ||
    cloudflareDnsForm.testing,
  ),
)
const pendingNames = {
  panel_access_ip: '监听地址',
  panel_port: '监听端口',
  panel_base_path: '基础路径',
  tls: 'TLS 证书',
  cors_origins: '跨域来源',
  timezone: '服务时区',
  log_path: '日志输出',
}
const pending = computed(() => (runtimePanel.pending || []).map((key) => pendingNames[key] || key))
const indicators = computed(() => [
  { title: '当前监听', value: runtimeListenLabel.value, icon: Monitor },
  {
    title: '面板直连',
    value: runtimePanel.tls === undefined ? '未知' : runtimePanel.tls ? 'HTTPS' : 'HTTP',
    icon: Key,
  },
  { title: '运行数据库', value: runtimeDatabaseLabel.value, icon: Coin },
  {
    title: '邮件配置',
    value: smtpConfigured.value ? '已配置' : '未配置',
    icon: Message,
  },
])

const switchGroups = [
  {
    title: '代理协议',
    form: protocolSettings,
    options: [
      ['enableVLESS', 'VLESS'],
      ['enableTrojan', 'Trojan'],
      ['enableVMess', 'VMess'],
      ['enableShadowsocks', 'Shadowsocks'],
      ['enableSocks', 'SOCKS'],
      ['enableHTTP', 'HTTP'],
    ],
  },
  {
    title: '传输方式',
    form: transportSettings,
    options: [
      ['enableTCP', 'TCP'],
      ['enableWebSocket', 'WebSocket'],
      ['enableHTTP2', 'HTTP/2'],
      ['enableGRPC', 'gRPC'],
      ['enableQUIC', 'QUIC'],
    ],
  },
]
const enabledPriority = computed(() =>
  autoProxySettings.protocolPriority.flatMap((choice) => {
    const entry = switchGroups[0].options.find(([, label]) => label.toLowerCase() === choice)
    return entry && protocolSettings[entry[0]] ? [entry[1]] : []
  }),
)
function swapPriority(index, value) {
  const list = autoProxySettings.protocolPriority
  const previous = list.indexOf(value)
  if (previous >= 0) [list[previous], list[index]] = [list[index], list[previous]]
}

const forms = {
  server: [serverForm],
  tunnelOnly: [tunnelForm],
  dns: [cloudflareDnsForm],
  log: [logForm],
  email: [emailForm],
  security: [securityForm],
  admin: [adminForm],
  protocol: [protocolSettings, transportSettings, autoProxySettings],
}
const baseline = reactive({})
const ignored = new Set(['loading', 'saving', 'testing', 'testTo', 'selectedCertId'])
const snapshot = (key) => JSON.stringify(forms[key], (field, value) => (ignored.has(field) ? undefined : value))
const remember = (key) => {
  baseline[key] = snapshot(key)
}
const changed = (key) => Boolean(baseline[key] && baseline[key] !== snapshot(key))
const groupKeys = (key) => (key === 'tunnel' ? ['tunnelOnly', 'dns'] : [key])
// A password manager can prefill the current password without an intended edit.
const dirty = (key) =>
  key === 'admin' ? Boolean(adminForm.newPassword || adminForm.confirmPassword) : groupKeys(key).some(changed)
const editSummary = computed(() => {
  if (activeName.value !== 'server' || !baseline.server) return '有未保存的修改'
  const [saved] = JSON.parse(baseline.server)
  const fields = {
    panelListenIP: '监听地址',
    panelPort: '端口',
    panelBasePath: '基础路径',
    timezone: '时区',
    corsOrigins: '跨域来源',
    panelCertPath: '证书',
    panelKeyPath: '私钥',
  }
  const names = Object.keys(fields)
    .filter((key) => saved[key] !== serverForm[key])
    .map((key) => fields[key])
  return names.length ? names.join('、') + '需重启后生效' : '有未保存的修改'
})
const activeSave = computed(
  () =>
    ({
      server: { title: '保存服务器配置', run: saveServerSettings },
      email: { title: '保存通知配置', run: saveEmailSettings },
      security: { title: '保存安全设置', run: saveSecuritySettings },
      log: { title: '保存日志配置', run: saveLogSettings },
      protocol: protocolState.value === 'ready' ? { title: '保存协议配置', run: saveProtocolSettings } : null,
    })[activeName.value],
)
const dirtyLabels = computed(() => sections.filter((s) => dirty(s.key)).map((s) => s.title))
const smtpChanged = computed(() => {
  if (!emailForm.passwordConfigured || !baseline.email) return false
  const [old] = JSON.parse(baseline.email)
  return (
    old.host.toLowerCase() !== emailForm.host.trim().toLowerCase() ||
    old.port !== emailForm.port ||
    old.user !== emailForm.user.trim()
  )
})
watch([() => snapshot('email'), () => emailForm.testTo], () => {
  mailResult.value = null
})
watch(
  () => snapshot('dns'),
  () => {
    cloudflareDnsProbeResult.value = null
  },
)
watch(
  () => snapshot('tunnelOnly'),
  () => {
    tunnelProbeResult.value = null
  },
)
async function confirmDiscard(labels) {
  if (!labels.length) return true
  try {
    await ElMessageBox.confirm(labels.join('、') + ' 有未保存的修改。放弃这些修改？', '确认放弃修改', {
      type: 'warning',
      confirmButtonText: '放弃修改',
      cancelButtonText: '继续编辑',
    })
    return true
  } catch {
    return false
  }
}
async function discardSection() {
  if (!(await confirmDiscard([selected.value.title]))) return
  for (const key of groupKeys(activeName.value)) {
    JSON.parse(baseline[key]).forEach((data, i) => Object.assign(forms[key][i], data))
  }
}
function beforeUnload(event) {
  if (dirtyLabels.value.length || busy.value) {
    event.preventDefault()
    event.returnValue = ''
  }
}
onBeforeRouteLeave(() => (busy.value ? false : confirmDiscard(dirtyLabels.value)))
onBeforeUnmount(() => window.removeEventListener('beforeunload', beforeUnload))
async function saveSection(payload) {
  if (saving.value || !canWrite.value) throw new Error('当前无法保存')
  saving.value = true
  try {
    const response = await api.put('/settings', { ...payload, revision: revision.value }, { silent: true })
    if (!response?.data?.runtime_panel) throw new Error('未收到完整保存结果，请重新加载核对')
    applyRuntime(response.data)
    return response
  } finally {
    saving.value = false
  }
}

const normalizeAutoProxyPriority = (priority = []) => {
  const allowed = new Set(defaultAutoProxyPriority)
  const seen = new Set()
  const normalized = []
  for (const protocol of priority) {
    const value = String(protocol || '')
      .trim()
      .toLowerCase()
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

const ensureAutoProxyPriority = () => {
  autoProxySettings.protocolPriority.splice(
    0,
    autoProxySettings.protocolPriority.length,
    ...normalizeAutoProxyPriority(autoProxySettings.protocolPriority),
  )
}

const applyProtocolSettings = (settings = {}) => {
  const protocols = settings?.protocols || {}
  protocolSettings.enableTrojan = protocols.trojan ?? true
  protocolSettings.enableVMess = protocols.vmess ?? true
  protocolSettings.enableVLESS = protocols.vless ?? true
  protocolSettings.enableShadowsocks = protocols.shadowsocks ?? true
  protocolSettings.enableSocks = protocols.socks ?? false
  protocolSettings.enableHTTP = protocols.http ?? false

  const transports = settings?.transports || {}
  transportSettings.enableTCP = transports.tcp ?? true
  transportSettings.enableWebSocket = transports.ws ?? true
  transportSettings.enableHTTP2 = transports.http2 ?? true
  transportSettings.enableGRPC = transports.grpc ?? true
  transportSettings.enableQUIC = transports.quic ?? false
}

const applyAutoProxySettings = (settings = {}) => {
  autoProxySettings.protocolPriority.splice(
    0,
    autoProxySettings.protocolPriority.length,
    ...normalizeAutoProxyPriority(settings?.protocol_priority || settings?.protocolPriority),
  )
}

const loadProtocolSettings = async () => {
  protocolState.value = 'loading'
  try {
    const response = await api.get('/settings/protocols', { silent: true })
    if (!response?.protocols || !response?.transports) throw new Error('协议设置缺失')
    const auto = response.protocol_priority ? response : await api.get('/settings/auto-proxy', { silent: true })
    if (!Array.isArray(auto.protocol_priority)) throw new Error('协议优先级缺失')
    applyProtocolSettings(response)
    applyAutoProxySettings(auto)
    protocolRevision.value = response.revision || ''
    remember('protocol')
    protocolState.value = 'ready'
  } catch {
    protocolState.value = 'error'
  }
}

async function reload() {
  if (busy.value || !(await confirmDiscard(dirtyLabels.value))) return
  generalState.value = 'loading'
  for (const key of Object.keys(baseline)) delete baseline[key]
  Object.assign(adminForm, {
    currentPassword: '',
    newPassword: '',
    confirmPassword: '',
  })
  serverForm.selectedCertId = null
  emailForm.testTo = ''
  mailResult.value = null
  try {
    await loadGeneralSettings()
    generalState.value = 'ready'
    await Promise.allSettled([loadProtocolSettings(), fetchCertList()])
  } catch {
    generalState.value = 'error'
  }
}
onMounted(() => {
  window.addEventListener('beforeunload', beforeUnload)
  reload()
})

// 拉取证书管理里"已申请、未过期"的证书供下拉选择
const fetchCertList = async () => {
  certListLoading.value = true
  certificateError.value = false
  try {
    const response = await api.get('/certificates', {
      params: { limit: 1000 },
      silent: true,
    })
    const raw = Array.isArray(response)
      ? response
      : Array.isArray(response?.certificates)
        ? response.certificates
        : Array.isArray(response?.data?.certificates)
          ? response.data.certificates
          : Array.isArray(response?.data)
            ? response.data
            : []

    const now = Date.now()
    availableCerts.value = raw
      .filter((c) => {
        const status = c.status || ''
        const usable = !status || ['active', 'valid', 'expiring'].includes(status)
        const expiresAt = c.expires_at || c.expiresAt
        const notExpired = !expiresAt || new Date(expiresAt).getTime() > now
        return usable && notExpired
      })
      .map((c) => ({
        id: c.id,
        domain: c.domain || '(未命名)',
        expiresAt: c.expires_at || c.expiresAt || '',
        expiresLabel: formatExpiresLabel(c.expires_at || c.expiresAt),
      }))
  } catch (error) {
    certificateError.value = true
    availableCerts.value = []
  } finally {
    certListLoading.value = false
  }
}

const formatExpiresLabel = (expiresAt) => {
  if (!expiresAt) return '无到期信息'
  const d = new Date(expiresAt)
  if (isNaN(d.getTime())) return '到期日未知'
  const days = Math.ceil((d.getTime() - Date.now()) / 86400000)
  const dateStr = d.toISOString().slice(0, 10)
  if (days < 0) return `已过期 ${dateStr}`
  if (days <= 30) return `${dateStr}，剩 ${days} 天`
  return `${dateStr}`
}

const applyCertificate = async () => {
  if (!serverForm.selectedCertId) return
  if (changed('server')) return ElMessage.warning('请先保存或撤销面板分区的修改')
  applyingCert.value = true
  try {
    const response = await api.post(
      '/settings/apply-certificate',
      {
        revision: revision.value,
        certificate_id: Number(serverForm.selectedCertId),
      },
      { silent: true },
    )
    const data = response?.data || response || {}
    serverForm.panelCertPath = data.cert_path
    serverForm.panelKeyPath = data.key_path
    revision.value = data.revision
    runtimePanel.tlsWarning = data.runtime_panel?.tls_warning || ''
    runtimePanel.pending = data.runtime_panel?.restart_required || ['tls']
    remember('server')
    ElMessage.success(runtimePanel.pending.includes('tls') ? '证书已保存，重启面板后生效' : '当前服务已使用该证书')
  } catch (error) {
    showSaveError(error, '应用证书失败')
  } finally {
    applyingCert.value = false
  }
}

const normalizePanelBasePath = (value) => {
  let basePath = String(value || '').trim()
  if (!basePath || basePath === '/') return { value: '/' }
  if (basePath.includes('://')) {
    return {
      error: '面板URL基础路径只能填写路径，例如 /vpanel，不能填写完整 URL',
    }
  }
  if (/[\s?#]/.test(basePath)) {
    return { error: '面板URL基础路径不能包含空格、查询参数或 # 片段' }
  }
  if (!basePath.startsWith('/')) {
    basePath = `/${basePath}`
  }
  basePath = basePath.replace(/\/+$/g, '')
  if (!basePath) return { value: '/' }
  if (/[*:%\\]/.test(basePath) || basePath.split('/').some((part) => part === '.' || part === '..')) {
    return { error: '面板路径不能包含通配符、转义符或相对路径' }
  }
  if (basePath.includes('//')) {
    return { error: '面板URL基础路径不能包含连续斜杠' }
  }
  return { value: basePath }
}

const normalizeOriginUrl = (value, label) => {
  const raw = String(value || '').trim()
  if (!raw) return { value: '' }
  try {
    const url = new URL(raw)
    if (!['http:', 'https:'].includes(url.protocol)) {
      return { error: `${label}只支持 http 或 https` }
    }
    if (url.username || url.password || url.search || url.hash) {
      return { error: `${label}不能包含用户名、密码、查询参数或 # 片段` }
    }
    if (url.pathname && url.pathname !== '/') {
      return {
        error: `${label}只填写协议、域名和端口；路径请使用面板URL基础路径`,
      }
    }
    return { value: url.origin }
  } catch (error) {
    return { error: `${label}格式不正确，例如 https://panel.example.com` }
  }
}

const normalizeCorsOrigins = (value) => {
  const parts = String(value || '')
    .split(/[,\n]/)
    .map((item) => item.trim())
    .filter(Boolean)
  const seen = new Set()
  const normalized = []
  for (const part of parts) {
    if (part === '*') {
      if (!seen.has(part)) {
        seen.add(part)
        normalized.push(part)
      }
      continue
    }
    const origin = normalizeOriginUrl(part, 'CORS 来源')
    if (origin.error) return origin
    if (seen.has(origin.value)) continue
    seen.add(origin.value)
    normalized.push(origin.value)
  }
  return { value: normalized.join(', ') }
}

const buildServerSettingsPayload = () => {
  if (!serverForm.panelListenIP.trim()) {
    serverAdvancedSections.value = ['listen']
    ElMessage.warning('请填写监听地址')
    return null
  }
  const panelPort = Number(serverForm.panelPort)
  if (!Number.isInteger(panelPort) || panelPort < 1 || panelPort > 65535) {
    serverAdvancedSections.value = ['listen']
    ElMessage.warning('容器内监听端口必须在 1-65535 之间')
    return null
  }

  const normalizedBasePath = normalizePanelBasePath(serverForm.panelBasePath)
  if (normalizedBasePath.error) {
    ElMessage.warning(normalizedBasePath.error)
    return null
  }

  const certPath = serverForm.panelCertPath.trim()
  const keyPath = serverForm.panelKeyPath.trim()
  if (Boolean(certPath) !== Boolean(keyPath)) {
    ElMessage.warning('TLS 证书路径和私钥路径必须同时填写，或同时留空')
    return null
  }

  const publicUrl = normalizeOriginUrl(serverForm.publicUrl, '公网访问地址')
  if (publicUrl.error) {
    ElMessage.warning(publicUrl.error)
    return null
  }

  const corsOrigins = normalizeCorsOrigins(serverForm.corsOrigins)
  if (corsOrigins.error) {
    ElMessage.warning(corsOrigins.error)
    return null
  }

  if (!serverForm.siteName.trim()) {
    ElMessage.warning('请填写站点名称')
    return null
  }
  return {
    site_name: serverForm.siteName.trim(),
    site_description: serverForm.siteDescription.trim(),
    panel_access_ip: serverForm.panelListenIP.trim(),
    panel_port: panelPort,
    panel_base_path: normalizedBasePath.value,
    public_url: publicUrl.value,
    cors_origins: corsOrigins.value,
    panel_cert_path: certPath,
    panel_key_path: keyPath,
    timezone: serverForm.timezone,
  }
}

// 方法
const saveServerSettings = async () => {
  const payload = buildServerSettingsPayload()
  if (!payload) return

  try {
    const { data } = await saveSection(payload)
    applyServerSettings(data)
    remember('server')
    if (!changed('tunnelOnly')) {
      applyTunnelSettings(data)
      remember('tunnelOnly')
    }
    ElMessage.success(pending.value.length ? '面板配置已保存，请核对待重启项' : '面板配置已保存')
  } catch (error) {
    showSaveError(error, '保存配置失败')
  }
}

const saveTunnelSettings = async () => {
  const rawUrl = tunnelForm.publicUrl.trim()
  if (rawUrl) {
    const checked = normalizeOriginUrl(rawUrl, '隧道公网地址')
    if (checked.error) {
      ElMessage.warning(checked.error)
      return
    }
    if (!checked.value.startsWith('https://')) {
      ElMessage.warning('隧道公网地址必须使用 https://')
      return
    }
  }

  if (tunnelForm.enabled && tunnelForm.autoSyncPublicUrl && rawUrl && changed('server')) {
    return ElMessage.warning('自动同步会更新面板地址。请先保存或撤销面板分区的修改。')
  }
  tunnelForm.saving = true
  try {
    const payload = {
      tunnel_enabled: tunnelForm.enabled,
      tunnel_mode: tunnelForm.mode,
      tunnel_public_url: rawUrl.replace(/\/+$/, ''),
      tunnel_auto_sync_public_url: tunnelForm.autoSyncPublicUrl,
    }
    if (tunnelForm.clearToken) {
      payload.tunnel_token_clear = true
    } else if (tunnelForm.token.trim()) {
      payload.tunnel_token = tunnelForm.token.trim()
    }

    const response = await saveSection(payload)
    const updated = response?.data || {}
    applyTunnelSettings(updated)
    remember('tunnelOnly')
    if (!changed('server')) {
      applyServerSettings(updated)
      remember('server')
    }
    ElMessage.success(
      tunnelForm.enabled && tunnelForm.autoSyncPublicUrl && updated.tunnel_public_url
        ? 'Tunnel 配置保存成功，已自动同步对外访问地址与 CORS 来源'
        : 'Tunnel 配置保存成功',
    )
  } catch (error) {
    showSaveError(error, '保存配置失败')
  } finally {
    tunnelForm.saving = false
  }
}

const testTunnelConnection = async () => {
  const targetUrl = tunnelForm.publicUrl.trim() || serverForm.publicUrl.trim()
  if (!targetUrl) {
    ElMessage.warning('请先填写隧道公网地址')
    return
  }
  tunnelForm.testing = true
  tunnelProbeResult.value = null
  try {
    const response = await api.post('/settings/test-tunnel', {
      tunnel_public_url: targetUrl,
    })
    tunnelProbeResult.value = response?.data || response || null
    if (tunnelProbeResult.value?.reachable) {
      ElMessage.success(tunnelProbeResult.value.message || '隧道连通正常')
    } else {
      ElMessage.warning(tunnelProbeResult.value?.message || '隧道暂不可达')
    }
  } catch (error) {
    ElMessage.error('检测失败：' + (extractErrorMessage(error) || '未知错误'))
  } finally {
    tunnelForm.testing = false
  }
}

const copyTunnelCommand = async () => {
  try {
    await navigator.clipboard.writeText(tunnelDeploySnippet.value)
    ElMessage.success('部署参考命令已复制到剪贴板')
  } catch {
    ElMessage.warning('复制失败，请手动选中复制')
  }
}

const saveCloudflareDnsSettings = async () => {
  cloudflareDnsForm.saving = true
  try {
    const payload = {
      cloudflare_zone_id: cloudflareDnsForm.zoneId.trim(),
      cloudflare_account_id: cloudflareDnsForm.accountId.trim(),
    }
    if (cloudflareDnsForm.clearApiToken) {
      payload.cloudflare_api_token_clear = true
    } else if (cloudflareDnsForm.apiToken.trim()) {
      payload.cloudflare_api_token = cloudflareDnsForm.apiToken.trim()
    }
    const response = await saveSection(payload)
    applyDNSSettings(response.data)
    remember('dns')
    ElMessage.success('Cloudflare DNS 配置保存成功，已立即生效')
  } catch (error) {
    showSaveError(error, '保存配置失败')
  } finally {
    cloudflareDnsForm.saving = false
  }
}

const testCloudflareDnsConnection = async () => {
  cloudflareDnsForm.testing = true
  cloudflareDnsProbeResult.value = null
  try {
    const payload = {
      cloudflare_zone_id: cloudflareDnsForm.zoneId.trim(),
    }
    if (cloudflareDnsForm.apiToken.trim()) {
      payload.cloudflare_api_token = cloudflareDnsForm.apiToken.trim()
    }
    const response = await api.post('/settings/test-cloudflare-dns', payload)
    cloudflareDnsProbeResult.value = response?.data || response || null
    if (cloudflareDnsProbeResult.value?.reachable) {
      ElMessage.success('Cloudflare DNS 连接成功')
    } else {
      ElMessage.warning(cloudflareDnsProbeResult.value?.message || 'Cloudflare DNS 校验失败')
    }
  } catch (error) {
    ElMessage.error('测试失败：' + (extractErrorMessage(error) || '未知错误'))
  } finally {
    cloudflareDnsForm.testing = false
  }
}

const restartPanel = () => {
  ElMessageBox.confirm(
    '重启将中断面板连接。请确认端口映射、证书和登录路径可用。' +
      (pending.value.length ? ' 生效项为 ' + pending.value.join('、') : ''),
    '警告',
    {
      confirmButtonText: '确定',
      cancelButtonText: '取消',
      type: 'warning',
    },
  )
    .then(async () => {
      try {
        restarting.value = true
        await api.post('/admin/system/restart-panel', { revision: revision.value }, { silent: true })
        ElMessage.info('已提交重启，正在等待服务恢复')
        const originalRevision = revision.value
        for (let attempt = 0; attempt < 20; attempt++) {
          await new Promise((resolve) => setTimeout(resolve, 1500))
          try {
            const response = await api.get('/settings', {
              timeout: 3000,
              silent: true,
            })
            if (!response?.data?.runtime_panel || response.data.revision === originalRevision) continue
            await loadGeneralSettings()
            await loadProtocolSettings()
            if (runtimePanel.recoveryNotice) ElMessage.warning('已恢复上次正常配置，请核对实际运行状态')
            else if (runtimePanel.pending.length) ElMessage.warning('服务已启动，仍有待生效配置')
            else ElMessage.success('已重新连接面板，运行配置已更新')
            return
          } catch {
            // The process is transitioning or the original route is no longer available.
          }
        }
        ElMessage.warning('原地址暂时无法确认重启结果。若修改了地址或路径，请从新入口访问。')
      } catch (error) {
        ElMessage.error('重启失败：' + (extractErrorMessage(error) || '未知错误'))
      } finally {
        restarting.value = false
      }
    })
    .catch(() => {
      ElMessage.info('已取消重启')
    })
}

const saveLogSettings = async () => {
  if (!Number.isInteger(logForm.logRetentionDays) || logForm.logRetentionDays < 1 || logForm.logRetentionDays > 365)
    return ElMessage.warning('日志保留时间应为 1 至 365 天')
  try {
    const response = await saveSection({
      log_level: logForm.logLevel,
      log_retention_days: logForm.logRetentionDays,
      log_path: logForm.logPath.trim(),
      enable_access_log: logForm.enableAccessLog,
      enable_operation_log: logForm.enableOperationLog,
    })
    applyLogSettings(response.data)
    remember('log')
    ElMessage.success('日志配置保存成功')
  } catch (error) {
    showSaveError(error, '保存配置失败')
  }
}

const applyEmailSettings = (settings) => {
  emailForm.host = settings?.smtp_host || ''
  emailForm.port = settings?.smtp_port || 587
  emailForm.user = settings?.smtp_user || ''
  emailForm.from = settings?.smtp_from || ''
  emailForm.alertEmail = settings?.smtp_alert_email || ''
  emailForm.password = ''
  emailForm.passwordConfigured = settings?.smtp_password_configured ?? false
  emailForm.telegramBotToken = ''
  emailForm.telegramBotTokenConfigured = Boolean(settings?.telegram_bot_token_configured)
  emailForm.telegramBotUsername = settings?.telegram_bot_username || ''
  emailForm.telegramChatId = settings?.telegram_chat_id || ''
}

const saveEmailSettings = async () => {
  const hasSmtpFields = Boolean(
    emailForm.host.trim() ||
    emailForm.user.trim() ||
    emailForm.password.trim() ||
    emailForm.passwordConfigured ||
    emailForm.from.trim() ||
    emailForm.alertEmail.trim(),
  )
  if (hasSmtpFields && !validateMail()) return
  const hasTgToken = Boolean(emailForm.telegramBotToken.trim())
  const username = emailForm.telegramBotUsername.trim().replace(/^@/, '')
  const chat = emailForm.telegramChatId.trim()
  if (username && !/^[a-z0-9_]{2,29}bot$/i.test(username)) {
    return telegramWarning('机器人用户名应为 5 至 32 位字母、数字或下划线，以 bot 结尾')
  }
  if (chat && !/^-?[0-9]+$/.test(chat)) {
    return telegramWarning('请填写数字 Chat ID，群组 ID 可带负号')
  }
  if ((username || chat) && !hasTgToken && !emailForm.telegramBotTokenConfigured) {
    return telegramWarning('请先填写 Bot Token')
  }
  emailForm.saving = true
  try {
    const payload = {
      smtp_host: emailForm.host.trim(),
      smtp_port: emailForm.port,
      smtp_user: emailForm.user.trim(),
      smtp_from: emailForm.from.trim(),
      smtp_alert_email: emailForm.alertEmail.trim(),
      telegram_bot_username: username,
      ...(hasTgToken ? { telegram_bot_token: emailForm.telegramBotToken.trim() } : {}),
      telegram_chat_id: emailForm.telegramChatId.trim(),
    }

    if (emailForm.password.trim()) {
      payload.smtp_password = emailForm.password
    }

    const response = await saveSection(payload)
    applyEmailSettings(response.data)
    remember('email')
    ElMessage.success('通知配置保存成功，已立即生效')
  } catch (error) {
    showSaveError(error, '保存通知配置失败')
  } finally {
    emailForm.saving = false
  }
}

function validateMail(test = false) {
  if (
    !emailForm.host.trim() ||
    !emailForm.user.trim() ||
    !Number.isInteger(emailForm.port) ||
    emailForm.port < 1 ||
    emailForm.port > 65535
  ) {
    ElMessage.warning('请核对 SMTP 主机、端口和用户名')
    return false
  }
  if (!emailForm.password.trim() && (!emailForm.passwordConfigured || smtpChanged.value)) {
    ElMessage.warning('请填写当前 SMTP 账号的密码或授权码')
    return false
  }
  const addresses = [
    emailForm.from.trim() || emailForm.user.trim(),
    emailForm.alertEmail.trim() || emailForm.user.trim(),
  ]
  if (test && emailForm.testTo.trim()) addresses.push(emailForm.testTo.trim())
  if (addresses.some((v) => !v.includes('@') || /[\r\n]/.test(v))) {
    ElMessage.warning('请核对发件及收件邮箱')
    return false
  }
  return true
}
const testEmailSettings = async () => {
  if (!validateMail(true)) return
  mailResult.value = null
  emailForm.testing = true
  try {
    const payload = {
      to: emailForm.testTo.trim(),
      smtp_host: emailForm.host.trim(),
      smtp_port: Number(emailForm.port) || 587,
      smtp_user: emailForm.user.trim(),
      smtp_from: emailForm.from.trim(),
      smtp_alert_email: emailForm.alertEmail.trim(),
    }
    if (emailForm.password.trim()) {
      payload.smtp_password = emailForm.password
    }
    await api.post('/settings/test-email', payload, {
      silent: true,
      timeout: 50000,
    })
    mailResult.value = {
      type: 'success',
      text: 'SMTP 服务器已接收测试邮件，请核对收件箱和垃圾邮件。',
    }
  } catch (error) {
    mailResult.value = {
      type: 'error',
      text: extractErrorMessage(error) || '测试邮件未能投递',
    }
  } finally {
    emailForm.testing = false
  }
}

const clearLogs = () => {
  if (busy.value || !canWrite.value) return
  if (changed('log')) return ElMessage.warning('请先保存日志策略，再清理历史日志')
  const days = Number(logForm.logRetentionDays) || 30
  ElMessageBox.confirm(`确定要清理超过 ${days} 天的历史日志吗？此操作不可恢复。`, '警告', {
    confirmButtonText: '确定',
    cancelButtonText: '取消',
    type: 'warning',
  })
    .then(async () => {
      try {
        if (busy.value) return
        saving.value = true
        const res = await api.post(
          '/logs/cleanup',
          {
            retention_days: days,
          },
          { silent: true },
        )
        const deleted = res?.deleted_count ?? res?.deleted ?? res?.data?.deleted_count
        ElMessage.success(
          typeof deleted === 'number' ? `历史日志清理完成，共删除 ${deleted} 条记录` : '历史日志清理成功',
        )
      } catch (error) {
        ElMessage.error('清理失败：' + (extractErrorMessage(error) || '未知错误'))
      } finally {
        saving.value = false
      }
    })
    .catch(() => {
      ElMessage.info('已取消清理')
    })
}

const changeAdminPassword = async () => {
  if (busy.value) return
  if (sections.some((section) => section.key !== 'admin' && dirty(section.key))) {
    return ElMessage.warning('修改密码会退出登录，请先保存或撤销其他分区的修改')
  }
  // 表单验证
  if (!adminForm.currentPassword) {
    return ElMessage.warning('请输入当前密码')
  }
  if (!adminForm.newPassword) {
    return ElMessage.warning('请输入新密码')
  }
  if (
    adminForm.newPassword.length < 8 ||
    !/[A-Za-z]/.test(adminForm.newPassword) ||
    !/\d/.test(adminForm.newPassword)
  ) {
    return ElMessage.warning('新密码长度至少 8 位，且须同时包含字母和数字')
  }
  if (adminForm.newPassword !== adminForm.confirmPassword) {
    return ElMessage.warning('两次输入的密码不一致')
  }

  ElMessageBox.confirm('修改密码后，当前会话将被注销，需要重新登录。是否继续？', '提示', {
    confirmButtonText: '确定',
    cancelButtonText: '取消',
    type: 'warning',
  })
    .then(async () => {
      try {
        if (busy.value) return
        saving.value = true
        await api.put(
          '/auth/password',
          {
            old_password: adminForm.currentPassword,
            new_password: adminForm.newPassword,
          },
          { silent: true },
        )
        ElMessage.success('密码修改成功，请重新登录')

        // 清空表单
        adminForm.currentPassword = ''
        adminForm.newPassword = ''
        adminForm.confirmPassword = ''

        // 注销当前会话
        setTimeout(async () => {
          saving.value = false
          await userStore.logout()
          router.push('/user/login')
        }, 1500)
      } catch (error) {
        saving.value = false
        ElMessage.error('修改失败：' + (extractErrorMessage(error) || '未知错误'))
      }
    })
    .catch(() => {
      ElMessage.info('已取消修改')
    })
}

const resetAdminPassword = () => {
  ElMessageBox.confirm('系统密码重置请在 用户管理 中找到管理员账户并执行重置。是否跳转到用户管理页？', '提示', {
    confirmButtonText: '跳转',
    cancelButtonText: '取消',
    type: 'info',
  })
    .then(() => {
      router.push('/admin/users?role=admin')
    })
    .catch(() => {})
}

const applySecuritySettings = (settings) => {
  securityForm.sessionTimeout = settings?.session_timeout || 1440
  securityForm.enableIpWhitelist = settings?.enable_ip_whitelist ?? false
  securityForm.ipWhitelist = settings?.ip_whitelist || ''
  securityForm.enableLoginLock = settings?.enable_login_lock ?? false
  securityForm.maxLoginAttempts = settings?.max_login_attempts || 5
  securityForm.lockDuration = settings?.lock_duration || 10
}

function addCurrentIP() {
  const list = securityForm.ipWhitelist.split(/[\s,;]+/).filter(Boolean)
  if (clientIP.value && !list.includes(clientIP.value)) {
    securityForm.ipWhitelist = [...list, clientIP.value].join('\n')
  }
}
const saveSecuritySettings = async () => {
  if (!Number.isInteger(securityForm.sessionTimeout) || securityForm.sessionTimeout <= 0)
    return ElMessage.warning('请填写有效的会话时限')
  if (
    securityForm.enableLoginLock &&
    (!Number.isInteger(securityForm.maxLoginAttempts) || !Number.isInteger(securityForm.lockDuration))
  )
    return ElMessage.warning('请填写尝试次数及锁定时间')
  if (securityForm.enableIpWhitelist) {
    if (!securityForm.ipWhitelist.trim()) return ElMessage.warning('请先填写 IP 白名单')
    try {
      await ElMessageBox.confirm(
        '启用后，管理后台登录将立即校验 IP 白名单。请确认当前访问 IP 已包含在白名单中，以免无法登录。',
        '确认启用 IP 白名单',
        {
          type: 'warning',
          confirmButtonText: '确认保存',
          cancelButtonText: '取消',
        },
      )
    } catch {
      return
    }
  }
  securityState.saving = true
  try {
    const payload = {
      session_timeout: securityForm.sessionTimeout,
      enable_ip_whitelist: securityForm.enableIpWhitelist,
      ip_whitelist: securityForm.ipWhitelist.trim(),
      enable_login_lock: securityForm.enableLoginLock,
      max_login_attempts: securityForm.maxLoginAttempts,
      lock_duration: securityForm.lockDuration,
    }

    const response = await saveSection(payload)
    applySecuritySettings(response.data)
    remember('security')
    ElMessage.success('安全设置保存成功')
  } catch (error) {
    showSaveError(error, '保存安全设置失败')
  } finally {
    securityState.saving = false
  }
}

// 保存协议设置
const saveProtocolSettings = async () => {
  if (!canWrite.value || protocolState.value !== 'ready' || busy.value) return
  protocolsLoading.value = true
  try {
    ensureAutoProxyPriority()
    if (!enabledPriority.value.length || !Object.values(transportSettings).some(Boolean))
      return ElMessage.warning('请至少保留一种自动分配协议和一种传输方式')
    const result = await api.post(
      '/settings/protocols',
      {
        revision: protocolRevision.value,
        protocols: {
          trojan: protocolSettings.enableTrojan,
          vmess: protocolSettings.enableVMess,
          vless: protocolSettings.enableVLESS,
          shadowsocks: protocolSettings.enableShadowsocks,
          socks: protocolSettings.enableSocks,
          http: protocolSettings.enableHTTP,
        },
        transports: {
          tcp: transportSettings.enableTCP,
          ws: transportSettings.enableWebSocket,
          http2: transportSettings.enableHTTP2,
          grpc: transportSettings.enableGRPC,
          quic: transportSettings.enableQUIC,
        },
        protocol_priority: autoProxySettings.protocolPriority,
      },
      { silent: true },
    )
    protocolRevision.value = result.revision || ''
    remember('protocol')
    ElMessage.success('协议配置保存成功')
  } catch (error) {
    showSaveError(error, '保存协议配置失败')
  } finally {
    protocolsLoading.value = false
  }
}
</script>

<style scoped>
.settings-container {
  --line: var(--admin-border, var(--el-border-color-light));
  --subtle: var(--admin-text-muted, var(--el-text-color-regular));
  --surface: var(--admin-surface-strong, var(--el-bg-color));
  --soft: var(--admin-surface-soft, var(--el-fill-color-light));
  min-width: 0;
  color: var(--el-text-color-primary);
}

.settings-heading,
.refresh-row,
.restart-note,
.retry-row,
.sheet-header,
.save-strip,
.jump-link,
.server-aside h2 {
  display: flex;
  align-items: center;
  gap: 12px;
}
.settings-heading {
  justify-content: space-between;
  margin: 2px 0 16px;
}
.settings-heading h1 {
  font-size: 25px;
  line-height: 38px;
  margin: 0;
  color: var(--admin-title);
}
.refresh-row {
  color: var(--subtle);
  font-size: 13px;
  margin-left: auto;
}
.refresh-row :deep(.el-button) {
  height: 36px;
}
.settings-container {
  --accent: var(--el-color-primary);
  --pad: clamp(18px, 2vw, 32px);
  container-type: inline-size;
}
.settings-container :deep(.el-button) {
  margin-left: 0;
}
.settings-container > :deep(.el-alert) {
  margin-bottom: 12px;
}
.settings-layout {
  border: 1px solid var(--line);
  background: var(--surface);
  border-radius: 14px;
  min-width: 0;
}
.settings-nav {
  display: flex;
  align-items: stretch;
  gap: 4px;
  background: var(--surface);
  border-radius: 14px 14px 0 0;
  border-bottom: 1px solid var(--line);
  padding: 0 12px;
}
.settings-nav button,
.jump-link,
.summary-toggle,
.connection-toggle button {
  background: none;
  border: 0;
  color: var(--el-text-color-regular);
  font: inherit;
  font-size: 14px;
  cursor: pointer;
}
.settings-nav button {
  position: relative;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 0 15px;
  min-height: 55px;
  line-height: 1.5;
  white-space: nowrap;
}
.settings-nav .el-icon {
  font-size: 18px;
}
.settings-nav i:not(.el-icon) {
  width: 6px;
  height: 6px;
  position: absolute;
  right: 5px;
  top: 10px;
  border-radius: 50%;
  background: var(--el-color-warning);
}
.settings-nav button:hover,
.jump-link:hover {
  color: var(--accent);
}
.settings-nav button[aria-current] {
  color: var(--accent);
  font-weight: 650;
}
.settings-nav button[aria-current]::after {
  content: '';
  height: 3px;
  background: currentColor;
  position: absolute;
  inset: auto 10px -1px;
  border-radius: 3px 3px 0 0;
}
.settings-sheet {
  padding: 24px var(--pad);
  min-width: 0;
  overflow-wrap: anywhere;
}
.sheet-header {
  justify-content: space-between;
  margin-bottom: 22px;
}
.settings-sheet h2,
.settings-sheet h3 {
  color: var(--admin-title);
  margin: 0;
  font-size: 17px;
  font-weight: 650;
  line-height: 1.55;
}
.sheet-header p,
.server-aside p,
.field-caption,
.connection-description {
  line-height: 1.6;
  margin: 5px 0 0;
  color: var(--subtle);
  font-size: 13px;
}
.field-caption {
  margin: -8px 0 16px;
}
.form-block + .form-block {
  border-top: 1px solid var(--line);
  padding-top: 18px;
  margin-top: 18px;
}
.form-block h2,
.mail-columns h2,
.server-aside h2 {
  margin: 0 0 16px;
}
.plain-note {
  font-weight: 400;
  font-size: 13px;
  color: var(--subtle);
  display: inline-block;
  margin-left: 10px;
}
.server-columns,
.mail-columns {
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(276px, 28%, 370px);
  align-items: start;
  gap: clamp(24px, 3.2vw, 56px);
}
.server-columns > *,
.mail-columns > *,
.field-pair > * {
  min-width: 0;
}
.field-pair {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 18px;
}
.wide-first {
  grid-template-columns: minmax(0, 1fr) minmax(155px, 30%);
}
.server-aside {
  background: var(--soft);
  border-radius: 12px;
  padding: 20px;
  min-width: 0;
  line-height: 1.55;
}
.server-aside h2 {
  gap: 8px;
  font-size: 16px;
}
.server-aside .el-icon {
  color: var(--accent);
  font-size: 18px;
}
.server-aside dl {
  margin: 0 0 8px;
  font-size: 13px;
  border-bottom: 1px solid var(--line);
  padding-bottom: 6px;
}
.server-aside dl div {
  display: flex;
  align-items: baseline;
  gap: 16px;
  justify-content: space-between;
  margin: 13px 0;
}
.server-aside dt {
  flex: none;
  color: var(--subtle);
}
.server-aside dd {
  margin: 0;
  text-align: right;
  color: var(--admin-title);
  font-weight: 550;
  overflow-wrap: anywhere;
}
.jump-link {
  width: 100%;
  gap: 8px;
  min-height: 42px;
  padding: 0;
  text-align: left;
}
.jump-link strong {
  font-size: 13px;
  margin-left: auto;
  font-weight: 550;
}
.jump-link .el-icon:last-child {
  font-size: 13px;
  color: var(--subtle);
}
.server-aside p {
  margin: 14px 0;
}
.server-aside :deep(.el-button) {
  width: 100%;
}
.server-aside :deep(.el-alert) {
  margin: 14px 0 0;
}
.recipient {
  font-size: 13px;
  color: var(--subtle);
  margin: 0 0 18px;
}
.recipient strong,
.mobile-runtime strong {
  display: block;
  margin-top: 5px;
  overflow-wrap: anywhere;
  color: var(--admin-title);
}
.optional-settings {
  border-top: 1px solid var(--line);
  margin-top: 22px;
}
.optional-settings summary {
  cursor: pointer;
  font-size: 15px;
  font-weight: 600;
  padding: 16px 0;
}
.optional-settings summary span {
  float: right;
  color: var(--subtle);
  font-size: 13px;
  font-weight: 400;
}
.save-strip {
  background: var(--el-bg-color);
  background-image: linear-gradient(var(--surface), var(--surface));
  border-top: 1px solid var(--line);
  padding: 14px var(--pad);
  margin: 22px calc(-1 * var(--pad)) -24px;
  border-radius: 0 0 14px 14px;
  font-size: 13px;
  justify-content: flex-end;
}
.save-strip.edited {
  position: sticky;
  bottom: 0;
  z-index: 6;
  box-shadow: 0 -5px 20px rgba(0, 0, 0, 0.06);
}
.settings-sheet .save-strip :deep(.el-button.is-disabled) {
  opacity: 0.55;
  box-shadow: none !important;
}
.settings-container .settings-sheet .settings-form :deep(.el-textarea__inner) {
  background: var(--admin-control-bg, var(--el-bg-color)) !important;
  box-shadow: 0 0 0 1px var(--admin-control-border, var(--el-border-color)) inset !important;
}
.settings-container .settings-sheet .settings-form :deep(.el-textarea__inner:focus) {
  box-shadow: 0 0 0 1px var(--accent) inset !important;
}
.settings-container .settings-sheet :deep(.el-select__selected-item:not(.is-transparent)) {
  color: var(--el-text-color-primary) !important;
}
.save-strip span {
  margin-right: auto;
  color: var(--subtle);
}
.save-strip .draft-mark {
  color: var(--el-color-warning);
}
.save-strip .draft-mark::before {
  content: '';
  display: inline-block;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  margin-right: 8px;
  background: currentColor;
}
.save-strip :deep(.el-button) {
  min-width: 96px;
}
.save-strip :deep(.el-button--primary) {
  min-width: 145px;
}
.restart-note {
  font-size: 14px;
  background: var(--el-color-warning-light-9);
  border: 1px solid var(--el-color-warning-light-7);
  margin-bottom: 12px;
  border-radius: 10px;
  padding: 8px 14px;
  line-height: 1.5;
}
.restart-note .el-icon {
  color: var(--el-color-warning);
  font-size: 18px;
}
.restart-note span {
  flex: 1;
}
.restart-note strong {
  margin-right: 10px;
}
.connection-toggle {
  display: inline-flex;
  padding: 4px;
  background: var(--soft);
  border-radius: 10px;
  margin-bottom: 14px;
}
.connection-toggle button {
  padding: 9px 16px;
  border-radius: 7px;
}
.connection-toggle button[aria-pressed='true'] {
  background: var(--surface);
  color: var(--accent);
  font-weight: 600;
  box-shadow: 0 1px 5px #0001;
}
.connection-description {
  margin: 0 0 12px;
}
.settings-sheet :deep(.el-form-item__content) {
  min-width: 0;
}
.settings-sheet :deep(.el-form--label-top .el-form-item__label) {
  display: block;
  height: auto;
  min-height: auto;
  line-height: 1.45;
  margin: 0 0 7px;
  padding: 0;
  text-align: left;
  font-size: 14px;
  color: var(--el-text-color-regular);
}
.settings-sheet :deep(.el-form--label-top .el-form-item) {
  margin-bottom: 16px;
}
.settings-sheet :deep(.el-form-item) {
  scroll-margin: 70px 0 90px;
}
.settings-sheet :deep(.el-form--label-top .el-input-number) {
  width: 100%;
}
.settings-sheet :deep(.el-input__wrapper),
.settings-sheet :deep(.el-select__wrapper),
.settings-sheet :deep(.el-textarea__inner) {
  border-radius: 8px;
}
.settings-form .advanced-collapse :deep(.el-collapse-item__header) {
  background: transparent;
  border: none;
  color: var(--accent);
  font-size: 14px;
  height: 36px;
  line-height: 36px;
}
.settings-form .advanced-collapse :deep(.el-collapse-item__content) {
  padding: 10px 0;
}
.settings-form .advanced-collapse :deep(.el-collapse-item__wrap) {
  background: transparent;
}
.settings-sheet :deep(.subhead) {
  margin: 6px 0 18px;
}
.section-admin .settings-form,
.section-log .settings-form,
.section-security .settings-form {
  max-width: 880px;
}
.settings-sheet .switch-grid {
  grid-template-columns: repeat(3, minmax(0, 1fr));
}
.settings-sheet .priority-grid {
  grid-template-columns: repeat(4, minmax(0, 1fr));
}
.settings-sheet .switch-section h3 {
  margin-bottom: 10px;
}
.settings-sheet .switch-section p {
  font-size: 14px;
  line-height: 1.6;
  margin: 6px 0;
  color: var(--subtle);
}
.mobile-runtime {
  display: grid;
  grid-template-columns: 1fr 1fr;
  font-size: 13px;
  color: var(--subtle);
  gap: 12px;
  padding: 16px;
  background: var(--soft);
}
.mobile-runtime div {
  min-width: 0;
}
.summary-toggle {
  display: flex;
  gap: 4px;
  align-items: center;
  padding: 0;
  color: var(--accent);
  min-height: 42px;
}
.summary-toggle[aria-expanded='true'] .el-icon {
  transform: rotate(180deg);
}
.settings-sheet :deep(.el-alert) {
  margin-bottom: 18px;
  line-height: 1.65;
}
.settings-sheet :deep(.el-alert__title) {
  line-height: 1.6;
}
.settings-sheet :deep(.el-button) {
  min-height: 38px;
  margin-left: 0;
}
.settings-sheet :deep(.el-input__wrapper),
.settings-sheet :deep(.el-select__wrapper) {
  min-height: 38px;
  box-sizing: border-box;
}
.settings-sheet :deep(.el-input-number) {
  line-height: 36px;
  height: 38px;
}
.settings-form :deep(.el-form-item__label) {
  height: auto;
  min-height: 38px;
  align-items: center;
  line-height: 1.5;
  color: var(--el-text-color-regular);
  font-weight: 500;
}
.settings-form :deep(.el-form-item__content) {
  min-height: 38px;
}
.settings-form :deep(.el-form-item) {
  margin-bottom: 20px;
}
.settings-form :deep(.form-actions-row) {
  margin: 0;
}
.subhead,
.switch-section h3 {
  margin: 0 0 15px;
  font-size: 16px;
  color: var(--admin-title);
}
.subhead {
  padding-top: 20px;
  border-top: 1px solid var(--line);
}
.switch-section {
  margin-bottom: 22px;
}
.switch-grid,
.priority-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(195px, 100%), 1fr));
  gap: 10px;
}
.switch-item {
  border: 1px solid var(--line);
  border-radius: 10px;
  padding: 10px 16px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 14px;
  gap: 8px;
  font-weight: 500;
}
.priority-grid {
  margin: 14px 0;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.priority-grid label {
  font-size: 13px;
  color: var(--subtle);
  min-width: 0;
}
.priority-grid :deep(.el-select) {
  margin-top: 6px;
}
.tunnel-command-preview {
  padding: 14px;
  background: var(--soft);
  border-radius: 10px;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
  font: 13px/1.7 monospace;
}
.manual-cert-toggle-link {
  padding: 0;
  background: none;
  border: 0;
}
.settings-section {
  padding: 18px 0 4px;
  border-top: 1px solid var(--el-border-color-lighter);
}

.settings-note + .settings-section {
  border-top: 0;
  padding-top: 4px;
}

.settings-section__header {
  display: flex;
  justify-content: space-between;
  align-items: flex-start;
  gap: 16px;
  margin-bottom: 14px;
}

.settings-section__title {
  margin: 0;
  color: var(--admin-title);
  font-size: 16px;
  font-weight: 700;
  line-height: 1.4;
}

.settings-section__description {
  margin: 4px 0 0;
  color: var(--el-text-color-secondary);
  font-size: 13px;
  line-height: 1.5;
}

.runtime-summary-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
  margin-bottom: 12px;
}

.runtime-summary-item {
  min-width: 0;
  padding: 12px 14px;
  border: 1px solid var(--el-border-color-light);
  border-radius: 8px;
  background: var(--admin-surface);
}

.runtime-summary-label {
  display: block;
  color: var(--el-text-color-secondary);
  font-size: 13px;
  line-height: 1.4;
}

.runtime-summary-value {
  display: block;
  margin-top: 5px;
  color: var(--admin-title);
  font-size: 14px;
  line-height: 1.45;
  overflow-wrap: anywhere;
}

.advanced-collapse {
  width: 100%;
  border-top: 0;
  border-bottom: 0;
}

.advanced-collapse :deep(.el-collapse-item__header) {
  height: 44px;
  border-bottom: 1px solid var(--el-border-color-lighter);
  color: var(--admin-title);
  font-weight: 700;
}

.advanced-collapse :deep(.el-collapse-item__wrap) {
  border-bottom: 0;
}

.advanced-collapse-title {
  font-size: 15px;
}

.cert-picker {
  display: flex;
  gap: 8px;
  width: 100%;
  align-items: center;
}

.cert-picker :deep(.el-select) {
  min-width: 0;
}

.cert-picker :deep(.el-button) {
  flex-shrink: 0;
}

.manual-cert-toggle-link {
  color: var(--el-color-primary);
  font-size: 13px;
  cursor: pointer;
  user-select: none;
}

.manual-cert-toggle-link:hover {
  text-decoration: underline;
}

.form-tips {
  display: block;
  width: 100%;
  flex: 0 0 100%;
  font-size: 13px;
  line-height: 1.6;
  color: var(--subtle);
  margin-top: 5px;
}

.settings-form :deep(.el-form-item__label) {
  white-space: nowrap;
  word-break: keep-all;
}

.settings-form :deep(.el-form-item__content) {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  column-gap: 12px;
  row-gap: 6px;
  min-width: 0;
}

.settings-form :deep(.el-input),
.settings-form :deep(.el-select),
.settings-form :deep(.el-textarea),
.settings-form :deep(.el-date-editor),
.settings-form :deep(.el-cascader),
.settings-form :deep(.el-descriptions) {
  width: 100%;
  max-width: 100%;
}

.settings-form :deep(.el-divider__text) {
  padding: 0 14px;
  border-radius: 999px;
  background: var(--admin-surface-strong);
  color: var(--admin-title);
  font-weight: 700;
  letter-spacing: 0.01em;
}

.settings-form :deep(.form-actions-row .el-form-item__content) {
  width: 100%;
  justify-content: flex-start;
  align-items: center;
  gap: 12px;
}

.settings-form :deep(.form-actions-row .el-button) {
  min-width: 160px;
  min-height: 44px;
  padding-inline: 20px;
}

.settings-form :deep(.el-input-number) {
  width: min(320px, 100%);
  max-width: 100%;
  flex-shrink: 0;
  overflow: hidden;
}

.settings-form :deep(.el-input-number .el-input__wrapper) {
  border-radius: inherit;
}

.security-inline-control {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 12px;
  width: 100%;
}

.security-form :deep(.security-inline-item .el-form-item__content) {
  align-items: flex-start;
}

.security-inline-control :deep(.el-input-number),
.security-inline-control :deep(.el-switch) {
  flex-shrink: 0;
}

.el-divider {
  margin: 20px 0;
}
@container (max-width:1050px) {
  .settings-nav button {
    flex: 1;
    padding: 0 6px;
    gap: 5px;
  }
  .settings-nav .el-icon {
    display: none;
  }
}
@container (max-width:850px) {
  .server-columns,
  .mail-columns {
    grid-template-columns: 1fr;
    gap: 16px;
  }
  .settings-nav {
    display: grid;
    grid-template-columns: repeat(4, minmax(0, 1fr));
    padding: 6px;
    gap: 3px;
  }
  .settings-nav button {
    min-height: 44px;
    padding: 0;
    font-size: 14px;
    border-radius: 7px;
  }
  .settings-nav button[aria-current] {
    background: var(--soft);
  }
  .settings-nav button[aria-current]::after {
    inset: auto 24% 0;
    height: 2px;
  }
  .server-aside dl {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    column-gap: 18px;
  }
  .server-aside dl div {
    display: block;
    margin: 4px 0;
  }
  .server-aside dd {
    text-align: left;
  }
  .settings-sheet .priority-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@container (max-width:610px) {
  .field-pair {
    grid-template-columns: minmax(0, 1fr);
  }
  .settings-sheet .switch-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 8px;
  }
  .settings-sheet .switch-item {
    font-size: 13px;
    padding: 10px 8px;
    gap: 4px;
  }
  .settings-heading {
    margin: 0 0 8px;
    gap: 6px;
  }
  .refresh-row {
    gap: 6px;
    font-size: 12px;
  }
  .refresh-row :deep(.el-button) {
    height: 40px;
    padding-inline: 9px;
  }
  .settings-sheet {
    padding: 18px 14px;
  }
  .save-strip {
    margin: 16px -14px -18px;
    padding: 10px 12px calc(10px + env(safe-area-inset-bottom));
    gap: 8px;
  }
  .save-strip :deep(.el-button) {
    min-width: 0;
    padding-inline: 12px;
  }
  .save-strip :deep(.el-button--primary) {
    min-width: 0;
    flex: 1;
  }
  .save-strip .draft-mark,
  .save-strip .save-note {
    display: none;
  }
  .settings-sheet .save-strip.edited :deep(.el-button) {
    min-height: 44px;
  }
  .section-server .save-strip.edited {
    flex-wrap: wrap;
  }
  .section-server .save-strip.edited .draft-mark {
    display: block;
    width: 100%;
    font-size: 12px;
  }
  .section-server .save-strip.edited :deep(.el-button) {
    flex: 1;
  }
  .save-strip :deep(.el-button:first-of-type:not(:last-of-type)) {
    flex: 1;
  }
  .restart-note {
    padding: 6px 10px;
    font-size: 13px;
    gap: 6px;
  }
  .restart-note :deep(.el-button) {
    min-height: 40px;
  }
  .restart-note .el-icon {
    display: none;
  }
  .restart-note strong {
    margin-right: 4px;
  }
  .settings-sheet :deep(.el-input__wrapper),
  .settings-sheet :deep(.el-select__wrapper) {
    min-height: 42px;
  }
  .settings-sheet :deep(.el-button) {
    min-height: 44px;
    white-space: normal;
    height: auto;
    line-height: 1.4;
    max-width: 100%;
  }
  .settings-sheet :deep(.el-input-number) {
    height: 42px;
    line-height: 40px;
  }
  .settings-container .settings-sheet :deep(.el-form-item__label) {
    width: 100% !important;
    min-height: 0;
    margin-bottom: 7px;
    white-space: normal;
    text-align: left;
    justify-content: flex-start;
  }
  .settings-container .settings-sheet :deep(.el-form-item__content) {
    margin-left: 0 !important;
    width: 100%;
  }
  .settings-sheet :deep(.form-actions-row .el-button),
  .settings-sheet :deep(.el-input-number) {
    width: 100%;
  }
  .settings-sheet .cert-picker {
    flex-direction: column;
    align-items: stretch;
  }
  .server-aside {
    padding: 14px;
  }
  .settings-sheet .runtime-summary-grid {
    grid-template-columns: minmax(0, 1fr);
  }
  .connection-toggle {
    display: flex;
  }
  .connection-toggle button {
    flex: 1;
    font-size: 13px;
    padding: 10px 6px;
  }
  .settings-sheet .settings-section__header {
    flex-direction: column;
    gap: 8px;
  }
  .sheet-header {
    margin-bottom: 18px;
  }
  .plain-note {
    margin: 2px 0 0;
    display: block;
  }
}
</style>
