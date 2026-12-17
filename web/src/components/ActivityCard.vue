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

const emit = defineEmits<{
  changed: []
}>()

const expanded = ref(false)
const panel = ref<'none' | 'bind' | 'rule'>('none')
const busy = ref(false)
const pickedCategory = ref(props.segment.category)

const hasTitle = computed(() => Boolean(props.segment.title && props.segment.title.trim().length > 0))
const accent = computed(() => categoryColor(props.segment.category))

const isDrift = computed(
  () =>
    !props.segment.taskId &&
    (props.segment.category === 'leisure' || props.segment.category === 'social') &&
    props.segment.durationMs >= 20 * 60_000,
)

/** Proportional weight tier: gives real visual volume to long sessions vs short checks */
const sizeTier = computed(() => {
  const m = props.segment.durationMs / 60_000
  if (m >= 90) return 'tier-xl'
  if (m >= 40) return 'tier-lg'
  if (m <= 12) return 'tier-xs'
  return 'tier-md'
})

const barWidthPct = computed(() => {
  const m = props.segment.durationMs / 60_000
  return Math.min(100, Math.max(6, Math.round((m / 120) * 100)))
})

/** Clean app display: hides raw Android reverse-DNS package names like com.ss.android.ugc.aweme */
const cleanApp = computed(() => {
  const a = props.segment.app?.trim() ?? ''
  if (!a) return ''
  if (/^[a-z][a-z0-9_]*(\.[a-z0-9_]+){2,}$/i.test(a)) return ''
  return a.replace(/\.exe$/i, '')
})

const metaItems = computed(() => {
  const label = (props.segment.label || '').toLowerCase()
  const seen = new Set<string>()
  const out: string[] = []
  for (const raw of [props.segment.project, props.segment.site, cleanApp.value]) {
    const v = raw?.trim()
    if (!v) continue
    const low = v.toLowerCase()
    if (seen.has(low) || low === label) continue
    seen.add(low)
    out.push(v)
  }
  return out
})

function togglePanel(target: 'bind' | 'rule') {
  panel.value = panel.value === target ? 'none' : target
}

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
    panel.value = 'none'
    showToast(taskId ? '已关联到阶段子任务' : '已解除子任务关联', 'ok')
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
    panel.value = 'none'
    const desc =
      ruleType === 'privacy_skip'
        ? `已设为不再记录「${pattern}」`
        : ruleType === 'privacy_app_only'
          ? `已设为仅记应用名「${pattern}」`
          : `已将「${pattern}」归类为 ${categoryName(category)}`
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
  <article
    :id="`seg-${segment.id}`"
    class="tl-row activity-row"
    :class="[sizeTier, { 'is-drift': isDrift, 'is-highlighted': highlighted }]"
  >
    <div class="row-grid">
      <!-- Column 1: Fixed Tabular Timestamp -->
      <div class="col-time tabular">
        <span class="range-txt">{{ formatRange(segment.startedAt, segment.endedAt) }}</span>
      </div>

      <!-- Column 2: Proportional Duration Bar & Value -->
      <div class="col-dur tabular">
        <strong class="dur-txt" :class="{ 'text-accent': isDrift }">{{ formatDurationShort(segment.durationMs) }}</strong>
        <span class="dur-bar" aria-hidden="true">
          <i :style="{ width: `${barWidthPct}%`, background: accent }"></i>
        </span>
      </div>

      <!-- Column 3: Activity Identity, Task Binding & Metadata -->
      <div class="col-main">
        <div class="main-line">
          <span class="swatch" :style="{ background: accent }" aria-hidden="true"></span>
          <strong class="seg-label">{{ segment.label || cleanApp || '未命名活动' }}</strong>

          <span v-if="segment.taskCode" class="task-pill" :title="segment.taskTitle">
            {{ segment.taskCode }} · {{ segment.taskTitle }}
          </span>
          <span v-else-if="isDrift" class="drift-pill">未绑定 · 偏航</span>

          <span class="tag-chip">{{ categoryName(segment.category) }}</span>
        </div>

        <div class="sub-line">
          <DeviceIcon v-if="segment.devicePlatform" :platform="segment.devicePlatform" />
          <span v-if="metaItems.length" class="meta-text">{{ metaItems.join(' · ') }}</span>
          <span
            v-if="segment.fragments > 1"
            class="frag-note tabular"
            title="连续同主题短切换已自动合并为一段"
          >
            合并 {{ segment.fragments }} 段
          </span>
        </div>
      </div>

      <!-- Column 4: In-Place Keyboard-Accessible Actions -->
      <div class="col-ops">
        <button
          v-if="tasks && tasks.length"
          type="button"
          class="row-btn"
          :aria-expanded="panel === 'bind'"
          @click="togglePanel('bind')"
        >
          {{ segment.taskCode ? '改绑' : '绑定' }}
        </button>
        <button
          type="button"
          class="row-btn"
          :aria-expanded="panel === 'rule'"
          @click="togglePanel('rule')"
        >
          规则
        </button>
        <button
          v-if="hasTitle"
          type="button"
          class="row-btn"
          :aria-expanded="expanded"
          @click="expanded = !expanded"
        >
          {{ expanded ? '收起' : '标题' }}
        </button>
      </div>
    </div>

    <!-- Expandable Raw Window Title -->
    <div v-if="expanded && hasTitle" class="drawer-strip">
      <span class="drawer-k">原始标题：</span>
      <code class="drawer-code">{{ segment.title }}</code>
    </div>

    <!-- In-place Subtask Binding Strip -->
    <div v-if="panel === 'bind' && tasks" class="drawer-strip" @keydown.esc="panel = 'none'">
      <span class="drawer-k">关联阶段子任务：</span>
      <div class="inline-choices">
        <button
          v-for="t in tasks"
          :key="t.id"
          type="button"
          class="choice-btn"
          :class="{ active: segment.taskId === t.id }"
          :disabled="busy"
          @click="bindTask(t.id)"
        >
          [{{ t.code }}] {{ t.title }}
        </button>
        <button
          v-if="segment.taskId"
          type="button"
          class="choice-btn"
          :disabled="busy"
          @click="bindTask('')"
        >
          解除绑定
        </button>
      </div>
    </div>

    <!-- In-place Privacy & Category Rule Strip -->
    <div v-if="panel === 'rule'" class="drawer-strip" @keydown.esc="panel = 'none'">
      <span class="drawer-k">就地规则（对后续及分类立即生效）：</span>
      <div class="inline-choices">
        <select v-model="pickedCategory" class="select select-inline" aria-label="选择新分类">
          <option v-for="c in CATEGORIES" :key="c.key" :value="c.key">{{ c.name }}</option>
        </select>
        <button
          type="button"
          class="choice-btn"
          :disabled="busy"
          @click="applyQuickRule('category', pickedCategory)"
        >
          设为该分类
        </button>
        <button
          type="button"
          class="choice-btn"
          :disabled="busy"
          @click="applyQuickRule('privacy_app_only')"
        >
          以后仅记应用名
        </button>
        <button
          type="button"
          class="choice-btn choice-danger"
          :disabled="busy"
          @click="applyQuickRule('privacy_skip')"
        >
          以后不记录此类
        </button>
      </div>
    </div>
  </article>
