import type { Api } from './types'

export class ApiError extends Error {
  /** HTTP status, 0 for network failures */
  readonly status: number
  /** true when the engine itself looks unreachable (network error / proxy error) */
  readonly unreachable: boolean

  constructor(status: number, message: string, unreachable = false) {
    super(message)
    this.name = 'ApiError'
    this.status = status
    this.unreachable = unreachable
  }
}

export function isUnreachable(e: unknown): boolean {
  return e instanceof ApiError && e.unreachable
}

export function errorMessage(e: unknown): string {
  if (e instanceof ApiError) return e.message
  if (e instanceof Error) return e.message
  return String(e)
}

type FetchLike = typeof fetch

/** Low-level JSON request with `{error}` parsing. Exported for tests. */
export async function request<T>(
  method: string,
  path: string,
  body?: unknown,
  fetchImpl: FetchLike = fetch,
): Promise<T> {
  let res: Response
  try {
    res = await fetchImpl(path, {
      method,
      headers: body === undefined ? { Accept: 'application/json' } : { 'Content-Type': 'application/json', Accept: 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
  } catch {
    throw new ApiError(0, '无法连接到 Hourglass 引擎', true)
  }

  const text = await res.text()
  let data: unknown = undefined
  let parsed = false
  if (text) {
    try {
      data = JSON.parse(text)
      parsed = true
    } catch {
      /* not JSON */
    }
  }

  if (!res.ok) {
    const msg =
      parsed && data && typeof data === 'object' && typeof (data as { error?: unknown }).error === 'string'
        ? (data as { error: string }).error
        : `请求失败（HTTP ${res.status}）`
    const unreachable = !parsed && (res.status === 502 || res.status === 503 || res.status === 504 || res.status === 500)
    throw new ApiError(res.status, msg, unreachable)
  }
  if (text && !parsed) throw new ApiError(res.status, '引擎返回了无法解析的数据')
  return data as T
}

const q = encodeURIComponent

export function createHttpApi(fetchImpl: FetchLike = (...a) => fetch(...a)): Api {
  const r = <T>(m: string, p: string, b?: unknown) => request<T>(m, p, b, fetchImpl)
  return {
    status: () => r('GET', '/api/status'),
    timeline: (date) => r('GET', `/api/timeline?date=${q(date)}`),
    bindTimeline: (input) => r('POST', '/api/timeline/bind', input),
    plan: (date) => r('GET', `/api/plan?date=${q(date)}`),
    savePlan: (input, date) => r('PUT', date ? `/api/plan?date=${q(date)}` : '/api/plan', input),
    importPlan: (input) => r('POST', '/api/plan/import', input),
    createPlanTask: (input) => r('POST', '/api/plan/tasks', input),
    updatePlanTask: (id, patch) => r('PATCH', `/api/plan/tasks/${q(id)}`, patch),
    deletePlanTask: async (id) => {
      await r('DELETE', `/api/plan/tasks/${q(id)}`)
    },
    createLifeEntry: (input) => r('POST', '/api/life-entries', input),
    updateLifeEntry: (id, patch) => r('PATCH', `/api/life-entries/${q(id)}`, patch),
    deleteLifeEntry: async (id) => {
      await r('DELETE', `/api/life-entries/${q(id)}`)
    },
    rules: () => r('GET', '/api/rules'),
    createRule: (input) => r('POST', '/api/rules', input),
    deleteRule: async (id) => {
      await r('DELETE', `/api/rules/${q(id)}`)
    },
    pause: (minutes) => r('POST', '/api/pause', { minutes }),
    resume: () => r('POST', '/api/resume'),
    settings: () => r('GET', '/api/settings'),
    saveSettings: (s) => r('PUT', '/api/settings', s),
    syncNow: (full) => r('POST', full ? '/api/sync/now?full=1' : '/api/sync/now', {}),
    syncLogin: (url, password) => r('POST', '/api/sync/login', { url, password }),
    login: (password) => r('POST', '/api/auth/login', { password }),
    devices: () => r('GET', '/api/devices'),
    createDevice: (input) => r('POST', '/api/devices', input),
    deleteDevice: async (id) => {
      await r('DELETE', `/api/devices/${q(id)}`)
    },
    review: async (date) => {
      try {
        return await r('GET', `/api/assistant/review?date=${q(date)}`)
      } catch (e) {
        if (e instanceof ApiError && e.status === 404) return null
        throw e
      }
    },
    generateReview: (date) => r('POST', '/api/assistant/review', { date }),
    chat: (messages) => r('POST', '/api/assistant/chat', { messages }),
    note: (text, at, taskId) => {
      const payload: Record<string, unknown> = { text }
      if (at !== undefined) payload.at = at
      if (taskId) payload.taskId = taskId
      return r('POST', '/api/assistant/note', payload)
    },
    testAssistant: (input) => r('POST', '/api/assistant/test', input ?? {}),
    trends: (days) => r('GET', `/api/trends?days=${days}`),
    orbit: (date, sync) => r('GET', `/api/orbit?date=${q(date)}${sync ? '&sync=1' : ''}`),
    planDay: (date) => r('POST', '/api/orbit/plan-day', date ? { date } : {}),
    upsertDailyBlock: (input) => r('POST', '/api/daily-blocks', input),
    patchDailyBlock: (id, patch) => r('PATCH', `/api/daily-blocks/${q(id)}`, patch),
    deleteDailyBlock: async (id) => {
      await r('DELETE', `/api/daily-blocks/${q(id)}`)
    },
    createChangeNote: (input) => r('POST', '/api/change-notes', input),
    applyProposal: (id) => r('POST', `/api/proposals/${q(id)}/apply`, {}),
    rejectProposal: (id) => r('POST', `/api/proposals/${q(id)}/reject`, {}),
    say: (input) => r('POST', '/api/say', input),
    saveGuardrails: (input) => r('PUT', '/api/guardrails', input),
    upsertAnchor: (input) => r('POST', '/api/anchors', input),
    deleteAnchor: async (id) => {
      await r('DELETE', `/api/anchors/${q(id)}`)
    },
    addAnchorScore: (id, input) => r('POST', `/api/anchors/${q(id)}/scores`, input),
    generateGoalBlueprint: (input) => r('POST', '/api/goals/generate', input),
    clearGoals: (input) => r('POST', '/api/goals/clear', input ?? { includeEventAnchors: true, includeTodos: false }),
    classifyAI: () => r('POST', '/api/classify/ai', {}),
    dismissMuseReply: (scope) => r('DELETE', `/api/assistant/reply?scope=${q(scope)}`),
  }
}
