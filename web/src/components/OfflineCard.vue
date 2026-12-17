<script setup lang="ts">
import { computed, ref } from 'vue'
import { api, errorMessage } from '../api'
import type { Segment } from '../api/types'
import { categoryColor, contextualQuickTags } from '../categories'
import { formatDuration, formatDurationShort, formatRange } from '../lib/format'
import { ignoreOfflineGap, markReachable, markUnreachable, showToast } from '../composables/useAppState'

const props = defineProps<{
  segment: Segment
  highlighted?: boolean
}>()

const emit = defineEmits<{
  created: []
}>()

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
    showToast(`已补记为「${title}」`, 'ok', 6000, {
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
  <article
    :id="`seg-${segment.id}`"
    class="offline-row"
    :class="{ 'is-highlighted': highlighted }"
  >
    <div class="row-grid">
      <div class="col-time tabular">
        <span>{{ formatRange(segment.startedAt, segment.endedAt) }}</span>
      </div>

      <div class="col-dur tabular">
        <strong class="dur-txt muted">{{ formatDurationShort(segment.durationMs) }}</strong>
      </div>

      <div class="col-main">
        <div class="offline-head">
          <svg class="gap-icon" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
            <circle cx="8" cy="8" r="5.5" stroke-dasharray="2.5 2.5" />
          </svg>
          <strong class="offline-title">离开屏幕 {{ formatDuration(segment.durationMs) }}</strong>

          <span v-if="segment.suggestion" class="suggestion-inline">
            可能是：<strong>{{ segment.suggestion.label }}</strong>
            <span v-if="segment.suggestion.reason" class="muted"> · {{ segment.suggestion.reason }}</span>
          </span>
        </div>

        <div class="quick-tags" role="group" aria-label="快速补记这段离线时间">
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
            <span class="swatch" :style="{ background: categoryColor(tag.category) }"></span>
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
              <span class="swatch" :style="{ background: categoryColor(tag.category) }"></span>
              <span>{{ tag.label }}</span>
            </button>
          </template>

          <button
            v-if="tagGroups.more.length"
            type="button"
            class="more-btn"
            @click="showMore = !showMore"
          >
            {{ showMore ? '收起' : '更多' }}
          </button>

          <button
            type="button"
            class="ignore-btn"
            :disabled="submitting"
            @click="ignoreOfflineGap(segment.id)"
          >
            忽略
          </button>
        </div>
      </div>
    </div>
  </article>
</template>

<style scoped>
.offline-row {
  padding: 9px 10px;
  border-bottom: 1px dashed var(--border-strong);
  background: var(--surface-offline);
}

.offline-row:last-child {
  border-bottom: 0;
}

.is-highlighted {
  outline: 2px solid var(--accent);
  outline-offset: -2px;
}

.row-grid {
  display: grid;
  grid-template-columns: 96px 66px minmax(0, 1fr);
  gap: 10px;
  align-items: start;
}

.col-time {
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-secondary);
  padding-top: 2px;
}

.col-dur {
  font-size: 13px;
  padding-top: 1px;
}

.col-main {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.offline-head {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.gap-icon {
  width: 14px;
  height: 14px;
  color: var(--ink-muted);
  flex-shrink: 0;
}

.offline-title {
  font-size: 13px;
  font-weight: 700;
  color: var(--ink-secondary);
}

.suggestion-inline {
  font-size: 12px;
  color: var(--ink);
  padding: 1px 6px;
  border: 1px solid var(--border-strong);
  background: var(--surface);
}

.quick-tags {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 5px;
}

.tag-btn,
.more-btn,
.ignore-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-height: 24px;
  padding: 2px 8px;
  border-radius: var(--radius-xs);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  font-size: 12px;
  font-weight: 600;
  color: var(--ink);
}

.tag-btn:hover:not(:disabled),
.more-btn:hover {
  background: var(--surface-hover);
  border-color: var(--ink);
}

.more-btn,
.ignore-btn {
  border-color: var(--border);
  background: transparent;
  color: var(--ink-secondary);
}

.ignore-btn:hover:not(:disabled) {
  color: var(--ink);
  border-color: var(--border-strong);
}

@media (max-width: 768px) {
  .row-grid {
    grid-template-columns: 1fr auto;
    gap: 4px;
  }

  .col-main {
    grid-column: 1 / -1;
  }

  .tag-btn,
  .more-btn,
  .ignore-btn {
    min-height: 44px;
    padding: 6px 12px;
  }
}
</style>
