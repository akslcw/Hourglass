import { describe, expect, it, vi } from 'vitest'
import { ApiError, createHttpApi, isUnreachable, request } from './client'

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

describe('API client error handling', () => {
  it('marks network failures as unreachable ApiError', async () => {
    const fetchMock = vi.fn().mockRejectedValue(new TypeError('Failed to fetch'))
    await expect(request('GET', '/api/status', undefined, fetchMock)).rejects.toSatisfy((e: unknown) => {
      return e instanceof ApiError && e.status === 0 && e.unreachable === true && isUnreachable(e)
    })
  })

  it('extracts human-readable {error} from JSON error responses', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ error: '结束时间必须晚于开始时间' }, 400))
    await expect(request('POST', '/api/life-entries', {}, fetchMock)).rejects.toSatisfy((e: unknown) => {
      return e instanceof ApiError && e.status === 400 && e.message === '结束时间必须晚于开始时间' && !e.unreachable
    })
  })

  it('marks non-JSON 502 proxy errors as unreachable', async () => {
    const fetchMock = vi.fn().mockResolvedValue(new Response('Bad Gateway', { status: 502 }))
    await expect(request('GET', '/api/status', undefined, fetchMock)).rejects.toSatisfy((e: unknown) => {
      return e instanceof ApiError && e.status === 502 && e.unreachable === true
    })
  })

  it('returns null when review endpoint responds with 404', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ error: 'not found' }, 404))
    const client = createHttpApi(fetchMock)
    expect(await client.review('2026-12-17')).toBeNull()
  })

  it('rethrows non-404 errors from review endpoint', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse({ error: 'server error' }, 500))
    const client = createHttpApi(fetchMock)
    await expect(client.review('2026-12-17')).rejects.toThrow('server error')
  })
})
