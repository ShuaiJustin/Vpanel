<template>
  <div class="node-form-page">
    
    <AdminStickyChrome>
      <section class="hero-panel">
            <div class="hero-panel__nav">
              <el-button link class="back-link" @click="goBack">
                <el-icon><ArrowLeft /></el-icon>
                返回节点列表
              </el-button>
              <div class="hero-panel__copy">
                <span class="hero-panel__eyebrow">Node Workspace</span>
                <h1 class="page-title">
                  {{ pageTitle }}
                </h1>
                <p class="page-subtitle">
                  {{ pageDescription }}
                </p>
              </div>
            </div>

            <div class="hero-panel__stats">
              <div class="hero-stat">
                <span class="hero-stat__label">命名模式</span>
                <strong class="hero-stat__value">{{ namingModeLabel }}</strong>
              </div>
              <div class="hero-stat">
                <span class="hero-stat__label">节点地区</span>
                <strong class="hero-stat__value">{{
                  form.region || "待识别"
                }}</strong>
              </div>
              <div class="hero-stat">
                <span class="hero-stat__label">部署方式</span>
                <strong class="hero-stat__value">{{ deploymentModeLabel }}</strong>
              </div>
            </div>
          </section>
    </AdminStickyChrome>
    <div class="admin-page-body">

    <el-form
      ref="formRef"
      v-loading="loading"
      :model="form"
      :rules="rules"
      label-position="top"
      size="large"
      class="node-form"
    >
      <div class="form-layout">
        <div class="form-main">
          <el-card class="section-card" shadow="never">
            <template #header>
              <div class="section-head">
                <div>
                  <h2 class="section-title">基础接入</h2>
                  <p class="section-subtitle">
                    先确定节点身份、地址与负载策略，系统会根据地址自动给出推荐名称。
                  </p>
                </div>
              </div>
            </template>

            <div class="form-grid">
              <el-form-item class="field-span-2" label="节点管理地址" prop="address">
                <el-input
                  v-model="form.address"
                  placeholder="IPv4、IPv6 或已有域名"
                  @blur="handleAddressBlur"
                />
                <div v-if="displayNodeIPs.length" class="field-tip address-summary">
                  <span>节点 IP</span>
                  <code v-for="ip in displayNodeIPs" :key="ip">{{ ip }}</code>
                </div>
                <div v-else-if="showResolvedIPs" class="field-tip">暂未解析到节点 IP。</div>
              </el-form-item>
              <el-form-item class="field-span-2" label="IPv6 地址（双栈，可选）" prop="ipv6_address">
                <el-input
                  v-model="form.ipv6_address"
                  placeholder="留空即可，Agent 上线后会自动探测公网 IPv6"
                  clearable
                />
                <div class="field-tip">
                  双栈节点可留空由 Agent 自动上报公网 IPv6，也可手动填写；开启「自动创建 DNS 记录」时将同时维护 A + AAAA 双栈记录。
                </div>
              </el-form-item>
              <el-form-item class="field-span-2" label="接入域名" prop="access_domain">
                <el-input v-model="form.access_domain" :placeholder="accessDomainPlaceholder" clearable />
                <el-checkbox v-if="!isEdit && canGenerateDNS" v-model="autoDNS">保存时自动创建 DNS 记录</el-checkbox>
                <el-button
                  v-if="isEdit && canSyncDNS && normalizeNodeHost(form.address) === savedAddress"
                  class="generate-dns-button"
                  :loading="generatingDNS"
                  :disabled="submitting"
                  @click="generateAccessDomain"
                >
                  {{ savedDNSManaged ? "同步接入域名" : "创建接入域名" }}
                </el-button>
                <div v-if="!form.access_domain && !isEdit && canGenerateDNS && autoDNS" class="field-tip">
                  创建后自动填入域名，用于订阅和分享。IPv4 创建 A 记录，IPv6 创建 AAAA 记录。
                </div>
                <div v-else-if="savedDNSManaged && normalizeText(form.access_domain) === savedAccessDomain" class="field-tip">
                  面板管理此域名。保存新 IP 时会同步 DNS。
                </div>
                <div v-else class="field-tip">用于订阅和分享。留空时沿用节点管理地址，已有域名可直接填写。</div>
              </el-form-item>
              <el-form-item class="field-span-2" label="节点名称" prop="name">
                <div class="name-field">
                  <el-input
                    v-model="form.name"
                    placeholder="请输入节点名称"
                    @input="handleNameInput"
                  />
                  <el-button
                    type="primary"
                    plain
                    class="name-field__action"
                    :loading="suggestionLoading"
                    @click="generateSuggestedName(true)"
                  >
                    自动生成
                  </el-button>
                </div>
                <div :class="['suggestion-banner', suggestionTone]">
                  <span class="suggestion-banner__label">{{
                    suggestionHeadline
                  }}</span>
                  <span class="suggestion-banner__text">{{
                    nameSuggestionMessage
                  }}</span>
                </div>
              </el-form-item>

              <el-form-item label="Agent 端口" prop="port">
                <el-input-number
                  v-model="form.port"
                  class="full-width-input"
                  :min="1"
                  :max="65535"
                />
                <div class="field-tip">
                  Node Agent
                  默认监听端口；修改后需与面板记录和防火墙放行保持一致。
                </div>
              </el-form-item>

              <el-form-item label="地区" prop="region">
                <el-select
                  v-model="form.region"
                  filterable
                  allow-create
                  class="full-width-control"
                  placeholder="选择或输入地区"
                >
                  <el-option label="香港" value="香港" />
                  <el-option label="日本" value="日本" />
                  <el-option label="新加坡" value="新加坡" />
                  <el-option label="美国" value="美国" />
                  <el-option label="韩国" value="韩国" />
                  <el-option label="台湾" value="台湾" />
                  <el-option label="德国" value="德国" />
                  <el-option label="英国" value="英国" />
                </el-select>
                <div class="field-tip">
                  如需固定地区标签，可手动指定，系统会优先遵循你的选择。
                </div>
              </el-form-item>

              <el-form-item
                class="field-span-2"
                label="负载均衡权重"
                prop="weight"
              >
                <div class="slider-field">
                  <el-slider
                    v-model="form.weight"
                    class="slider-field__control"
                    :min="1"
                    :max="100"
                  />
                  <span class="slider-pill">权重 {{ form.weight }}</span>
                </div>
                <div class="field-tip">权重越高，分配到该节点的用户越多。</div>
              </el-form-item>

              <el-form-item label="最大用户数" prop="max_users">
                <el-input-number
                  v-model="form.max_users"
                  class="full-width-input"
                  :min="0"
                />
                <div class="field-tip">0 表示无限制。</div>
              </el-form-item>

              <el-form-item label="所属分组">
                <el-select
                  v-model="form.group_ids"
                  multiple
                  filterable
                  class="full-width-control"
                  placeholder="选择分组（可多选）"
                >
                  <el-option
                    v-for="group in groups"
                    :key="group.id"
                    :label="group.name"
                    :value="group.id"
                  >
                    <span>{{ group.name }}</span>
                    <span class="option-secondary">
                      {{ group.region }}
                    </span>
                  </el-option>
                </el-select>
                <div class="field-tip">节点可以同时属于多个分组。</div>
              </el-form-item>

              <el-form-item class="field-span-2" label="标签">
                <div class="tags-input">
                  <el-tag
                    v-for="(tag, index) in form.tags"
                    :key="index"
                    closable
                    class="tag-chip"
                    @close="removeTag(index)"
                  >
                    {{ tag }}
                  </el-tag>
                  <el-input
                    v-if="showTagInput"
                    ref="tagInputRef"
                    v-model="newTag"
                    size="small"
                    class="tag-editor"
                    @keyup.enter="addTag"
                    @blur="addTag"
                  />
                  <el-button
                    v-else
                    size="small"
                    plain
                    @click="showTagInputField"
                  >
                    + 添加标签
                  </el-button>
                </div>
              </el-form-item>
            </div>
          </el-card>

          <el-card class="section-card" shadow="never">
            <template #header>
              <div class="section-head">
                <div>
                  <h2 class="section-title">节点流量策略</h2>
                  <p class="section-subtitle">
                    控制节点月流量上限、停新分配阈值，并查看当前周期的额度使用情况。
                  </p>
                </div>
              </div>
            </template>

            <div class="form-grid">
              <el-form-item label="月流量上限">
                <div class="quota-field">
                  <el-input-number
                    v-model="form.traffic_limit_value"
                    class="quota-field__input"
                    :min="0"
                    :precision="form.traffic_limit_unit === 'TiB' ? 2 : 0"
                    :step="form.traffic_limit_unit === 'TiB' ? 0.1 : 10"
                  />
                  <el-select
                    v-model="form.traffic_limit_unit"
                    class="quota-field__unit"
                  >
                    <el-option
                      v-for="option in trafficLimitUnitOptions"
                      :key="option.value"
                      :label="option.label"
                      :value="option.value"
                    />
                  </el-select>
                </div>
                <div class="field-tip">
                  0
                  表示不限流量；达到阈值后停止分配新用户，达到上限后节点自动停用，并按月自动重置。
                </div>
              </el-form-item>

              <el-form-item label="停新分配阈值">
                <div class="slider-field">
                  <el-slider
                    v-model="form.alert_traffic_threshold"
                    class="slider-field__control"
                    :min="1"
                    :max="100"
                    :disabled="!hasPreviewTrafficLimit"
                  />
                  <span class="slider-pill">{{
                    hasPreviewTrafficLimit
                      ? `${form.alert_traffic_threshold}%`
                      : "未启用"
                  }}</span>
                </div>
                <div class="field-tip">
                  到达该比例后，节点保留现有用户可用，但不再参与新用户分配。
                </div>
              </el-form-item>

              <el-form-item label="当前策略预览">
                <div class="quota-panel">
                  <div class="quota-panel__headline">
                    {{ trafficQuotaSummary }}
                  </div>
                  <div class="quota-panel__meta">
                    <span>{{ trafficQuotaStateText }}</span>
                    <span v-if="hasPreviewTrafficLimit"
                      >剩余 {{ trafficQuotaRemaining }}</span
                    >
                  </div>
                  <el-progress
                    v-if="hasPreviewTrafficLimit"
                    :percentage="trafficQuotaPercent"
                    :stroke-width="8"
                    :status="trafficQuotaProgressStatus"
                    :show-text="false"
                  />
                  <div class="field-tip-inline">
                    {{
                      isEdit
                        ? `当前节点下次重置：${currentTrafficResetLabel}`
                        : "保存后会自动以当前时间作为首个计费周期锚点。"
                    }}
                  </div>
                </div>
              </el-form-item>

              <el-form-item label="保护机制说明">
                <div class="quota-policy-list">
                  <div class="quota-policy-item">
                    <strong>软阈值</strong>
                    <span
                      >达到阈值后停止新分配，避免节点在月底被迅速打满。</span
                    >
                  </div>
                  <div class="quota-policy-item">
                    <strong>硬上限</strong>
                    <span
                      >达到月上限后节点转为停用，订阅和直连节点都会失效。</span
                    >
                  </div>
                  <div class="quota-policy-item">
                    <strong>月重置</strong>
                    <span
                      >系统每小时检查一次，到期后自动清零并恢复下一计费周期。</span
                    >
                  </div>
                </div>
              </el-form-item>
            </div>
          </el-card>

          <el-card class="section-card" shadow="never">
            <template #header>
              <div class="section-head">
                <div>
                  <h2 class="section-title">接入限制与 TLS</h2>
                  <p class="section-subtitle">
                    配置访问范围、TLS 域名与系统证书，保持节点接入信息完整可读。
                  </p>
                </div>
              </div>
            </template>

            <div class="form-grid">
              <el-form-item class="field-span-2" label="IP 白名单">
                <el-input
                  v-model="form.ip_whitelist_str"
                  type="textarea"
                  :rows="5"
                  placeholder="每行一个 IP 地址，留空表示不限制&#10;支持 CIDR 格式，如 192.168.1.0/24"
                />
                <div class="field-tip">限制可以连接到此节点的 IP 地址。</div>
              </el-form-item>

              <el-form-item label="启用 TLS">
                <div class="switch-field">
                  <el-switch
                    v-model="form.tls_enabled"
                    active-text="开启"
                    inactive-text="关闭"
                  />
                  <div class="field-tip-inline">
                    开启后建议同时配置 TLS 域名并关联系统证书。
                  </div>
                </div>
              </el-form-item>

              <el-form-item label="TLS 域名" prop="tls_domain">
                <el-input
                  v-model="form.tls_domain"
                  placeholder="如 jp.example.com"
                />
                <div class="field-tip">
                  用于节点 TLS 标识、健康检查和证书自动匹配。
                </div>
              </el-form-item>

              <el-form-item class="field-span-2" label="系统证书">
                <el-select
                  v-model="form.certificate_id"
                  filterable
                  clearable
                  class="full-width-control"
                  :loading="certificatesLoading"
                  placeholder="自动匹配或手动选择证书"
                  @change="handleCertificateChange"
                >
                  <el-option
                    v-for="cert in certificates"
                    :key="cert.id"
                    :label="getCertificateOptionLabel(cert)"
                    :value="cert.id"
                  />
                </el-select>
                <div class="field-tip">
                  选择证书后会自动回填 TLS 域名，你仍可继续手动修改。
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
            </div>
          </el-card>

          <el-card v-if="!isEdit" class="section-card" shadow="never">
            <template #header>
              <div class="section-head section-head--split">
                <div>
                  <h2 class="section-title">自动部署</h2>
                  <p class="section-subtitle">
                    通过 SSH 自动安装 Agent 与 Xray，适合新节点首次接入。
                  </p>
                </div>
                <el-switch
                  v-model="enableAutoInstall"
                  active-text="开启"
                  inactive-text="关闭"
                />
              </div>
            </template>

            <div class="section-note">
              {{
                enableAutoInstall
                  ? "已开启自动部署，请继续补充 SSH 信息。"
                  : "关闭时仅保存节点配置，不执行远程安装。"
              }}
            </div>

            <div v-if="enableAutoInstall" class="form-grid">
              <el-form-item label="服务器 IP">
                <el-input
                  v-model="form.ssh_host"
                  :placeholder="
                    normalizeText(form.address)
                      ? `默认使用 ${normalizeText(form.address)}`
                      : '默认使用上方节点地址'
                  "
                  @input="handleSSHHostInput"
                />
              </el-form-item>

              <el-form-item label="SSH 端口">
                <el-input-number
                  v-model="form.ssh_port"
                  class="full-width-input"
                  :min="1"
                  :max="65535"
                />
              </el-form-item>

              <el-form-item label="SSH 用户名">
                <el-input
                  v-model="form.ssh_username"
                  placeholder="通常为 root"
                />
              </el-form-item>

              <el-form-item label="认证方式">
                <el-radio-group v-model="form.ssh_auth_type">
                  <el-radio value="password"> 密码 </el-radio>
                  <el-radio value="key"> 私钥 </el-radio>
                </el-radio-group>
              </el-form-item>

              <el-form-item
                v-if="form.ssh_auth_type === 'password'"
                class="field-span-2"
                label="SSH 密码"
              >
                <el-input
                  v-model="form.ssh_password"
                  type="password"
                  placeholder="SSH 登录密码"
                  show-password
                />
              </el-form-item>

              <el-form-item
                v-if="form.ssh_auth_type === 'key'"
                class="field-span-2"
                label="SSH 私钥"
              >
                <el-input
                  v-model="form.ssh_private_key"
                  type="textarea"
                  :rows="6"
                  placeholder="粘贴 SSH 私钥内容"
                />
              </el-form-item>

              <div class="field-span-2 section-actions">
                <el-button
                  plain
                  :loading="testingConnection"
                  @click="testSSHConnection"
                >
                  测试 SSH 连接
                </el-button>
              </div>
            </div>
          </el-card>
        </div>

        <div class="form-side">
          <el-card class="summary-card" shadow="never">
            <div class="summary-card__head">
              <span class="summary-card__eyebrow">智能概览</span>
              <strong class="summary-card__title">{{
                suggestedNameDisplay
              }}</strong>
              <p class="summary-card__description">
                {{ summaryDescription }}
              </p>
            </div>

            <div class="summary-list">
              <div
                v-for="item in summaryItems"
                :key="item.label"
                class="summary-list__item"
              >
                <span>{{ item.label }}</span>
                <strong>{{ item.value }}</strong>
              </div>
            </div>

            <div class="summary-highlight">
              <span>提交前检查</span>
              <p>{{ summaryChecklist }}</p>
            </div>
          </el-card>

          <el-card class="summary-card action-card" shadow="never">
            <div class="action-card__title">保存节点</div>
            <p class="action-card__text">
              {{
                isEdit
                  ? "更新后会保留现有节点身份、流量与监控记录。"
                  : "创建成功后可继续进行部署、分组和订阅配置。"
              }}
            </p>
            <el-button
              type="primary"
              size="large"
              class="action-card__primary"
              :loading="submitting"
              @click="submitForm"
            >
              {{ pageActionText }}
            </el-button>
            <el-button
              size="large"
              class="action-card__secondary"
              @click="goBack"
            >
              取消
            </el-button>
          </el-card>
        </div>
      </div>
    </el-form>

    <!-- 创建成功后显示 Token -->
    <el-dialog
      v-model="tokenDialogVisible"
      title="节点创建成功"
      width="min(500px, 92vw)"
      :show-close="false"
      :close-on-click-modal="false"
      :close-on-press-escape="false"
    >
      <el-alert type="success" :closable="false" show-icon>
        <template #title> 节点已创建成功！ </template>
        请保存以下 Token，用于 Node Agent 连接认证。此 Token 只显示一次。
      </el-alert>
      <div class="token-display">
        <div class="token-label">认证 Token</div>
        <div class="token-value">
          <code>{{ createdToken }}</code>
          <el-button link @click="copyToken">
            <el-icon><CopyDocument /></el-icon>
            复制
          </el-button>
        </div>
      </div>
      <div class="agent-config">
        <div class="config-label">Agent 配置示例</div>
        <pre class="config-code">{{ agentConfigExample }}</pre>
      </div>
      <template #footer>
        <el-button type="primary" @click="finishCreate">
          我已保存，完成
        </el-button>
      </template>
    </el-dialog>
    </div>
