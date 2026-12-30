/**
 * In-memory mock engine for `VITE_MOCK=1` (npm run dev:mock). Mirrors docs/api.md (v1)
 * including 04:00 physiological day rollover, Stage Plan & subtask binding, comfort-zone drift,
 * offline gap suggestions, rules, settings, mentor review/chat/notes/test, and 7/30d trends.
 */
import type {
  Api,
  CategoryTotal,
  LifeEntry,
  PlanResponse,
  PlanTaskView,
  Review,
  Rule,
  Segment,
  Settings,
  StagePlan,
  Status,
  Timeline,
  TopItem,
  TrendDay,
} from './types'
import { ApiError } from './client'
import { physiologicalDayBounds, shiftDate, todayKey } from '../lib/date'
import { formatClock, formatDuration } from '../lib/format'
import { categoryName } from '../categories'

interface ScriptItem {
  /** Offset in hours:minutes within physiological day, or wall-clock HH:mm (00:00-03:59 -> next morning!) */
  from: string
  to: string
  category: string
  label: string
  app: string
  title: string
  project?: string
  site?: string
  device?: string
  fragments?: number
  taskId?: string
}

const LINUX = 'linux_hyprland'
const PHONE = 'android_phone'
const TABLET = 'android_tablet'
const WIN = 'windows'
const MIN = 60_000

let activePlan: StagePlan = {
  id: 'plan-q4',
  title: '交付 Hourglass 双系统核心并精读分布式论文',
  guardrail: '午后困倦期禁止刷短视频逃避编码；23:30 前必须合盖熄屏',
}

interface StoredTask {
  id: string
  planId: string
  code: string
  title: string
  targetDailyMin: number
  matchPattern: string
  status: 'active' | 'done'
  sortOrder: number
}

const planTasks: StoredTask[] = [
  {
    id: 'task-1',
    planId: 'plan-q4',
    code: 'T1',
    title: 'Go 核心引擎与多端同步协议',
    targetDailyMin: 180,
    matchPattern: 'hourglass',
    status: 'active',
    sortOrder: 1,
  },
  {
    id: 'task-2',
    planId: 'plan-q4',
    code: 'T2',
    title: 'MIT 6.824 分布式一致性论文笔记',
    targetDailyMin: 90,
    matchPattern: '6.824',
    status: 'active',
    sortOrder: 2,
  },
  {
    id: 'task-3',
    planId: 'plan-q4',
    code: 'T3',
    title: '晚间 5km 有氧耐力跑',
    targetDailyMin: 40,
    matchPattern: '跑步',
    status: 'active',
    sortOrder: 3,
  },
]

const explicitSpanTasks = new Map<string, string>()

