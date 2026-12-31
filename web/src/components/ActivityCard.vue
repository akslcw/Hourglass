<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, errorMessage } from '../api'
import type { PlanTaskView, RuleType, Segment } from '../api/types'
import { CATEGORIES, categoryColor, categoryName } from '../categories'
import { markReachable, markUnreachable, showToast } from '../composables/useAppState'
import { formatDurationShort, formatRange } from '../lib/format'
import DeviceIcon from './DeviceIcon.vue'

const props = defineProps<{
  segment: Segment
  tasks?: PlanTaskView[]
  highlighted?: boolean
}>()

const emit = defineEmits<{ changed: [] }>()

const open = ref(false)
const busy = ref(false)
const pickedCategory = ref(props.segment.category)

const accent = computed(() => categoryColor(props.segment.category))
const hasTitle = computed(() => Boolean(props.segment.title && props.segment.title.trim().length > 0))

const cleanApp = computed(() => {
  const a = props.segment.app?.trim() ?? ''
  if (!a || /^[a-z][a-z0-9_]*(\.[a-z0-9_]+){2,}$/i.test(a)) return ''
  return a.replace(/\.exe$/i, '')
})

const subParts = computed(() => {
  const label = (props.segment.label || '').toLowerCase()
  const out: string[] = []
  for (const raw of [props.segment.project, props.segment.site, cleanApp.value]) {
    const v = raw?.trim()
    if (v && v.toLowerCase() !== label && !out.includes(v)) out.push(v)
  }
  if (props.segment.fragments > 1) out.push(`合并 ${props.segment.fragments} 次切换`)
  return out
})

async function bindTask(taskId: string) {
  busy.value = true
  try {
    await api.bindTimeline({
      kind: 'activity',
      id: props.segment.id,
      startedAt: props.segment.startedAt,
      endedAt: props.segment.endedAt,
      app: props.segment.app,
      taskId,
    })
    markReachable()
    showToast(taskId ? '已关联到计划' : '已取消关联', 'ok')
    emit('changed')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    busy.value = false
  }
}

