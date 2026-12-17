<script setup lang="ts">
import { computed, ref } from 'vue'
import type { Segment } from '../api/types'
import { categoryColor, categoryName } from '../categories'
import { formatDuration, formatRange } from '../lib/format'
import DeviceIcon from './DeviceIcon.vue'

const props = defineProps<{
  segment: Segment
}>()

const expanded = ref(false)
const hasTitle = computed(() => Boolean(props.segment.title && props.segment.title.trim().length > 0))
const accent = computed(() => categoryColor(props.segment.category))

const metaItems = computed(() => {
  const parts: string[] = []
  if (props.segment.project) parts.push(props.segment.project)
  if (props.segment.site) parts.push(props.segment.site)
  if (props.segment.app && !parts.includes(props.segment.app)) parts.push(props.segment.app)
  return parts
})

function toggle() {
  if (hasTitle.value) expanded.value = !expanded.value
}
</script>

<template>
  <article
    class="activity-card card"
    :class="{ expandable: hasTitle, expanded }"
    :style="{ '--rail': accent }"
  >
    <div class="card-body" @click="toggle">
      <div class="top-row">
        <div class="title-group">
          <strong class="seg-label">{{ segment.label || segment.app || '未命名活动' }}</strong>
          <span class="cat-tag" :style="{ color: accent }">
            {{ categoryName(segment.category) }}
          </span>
        </div>

        <div class="time-group tabular">
          <span class="time-range">{{ formatRange(segment.startedAt, segment.endedAt) }}</span>
          <span class="duration">{{ formatDuration(segment.durationMs) }}</span>
        </div>
      </div>

      <div class="meta-row">
        <div class="meta-left">
          <DeviceIcon v-if="segment.devicePlatform" :platform="segment.devicePlatform" />
          <span v-if="metaItems.length" class="meta-text">{{ metaItems.join(' · ') }}</span>
          <span v-if="segment.fragments > 1" class="frag-badge">合并 {{ segment.fragments }} 段</span>
        </div>

        <button
          v-if="hasTitle"
          type="button"
          class="expand-btn"
          :aria-expanded="expanded"
          @click.stop="toggle"
        >
          {{ expanded ? '收起标题' : '详情' }}
        </button>
      </div>

      <div v-if="expanded && hasTitle" class="full-title" @click.stop>
        <span class="full-title-k">窗口标题</span>
        <span class="full-title-v">{{ segment.title }}</span>
      </div>
    </div>
  </article>
</template>

<style scoped>
.activity-card {
  position: relative;
  overflow: hidden;
  border-left: 4px solid var(--rail);
  border-radius: var(--radius-md);
  transition: border-color 0.15s ease, background-color 0.15s ease;
}

.activity-card.expandable .card-body {
  cursor: pointer;
}

.activity-card.expandable:hover {
  background: var(--surface-hover);
}

.card-body {
  padding: 12px 14px;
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
  min-width: 0;
}

.seg-label {
  font-size: 14.5px;
  font-weight: 650;
  color: var(--ink);
  word-break: break-word;
}

.cat-tag {
  font-size: 11.5px;
  font-weight: 600;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  flex-shrink: 0;
}

.time-group {
  display: inline-flex;
  align-items: baseline;
  gap: 8px;
  font-size: 12.5px;
  flex-shrink: 0;
}

.time-range {
  color: var(--ink-muted);
}

.duration {
  font-weight: 600;
  color: var(--ink);
}

.meta-row {
  margin-top: 6px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.meta-left {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
  min-width: 0;
}

.meta-text {
  font-size: 12.5px;
  color: var(--ink-muted);
  word-break: break-all;
}

.frag-badge {
  font-size: 11.5px;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  color: var(--ink-secondary);
}

.expand-btn {
  border: 0;
  background: transparent;
  padding: 2px 6px;
  border-radius: 6px;
  font-size: 12px;
  color: var(--ink-muted);
  flex-shrink: 0;
}

.expand-btn:hover {
  background: var(--surface-subtle);
  color: var(--ink);
}

.full-title {
  margin-top: 9px;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  background: var(--surface-subtle);
  font-size: 12.5px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  cursor: text;
}

.full-title-k {
  font-size: 11px;
  color: var(--ink-faint);
}

.full-title-v {
  color: var(--ink-secondary);
  word-break: break-all;
}
</style>
