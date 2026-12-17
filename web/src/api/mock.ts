/**
 * In-memory mock engine for `VITE_MOCK=1` (npm run dev:mock). Mirrors docs/api.md
 * closely enough to exercise every screen: a realistic Chinese day, offline gaps with
 * suggestions, life entries (CRUD), rules, settings, template review/chat/notes, trends.
 */
import type {
  Api,
  CategoryTotal,
  LifeEntry,
  Review,
  Rule,
  Segment,
  Settings,
  Status,
  Timeline,
  TopItem,
  TrendDay,
} from './types'
import { ApiError } from './client'
import { dayBounds, shiftDate, todayKey } from '../lib/date'
import { formatClock, formatDuration } from '../lib/format'
import { categoryName } from '../categories'

interface ScriptItem {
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
}

const LINUX = 'linux_hyprland'
const PHONE = 'android_phone'
const TABLET = 'android_tablet'
const WIN = 'windows'

const DAY_SCRIPT: ScriptItem[] = [
  { from: '00:12', to: '00:48', category: 'leisure', label: '抖音', app: 'com.ss.android.ugc.aweme', title: '', site: '', device: PHONE, fragments: 2 },
  { from: '08:05', to: '08:22', category: 'social', label: '微信', app: 'wechat', title: '微信', device: LINUX },
  { from: '08:22', to: '08:55', category: 'study', label: '哔哩哔哩 · MIT 6.824', app: 'firefox', title: 'MIT 6.824 分布式系统 Lecture 3 GFS_哔哩哔哩_bilibili — Mozilla Firefox', site: '哔哩哔哩', device: LINUX },
  { from: '09:00', to: '10:15', category: 'work', label: 'WorkLens · 开发', app: 'code', title: 'timeline.go — WorkLens — Visual Studio Code', project: 'WorkLens', device: LINUX, fragments: 3 },
  { from: '10:15', to: '10:24', category: 'social', label: '微信', app: 'wechat', title: '微信', device: LINUX },
  { from: '10:24', to: '11:40', category: 'work', label: 'WorkLens · 开发', app: 'code', title: 'RhythmBar.vue — WorkLens — Visual Studio Code', project: 'WorkLens', device: LINUX, fragments: 4 },
  { from: '11:40', to: '11:58', category: 'work', label: '终端 · WorkLens', app: 'Alacritty', title: 'go test ./... — ~/Projects/WorkLens/core', project: 'WorkLens', device: LINUX },
  // 11:58 – 13:10 offline (lunch, untagged → suggestion)
  { from: '13:10', to: '13:32', category: 'leisure', label: '抖音', app: 'com.ss.android.ugc.aweme', title: '', device: PHONE, fragments: 3 },
  // 13:32 – 14:00 life: 午休
  { from: '14:00', to: '14:50', category: 'work', label: 'WorkLens · 开发', app: 'code', title: 'sync.go — WorkLens — Visual Studio Code', project: 'WorkLens', device: LINUX, fragments: 2 },
  { from: '14:50', to: '15:12', category: 'work', label: 'GitHub · Pull Requests', app: 'firefox', title: 'Pull requests · akslcw/WorkLens — Mozilla Firefox', site: 'GitHub', device: LINUX },
  { from: '15:12', to: '16:30', category: 'work', label: 'WorkLens · 开发', app: 'code', title: 'api.md — WorkLens — Visual Studio Code', project: 'WorkLens', device: LINUX, fragments: 5 },
  { from: '16:30', to: '16:44', category: 'social', label: '微信', app: 'wechat', title: '微信', device: LINUX, fragments: 2 },
  { from: '16:44', to: '17:30', category: 'work', label: '飞书文档 · 周报', app: 'Feishu.exe', title: '第 51 周周报 - 飞书云文档', device: WIN },
  // 17:30 – 18:40 offline (commute, no suggestion)
  // 18:40 – 19:30 life: 晚饭 (assistant)
  { from: '19:30', to: '20:40', category: 'leisure', label: '哔哩哔哩 · 番剧', app: 'tv.danmaku.bili', title: '', site: '哔哩哔哩', device: TABLET, fragments: 2 },
  { from: '20:40', to: '21:30', category: 'study', label: 'Go 官方文档', app: 'firefox', title: 'Effective Go - The Go Programming Language — Mozilla Firefox', site: 'go.dev', device: LINUX },
  { from: '21:30', to: '22:05', category: 'leisure', label: '网易云音乐', app: 'netease-cloud-music', title: '每日推荐 - 网易云音乐', device: LINUX },
  { from: '22:05', to: '23:20', category: 'leisure', label: '抖音', app: 'com.ss.android.ugc.aweme', title: '', device: PHONE, fragments: 6 },
]

const LIFE_SCRIPT: { from: string; to: string; category: string; title: string; note: string; source: LifeEntry['source'] }[] = [
  { from: '13:32', to: '14:00', category: 'rest', title: '午休', note: '', source: 'manual' },
  { from: '18:40', to: '19:30', category: 'meal', title: '晚饭', note: '和室友吃了火锅', source: 'assistant' },
]