</div>
</template>

<script setup>
import AdminStickyChrome from '@/components/AdminStickyChrome.vue'
import {
  ref,
  reactive,
  computed,
  onMounted,
  onBeforeUnmount,
  nextTick,
  watch,
} from "vue";
import { useRoute, useRouter } from "vue-router";
import { ElMessage } from "element-plus";
import { ArrowLeft, CopyDocument } from "@element-plus/icons-vue";
import { useNodeStore } from "@/stores/node";
import { certificatesApi, nodeGroupsApi, nodesApi } from "@/api";
import {
  formatNodeTrafficRemaining,
  formatNodeTrafficResetAt,
  formatNodeTrafficUsageSummary,
  getNodeTrafficStateKey,
  getNodeTrafficStateText,
  getNodeTrafficUsagePercent,
  hasNodeTrafficLimit,
} from "@/composables/useNodePresentation";
import { copyText } from "@/utils/clipboard";
import { debounce } from "@/utils/debounce";
import { extractErrorMessage } from "@/utils/entitlement";
import { isValidIPv4Address, isValidIPv6Address } from "@/utils/validators";

const route = useRoute();
const router = useRouter();
const nodeStore = useNodeStore();

const isEdit = computed(() => !!route.params.id);
const pageTitle = computed(() => (isEdit.value ? "编辑节点" : "添加节点"));
const pageDescription = computed(() =>
  isEdit.value
    ? "调整节点接入、TLS、分组与部署参数，保持线上节点配置整洁一致。"
    : "把节点基础接入、智能命名、TLS 与部署配置集中在一个工作区里完成。",
);
const loading = ref(false);
const submitting = ref(false);
const formRef = ref(null);
const tagInputRef = ref(null);
const showTagInput = ref(false);
const newTag = ref("");
const savedAddress = ref("");
const savedAccessDomain = ref("");
const savedDNSManaged = ref(false);
const loadedNodeID = ref(null);
let nodeFormRevision = 0;
const resolvedIPs = ref([]);
const autoDNS = ref(true);
const generatingDNS = ref(false);
const groups = ref([]);
const certificates = ref([]);
const certificatesLoading = ref(false);
const tokenDialogVisible = ref(false);
const createdToken = ref("");
const suggestionLoading = ref(false);
const suggestionEnabled = ref(false);
const nameSuggestionMessage = ref(
  "填写地址后会自动生成节点名称，你也可以手动覆盖。",
);
const isNameManuallyEdited = ref(false);
const isApplyingSuggestedName = ref(false);
const lastSuggestedName = ref("");
let latestSuggestionRequestId = 0;