</template>

<style scoped>
.tl-row {
  border-bottom: 1px solid var(--border-subtle);
  background: var(--surface);
  padding: 8px 10px;
  transition: background-color 140ms ease;
}

.tl-row:last-child {
  border-bottom: 0;
}

.tl-row:hover {
  background: var(--surface-subtle);
}

/* Proportional volume tiers */
.tier-xs {
  padding-top: 6px;
  padding-bottom: 6px;
}

.tier-lg {
  padding-top: 13px;
  padding-bottom: 13px;
}

.tier-xl {
  padding-top: 18px;
  padding-bottom: 18px;
}

.is-drift {
  background: var(--surface-drift);
}

.is-highlighted {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}

.row-grid {
  display: grid;
  grid-template-columns: 96px 66px minmax(0, 1fr) auto;
  gap: 10px;
  align-items: center;
}

.col-time {
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.col-dur {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.dur-txt {
  font-size: 13px;
  font-weight: 800;
  color: var(--ink);
}

.dur-bar {
  display: block;
  height: 4px;
  background: var(--surface-hover);
  overflow: hidden;
}

.dur-bar i {
  display: block;
  height: 100%;
}

.col-main {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.main-line {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.seg-label {
  font-size: 13.5px;
  font-weight: 700;
  color: var(--ink);
  word-break: break-word;
}

.task-pill {
  padding: 1px 6px;
  background: var(--ink);
  color: var(--surface);
  font-size: 12px;
  font-weight: 700;
  border-radius: var(--radius-xs);
  max-width: 180px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.drift-pill {
  padding: 1px 6px;
  background: var(--accent);
  color: #ffffff;
  font-size: 12px;
  font-weight: 700;
  border-radius: var(--radius-xs);
}

.sub-line {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
  font-size: 12px;
  color: var(--ink-muted);
}

.frag-note {
  padding: 0 5px;
  border: 1px solid var(--border);
  background: var(--surface-subtle);
  color: var(--ink-secondary);
  font-size: 12px;
}

.col-ops {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.row-btn {
  min-height: 24px;
  padding: 2px 7px;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs);
  background: var(--surface);
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.row-btn:hover {
  border-color: var(--ink);
  color: var(--ink);
  background: var(--surface-hover);
}

.drawer-strip {
  margin-top: 8px;
  padding-top: 8px;
  border-top: 1px dashed var(--border);
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 12px;
}

.drawer-k {
  font-weight: 700;
  color: var(--ink-secondary);
}

.drawer-code {
  font-family: var(--font-mono);
  font-size: 12px;
  color: var(--ink);
  word-break: break-all;
}

.inline-choices {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.select-inline {
  width: auto;
  min-height: 26px;
  padding: 2px 8px;
  font-size: 12px;
}

.choice-btn {
  min-height: 26px;
  padding: 2px 8px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-xs);
  background: var(--surface);
  font-size: 12px;
  font-weight: 600;
  color: var(--ink);
}

.choice-btn:hover:not(:disabled) {
  background: var(--surface-hover);
  border-color: var(--ink);
}

.choice-btn.active {
  background: var(--ink);
  color: var(--surface);
}

.choice-danger {
  color: var(--danger-text);
  border-color: var(--danger-text);
}

@media (max-width: 768px) {
  .row-grid {
    grid-template-columns: 1fr auto;
    gap: 6px;
  }

  .col-time {
    grid-column: 1 / 2;
  }

  .col-dur {
    grid-column: 2 / 3;
    align-items: flex-end;
  }

  .col-main {
    grid-column: 1 / -1;
  }

  .col-ops {
    grid-column: 1 / -1;
    justify-content: flex-start;
    margin-top: 2px;
  }

  .row-btn,
  .choice-btn {
    min-height: 44px;
    padding: 6px 12px;
  }
}
</style>
