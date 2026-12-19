<template>
  <div class="admin-trials-page">
    
    <AdminStickyChrome>
      <div class="page-header">
            <div class="page-heading">
              <h1 class="page-title">
                试用管理
              </h1>
              <p class="page-subtitle">
                查看试用数据、执行过期检查并为指定用户授予试用
              </p>
            </div>
            <div class="page-actions">
              <el-button
                type="primary"
                @click="showGrantDialog"
              >
                <el-icon class="el-icon--left">
                  <Plus />
                </el-icon>
                授予试用
              </el-button>
            </div>
          </div>

          <div class="overview-strip">
            <div class="overview-card">
              <span class="overview-label">总试用数</span>
              <strong class="overview-value">{{ stats.total_trials || 0 }}</strong>
            </div>
            <div class="overview-card">
              <span class="overview-label">活跃试用</span>
              <strong class="overview-value is-success">{{ stats.active_trials || 0 }}</strong>
            </div>
            <div class="overview-card">
              <span class="overview-label">已过期</span>
              <strong class="overview-value is-warning">{{ stats.expired_trials || 0 }}</strong>
            </div>
            <div class="overview-card">
              <span class="overview-label">已转化</span>
              <strong class="overview-value is-primary">{{ stats.converted_trials || 0 }}</strong>
            </div>
            <div class="overview-card">
              <span class="overview-label">转化率</span>
              <strong class="overview-value is-success">{{ (stats.conversion_rate || 0).toFixed(1) }}%</strong>
            </div>
          </div>

          <div class="toolbar-card">
            <div class="toolbar-actions">
              <span class="toolbar-summary">
                当前试用功能{{ trialConfig.enabled ? '已启用' : '已禁用' }}，默认时长 {{ trialConfig.duration || 0 }} 天
              </span>
              <el-button
                type="warning"
                :loading="expiring"
                @click="expireTrials"
              >
                <el-icon class="el-icon--left">
                  <Timer />
                </el-icon>
                手动过期检查
              </el-button>
              <el-button @click="refreshAll">
                <el-icon class="el-icon--left">
                  <Refresh />
                </el-icon>
                刷新统计
              </el-button>
            </div>
          </div>
    </AdminStickyChrome>
    <div class="admin-page-body">

    <div class="detail-grid">
      <el-card
        shadow="never"
        class="config-card"
      >
        <template #header>
          <div class="card-header">
            <span>试用配置</span>
            <el-button size="small" type="primary" link @click="openConfigDialog">
              编辑配置
            </el-button>
          </div>
        </template>
        <el-descriptions
          :column="isMobile ? 1 : 2"
          border
        >
          <el-descriptions-item label="试用功能">
            <span :class="['metric-pill', trialConfig.enabled ? 'is-success' : 'is-danger']">
              {{ trialConfig.enabled ? '已启用' : '已禁用' }}
            </span>
          </el-descriptions-item>
          <el-descriptions-item label="注册自动激活">
            <span :class="['metric-pill', trialConfig.auto_activate ? 'is-success' : 'is-muted']">
              {{ trialConfig.auto_activate ? '已开启' : '手动激活' }}
            </span>
          </el-descriptions-item>
          <el-descriptions-item label="试用时长">
            {{ trialConfig.duration || 0 }} 天
          </el-descriptions-item>
          <el-descriptions-item label="流量限制">
            {{ formatTraffic(trialConfig.traffic_limit) }}
          </el-descriptions-item>
          <el-descriptions-item label="邮箱验证">
            <span :class="['metric-pill', trialConfig.require_email_verify ? 'is-warning' : 'is-muted']">
              {{ trialConfig.require_email_verify ? '需要验证' : '无需验证' }}
            </span>
          </el-descriptions-item>
        </el-descriptions>
      </el-card>

      <el-card
        shadow="never"
        class="search-card"
      >
        <template #header>
          <div class="card-header">
            <span>查询用户试用</span>
          </div>
        </template>
        <el-form
          :inline="!isMobile"
          class="trial-search-form"
          @submit.prevent="searchUserTrial"
        >
          <el-form-item label="用户ID">
            <el-input
              v-model="searchUserId"
              inputmode="numeric"
              placeholder="输入用户ID"
              clearable
            />
          </el-form-item>
          <el-form-item>
            <el-button
              type="primary"
              :loading="searching"
              native-type="submit"
            >
              查询
            </el-button>
          </el-form-item>
        </el-form>
        <div
          v-if="searchResult"
          class="search-result"
        >
          <el-descriptions
            :column="isMobile ? 1 : 2"
            border
          >
            <el-descriptions-item label="用户ID">
              {{ searchResult.user_id }}
            </el-descriptions-item>
            <el-descriptions-item label="状态">
              <span :class="['metric-pill', getStatusPillClass(searchResult.status)]">{{ getStatusLabel(searchResult.status) }}</span>
            </el-descriptions-item>
            <el-descriptions-item label="开始时间">
              {{ formatTime(searchResult.start_at) }}
            </el-descriptions-item>
            <el-descriptions-item label="到期时间">
              {{ formatTime(searchResult.expire_at) }}
            </el-descriptions-item>
            <el-descriptions-item label="剩余天数">
              {{ searchResult.remaining_days }} 天
            </el-descriptions-item>
            <el-descriptions-item label="流量使用">
              {{ formatTraffic(searchResult.traffic_used) }} / {{ formatTraffic(searchResult.traffic_limit) }}
            </el-descriptions-item>
          </el-descriptions>
        </div>
        <el-empty
          v-else-if="searchResult === null && searchUserId"
          description="该用户没有试用记录"
        />
      </el-card>
    </div>

    <el-dialog
      :append-to-body="isMobile"
      v-model="grantDialogVisible"
      title="授予试用"
      :width="isMobile ? 'calc(100vw - 24px)' : '420px'"
    >
      <el-form
        ref="grantFormRef"
        :model="grantForm"
        :rules="grantRules"
        :label-width="isMobile ? '76px' : '80px'"
      >
        <el-form-item
          label="用户ID"
          prop="user_id"
        >
          <el-input-number
            v-model="grantForm.user_id"
            :min="1"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item
          label="试用天数"
          prop="duration"
        >
          <el-input-number
            v-model="grantForm.duration"
            :min="1"
            :max="365"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="grantDialogVisible = false">
          取消
        </el-button>
        <el-button
          type="primary"
          :loading="granting"
          @click="submitGrant"
        >
          授予
        </el-button>
      </template>
    </el-dialog>

    <el-dialog
      :append-to-body="isMobile"
      v-model="configDialogVisible"
      title="编辑试用配置"
      :width="isMobile ? 'calc(100vw - 24px)' : '460px'"
    >
      <el-form :model="configForm" :label-width="isMobile ? '96px' : '118px'">
        <el-form-item label="启用试用功能">
          <el-switch v-model="configForm.enabled" />
        </el-form-item>
        <el-form-item label="自动激活试用">
          <el-switch v-model="configForm.auto_activate" />
        </el-form-item>
        <el-form-item label="需要邮箱验证">
          <el-switch v-model="configForm.require_email_verify" />
        </el-form-item>
        <el-form-item label="试用时长(天)">
          <el-input-number v-model="configForm.duration" :min="1" :max="365" />
        </el-form-item>
        <el-form-item label="流量限制(GB)">
          <el-input-number v-model="configForm.traffic_gb" :min="0" :max="10240" />
          <span class="form-unit">0 表示不限流量</span>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="configDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="savingConfig" @click="saveConfig">保存</el-button>
      </template>
    </el-dialog>
    </div>