// SSH 自动安装相关
const enableAutoInstall = ref(false);
const testingConnection = ref(false);
const isSSHHostManuallyEdited = ref(false);
const isApplyingSSHHostDefault = ref(false);
const currentTrafficTotal = ref(0);
const currentTrafficResetAt = ref("");

const trafficLimitUnitOptions = [
  { label: "GiB", value: "GiB" },
  { label: "TiB", value: "TiB" },
];

const TRAFFIC_LIMIT_UNIT_MULTIPLIERS = Object.freeze({
  GiB: 1024 ** 3,
  TiB: 1024 ** 4,
});

const DEFAULT_TLS_DOMAIN = "";

const initialForm = () => ({
  name: "",
  address: "",
  ipv6_address: "",
  access_domain: "",
  port: 18443,
  region: "",
  weight: 1,
  max_users: 0,
  tags: [],
  ip_whitelist_str: "",
  group_ids: [],
  traffic_limit_value: 0,
  traffic_limit_unit: "GiB",
  alert_traffic_threshold: 80,
  tls_enabled: false,
  tls_domain: DEFAULT_TLS_DOMAIN,
  certificate_id: null,
  // SSH 连接信息
  ssh_host: "",
  ssh_port: 22,
  ssh_username: "root",
  ssh_auth_type: "password",
  ssh_password: "",
  ssh_private_key: "",
});

const form = reactive(initialForm());

const pageActionText = computed(() =>
  isEdit.value
    ? "保存修改"
    : enableAutoInstall.value
      ? "创建并安装"
      : "创建节点",
);

const rules = {
  name: [
    { required: true, message: "请输入节点名称", trigger: "blur" },
    {
      min: 2,
      max: 128,
      message: "名称长度在 2 到 128 个字符",
      trigger: "blur",
    },
  ],
  address: [
    { required: true, message: "请输入节点地址", trigger: "blur" },
    { validator: validateAddress, trigger: "blur" },
  ],
  ipv6_address: [{ validator: validateIPv6Optional, trigger: "blur" }],
  access_domain: [{ validator: validateAccessDomain, trigger: "blur" }],
  port: [{ required: true, message: "请输入端口", trigger: "blur" }],
  tls_domain: [{ validator: validateTLSDomain, trigger: "blur" }],
};

const normalizeText = (value) =>
  typeof value === "string" ? value.trim() : "";

const normalizeNodeHost = (value) => {
  const host = normalizeText(value);
  if (host.startsWith("[") && host.endsWith("]") && isValidIPv6Address(host.slice(1, -1))) {
    return host.slice(1, -1);
  }
  return host;
};

