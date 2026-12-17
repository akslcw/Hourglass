<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, errorMessage } from '../api'
import type { PlanTaskView, Segment } from '../api/types'
import { CATEGORIES, categoryColor, categoryName } from '../categories'
import { physiologicalDayBounds } from '../lib/date'
import { clockToMs, formatClock, formatDurationShort, formatRange } from '../lib/format'
import { markReachable, markUnreachable, showToast } from '../composables/useAppState'

const props = defineProps<{
  segment: Segment
  date: string
  tasks?: PlanTaskView[]
  highlighted?: boolean
}>()

const emit = defineEmits<{
  changed: []
}>()

const editing = ref(false)
const confirmingDelete = ref(false)
const busy = ref(false)

const formCategory = ref(props.segment.category)
const formTitle = ref(props.segment.title || props.segment.label)
const formNote = ref(props.segment.note ?? '')
const formStart = ref(formatClock(props.segment.startedAt))
const formEnd = ref(formatClock(props.segment.endedAt))
const formTaskId = ref(props.segment.taskId ?? '')

const accent = computed(() => categoryColor(props.segment.category))

const sizeTier = computed(() => {
  const m = props.segment.durationMs / 60_000
  if (m >= 180) return 'tier-sleep'
  if (m >= 60) return 'tier-lg'
  return 'tier-md'
})

const barWidthPct = computed(() => {
  const m = props.segment.durationMs / 60_000
  return Math.min(100, Math.max(8, Math.round((m / 120) * 100)))
})

function startEdit() {
  formCategory.value = props.segment.category
  formTitle.value = props.segment.title || props.segment.label
  formNote.value = props.segment.note ?? ''
  formStart.value = formatClock(props.segment.startedAt)
  formEnd.value = formatClock(props.segment.endedAt)
  formTaskId.value = props.segment.taskId ?? ''
  confirmingDelete.value = false
  editing.value = true
}

async function saveEdit() {
  const [dayStart] = physiologicalDayBounds(props.date)
  const startedAt = clockToMs(dayStart, formStart.value)
  const endedAt = clockToMs(dayStart, formEnd.value)
  if (startedAt === null || endedAt === null) {
    showToast('时间格式应为 HH:mm', 'error')
    return
  }
  if (endedAt <= startedAt) {
    showToast('结束时间必须晚于开始时间', 'error')
    return
  }
  busy.value = true
  try {
    await api.updateLifeEntry(props.segment.id, {
      category: formCategory.value,
      title: formTitle.value.trim() || categoryName(formCategory.value),
      note: formNote.value.trim(),
      startedAt,
      endedAt,
      taskId: formTaskId.value,
    })
    markReachable()
    editing.value = false
    showToast('已更新生活记录', 'ok')
    emit('changed')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    busy.value = false
  }
}

