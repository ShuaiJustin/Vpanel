<template>
  <div class="plan-upgrade-page">
    <!-- 页面标题 -->
    <div class="page-header">
      <h1 class="page-title">
        套餐升降级
      </h1>
      <p class="page-subtitle">
        调整您的套餐以满足不同需求
      </p>
    </div>

    <!-- 加载状态 -->
    <div
      v-if="loading"
      class="loading-container"
    >
      <el-skeleton
        :rows="5"
        animated
      />
    </div>

    <template v-else>
      <el-alert
        v-if="loadError"
        type="error"
        :closable="false"
        :title="loadError"
      >
        <el-button @click="fetchData">
          重新加载
        </el-button>
      </el-alert>

      <!-- 当前套餐信息 -->
      <el-card
        v-if="hasCurrentPlan"
        class="current-plan-card"
      >
        <template #header>
          <div class="card-header">
            <span>当前套餐</span>
            <el-tag type="success">
              使用中
            </el-tag>
          </div>
        </template>
        <div class="current-plan-info">
          <div class="plan-name">
            {{ displayPlanName(currentPlan.name) }}
          </div>
          <div class="plan-details">
            <span>价格: ¥{{ formatPrice(currentPlan.price) }} / {{ formatPlanType(currentPlan.plan_type) }} · {{ currentPlan.duration }}天</span>
            <span>{{ isMonthlyPlan(currentPlan) ? '每月流量' : '流量' }}: {{ formatTraffic(currentPlan.traffic_limit) }}</span>
            <span v-if="expiresAt">到期时间: {{ formatDate(expiresAt) }}</span>
            <span v-if="remainingDays > 0">剩余: {{ remainingDays }} 天</span>
          </div>
        </div>
      </el-card>

      <el-card
        v-else-if="!loadError"
        class="empty-state-card"
        shadow="never"
      >
        <el-empty description="当前还没有可升降级的有效套餐">
          <template #description>
            <p class="empty-state-desc">
              请先购买一个套餐；购买成功后，再回到这里处理升级或降级。
            </p>
          </template>
          <el-button
            type="primary"
            @click="goToPlans"
          >
            去选择套餐
          </el-button>
        </el-empty>
      </el-card>

      <!-- 待执行的降级提示 -->
      <el-alert
        v-if="pendingError"
        :title="pendingError"
        type="error"
        :closable="false"
      />
      <el-alert
        v-if="hasCurrentPlan && pendingDowngrade"
        type="warning"
        :closable="false"
        class="pending-alert"
      >
        <template #title>
          <div class="pending-info">
            <span>您有一个待执行的降级计划</span>
            <el-button
              type="text"
              size="small"
              @click="cancelDowngrade"
            >
              取消降级
            </el-button>
          </div>
        </template>
        <template #default>
          将于 {{ formatDate(pendingDowngrade.effective_at) }} 降级至 {{ displayPlanName(pendingDowngrade.new_plan?.name) }}
        </template>
      </el-alert>

      <!-- 可选套餐列表 -->
      <div
        v-if="hasCurrentPlan"
        class="plans-section"
      >
        <h2 class="section-title">
          选择新套餐
        </h2>
        <p class="empty-state-desc">
          同周期升级保留已用流量，剩余不足一天按一天计费，差价最低 0.01 元。更换周期请购买新套餐，付款后重新计时；预约降级后仍需付款续费。
        </p>
        <div class="plans-grid">
          <div
            v-for="plan in availablePlans"
            :key="plan.id"
            class="plan-card"
            :class="{
              'plan-card--selected': selectedPlan?.id === plan.id,
              'plan-card--upgrade': canProratePlan(plan) && plan.price > (currentPlan?.price || 0),
              'plan-card--downgrade': canProratePlan(plan) && plan.price < (currentPlan?.price || 0),
              'plan-card--current': plan.id === currentPlan?.id
            }"
            @click="selectPlan(plan)"
          >
            <!-- 标签 -->
            <div
              v-if="plan.id !== currentPlan?.id"
              class="plan-badge"
            >
              <el-tag
                v-if="!canProratePlan(plan)"
                type="info"
                size="small"
              >
                更换周期，重新购买
              </el-tag>
              <el-tag
                v-else-if="plan.price > (currentPlan?.price || 0)"
                type="success"
                size="small"
              >
                升级
              </el-tag>
              <el-tag
                v-else
                type="warning"
                size="small"
              >
                降级
              </el-tag>
            </div>
            <div
              v-else
              class="plan-badge"
            >
              <el-tag
                type="info"
                size="small"
              >
                当前
              </el-tag>
            </div>

            <div class="plan-header">
              <h3 class="plan-name">
                {{ displayPlanName(plan.name) }}
              </h3>
            </div>

            <div class="plan-price">
              <span class="price-currency">¥</span>
              <span class="price-amount">{{ formatPrice(plan.price) }}</span>
              <span class="price-period">/ {{ formatPlanType(plan.plan_type) }} · {{ plan.duration }}天</span>
            </div>

            <ul class="plan-features">
              <li>
                <el-icon><Check /></el-icon>
                {{ isMonthlyPlan(plan) ? '每月流量' : '流量' }} {{ formatTraffic(plan.traffic_limit) }}
              </li>
            </ul>
          </div>
        </div>
      </div>

      <!-- 价格计算结果 -->
      <el-card
        v-if="hasCurrentPlan && changeResult"
        class="result-card"
      >
        <template #header>
          <div class="card-header">
            <span>{{ changeResult.is_upgrade ? '升级' : '降级' }}详情</span>
          </div>
        </template>
        <div class="result-content">
          <div class="result-row">
            <span>当前套餐</span>
            <span>{{ displayPlanName(changeResult.current_plan?.name) }}</span>
          </div>
          <div class="result-row">
            <span>新套餐</span>
            <span>{{ displayPlanName(changeResult.new_plan?.name) }}</span>
          </div>
          <div class="result-row">
            <span>剩余天数</span>
            <span>{{ changeResult.remaining_days }} 天</span>
          </div>
          <div
            v-if="changeResult.is_upgrade"
            class="result-row highlight"
          >
            <span>需补差价</span>
            <span class="price">¥{{ formatPrice(changeResult.price_difference) }}</span>
          </div>
          <div
            v-else
            class="result-row"
          >
            <span>生效时间</span>
            <span>下个计费周期</span>
          </div>
        </div>

        <div class="result-actions">
          <el-button
            v-if="changeResult.is_upgrade"
            type="primary"
            size="large"
            :loading="submitting"
            @click="confirmUpgrade"
          >
            确认升级 (¥{{ formatPrice(changeResult.price_difference) }})
          </el-button>
          <el-button
            v-else
            type="warning"
            size="large"
            :loading="submitting"
            @click="confirmDowngrade"
          >
            确认降级
          </el-button>
          <el-button
            size="large"
            @click="cancelSelection"
          >
            取消
          </el-button>
        </div>
      </el-card>
    </template>
  </div>
