import { beforeEach, describe, expect, it, vi } from 'vitest'

vi.mock('element-plus', () => ({
  ElMessage: {
    error: vi.fn(),
  },
}))

vi.mock('@/router', () => ({
  default: {
    replace: vi.fn(),
  },
}))

vi.mock('@/utils/requestManager', () => ({
  cancelManager: {
    getController: vi.fn(() => ({ signal: new AbortController().signal })),
    remove: vi.fn(),
    cancel: vi.fn(),
    cancelAll: vi.fn(),
  },
  deduplicator: {
    generateKey: vi.fn(() => 'dedupe-key'),
    execute: vi.fn((_, requestFn) => requestFn()),
  },
}))

import router from '@/router'
import api, { formatApiError, generateErrorId, generateRequestId } from './base'

describe('request and error ids', () => {
  it('uses REQ prefix for normal request tracing ids', () => {
    const requestId = generateRequestId()

    expect(requestId).toMatch(/^REQ-[A-Z0-9]+-[A-Z0-9]+$/)
    expect(requestId.startsWith('ERR-')).toBe(false)
  })

  it('keeps ERR prefix for actual frontend error ids', () => {
    const errorId = generateErrorId()

    expect(errorId).toMatch(/^ERR-[A-Z0-9]+-[A-Z0-9]+$/)
  })
})

describe('formatApiError', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('prefers nested backend error codes and details', () => {
    const formatted = formatApiError({
      response: {
        status: 400,
        data: {
          error: {
            code: 'VALIDATION_ERROR',
            message: 'invalid payload',
            details: {
              fields: {
                username: 'required',
              },
            },
          },
          request_id: 'req-123',
        },
      },
    })

    expect(formatted.code).toBe('VALIDATION_ERROR')
    expect(formatted.message).toBe('invalid payload')
    expect(formatted.details).toEqual({
      fields: {
        username: 'required',
      },
    })
    expect(formatted.requestId).toBe('req-123')
    expect(formatted.status).toBe(400)
  })

  it('falls back to HTTP status mapping when backend code is absent', () => {
    const formatted = formatApiError({
      response: {
        status: 404,
        data: {
          message: 'missing',
        },
      },
    })

    expect(formatted.code).toBe('NOT_FOUND')
    expect(formatted.message).toBe('missing')
  })

  it('strips duplicated backend error code prefixes from message', () => {
    const formatted = formatApiError({
      response: {
        status: 403,
        data: {
          message: 'FORBIDDEN: 当前无有效订阅或试用',
        },
      },
    })

    expect(formatted.code).toBe('FORBIDDEN')
    expect(formatted.message).toBe('当前无有效订阅或试用')
  })

  it('normalizes generic payment creation messages to friendly chinese copy', () => {
    const formatted = formatApiError({
      response: {
        status: 400,
        data: {
          code: 'PAYMENT_ERROR',
          message: 'Failed to create payment',
        },
      },
    })

    expect(formatted.code).toBe('PAYMENT_ERROR')
    expect(formatted.message).toBe('创建支付失败，请稍后重试。')
  })
})


describe('transport error classification', () => {
 it.each(['ECONNABORTED', 'ETIMEDOUT'])("recognizes %s as timeout", (code) => {
  const formatted = formatApiError({ code, request: {}, message: 'timeout' });
  expect(formatted.code).toBe('TIMEOUT_ERROR');
  expect(formatted.message).toBe('请求超时');
 });
 it('keeps connection failures distinct from timeouts', () => {
  expect(formatApiError({ code: 'ERR_NETWORK', request: {} }).code).toBe('NETWORK_ERROR');
 });
});

describe('token scope isolation', () => {
  it('prefers admin token for /admin requests even when userToken exists', async () => {
    const { default: api } = await import('./base')
    localStorage.setItem('userToken', 'portal-user-jwt')
    localStorage.setItem('token', 'admin-jwt')

    const handlers = api.interceptors.request.handlers
    const reqInterceptor = handlers[handlers.length - 1].fulfilled
    const adminConfig = reqInterceptor({ url: '/admin/orders', headers: {} })
    expect(adminConfig.headers.Authorization).toBe('Bearer admin-jwt')

    const portalConfig = reqInterceptor({ url: '/portal/orders', headers: {} })
    expect(portalConfig.headers.Authorization).toBe('Bearer portal-user-jwt')

    localStorage.removeItem('userToken')
    localStorage.removeItem('token')
  })
});

describe('scoped session expiry', () => {
  const request = url => api.interceptors.request.handlers[0].fulfilled({ url, headers: {} })
  const reject = config => api.interceptors.response.handlers[0].rejected({ config, response: { status: 401 } }).catch(e => e)
  beforeEach(() => {
    vi.clearAllMocks()
    sessionStorage.clear()
    localStorage.clear()
    history.replaceState({}, '', '/admin/inbounds')
    sessionStorage.token = 'a'
    localStorage.userToken = 'b'
  })

  it('preserves the independent portal session and redirects once', async () => {
    const config = request('/proxies')
    expect(config.headers.Authorization).toBe('Bearer a')
    await reject(config)
    await reject(config)
    expect(router.replace).toHaveBeenCalledExactlyOnceWith('/user/login?redirect=%2Fadmin%2Finbounds&expired=1')
    expect(localStorage.userToken).toBe('b')
    expect(request('/admin/nodes').headers.Authorization).toBeUndefined()
  })

  it('ignores late responses after login and clears only matching sessions', async () => {
    const config = request('/proxies')
    sessionStorage.token = 'new'
    await reject(config)
    expect(sessionStorage.token).toBe('new')
    await reject(request('/portal/profile'))
    expect(localStorage.userToken).toBeUndefined()
    expect(router.replace).not.toHaveBeenCalled()
  })

  it('expires a shared login on both sides', async () => {
    localStorage.userToken = 'a'
    await reject(request('/proxies'))
    expect(localStorage.userToken).toBeUndefined()
    expect(sessionStorage.token).toBeUndefined()
  })
})
