<script setup lang="ts">
import { ref } from 'vue'
import { api, errorMessage } from '../api'
import type { Segment } from '../api/types'
import { QUICK_TAGS, categoryColor } from '../categories'
import { formatDuration, formatRange } from '../lib/format'
import { markUnreachable, showToast } from '../composables/useAppState'

const props = defineProps<{
  segment: Segment
}>()

const emit = defineEmits<{
  created: []
}>()

const submitting = ref(false)

async function tagOffline(category: string, title: string) {
  if (submitting.value) return
  submitting.value = true
  try {
    await api.createLifeEntry({
      startedAt: props.segment.startedAt,
      endedAt: props.segment.endedAt,
      category,
      title,
      note: '',
    })
    showToast(`已标记为「${title}」`, 'ok')
    emit('created')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    submitting.value = false
  }
}

function confirmSuggestion() {
  if (!props.segment.suggestion) return
  void tagOffline(props.segment.suggestion.category, props.segment.suggestion.label)
}
</script>

<template>
  <article class="offline-card">
    <div class="offline-head">
      <div class="offline-title">
        <span class="offline-icon" aria-hidden="true">◌</span>
        <span>离开屏幕 {{ formatDuration(segment.durationMs) }}</span>
      </div>
      <span class="offline-range tabular muted">{{ formatRange(segment.startedAt, segment.endedAt) }}</span>
    </div>

    <div v-if="segment.suggestion" class="suggestion-bar">
      <div class="suggestion-copy">
        <span class="dot" :style="{ background: categoryColor(segment.suggestion.category) }"></span>
        <span>
          可能是：<strong>{{ segment.suggestion.label }}</strong>
          <span v-if="segment.suggestion.reason" class="muted"> · {{ segment.suggestion.reason }}</span>
        </span>
      </div>
      <button
        type="button"
        class="btn btn-primary btn-sm suggestion-confirm"
        :disabled="submitting"
        @click="confirmSuggestion"
      >
        确认
      </button>
    </div>

    <div class="quick-tags" role="group" aria-label="快速补记这段离线时间">
      <button
        v-for="tag in QUICK_TAGS"
        :key="tag.category + tag.label"
        type="button"
        class="tag-btn"
        :disabled="submitting"
        @click="tagOffline(tag.category, tag.label)"
      >
        <span class="dot" :style="{ background: categoryColor(tag.category) }"></span>
        <span>{{ tag.label }}</span>
      </button>
    </div>
  </article>
</template>

<style scoped>
.offline-card {
  padding: 12px 14px;
  border-radius: var(--radius-md);
  border: 1.5px dashed var(--border-strong);
  background: var(--surface-offline);
}

.offline-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.offline-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 13.5px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.offline-icon {
  color: var(--ink-faint);
}

.offline-range {
  font-size: 12.5px;
}

.suggestion-bar {
  margin-top: 10px;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  background: var(--accent-soft);
  border: 1px solid color-mix(in srgb, var(--accent) 26%, transparent);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.suggestion-copy {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  font-size: 13px;
  color: var(--ink);
}

.quick-tags {
  margin-top: 10px;
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.tag-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border);
  background: var(--surface);
  font-size: 12.5px;
  color: var(--ink-secondary);
  transition: background-color 0.14s ease, border-color 0.14s ease, color 0.14s ease;
}

.tag-btn:hover:not(:disabled) {
  background: var(--surface-elevated);
  border-color: var(--accent);
  color: var(--ink);
}
</style>