</template>

<script setup>
import { displayPlanName } from '@/utils/planDisplay'
import { ref, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Check } from '@element-plus/icons-vue'
import { planChangeApi, plansApi } from '@/api'
import { useUserPortalStore } from '@/stores/userPortal'
import { extractErrorMessage, getErrorCode } from '@/utils/entitlement'
import { formatTrafficLimit } from '@/utils/traffic'

const router = useRouter()
const userStore = useUserPortalStore()

// 状态
const loading = ref(true)
const submitting = ref(false)
const plans = ref([])
const currentPlan = ref(null)
const selectedPlan = ref(null)
const changeResult = ref(null)
const pendingDowngrade = ref(null)
const expiresAt = ref(null)
const loadError = ref('')
const pendingError = ref('')

// 计算属性
const remainingDays = computed(() => {
  if (!expiresAt.value) return 0
  const now = new Date()
  const expires = new Date(expiresAt.value)
  const diff = expires - now
  return Math.max(0, Math.ceil(diff / (1000 * 60 * 60 * 24)))
})

const availablePlans = computed(() => {
  return plans.value.filter(p => p.is_active)
})
const hasCurrentPlan = computed(() => Boolean(currentPlan.value?.id))

// 方法
const formatPrice = (price) => {
  if (!price) return '0.00'
  return (price / 100).toFixed(2)
}

const formatPlanType = (value) => ({
  monthly: '月度',
  quarterly: '季度',
  yearly: '年度',
  traffic: '按流量',
  custom: '自定义'
}[value] || '周期')

const formatTraffic = (bytes) => formatTrafficLimit(bytes, 0)

const isMonthlyPlan = (plan) => ['monthly', 'quarterly', 'yearly'].includes(plan?.plan_type) || plan?.reset_cycle === 'monthly'

const formatDate = (dateStr) => {
  if (!dateStr) return ''
  const date = new Date(dateStr)
  return date.toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit'
  })
}

const goToPlans = () => {
  router.push({ name: 'user-plans' }).catch(error => {
    console.error('跳转到套餐页面失败:', error)
  })
}

const ensureCurrentPlan = () => {
  if (hasCurrentPlan.value) {
    return true
  }

  ElMessage.info('当前没有可升降级的有效套餐，请先购买套餐')
  goToPlans()
  return false
}

const canProratePlan = (plan) => Number(plan.duration) === Number(currentPlan.value?.duration) &&
  (plan.plan_type || 'monthly') === (currentPlan.value?.plan_type || 'monthly')

