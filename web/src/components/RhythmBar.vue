<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import type { PlanResponse, Segment, Timeline } from '../api/types'
import { categoryColor, categoryName } from '../categories'
import { physiologicalDayBounds, todayKey } from '../lib/date'
import { formatClock, formatDuration, formatDurationShort, formatRange } from '../lib/format'
import { hourTicks, nowPosition, segmentsToBlocks } from '../lib/rhythm'

const props = defineProps<{
  timeline: Timeline
  planData?: PlanResponse | null
  activeCategory?: string | null
  highlightedSegmentId?: string | null
}>()

const emit = defineEmits<{
  selectSegment: [segmentId: string]
  selectCategory: [category: string | null]
}>()

const nowMs = ref(Date.now())
let ticker: number | null = null

onMounted(() => {
  ticker = window.setInterval(() => {
    if (document.visibilityState === 'visible') nowMs.value = Date.now()
  }, 60_000)
})

onUnmounted(() => {
  if (ticker !== null) window.clearInterval(ticker)
})

const bounds = computed<[number, number]>(() => {
  if (props.timeline.dayStartAt && props.timeline.dayEndAt) {
    return [props.timeline.dayStartAt, props.timeline.dayEndAt]
  }
  return physiologicalDayBounds(props.timeline.date)
})

const blocks = computed(() => segmentsToBlocks(props.timeline.segments, bounds.value[0], bounds.value[1]))
const ticks = computed(() => hourTicks(bounds.value[0], bounds.value[1], 6))
const isToday = computed(() => props.timeline.date === todayKey())
const nowPct = computed(() => (isToday.value ? nowPosition(nowMs.value, bounds.value[0], bounds.value[1]) : null))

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

const wakeClock = computed(() =>
  props.timeline.firstActiveAt && props.timeline.firstActiveAt > 0
    ? formatClock(props.timeline.firstActiveAt)
    : '--:--',
)

const investedMs = computed(() => props.planData?.todayInvestedMs ?? 0)
const plannedMs = computed(() => props.planData?.todayPlannedMs ?? 0)
const driftMs = computed(() => props.planData?.todayDriftMs ?? 0)

function onPickBlock(id: string) {
  focusedId.value = id
  emit('selectSegment', id)
}
</script>

