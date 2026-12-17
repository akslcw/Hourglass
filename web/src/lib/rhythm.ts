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

/** Hour ticks with percent offsets; handles 23/25 h DST days by using real timestamps. */
export function hourTicks(dayStart: number, dayEnd: number, every = 3): { hour: number; left: number }[] {
  const ticks: { hour: number; left: number }[] = []
  const span = dayEnd - dayStart
  const d = new Date(dayStart)
  for (let h = 0; h <= 24; h += every) {
    const t = new Date(d)
    t.setHours(h, 0, 0, 0)
    const ms = h === 24 ? dayEnd : t.getTime()
    ticks.push({ hour: h, left: clamp(((ms - dayStart) / span) * 100, 0, 100) })
  }
  return ticks
}
