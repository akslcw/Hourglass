<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import type { Segment, Timeline } from '../api/types'
import { categoryColor, categoryName } from '../categories'
import { formatDateLabel, physiologicalDayBounds, todayKey } from '../lib/date'
import { formatDurationShort, formatRange } from '../lib/format'
import { hourTicks, nowPosition, segmentsToBlocks } from '../lib/rhythm'

const props = defineProps<{
  timeline: Timeline
  activeCategory?: string | null
  highlightedSegmentId?: string | null
}>()

const emit = defineEmits<{
  selectSegment: [segmentId: string]
  selectCategory: [category: string | null]
}>()

const nowMs = ref(Date.now())
const isNarrow = ref(typeof window !== 'undefined' ? window.innerWidth <= 520 : false)
let ticker: number | null = null

function onResize() {
  isNarrow.value = window.innerWidth <= 520
}

onMounted(() => {
  window.addEventListener('resize', onResize)
  ticker = window.setInterval(() => {
    if (document.visibilityState === 'visible') {
      nowMs.value = Date.now()
    }
  }, 60_000)
})

onUnmounted(() => {
  window.removeEventListener('resize', onResize)
  if (ticker !== null) window.clearInterval(ticker)
})

const bounds = computed<[number, number]>(() => {
  if (props.timeline.dayStartAt && props.timeline.dayEndAt) {
    return [props.timeline.dayStartAt, props.timeline.dayEndAt]
  }
  return physiologicalDayBounds(props.timeline.date)
})

const blocks = computed(() => segmentsToBlocks(props.timeline.segments, bounds.value[0], bounds.value[1]))
const ticks = computed(() => hourTicks(bounds.value[0], bounds.value[1], isNarrow.value ? 6 : 4))
const isToday = computed(() => props.timeline.date === todayKey())
const nowPct = computed(() => (isToday.value ? nowPosition(nowMs.value, bounds.value[0], bounds.value[1]) : null))

const titleLabel = computed(() =>
  isToday.value ? '今日生理节律' : `${formatDateLabel(props.timeline.date)} 节律`,
)

const segById = computed(() => {
  const m = new Map<string, Segment>()
  for (const s of props.timeline.segments) m.set(s.id, s)
  return m
})

const focusedId = ref<string | null>(null)
const activeSeg = computed(() => {
  const id = focusedId.value ?? props.highlightedSegmentId ?? null
  return id ? (segById.value.get(id) ?? null) : null
})

function onPickBlock(id: string) {
  focusedId.value = id
  emit('selectSegment', id)
}
</script>

