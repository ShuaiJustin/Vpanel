// Run after npm run build. All requests stay in the browser, including mock API calls.
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { extname, resolve, sep } from 'node:path'
import puppeteer from 'puppeteer'

const dist = resolve(process.env.DIST || 'dist')
const origin = 'https://layout.invalid'
const admin = { id: 1, username: 'preview', role: 'admin', permissions: ['*'] }
const profile = { id: 2, username: 'demo', role: 'user', status: 'active', has_active_subscription: true, available_nodes: 3 }
const content = {
  tickets: '.ticket-subject-button',
  devices: '.device-card',
  invite: '.invite-link-section',
  download: '.mirror-toggle'
}
const dialogs = {
  users: '添加用户', roles: '新建角色', trials: '授予试用',
  'gift-cards': '批量创建', inbounds: '添加代理'
}

function fixture(path, portal) {
  if (path.endsWith('/me') || path.endsWith('/profile')) return portal ? profile : admin
  if (path.endsWith('/tickets')) {
    return { total: 100, tickets: [{ id: 1, status: 'open', subject: '使用过程中遇到的网络问题', user_id: 12 }] }
  }
  if (path.endsWith('/user/devices')) {
    return { devices: [{ ip: '2001:db8:abcd:1234:fedc:9876:abcd:ef12', user_agent: 'Example connection' }] }
  }
  if (path.endsWith('/user/ip-history')) return { list: [{ ip: '2001:db8::1' }], total: 1 }
  if (path.endsWith('/oauth/providers')) return { registration_open: true, providers: [] }
  if (path.endsWith('/invite/code')) return { invite: { code: 'EXAMPLE2026', invite_link: origin + '/user/register?invite=EXAMPLE2026' } }
  if (path.endsWith('/roles')) return [{ id: 2, name: 'user' }]
  if (path.endsWith('/permissions')) {
    return Array.from({ length: 16 }, (_, id) => ({
      key: 'read-' + id, name: '查看记录', description: '查看授权范围内的用户及角色权限列表'
    }))
  }
  if (path.endsWith('/subscription/link')) return { link: origin + '/s/demo', token: 'demo' }
  if (path.endsWith('/certificates')) return []
  return { total: 0, items: [], list: [], users: [], logs: [], nodes: [], gift_cards: [] }
}

async function respond(req, portal) {
  const url = new URL(req.url())
  if (url.origin !== origin || req.method() !== 'GET') return req.abort()
  const path = url.pathname
  if (path.startsWith('/api/')) {
    const data = fixture(path, portal)
    return req.respond({ contentType: 'application/json', body: JSON.stringify({ code: 200, data, ...data }) })
  }
  const name = req.isNavigationRequest() ? 'index.html' : path.slice(1)
  const file = resolve(dist, name)
  if (!file.startsWith(dist + sep)) return req.abort()
  const types = { '.css': 'text/css', '.js': 'text/javascript', '.html': 'text/html' }
  const body = name === 'vpbase.js' ? 'window.__VPANEL_BASE__=""' : await readFile(file)
  return req.respond({ contentType: types[extname(file)] || 'application/octet-stream', body })
}