const DAY_SCRIPT: ScriptItem[] = [
  { from: '08:05', to: '08:20', category: 'social', label: '微信', app: 'wechat', title: '', device: LINUX },
  {
    from: '08:20',
    to: '09:10',
    category: 'study',
    label: 'MIT 6.824 · Raft 论文精读',
    app: 'firefox',
    title: 'MIT 6.824 Lecture 6 Raft Consensus — Mozilla Firefox',
    site: 'pdos.csail.mit.edu',
    device: LINUX,
  },
  {
    from: '09:15',
    to: '10:45',
    category: 'work',
    label: 'Hourglass · 核心开发',
    app: 'code',
    title: 'timeline.go — hourglass — Visual Studio Code',
    project: 'Hourglass',
    device: LINUX,
    fragments: 4,
  },
  { from: '10:45', to: '10:54', category: 'social', label: '微信', app: 'wechat', title: '', device: LINUX },
  {
    from: '10:54',
    to: '12:02',
    category: 'work',
    label: 'Hourglass · 单元测试',
    app: 'ghostty',
    title: 'go test -race ./... — ~/Projects/hourglass/core',
    project: 'Hourglass',
    device: LINUX,
    fragments: 2,
  },
  // 12:02 – 13:15 offline lunch gap -> meal suggestion
  {
    from: '13:15',
    to: '14:03',
    category: 'leisure',
    label: '抖音',
    app: 'com.ss.android.ugc.aweme',
    title: '',
    device: PHONE,
    fragments: 5,
  },
  {
    from: '14:25',
    to: '16:10',
    category: 'work',
    label: 'Hourglass · 高密度界面重构',
    app: 'code',
    title: 'TodayView.vue — hourglass — Visual Studio Code',
    project: 'Hourglass',
    device: LINUX,
    fragments: 6,
  },
  {
    from: '16:10',
    to: '16:35',
    category: 'work',
    label: 'GitHub · 代码审查',
    app: 'firefox',
    title: 'Pull requests · akslcw/hourglass — Mozilla Firefox',
    site: 'GitHub',
    device: LINUX,
  },
  {
    from: '16:35',
    to: '17:25',
    category: 'work',
    label: 'Win11 双系统采集调研',
    app: 'msedge.exe',
    title: 'SetWinEventHook function (winuser.h) — Microsoft Learn',
    site: 'learn.microsoft.com',
    device: WIN,
    taskId: 'task-1',
  },
  // 17:25 – 18:30 offline gap
  {
    from: '19:30',
    to: '20:30',
    category: 'leisure',
    label: '哔哩哔哩 · 纪录片',
    app: 'tv.danmaku.bili',
    title: '',
    site: '哔哩哔哩',
    device: TABLET,
    fragments: 2,
  },
  {
    from: '20:30',
    to: '21:20',
    category: 'study',
    label: 'MIT 6.824 · Lab 2B 笔记',
    app: 'obsidian',
    title: '6.824-raft-log-replication.md — Obsidian',
    device: LINUX,
  },
  {
    from: '22:45',
    to: '23:25',
    category: 'leisure',
    label: '抖音',
    app: 'com.ss.android.ugc.aweme',
    title: '',
    device: PHONE,
    fragments: 3,
  },
  // Late-night post-midnight activity (00:10–00:38 next calendar morning -> still belongs to THIS physiological day!)
  {
    from: '00:10',
    to: '00:38',
    category: 'leisure',
    label: '哔哩哔哩',
    app: 'tv.danmaku.bili',
    title: '',
    device: PHONE,
    fragments: 2,
  },
]

const LIFE_SCRIPT: {
  from: string
  to: string
  category: string
  title: string
  note: string
  source: LifeEntry['source']
  taskId?: string
}[] = [
  { from: '04:00', to: '07:40', category: 'sleep', title: '夜间睡眠', note: '', source: 'inferred' },
  { from: '14:03', to: '14:25', category: 'rest', title: '午间闭目休息', note: '恢复精力', source: 'manual' },
  { from: '18:30', to: '19:20', category: 'meal', title: '晚饭', note: '牛肉拉面', source: 'assistant' },
]

/** Places HH:mm within physiological day [04:00, next 04:00): 00:00..03:59 map to next morning! */
function atPhysio(date: string, hhmm: string, jitterMin = 0): number {
  const [h, m] = hhmm.split(':').map(Number)
  const [dayStart] = physiologicalDayBounds(date)
  const d = new Date(dayStart)
  if (h < 4) {
    d.setDate(d.getDate() + 1)
  }
  d.setHours(h, m, 0, 0)
  return d.getTime() + jitterMin * MIN
}

function hash(s: string): number {
  let h = 2166136261
  for (let i = 0; i < s.length; i++) h = Math.imul(h ^ s.charCodeAt(i), 16777619)
  return h >>> 0
}

let idSeq = 1
const nextId = (p: string) => `${p}-${Date.now().toString(36)}-${(idSeq++).toString(36)}`

interface Activity {
  id: string
  startedAt: number
  endedAt: number
  item: ScriptItem
}

function activitiesFor(date: string): Activity[] {
  const h = hash(date)
  const isToday = date === todayKey()
  return DAY_SCRIPT.flatMap((item, i) => {
    // Only some past days have post-midnight 00:10 browsing so rhythm scatter looks natural
    if (item.from.startsWith('00:') && !isToday && (h & 3) !== 0) return []
    const j = isToday ? 0 : ((h >> (i % 20)) % 19) - 9
    if (!isToday && ((h >> i) & 7) === 0 && item.category !== 'work') return []
    const startedAt = atPhysio(date, item.from, j > 0 ? j : 0)
    const endedAt = atPhysio(date, item.to, j < 0 ? j : 0)
    if (endedAt <= startedAt) return []
    return [{ id: `act-${date}-${i}`, startedAt, endedAt, item }]
  })
}

const lifeEntries = new Map<string, LifeEntry>()
const seededDates = new Set<string>()