<template>
  <section class="mod rhythm-mod" aria-label="24 小时生理节律条">
    <div class="mod-head">
      <div class="mod-head-left">
        <span class="mod-tag">节律</span>
        <h2 class="mod-title">{{ titleLabel }}</h2>
      </div>

      <div v-if="activeSeg" class="rhythm-inspect tabular">
        <span
          class="swatch"
          :style="{ background: activeSeg.kind === 'offline' ? 'var(--border-strong)' : categoryColor(activeSeg.category) }"
        ></span>
        <strong>{{ activeSeg.kind === 'offline' ? '离开屏幕' : activeSeg.label }}</strong>
        <span class="muted">{{ formatRange(activeSeg.startedAt, activeSeg.endedAt) }}</span>
        <span>({{ formatDurationShort(activeSeg.durationMs) }})</span>
      </div>
      <div v-else class="rhythm-hint muted tabular">点选色块跳转对应记录 · 04:00–次日04:00</div>
    </div>

    <div class="rhythm-body">
      <div class="bar-wrap">
        <svg class="bar-svg" viewBox="0 0 1000 28" preserveAspectRatio="none" role="group" aria-label="生理日时间分布色带">
          <defs>
            <pattern id="offline-hatch" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
              <rect width="8" height="8" fill="var(--surface-subtle)" />
              <line x1="0" y1="0" x2="0" y2="8" stroke="var(--border)" stroke-width="2" />
            </pattern>
          </defs>

          <rect x="0" y="2" width="1000" height="24" fill="var(--surface-subtle)" stroke="var(--border)" stroke-width="1" />

          <g>
            <rect
              v-for="b in blocks"
              :key="b.id"
              :x="b.left * 10"
              y="2"
              :width="Math.max(b.width * 10, 2)"
              height="24"
              :fill="b.kind === 'offline' ? 'url(#offline-hatch)' : categoryColor(b.category)"
              :opacity="
                activeCategory && b.category !== activeCategory
                  ? 0.22
                  : focusedId && focusedId !== b.id
                    ? 0.55
                    : 1
              "
              class="bar-seg"
              tabindex="0"
              role="button"
              :aria-label="`定位到时间段 ${b.category}`"
              @mouseenter="focusedId = b.id"
              @mouseleave="focusedId = null"
              @focus="focusedId = b.id"
              @blur="focusedId = null"
              @click="onPickBlock(b.id)"
              @keydown.enter.prevent="onPickBlock(b.id)"
              @keydown.space.prevent="onPickBlock(b.id)"
            />
          </g>

          <g v-if="nowPct !== null" class="now-marker">
            <line :x1="nowPct * 10" y1="0" :x2="nowPct * 10" y2="28" stroke="var(--accent)" stroke-width="3" />
          </g>
        </svg>

        <div class="ticks tabular" aria-hidden="true">
          <span
            v-for="t in ticks"
            :key="t.hour"
            class="tick"
            :class="{ 'tick-first': t.hour === 0, 'tick-last': t.hour === 24 }"
            :style="{ left: `${t.left}%` }"
          >
            {{ t.label }}:00
          </span>
        </div>
      </div>

      <!-- Clickable category filter bar (includes both screen activity and life durations) -->
      <div v-if="timeline.totals.length" class="cat-filter-strip tabular" role="toolbar" aria-label="按分类筛选时间轴">
        <button
          type="button"
          class="cat-btn"
          :class="{ active: !activeCategory }"
          @click="emit('selectCategory', null)"
        >
          全部
        </button>
        <button
          v-for="t in timeline.totals"
          :key="t.category"
          type="button"
          class="cat-btn"
          :class="{ active: activeCategory === t.category }"
          @click="emit('selectCategory', activeCategory === t.category ? null : t.category)"
        >
          <span class="swatch" :style="{ background: categoryColor(t.category) }"></span>
          <span>{{ categoryName(t.category) }}</span>
          <strong class="cat-dur">{{ formatDurationShort(t.durationMs) }}</strong>
        </button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.rhythm-body {
  padding: 8px 10px;
}

.rhythm-inspect {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  min-width: 0;
  flex-wrap: wrap;
}

.rhythm-hint {
  font-size: 12px;
}

.bar-wrap {
  position: relative;
}

.bar-svg {
  display: block;
  width: 100%;
  height: 28px;
}

.bar-seg {
  cursor: pointer;
  outline: none;
}

.bar-seg:focus-visible {
  stroke: var(--ink);
  stroke-width: 2px;
}

.ticks {
  position: relative;
  height: 16px;
  margin-top: 3px;
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-muted);
}

.tick {
  position: absolute;
  transform: translateX(-50%);
}

.tick-first {
  transform: translateX(0);
}

.tick-last {
  transform: translateX(-100%);
}

.cat-filter-strip {
  margin-top: 8px;
  padding-top: 7px;
  border-top: 1px solid var(--border-subtle);
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.cat-btn {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  min-height: 24px;
  padding: 2px 8px;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs);
  background: var(--surface);
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.cat-btn:hover {
  background: var(--surface-hover);
  border-color: var(--border-strong);
}

.cat-btn.active {
  background: var(--ink);
  border-color: var(--ink);
  color: var(--surface);
}

.cat-dur {
  font-weight: 700;
}

@media (max-width: 768px) {
  .rhythm-hint {
    display: none;
  }

  .cat-btn {
    min-height: 44px;
    min-width: 44px;
    padding: 6px 12px;
  }
}
</style>
