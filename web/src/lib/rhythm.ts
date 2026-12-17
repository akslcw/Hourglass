import type { Segment } from '../api/types'

export interface RhythmBlock {
  id: string
  kind: Segment['kind']
  category: string
  /** percent of the day [0, 100] */
  left: number
  width: number
  startedAt: number
  endedAt: number
}

const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v))
const pad = (n: number) => String(n).padStart(2, '0')

/**
 * Map timeline segments onto a day bar. Segments are clipped to [dayStart, dayEnd);
 * segments entirely outside the day or with non-positive length are dropped.
 */
export function segmentsToBlocks(segments: Segment[], dayStart: number, dayEnd: number): RhythmBlock[] {
  const span = dayEnd - dayStart
  if (span <= 0) return []
  const out: RhythmBlock[] = []
  for (const s of segments) {
    const a = clamp(s.startedAt, dayStart, dayEnd)
    const b = clamp(s.endedAt, dayStart, dayEnd)
    if (b <= a) continue
    out.push({
      id: s.id,
      kind: s.kind,
      category: s.category,
      left: ((a - dayStart) / span) * 100,
      width: ((b - a) / span) * 100,
      startedAt: a,
      endedAt: b,
    })
  }
  return out
}

/** Position (percent) of `now` on the day bar, or null when outside the day. */
export function nowPosition(now: number, dayStart: number, dayEnd: number): number | null {
  if (now < dayStart || now >= dayEnd) return null
  return ((now - dayStart) / (dayEnd - dayStart)) * 100
}

/**
 * Hour ticks with percent offsets across [dayStart, dayEnd].
 * `hour` is offset hours `0..24` from `dayStart` (backward-compatible with unit tests),
 * while `clockLabel` is the actual wall-clock hour label (e.g. `04`, `08`, `12`, ..., `00`, `04`).
 */
export function hourTicks(
  dayStart: number,
  dayEnd: number,
  every = 4,
): { hour: number; clockHour: number; label: string; left: number }[] {
  const ticks: { hour: number; clockHour: number; label: string; left: number }[] = []
  const span = dayEnd - dayStart
  if (span <= 0) return ticks
  const startHour = new Date(dayStart).getHours()
  for (let h = 0; h <= 24; h += every) {
    const t = new Date(dayStart)
    t.setHours(startHour + h, 0, 0, 0)
    const ms = h === 24 ? dayEnd : t.getTime()
    const clockHour = (startHour + h) % 24
    const label = h === 24 && startHour !== 0 ? `+${pad(clockHour)}` : pad(clockHour)
    ticks.push({
      hour: h,
      clockHour,
      label,
      left: clamp(((ms - dayStart) / span) * 100, 0, 100),
    })
  }
  return ticks
}