const isNodeIP = (address) => isValidIPv4Address(address) || isValidIPv6Address(address);
const isManagementIP = computed(() => isNodeIP(normalizeNodeHost(form.address)));
const showResolvedIPs = computed(() =>
  !isManagementIP.value && Boolean(savedAddress.value) && normalizeNodeHost(form.address) === savedAddress.value,
);
const displayNodeIPs = computed(() => {
  const ips = isManagementIP.value
    ? [normalizeNodeHost(form.address)]
    : showResolvedIPs.value
      ? [...resolvedIPs.value]
      : [];
  const ipv6 = normalizeNodeHost(form.ipv6_address);
  if (ipv6 && isValidIPv6Address(ipv6) && !ips.includes(ipv6)) {
    ips.push(ipv6);
  }
  return ips;
});
const canGenerateDNS = computed(() => isManagementIP.value && !normalizeText(form.access_domain));
const canSyncDNS = computed(() =>
  isManagementIP.value && (
    !normalizeText(form.access_domain) || (savedDNSManaged.value && normalizeText(form.access_domain) === savedAccessDomain.value)
  ),
);
const accessDomainPlaceholder = computed(() => {
  if (isManagementIP.value && !isEdit.value && autoDNS.value) return "保存节点时自动创建，可填写已有域名";
  if (normalizeText(form.address) && !isManagementIP.value) return normalizeText(form.address);
  return "如 node01.example.com（可选）";
});

const getDefaultSSHHost = () => normalizeNodeHost(form.address);

const getEffectiveSSHHost = () =>
  normalizeNodeHost(form.ssh_host) || getDefaultSSHHost();

const syncSSHHostWithNodeAddress = () => {
  if (isEdit.value || !enableAutoInstall.value) return;

  const defaultHost = getDefaultSSHHost();
  const currentHost = normalizeText(form.ssh_host);
  if (currentHost && currentHost === defaultHost) {
    isSSHHostManuallyEdited.value = false;
  }
  if (isSSHHostManuallyEdited.value) return;

  if (form.ssh_host !== defaultHost) {
    isApplyingSSHHostDefault.value = true;
    form.ssh_host = defaultHost;
    isApplyingSSHHostDefault.value = false;
  }
};

const handleSSHHostInput = () => {
  if (isApplyingSSHHostDefault.value) return;

  const currentHost = normalizeText(form.ssh_host);
  if (!currentHost) {
    isSSHHostManuallyEdited.value = false;
    syncSSHHostWithNodeAddress();
    return;
  }

  isSSHHostManuallyEdited.value = currentHost !== getDefaultSSHHost();
};

const namingModeLabel = computed(() => {
  if (suggestionLoading.value) return "识别中";
  if (isNameManuallyEdited.value) return "手动优先";
  if (lastSuggestedName.value) return "自动命名";
  return "等待输入";
});

const deploymentModeLabel = computed(() => {
  if (isEdit.value) return "配置维护";
  return enableAutoInstall.value ? "SSH 自动安装" : "手动接入";
});

const suggestedNameDisplay = computed(
  () => normalizeText(form.name) || lastSuggestedName.value || "等待地址识别",
);

const getTrafficLimitBytes = () => {
  const value = Number(form.traffic_limit_value);
  if (!Number.isFinite(value) || value <= 0) return 0;

  const multiplier =
    TRAFFIC_LIMIT_UNIT_MULTIPLIERS[form.traffic_limit_unit] ||
    TRAFFIC_LIMIT_UNIT_MULTIPLIERS.GiB;
  return Math.round(value * multiplier);
};

const applyTrafficLimitForm = (bytes) => {
  const normalized = Number(bytes) || 0;
  if (normalized <= 0) {
    form.traffic_limit_value = 0;
    form.traffic_limit_unit = "GiB";
    return;
  }

  if (normalized % TRAFFIC_LIMIT_UNIT_MULTIPLIERS.TiB === 0) {
    form.traffic_limit_unit = "TiB";
    form.traffic_limit_value = Number(
      (normalized / TRAFFIC_LIMIT_UNIT_MULTIPLIERS.TiB).toFixed(2),
    );
    return;
  }

  form.traffic_limit_unit = "GiB";
  const gibValue = normalized / TRAFFIC_LIMIT_UNIT_MULTIPLIERS.GiB;
  form.traffic_limit_value = Number(
    gibValue >= 100 ? gibValue.toFixed(0) : gibValue.toFixed(2),
  );
};

const previewTrafficNode = computed(() => ({
  traffic_total: currentTrafficTotal.value,
  traffic_limit: getTrafficLimitBytes(),
  alert_traffic_threshold: form.alert_traffic_threshold,
}));

const hasPreviewTrafficLimit = computed(() =>
  hasNodeTrafficLimit(previewTrafficNode.value),
);
const trafficQuotaSummary = computed(() =>
  formatNodeTrafficUsageSummary(previewTrafficNode.value),
);
const trafficQuotaRemaining = computed(() =>
  formatNodeTrafficRemaining(previewTrafficNode.value),
);
const trafficQuotaPercent = computed(() =>
  getNodeTrafficUsagePercent(previewTrafficNode.value),
);
const trafficQuotaStateText = computed(() =>
  getNodeTrafficStateText(previewTrafficNode.value),
);
const currentTrafficResetLabel = computed(() =>
  formatNodeTrafficResetAt(currentTrafficResetAt.value),
);
const trafficQuotaProgressStatus = computed(() => {
  const state = getNodeTrafficStateKey(previewTrafficNode.value);
  if (state === "hard_capped") return "exception";
  if (state === "soft_capped") return "warning";
  return "success";
});

const summaryDescription = computed(() =>
  normalizeText(form.address)
    ? nameSuggestionMessage.value
    : "填写节点地址后，这里会展示智能命名和关键配置摘要。",
);

const summaryItems = computed(() => [
  {
    label: "地址类型",
    value: isManagementIP.value ? "IP 地址" : normalizeText(form.address) ? "域名" : "未填写",
  },
  {
    label: "节点地址",
    value: normalizeText(form.address) || "未填写",
  },
  {
    label: "Agent 端口",
    value: String(form.port || "-"),
  },
  {
    label: "月流量",
    value: trafficQuotaSummary.value,
  },
  {
    label: "流量状态",
    value: trafficQuotaStateText.value,
  },
  {
    label: "TLS 状态",
    value: form.tls_enabled
      ? normalizeText(form.tls_domain)
        ? `已开启 · ${normalizeText(form.tls_domain)}`
        : "已开启"
      : "未开启",
  },
  {
    label: "所属分组",
    value: form.group_ids.length ? `${form.group_ids.length} 个` : "未选择",
  },
  {
    label: "自动部署",
    value: isEdit.value
      ? "编辑模式"
      : enableAutoInstall.value
        ? "已开启"
        : "未开启",
  },
]);

const summaryChecklist = computed(() => {
  if (!normalizeText(form.address)) {
    return "先填写节点地址，系统会自动生成推荐名称并识别地区。";
  }
  if (!normalizeText(form.name)) {
    return "请确认节点名称，或点击“自动生成”回填推荐名称。";
  }
  if (form.tls_enabled && !normalizeText(form.tls_domain)) {
    return "已开启 TLS，建议补充 TLS 域名并确认系统证书。";
  }
  if (hasPreviewTrafficLimit.value && !isEdit.value) {
    return "已启用节点月流量保护，创建后会从当前时间开始首个计费周期。";
  }
  if (
    !isEdit.value &&
    enableAutoInstall.value &&
    !getEffectiveSSHHost()
  ) {
    return "自动部署已开启，请继续填写服务器 SSH 信息。";
  }
  return "基础信息已完整，可以继续保存或直接创建节点。";
});

const isManualNamingState = computed(
  () =>
    isNameManuallyEdited.value &&
    normalizeText(form.name) !== lastSuggestedName.value,
);

const suggestionTone = computed(() => {
  if (suggestionLoading.value) return "is-neutral";
  if (nameSuggestionMessage.value.includes("失败")) return "is-danger";
  if (isManualNamingState.value) {
    return "is-warning";
  }
  if (normalizeText(form.address) && normalizeText(form.name)) {
    return "is-success";
  }
  return "is-neutral";
});

