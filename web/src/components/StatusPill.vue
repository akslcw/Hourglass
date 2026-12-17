<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import type { Status } from '../api/types'
import { formatClock } from '../lib/format'

const props = defineProps<{
  status: Status | null
  busy?: boolean
  unreachable?: boolean
}>()

const emit = defineEmits<{
  pause: [minutes: number]
  resume: []
}>()

const open = ref(false)
const rootEl = ref<HTMLElement | null>(null)

type PillTone = 'ok' | 'paused' | 'idle' | 'warn'

const stateInfo = computed<{ label: string; tone: PillTone; detail: string }>(() => {
  if (props.unreachable || !props.status) {
    return { label: '采集不可用', tone: 'warn', detail: '未连接到本地引擎' }
  }
  const s = props.status
  if (s.collector.state === 'unavailable') {
    return {
      label: '采集不可用',
      tone: 'warn',
      detail: s.collector.detail || '当前环境无法读取窗口状态',
    }
  }
  if (s.collector.state === 'paused') {
    const until =
      s.pausedUntil === -1
        ? '直到手动恢复'
        : s.pausedUntil
          ? `至 ${formatClock(s.pausedUntil)}`
          : '已暂停'
    return { label: '已暂停', tone: 'paused', detail: until }
  }
  if (s.presence === 'idle') {
    return { label: '闲置', tone: 'idle', detail: '当前未检测到屏幕活动' }
  }
  return {
    label: '采集中',
    tone: 'ok',
    detail: s.current ? `正在使用：${s.current.label || s.current.app}` : '正常运行中',
  }
})

const isPaused = computed(() => props.status?.collector.state === 'paused')

function toggle() {
  open.value = !open.value
}

function choosePause(minutes: number) {
  open.value = false
  emit('pause', minutes)
}

function chooseResume() {
  open.value = false
  emit('resume')
}

function onDocClick(e: MouseEvent) {
  if (!open.value) return
  if (rootEl.value && !rootEl.value.contains(e.target as Node)) {
    open.value = false
  }
}

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') open.value = false
}

onMounted(() => {
  document.addEventListener('click', onDocClick)
  document.addEventListener('keydown', onKey)
})

onUnmounted(() => {
  document.removeEventListener('click', onDocClick)
  document.removeEventListener('keydown', onKey)
})
</script>

<template>
  <div ref="rootEl" class="status-wrap">
    <button
      type="button"
      class="status-pill"
      :class="`tone-${stateInfo.tone}`"
      :aria-expanded="open"
      aria-haspopup="menu"
      :disabled="busy"
      @click="toggle"
    >
      <span class="status-dot" :class="{ pulse: stateInfo.tone === 'ok' }" aria-hidden="true"></span>
      <span class="status-text">{{ stateInfo.label }}</span>
      <svg class="chevron" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true">
        <path d="M3 4.5 6 7.5 9 4.5" stroke-linecap="round" stroke-linejoin="round" />
      </svg>
    </button>

    <div v-if="open" class="status-menu" role="menu">
      <div class="menu-meta">
        <div class="menu-detail">{{ stateInfo.detail }}</div>
        <div v-if="status" class="menu-sub">
          {{ status.device.name }} · {{ status.collector.name }}
        </div>
      </div>

      <div class="menu-divider"></div>

      <button v-if="isPaused" type="button" class="menu-item menu-item-primary" role="menuitem" @click="chooseResume">
        恢复采集
      </button>

      <button type="button" class="menu-item" role="menuitem" @click="choosePause(30)">
        暂停 30 分钟
      </button>
      <button type="button" class="menu-item" role="menuitem" @click="choosePause(60)">
        暂停 1 小时
      </button>
      <button type="button" class="menu-item" role="menuitem" @click="choosePause(0)">
        暂停直到恢复
      </button>
    </div>
  </div>
</template>

<style scoped>
.status-wrap {
  position: relative;
}

.status-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 5px 11px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border);
  background: var(--surface);
  font-size: 13px;
  font-weight: 500;
  color: var(--ink);
  transition: background-color 0.15s ease, border-color 0.15s ease;
}

.status-pill:hover {
  background: var(--surface-hover);
  border-color: var(--border-strong);
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.tone-ok .status-dot {
  background: var(--ok);
}

.tone-ok .status-dot.pulse {
  box-shadow: 0 0 0 3px var(--ok-soft);
}

.tone-paused .status-dot {
  background: var(--warn);
}

.tone-idle .status-dot {
  background: var(--ink-faint);
}

.tone-warn .status-dot {
  background: var(--danger);
}

.chevron {
  width: 11px;
  height: 11px;
  color: var(--ink-muted);
}

.status-menu {
  position: absolute;
  right: 0;
  top: calc(100% + 6px);
  width: 210px;
  padding: 6px;
  border-radius: var(--radius-md);
  border: 1px solid var(--border);
  background: var(--surface-elevated);
  box-shadow: var(--shadow-md);
  z-index: 40;
}

.menu-meta {
  padding: 6px 8px 8px;
}

.menu-detail {
  font-size: 12.5px;
  color: var(--ink);
  line-height: 1.4;
}

.menu-sub {
  margin-top: 2px;
  font-size: 11.5px;
  color: var(--ink-muted);
}

.menu-divider {
  height: 1px;
  background: var(--border);
  margin: 4px 0;
}

.menu-item {
  width: 100%;
  text-align: left;
  padding: 7px 9px;
  border: 0;
  border-radius: 7px;
  background: transparent;
  font-size: 13px;
  color: var(--ink);
  transition: background-color 0.12s ease;
}

.menu-item:hover {
  background: var(--surface-subtle);
}

.menu-item-primary {
  color: var(--ok);
  font-weight: 600;
}
</style>
