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

const emit = defineEmits<{ changed: [] }>()

const open = ref(false)
const editing = ref(false)
const busy = ref(false)

const formCategory = ref(props.segment.category)
const formTitle = ref(props.segment.title || props.segment.label)
const formNote = ref(props.segment.note ?? '')
const formStart = ref(formatClock(props.segment.startedAt))
const formEnd = ref(formatClock(props.segment.endedAt))
const formTaskId = ref(props.segment.taskId ?? '')

const accent = computed(() => categoryColor(props.segment.category))

function startEdit() {
  formCategory.value = props.segment.category
  formTitle.value = props.segment.title || props.segment.label
  formNote.value = props.segment.note ?? ''
  formStart.value = formatClock(props.segment.startedAt)
  formEnd.value = formatClock(props.segment.endedAt)
  formTaskId.value = props.segment.taskId ?? ''
  editing.value = true
  open.value = true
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
    showToast('结束时间需要晚于开始时间', 'error')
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
    open.value = false
    showToast('已更新', 'ok')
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
  <article :id="`seg-${segment.id}`" class="life-item" :class="{ 'is-highlighted': highlighted }">
    <template v-if="!editing">
      <button type="button" class="life-summary" :aria-expanded="open" @click="open = !open">
        <div class="life-left">
          <span class="cat-dot" :style="{ background: accent }" aria-hidden="true"></span>
          <div class="life-copy">
            <div class="life-title-line">
              <strong class="life-title">{{ segment.label || categoryName(segment.category) }}</strong>
              <span v-if="segment.taskCode" class="task-badge">{{ segment.taskCode }}</span>
            </div>
            <div class="life-sub muted">
              <span>{{ categoryName(segment.category) }}</span>
              <template v-if="segment.note && segment.note !== segment.label">
                <span>·</span>
                <span>{{ segment.note }}</span>
              </template>
            </div>
          </div>
        </div>

        <div class="life-right tabular">
          <strong class="life-dur">{{ formatDurationShort(segment.durationMs) }}</strong>
          <span class="life-range muted">{{ formatRange(segment.startedAt, segment.endedAt) }}</span>
        </div>
      </button>

      <div v-if="open" class="life-actions">
        <button type="button" class="btn btn-soft btn-sm" :disabled="busy" @click="startEdit">编辑</button>
        <button type="button" class="btn btn-danger btn-sm" :disabled="busy" @click="doDelete">删除</button>
      </div>
    </template>

    <form v-else class="edit-form" @submit.prevent="saveEdit" @keydown.esc="editing = false">
      <div class="edit-grid">
        <label class="field">
          <span>分类</span>
          <select v-model="formCategory" class="select">
            <option v-for="c in CATEGORIES" :key="c.key" :value="c.key">{{ c.name }}</option>
          </select>
        </label>
        <label class="field">
          <span>名称</span>
          <input v-model="formTitle" type="text" class="input" placeholder="如：午饭、慢跑" />
        </label>
        <label class="field">
          <span>开始</span>
          <input v-model="formStart" type="time" class="input tabular" />
        </label>
        <label class="field">
          <span>结束</span>
          <input v-model="formEnd" type="time" class="input tabular" />
        </label>
      </div>

      <div class="edit-grid-two">
        <label class="field">
          <span>备注</span>
          <input v-model="formNote" type="text" class="input" placeholder="可选" />
        </label>
        <label v-if="tasks && tasks.length" class="field">
          <span>关联计划</span>
          <select v-model="formTaskId" class="select">
            <option value="">不关联</option>
            <option v-for="t in tasks" :key="t.id" :value="t.id">{{ t.code }} · {{ t.title }}</option>
          </select>
        </label>
      </div>

      <div class="edit-footer">
        <button type="button" class="btn btn-ghost btn-sm" @click="editing = false">取消</button>
        <button type="submit" class="btn btn-primary btn-sm" :disabled="busy">保存</button>
      </div>
    </form>
  </article>
</template>

<style scoped>
.life-item {
  background: var(--surface-life);
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
}

.life-item.is-highlighted {
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.life-summary {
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

.life-left {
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

.life-title-line {
  display: flex;
  align-items: center;
  gap: 8px;
}

.life-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--ink);
}

.task-badge {
  padding: 2px 7px;
  border-radius: var(--radius-pill);
  background: var(--accent-soft);
  color: var(--accent-text);
  font-size: 11.5px;
  font-weight: 700;
}

.life-sub {
  margin-top: 2px;
  font-size: 12.5px;
  display: flex;
  gap: 5px;
  flex-wrap: wrap;
}

.life-right {
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 2px;
  flex-shrink: 0;
}

.life-dur {
  font-size: 15px;
  font-weight: 700;
}

.life-range {
  font-size: 12px;
}

.life-actions {
  padding: 10px 16px 12px;
  border-top: 1px solid var(--border-subtle);
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.edit-form {
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.edit-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
}

.edit-grid-two {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 8px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-muted);
}

.edit-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

@media (max-width: 640px) {
  .edit-grid,
  .edit-grid-two {
    grid-template-columns: 1fr 1fr;
  }
}
</style>