function seedLife(date: string) {
  if (seededDates.has(date)) return
  seededDates.add(date)
  for (const l of LIFE_SCRIPT) {
    const e: LifeEntry = {
      id: `life-${date}-${l.from}`,
      startedAt: atPhysio(date, l.from),
      endedAt: atPhysio(date, l.to),
      category: l.category,
      title: l.title,
      note: l.note,
      source: l.source,
      taskId: l.taskId ?? '',
    }
    lifeEntries.set(e.id, e)
  }
}

const settings: Settings = {
  ai: { baseUrl: 'https://api.deepseek.com/v1', model: 'deepseek-chat', hasKey: false, sendRawTitles: false },
  offlineGapMinutes: 25,
  deviceName: 'omarchy-laptop',
}

const builtinRules: Rule[] = [
  { id: 'b1', ruleType: 'privacy_skip', matchField: 'app', pattern: 'keepassxc', category: 'tools', label: '密码管理器' },
  { id: 'b2', ruleType: 'privacy_skip', matchField: 'title', pattern: '隐私浏览', category: '', label: '' },
  { id: 'b3', ruleType: 'privacy_app_only', matchField: 'app', pattern: 'wechat', category: 'social', label: '微信' },
  { id: 'b4', ruleType: 'category', matchField: 'app', pattern: 'code', category: 'work', label: '' },
  { id: 'b5', ruleType: 'category', matchField: 'title', pattern: '抖音', category: 'leisure', label: '抖音' },
  { id: 'b6', ruleType: 'category', matchField: 'title', pattern: 'bilibili', category: 'leisure', label: '哔哩哔哩' },
]
const userRules: Rule[] = [
  { id: 'u1', ruleType: 'privacy_app_only', matchField: 'title', pattern: '招商银行', category: '', label: '' },
  { id: 'u2', ruleType: 'category', matchField: 'title', pattern: '6.824', category: 'study', label: 'MIT 6.824' },
]

const reviews = new Map<string, Review>()
let pausedUntil: number | null = null

function resolveTask(seg: {
  explicitTaskId?: string
  app: string
  title: string
  project: string
  site: string
  label: string
}): StoredTask | null {
  if (seg.explicitTaskId) {
    const found = planTasks.find((t) => t.id === seg.explicitTaskId)
    if (found) return found
  }
  const hay = `${seg.app} ${seg.title} ${seg.project} ${seg.site} ${seg.label}`.toLowerCase()
  for (const t of [...planTasks].sort((a, b) => a.sortOrder - b.sortOrder)) {
    if (t.status !== 'active') continue
    const pat = t.matchPattern.trim().toLowerCase()
    if (pat && hay.includes(pat)) return t
  }
  return null
}

function suggestionFor(start: number, end: number, date: string): Segment['suggestion'] {
  const dur = end - start
  if (dur >= 3 * 60 * MIN && (start <= atPhysio(date, '07:00') || end >= atPhysio(date, '23:30'))) {
    return { category: 'sleep', label: '睡眠', reason: '夜间长时间离开屏幕' }
  }
  if (dur >= 35 * MIN && start >= atPhysio(date, '11:20') && end <= atPhysio(date, '14:00')) {
    return { category: 'meal', label: '吃饭', reason: '用餐时段离开屏幕' }
  }
  if (dur >= 35 * MIN && start >= atPhysio(date, '17:15') && end <= atPhysio(date, '20:15')) {
    return { category: 'meal', label: '吃饭', reason: '晚餐时段离开屏幕' }
  }
  return null
}