const MIN = 60_000

function at(date: string, hhmm: string, jitterMin = 0): number {
  const [h, m] = hhmm.split(':').map(Number)
  const [start] = dayBounds(date)
  const d = new Date(start)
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
  // older days get a few minutes of jitter and drop some items so trends vary
  const isToday = date === todayKey()
  return DAY_SCRIPT.flatMap((item, i) => {
    const j = isToday ? 0 : ((h >> (i % 24)) % 21) - 10
    if (!isToday && ((h >> i) & 7) === 0 && item.category !== 'work') return []
    const startedAt = at(date, item.from, j > 0 ? j : 0)
    const endedAt = at(date, item.to, j < 0 ? j : 0)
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
      startedAt: at(date, l.from),
      endedAt: at(date, l.to),
      category: l.category,
      title: l.title,
      note: l.note,
      source: l.source,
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
  { id: 'b1', ruleType: 'privacy_app_only', matchField: 'app', pattern: 'keepassxc', category: 'tools', label: '密码管理器' },
  { id: 'b2', ruleType: 'privacy_skip', matchField: 'title', pattern: '无痕浏览', category: '', label: '' },
  { id: 'b3', ruleType: 'category', matchField: 'app', pattern: 'code', category: 'work', label: '' },
  { id: 'b4', ruleType: 'category', matchField: 'title', pattern: '抖音', category: 'leisure', label: '抖音' },
  { id: 'b5', ruleType: 'category', matchField: 'app', pattern: 'wechat', category: 'social', label: '微信' },
  { id: 'b6', ruleType: 'category', matchField: 'title', pattern: 'bilibili', category: 'leisure', label: '哔哩哔哩' },
]
const userRules: Rule[] = [
  { id: 'u1', ruleType: 'privacy_app_only', matchField: 'title', pattern: '招商银行', category: '', label: '' },
  { id: 'u2', ruleType: 'category', matchField: 'title', pattern: '6.824', category: 'study', label: '' },
]

const reviews = new Map<string, Review>()
let pausedUntil: number | null = null

function suggestionFor(start: number, end: number, date: string): Segment['suggestion'] {
  const dur = end - start
  if (dur >= 3 * 60 * MIN && start <= at(date, '04:00')) {
    return { category: 'sleep', label: '睡眠', reason: '夜间长时间离开屏幕' }
  }
  if (start >= at(date, '11:00') && end <= at(date, '14:00') && dur <= 120 * MIN) {
    return { category: 'meal', label: '午饭', reason: '午饭时间离开屏幕' }
  }
  return null
}

function buildTimeline(date: string): Timeline {
  seedLife(date)
  const [dayStart, dayEnd] = dayBounds(date)
  const now = Date.now()
  const limit = Math.min(dayEnd, now)
  const segs: Segment[] = []

  for (const a of activitiesFor(date)) {
    if (a.startedAt >= limit) continue
    const end = Math.min(a.endedAt, limit)
    const it = a.item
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
      suggestion: null,
    })
  }
  for (const e of lifeEntries.values()) {
    if (e.endedAt <= dayStart || e.startedAt >= dayEnd || e.startedAt >= now) continue
    segs.push({
      id: e.id,
      kind: 'life',
      startedAt: e.startedAt,
      endedAt: e.endedAt,
      durationMs: e.endedAt - e.startedAt,
      category: e.category,
      label: e.title || categoryName(e.category),
      app: '',
      title: e.title,
      project: '',
      site: '',
      devicePlatform: '',
      fragments: 1,
      suggestion: null,
      note: e.note,
    })
  }
  segs.sort((a, b) => a.startedAt - b.startedAt)

  // offline gaps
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
  const all = [...segs, ...offline].sort((a, b) => a.startedAt - b.startedAt)

  const totalsMap = new Map<string, number>()
  const itemsMap = new Map<string, TopItem>()
  let activeMs = 0
  for (const s of segs) {
    totalsMap.set(s.category, (totalsMap.get(s.category) ?? 0) + s.durationMs)
    const key = `${s.category}|${s.label}`
    const it = itemsMap.get(key) ?? { label: s.label, category: s.category, durationMs: 0 }
    it.durationMs += s.durationMs
    itemsMap.set(key, it)
    if (s.kind === 'activity') activeMs += s.durationMs
  }
  const totals: CategoryTotal[] = [...totalsMap].map(([category, durationMs]) => ({ category, durationMs })).sort((a, b) => b.durationMs - a.durationMs)
  const acts = segs.filter((s) => s.kind === 'activity')
  return {
    date,
    segments: all,
    totals,
    topItems: [...itemsMap.values()].sort((a, b) => b.durationMs - a.durationMs).slice(0, 8),
    firstActiveAt: acts.length ? acts[0].startedAt : null,
    lastActiveAt: acts.length ? Math.max(...acts.map((a) => a.endedAt)) : null,
    activeMs,
    offlineMs: offline.reduce((n, s) => n + s.durationMs, 0),
  }
}

