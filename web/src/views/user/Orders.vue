<template>
  <div class="orders-page">
    <!-- 页面标题 -->
    <div class="page-header">
      <h1 class="page-title">
        我的订单
      </h1>
      <p class="page-subtitle">
        查看和管理您的订单
      </p>
      <router-link class="receipt-link" :to="{ name: 'user-invoices' }">交易凭证</router-link>
    </div>

    <el-alert
      v-if="hasPaymentReturn"
      :type="paymentNotice.type"
      show-icon
      :closable="true"
      class="payment-result-alert"
      :title="paymentNotice.title"
      @close="dismissPaymentNotice"
    >
      <template #default>
        <div class="payment-result-body">
          <span v-if="paymentOrderNo">订单号：{{ paymentOrderNo }}</span>
          <div class="payment-result-actions">
            <el-button v-if="paymentOrder" link type="primary" @click="viewDetail(paymentOrder)">
              查看订单详情
            </el-button>
            <el-button v-if="paymentNotice.type === 'success'" link type="primary" @click="goToSubscription">
              前往订阅管理
            </el-button>
            <el-button
              v-if="paymentOrderNo && paymentNotice.type !== 'success'"
              link
              type="primary"
              :loading="checkingPayment"
              @click="checkPaymentResult"
            >
              重新查询
            </el-button>
          </div>
        </div>
      </template>
    </el-alert>

    <!-- 订单列表 -->
    <el-card
      shadow="never"
      class="orders-card"
    >
      <!-- 筛选 -->
      <div class="orders-filter">
        <el-radio-group
          v-model="statusFilter"
          @change="handleFilterChange"
        >
          <el-radio-button value="">
            全部
          </el-radio-button>
          <el-radio-button value="pending">
            待支付
          </el-radio-button>
          <el-radio-button value="expired">
            已过期
          </el-radio-button>
          <el-radio-button value="paid">
            已支付
          </el-radio-button>
          <el-radio-button value="completed">
            已完成
          </el-radio-button>
          <el-radio-button value="cancelled">
            已取消
          </el-radio-button>
          <el-radio-button value="refunded">
            已退款
          </el-radio-button>
        </el-radio-group>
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

      <div
        v-else-if="orders.length && isMobile" class="order-cards"
      >
        <article v-for="row in orders" :key="row.id">
          <strong>{{ row.order_no }}</strong>
          <div>{{ displayPlanName(row.plan_name) || `套餐 #${row.plan_id}` }}</div>
          <div>¥{{ formatPrice(row.pay_amount) }} · {{ getStatusInfo(row.status, row.payment_expired).label }}</div>
          <div v-if="row.discount_amount">优惠 ¥{{ formatPrice(row.discount_amount) }}</div>
          <div>创建于 {{ row.created_at }}</div>
          <div class="row-actions">
            <el-button v-if="row.status === 'pending' && !row.payment_expired" type="primary" @click="goToPay(row)">去支付</el-button>
            <el-button v-if="row.status === 'pending' && !row.payment_expired && (!row.coupon_id || !row.payment_method)" @click="handleCancel(row)">取消</el-button>
            <el-button @click="viewDetail(row)">详情</el-button>
          </div>
        </article>
      </div>
      <div
        v-else-if="orders.length"
        class="table-wrap"
      >
        <el-table
          :data="orders"
          style="width: 100%"
        >
          <el-table-column
            prop="order_no"
            label="订单号"
            width="180"
          />
          <el-table-column
            label="套餐"
            min-width="160"
          >
            <template #default="{ row }">
              {{ displayPlanName(row.plan_name) || `套餐 #${row.plan_id}` }}
            </template>
          </el-table-column>
          <el-table-column
            label="金额"
            width="120"
          >
            <template #default="{ row }">
              <span class="price">¥{{ formatPrice(row.pay_amount) }}</span>
              <span
                v-if="row.discount_amount > 0"
                class="discount"
              >
                -¥{{ formatPrice(row.discount_amount) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column
            label="状态"
            width="100"
          >
            <template #default="{ row }">
              <el-tag
                :type="getStatusInfo(row.status, row.payment_expired).type"
                size="small"
              >
                {{ getStatusInfo(row.status, row.payment_expired).label }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column
            prop="created_at"
            label="创建时间"
            width="180"
          />
          <el-table-column
            label="操作"
            min-width="160"
          >
            <template #default="{ row }">
              <div class="row-actions">
                <el-button
                  v-if="row.status === 'pending' && !row.payment_expired"
                  type="primary"
                  link
                  @click="goToPay(row)"
                >
                  去支付
                </el-button>
                <el-button
                  v-if="row.status === 'pending' && !row.payment_expired && (!row.coupon_id || !row.payment_method)"
                  type="danger"
                  link
                  @click="handleCancel(row)"
                >
                  取消
                </el-button>
                <el-button
                  type="primary"
                  link
                  @click="viewDetail(row)"
                >
                  详情
                </el-button>
              </div>
            </template>
          </el-table-column>
        </el-table>
      </div>

      <!-- 空状态 -->
      <el-empty
        v-if="!loading && orders.length === 0"
        description="暂无订单"
      >
        <template #description>
          <p class="empty-description">{{ statusFilter ? '该状态下暂无订单，请切换筛选条件。' : '您还没有订单，先去挑一个适合自己的套餐吧。' }}</p>
        </template>
        <el-button
          type="primary"
          v-if="!statusFilter"
          @click="goToPlans"
        >
          去购买套餐
        </el-button>
      </el-empty>

      <!-- 分页 -->
      <div
        v-if="pagination.total > 0"
        class="pagination-container"
      >
        <el-pagination
          v-model:current-page="pagination.page"
          v-model:page-size="pagination.pageSize"
          :total="pagination.total"
          :page-sizes="[10, 20, 50]"
          layout="total, sizes, prev, pager, next"
          @size-change="handleSizeChange"
          @current-change="handlePageChange"
        />
      </div>
    </el-card>

    <!-- 订单详情对话框 -->
    <el-dialog
      v-model="showDetailDialog"
      title="订单详情"
      :width="detailDialogWidth"
    >
      <el-descriptions
        v-if="currentOrder"
        :column="detailColumns"
        border
      >
        <el-descriptions-item label="订单号">
          {{ currentOrder.order_no }}
        </el-descriptions-item>
        <el-descriptions-item label="套餐">
          {{ displayPlanName(currentOrder.plan_name) || `套餐 #${currentOrder.plan_id}` }}
        </el-descriptions-item>
        <el-descriptions-item label="原价">
          ¥{{ formatPrice(currentOrder.original_amount) }}
        </el-descriptions-item>
        <el-descriptions-item
          v-if="currentOrder.discount_amount > 0"
          label="优惠"
        >
          -¥{{ formatPrice(currentOrder.discount_amount) }}
        </el-descriptions-item>
        <el-descriptions-item
          v-if="currentOrder.balance_used > 0"
          label="余额抵扣"
        >
          -¥{{ formatPrice(currentOrder.balance_used) }}
        </el-descriptions-item>
        <el-descriptions-item label="实付金额">
          <span class="price-highlight">¥{{ formatPrice(currentOrder.pay_amount) }}</span>
        </el-descriptions-item>
        <el-descriptions-item label="状态">
          <el-tag
            :type="getStatusInfo(currentOrder.status, currentOrder.payment_expired).type"
            size="small"
          >
            {{ getStatusInfo(currentOrder.status, currentOrder.payment_expired).label }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="支付方式">
          {{ currentOrder.payment_method ? getMethodLabel(currentOrder.payment_method) : currentOrder.balance_used > 0 && !currentOrder.pay_amount ? '余额支付' : '未记录' }}
        </el-descriptions-item>
        <el-descriptions-item label="创建时间">
          {{ currentOrder.created_at }}
        </el-descriptions-item>
        <el-descriptions-item
          v-if="currentOrder.paid_at"
          label="支付时间"
        >
          {{ currentOrder.paid_at }}
        </el-descriptions-item>
        <el-descriptions-item label="订单支付截止时间">
          {{ currentOrder.expired_at || '-' }}
        </el-descriptions-item>
      </el-descriptions>
    </el-dialog>

    <!-- 取消确认对话框 -->
    <el-dialog
      v-model="showCancelDialog"
      title="取消订单"
      width="400px"
    >
      <p>确定要取消此订单吗？取消后无法恢复。</p>
      <template #footer>
        <el-button @click="showCancelDialog = false">
          取消
        </el-button>
        <el-button
          type="danger"
          :loading="cancelling"
          @click="confirmCancel"
        >
          确认取消
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup>
import { displayPlanName } from '@/utils/planDisplay'
import { ref, computed, onMounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { useOrderStore } from '@/stores/order'
import { ordersApi } from '@/api/index'
import { useViewport } from '@/composables/useViewport'
import { extractErrorMessage } from '@/utils/entitlement'

const route = useRoute()
const router = useRouter()
const orderStore = useOrderStore()
const { isMobile } = useViewport()

// 状态
const statusFilter = ref('')
const showDetailDialog = ref(false)
const showCancelDialog = ref(false)
const cancelling = ref(false)
const orderToCancel = ref(null)
const paymentOrder = ref(null)
const checkingPayment = ref(false)

// 计算属性
const loading = computed(() => orderStore.loading)
const orders = computed(() => orderStore.orders)
const currentOrder = computed(() => orderStore.currentOrder)
const pagination = computed(() => orderStore.pagination)
const detailColumns = computed(() => (isMobile.value ? 1 : 2))
const detailDialogWidth = computed(() => (isMobile.value ? '94%' : '620px'))
const paymentOrderNo = computed(() => {
  const orderNo = route.query.payment === 'success' ? route.query.order_no : route.query.out_trade_no
  return typeof orderNo === 'string' ? orderNo.trim() : ''
})
const hasPaymentReturn = computed(() => route.query.payment === 'success' || Boolean(paymentOrderNo.value))

const paymentNotice = computed(() => {
  if (!paymentOrderNo.value) return { type: 'warning', title: '缺少订单号，请在订单列表查看状态。' }
  if (checkingPayment.value) return { type: 'info', title: '正在查询支付结果。' }
  if (!paymentOrder.value) return { type: 'warning', title: '暂时无法确认支付结果，请重新查询。' }

  const { status, payment_expired: expired } = paymentOrder.value
  if (status === 'completed') return { type: 'success', title: '支付成功，订单已完成。' }
  if (status === 'paid') return { type: 'success', title: '支付已确认。' }
  if (status === 'pending' && !expired) return { type: 'info', title: '正在等待支付确认，请稍后重新查询。' }

  return { type: 'warning', title: `当前订单状态：${getStatusInfo(status, expired).label}。` }
})

const methodLabels = {
  alipay: '支付宝',
  wechat: '微信支付',
  paypal: 'PayPal',
  crypto: '加密货币',
  balance: '余额支付',
  free: '免费开通'
}

// 方法
const formatPrice = (price) => (price / 100).toFixed(2)
const getStatusInfo = (status, expired) => orderStore.getStatusInfo(status, expired)
const getMethodLabel = (method) => methodLabels[method] || method || '-'

const fetchOrders = async () => {
  const params = statusFilter.value ? { status: statusFilter.value } : {}
  try {
    await orderStore.fetchOrders(params)
  } catch (error) {
    ElMessage.error(extractErrorMessage(error) || '加载订单列表失败')
  }
}

let paymentCheck = 0
const checkPaymentResult = async () => {
  const request = ++paymentCheck
  const orderNo = paymentOrderNo.value
  paymentOrder.value = null
  checkingPayment.value = Boolean(orderNo)
  if (!orderNo) return

  try {
    const { order } = await ordersApi.getByOrderNo(orderNo, { silent: true })
    if (request === paymentCheck) {
      paymentOrder.value = order?.order_no === orderNo ? order : null
      const listedOrder = orders.value.find(item => item.order_no === orderNo)
      if (listedOrder && paymentOrder.value && listedOrder.status !== order.status) fetchOrders()
    }
  } catch {
    // The notice offers a retry when the order lookup fails.
  } finally {
    if (request === paymentCheck) checkingPayment.value = false
  }
}

const dismissPaymentNotice = () => {
  const query = { ...route.query }
  delete query.payment
  delete query.order_no
  delete query.out_trade_no
  router.replace({ query })
}

const handleFilterChange = () => {
  orderStore.setPage(1)
  fetchOrders()
}

const handlePageChange = (page) => {
  orderStore.setPage(page)
  fetchOrders()
}

const handleSizeChange = (size) => {
  orderStore.setPageSize(size)
  fetchOrders()
}

const goToPay = (order) => {
  router.push({ name: 'user-payment', query: { order_id: order.id } })
}

const goToPlans = () => {
  router.push({ name: 'user-plans' }).catch(error => {
    console.error('跳转到套餐页面失败:', error)
  })
}

const goToSubscription = () => {
  router.push({ name: 'UserSubscription' }).catch(error => {
    console.error('跳转到订阅页面失败:', error)
  })
}

const viewDetail = async (order) => {
  try {
    await orderStore.fetchOrder(order.id)
    showDetailDialog.value = true
  } catch (error) {
    ElMessage.error(extractErrorMessage(error) || '加载订单详情失败')
  }
}

const handleCancel = (order) => {
  orderToCancel.value = order
  showCancelDialog.value = true
}

const confirmCancel = async () => {
  if (!orderToCancel.value) return
  
  cancelling.value = true
  try {
    await orderStore.cancelOrder(orderToCancel.value.id)
    ElMessage.success('订单已取消')
    showCancelDialog.value = false
    fetchOrders()
    if (orderToCancel.value.order_no === paymentOrderNo.value) checkPaymentResult()
  } catch (error) {
    ElMessage.error(extractErrorMessage(error) || '取消失败')
  } finally {
    cancelling.value = false
  }
}

watch(paymentOrderNo, checkPaymentResult, { immediate: true })
onMounted(fetchOrders)
</script>

<style scoped>
.orders-page {
  padding: 20px;
  max-width: 1200px;
  margin: 0 auto;
}

.page-header {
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

.payment-result-alert {
  margin-bottom: 16px;
}

.receipt-link {
  display: inline-block;
  margin-top: 8px;
  color: var(--el-color-primary);
}

.payment-result-body {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.payment-result-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 16px;
}

.orders-card {
  border-radius: 16px;
}

.orders-card :deep(.el-card__body) {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.orders-filter {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  padding: 16px;
  border-radius: 14px;
  background: var(--color-bg-page);
  border: 1px solid var(--color-border-light);
}

.orders-filter :deep(.el-radio-group) {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.table-wrap {
  overflow-x: auto;
}

.loading-container {
  padding: 20px;
}

.orders-card :deep(.el-empty) {
  padding: 32px 0 12px;
}

.empty-description {
  margin: 0;
  color: #909399;
}

.price {
  font-weight: 500;
  color: var(--color-text-primary);
}

.discount {
  display: block;
  font-size: 12px;
  color: #67c23a;
}

.price-highlight {
  font-size: 16px;
  font-weight: 600;
  color: #409eff;
}

.row-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 12px;
}

.pagination-container {
  margin-top: 20px;
  display: flex;
  justify-content: flex-end;
}

@media (max-width: 768px) {
  .orders-page {
    padding: 12px 12px 96px;
  }

  .orders-filter {
    padding: 14px;
  }

  .orders-filter :deep(.el-radio-group) {
    width: 100%;
    gap: 8px;
    flex-wrap: wrap;
  }

  .orders-filter :deep(.el-radio-button) {
    flex: 1 1 calc(50% - 8px);
    min-width: calc(50% - 8px);
  }

  .orders-filter :deep(.el-radio-button__inner) {
    width: 100%;
    text-align: center;
  }

  .pagination-container {
    justify-content: center;
  }
}

.order-cards article { display: grid; gap: 10px; padding: 16px 0; border-bottom: 1px solid var(--el-border-color); overflow-wrap: anywhere; }
.order-cards .row-actions { flex-wrap: wrap; }
.order-cards .el-button { min-height: 44px; margin: 0; }

</style>
