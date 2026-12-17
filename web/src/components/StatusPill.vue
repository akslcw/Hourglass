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
    return { label: '采集不可用', tone: 'warn', detail: s.collector.detail || '当前环境无法读取窗口' }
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
    return { label: '闲置', tone: 'idle', detail: '当前未检测到操作' }
  }
  return {
    label: '采集中',
    tone: 'ok',
    detail: s.current ? `正在使用 ${s.current.label || s.current.app}` : '后台静默记录中',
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
  if (open.value && rootEl.value && !rootEl.value.contains(e.target as Node)) open.value = false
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
    </button>

    <div v-if="open" class="status-menu" role="menu">
      <div class="menu-meta">
        <div class="menu-detail">{{ stateInfo.detail }}</div>
        <div class="menu-pledge">仅在本地记录，不截屏、不录键击，自动跳过无痕与密码窗口。</div>
      </div>

      <div class="menu-divider"></div>

      <button
        v-if="isPaused"
        type="button"
        class="menu-item menu-item-ok"
        role="menuitem"
        :disabled="actionsDisabled"
        @click="chooseResume"
      >
        恢复记录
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
  gap: 7px;
  min-height: 34px;
  padding: 0 12px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border);
  background: var(--surface);
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-secondary);
  transition: background-color 150ms ease;
}

.status-pill:hover:not(:disabled) {
  background: var(--surface-hover);
  color: var(--ink);
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
}

.tone-ok .status-dot {
  background: var(--ok);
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

.status-menu {
  position: absolute;
  right: 0;
  top: calc(100% + 8px);
  width: 244px;
  padding: 6px;
  border-radius: var(--radius-md);
  border: 1px solid var(--border-strong);
  background: var(--surface-elevated);
  box-shadow: var(--shadow-menu);
  z-index: 60;
}

.menu-meta {
  padding: 8px 10px;
}

.menu-detail {
  font-size: 13px;
  font-weight: 600;
  color: var(--ink);
}

.menu-pledge {
  margin-top: 4px;
  font-size: 12px;
  line-height: 1.45;
  color: var(--ink-muted);
}

.menu-divider {
  height: 1px;
  background: var(--border);
  margin: 4px 6px;
}

.menu-item {
  width: 100%;
  text-align: left;
  min-height: 36px;
  padding: 6px 10px;
  border: 0;
  border-radius: var(--radius-xs);
  background: transparent;
  font-size: 13px;
  font-weight: 500;
  color: var(--ink);
}

.menu-item:hover:not(:disabled) {
  background: var(--surface-subtle);
}

.menu-item-ok {
  color: var(--ok-text);
  font-weight: 600;
}

@media (max-width: 768px) {
  .status-pill {
    min-height: 40px;
    padding: 0 11px;
  }

  .menu-item {
    min-height: 44px;
  }
}
</style>
