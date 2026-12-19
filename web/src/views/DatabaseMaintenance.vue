<template>
  <div class="database-maintenance">
    <section class="source">
      <div>
        <span>当前连接</span>
        <h3>{{ label }}</h3>
        <code>{{ runtime.path || runtime.dsnMasked || '连接信息已隐藏' }}</code>
      </div>
      <el-button
        v-if="runtime.driver === 'sqlite'"
        :loading="activity === 'backup'"
        :disabled="busy || !canWrite"
        @click="backupDb"
      >
        创建在线备份
      </el-button>
      <span v-else>请在数据库服务端备份</span>
    </section>
    <p
      v-if="backup"
      class="receipt"
      role="status"
    >
      {{ backup.verified ? '备份已通过完整性检查' : '已创建备份' }} ·
      {{ (backup.backup_bytes / 1024 / 1024).toFixed(2) }} MB
      <code>{{ backup.backup_path }}</code>
    </p>
    <h3>迁移到新库</h3>
    <p>请先备份并暂停业务写入。只复制业务表快照，不同步后续写入。切换后需重新登录。</p>
    <el-form
      :model="dbForm"
      label-position="top"
      :disabled="busy || !canWrite"
      @submit.prevent
    >
      <div class="inputs">
        <el-form-item label="目标数据库类型">
          <el-select
            v-model="dbForm.dbType"
            style="width: 100%"
          >
            <el-option
              label="SQLite"
              value="sqlite"
            />
            <el-option
              label="MySQL"
              value="mysql"
            />
            <el-option
              label="PostgreSQL"
              value="postgres"
            />
          </el-select>
        </el-form-item>

        <template v-if="dbForm.dbType !== 'sqlite'">
          <el-form-item label="目标数据库服务器">
            <el-input
              v-model="dbForm.dbHost"
              placeholder="localhost"
            />
          </el-form-item>
          <el-form-item label="目标数据库端口">
            <el-input-number
              v-model="dbForm.dbPort"
              :min="1"
              :max="65535"
              :placeholder="dbForm.dbType === 'mysql' ? '3306' : '5432'"
            />
          </el-form-item>
          <el-form-item label="目标数据库名称">
            <el-input
              v-model="dbForm.dbName"
              placeholder="v_panel"
            />
          </el-form-item>
          <el-form-item label="用户名">
            <el-input
              v-model="dbForm.dbUser"
              placeholder="root"
            />
          </el-form-item>
          <el-form-item label="密码">
            <el-input
              v-model="dbForm.dbPassword"
              autocomplete="new-password"
              type="password"
              placeholder="密码"
              show-password
            />
          </el-form-item>
        </template>

        <template v-else>
          <el-form-item label="目标 SQLite 路径">
            <el-input
              v-model="dbForm.sqlitePath"
              placeholder="/app/data/v-next.db"
            />
            <div class="form-tips">
              这是测试连接和迁移数据的目标文件路径，不是当前运行库路径
            </div>
          </el-form-item>
        </template>
      </div>
      <div class="actions">
        <el-button
          type="primary"
          :loading="activity === 'check'"
          @click="checkTarget"
        >
          检查目标库
        </el-button>
        <el-button
          :disabled="!checked"
          :loading="activity === 'migrate'"
          @click="migrateDb"
        >
          迁移并校验
        </el-button>
      </div>
    </el-form>
    <p
      v-if="status"
      :class="['receipt', { failure }]"
      role="status"
    >
      {{ status }}
    </p>
    <section
      v-if="report"
      class="result"
    >
      <h3>已核对 {{ report.table_count }} 张表，共 {{ report.total_rows }} 行</h3>
      <p>尚未切换。核对新库后，在部署环境中更新 V_DB_DRIVER 和 V_DB_DSN 并重启容器。请保留原库以便回滚。</p>
      <details>
        <summary>逐表查看行数</summary>
        <div
          v-for="item in report.tables"
          :key="item.table"
          class="table-count"
        >
          <code>{{ item.table }}</code><strong>{{ item.rows }}</strong>
        </div>
      </details>
    </section>
  </div>
</template>
<script setup>
import { ref, reactive, watch, computed } from 'vue'
import { ElMessageBox } from 'element-plus'
import api from '@/api/index'
import { extractErrorMessage } from '@/utils/entitlement'