async function applyQuickRule(ruleType: RuleType, category = '') {
  const pattern = (props.segment.site || props.segment.project || props.segment.app || props.segment.label).trim()
  if (!pattern) return
  const matchField = props.segment.site || props.segment.project ? 'any' : 'app'
  busy.value = true
  try {
    const created = await api.createRule({
      ruleType,
      matchField,
      pattern,
      category: ruleType === 'category' ? category : '',
      label: '',
    })
    markReachable()
    open.value = false
    const desc =
      ruleType === 'privacy_skip'
        ? `已隐私屏蔽「${pattern}」（已隐藏今日及后续记录，可在设置恢复）`
        : ruleType === 'privacy_app_only'
          ? `「${pattern}」已设为隐藏标题`
          : `已归类为「${categoryName(category)}」`
    showToast(desc, 'ok', 6000, {
      label: '撤销',
      action: async () => {
        await api.deleteRule(created.id)
        emit('changed')
      },
    })
    emit('changed')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <article :id="`seg-${segment.id}`" class="act-item" :class="{ 'is-open': open, 'is-highlighted': highlighted }">
    <button
      type="button"
      class="act-summary"
      :aria-expanded="open"
      @click="open = !open"
    >
      <div class="act-left">
        <span class="cat-dot" :style="{ background: accent }" aria-hidden="true"></span>
        <div class="act-copy">
          <div class="act-title-line">
            <strong class="act-title">{{ segment.label || cleanApp || '未命名活动' }}</strong>
            <span v-if="segment.taskCode" class="task-badge">{{ segment.taskCode }}</span>
          </div>
          <div class="act-sub">
            <DeviceIcon v-if="segment.devicePlatform" :platform="segment.devicePlatform" />
            <span v-if="segment.deviceName && segment.devicePlatform.startsWith('android')" class="device-tag">{{ segment.deviceName }}</span>
            <span>{{ categoryName(segment.category) }}</span>
            <template v-if="subParts.length">
              <span>·</span>
              <span>{{ subParts.join(' · ') }}</span>
            </template>
          </div>
        </div>
      </div>

      <div class="act-right tabular">
        <strong class="act-dur">{{ formatDurationShort(segment.durationMs) }}</strong>
        <span class="act-range muted">{{ formatRange(segment.startedAt, segment.endedAt) }}</span>
      </div>
    </button>

    <!-- Calm expandable detail & quick actions (hidden until clicked — zero visual clutter!) -->
    <div v-if="open" class="act-drawer">
      <div v-if="hasTitle" class="drawer-title-row">
        <span class="muted">窗口标题</span>
        <span class="raw-title">{{ segment.title }}</span>
      </div>

      <div v-if="tasks && tasks.length" class="drawer-row">
        <span class="drawer-label">关联计划</span>
        <div class="drawer-chips">
          <button
            v-for="t in tasks"
            :key="t.id"
            type="button"
            class="soft-chip"
            :class="{ active: segment.taskId === t.id }"
            :disabled="busy"
            @click="bindTask(segment.taskId === t.id ? '' : t.id)"
          >
            {{ t.code }} · {{ t.title }}
          </button>
        </div>
      </div>

      <div class="drawer-row">
        <span class="drawer-label">整理分类</span>
        <div class="drawer-chips">
          <select v-model="pickedCategory" class="select mini-select" aria-label="更改分类">
            <option v-for="c in CATEGORIES" :key="c.key" :value="c.key">{{ c.name }}</option>
          </select>
          <button type="button" class="btn btn-soft btn-sm" :disabled="busy" @click="applyQuickRule('category', pickedCategory)">
            应用分类
          </button>
          <button type="button" class="btn btn-ghost btn-sm" :disabled="busy" @click="applyQuickRule('privacy_app_only')">
            隐藏标题
          </button>
          <button type="button" class="btn btn-ghost btn-sm text-danger" :disabled="busy" @click="applyQuickRule('privacy_skip')">
            隐私屏蔽
          </button>
        </div>
      </div>
    </div>
  </article>
</template>

<style scoped>
.act-item {
  background: var(--surface);
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  transition: border-color 160ms ease, background-color 160ms ease;
}

.act-item:hover {
  border-color: var(--border-strong);
}

.act-item.is-highlighted {
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.act-summary {
  width: 100%;
  border: 0;
  background: transparent;
  padding: 14px 16px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  text-align: left;
}

.act-left {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.cat-dot {
  width: 10px;
  height: 10px;
  border-radius: 50%;
  flex-shrink: 0;
}

.act-copy {
  min-width: 0;
}

.act-title-line {
  display: flex;
  align-items: center;
  gap: 8px;
}

.act-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--ink);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.task-badge {
  padding: 2px 7px;
  border-radius: var(--radius-pill);
  background: var(--accent-soft);
  color: var(--accent-text);
  font-size: 11.5px;
  font-weight: 700;
  flex-shrink: 0;
}

.act-sub {
  margin-top: 2px;
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12.5px;
  color: var(--ink-muted);
  flex-wrap: wrap;
}

.act-right {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  flex-shrink: 0;
}

.act-dur {
  font-size: 15px;
  font-weight: 700;
  color: var(--ink);
}

.act-range {
  font-size: 12px;
}

.act-drawer {
  padding: 12px 16px 14px;
  border-top: 1px solid var(--border-subtle);
  display: flex;
  flex-direction: column;
  gap: 12px;
  font-size: 13px;
}

.drawer-title-row {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.raw-title {
  color: var(--ink-secondary);
  word-break: break-all;
}

.drawer-row {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}

.drawer-label {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-muted);
  min-width: 56px;
}

.drawer-chips {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  flex: 1;
}

.soft-chip {
  min-height: 30px;
  padding: 0 11px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border);
  background: var(--surface-subtle);
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.soft-chip:hover:not(:disabled) {
  background: var(--surface-hover);
  color: var(--ink);
}

.soft-chip.active {
  background: var(--accent);
  border-color: transparent;
  color: #ffffff;
}

.mini-select {
  width: auto;
  min-height: 32px;
  padding: 4px 10px;
  font-size: 12.5px;
}
</style>
