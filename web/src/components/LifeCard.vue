<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, errorMessage } from '../api'
import type { Segment } from '../api/types'
import { CATEGORIES, categoryColor, categoryName } from '../categories'
import { dayBounds } from '../lib/date'
import { clockToMs, formatClock, formatDuration, formatRange } from '../lib/format'
import { markUnreachable, showToast } from '../composables/useAppState'

const props = defineProps<{
  segment: Segment
  date: string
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

const accent = computed(() => categoryColor(props.segment.category))

function startEdit() {
  formCategory.value = props.segment.category
  formTitle.value = props.segment.title || props.segment.label
  formNote.value = props.segment.note ?? ''
  formStart.value = formatClock(props.segment.startedAt)
  formEnd.value = formatClock(props.segment.endedAt)
  confirmingDelete.value = false
  editing.value = true
}

function cancelEdit() {
  editing.value = false
}

async function saveEdit() {
  const [dayStart] = dayBounds(props.date)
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
    })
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
  busy.value = true
  try {
    await api.deleteLifeEntry(props.segment.id)
    confirmingDelete.value = false
    showToast('已删除生活记录', 'ok')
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
  <article class="life-card" :style="{ '--rail': accent }">
    <template v-if="!editing">
      <div class="top-row">
        <div class="title-group">
          <span class="life-dot" :style="{ background: accent }" aria-hidden="true"></span>
          <strong class="seg-label">{{ segment.label || categoryName(segment.category) }}</strong>
          <span class="life-badge">{{ categoryName(segment.category) }}</span>
        </div>

        <div class="time-group tabular">
          <span class="time-range">{{ formatRange(segment.startedAt, segment.endedAt) }}</span>
          <span class="duration">{{ formatDuration(segment.durationMs) }}</span>
        </div>
      </div>

      <p v-if="segment.note" class="life-note">{{ segment.note }}</p>

      <div class="card-actions">
        <span class="life-kind-hint">生活记录</span>
        <div class="action-btns">
          <template v-if="!confirmingDelete">
            <button type="button" class="btn btn-ghost btn-sm" :disabled="busy" @click="startEdit">编辑</button>
            <button type="button" class="btn btn-ghost btn-sm" :disabled="busy" @click="confirmingDelete = true">删除</button>
          </template>
          <template v-else>
            <span class="confirm-text">确认删除？</span>
            <button type="button" class="btn btn-danger btn-sm" :disabled="busy" @click="doDelete">删除</button>
            <button type="button" class="btn btn-ghost btn-sm" :disabled="busy" @click="confirmingDelete = false">取消</button>
          </template>
        </div>
      </div>
    </template>

    <form v-else class="edit-form" @submit.prevent="saveEdit">
      <div class="edit-grid">
        <label class="field">
          <span class="field-label">分类</span>
          <select v-model="formCategory" class="select">
            <option v-for="c in CATEGORIES" :key="c.key" :value="c.key">{{ c.name }}</option>
          </select>
        </label>

        <label class="field">
          <span class="field-label">标题</span>
          <input v-model="formTitle" type="text" class="input" placeholder="如：午饭、跑步" />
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

      <label class="field">
        <span class="field-label">备注（可选）</span>
        <input v-model="formNote" type="text" class="input" placeholder="随手记一点细节…" />
      </label>

      <div class="edit-actions">
        <button type="button" class="btn btn-ghost btn-sm" :disabled="busy" @click="cancelEdit">取消</button>
        <button type="submit" class="btn btn-primary btn-sm" :disabled="busy">
          {{ busy ? '保存中…' : '保存' }}
        </button>
      </div>
    </form>
  </article>
</template>

<style scoped>
.life-card {
  background: var(--surface-life);
  border: 1px solid var(--border-life);
  border-left: 4px solid var(--rail);
  border-radius: var(--radius-md);
  padding: 12px 14px;
  box-shadow: var(--shadow-sm);
}

.top-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.title-group {
  display: inline-flex;
  align-items: center;
  gap: 8px;
}

.life-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}

.seg-label {
  font-size: 14.5px;
  font-weight: 650;
  color: var(--ink);
}

.life-badge {
  font-size: 11.5px;
  font-weight: 600;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  background: color-mix(in srgb, var(--accent) 14%, transparent);
  color: var(--ink-secondary);
}

.time-group {
  display: inline-flex;
  align-items: baseline;
  gap: 8px;
  font-size: 12.5px;
}

.time-range {
  color: var(--ink-muted);
}

.duration {
  font-weight: 600;
  color: var(--ink);
}

.life-note {
  margin: 7px 0 0;
  font-size: 13px;
  color: var(--ink-secondary);
}

.card-actions {
  margin-top: 8px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.life-kind-hint {
  font-size: 11.5px;
  color: var(--ink-faint);
}

.action-btns {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.confirm-text {
  font-size: 12px;
  color: var(--danger);
  margin-right: 4px;
}

.edit-form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.edit-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.field-label {
  font-size: 11.5px;
  color: var(--ink-muted);
}

.edit-actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
}
</style>
