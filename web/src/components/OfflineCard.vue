<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, errorMessage } from '../api'
import type { Segment } from '../api/types'
import { categoryColor, contextualQuickTags } from '../categories'
import { formatDuration, formatRange } from '../lib/format'
import { ignoreOfflineGap, markReachable, markUnreachable, showToast } from '../composables/useAppState'

const props = defineProps<{
  segment: Segment
  highlighted?: boolean
}>()

const emit = defineEmits<{ created: [] }>()

const submitting = ref(false)
const showMore = ref(false)

const tagGroups = computed(() => {
  const g = contextualQuickTags(props.segment.startedAt)
  const sugCat = props.segment.suggestion?.category
  if (!sugCat) return g
  return {
    primary: g.primary.filter((t) => t.category !== sugCat),
    more: g.more.filter((t) => t.category !== sugCat),
  }
})

async function tagOffline(category: string, title: string) {
  if (submitting.value) return
  submitting.value = true
  try {
    const created = await api.createLifeEntry({
      startedAt: props.segment.startedAt,
      endedAt: props.segment.endedAt,
      category,
      title,
      note: '',
    })
    markReachable()
    showToast(`已记为「${title}」`, 'ok', 6000, {
      label: '撤销',
      action: async () => {
        await api.deleteLifeEntry(created.id)
        emit('created')
      },
    })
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
  <article :id="`seg-${segment.id}`" class="offline-card" :class="{ 'is-highlighted': highlighted }">
    <div class="offline-top">
      <div class="offline-title">
        <span>离开屏幕 {{ formatDuration(segment.durationMs) }}</span>
        <span v-if="segment.suggestion" class="sug-hint">
          · 可能是：{{ segment.suggestion.label }}
          <template v-if="segment.suggestion.reason">（{{ segment.suggestion.reason }}）</template>
        </span>
      </div>
      <span class="offline-range tabular muted">{{ formatRange(segment.startedAt, segment.endedAt) }}</span>
    </div>

    <div class="quick-tags" role="group" aria-label="补记这段离开屏幕的时间">
      <button
        v-if="segment.suggestion"
        type="button"
        class="btn btn-primary btn-sm suggestion-confirm"
        :disabled="submitting"
        @click="confirmSuggestion"
      >
        确认{{ segment.suggestion.label }}
      </button>

      <button
        v-for="tag in tagGroups.primary"
        :key="tag.category + tag.label"
        type="button"
        class="tag-btn"
        :disabled="submitting"
        @click="tagOffline(tag.category, tag.label)"
      >
        <span class="dot" :style="{ background: categoryColor(tag.category) }"></span>
        <span>{{ tag.label }}</span>
      </button>

      <template v-if="showMore">
        <button
          v-for="tag in tagGroups.more"
          :key="tag.category + tag.label"
          type="button"
          class="tag-btn"
          :disabled="submitting"
          @click="tagOffline(tag.category, tag.label)"
        >
          <span class="dot" :style="{ background: categoryColor(tag.category) }"></span>
          <span>{{ tag.label }}</span>
        </button>
      </template>

      <button v-if="tagGroups.more.length" type="button" class="ghost-pill" @click="showMore = !showMore">
        {{ showMore ? '收起' : '更多' }}
      </button>

      <button type="button" class="ghost-pill" :disabled="submitting" @click="ignoreOfflineGap(segment.id)">
        忽略
      </button>
    </div>
  </article>
</template>

<style scoped>
.offline-card {
  padding: 14px 16px;
  border-radius: var(--radius-md);
  border: 1px dashed var(--border-strong);
  background: var(--surface-offline);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.offline-card.is-highlighted {
  border-color: var(--accent);
  border-style: solid;
}

.offline-top {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.offline-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.sug-hint {
  font-weight: 500;
  color: var(--ink-muted);
  font-size: 13px;
}

.offline-range {
  font-size: 12.5px;
}

.quick-tags {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 7px;
}

.tag-btn,
.ghost-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  min-height: 32px;
  padding: 0 12px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border);
  background: var(--surface);
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-secondary);
  transition: background-color 140ms ease, color 140ms ease;
}

.tag-btn:hover:not(:disabled) {
  background: var(--surface-hover);
  color: var(--ink);
}

.ghost-pill {
  background: transparent;
  border-color: transparent;
  color: var(--ink-muted);
}

.ghost-pill:hover:not(:disabled) {
  background: var(--surface-subtle);
  color: var(--ink);
}

@media (max-width: 768px) {
  .tag-btn,
  .ghost-pill {
    min-height: 38px;
  }
}
</style>
