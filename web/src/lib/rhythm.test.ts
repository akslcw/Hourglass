import { describe, expect, it } from 'vitest'
import type { Segment } from '../api/types'
import { dayBounds } from './date'
import { hourTicks, nowPosition, segmentsToBlocks } from './rhythm'

const HOUR = 3_600_000

function makeSeg(id: string, startedAt: number, endedAt: number, kind: Segment['kind'] = 'activity'): Segment {
  return {
    id,
    kind,
    startedAt,
    endedAt,
    durationMs: endedAt - startedAt,
    category: 'work',
    label: 'Work',
    app: 'code',
    title: '',
    project: '',
    site: '',
    devicePlatform: 'linux_hyprland',
    fragments: 1,
    suggestion: null,
  }
}

describe('rhythm bar math', () => {
  it('maps segments into percentage blocks and clips to day boundaries', () => {
    const [dayStart, dayEnd] = dayBounds('2026-12-17')
    const segments = [
      // crosses midnight before dayStart
      makeSeg('a', dayStart - 2 * HOUR, dayStart + 6 * HOUR),
      // inside day: 12:00 - 18:00 (25% width starting at 50%)
      makeSeg('b', dayStart + 12 * HOUR, dayStart + 18 * HOUR, 'offline'),
      // entirely outside day -> dropped
      makeSeg('c', dayEnd + HOUR, dayEnd + 2 * HOUR),
      // zero duration -> dropped
      makeSeg('d', dayStart + 8 * HOUR, dayStart + 8 * HOUR),
    ]

    const blocks = segmentsToBlocks(segments, dayStart, dayEnd)
    expect(blocks).toHaveLength(2)
    expect(blocks[0].id).toBe('a')
    expect(blocks[0].left).toBeCloseTo(0, 5)
    expect(blocks[0].width).toBeCloseTo(25, 5)

    expect(blocks[1].id).toBe('b')
    expect(blocks[1].kind).toBe('offline')
    expect(blocks[1].left).toBeCloseTo(50, 5)
    expect(blocks[1].width).toBeCloseTo(25, 5)
  })

  it('computes nowPosition only inside the day', () => {
    const [dayStart, dayEnd] = dayBounds('2026-12-17')
    expect(nowPosition(dayStart - 1, dayStart, dayEnd)).toBeNull()
    expect(nowPosition(dayEnd, dayStart, dayEnd)).toBeNull()
    expect(nowPosition(dayStart + 12 * HOUR, dayStart, dayEnd)).toBeCloseTo(50, 5)
  })

  it('generates hour ticks spanning 0 to 24', () => {
    const [dayStart, dayEnd] = dayBounds('2026-12-17')
    const ticks = hourTicks(dayStart, dayEnd, 6)
    expect(ticks.map((t) => t.hour)).toEqual([0, 6, 12, 18, 24])
    expect(ticks[0].left).toBe(0)
    expect(ticks[2].left).toBeCloseTo(50, 5)
    expect(ticks[4].left).toBe(100)
  })
})