function buildTimeline(date: string): Timeline {
  seedLife(date)
  const [dayStart, dayEnd] = physiologicalDayBounds(date)
  const now = Date.now()
  const isCurrentDay = date === todayKey()
  const limit = isCurrentDay ? Math.min(dayEnd, Math.max(now, dayStart + 12.5 * 60 * MIN)) : dayEnd
  const segs: Segment[] = []

  for (const a of activitiesFor(date)) {
    if (a.startedAt >= limit) continue
    const end = Math.min(a.endedAt, limit)
    const it = a.item
    const explicitTaskId = explicitSpanTasks.get(a.id) ?? it.taskId
    const task = resolveTask({
      explicitTaskId,
      app: it.app,
      title: it.title,
      project: it.project ?? '',
      site: it.site ?? '',
      label: it.label,
    })
    segs.push({
      id: a.id,
      kind: 'activity',
      startedAt: a.startedAt,
      endedAt: end,
      durationMs: end - a.startedAt,
      category: it.category,
      label: it.label,
      app: it.app,
      title: it.title,
      project: it.project ?? '',
      site: it.site ?? '',
      devicePlatform: it.device ?? LINUX,
      fragments: it.fragments ?? 1,
      taskId: task?.id ?? '',
      taskCode: task?.code ?? '',
      taskTitle: task?.title ?? '',
      suggestion: null,
    })
  }
  for (const e of lifeEntries.values()) {
    if (e.endedAt <= dayStart || e.startedAt >= limit) continue
    const sAt = Math.max(e.startedAt, dayStart)
    const eAt = Math.min(e.endedAt, limit)
    if (eAt <= sAt) continue
    const task = resolveTask({
      explicitTaskId: e.taskId,
      app: '',
      title: e.title,
      project: '',
      site: '',
      label: e.title,
    })
    segs.push({
      id: e.id,
      kind: 'life',
      startedAt: sAt,
      endedAt: eAt,
      durationMs: eAt - sAt,
      category: e.category,
      label: e.title || categoryName(e.category),
      app: '',
      title: e.title,
      project: '',
      site: '',
      devicePlatform: '',
      fragments: 1,
      taskId: task?.id ?? '',
      taskCode: task?.code ?? '',
      taskTitle: task?.title ?? '',
      suggestion: null,
      note: e.note,
    })
  }
  segs.sort((a, b) => a.startedAt - b.startedAt)

  const gap = settings.offlineGapMinutes * MIN
  const offline: Segment[] = []
  let cursor = dayStart
  for (const s of segs) {
    if (s.startedAt - cursor >= gap) {
      offline.push({
        id: `offline-${cursor}`,
        kind: 'offline',
        startedAt: cursor,
        endedAt: s.startedAt,
        durationMs: s.startedAt - cursor,
        category: 'other',
        label: '离开屏幕',
        app: '',
        title: '',
        project: '',
        site: '',
        devicePlatform: '',
        fragments: 1,
        suggestion: suggestionFor(cursor, s.startedAt, date),
      })
    }
    cursor = Math.max(cursor, s.endedAt)
  }
  if (limit - cursor >= gap) {
    offline.push({
      id: `offline-${cursor}`,
      kind: 'offline',
      startedAt: cursor,
      endedAt: limit,
      durationMs: limit - cursor,
      category: 'other',
      label: '离开屏幕',
      app: '',
      title: '',
      project: '',
      site: '',
      devicePlatform: '',
      fragments: 1,
      suggestion: suggestionFor(cursor, limit, date),
    })
  }

  const all = [...segs, ...offline].sort((a, b) => a.startedAt - b.startedAt)

  const totalsMap = new Map<string, number>()
  const itemsMap = new Map<string, TopItem>()
  let activeMs = 0
  let lifeMs = 0
  for (const s of segs) {
    totalsMap.set(s.category, (totalsMap.get(s.category) ?? 0) + s.durationMs)
    const key = `${s.category}|${s.label}`
    const it = itemsMap.get(key) ?? { label: s.label, category: s.category, durationMs: 0 }
    it.durationMs += s.durationMs
    itemsMap.set(key, it)
    if (s.kind === 'activity') activeMs += s.durationMs
    if (s.kind === 'life') lifeMs += s.durationMs
  }
  const totals: CategoryTotal[] = [...totalsMap]
    .map(([category, durationMs]) => ({ category, durationMs }))
    .sort((a, b) => b.durationMs - a.durationMs)

  // Non-sleep waking segments for physiological wake/sleep boundary
  const waking = segs.filter((s) => s.category !== 'sleep')
  return {
    date,
    dayStartAt: dayStart,
    dayEndAt: dayEnd,
    segments: all,
    totals,
    topItems: [...itemsMap.values()].sort((a, b) => b.durationMs - a.durationMs).slice(0, 8),
    firstActiveAt: waking.length ? waking[0].startedAt : null,
    lastActiveAt: waking.length ? Math.max(...waking.map((w) => w.endedAt)) : null,
    activeMs,
    lifeMs,
    offlineMs: offline.reduce((n, s) => n + s.durationMs, 0),
  }
}

