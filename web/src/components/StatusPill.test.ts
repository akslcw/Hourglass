import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import type { Status } from '../api/types'
import StatusPill from './StatusPill.vue'

function makeStatus(overrides: Partial<Status> = {}): Status {
  return {
    version: '0.1.0',
    device: { id: 'd1', name: 'omarchy-laptop', platform: 'linux_hyprland' },
    collector: { name: 'hyprland', state: 'running', detail: '' },
    presence: 'active',
    pausedUntil: null,
    current: { app: 'code', title: 'main.go', label: 'WorkLens', category: 'work', startedAt: Date.now() },
    ai: { configured: false, model: '' },
    ...overrides,
  }
}

describe('StatusPill.vue', () => {
  it('renders correct state labels for running, idle, paused, and unavailable', () => {
    expect(mount(StatusPill, { props: { status: makeStatus() } }).find('.status-text').text()).toBe('采集中')

    expect(
      mount(StatusPill, { props: { status: makeStatus({ presence: 'idle' }) } })
        .find('.status-text')
        .text(),
    ).toBe('闲置')

    expect(
      mount(StatusPill, {
        props: {
          status: makeStatus({
            collector: { name: 'hyprland', state: 'paused', detail: '' },
            pausedUntil: -1,
          }),
        },
      })
        .find('.status-text')
        .text(),
    ).toBe('已暂停')

    expect(
      mount(StatusPill, {
        props: {
          status: makeStatus({
            collector: { name: 'hyprland', state: 'unavailable', detail: 'no socket' },
          }),
        },
      })
        .find('.status-text')
        .text(),
    ).toBe('采集不可用')
  })

  it('opens dropdown menu and emits pause/resume actions', async () => {
    const wrapper = mount(StatusPill, { props: { status: makeStatus() } })
    expect(wrapper.find('.status-menu').exists()).toBe(false)

    await wrapper.find('.status-pill').trigger('click')
    expect(wrapper.find('.status-menu').exists()).toBe(true)

    const items = wrapper.findAll('.menu-item')
    const pause30 = items.find((i) => i.text().includes('暂停 30 分钟'))
    expect(pause30).toBeDefined()
    await pause30!.trigger('click')

    expect(wrapper.emitted('pause')).toEqual([[30]])
    expect(wrapper.find('.status-menu').exists()).toBe(false)

    // Reopen and choose pause until resume (0)
    await wrapper.find('.status-pill').trigger('click')
    const pauseForever = wrapper.findAll('.menu-item').find((i) => i.text().includes('直到恢复'))
    await pauseForever!.trigger('click')
    expect(wrapper.emitted('pause')).toEqual([[30], [0]])
  })

  it('shows resume action when paused and emits resume', async () => {
    const wrapper = mount(StatusPill, {
      props: {
        status: makeStatus({
          collector: { name: 'hyprland', state: 'paused', detail: '' },
          pausedUntil: -1,
        }),
      },
    })

    await wrapper.find('.status-pill').trigger('click')
    const resumeBtn = wrapper.findAll('.menu-item').find((i) => i.text().includes('恢复'))
    expect(resumeBtn).toBeDefined()
    await resumeBtn!.trigger('click')
    expect(wrapper.emitted('resume')).toHaveLength(1)
  })
})