<template>
  <section class="hero-card app-card" aria-label="今日节奏总览">
    <div class="hero-top">
      <div>
        <div class="hero-caption">{{ isToday ? '今日屏幕活跃' : '当日屏幕活跃' }}</div>
        <div class="hero-number tabular">{{ formatDuration(timeline.activeMs) }}</div>
        <div v-if="timeline.deviceTotals && timeline.deviceTotals.length > 1" class="device-split muted tabular">
          <span v-for="(d, idx) in timeline.deviceTotals" :key="d.deviceId || idx">
            <template v-if="idx > 0"> · </template>
            {{ d.deviceName || (d.platform.startsWith('android') ? 'Android' : '本机') }} {{ formatDurationShort(d.durationMs) }}
          </span>
        </div>
      </div>

      <div class="hero-pills tabular">
        <div class="stat-pill">
          <span class="muted">晨起</span>
          <strong>{{ wakeClock }}</strong>
        </div>
        <div v-if="plannedMs > 0 || investedMs > 0" class="stat-pill">
          <span class="muted">计划推进</span>
          <strong>{{ formatDurationShort(investedMs) }}</strong>
          <span v-if="plannedMs > 0" class="muted">/ {{ formatDurationShort(plannedMs) }}</span>
        </div>
        <div v-if="driftMs >= 20 * 60_000" class="stat-pill stat-pill-warn">
          <span>刷屏偏航</span>
          <strong>{{ formatDurationShort(driftMs) }}</strong>
        </div>
      </div>
    </div>

    <!-- Clean Pill-Rounded 24h Rhythm Bar -->
    <div class="bar-section">
      <div v-if="activeSeg" class="bar-inspect tabular">
        <span
          class="dot"
          :style="{ background: activeSeg.kind === 'offline' ? 'var(--ink-faint)' : categoryColor(activeSeg.category) }"
        ></span>
        <strong>{{ activeSeg.kind === 'offline' ? '离开屏幕' : activeSeg.label }}</strong>
        <span class="muted">{{ formatRange(activeSeg.startedAt, activeSeg.endedAt) }}</span>
        <span class="muted">· {{ formatDurationShort(activeSeg.durationMs) }}</span>
      </div>

      <svg class="bar-svg" viewBox="0 0 1000 22" preserveAspectRatio="none" role="group" aria-label="24 小时时间分布条">
        <defs>
          <clipPath id="rhythm-pill-clip">
            <rect x="0" y="3" width="1000" height="16" rx="8" />
          </clipPath>
          <pattern id="offline-hatch" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <rect width="8" height="8" fill="var(--surface-subtle)" />
            <line x1="0" y1="0" x2="0" y2="8" stroke="var(--border-strong)" stroke-width="1.5" opacity="0.5" />
          </pattern>
        </defs>

        <g clip-path="url(#rhythm-pill-clip)">
          <rect x="0" y="3" width="1000" height="16" fill="var(--surface-subtle)" />
          <rect
            v-for="b in blocks"
            :key="b.id"
            :x="b.left * 10"
            y="3"
            :width="Math.max(b.width * 10, 2.5)"
            height="16"
            :fill="b.kind === 'offline' ? 'url(#offline-hatch)' : categoryColor(b.category)"
            :opacity="
              activeCategory && b.category !== activeCategory
                ? 0.2
                : focusedId && focusedId !== b.id
                  ? 0.55
                  : 1
            "
            class="bar-seg"
            tabindex="0"
            role="button"
            :aria-label="`跳转到 ${b.category}`"
            @mouseenter="focusedId = b.id"
            @mouseleave="focusedId = null"
            @focus="focusedId = b.id"
            @blur="focusedId = null"
            @click="onPickBlock(b.id)"
            @keydown.enter.prevent="onPickBlock(b.id)"
          />
        </g>

        <g v-if="nowPct !== null">
          <line :x1="nowPct * 10" y1="0" :x2="nowPct * 10" y2="22" stroke="var(--ink)" stroke-width="2.5" stroke-linecap="round" />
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

    <!-- Soft Category Filter Pills -->
    <div v-if="timeline.totals.length" class="cat-pills tabular" role="toolbar" aria-label="按分类筛选">
      <button
        type="button"
        class="cat-pill"
        :class="{ active: !activeCategory }"
        @click="emit('selectCategory', null)"
      >
        全部
      </button>
      <button
        v-for="t in timeline.totals.slice(0, 6)"
        :key="t.category"
        type="button"
        class="cat-pill"
        :class="{ active: activeCategory === t.category }"
        @click="emit('selectCategory', activeCategory === t.category ? null : t.category)"
      >
        <span class="dot" :style="{ background: categoryColor(t.category) }"></span>
        <span>{{ categoryName(t.category) }}</span>
        <span class="cat-dur">{{ formatDurationShort(t.durationMs) }}</span>
      </button>
    </div>
  </section>
</template>

<style scoped>
.hero-card {
  background: var(--hero-bg);
  padding: 22px 24px 20px;
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.hero-top {
  display: flex;
  align-items: flex-end;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}

.hero-caption {
  font-size: 13px;
  font-weight: 600;
  color: var(--ink-muted);
}

.hero-number {
  margin-top: 2px;
  font-size: 32px;
  font-weight: 800;
  letter-spacing: -0.03em;
  line-height: 1.15;
  color: var(--ink);
}

.device-split {
  margin-top: 5px;
  font-size: 12.5px;
}

.hero-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.stat-pill {
  display: inline-flex;
  align-items: baseline;
  gap: 6px;
  padding: 7px 13px;
  border-radius: var(--radius-pill);
  background: var(--surface);
  border: 1px solid var(--border);
  font-size: 13px;
  color: var(--ink);
}

.stat-pill-warn {
  background: var(--danger-soft);
  border-color: transparent;
  color: var(--danger-text);
}

.bar-section {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.bar-inspect {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  color: var(--ink);
}

.bar-svg {
  display: block;
  width: 100%;
  height: 22px;
}

.bar-seg {
  cursor: pointer;
  transition: opacity 140ms ease;
}

.ticks {
  position: relative;
  height: 18px;
  font-size: 12px;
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

.cat-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
}

.cat-pill {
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

.cat-pill:hover {
  background: var(--surface-hover);
  color: var(--ink);
}

.cat-pill.active {
  background: var(--ink);
  border-color: var(--ink);
  color: var(--surface);
}

.cat-dur {
  opacity: 0.78;
}

@media (max-width: 640px) {
  .hero-card {
    padding: 18px 16px;
  }

  .hero-number {
    font-size: 26px;
  }

  .cat-pill {
    min-height: 38px;
  }
}
</style>