const selectPlan = async (plan) => {
  if (!ensureCurrentPlan()) {
    return
  }

  if (plan.id === currentPlan.value?.id) {
    ElMessage.info('这是您当前的套餐')
    return
  }

  if (!canProratePlan(plan)) {
    router.push({ name: 'user-payment', query: { plan_id: plan.id } })
    return
  }

  selectedPlan.value = plan
  changeResult.value = null

  try {
    const response = await planChangeApi.calculate({
      current_plan_id: currentPlan.value.id,
      new_plan_id: plan.id
    })
    if (selectedPlan.value?.id === plan.id) {
      changeResult.value = response?.data || response
    }
  } catch (error) {
    if (selectedPlan.value?.id === plan.id) {
      ElMessage.error(extractErrorMessage(error) || '计算价格失败')
      selectedPlan.value = null
    }
  }
}

const cancelSelection = () => {
  selectedPlan.value = null
  changeResult.value = null
}

const confirmUpgrade = async () => {
  if (!ensureCurrentPlan()) {
    return
  }

  try {
    await ElMessageBox.confirm(
      `确定要升级到 ${displayPlanName(selectedPlan.value.name)} 吗？将从余额扣除 ¥${formatPrice(changeResult.value.price_difference)}`,
      '确认升级',
      { type: 'warning' }
    )

    submitting.value = true
    await planChangeApi.upgrade({
      current_plan_id: currentPlan.value.id,
      new_plan_id: selectedPlan.value.id
    })

    await Promise.resolve(userStore.fetchProfile?.()).catch(() => {})
    ElMessage.success('升级成功')
    router.push({ name: 'UserSubscription' })
  } catch (error) {
    if (error !== 'cancel') {
      const code = getErrorCode(error)
      const message = extractErrorMessage(error) || '升级失败'
      if (code === 'INSUFFICIENT_BALANCE' || message.includes('余额不足')) {
        try {
          await ElMessageBox.confirm(
            '账户余额不足以支付升级差价，是否前往余额页面充值？',
            '余额不足',
            { type: 'warning', confirmButtonText: '去充值', cancelButtonText: '取消' }
          )
          const shortfall = Math.max(100, Number(changeResult.value?.price_difference || 0))
          router.push({
            name: 'user-balance',
            query: { action: 'recharge', amount: String(shortfall), redirect: '/user/plan-upgrade' }
          })
          return
        } catch {
          return
        }
      }
      ElMessage.error(message)
    }
  } finally {
    submitting.value = false
  }
}

const confirmDowngrade = async () => {
  if (!ensureCurrentPlan()) {
    return
  }

  try {
    await ElMessageBox.confirm(
      `确定要降级到 ${displayPlanName(selectedPlan.value.name)} 吗？降级将在当前套餐到期后生效，仍需付款续费才能继续使用`,
      '确认降级',
      { type: 'warning' }
    )

    submitting.value = true
    await planChangeApi.downgrade({
      current_plan_id: currentPlan.value.id,
      new_plan_id: selectedPlan.value.id
    })

    ElMessage.success('降级已预约，到期后仍需付款续费')
    await fetchPendingDowngrade()
    cancelSelection()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error(extractErrorMessage(error) || '降级预约失败')
    }
  } finally {
    submitting.value = false
  }
}

const cancelDowngrade = async () => {
  try {
    await ElMessageBox.confirm('确定要取消降级计划吗？', '取消降级', { type: 'warning' })
    await planChangeApi.cancelDowngrade()
    ElMessage.success('降级计划已取消')
    pendingDowngrade.value = null
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error(extractErrorMessage(error) || '取消失败')
    }
  }
}

const fetchPendingDowngrade = async () => {
  pendingError.value = ''
  try {
    const response = await planChangeApi.getPendingDowngrade()
    pendingDowngrade.value = response && Object.hasOwn(response, 'data') ? response.data : response || null
  } catch (error) {
    pendingDowngrade.value = null
    pendingError.value = extractErrorMessage(error) || '暂时无法确认预约降级状态，请稍后重新加载'
  }
}

