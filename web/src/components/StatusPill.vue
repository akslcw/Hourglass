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
    return { label: '采集不可用', tone: 'warn', detail: '未连接到本地引擎（执行 hourglass run 启动）' }
  }
  const s = props.status
  if (s.collector.state === 'unavailable') {
    return {
      label: '采集不可用',
      tone: 'warn',
      detail: s.collector.detail || '当前桌面环境未启用窗口事件源',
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
    return { label: '闲置', tone: 'idle', detail: '当前未检测到输入与窗口切换' }
  }
  return {
    label: '采集中',
    tone: 'ok',
    detail: s.current ? `焦点：${s.current.label || s.current.app}` : '事件监听运行中',
  }
})

const isPaused = computed(() => props.status?.collector.state === 'paused')
const actionsDisabled = computed(() => Boolean(props.unreachable || !props.status))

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
      <span class="status-dot" aria-hidden="true"></span>
      <span class="status-text">{{ stateInfo.label }}</span>
      <svg class="chevron" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
        <path d="M3 4.5 6 7.5 9 4.5" stroke-linecap="round" stroke-linejoin="round" />
      </svg>
    </button>

    <div v-if="open" class="status-menu" role="menu">
      <div class="menu-meta">
        <div class="menu-detail">{{ stateInfo.detail }}</div>
        <div v-if="status" class="menu-sub">
          {{ status.device.name }} · {{ status.collector.name }}
        </div>
        <div class="privacy-pledge">
          本地优先：不截屏、不录键击，自动跳过无痕与密码窗口。
        </div>
      </div>

      <div class="menu-divider"></div>

      <button
        v-if="isPaused"
        type="button"
        class="menu-item menu-item-primary"
        role="menuitem"
        :disabled="actionsDisabled"
        @click="chooseResume"
      >
        恢复采集
      </button>

      <button type="button" class="menu-item" role="menuitem" :disabled="actionsDisabled" @click="choosePause(30)">
        暂停 30 分钟
      </button>
      <button type="button" class="menu-item" role="menuitem" :disabled="actionsDisabled" @click="choosePause(60)">
        暂停 1 小时
      </button>
      <button type="button" class="menu-item" role="menuitem" :disabled="actionsDisabled" @click="choosePause(0)">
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
  gap: 6px;
  min-height: 28px;
  padding: 3px 9px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  font-size: 12px;
  font-weight: 700;
  color: var(--ink);
}

.status-pill:hover:not(:disabled) {
  background: var(--surface-hover);
  border-color: var(--ink);
}

.status-dot {
  width: 7px;
  height: 7px;
  border-radius: 1px;
  flex-shrink: 0;
}

.tone-ok .status-dot {
  background: var(--ok);
}

.tone-paused .status-dot {
  background: var(--warn);
}

.tone-idle .status-dot {
  background: var(--ink-muted);
}

.tone-warn .status-dot {
  background: var(--accent);
}

.chevron {
  width: 11px;
  height: 11px;
  color: var(--ink-muted);
}

.status-menu {
  position: absolute;
  right: 0;
  top: calc(100% + 4px);
  width: 240px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--ink);
  background: var(--surface-elevated);
  box-shadow: var(--shadow-menu);
  z-index: 50;
}

.menu-meta {
  padding: 8px 10px;
  background: var(--surface-subtle);
}

.menu-detail {
  font-size: 12.5px;
  font-weight: 700;
  color: var(--ink);
}

.menu-sub {
  margin-top: 2px;
  font-size: 11.5px;
  color: var(--ink-muted);
}

.privacy-pledge {
  margin-top: 6px;
  padding-top: 6px;
  border-top: 1px dashed var(--border);
  font-size: 11.5px;
  line-height: 1.45;
  color: var(--ink-secondary);
}

.menu-divider {
  height: 1px;
  background: var(--border);
}

.menu-item {
  width: 100%;
  text-align: left;
  min-height: 32px;
  padding: 6px 10px;
  border: 0;
  border-bottom: 1px solid var(--border-subtle);
  background: transparent;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink);
}

.menu-item:last-child {
  border-bottom: 0;
}

.menu-item:hover:not(:disabled) {
  background: var(--surface-hover);
}

.menu-item-primary {
  color: var(--ok-text);
  font-weight: 700;
}

@media (max-width: 768px) {
  .status-pill {
    min-height: 44px;
    padding: 4px 10px;
  }

  .menu-item {
    min-height: 44px;
  }
}
</style>