async function verify(browser, width, height, route) {
  const page = await browser.newPage()
  const portal = ['subscription', 'devices', 'invite', 'download'].includes(route)
  const errors = []
  page.setDefaultTimeout(7000)
  page.on('pageerror', e => errors.push(e.message))
  await page.setViewport({ width, height, isMobile: true, hasTouch: true })
  await page.evaluateOnNewDocument((portal, account, dark) => {
    sessionStorage[portal ? 'userToken' : 'token'] = 'local'
    sessionStorage[portal ? 'userInfo' : 'adminUserInfo'] = JSON.stringify(account)
    localStorage.theme = dark ? 'dark' : 'light'
    window.EventSource = class { close() {} addEventListener() {} }
    window.WebSocket = class { close() {} send() {} addEventListener() {} }
  }, portal, portal ? profile : admin, width === 393)
  await page.setRequestInterception(true)
  page.on('request', req => respond(req, portal).catch(() => req.abort().catch(() => {})))
  try {
    await page.goto(origin + (portal ? '/user/' : '/admin/') + route)
    const action = dialogs[route]
    if (action) {
      const button = await page.waitForFunction(name => Array.from(document.querySelectorAll('.content button'))
        .find(b => b.offsetWidth && b.textContent.trim() === name), {}, action)
      await button.asElement().tap()
    }
    const selector = content[route] || (action ? '.el-dialog' : portal ? '.action-buttons' : '.filter-form')
    await page.waitForSelector(selector, { visible: true })
    await page.evaluate(async () => {
      await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
      await Promise.all(document.getAnimations().filter(a => Number.isFinite(a.effect.getTiming().iterations))
        .map(a => a.finished.catch(() => {})))
    })
    if (route === 'devices') await page.waitForSelector('.mobile-records tbody tr')
    const issues = await page.evaluate(({ selector, route }) => {
      const root = document.querySelector(selector)
      const issues = []
      const inBounds = e => {
        const r = e.getBoundingClientRect()
        return r.left >= 0 && r.right <= innerWidth + 1 && r.width >= 90
      }
      const fields = document.querySelectorAll(selector + ' .el-form-item__content, .trial-search-form .el-form-item__content')
      if ((route === 'logs' || root.matches('.el-dialog')) && !fields.length) issues.push('no fields')
      for (const e of fields) {
        if (e.offsetHeight && !inBounds(e) && !e.querySelector('button[type=submit]')) issues.push('field width ' + e.offsetWidth)
      }
      if (root.matches('.el-dialog')) {
        const body = root.querySelector('.el-dialog__body')
        if (body.scrollWidth > body.clientWidth + 1) issues.push('dialog scrolls sideways')
        body.scrollTop = body.scrollHeight
        for (const e of root.querySelectorAll('.el-dialog__title,.el-dialog__headerbtn,.el-dialog__footer button')) {
          const r = e.getBoundingClientRect()
          if (!e.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2))) issues.push('covered ' + e.textContent.trim())
        }
      }
      if (document.documentElement.scrollWidth > innerWidth + 1) issues.push('page overflow')
      for (const el of document.querySelectorAll('.mobile-main, .device-card .el-card__body, .mirror-toggle, .invite-card .el-card__body, .mobile-records .el-scrollbar__wrap')) {
        if (el.offsetWidth && el.scrollWidth > el.clientWidth + 2) issues.push('overflow ' + el.className)
      }
      for (const el of document.querySelectorAll('.mobile-records tbody tr td')) {
        const label = getComputedStyle(el, '::before').content
        if (['none', 'normal', '""'].includes(label) || !inBounds(el)) issues.push('missing or clipped label')
      }
      if (route === 'subscription') {
        const tabs = document.querySelectorAll('.mobile-tabbar a[aria-current=page]')
        if (tabs.length !== 1 || tabs[0].pathname !== '/user/subscription') issues.push('wrong tab')
        const buttons = [...root.querySelectorAll('button')].map(el => el.getBoundingClientRect())
        if (buttons.length !== 2 || buttons.some(b => b.x !== buttons[0].x || b.width !== buttons[0].width || b.height < 44)) issues.push('plan buttons')
        if (document.querySelector('.pause-card').getBoundingClientRect().top <= document.querySelector('.status-card').getBoundingClientRect().bottom) issues.push('card spacing')
      }
      return issues
    }, { selector, route })
    assert.deepEqual([...errors, ...issues], [], route + ' ' + width + 'px')
    console.log('PASS', width, route)
  } finally {
    await page.close()
  }
}

const browser = await puppeteer.launch()
try {
  for (const [width, height] of [[320, 500], [375, 540], [393, 645]]) {
    for (const route of ['logs', ...Object.keys(dialogs), 'subscription', ...Object.keys(content)]) {
      await verify(browser, width, height, route)
    }
  }
} finally {
  await browser.close()
}