</div>
</template>

<script setup>
import AdminStickyChrome from '@/components/AdminStickyChrome.vue'
import { ref, reactive, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Timer, Refresh } from '@element-plus/icons-vue'
import api from '@/api'
import { useViewport } from '@/composables/useViewport'
import { extractErrorMessage } from '@/utils/entitlement'

const { isMobile } = useViewport()

const stats = reactive({ total_trials: 0, active_trials: 0, expired_trials: 0, converted_trials: 0, conversion_rate: 0 })
const trialConfig = reactive({ enabled: false, duration: 7, traffic_limit: 0, require_email_verify: false, auto_activate: true })
const searchUserId = ref('')
const searchResult = ref(undefined)
const searching = ref(false)
const expiring = ref(false)
const grantDialogVisible = ref(false)
const granting = ref(false)
const configDialogVisible = ref(false)
const savingConfig = ref(false)
const configForm = reactive({ enabled: true, duration: 7, traffic_gb: 100, require_email_verify: false, auto_activate: true })
const grantFormRef = ref(null)
const grantForm = reactive({ user_id: null, duration: 7 })
const grantRules = {
  user_id: [{ required: true, message: '请输入用户ID', trigger: 'blur' }],
  duration: [{ required: true, message: '请输入试用天数', trigger: 'blur' }]
}

const formatTraffic = (bytes) => {
  if (!bytes || bytes === 0) return '无限制'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  let i = 0
  let size = bytes
  while (size >= 1024 && i < units.length - 1) {
    size /= 1024
    i += 1
  }
  return `${size.toFixed(0)} ${units[i]}`
}

const formatTime = (time) => time ? new Date(time).toLocaleString('zh-CN') : '-'
const getStatusType = (status) => ({ active: 'success', expired: 'warning', converted: 'primary' }[status] || 'info')
const getStatusLabel = (status) => ({ active: '活跃', expired: '已过期', converted: '已转化' }[status] || status)
const getStatusPillClass = (status) => {
  const type = getStatusType(status)
  if (type === 'success') return 'is-success'
  if (type === 'warning') return 'is-warning'
  if (type === 'primary') return 'is-primary'
  return 'is-muted'
}