const fetchData = async () => {
  loading.value = true
  currentPlan.value = null
  selectedPlan.value = null
  changeResult.value = null
  pendingDowngrade.value = null
  loadError.value = ''
  pendingError.value = ''

  try {
    const [plansResponse, currentResponse] = await Promise.all([
      plansApi.list(),
      planChangeApi.getCurrentPlan().catch(error => {
        if (getErrorCode(error) === 'NO_ACTIVE_SUBSCRIPTION') return { data: null }
        throw error
      })
    ])
    plans.value = Array.isArray(plansResponse.plans) ? plansResponse.plans : []
    currentPlan.value = currentResponse && Object.hasOwn(currentResponse, 'data') ? currentResponse.data : currentResponse

    let userInfo = userStore.user
    if (!userInfo) {
      try {
        userInfo = await userStore.fetchProfile({ silent: true })
      } catch (profileError) {
        console.warn('加载用户资料失败:', profileError)
      }
    }

    expiresAt.value = userInfo?.expires_at || null

    await fetchPendingDowngrade()
  } catch (error) {
    loadError.value = extractErrorMessage(error) || '加载数据失败，请重试'
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  fetchData()
})
</script>


<style scoped>
.plan-upgrade-page {
  padding: 20px;
  max-width: 1200px;
  margin: 0 auto;
}

.page-header {
  text-align: center;
  margin-bottom: 32px;
}

.page-title {
  font-size: 28px;
  font-weight: 600;
  color: var(--color-text-primary);
  margin: 0 0 8px 0;
}

.page-subtitle {
  font-size: 16px;
  color: #909399;
  margin: 0;
}

.loading-container {
  padding: 40px;
}

.current-plan-card {
  margin-bottom: 24px;
}

.empty-state-card {
  margin-bottom: 24px;
}

.empty-state-desc {
  margin: 0;
  color: #909399;
  line-height: 1.6;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.current-plan-info {
  text-align: center;
}

.current-plan-info .plan-name {
  font-size: 24px;
  font-weight: 600;
  color: var(--color-text-primary);
  margin-bottom: 12px;
}

.current-plan-info .plan-details {
  display: flex;
  justify-content: center;
  gap: 24px;
  flex-wrap: wrap;
  color: #606266;
  font-size: 14px;
}

.pending-alert {
  margin-bottom: 24px;
}

.pending-info {
  display: flex;
  justify-content: space-between;
  align-items: center;
  width: 100%;
}

.section-title {
  font-size: 18px;
  font-weight: 600;
  color: var(--color-text-primary);
  margin: 0 0 16px 0;
}

.plans-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(220px, 1fr));
  gap: 16px;
  margin-bottom: 24px;
}

.plan-card {
  position: relative;
  background: var(--color-bg-card);
  border: 2px solid var(--color-border);
  border-radius: 12px;
  padding: 24px 16px;
  text-align: center;
  cursor: pointer;
  transition: all 0.3s;
}

.plan-card:hover {
  border-color: #409eff;
  box-shadow: 0 4px 12px rgba(64, 158, 255, 0.15);
}

.plan-card--selected {
  border-color: #409eff;
  background: rgba(64, 158, 255, 0.12);
}

.plan-card--current {
  opacity: 0.6;
  cursor: not-allowed;
}

.plan-card--upgrade:not(.plan-card--current):hover {
  border-color: #67c23a;
}

.plan-card--downgrade:not(.plan-card--current):hover {
  border-color: #e6a23c;
}

.plan-badge {
  position: absolute;
  top: 8px;
  right: 8px;
}

.plan-card .plan-header {
  margin-bottom: 16px;
}

.plan-card .plan-name {
  font-size: 16px;
  font-weight: 600;
  color: var(--color-text-primary);
  margin: 0;
}

.plan-card .plan-price {
  margin-bottom: 16px;
}

.plan-card .price-currency {
  font-size: 14px;
  font-weight: 500;
  color: var(--color-text-primary);
}

.plan-card .price-amount {
  font-size: 28px;
  font-weight: 700;
  color: var(--color-text-primary);
}

.plan-card .price-period {
  font-size: 12px;
  color: #909399;
}

.plan-card .plan-features {
  list-style: none;
  padding: 0;
  margin: 0;
  text-align: left;
}

.plan-card .plan-features li {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  color: #606266;
  padding: 4px 0;
}

.plan-card .plan-features .el-icon {
  color: #67c23a;
}

.result-card {
  margin-top: 24px;
}

.result-content {
  margin-bottom: 24px;
}

.result-row {
  display: flex;
  justify-content: space-between;
  padding: 12px 0;
  border-bottom: 1px solid var(--color-border);
  font-size: 14px;
  color: #606266;
}

.result-row:last-child {
  border-bottom: none;
}

.result-row.highlight {
  font-weight: 600;
  color: var(--color-text-primary);
}

.result-row .price {
  color: #f56c6c;
  font-size: 18px;
}

.result-actions {
  display: flex;
  gap: 12px;
  justify-content: center;
}

@media (max-width: 768px) {
  .plans-grid {
    grid-template-columns: 1fr;
  }

  .current-plan-info .plan-details {
    flex-direction: column;
    gap: 8px;
  }

  .result-actions {
    flex-direction: column;
  }
}
</style>
