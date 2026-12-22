import { describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import ElementPlus from 'element-plus'
import { nodesApi, nodeHealthApi } from '@/api'
import NodeIPQualityPanel from './NodeIPQualityPanel.vue'

vi.mock('@/api', () => ({
  nodesApi: { getIPQuality: vi.fn() },
  nodeHealthApi: { getHistory: vi.fn() }
}))

const render = () => mount(NodeIPQualityPanel, {
  props: { nodeId: 1 }, global: { plugins: [ElementPlus] }
})
describe('IP quality and TCP samples', () => {
  it('separates old mail results from connection health, preserves uncertainty and switches stacks', async () => {
    const report = {
      checked_at: '2023-01-01T00:00:00Z', ip_version: 'IPv4', mode: 'dual', summary: { risk_level: 'low' },
      factors: [{ key: 'Abuser', checked_count: 5, flagged_count: 0 }],
      blacklist: { listed_count: 5, total_checked: 423 }, port25_open: false,
      media: [{ name: 'ChatGPT', status: '解锁', level: 'unlocked' }, { name: 'Youtube', status: '中国', level: 'unknown' }],
      alternate: { ip_version: 'IPv6', mode: 'dual', summary: { risk_level: 'mixed' } }
    }
    nodesApi.getIPQuality.mockResolvedValue({ report })
    nodeHealthApi.getHistory.mockResolvedValue({ history: [
      { tcp_ok: true, latency: 105 }, { tcp_ok: true, latency: 155 },
      { tcp_ok: false, latency: -1 }, { tcp_ok: true, latency: 1250 }, { tcp_ok: true, latency: 155 }
    ] })
    const v = render()
    await flushPromises()
    for (const t of ['天前', '155 ms', '1250 ms', '1 / 5', '1 次', '未知 1', '5/423', '较低']) expect(v.text()).toContain(t)
    expect(v.text()).not.toMatch(/易触发验证|机房默认封禁|纯净推荐|全面解锁/)
    await v.findAll('.ipq-summary-bar input')[1].setValue()
    expect(v.text()).toContain('评分分歧')
    expect(v.text()).toContain('DNSBL 未检测')
    expect(v.text()).not.toContain('5/423')
    v.unmount()
  })

  it('ignores late results after switching nodes and distinguishes failed samples from zero delay', async () => {
    let finish
    nodesApi.getIPQuality.mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
      .mockResolvedValueOnce({ report: { ip: 'second', mode: 'dual', ip_version: 'IPv4' } })
    nodeHealthApi.getHistory.mockResolvedValue({ history: [{ tcp_ok: false, latency: -1 }] })
    const v = render()
    await v.setProps({ nodeId: 2 })
    finish({ report: { ip: 'first' } })
    await flushPromises()
    expect(v.text()).toContain('仅收到 IPv4')
    expect(v.text()).toContain('second')
    expect(v.text()).not.toContain('first')
    expect(v.text()).toContain('1 / 1')
    expect(v.find('.ipq-route-data strong').text()).toBe('—')
    v.unmount()
  })
})