const suggestionHeadline = computed(() => {
  if (suggestionLoading.value) return "智能识别中";
  if (suggestionTone.value === "is-danger") return "命名识别异常";
  if (suggestionTone.value === "is-warning") return "已切换手动命名";
  if (normalizeText(form.address) && normalizeText(form.name))
    return "命名建议";
  return "等待地址输入";
});

const clearFieldValidation = (fields) => {
  nextTick(() => {
    formRef.value?.clearValidate(fields);
  });
};

const isValidDomain = (value) =>
  /^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$/.test(
    value,
  );

function validateAddress(rule, value, callback) {
  value = normalizeNodeHost(value);
  if (!value) {
    callback(new Error("请输入节点地址"));
    return;
  }

  if (!isNodeIP(value) && !isValidDomain(value)) {
    callback(new Error("请输入有效的 IPv4、IPv6 或域名"));
    return;
  }
  callback();
}

function validateIPv6Optional(rule, value, callback) {
  const normalized = normalizeNodeHost(value);
  if (!normalized) {
    callback();
    return;
  }
  if (!isValidIPv6Address(normalized)) {
    callback(new Error("请输入有效的 IPv6 地址（例如 2606:4700:4700::1111）"));
    return;
  }
  callback();
}

function validateAccessDomain(rule, value, callback) {
  const raw = normalizeText(value);
  const domain = raw.replace(/\.$/, "");
  if (raw && (domain.length > 253 || !isValidDomain(domain) || !/\.[a-z]{2,}$/i.test(domain))) {
    callback(new Error("请输入完整的接入域名，例如 node01.example.com"));
    return;
  }
  callback();
}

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

const agentConfigExample = computed(() => {
  return `# agent.yaml
panel:
  url: "${window.location.origin}"
  
node:
  name: "${form.name}"
  token: "${createdToken.value}"
  
xray:
  config_path: "/usr/local/etc/xray/config.json"

health:
  port: ${form.port}`;
});

const buildSuggestionDetail = (result) => {
  const parts = [];
  if (normalizeText(result?.location_label)) {
    parts.push(result.location_label);
  } else if (normalizeText(result?.suggested_region)) {
    parts.push(result.suggested_region);
  }
  if (normalizeText(result?.resolved_ip)) {
    parts.push(result.resolved_ip);
  }
  return parts.join(" / ");
};

const canSuggestNodeName = () => {
  const address = normalizeNodeHost(form.address);
  if (!address) return false;
  return isNodeIP(address) || isValidDomain(address);
};

const setNameSuggestionMessage = (message) => {
  nameSuggestionMessage.value =
    message || "填写地址后会自动生成节点名称，你也可以手动覆盖。";
};

const applySuggestedName = (result, force = false) => {
  const previousSuggestedName = lastSuggestedName.value;
  lastSuggestedName.value = normalizeText(result?.suggested_name);

  if (!normalizeText(form.region) && normalizeText(result?.suggested_region)) {
    form.region = result.suggested_region;
  }

  const shouldOverwriteName =
    force ||
    !normalizeText(form.name) ||
    !isNameManuallyEdited.value ||
    normalizeText(form.name) === previousSuggestedName;

  const detail = buildSuggestionDetail(result);
  if (shouldOverwriteName && lastSuggestedName.value) {
    isApplyingSuggestedName.value = true;
    form.name = lastSuggestedName.value;
    isApplyingSuggestedName.value = false;
    isNameManuallyEdited.value = false;
    clearFieldValidation(["name", "region"]);
    setNameSuggestionMessage(
      detail
        ? `已识别 ${detail}，节点名称已自动生成。`
        : `节点名称已自动生成：${lastSuggestedName.value}`,
    );
    return;
  }

  setNameSuggestionMessage(
    detail
      ? `已识别 ${detail}，已保留当前手动名称。点击“自动生成”可重新回填。`
      : "已保留当前手动名称。点击“自动生成”可重新回填。",
  );
};

const generateSuggestedName = async (force = false) => {
  const address = normalizeNodeHost(form.address);
  if (!address) {
    suggestionLoading.value = false;
    if (!normalizeText(form.name)) {
      lastSuggestedName.value = "";
    }
    setNameSuggestionMessage();
    return;
  }

  if (!canSuggestNodeName()) {
    suggestionLoading.value = false;
    setNameSuggestionMessage("地址格式可用后会自动生成节点名称。");
    return;
  }

  const requestId = ++latestSuggestionRequestId;
  suggestionLoading.value = true;
  if (force) {
    setNameSuggestionMessage("正在根据地址解析节点名称...");
  }

  try {
    const result = await nodesApi.suggestName({
      address,
      region: normalizeText(form.region) || undefined,
    });
    if (requestId !== latestSuggestionRequestId) return;
    applySuggestedName(result, force);
  } catch (e) {
    if (requestId !== latestSuggestionRequestId) return;
    setNameSuggestionMessage(
      force
        ? "自动生成失败，请检查地址后重试。"
        : "地址已更新，但名称识别失败，可稍后点击“自动生成”重试。",
    );
    if (force) {
      ElMessage.error(e.message || "自动生成失败");
    }
  } finally {
    if (requestId === latestSuggestionRequestId) {
      suggestionLoading.value = false;
    }
  }
};

const debouncedSuggestName = debounce(() => {
  void generateSuggestedName(false);
}, 500);

const handleAddressBlur = () => {
  if (!suggestionEnabled.value) return;
  debouncedSuggestName.cancel();
  void generateSuggestedName(false);
};

const handleNameInput = () => {
  if (!suggestionEnabled.value || isApplyingSuggestedName.value) {
    return;
  }

  if (normalizeText(form.name) === lastSuggestedName.value) {
    isNameManuallyEdited.value = false;
    clearFieldValidation(["name"]);
    return;
  }

  isNameManuallyEdited.value = true;
  if (normalizeText(form.name)) {
    clearFieldValidation(["name"]);
  }
  setNameSuggestionMessage("已切换为手动命名，点击“自动生成”可重新回填。");
};

const fetchGroups = async () => {
  try {
    const res = await nodeGroupsApi.list();
    groups.value = res?.groups || res || [];
  } catch (e) {
    console.error("获取分组失败:", e);
  }
};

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

const fetchNode = async (id, revision) => {
  if (!id) return;

  loading.value = true;
  try {
    const node = await nodeStore.fetchNode(id);
    if (revision !== nodeFormRevision || route.params.id !== id) return;

    loadedNodeID.value = id;
    form.name = node.name;
    form.address = node.address;
    form.ipv6_address = node.ipv6_address || "";
    savedAddress.value = normalizeNodeHost(node.address);
    resolvedIPs.value = Array.isArray(node.resolved_ips) ? node.resolved_ips : [];
    form.access_domain = node.access_domain || "";
    savedAccessDomain.value = form.access_domain;
    savedDNSManaged.value = Boolean(node.access_dns_managed);
    form.port = node.port;
    form.region = node.region || "";
    form.weight = node.weight || 1;
    form.max_users = node.max_users || 0;
    form.tags = parseTags(node.tags);
    form.ip_whitelist_str = node.ip_whitelist
      ? Array.isArray(node.ip_whitelist)
        ? node.ip_whitelist.join("\n")
        : ""
      : "";
    form.group_ids = Array.isArray(node.group_ids)
      ? node.group_ids
      : node.group_id
        ? [node.group_id]
        : [];
    applyTrafficLimitForm(node.traffic_limit);
    form.alert_traffic_threshold = Number(node.alert_traffic_threshold) || 80;
    currentTrafficTotal.value = Number(node.traffic_total) || 0;
    currentTrafficResetAt.value = node.traffic_reset_at || "";
    form.tls_enabled = Boolean(node.tls_enabled);
    form.tls_domain = node.tls_domain || "";
    form.certificate_id = node.certificate_id ?? null;

    isNameManuallyEdited.value = Boolean(normalizeText(node.name));
    lastSuggestedName.value = "";
    setNameSuggestionMessage(
      "当前名称视为手动命名，修改地址或地区后不会自动覆盖，可点击“自动生成”重新回填。",
    );
  } catch (e) {
    if (revision === nodeFormRevision) ElMessage.error(e.message || "获取节点详情失败");
  } finally {
    if (revision === nodeFormRevision) loading.value = false;
  }
};

