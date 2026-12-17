<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import type { Segment, Timeline } from '../api/types'
import { categoryColor, categoryName } from '../categories'
import { dayBounds, todayKey } from '../lib/date'
import { formatClock, formatDuration, formatRange } from '../lib/format'
import { hourTicks, nowPosition, segmentsToBlocks } from '../lib/rhythm'

const props = defineProps<{
  timeline: Timeline
}>()

const nowMs = ref(Date.now())
let ticker: number | null = null

onMounted(() => {
  ticker = window.setInterval(() => {
    if (document.visibilityState === 'visible') {
      nowMs.value = Date.now()
    }
  }, 60_000)
})

onUnmounted(() => {
  if (ticker !== null) window.clearInterval(ticker)
})

const bounds = computed(() => dayBounds(props.timeline.date))
const blocks = computed(() => segmentsToBlocks(props.timeline.segments, bounds.value[0], bounds.value[1]))
const ticks = computed(() => hourTicks(bounds.value[0], bounds.value[1], 3))
const isToday = computed(() => props.timeline.date === todayKey())
const nowPct = computed(() => (isToday.value ? nowPosition(nowMs.value, bounds.value[0], bounds.value[1]) : null))

const segById = computed(() => {
  const m = new Map<string, Segment>()
  for (const s of props.timeline.segments) m.set(s.id, s)
  return m
})

const hoveredId = ref<string | null>(null)
const hoveredSeg = computed(() => (hoveredId.value ? segById.value.get(hoveredId.value) ?? null : null))

const topCategories = computed(() => props.timeline.totals.slice(0, 5))
</script>

<template>
  <section class="rhythm-card card" aria-label="24 小时节奏条">
    <div class="rhythm-head">
      <div class="rhythm-title">今日节律</div>
      <div v-if="hoveredSeg" class="rhythm-hover tabular">
        <span
          class="dot"
          :style="{ background: hoveredSeg.kind === 'offline' ? 'var(--ink-faint)' : categoryColor(hoveredSeg.category) }"
        ></span>
        <span class="hover-label">{{ hoveredSeg.kind === 'offline' ? '离开屏幕' : hoveredSeg.label }}</span>
        <span class="muted">{{ formatRange(hoveredSeg.startedAt, hoveredSeg.endedAt) }}</span>
        <span class="muted">· {{ formatDuration(hoveredSeg.durationMs) }}</span>
      </div>
      <div v-else class="rhythm-sub tabular muted">
        <span>00:00 – 24:00</span>
      </div>
    </div>

    <div class="bar-wrap">
      <svg class="bar-svg" viewBox="0 0 1000 36" preserveAspectRatio="none" role="img" aria-label="24小时时间分布条">
        <defs>
          <pattern id="offline-hatch" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <rect width="8" height="8" fill="var(--surface-subtle)" />
            <line x1="0" y1="0" x2="0" y2="8" stroke="var(--border-strong)" stroke-width="2" opacity="0.65" />
          </pattern>
        </defs>

        <rect x="0" y="4" width="1000" height="28" rx="7" fill="var(--surface-subtle)" />

        <g>
          <rect
            v-for="b in blocks"
            :key="b.id"
            :x="b.left * 10"
            y="4"
            :width="Math.max(b.width * 10, 1.5)"
            height="28"
            :fill="b.kind === 'offline' ? 'url(#offline-hatch)' : categoryColor(b.category)"
            :opacity="hoveredId && hoveredId !== b.id ? 0.45 : b.kind === 'life' ? 0.88 : 1"
            class="bar-seg"
            @mouseenter="hoveredId = b.id"
            @mouseleave="hoveredId = null"
          />
        </g>

        <g v-if="nowPct !== null" class="now-marker">
          <line :x1="nowPct * 10" y1="0" :x2="nowPct * 10" y2="36" stroke="var(--accent)" stroke-width="2.5" />
          <circle :cx="nowPct * 10" cy="3" r="3" fill="var(--accent)" />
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
          {{ String(t.hour).padStart(2, '0') }}
        </span>
      </div>
    </div>

    <div class="summary-chips tabular">
      <div class="chip">
        <span class="chip-k">活跃时长</span>
        <strong class="chip-v">{{ formatDuration(timeline.activeMs) }}</strong>
      </div>
      <div class="chip">
        <span class="chip-k">离线时长</span>
        <strong class="chip-v">{{ formatDuration(timeline.offlineMs) }}</strong>
      </div>
      <div class="chip">
        <span class="chip-k">首次 / 最后活跃</span>
        <strong class="chip-v">
          {{ formatClock(timeline.firstActiveAt && timeline.firstActiveAt > 0 ? timeline.firstActiveAt : null) }}
          –
          {{ formatClock(timeline.lastActiveAt && timeline.lastActiveAt > 0 ? timeline.lastActiveAt : null) }}
        </strong>
      </div>
    </div>

    <div v-if="topCategories.length" class="cat-chips tabular">
      <span v-for="t in topCategories" :key="t.category" class="cat-pill">
        <span class="dot" :style="{ background: categoryColor(t.category) }"></span>
        <span>{{ categoryName(t.category) }}</span>
        <span class="muted">{{ formatDuration(t.durationMs) }}</span>
      </span>
    </div>
  </section>
</template>

<style scoped>
.rhythm-card {
  padding: 16px 18px 15px;
}

.rhythm-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  min-height: 22px;
  margin-bottom: 10px;
  flex-wrap: wrap;
}

.rhythm-title {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.rhythm-hover {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
}

.hover-label {
  font-weight: 600;
  color: var(--ink);
}

.rhythm-sub {
  font-size: 12px;
}

.bar-wrap {
  position: relative;
}

.bar-svg {
  display: block;
  width: 100%;
  height: 36px;
  border-radius: 7px;
  overflow: visible;
}

.bar-seg {
  transition: opacity 0.14s ease;
  cursor: pointer;
}

.ticks {
  position: relative;
  height: 18px;
  margin-top: 4px;
  font-size: 11px;
  color: var(--ink-faint);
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

.summary-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--border);
}

.chip {
  display: inline-flex;
  align-items: baseline;
  gap: 6px;
  padding: 5px 10px;
  border-radius: var(--radius-sm);
  background: var(--surface-subtle);
  font-size: 12.5px;
}

.chip-k {
  color: var(--ink-muted);
}

.chip-v {
  color: var(--ink);
  font-weight: 600;
}

.cat-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
  margin-top: 10px;
}

.cat-pill {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 3px 9px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border);
  background: var(--surface);
  font-size: 12px;
}
</style>
