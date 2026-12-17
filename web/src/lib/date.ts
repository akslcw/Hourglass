/** Date helpers. Dates (`YYYY-MM-DD`) are interpreted in the browser's local timezone,
 * which matches the engine's local timezone because both run on the same machine. */

const pad = (n: number) => String(n).padStart(2, '0')

export function toDateKey(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

export function todayKey(now: Date = new Date()): string {
  return toDateKey(now)
}

export function parseDateKey(key: string): Date {
  const [y, m, d] = key.split('-').map(Number)
  return new Date(y, (m || 1) - 1, d || 1)
}

export function shiftDate(key: string, days: number): string {
  const d = parseDateKey(key)
  d.setDate(d.getDate() + days)
  return toDateKey(d)
}

/** [start, end) of a local calendar day in epoch ms (handles DST days of 23/25 h). */
export function dayBounds(key: string): [number, number] {
  const start = parseDateKey(key)
  const end = new Date(start)
  end.setDate(end.getDate() + 1)
  return [start.getTime(), end.getTime()]
}

const WEEKDAYS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']

/** e.g. "12月17日 周四" */
export function formatDateLabel(key: string): string {
  const d = parseDateKey(key)
  return `${d.getMonth() + 1}月${d.getDate()}日 ${WEEKDAYS[d.getDay()]}`
}

/** "12/17" */
export function formatShortDate(key: string): string {
  const d = parseDateKey(key)
  return `${d.getMonth() + 1}/${d.getDate()}`
}

export function relativeDayName(key: string, now: Date = new Date()): string | null {
  const t = todayKey(now)
  if (key === t) return '今天'
  if (key === shiftDate(t, -1)) return '昨天'
  if (key === shiftDate(t, -2)) return '前天'
  return null
}