function buildPlan(date: string): PlanResponse {
  const tl = buildTimeline(date)
  const weekTimelines: Timeline[] = []
  for (let i = 0; i < 7; i++) {
    weekTimelines.push(buildTimeline(shiftDate(date, -i)))
  }

  let todayInvestedMs = 0
  let todayDriftMs = 0
  for (const s of tl.segments) {
    if (s.kind === 'offline') continue
    if (s.taskId) {
      todayInvestedMs += s.durationMs
    } else if (s.category === 'leisure' || s.category === 'social') {
      todayDriftMs += s.durationMs
    }
  }

  const tasks: PlanTaskView[] = [...planTasks]
    .sort((a, b) => a.sortOrder - b.sortOrder)
    .map((t) => {
      const todaySegs = tl.segments.filter((s) => s.kind !== 'offline' && s.taskId === t.id)
      const todayMs = todaySegs.reduce((acc, s) => acc + s.durationMs, 0)
      const weekMs = weekTimelines.reduce(
        (acc, w) =>
          acc + w.segments.filter((s) => s.kind !== 'offline' && s.taskId === t.id).reduce((n, s) => n + s.durationMs, 0),
        0,
      )
      return {
        ...t,
        todayMs,
        weekMs,
        segmentsToday: todaySegs.length,
      }
    })

  const todayPlannedMs = tasks
    .filter((t) => t.status === 'active')
    .reduce((acc, t) => acc + t.targetDailyMin * MIN, 0)

  return {
    date,
    plan: activePlan,
    tasks,
    todayPlannedMs,
    todayInvestedMs,
    todayDriftMs,
  }
}

function buildStatus(): Status {
  if (pausedUntil !== null && pausedUntil !== -1 && pausedUntil <= Date.now()) pausedUntil = null
  const paused = pausedUntil !== null
  const tl = buildTimeline(todayKey())
  const last = [...tl.segments].reverse().find((s) => s.kind === 'activity')
  return {
    version: '0.2.0-mock',
    device: { id: 'dev-mock', name: settings.deviceName, platform: LINUX },
    collector: { name: 'hyprland', state: paused ? 'paused' : 'running', detail: '' },
    presence: paused ? 'idle' : 'active',
    pausedUntil,
    current:
      !paused && last
        ? { app: last.app, title: last.title, label: last.label, category: last.category, startedAt: last.startedAt }
        : null,
    ai: { configured: settings.ai.hasKey, model: settings.ai.hasKey ? settings.ai.model : '' },
  }
}

function templateReview(date: string): Review {
  const tl = buildTimeline(date)
  const pl = buildPlan(date)
  const taskLines = pl.tasks.map(
    (t) => `- **[${t.code}] ${t.title}**：今日实投 **${formatDuration(t.todayMs)}** / 目标 ${t.targetDailyMin} 分（近7日 ${formatDuration(t.weekMs)}）`,
  )
  const content = [
    `## ${date} 阶段执行对账`,
    '',
    `### 核心真相`,
    `- 生理作息：**${formatClock(tl.firstActiveAt)}** 晨起 → **${formatClock(tl.lastActiveAt)}** 最后活跃。`,
    `- 计划实投：**${formatDuration(pl.todayInvestedMs)}** / 目标 ${formatDuration(pl.todayPlannedMs)}。`,
    `- 舒适圈偏航：**${formatDuration(pl.todayDriftMs)}**（未绑定计划的娱乐与社交）。`,
    '',
    `### 子任务推进`,
    ...(taskLines.length ? taskLines : ['- 尚未拆解阶段子任务']),
    '',
    `### 导师点破与校准`,
    pl.todayDriftMs >= 45 * MIN
      ? `- **戒律偏航**：你写下的戒律是「${pl.plan?.guardrail ?? '严控碎片娱乐'}」，但今日在未绑定娱乐/社交上滑走了 **${formatDuration(pl.todayDriftMs)}**（午后抖音连续停留 48 分钟）。这不是休息，是用低门槛刺激逃避硬骨头。`
      : `- **节奏稳健**：未绑定偏航控制在 ${formatDuration(pl.todayDriftMs)}，主线专注块保持了高连续度。`,
    `- **下一步行动**：立刻补齐滞后子任务的 40 分钟整块投入，晚间按时出门完成有氧跑并在 23:30 前合盖。`,
  ].join('\n')
  return { content, model: settings.ai.hasKey ? settings.ai.model : 'template', createdAt: Date.now() }
}

