const pad = (n: number) => String(n).padStart(2, '0')

/**
 * Human Chinese duration: "1 小时 15 分", "45 分", "2 小时", "不到 1 分".
 * Rounds to the nearest minute.
 */
export function formatDuration(ms: number): string {
  if (!Number.isFinite(ms) || ms < 30_000) return '不到 1 分'
  const totalMin = Math.round(ms / 60_000)
  const h = Math.floor(totalMin / 60)
  const m = totalMin % 60
  if (h > 0 && m > 0) return `${h} 小时 ${m} 分`
  if (h > 0) return `${h} 小时`
  return `${m} 分`
}

/** Compact duration for tight spaces: "1h15m", "45m", "2h", "<1m". */
export function formatDurationShort(ms: number): string {
  if (!Number.isFinite(ms) || ms < 30_000) return '<1m'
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

/** Minutes since local midnight of the timestamp's own day. */
export function minutesOfDay(ms: number): number {
  const d = new Date(ms)
  return d.getHours() * 60 + d.getMinutes() + d.getSeconds() / 60
}

/** Parse "HH:mm" relative to a local day start; returns epoch ms or null. */
export function clockToMs(dayStart: number, hhmm: string): number | null {
  const m = /^(\d{1,2}):(\d{2})$/.exec(hhmm.trim())
  if (!m) return null
  const h = Number(m[1])
  const min = Number(m[2])
  if (h > 24 || min > 59 || (h === 24 && min > 0)) return null
  const d = new Date(dayStart)
  d.setHours(h, min, 0, 0)
  return d.getTime()
}
