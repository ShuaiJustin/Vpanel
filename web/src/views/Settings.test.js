import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus, { ElMessage, ElMessageBox } from 'element-plus'
import Settings from './Settings.vue'
import DatabaseMaintenance from './DatabaseMaintenance.vue'
import api from '@/api/index'

vi.mock('@/api/index', () => ({
  default: { get: vi.fn(), put: vi.fn(), post: vi.fn() },
}))
vi.mock('vue-router', () => ({
  useRouter: () => ({ push: vi.fn() }),
  onBeforeRouteLeave: vi.fn(),
}))
vi.mock('@/stores/user', () => ({
  useUserStore: () => ({ can: () => true, username: 'admin' }),
}))
vi.mock('@/composables/useViewport', () => ({
  useViewport: () => ({ isMobile: { value: false } }),
}))

const settings = {
  runtime_panel: {
    listen_host: '::',
    listen_port: 8080,
    base_path: '/',
    restart_required: ['panel_port'],
  },
  runtime_database: { driver: 'sqlite', path: '/app/data/v.db' },
  panel_port: 9080,
  public_url: 'https://example.org',
  site_name: 'Panel',
  client_ip: '2001:db8::2',
  smtp_host: 'mail.example.org',
  smtp_user: 'test@example.org',
  smtp_password_configured: true,
  revision: 'abc',
}
const priority = ['vless', 'trojan', 'vmess', 'shadowsocks']
let wrapper
beforeEach(() => {
  vi.clearAllMocks()
  vi.stubGlobal(
    'ResizeObserver',
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  )
  api.get.mockImplementation(async (url) => {
    if (url === '/settings') return { data: settings }
    if (url === '/settings/protocols')
      return {
        protocols: { vmess: false },
        transports: {},
        protocol_priority: priority,
        revision: 'p1',
      }
    return { data: [] }
  })
})
afterEach(() => {
  wrapper?.unmount()
  ElMessage.closeAll()
  vi.restoreAllMocks()
  vi.unstubAllGlobals()
})
async function render(component = Settings, props = {}) {
  wrapper = mount(component, { props, global: { plugins: [ElementPlus] } })
  await flushPromises()
}
describe('settings', () => {
  it('keeps running and saved ports distinct, and preserves other drafts after saving', async () => {
    await render()
    expect(wrapper.get('.runtime-strip').text()).toContain('[::]:8080')
    expect(wrapper.get('.restart-note').text()).toContain('监听端口')
    const vm = wrapper.vm
    expect(vm.serverForm.panelPort).toBe(9080)
    vm.serverForm.siteName = 'Draft'
    vm.emailForm.alertEmail = 'test@example.org'
    api.put.mockResolvedValueOnce({
      data: {
        ...settings,
        revision: 'new',
        smtp_alert_email: vm.emailForm.alertEmail,
      },
    })
    await vm.saveEmailSettings()
    expect(api.put.mock.calls[0][1]).toMatchObject({
      revision: 'abc',
      smtp_alert_email: 'test@example.org',
    })
    expect(api.put.mock.calls[0][1]).not.toHaveProperty('site_name')
    expect(vm.serverForm.siteName).toBe('Draft')
    expect(vm.dirtyLabels).toEqual(['面板'])
    const toast = vi.spyOn(ElMessage, 'error')
    api.put.mockRejectedValueOnce({ status: 409, message: 'changed' })
    await vm.saveServerSettings()
    expect(api.put.mock.calls[1][1].revision).toBe('new')
    expect(vm.conflict).toBe(true)
    expect(toast).not.toHaveBeenCalled()
    expect(vm.serverForm.siteName).toBe('Draft')
  })
  it('explains a fallback and prevents restart with a broken key pair', async () => {
    api.get.mockResolvedValueOnce({
      data: {
        ...settings,
        log_path: './logs',
        runtime_panel: {
          ...settings.runtime_panel,
          log_fallback: true,
          log_output: 'stdout',
          tls_warning: '密钥不匹配',
        },
      },
    })
    await render()
    expect(wrapper.text()).toContain('密钥不匹配')
    expect(wrapper.get('.restart-note button').element.disabled).toBe(true)
    const fix = wrapper.findAll('button').find((b) => b.text() === '填入 stdout')
    await fix.trigger('click')
    expect(wrapper.vm.logForm.logPath).toBe('stdout')
    expect(wrapper.vm.dirty('log')).toBe(true)
    expect(api.put).not.toHaveBeenCalled()
  })
  it('shows the impact of server edits before saving without exposing secret drafts', async () => {
    await render()
    const vm = wrapper.vm
    expect(wrapper.find('.save-strip.edited').exists()).toBe(false)
    vm.serverForm.panelPort = 9081
    vm.serverForm.timezone = 'UTC'
    await flushPromises()
    const bar = wrapper.get('.save-strip.edited')
    expect(bar.text()).toContain('端口、时区需重启后生效')
    vm.adminForm.currentPassword = 'prefilled-only'
    expect(vm.dirty('admin')).toBe(false)
    vm.adminForm.newPassword = 'draft-only'
    expect(vm.dirty('admin')).toBe(true)
    expect(bar.text()).not.toContain('draft-only')
    expect(api.put).not.toHaveBeenCalled()
  })
  it('links to the correct section and expands invalid Telegram fields without submitting', async () => {
    await render()
    await wrapper.findAll('.jump-link')[1].trigger('click')
    const vm = wrapper.vm
    expect(vm.activeName).toBe('email')
    vm.emailForm.telegramBotUsername = 'too-short'
    await vm.saveEmailSettings()
    expect(wrapper.get('.optional-settings').element.open).toBe(true)
    expect(api.put).not.toHaveBeenCalled()
    vm.selectSection('admin')
    vm.adminForm.currentPassword = 'prefilled-only'
    vm.selectSection('db')
    expect(vm.adminForm.currentPassword).toBe('')
  })
  it('does not expose editable defaults during failure', async () => {
    api.get.mockRejectedValueOnce(new Error('offline'))
    await render()
    expect(wrapper.find('.settings-sheet').exists()).toBe(false)
    await wrapper.vm.reload()
    expect(wrapper.find('.settings-sheet').exists()).toBe(true)
  })
  it('clears test receipts and refuses to reuse credentials after a host change', async () => {
    await render()
    api.post.mockResolvedValueOnce({ code: 200 })
    await wrapper.vm.testEmailSettings()
    expect(wrapper.vm.mailResult.type).toBe('success')
    wrapper.vm.emailForm.host = 'other.example.org'
    await flushPromises()
    expect(wrapper.vm.mailResult).toBeNull()
    await wrapper.vm.testEmailSettings()
    expect(api.post).toHaveBeenCalledTimes(1)
    expect(api.put).not.toHaveBeenCalled()
  })
  it('adds the current IPv6 address once without erasing existing networks', async () => {
    await render()
    wrapper.vm.securityForm.ipWhitelist = '192.0.2.0/24'
    wrapper.vm.addCurrentIP()
    wrapper.vm.addCurrentIP()
    expect(wrapper.vm.securityForm.ipWhitelist).toBe('192.0.2.0/24\n2001:db8::2')
  })
  it('exchanges priorities and submits one complete protocol update', async () => {
    await render()
    const vm = wrapper.vm
    vm.swapPriority(0, 'trojan')
    api.post.mockResolvedValueOnce({ revision: 'p2' })
    await vm.saveProtocolSettings()
    expect(api.post).toHaveBeenCalledTimes(1)
    expect(api.post.mock.calls[0][1]).toMatchObject({
      revision: 'p1',
      protocol_priority: ['trojan', 'vless', 'vmess', 'shadowsocks'],
      protocols: { vmess: false },
    })
    expect(vm.dirty('protocol')).toBe(false)
  })
  it('distinguishes a failed reference check from a verified backup', async () => {
    await render(DatabaseMaintenance, {
      runtime: { ...settings.runtime_database, backupEnabled: true, retention: 14 },
      label: 'SQLite',
      canWrite: true,
    })
    api.post.mockResolvedValue({ verified: false })
    wrapper.vm.backupDb()
    await flushPromises()
    expect(wrapper.vm.failure).toBe(true)
    expect(wrapper.text()).not.toContain('备份已通过完整性检查')
    expect(wrapper.text()).toContain('需重新登录')
    expect(wrapper.text()).toContain('保留 14 天')
  })
  it('invalidates a database check after changing targets and requires a new check', async () => {
    await render(DatabaseMaintenance, {
      runtime: settings.runtime_database,
      label: 'SQLite',
      canWrite: true,
    })
    const vm = wrapper.vm
    api.post.mockResolvedValue({ code: 200 })
    vm.dbForm.sqlitePath = '/next.db'
    vm.checkTarget()
    await flushPromises()
    expect(vm.checked).toBe(true)
    vm.dbForm.dbType = 'postgres'
    await flushPromises()
    expect(vm.dbForm.dbPort).toBe(5432)
    expect(vm.checked).toBe(false)
    const ask = vi.spyOn(ElMessageBox, 'confirm')
    await vm.migrateDb()
    expect(ask).not.toHaveBeenCalled()
    expect(api.post).toHaveBeenCalledTimes(1)
  })
})