const NOTE_KEYWORDS: [RegExp, string][] = [
  [/吃|饭|面|餐/, 'meal'],
  [/跑|健身|运动|球/, 'exercise'],
  [/睡/, 'sleep'],
  [/读|书|论文/, 'reading'],
  [/地铁|通勤|出门/, 'commute'],
  [/休|眯/, 'rest'],
]

const delay = <T>(v: T, ms = 120): Promise<T> => new Promise((r) => setTimeout(() => r(structuredClone(v)), ms))

export function createMockApi(): Api {
  return {
    dismissMuseReply: () => delay({ ok: true }),
    status: () => delay(buildStatus(), 60),
    timeline: (date) => delay(buildTimeline(date)),
    bindTimeline: (input) => {
      if (input.kind === 'life' && input.id) {
        const e = lifeEntries.get(input.id)
        if (e) e.taskId = input.taskId
        return delay({ ok: true, updated: e ? 1 : 0 })
      }
      if (input.id) {
        if (input.taskId) explicitSpanTasks.set(input.id, input.taskId)
        else explicitSpanTasks.delete(input.id)
        return delay({ ok: true, updated: 1 })
      }
      return delay({ ok: true, updated: 1 })
    },
    plan: (date) => delay(buildPlan(date)),
    savePlan: (input, date) => {
      activePlan = { id: 'plan-q4', title: input.title, guardrail: input.guardrail }
      return delay(buildPlan(date ?? todayKey()))
    },
    importPlan: (_input) => delay(buildPlan(todayKey())),
    createPlanTask: (input) => {
      const code = input.code?.trim() || `T${planTasks.length + 1}`
      const t: StoredTask = {
        id: nextId('task'),
        planId: activePlan.id,
        code,
        title: input.title.trim(),
        targetDailyMin: input.targetDailyMin ?? 60,
        matchPattern: input.matchPattern?.trim() ?? '',
        status: 'active',
        sortOrder: planTasks.length + 1,
      }
      planTasks.push(t)
      const pv = buildPlan(todayKey()).tasks.find((x) => x.id === t.id)!
      return delay(pv)
    },
    updatePlanTask: (id, patch) => {
      const t = planTasks.find((x) => x.id === id)
      if (!t) return Promise.reject(new ApiError(404, '子任务不存在'))
      Object.assign(t, patch)
      const pv = buildPlan(todayKey()).tasks.find((x) => x.id === t.id)!
      return delay(pv)
    },
    deletePlanTask: (id) => {
      const idx = planTasks.findIndex((x) => x.id === id)
      if (idx >= 0) planTasks.splice(idx, 1)
      return delay(undefined)
    },
    createLifeEntry: (input) => {
      if (input.endedAt <= input.startedAt) return Promise.reject(new ApiError(400, '结束时间必须晚于开始时间'))
      const e: LifeEntry = { id: nextId('life'), source: 'manual', ...input }
      lifeEntries.set(e.id, e)
      return delay(e)
    },
    updateLifeEntry: (id, patch) => {
      const e = lifeEntries.get(id)
      if (!e) return Promise.reject(new ApiError(404, '记录不存在'))
      Object.assign(e, patch)
      return delay(e)
    },
    deleteLifeEntry: (id) => {
      lifeEntries.delete(id)
      return delay(undefined)
    },
    rules: () => delay({ rules: userRules, builtin: builtinRules }),
    createRule: (input) => {
      if (!input.pattern.trim()) return Promise.reject(new ApiError(400, '匹配内容不能为空'))
      const r: Rule = { id: nextId('rule'), ...input }
      userRules.push(r)
      return delay(r)
    },
    deleteRule: (id) => {
      const i = userRules.findIndex((r) => r.id === id)
      if (i >= 0) userRules.splice(i, 1)
      return delay(undefined)
    },
    pause: (minutes) => {
      pausedUntil = minutes === 0 ? -1 : Date.now() + minutes * MIN
      return delay(buildStatus())
    },
    resume: () => {
      pausedUntil = null
      return delay(buildStatus())
    },
    settings: () => delay(settings),
    saveSettings: (s) => {
      if (s.ai) {
        settings.ai.baseUrl = s.ai.baseUrl
        settings.ai.model = s.ai.model
        settings.ai.sendRawTitles = s.ai.sendRawTitles
        if (s.ai.apiKey !== undefined) settings.ai.hasKey = s.ai.apiKey !== ''
      }
      if (s.offlineGapMinutes !== undefined) settings.offlineGapMinutes = s.offlineGapMinutes
      if (s.deviceName !== undefined) settings.deviceName = s.deviceName
      if (s.lanSyncEnabled !== undefined) settings.lanSyncEnabled = s.lanSyncEnabled
      return delay(settings)
    },
    review: (date) => delay(reviews.get(date) ?? null),
    generateReview: (date) => {
      const r = templateReview(date)
      reviews.set(date, r)
      return delay(r, 320)
    },
    chat: (messages) => {
      const pl = buildPlan(todayKey())
      const last = messages[messages.length - 1]?.content ?? ''
      const reply = `针对「${last}」的对账：\n\n今日阶段计划已实投 **${formatDuration(pl.todayInvestedMs)}**（目标 ${formatDuration(pl.todayPlannedMs)}），舒适圈未绑定偏航 **${formatDuration(pl.todayDriftMs)}**。\n\n把下一段 45 分钟锁死在滞后子任务上，不要靠零散刷屏缓解焦虑。`
      return delay({ reply, model: settings.ai.hasKey ? settings.ai.model : 'template' }, 280)
    },
    note: (text, atMs, explicitTaskId) => {
      const end = atMs ?? Date.now()
      const category = NOTE_KEYWORDS.find(([re]) => re.test(text))?.[1] ?? 'other'
      let detectedTask = explicitTaskId ?? ''
      if (!detectedTask) {
        for (const t of planTasks) {
          if (text.toUpperCase().includes(t.code.toUpperCase()) || text.includes(t.title)) {
            detectedTask = t.id
            break
          }
        }
      }
      const cleanTitle = text.replace(/#?T\d+/gi, '').trim().slice(0, 28) || text.slice(0, 28)
      const e: LifeEntry = {
        id: nextId('life'),
        startedAt: end - 30 * MIN,
        endedAt: end,
        category,
        title: cleanTitle,
        note: text,
        source: 'assistant',
        taskId: detectedTask,
      }
      lifeEntries.set(e.id, e)
      return delay({ entry: e, parsed: false })
    },
    testAssistant: (input) => {
      const key = input?.apiKey ?? (settings.ai.hasKey ? 'stored' : '')
      if (!key) {
        return Promise.reject(new ApiError(400, '尚未填写 API Key，请先输入密钥再测试连接'))
      }
      return delay({
        ok: true,
        model: input?.model || settings.ai.model || 'deepseek-chat',
        latencyMs: 142,
        reply: 'OK',
      })
    },
    trends: (days) => {
      const t = todayKey()
      const out: TrendDay[] = []
      for (let i = days - 1; i >= 0; i--) {
        const date = shiftDate(t, -i)
        const tl = buildTimeline(date)
        out.push({
          date,
          dayStartAt: tl.dayStartAt,
          isToday: i === 0,
          totals: tl.totals,
          firstActiveAt: tl.firstActiveAt,
          lastActiveAt: tl.lastActiveAt,
          activeMs: tl.activeMs,
        })
      }
      return delay({ days: out })
    },
    devices: () =>
      delay({
        lanSyncEnabled: !!settings.lanSyncEnabled,
        cloudMode: false,
        lanUrls: ['http://192.168.1.100:7468'],
        devices: [
          { id: 'self', name: settings.deviceName, platform: 'linux_hyprland', isSelf: true, createdAt: Date.now() - 86400_000, lastSeenAt: Date.now() },
        ],
      }),
    syncNow: () => delay({ ok: true, pushed: 0, pulled: 0 }),
    syncLogin: () => delay({ ok: true, pushed: 0, pulled: 0, host: 'cloud' }),
    login: () => delay({ ok: true }),
    createDevice: (input) => {
      const token = 'hg_mock_' + Math.random().toString(16).slice(2)
      const id = nextId('dev')
      settings.lanSyncEnabled = true
      return delay({
        device: { id, name: input.name, platform: input.platform },
        token,
        lanUrls: ['http://192.168.1.100:7468'],
        pairingPayload: JSON.stringify({
          v: 1,
          url: 'http://192.168.1.100:7468',
          urls: ['http://192.168.1.100:7468'],
          token,
          deviceId: id,
          deviceName: input.name,
          platform: input.platform,
          hostName: settings.deviceName,
        }),
      })
    },
    deleteDevice: () => delay(undefined),
    orbit: (date) =>
      delay({
        date,
        wakeClock: '08:12',
        lastActiveClock: '22:45',
        anchors: [
          { id: 'a-wake', kind: 'rhythm', title: '起床目标', timeOfDay: '08:00', weekday: -1, pinned: true, scores: [], updatedAt: Date.now(), actualClock: '08:12' },
          { id: 'a-rec', kind: 'rhythm', title: '晚间对账', timeOfDay: '23:30', weekday: -1, pinned: true, scores: [], updatedAt: Date.now(), actualClock: '22:45' },
        ],
        dailyBlocks: [],
        weekRhythm: [],
        changeNotes: [],
        pendingProposals: [],
      }),
    planDay: (date) =>
      delay({
        id: nextId('prop'),
        author: 'builtin',
        summary: `已为 ${date ?? todayKey()} 生成 3 个弹性推进格草案`,
        ops: [],
        status: 'pending',
        createdAt: Date.now(),
        updatedAt: Date.now(),
      }),
    upsertDailyBlock: (input) =>
      delay({
        id: input.id ?? nextId('blk'),
        date: input.date,
        slot: (input.slot as 'morning') || 'morning',
        title: input.title,
        targetMin: input.targetMin ?? 30,
        status: (input.status as 'todo') || 'todo',
        source: 'user',
        sortOrder: 0,
        updatedAt: Date.now(),
        actualMin: 0,
      }),
    patchDailyBlock: (id, patch) =>
      delay({
        id,
        date: patch.date ?? todayKey(),
        slot: (patch.slot as 'morning') || 'morning',
        title: patch.title ?? '任务格',
        targetMin: patch.targetMin ?? 30,
        status: (patch.status as 'todo') || 'todo',
        source: 'user',
        sortOrder: 0,
        updatedAt: Date.now(),
        actualMin: 0,
      }),
    deleteDailyBlock: () => delay(undefined),
    createChangeNote: (input) =>
      delay({
        note: {
          id: nextId('cn'),
          content: input.content,
          affectedDates: input.affectedDates ?? [],
          status: 'open',
          createdAt: Date.now(),
          updatedAt: Date.now(),
        },
      }),
    applyProposal: (id) =>
      delay({ id, author: 'builtin', summary: '', ops: [], status: 'applied', createdAt: Date.now(), updatedAt: Date.now() }),
    rejectProposal: (id) =>
      delay({ id, author: 'builtin', summary: '', ops: [], status: 'rejected', createdAt: Date.now(), updatedAt: Date.now() }),
    say: (input) =>
      delay({
        intent: input.intent && input.intent !== 'auto' ? input.intent : 'note',
        message: '已记录',
      }),
    saveGuardrails: (input) =>
      delay({
        ok: true,
        driftLimitMin: input.driftLimitMin ?? 60,
        bedtime: input.bedtime ?? '00:00',
        proposalOwner: input.proposalOwner ?? 'muse_first',
      }),
    upsertAnchor: (input) =>
      delay({
        id: input.id ?? nextId('anc'),
        kind: input.kind,
        title: input.title,
        timeOfDay: input.timeOfDay,
        date: input.date,
        weekday: input.weekday ?? -1,
        pinned: input.pinned ?? true,
        scores: [],
        updatedAt: Date.now(),
      }),
    deleteAnchor: () => delay(undefined),
    addAnchorScore: (id, input) =>
      delay({
        id,
        kind: 'event',
        title: '阶段验收',
        timeOfDay: '09:00',
        weekday: 0,
        pinned: true,
        scores: [{ date: input.date ?? todayKey(), score: input.score, detail: input.detail, createdAt: Date.now() }],
        updatedAt: Date.now(),
      }),
    generateGoalBlueprint: () => delay({ message: '已生成蓝图草案' }),
    clearGoals: () => delay({ ok: true, cleared: { stagePlans: 0, planTasks: 0, dailyBlocks: 0, proposals: 0, changeNotes: 0, eventAnchors: 0 } }),
    classifyAI: () => delay({ classified: [], totalUpdatedSpans: 0, usedAi: false }),
  }
}