const parseTags = (tags) => {
  if (Array.isArray(tags)) return tags;
  if (typeof tags === "string") {
    try {
      return JSON.parse(tags);
    } catch (e) {
      console.warn("Failed to parse tags JSON:", e);
      return [];
    }
  }
  return [];
};

const showTagInputField = () => {
  showTagInput.value = true;
  nextTick(() => {
    tagInputRef.value?.focus();
  });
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

const generateAccessDomain = async () => {
  if (generatingDNS.value || submitting.value || !canSyncDNS.value) return;

  const id = route.params.id;
  const address = normalizeNodeHost(form.address);
  if (!id || loadedNodeID.value !== id || savedAddress.value !== address) return;
  const revision = nodeFormRevision;

  generatingDNS.value = true;
  try {
    const result = await nodesApi.createAccessDomain(id);
    if (revision !== nodeFormRevision || route.params.id !== id) return;
    if (normalizeNodeHost(form.address) === address &&
        (!normalizeText(form.access_domain) || normalizeText(form.access_domain) === savedAccessDomain.value)) {
      form.access_domain = result.access_domain;
    }
    savedAccessDomain.value = result.access_domain;
    savedDNSManaged.value = Boolean(result.access_dns_managed);
    ElMessage.success(`接入域名已配置：${result.access_domain}`);
  } catch (error) {
    if (revision === nodeFormRevision) ElMessage.error(extractErrorMessage(error) || "创建接入域名失败");
  } finally {
    if (revision === nodeFormRevision) generatingDNS.value = false;
  }
};

const submitForm = async () => {
  if (submitting.value || generatingDNS.value || loading.value) return;
  const id = route.params.id;
  const revision = nodeFormRevision;
  if (id && loadedNodeID.value !== id) return;
  submitting.value = true;
  try {
    const isFormValid = await formRef.value.validate().then(() => true).catch(() => false);
    if (!isFormValid || revision !== nodeFormRevision || route.params.id !== id) return;
    if (form.tls_enabled && !normalizeText(form.tls_domain)) {
      ElMessage.error("启用 TLS 时请输入 TLS 域名");
      return;
    }

    const ipWhitelist = form.ip_whitelist_str
      .split("\n")
      .map((s) => s.trim())
      .filter(Boolean);

    const data = {
      name: form.name,
      address: normalizeNodeHost(form.address),
      ipv6_address: normalizeNodeHost(form.ipv6_address),
      access_domain: normalizeText(form.access_domain),
      port: form.port,
      region: form.region,
      weight: form.weight,
      max_users: form.max_users,
      tags: form.tags,
      ip_whitelist: ipWhitelist,
      group_id: form.group_ids[0] || null,
      group_ids: form.group_ids,
      traffic_limit: getTrafficLimitBytes(),
      alert_traffic_threshold: form.alert_traffic_threshold,
      tls_enabled: form.tls_enabled,
      tls_domain: normalizeText(form.tls_domain).toLowerCase(),
      certificate_id: form.certificate_id || null,
    };

    // 如果开启了自动安装，添加 SSH 信息
    if (enableAutoInstall.value) {
      const sshHost = getEffectiveSSHHost();
      if (!sshHost) {
        ElMessage.error("请先填写节点地址或服务器 IP");
        return;
      }
      if (form.ssh_auth_type === "password" && !form.ssh_password) {
        ElMessage.error("请输入 SSH 密码");
        return;
      }
      if (form.ssh_auth_type === "key" && !form.ssh_private_key) {
        ElMessage.error("请输入 SSH 私钥");
        return;
      }

      data.ssh = {
        host: sshHost,
        port: form.ssh_port,
        username: form.ssh_username,
        password: form.ssh_auth_type === "password" ? form.ssh_password : "",
        private_key: form.ssh_auth_type === "key" ? form.ssh_private_key : "",
      };
    }

    if (isEdit.value) {
      if (data.access_domain === savedAccessDomain.value) delete data.access_domain;
      const res = await nodeStore.updateNode(id, data);
      if (revision !== nodeFormRevision) return;
      if (res.dns_warning) {
        form.access_domain = res.access_domain || "";
        savedAccessDomain.value = form.access_domain;
        savedAddress.value = normalizeNodeHost(res.address);
        savedDNSManaged.value = Boolean(res.access_dns_managed);
        ElMessage({ type: "warning", message: res.dns_warning, duration: 0, showClose: true });
        return;
      }
      ElMessage.success("更新成功");
      router.push("/admin/nodes");
    } else {
      const res = await nodeStore.createNode({ ...data, auto_dns: canGenerateDNS.value && autoDNS.value });
      if (revision !== nodeFormRevision) return;
      if (res.access_domain) form.access_domain = res.access_domain;
      if (res.dns_warning) {
        ElMessage({ type: "warning", message: res.dns_warning, duration: 0, showClose: true });
      } else if (res.access_domain && !data.access_domain) {
        ElMessage.success(`已创建接入域名：${res.access_domain}`);
      }

      // 如果已启动后台自动安装
      if (res.installing) {
        ElMessage.success(res.message || "节点创建成功，后台自动安装已开始");
        router.push("/admin/nodes");
      } else if (res.token) {
        // 没有自动安装，显示 Token
        createdToken.value = res.token;
        tokenDialogVisible.value = true;
      } else {
        ElMessage.success("创建成功");
        router.push("/admin/nodes");
      }
    }
  } catch (e) {
    if (revision === nodeFormRevision) ElMessage.error(extractErrorMessage(e) || "操作失败");
  } finally {
    if (revision === nodeFormRevision) submitting.value = false;
  }
};

const copyToken = async () => {
  try {
    await copyText(createdToken.value);
    ElMessage.success("已复制到剪贴板");
  } catch (error) {
    ElMessage.error(extractErrorMessage(error) || "复制失败");
  }
};

// 测试 SSH 连接
const testSSHConnection = async () => {
  const sshHost = getEffectiveSSHHost();
  if (!sshHost) {
    ElMessage.error("请先填写节点地址或服务器 IP");
    return;
  }
  if (form.ssh_auth_type === "password" && !form.ssh_password) {
    ElMessage.error("请输入 SSH 密码");
    return;
  }
  if (form.ssh_auth_type === "key" && !form.ssh_private_key) {
    ElMessage.error("请输入 SSH 私钥");
    return;
  }

  testingConnection.value = true;
  try {
    const res = await nodesApi.testConnection({
      host: sshHost,
      port: form.ssh_port,
      username: form.ssh_username,
      password: form.ssh_auth_type === "password" ? form.ssh_password : "",
      private_key: form.ssh_auth_type === "key" ? form.ssh_private_key : "",
    });

    if (res.success) {
      ElMessage.success("SSH 连接测试成功");
    } else {
      ElMessage.error(res.message || "SSH 连接失败");
    }
  } catch (e) {
    ElMessage.error(e.message || "SSH 连接测试失败");
  } finally {
    testingConnection.value = false;
  }
};

const finishCreate = () => {
  tokenDialogVisible.value = false;
  router.push("/admin/nodes");
};

const goBack = () => {
  router.push("/admin/nodes");
};

watch(
  () => [
    normalizeText(form.address),
    normalizeText(form.region),
  ],
  ([address]) => {
    if (!suggestionEnabled.value) return;
    if (!address) {
      lastSuggestedName.value = "";
      if (!normalizeText(form.name) || !isNameManuallyEdited.value) {
        setNameSuggestionMessage();
      }
      return;
    }
    debouncedSuggestName();
  },
);

watch(
  () => [enableAutoInstall.value, normalizeText(form.address)],
  () => {
    syncSSHHostWithNodeAddress();
  },
);

onMounted(() => {
  void Promise.all([fetchGroups(), fetchCertificates()]);
});

watch(
  () => route.params.id,
  async (id) => {
    const revision = ++nodeFormRevision;
    debouncedSuggestName.cancel();
    latestSuggestionRequestId++;
    suggestionEnabled.value = false;
    suggestionLoading.value = false;
    submitting.value = false;
    generatingDNS.value = false;
    loading.value = false;
    loadedNodeID.value = null;
    savedAddress.value = "";
    savedAccessDomain.value = "";
    savedDNSManaged.value = false;
    resolvedIPs.value = [];
    tokenDialogVisible.value = false;
    createdToken.value = "";
    enableAutoInstall.value = false;
    autoDNS.value = true;
    isNameManuallyEdited.value = false;
    isSSHHostManuallyEdited.value = false;
    lastSuggestedName.value = "";
    Object.assign(form, initialForm());
    setNameSuggestionMessage();
    await fetchNode(id, revision);
    if (revision === nodeFormRevision) suggestionEnabled.value = true;
  },
  { immediate: true },
);

onBeforeUnmount(() => {
  nodeFormRevision++;
  debouncedSuggestName.cancel();
  latestSuggestionRequestId += 1;
});
</script>

<style scoped>
.node-form-page {
  --node-ink: var(--el-text-color-primary);
  --node-muted: var(--el-text-color-secondary);
  --node-line: var(--admin-border, var(--el-border-color-lighter));
  --node-surface: var(--admin-surface-strong, var(--el-bg-color));
  --node-surface-soft: var(--admin-surface-soft, var(--el-fill-color-light));
  --node-accent: var(--el-color-primary);
  --node-accent-soft: var(--el-color-primary-light-9);
  min-height: 100%;
  padding: 0;
  background: transparent;
}

.hero-panel {
  max-width: 1360px;
  margin: 0 auto 20px;
  padding: 22px 26px;
  border-radius: 20px;
  border: 1px solid var(--node-line);
  background:
    radial-gradient(
      circle at top right,
      rgba(59, 130, 246, 0.08),
      transparent 34%
    ),
    linear-gradient(
      135deg,
      var(--node-surface) 0%,
      var(--node-surface-soft) 100%
    );
  box-shadow: var(--admin-shadow-soft, 0 12px 32px rgba(15, 23, 42, 0.08));
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 20px;
  flex-wrap: wrap;
}

.hero-panel__nav {
  display: flex;
  align-items: flex-start;
  gap: 20px;
  flex: 1 1 640px;
}

.back-link {
  padding: 8px 0;
  color: var(--node-muted);
}

.back-link:hover {
  color: var(--node-accent);
}

.hero-panel__copy {
  display: grid;
  gap: 8px;
}

.hero-panel__eyebrow {
  font-size: 11px;
  letter-spacing: 0.22em;
  text-transform: uppercase;
  color: var(--node-muted);
}

.page-title {
  margin: 0;
  font-size: clamp(24px, 3vw, 32px);
  line-height: 1.15;
  color: var(--node-ink);
  font-weight: 700;
}

.page-subtitle {
  margin: 0;
  max-width: 720px;
  color: var(--node-muted);
  font-size: 14px;
  line-height: 1.65;
}

.hero-panel__stats {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 12px;
  min-width: min(100%, 340px);
  flex: 1 1 320px;
}

.hero-stat {
  padding: 14px 16px;
  border-radius: 14px;
  border: 1px solid var(--node-line);
  background: var(--el-fill-color-light);
  display: grid;
  gap: 6px;
}

.hero-stat__label {
  font-size: 12px;
  color: var(--node-muted);
}

.hero-stat__value {
  font-size: 16px;
  line-height: 1.25;
  color: var(--node-ink);
  word-break: break-word;
}

.node-form {
  max-width: 1360px;
  margin: 0 auto;
}

.form-layout {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 320px;
  gap: 20px;
  align-items: start;
}

.form-main {
  display: grid;
  gap: 20px;
}

.form-side {
  position: sticky;
  top: 20px;
  display: grid;
  gap: 20px;
}

.section-card,
.summary-card {
  border-radius: 20px;
  border: 1px solid var(--node-line);
  background: var(--node-surface);
  box-shadow: var(--admin-shadow-soft, 0 12px 32px rgba(15, 23, 42, 0.06));
}

.section-card :deep(.el-card__header),
.summary-card :deep(.el-card__header) {
  border-bottom: none;
  background: transparent;
}

.section-card :deep(.el-card__header) {
  padding: 22px 24px 0;
}

.section-card :deep(.el-card__body) {
  padding: 20px 24px 24px;
}

.summary-card :deep(.el-card__body) {
  padding: 22px;
}

.section-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.section-head--split {
  align-items: center;
}

.section-title {
  margin: 0;
  font-size: 19px;
  color: var(--node-ink);
  font-weight: 700;
}

.section-subtitle {
  margin: 6px 0 0;
  color: var(--node-muted);
  font-size: 13px;
  line-height: 1.6;
}

.form-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 18px 16px;
}