const fetchStats = async () => {
  try {
    const response = await api.get('/admin/trials/stats')
    if (response?.stats) Object.assign(stats, response.stats)
  } catch (error) {
    console.error('Failed to fetch trial stats:', error)
    ElMessage.error(extractErrorMessage(error) || '加载试用统计失败')
  }
}

const fetchConfig = async () => {
  try {
    const response = await api.get('/trial')
    if (response?.trial_config) Object.assign(trialConfig, response.trial_config)
  } catch (error) {
    console.error('Failed to fetch trial config:', error)
    ElMessage.error(extractErrorMessage(error) || '加载试用配置失败')
  }
}

const refreshAll = async () => {
  await Promise.all([fetchStats(), fetchConfig()])
}

const searchUserTrial = async () => {
  if (searching.value) return
  const id = searchUserId.value.trim()
  if (!/^[1-9]\d*$/.test(id)) {
    ElMessage.warning('请输入有效的用户ID')
    return
  }
  searching.value = true
  try {
    const response = await api.get(`/admin/trials/user/${id}`)
    searchResult.value = response?.trial || null
  } catch (error) {
    if (error.status === 404) searchResult.value = null
    else ElMessage.error(extractErrorMessage(error) || '查询失败')
  } finally {
    searching.value = false
  }
}

const expireTrials = async () => {
  try {
    await ElMessageBox.confirm('确定要执行试用过期检查吗？', '确认', { type: 'warning' })
    expiring.value = true
    const response = await api.post('/admin/trials/expire')
    ElMessage.success(`已过期 ${response?.expired_count || 0} 个试用`)
    fetchStats()
  } catch (error) {
    if (error !== 'cancel') ElMessage.error(extractErrorMessage(error) || '操作失败')
  } finally {
    expiring.value = false
  }
}

const showGrantDialog = () => {
  grantForm.user_id = null
  grantForm.duration = trialConfig.duration || 7
  grantDialogVisible.value = true
}

const openConfigDialog = () => {
  Object.assign(configForm, {
    enabled: Boolean(trialConfig.enabled),
    auto_activate: Boolean(trialConfig.auto_activate),
    require_email_verify: Boolean(trialConfig.require_email_verify),
    duration: Number(trialConfig.duration || 7),
    traffic_gb: Math.round(Number(trialConfig.traffic_limit || 0) / (1024 * 1024 * 1024))
  })
  configDialogVisible.value = true
}

const saveConfig = async () => {
  savingConfig.value = true
  try {
    const response = await api.put('/admin/trials/config', {
      enabled: configForm.enabled,
      auto_activate: configForm.auto_activate,
      require_email_verify: configForm.require_email_verify,
      duration: configForm.duration,
      traffic_limit: Math.max(0, Math.round(Number(configForm.traffic_gb || 0))) * 1024 * 1024 * 1024
    })
    if (response?.trial_config) Object.assign(trialConfig, response.trial_config)
    ElMessage.success('试用配置已保存')
    configDialogVisible.value = false
  } catch (error) {
    ElMessage.error(extractErrorMessage(error) || '保存试用配置失败')
  } finally {
    savingConfig.value = false
  }
}

const submitGrant = async () => {
  const valid = await grantFormRef.value.validate().catch(() => false)
  if (!valid) return
  granting.value = true
  try {
    await api.post('/admin/trials/grant', { user_id: grantForm.user_id, duration: grantForm.duration })
    ElMessage.success('试用已授予')
    grantDialogVisible.value = false
    fetchStats()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error) || '授予失败')
  } finally {
    granting.value = false
  }
}

onMounted(() => {
  fetchStats()
  fetchConfig()
})
</script>

<style scoped>
.admin-trials-page {
  padding: 20px;
}

.overview-strip {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 16px;
  margin-bottom: 20px;
}

.overview-card {
  padding: 16px;
  background: #f8fafc;
  border-radius: 12px;
  text-align: center;
}

.overview-label {
  display: block;
  font-size: 13px;
  color: #64748b;
  margin-bottom: 8px;
}

.overview-value {
  display: block;
  font-size: 24px;
  font-weight: 600;
  color: #0f172a;
}

.overview-value.is-success {
  color: #10b981;
}

.overview-value.is-warning {
  color: #f59e0b;
}

.overview-value.is-primary {
  color: #3b82f6;
}

.trial-search-form {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
}

.trial-search-form :deep(.el-form-item) {
  margin-bottom: 0;
}

.form-unit {
  margin-left: 8px;
  font-size: 12px;
  color: #64748b;
}

@media (max-width: 1280px) {
  .overview-strip {
    grid-template-columns: repeat(3, minmax(0, 1fr));
  }
}

@media (max-width: 768px) {
  .admin-trials-page {
    padding: 12px;
  }

  .trial-search-form {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto;
    align-items: end;
    gap: 8px;
  }

  .trial-search-form .el-button {
    min-width: 72px;
  }

  .overview-strip {
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
  }
}

@media (max-width: 480px) {
  .overview-strip {
    grid-template-columns: 1fr;
  }
}

</style>
