/** Date helpers. Dates (`YYYY-MM-DD`) are interpreted in the browser's local timezone.
 * Physiological day rollover is 04:00 local time (matching core DayRolloverHour = 4). */

export const DAY_ROLLOVER_HOUR = 4

const pad = (n: number) => String(n).padStart(2, '0')

export function toDateKey(d: Date): string {
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
}

/** Physiological date key: timestamps before 04:00 local belong to the previous date. */
export function physiologicalDateKey(now: Date = new Date()): string {
  const d = new Date(now)
  if (d.getHours() < DAY_ROLLOVER_HOUR) {
    d.setDate(d.getDate() - 1)
  }
  return toDateKey(d)
}

export function todayKey(now: Date = new Date()): string {
  return physiologicalDateKey(now)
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

/** [start, end) of a local calendar day (00:00 -> 24:00) in epoch ms. */
export function dayBounds(key: string): [number, number] {
  const start = parseDateKey(key)
  const end = new Date(start)
  end.setDate(end.getDate() + 1)
  return [start.getTime(), end.getTime()]
}

/** [start, end) of a physiological day (04:00 -> next day 04:00) in epoch ms. */
export function physiologicalDayBounds(key: string): [number, number] {
  const start = parseDateKey(key)
  start.setHours(DAY_ROLLOVER_HOUR, 0, 0, 0)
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
