import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import type { Segment } from '../api/types'
import OfflineCard from './OfflineCard.vue'

const createLifeEntryMock = vi.fn()

vi.mock('../api', () => ({
  api: {
    createLifeEntry: (...args: unknown[]) => createLifeEntryMock(...args),
  },
  errorMessage: (e: unknown) => (e instanceof Error ? e.message : String(e)),
  isUnreachable: () => false,
}))

const baseOfflineSegment: Segment = {
  id: 'offline-1000',
  kind: 'offline',
  startedAt: new Date(2026, 11, 17, 12, 0).getTime(),
  endedAt: new Date(2026, 11, 17, 13, 15).getTime(),
  durationMs: 75 * 60_000,
  category: 'other',
  label: '离开屏幕',
  app: '',
  title: '',
  project: '',
  site: '',
  devicePlatform: '',
  fragments: 1,
  suggestion: {
    category: 'meal',
    label: '午饭',
    reason: '午饭时间离开屏幕',
  },
}

describe('OfflineCard.vue', () => {
  beforeEach(() => {
    createLifeEntryMock.mockReset()
    createLifeEntryMock.mockResolvedValue({
      id: 'life-1',
      startedAt: baseOfflineSegment.startedAt,
      endedAt: baseOfflineSegment.endedAt,
      category: 'meal',
      title: '吃饭',
      note: '',
      source: 'manual',
    })
  })

  it('renders offline duration, quick-tag buttons, and creates a life entry on 1-tap click', async () => {
    const wrapper = mount(OfflineCard, { props: { segment: baseOfflineSegment } })

    expect(wrapper.text()).toContain('离开屏幕 1 小时 15 分')

    const restBtn = wrapper.findAll('.tag-btn').find((b) => b.text().includes('午休'))
    expect(restBtn).toBeDefined()
    await restBtn!.trigger('click')
    await flushPromises()

    expect(createLifeEntryMock).toHaveBeenCalledTimes(1)
    expect(createLifeEntryMock).toHaveBeenCalledWith({
      startedAt: baseOfflineSegment.startedAt,
      endedAt: baseOfflineSegment.endedAt,
      category: 'rest',
      title: '午休',
      note: '',
    })
    expect(wrapper.emitted('created')).toHaveLength(1)
  })

  it('shows highlighted suggestion and confirms it with one click', async () => {
    const wrapper = mount(OfflineCard, { props: { segment: baseOfflineSegment } })

    expect(wrapper.text()).toContain('可能是：午饭')
    expect(wrapper.text()).toContain('午饭时间离开屏幕')

    await wrapper.find('.suggestion-confirm').trigger('click')
    await flushPromises()

    expect(createLifeEntryMock).toHaveBeenCalledWith({
      startedAt: baseOfflineSegment.startedAt,
      endedAt: baseOfflineSegment.endedAt,
      category: 'meal',
      title: '午饭',
      note: '',
    })
    expect(wrapper.emitted('created')).toHaveLength(1)
  })
})
