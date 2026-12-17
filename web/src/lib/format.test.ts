import { describe, expect, it } from 'vitest'
import {
  dayBounds,
  formatDateLabel,
  formatShortDate,
  parseDateKey,
  relativeDayName,
  shiftDate,
  toDateKey,
} from './date'
import {
  clockToMs,
  formatClock,
  formatDuration,
  formatDurationShort,
  formatRange,
  minutesOfDay,
} from './format'

describe('format utils', () => {
  it('formats durations in human Chinese', () => {
    expect(formatDuration(0)).toBe('不到 1 分')
    expect(formatDuration(29_000)).toBe('不到 1 分')
    expect(formatDuration(NaN)).toBe('不到 1 分')
    expect(formatDuration(60_000)).toBe('1 分')
    expect(formatDuration(45 * 60_000)).toBe('45 分')
    expect(formatDuration(120 * 60_000)).toBe('2 小时')
    expect(formatDuration(75 * 60_000)).toBe('1 小时 15 分')
  })

  it('formats compact durations', () => {
    expect(formatDurationShort(10_000)).toBe('<1m')
    expect(formatDurationShort(45 * 60_000)).toBe('45m')
    expect(formatDurationShort(120 * 60_000)).toBe('2h')
    expect(formatDurationShort(75 * 60_000)).toBe('1h15m')
  })

  it('formats clocks, ranges, and parses HH:mm', () => {
    expect(formatClock(null)).toBe('--:--')
    expect(formatClock(undefined)).toBe('--:--')
    const [dayStart] = dayBounds('2026-12-17')
    const t1 = clockToMs(dayStart, '09:05')!
    const t2 = clockToMs(dayStart, '10:20')!
    expect(formatClock(t1)).toBe('09:05')
    expect(formatRange(t1, t2)).toBe('09:05 – 10:20')
    expect(minutesOfDay(t1)).toBe(9 * 60 + 5)

    expect(clockToMs(dayStart, '25:00')).toBeNull()
    expect(clockToMs(dayStart, '24:01')).toBeNull()
    expect(clockToMs(dayStart, 'bad')).toBeNull()
  })
})

describe('date utils', () => {
  it('shifts dates across month and year boundaries', () => {
    expect(shiftDate('2026-12-31', 1)).toBe('2027-01-01')
    expect(shiftDate('2026-03-01', -1)).toBe('2026-02-28')
    expect(toDateKey(parseDateKey('2026-12-17'))).toBe('2026-12-17')
  })

  it('computes dayBounds covering one local calendar day', () => {
    const [start, end] = dayBounds('2026-12-17')
    expect(end - start).toBe(24 * 60 * 60 * 1000)
    expect(toDateKey(new Date(start))).toBe('2026-12-17')
    expect(toDateKey(new Date(end))).toBe('2026-12-18')
  })

  it('formats date labels and relative day names', () => {
    expect(formatDateLabel('2026-12-17')).toBe('12月17日 周四')
    expect(formatShortDate('2026-12-17')).toBe('12/17')
    const now = new Date(2026, 11, 17, 15, 0)
    expect(relativeDayName('2026-12-17', now)).toBe('今天')
    expect(relativeDayName('2026-12-16', now)).toBe('昨天')
    expect(relativeDayName('2026-12-15', now)).toBe('前天')
    expect(relativeDayName('2026-12-10', now)).toBeNull()
  })
})
