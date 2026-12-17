import { DAY_ROLLOVER_HOUR } from './date'

const pad = (n: number) => String(n).padStart(2, '0')

/**
 * Human Chinese duration: "1 小时 15 分", "45 分", "2 小时", "不到 1 分".
 * Rounds to the nearest minute.
 */
export function formatDuration(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return '0 分'
  if (ms < 30_000) return '不到 1 分'
  const totalMin = Math.round(ms / 60_000)
  const h = Math.floor(totalMin / 60)
  const m = totalMin % 60
  if (h > 0 && m > 0) return `${h} 小时 ${m} 分`
  if (h > 0) return `${h} 小时`
  return `${m} 分`
}

/** Compact duration for high-density numeric cells: "0m", "1h15m", "45m", "2h", "<1m". */
export function formatDurationShort(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return '0m'
  if (ms < 30_000) return '<1m'
  const totalMin = Math.round(ms / 60_000)
  const h = Math.floor(totalMin / 60)
  const m = totalMin % 60
  if (h > 0 && m > 0) return `${h}h${m}m`
  if (h > 0) return `${h}h`
  return `${m}m`
}

/** Local wall-clock "HH:mm". */
export function formatClock(ms: number | null | undefined): string {
  if (ms === null || ms === undefined || !Number.isFinite(ms)) return '--:--'
  const d = new Date(ms)
  return `${pad(d.getHours())}:${pad(d.getMinutes())}`
}

/** "09:05 – 10:20" */
export function formatRange(start: number, end: number): string {
  return `${formatClock(start)} – ${formatClock(end)}`
}

/** Minutes since local midnight of the timestamp's own calendar day. */
export function minutesOfDay(ms: number): number {
  const d = new Date(ms)
  return d.getHours() * 60 + d.getMinutes() + d.getSeconds() / 60
}

/**
 * Minutes elapsed since physiological day start (04:00 local) in [0, 1440).
 * e.g. 07:30 -> 210, 23:30 -> 1170, 00:15 (late night) -> 1215!
 */
export function physiologicalMinutes(ms: number, rolloverHour = DAY_ROLLOVER_HOUR): number {
  const m = minutesOfDay(ms) - rolloverHour * 60
  return m < 0 ? m + 1440 : m
}

/** Convert physiological offset minutes [0, 1440] back to wall clock "HH:mm" (or "次日 HH:mm"). */
export function formatPhysiologicalOffset(offsetMin: number, withNextPrefix = false, rolloverHour = DAY_ROLLOVER_HOUR): string {
  const total = Math.round(offsetMin) + rolloverHour * 60
  const wrapped = total >= 1440
  const norm = ((total % 1440) + 1440) % 1440
  const h = Math.floor(norm / 60)
  const m = norm % 60
  const clock = `${pad(h)}:${pad(m)}`
  return wrapped && withNextPrefix ? `次日 ${clock}` : clock
}

/**
 * Parse "HH:mm" relative to a day start (`00:00` or physiological `04:00`).
 * If `dayStart` is at 04:00 and user enters `00:30` (< 04:00), places it on the next calendar morning (within that physiological day).
 */
export function clockToMs(dayStart: number, hhmm: string): number | null {
  const m = /^(\d{1,2}):(\d{2})$/.exec(hhmm.trim())
  if (!m) return null
  const h = Number(m[1])
  const min = Number(m[2])
  if (h > 24 || min > 59 || (h === 24 && min > 0)) return null
  const base = new Date(dayStart)
  const baseHour = base.getHours()
  const d = new Date(dayStart)
  if (baseHour === DAY_ROLLOVER_HOUR && h < DAY_ROLLOVER_HOUR) {
    d.setDate(d.getDate() + 1)
  }
  d.setHours(h, min, 0, 0)
  return d.getTime()
}