const props = defineProps({
  runtime: { type: Object, required: true },
  label: { type: String, required: true },
  busy: Boolean,
  canWrite: Boolean,
})
const emit = defineEmits(['activity'])
const dbForm = reactive({
  dbType: props.runtime.driver,
  dbHost: 'localhost',
  dbPort: props.runtime.driver === 'postgres' ? 5432 : 3306,
  dbUser: props.runtime.driver === 'postgres' ? 'postgres' : 'root',
  dbName: 'v_panel',
  dbPassword: '',
  sqlitePath: '',
})
const activity = ref('')
const backup = ref(null)
const checked = ref(false)
const failure = ref(false)
const status = ref('')
const report = ref(null)
const payload = computed(() =>
  dbForm.dbType === 'sqlite'
    ? { db_type: 'sqlite', sqlite_path: dbForm.sqlitePath.trim() }
    : {
        db_type: dbForm.dbType,
        db_host: dbForm.dbHost.trim(),
        db_user: dbForm.dbUser.trim(),
        db_name: dbForm.dbName.trim(),
        db_password: dbForm.dbPassword,
        db_port: dbForm.dbPort,
      },
)
watch(
  () => dbForm.dbType,
  (type) => {
    dbForm.dbPort = type === 'postgres' ? 5432 : 3306
    if (['root', 'postgres'].includes(dbForm.dbUser))
      dbForm.dbUser = type === 'postgres' ? 'postgres' : 'root'
    dbForm.dbPassword = ''
  },
)
watch(
  payload,
  () => {
    checked.value = false
    status.value = ''
    report.value = null
  },
  { flush: 'sync' },
)
async function execute(task, request) {
  if (props.busy || activity.value || !props.canWrite) return
  activity.value = task
  emit('activity', task)
  failure.value = false
  status.value = ''
  try {
    await request()
  } catch (error) {
    failure.value = true
    status.value = extractErrorMessage(error) || '操作未完成，请检查目标和服务状态'
    if (task !== 'backup') checked.value = false
  } finally {
    activity.value = ''
    emit('activity', '')
  }
}
function backupDb() {
  execute('backup', async () => {
    backup.value = null
    const result = await api.post('/settings/backup-db', {}, { timeout: 180000, silent: true })
    backup.value = result.data || result
  })
}
function checkTarget() {
  checked.value = false
  report.value = null
  const target = payload.value
  if (
    target.db_type === 'sqlite'
      ? !target.sqlite_path
      : !target.db_host || !target.db_name || !target.db_user || !target.db_port
  ) {
    failure.value = true
    status.value = '请补全目标地址、端口和账号，或填写 SQLite 文件路径'
    return
  }
  execute('check', async () => {
    await api.post('/settings/test-db', target, { silent: true })
    if (target !== payload.value) return
    checked.value = true
    status.value = '目标检查通过。迁移前请确认已备份并暂停写入。'
  })
}
async function migrateDb() {
  if (!checked.value) return
  const target = payload.value
  const name = target.sqlite_path || target.db_host + ' · ' + target.db_port + ' / ' + target.db_name
  try {
    await ElMessageBox.confirm(
      '将快照复制到 ' + name + '。只允许空库，迁移后仍连接原库。',
      '已备份并暂停写入？',
      { type: 'warning', confirmButtonText: '确认迁移', cancelButtonText: '取消' },
    )
  } catch {
    return
  }
  if (!checked.value || target !== payload.value) return
  execute('migrate', async () => {
    const result = await api.post(
      '/settings/migrate-db',
      { ...target, confirm: true },
      { timeout: 0, silent: true },
    )
    const summary = (result.data || result).report
    if (
      !summary?.table_count ||
      summary.table_count !== summary.tables?.length ||
      summary.tables.some((t) => t.error)
    )
      throw new Error('迁移报告不完整，请核对目标库，暂勿切换')
    dbForm.dbPassword = ''
    checked.value = false
    report.value = summary
  })
}
</script>
<style scoped>
.database-maintenance {
  color: var(--el-text-color-regular);
  font-size: 14px;
  line-height: 1.65;
  overflow-wrap: anywhere;
}
.source,
.table-count,
.actions {
  display: flex;
  gap: 12px;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
}
.source {
  background: var(--el-fill-color-light);
  padding: 18px;
  border-radius: 12px;
  margin-bottom: 24px;
}
h3 {
  margin: 0;
  color: var(--admin-title);
  font-size: 16px;
}
.source h3 {
  font-size: 21px;
}
.source span,
p {
  color: var(--admin-text-muted, var(--el-text-color-regular));
}
.inputs {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0 18px;
}
.inputs :deep(.el-input-number) {
  width: 100%;
}
.inputs :deep(.el-form-item__content) {
  min-width: 0;
}
.inputs .form-tips {
  font-size: 13px;
  line-height: 1.6;
  margin-top: 6px;
}
.actions {
  justify-content: flex-start;
}
.actions .el-button {
  margin: 0;
}
.el-button {
  min-height: 40px;
}
.receipt,
.result {
  margin: 16px 0;
  padding: 14px;
  border-radius: 10px;
  background: var(--el-color-success-light-9);
  color: var(--el-text-color-primary);
}
.receipt code {
  display: block;
}
.failure {
  background: var(--el-color-danger-light-9);
  color: var(--el-color-danger);
}
summary {
  cursor: pointer;
  color: var(--el-color-primary);
}
.table-count {
  border-bottom: 1px solid var(--el-border-color-lighter);
  padding: 5px 0;
}
@media (max-width: 768px) {
  .inputs {
    grid-template-columns: minmax(0, 1fr);
  }
  .el-button {
    width: 100%;
    min-height: 44px;
  }
}
</style>