async function doDelete() {
  const snapshot = {
    startedAt: props.segment.startedAt,
    endedAt: props.segment.endedAt,
    category: props.segment.category,
    title: props.segment.title || props.segment.label,
    note: props.segment.note ?? '',
    taskId: props.segment.taskId ?? '',
  }
  busy.value = true
  try {
    await api.deleteLifeEntry(props.segment.id)
    markReachable()
    confirmingDelete.value = false
    showToast(`已删除「${snapshot.title}」`, 'info', 6000, {
      label: '撤销',
      action: async () => {
        await api.createLifeEntry(snapshot)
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
    class="tl-row life-row"
    :class="[sizeTier, { 'is-highlighted': highlighted }]"
  >
    <template v-if="!editing">
      <div class="row-grid">
        <div class="col-time tabular">
          <span>{{ formatRange(segment.startedAt, segment.endedAt) }}</span>
        </div>

        <div class="col-dur tabular">
          <strong class="dur-txt">{{ formatDurationShort(segment.durationMs) }}</strong>
          <span class="dur-bar" aria-hidden="true">
            <i :style="{ width: `${barWidthPct}%`, background: accent }"></i>
          </span>
        </div>

        <div class="col-main">
          <div class="main-line">
            <span class="swatch" :style="{ background: accent }" aria-hidden="true"></span>
            <strong class="seg-label">{{ segment.label || categoryName(segment.category) }}</strong>
            <span v-if="segment.taskCode" class="task-pill">{{ segment.taskCode }} · {{ segment.taskTitle }}</span>
            <span class="tag-chip">生活 · {{ categoryName(segment.category) }}</span>
          </div>
          <p v-if="segment.note && segment.note !== segment.label" class="life-note">{{ segment.note }}</p>
        </div>

        <div class="col-ops">
          <template v-if="!confirmingDelete">
            <button type="button" class="row-btn" :disabled="busy" @click="startEdit">编辑</button>
            <button type="button" class="row-btn" :disabled="busy" @click="confirmingDelete = true">删除</button>
          </template>
          <template v-else>
            <button type="button" class="row-btn btn-danger" :disabled="busy" @click="doDelete">确认删</button>
            <button type="button" class="row-btn" :disabled="busy" @click="confirmingDelete = false">取消</button>
          </template>
        </div>
      </div>
    </template>

    <form v-else class="edit-form" @submit.prevent="saveEdit" @keydown.esc="editing = false">
      <div class="edit-grid">
        <label class="field">
          <span class="field-label">分类</span>
          <select v-model="formCategory" class="select">
            <option v-for="c in CATEGORIES" :key="c.key" :value="c.key">{{ c.name }}</option>
          </select>
        </label>

        <label class="field">
          <span class="field-label">事项名称</span>
          <input v-model="formTitle" type="text" class="input" placeholder="如：午饭、慢跑" />
        </label>

        <label class="field">
          <span class="field-label">开始</span>
          <input v-model="formStart" type="time" class="input tabular" />
        </label>

        <label class="field">
          <span class="field-label">结束</span>
          <input v-model="formEnd" type="time" class="input tabular" />
        </label>
      </div>

      <div class="edit-grid-two">
        <label class="field">
          <span class="field-label">备注（可选）</span>
          <input v-model="formNote" type="text" class="input" placeholder="补充细节…" />
        </label>

        <label v-if="tasks && tasks.length" class="field">
          <span class="field-label">关联阶段子任务</span>
          <select v-model="formTaskId" class="select">
            <option value="">不关联</option>
            <option v-for="t in tasks" :key="t.id" :value="t.id">[{{ t.code }}] {{ t.title }}</option>
          </select>
        </label>
      </div>

      <div class="edit-actions">
        <button type="button" class="btn btn-ghost btn-sm" :disabled="busy" @click="editing = false">取消</button>
        <button type="submit" class="btn btn-primary btn-sm" :disabled="busy">
          {{ busy ? '保存中…' : '保存' }}
        </button>
      </div>
    </form>
  </article>
</template>

<style scoped>
.life-row {
  border-bottom: 1px solid var(--border-subtle);
  background: var(--surface-life);
  padding: 8px 10px;
}

.life-row:last-child {
  border-bottom: 0;
}

.tier-lg {
  padding-top: 13px;
  padding-bottom: 13px;
}

.tier-sleep {
  padding-top: 16px;
  padding-bottom: 16px;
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
}

.task-pill {
  padding: 1px 6px;
  background: var(--ink);
  color: var(--surface);
  font-size: 12px;
  font-weight: 700;
  border-radius: var(--radius-xs);
}

.life-note {
  margin: 0;
  font-size: 12px;
  color: var(--ink-secondary);
}

.col-ops {
  display: inline-flex;
  align-items: center;
  gap: 4px;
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

.row-btn:hover:not(:disabled) {
  border-color: var(--ink);
  color: var(--ink);
}

.edit-form {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.edit-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 6px;
}

.edit-grid-two {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.field-label {
  font-size: 12px;
  font-weight: 700;
  color: var(--ink-secondary);
}

.edit-actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
}

@media (max-width: 768px) {
  .row-grid {
    grid-template-columns: 1fr auto;
    gap: 6px;
  }

  .col-main,
  .col-ops {
    grid-column: 1 / -1;
  }

  .row-btn {
    min-height: 44px;
    padding: 6px 12px;
  }

  .edit-grid,
  .edit-grid-two {
    grid-template-columns: 1fr 1fr;
  }
}
</style>