.field-span-2 {
  grid-column: 1 / -1;
}

.node-form :deep(.el-form-item) {
  margin-bottom: 0;
}

.node-form :deep(.el-form-item__label) {
  padding-bottom: 8px;
  color: var(--node-ink);
  font-weight: 600;
  line-height: 1.25;
}

.node-form :deep(.el-form-item__content) {
  display: block;
}

.node-form :deep(.el-form-item__error) {
  position: static;
  margin-top: 8px;
  line-height: 1.5;
}

.node-form :deep(.el-input__wrapper),
.node-form :deep(.el-select__wrapper),
.node-form :deep(.el-textarea__inner) {
  border-radius: 12px;
  background-color: var(--el-fill-color-blank);
  box-shadow: 0 0 0 1px var(--el-border-color) inset;
  color: var(--el-text-color-primary);
}

.node-form :deep(.el-input__inner),
.node-form :deep(.el-textarea__inner) {
  color: var(--el-text-color-primary);
}

.node-form :deep(.el-input-number) {
  border-radius: 12px;
}

.node-form :deep(.el-input-number .el-input__wrapper) {
  border-radius: 12px;
  background-color: var(--el-fill-color-blank);
}

.node-form :deep(.el-input-number__decrease),
.node-form :deep(.el-input-number__increase) {
  background-color: var(--el-fill-color-light);
  color: var(--el-text-color-regular);
  border-color: var(--el-border-color);
}

.node-form :deep(.el-input-number__decrease) {
  border-radius: 11px 0 0 11px;
}

.node-form :deep(.el-input-number__increase) {
  border-radius: 0 11px 11px 0;
}

.node-form :deep(.el-input__wrapper.is-focus),
.node-form :deep(.el-select__wrapper.is-focused),
.node-form :deep(.el-textarea__inner:focus) {
  box-shadow:
    0 0 0 1px var(--el-color-primary) inset,
    0 0 0 3px rgba(59, 130, 246, 0.16);
}

.node-form :deep(.el-checkbox) {
  margin-top: 8px;
}

.name-field {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
}

.name-field :deep(.el-input) {
  flex: 1;
}

.name-field__action {
  min-width: 116px;
  height: 40px;
  border-radius: 12px;
}

.address-summary {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 6px 10px;
}

.address-summary code {
  padding: 2px 8px;
  border-radius: 6px;
  border: 1px solid var(--node-line);
  background: var(--el-fill-color-light);
  color: var(--node-ink);
  font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
  font-size: 12px;
  overflow-wrap: anywhere;
}

.generate-dns-button {
  margin-top: 8px;
}

.suggestion-banner {
  margin-top: 10px;
  padding: 12px 14px;
  border-radius: 12px;
  border: 1px solid transparent;
  display: grid;
  gap: 4px;
}

.suggestion-banner__label {
  font-size: 12px;
  font-weight: 700;
  letter-spacing: 0.04em;
}

.suggestion-banner__text {
  font-size: 13px;
  line-height: 1.55;
}

.suggestion-banner.is-success {
  background: var(--el-color-primary-light-9);
  border-color: var(--el-color-primary-light-7);
  color: var(--el-color-primary);
}