function buildStatus(): Status {
  if (pausedUntil !== null && pausedUntil !== -1 && pausedUntil <= Date.now()) pausedUntil = null
  const paused = pausedUntil !== null
  const tl = buildTimeline(todayKey())
  const last = [...tl.segments].reverse().find((s) => s.kind === 'activity')
  const live = !paused && last && Date.now() - last.endedAt < 2 * MIN
  return {
    version: '0.1.0-mock',
    device: { id: 'dev-mock', name: settings.deviceName, platform: LINUX },
    collector: { name: 'hyprland', state: paused ? 'paused' : 'running', detail: '' },
    presence: live ? 'active' : 'idle',
    pausedUntil,
    current: live && last ? { app: last.app, title: last.title, label: last.label, category: last.category, startedAt: last.startedAt } : null,
    ai: { configured: settings.ai.hasKey, model: settings.ai.hasKey ? settings.ai.model : '' },
  }
}

function templateReview(date: string): Review {
  const tl = buildTimeline(date)
  const top = tl.totals.slice(0, 3).map((t) => `**${categoryName(t.category)}** ${formatDuration(t.durationMs)}`)
  const items = tl.topItems.slice(0, 5).map((t) => `- ${t.label}：${formatDuration(t.durationMs)}`)
  const content = [
    `## ${date} 复盘`,
    '',
    `今天屏幕活跃 **${formatDuration(tl.activeMs)}**，离开屏幕 ${formatDuration(tl.offlineMs)}。`,
    `第一次活跃在 ${formatClock(tl.firstActiveAt)}，最后一次在 ${formatClock(tl.lastActiveAt)}。`,
    '',
    '### 时间去哪了',
    '',
    top.length ? top.join('，') + '。' : '还没有记录。',
    '',
    '### 主要事项',
    '',
    ...(items.length ? items : ['- 暂无']),
    '',
    '### 小建议',
    '',
    '- 深夜刷短视频时间偏长，试试 23:00 后把手机放远一点。',
    '- 下午专注块不错，明天可以继续保持 90 分钟一段。',
  ].join('\n')
  return { content, model: settings.ai.hasKey ? settings.ai.model : 'template', createdAt: Date.now() }
}

const NOTE_KEYWORDS: [RegExp, string][] = [
  [/吃|饭/, 'meal'],
  [/跑|健身|运动/, 'exercise'],
  [/睡/, 'sleep'],
  [/读|书/, 'reading'],
  [/地铁|通勤|出门/, 'commute'],
]

const delay = <T>(v: T, ms = 160): Promise<T> => new Promise((r) => setTimeout(() => r(structuredClone(v)), ms))

export function createMockApi(): Api {
  return {
    status: () => delay(buildStatus(), 80),
    timeline: (date) => delay(buildTimeline(date)),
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
      settings.ai.baseUrl = s.ai.baseUrl
      settings.ai.model = s.ai.model
      settings.ai.sendRawTitles = s.ai.sendRawTitles
      if (s.ai.apiKey !== undefined) settings.ai.hasKey = s.ai.apiKey !== ''
      settings.offlineGapMinutes = s.offlineGapMinutes
      settings.deviceName = s.deviceName
      return delay(settings)
    },
    review: (date) => delay(reviews.get(date) ?? null),
    generateReview: (date) => {
      const r = templateReview(date)
      reviews.set(date, r)
      return delay(r, 600)
    },
    chat: (messages) => {
      const tl = buildTimeline(todayKey())
      const last = messages[messages.length - 1]?.content ?? ''
      const top = tl.totals[0]
      const reply = settings.ai.hasKey
        ? `（模拟回复）关于「${last}」：今天你在${top ? categoryName(top.category) : '各类事项'}上花得最多。`
        : `目前还没有配置 AI 模型，可以在「设置」里填写 OpenAI 兼容的接口地址和密钥。\n\n今天的速览：屏幕活跃 **${formatDuration(tl.activeMs)}**${top ? `，最多的是${categoryName(top.category)}（${formatDuration(top.durationMs)}）` : ''}。`
      return delay({ reply, model: settings.ai.hasKey ? settings.ai.model : 'template' }, 500)
    },
    note: (text, atMs) => {
      const end = atMs ?? Date.now()
      const category = NOTE_KEYWORDS.find(([re]) => re.test(text))?.[1] ?? 'other'
      const e: LifeEntry = {
        id: nextId('life'),
        startedAt: end - 30 * MIN,
        endedAt: end,
        category,
        title: text.slice(0, 24),
        note: text,
        source: 'assistant',
      }
      lifeEntries.set(e.id, e)
      return delay({ entry: e, parsed: false })
    },
    trends: (days) => {
      const t = todayKey()
      const out: TrendDay[] = []
      for (let i = days - 1; i >= 0; i--) {
        const date = shiftDate(t, -i)
        const tl = buildTimeline(date)
        out.push({ date, totals: tl.totals, firstActiveAt: tl.firstActiveAt, lastActiveAt: tl.lastActiveAt, activeMs: tl.activeMs })
      }
      return delay({ days: out })
    },
  }
}