.suggestion-banner.is-warning {
  background: var(--el-color-warning-light-9);
  border-color: var(--el-color-warning-light-7);
  color: var(--el-color-warning);
}

.suggestion-banner.is-danger {
  background: var(--el-color-danger-light-9);
  border-color: var(--el-color-danger-light-7);
  color: var(--el-color-danger);
}

.suggestion-banner.is-neutral {
  background: var(--el-fill-color-light);
  border-color: var(--node-line);
  color: var(--node-muted);
}

.field-tip,
.field-tip-inline {
  margin-top: 8px;
  font-size: 12px;
  line-height: 1.6;
  color: var(--node-muted);
}

.full-width-input,
.full-width-control {
  width: 100%;
}

.slider-field {
  display: flex;
  align-items: center;
  gap: 16px;
}

.slider-field__control {
  flex: 1;
}

.slider-pill {
  flex: none;
  min-width: 88px;
  padding: 6px 14px;
  border-radius: 999px;
  background: var(--node-accent-soft);
  border: 1px solid var(--el-color-primary-light-7);
  color: var(--node-accent);
  font-size: 13px;
  font-weight: 700;
  text-align: center;
}

.quota-field {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 110px;
  gap: 12px;
}

.quota-field__input,
.quota-field__unit {
  width: 100%;
}

.quota-panel {
  display: grid;
  gap: 10px;
  padding: 16px 18px;
  border-radius: 14px;
  border: 1px solid var(--node-line);
  background: var(--el-fill-color-light);
}

.quota-panel__headline {
  font-size: 17px;
  font-weight: 700;
  color: var(--node-ink);
}

.quota-panel__meta {
  display: flex;
  flex-wrap: wrap;
  gap: 10px;
  font-size: 13px;
  color: var(--node-muted);
}

.quota-policy-list {
  display: grid;
  gap: 10px;
}

.quota-policy-item {
  display: grid;
  gap: 4px;
  padding: 12px 14px;
  border-radius: 12px;
  background: var(--el-fill-color-light);
  border: 1px solid var(--node-line);
}

.quota-policy-item strong {
  color: var(--node-ink);
  font-size: 13px;
}

.quota-policy-item span {
  color: var(--node-muted);
  font-size: 13px;
  line-height: 1.55;
}

.option-secondary {
  margin-left: 8px;
  color: var(--el-text-color-secondary);
}

.certificate-tip {
  margin-top: 8px;
  font-size: 12px;
  line-height: 1.5;
  color: var(--node-accent);
}

.tags-input {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
  width: 100%;
}

.tag-chip {
  margin: 0;
}

.tag-editor {
  width: 140px;
}

.switch-field {
  display: grid;
  gap: 10px;
}

.section-note {
  margin-bottom: 16px;
  padding: 12px 14px;
  border-radius: 12px;
  border: 1px solid var(--node-line);
  background: var(--el-fill-color-light);
  color: var(--node-muted);
  font-size: 13px;
  line-height: 1.6;
}

.section-actions {
  display: flex;
  justify-content: flex-start;
}

.summary-card__head {
  display: grid;
  gap: 8px;
}

.summary-card__eyebrow {
  font-size: 11px;
  letter-spacing: 0.2em;
  text-transform: uppercase;
  color: var(--node-muted);
}

.summary-card__title {
  font-size: 24px;
  line-height: 1.2;
  color: var(--node-ink);
  word-break: break-word;
}

.summary-card__description {
  margin: 0;
  color: var(--node-muted);
  font-size: 13px;
  line-height: 1.65;
}

.summary-list {
  margin-top: 18px;
  display: grid;
}

.summary-list__item {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 14px;
  padding: 11px 0;
  border-top: 1px solid var(--node-line);
  font-size: 13px;
  color: var(--node-muted);
}

.summary-list__item strong {
  color: var(--node-ink);
  text-align: right;
  line-height: 1.5;
  word-break: break-word;
}

.summary-highlight {
  margin-top: 18px;
  padding: 14px 16px;
  border-radius: 14px;
  border: 1px solid var(--node-line);
  background: linear-gradient(
    135deg,
    rgba(59, 130, 246, 0.1),
    rgba(245, 158, 11, 0.08)
  );
}

.summary-highlight span {
  display: block;
  margin-bottom: 6px;
  font-size: 12px;
  font-weight: 700;
  color: var(--node-ink);
}

.summary-highlight p {
  margin: 0;
  color: var(--node-muted);
  font-size: 13px;
  line-height: 1.65;
}

.action-card {
  background: linear-gradient(
    180deg,
    var(--node-surface),
    var(--node-surface-soft)
  );
}

.action-card__title {
  font-size: 20px;
  font-weight: 700;
  color: var(--node-ink);
}

.action-card__text {
  margin: 8px 0 18px;
  color: var(--node-muted);
  font-size: 13px;
  line-height: 1.65;
}

.action-card__primary,
.action-card__secondary {
  width: 100%;
  height: 44px;
  border-radius: 12px;
}

.action-card__secondary {
  margin-top: 10px;
  margin-left: 0;
}

.token-display {
  margin-top: 20px;
  padding: 16px;
  background: var(--el-fill-color-light);
  border: 1px solid var(--node-line);
  border-radius: 14px;
}

.token-label {
  font-size: 14px;
  color: var(--el-text-color-secondary);
  margin-bottom: 8px;
}

.token-value {
  display: flex;
  align-items: center;
  gap: 12px;
}

.token-value code {
  flex: 1;
  padding: 8px 12px;
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color);
  border-radius: 6px;
  color: var(--el-text-color-primary);
  font-family: monospace;
  word-break: break-all;
}

.agent-config {
  margin-top: 20px;
}

.config-label {
  font-size: 14px;
  color: var(--el-text-color-secondary);
  margin-bottom: 8px;
}

.config-code {
  padding: 12px;
  background: var(--el-fill-color-darker);
  border: 1px solid var(--node-line);
  border-radius: 10px;
  color: var(--el-text-color-primary);
  font-family: monospace;
  font-size: 12px;
  overflow-x: auto;
  white-space: pre;
}

:global(html.dark) .node-form-page .hero-panel {
  background:
    radial-gradient(
      circle at top right,
      rgba(59, 130, 246, 0.16),
      transparent 36%
    ),
    linear-gradient(135deg, rgba(24, 34, 52, 0.96) 0%, rgba(17, 24, 39, 0.96) 100%);
}

:global(html.dark) .node-form-page .hero-stat,
:global(html.dark) .node-form-page .quota-panel,
:global(html.dark) .node-form-page .quota-policy-item,
:global(html.dark) .node-form-page .section-note {
  background: rgba(15, 23, 42, 0.56);
}

:global(html.dark) .node-form-page .summary-highlight {
  background: linear-gradient(
    135deg,
    rgba(59, 130, 246, 0.16),
    rgba(245, 158, 11, 0.12)
  );
}

@media (max-width: 1180px) {
  .form-layout {
    grid-template-columns: 1fr;
  }

  .form-side {
    position: static;
  }
}

@media (max-width: 768px) {
  .node-form-page {
    padding: 0;
  }

  .hero-panel {
    padding: 18px;
    border-radius: 16px;
  }

  .hero-panel__nav {
    flex-direction: column;
    gap: 12px;
  }

  .hero-panel__stats {
    grid-template-columns: 1fr;
    width: 100%;
  }

  .page-title {
    font-size: clamp(22px, 6vw, 28px);
  }

  .form-grid {
    grid-template-columns: 1fr;
  }

  .field-span-2 {
    grid-column: auto;
  }

  .name-field,
  .slider-field,
  .quota-field {
    flex-direction: column;
    align-items: stretch;
  }

  .name-field__action {
    width: 100%;
  }

  .quota-field {
    grid-template-columns: 1fr;
  }

  .slider-pill {
    width: 100%;
  }

  .section-card :deep(.el-card__header),
  .section-card :deep(.el-card__body),
  .summary-card :deep(.el-card__body) {
    padding-left: 16px;
    padding-right: 16px;
  }
}
</style>
