<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api, errorMessage } from '../api'
import type { TrendDay } from '../api/types'
import { CATEGORIES, categoryColor, categoryName } from '../categories'
import { useAppState } from '../composables/useAppState'
import { formatShortDate } from '../lib/date'
import {
  formatClock,
  formatDuration,
  formatDurationShort,
  formatPhysiologicalOffset,
  physiologicalMinutes,
} from '../lib/format'

const router = useRouter()
const { setSelectedDate, markReachable, markUnreachable } = useAppState()

const rangeDays = ref<7 | 30>(7)
const days = ref<TrendDay[]>([])
const loading = ref(true)
const error = ref<string | null>(null)
const selectedBarIdx = ref<number | null>(null)
const selectedRhythmIdx = ref<number | null>(null)

const isMobileViewport = ref(typeof window !== 'undefined' ? window.innerWidth <= 640 : false)
function onResize() {
  isMobileViewport.value = window.innerWidth <= 640
}
onMounted(() => window.addEventListener('resize', onResize))
onUnmounted(() => window.removeEventListener('resize', onResize))

async function loadTrends(n: 7 | 30) {
  loading.value = true
  error.value = null
  try {
    const res = await api.trends(n)
    days.value = res.days
    selectedBarIdx.value = res.days.length ? res.days.length - 1 : null
    selectedRhythmIdx.value = res.days.length ? res.days.length - 1 : null
    markReachable()
  } catch (e) {
    markUnreachable(e)
    error.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

watch(rangeDays, (n) => void loadTrends(n), { immediate: true })

const HOUR_MS = 3_600_000
const usedCategories = computed(() => {
  const seen = new Set<string>()
  for (const d of days.value) for (const t of d.totals) if (t.durationMs > 0) seen.add(t.category)
  return CATEGORIES.filter((c) => seen.has(c.key))
})

const completedDays = computed(() =>
  days.value.filter((d) => !d.isToday && (d.activeMs > 0 || d.totals.some((t) => t.durationMs > 0))),
)
const sampleDays = computed(() => (completedDays.value.length ? completedDays.value : days.value))
const totalActiveMs = computed(() => days.value.reduce((acc, d) => acc + d.activeMs, 0))
const avgActiveMs = computed(() =>
  sampleDays.value.length ? sampleDays.value.reduce((a, d) => a + d.activeMs, 0) / sampleDays.value.length : 0,
)

function avgClock(getter: (d: TrendDay) => number | null): string {
  const vals = completedDays.value
    .map(getter)
    .filter((v): v is number => v !== null && v > 0)
    .map((v) => physiologicalMinutes(v))
  if (!vals.length) return '--:--'
  return formatPhysiologicalOffset(vals.reduce((a, b) => a + b, 0) / vals.length, true)
}

const avgWake = computed(() => avgClock((d) => d.firstActiveAt))
const avgSleep = computed(() => avgClock((d) => d.lastActiveAt))

const CHART_W = computed(() => (isMobileViewport.value ? 360 : 720))
const BAR_H = 210
const BAR_PAD = { top: 14, right: 12, bottom: 28, left: 38 }
const barPlotW = computed(() => CHART_W.value - BAR_PAD.left - BAR_PAD.right)
const barPlotH = BAR_H - BAR_PAD.top - BAR_PAD.bottom

const maxHours = computed(() => {
  let maxMs = 0
  for (const d of days.value) maxMs = Math.max(maxMs, d.totals.reduce((s, t) => s + t.durationMs, 0))
  const h = Math.ceil(maxMs / HOUR_MS)
  return Math.max(4, h % 2 === 0 ? h : h + 1)
})

const yHourTicks = computed(() => {
  const max = maxHours.value
  const step = max <= 8 ? 2 : max <= 16 ? 4 : 6
  const out: { h: number; y: number }[] = []
  for (let h = 0; h <= max; h += step) out.push({ h, y: BAR_PAD.top + barPlotH - (h / max) * barPlotH })
  return out
})

const stackedBars = computed(() => {
  const list = days.value
  if (!list.length) return []
  const slotW = barPlotW.value / list.length
  const barW = Math.min(28, Math.max(6, slotW * 0.54))
  const order = new Map<string, number>(CATEGORIES.map((c, i) => [c.key, i]))
  const stride = list.length > 14 ? (isMobileViewport.value ? 6 : 4) : isMobileViewport.value ? 2 : 1

  return list.map((d, idx) => {
    const cx = BAR_PAD.left + slotW * (idx + 0.5)
    const x = cx - barW / 2
    const sorted = [...d.totals].sort((a, b) => (order.get(a.category) ?? 99) - (order.get(b.category) ?? 99))
    let accMs = 0
    const stacks = sorted
      .filter((t) => t.durationMs > 0)
      .map((t) => {
        const yBottom = BAR_PAD.top + barPlotH - (accMs / (maxHours.value * HOUR_MS)) * barPlotH
        accMs += t.durationMs
        const yTop = BAR_PAD.top + barPlotH - (accMs / (maxHours.value * HOUR_MS)) * barPlotH
        return { category: t.category, y: yTop, h: Math.max(0.5, yBottom - yTop), color: categoryColor(t.category) }
      })
    return { idx, day: d, cx, x, slotW, barW, stacks, showLabel: idx === 0 || idx === list.length - 1 || idx % stride === 0 }
  })
})

const activeBarDay = computed(() => (selectedBarIdx.value !== null ? (days.value[selectedBarIdx.value] ?? null) : null))

const RHY_H = 216
const RHY_PAD = { top: 14, right: 12, bottom: 28, left: 48 }
const rhyPlotW = computed(() => CHART_W.value - RHY_PAD.left - RHY_PAD.right)
const rhyPlotH = RHY_H - RHY_PAD.top - RHY_PAD.bottom
const RHY_TICKS = [
  { min: 0, label: '04:00' },
  { min: 360, label: '10:00' },
  { min: 720, label: '16:00' },
  { min: 1080, label: '22:00' },
  { min: 1200, label: '00:00' },
  { min: 1440, label: '+04:00' },
]

function minToY(offsetMin: number): number {
  return RHY_PAD.top + (Math.max(0, Math.min(1440, offsetMin)) / 1440) * rhyPlotH
}

const rhythmPoints = computed(() => {
  const list = days.value
  if (!list.length) return []
  const slotW = rhyPlotW.value / list.length
  const stride = list.length > 14 ? (isMobileViewport.value ? 6 : 4) : isMobileViewport.value ? 2 : 1
  return list.map((d, idx) => {
    const x = RHY_PAD.left + slotW * (idx + 0.5)
    const yFirst = d.firstActiveAt && d.firstActiveAt > 0 ? minToY(physiologicalMinutes(d.firstActiveAt)) : null
    const yLast = d.lastActiveAt && d.lastActiveAt > 0 ? minToY(physiologicalMinutes(d.lastActiveAt)) : null
    return { idx, day: d, x, slotW, yFirst, yLast, showLabel: idx === 0 || idx === list.length - 1 || idx % stride === 0 }
  })
})

const activeRhythmDay = computed(() => (selectedRhythmIdx.value !== null ? (days.value[selectedRhythmIdx.value] ?? null) : null))

function openDate(date: string) {
  setSelectedDate(date)
  void router.push({ path: '/', query: { date } })
}
</script>

<template>
  <div class="trends-page">
    <div class="trends-head">
      <h1 class="page-title">趋势与作息</h1>
      <div class="seg-toggle" role="group" aria-label="切换周期">
        <button type="button" class="seg-btn" :class="{ active: rangeDays === 7 }" @click="rangeDays = 7">近 7 天</button>
        <button type="button" class="seg-btn" :class="{ active: rangeDays === 30 }" @click="rangeDays = 30">近 30 天</button>
      </div>
    </div>

    <div v-if="loading && !days.length" class="empty-state">正在加载…</div>
    <div v-else-if="error && !days.length" class="app-card empty-state">
      <p class="text-danger">{{ error }}</p>
      <button type="button" class="btn btn-soft btn-sm" @click="loadTrends(rangeDays)">重试</button>
    </div>

    <template v-else>
      <div class="kpi-grid tabular">
        <div class="app-card kpi-card">
          <span class="muted">日均屏幕活跃</span>
          <strong>{{ formatDuration(avgActiveMs) }}</strong>
        </div>
        <div class="app-card kpi-card">
          <span class="muted">平均晨起</span>
          <strong>{{ avgWake }}</strong>
        </div>
        <div class="app-card kpi-card">
          <span class="muted">平均最后活跃</span>
          <strong>{{ avgSleep }}</strong>
        </div>
        <div class="app-card kpi-card">
          <span class="muted">周期总活跃</span>
          <strong>{{ formatDuration(totalActiveMs) }}</strong>
        </div>
      </div>

      <section class="app-card chart-card">
        <div class="chart-top">
          <div>
            <h2>每日时间分布</h2>
            <div v-if="activeBarDay" class="inspect-line tabular">
              <strong>{{ activeBarDay.date }}</strong>
              <span v-for="t in activeBarDay.totals.slice(0, 4)" :key="t.category" class="insp-item">
                <span class="dot" :style="{ background: categoryColor(t.category) }"></span>
                {{ categoryName(t.category) }} {{ formatDurationShort(t.durationMs) }}
              </span>
            </div>
          </div>
          <button v-if="activeBarDay" type="button" class="btn btn-soft btn-sm" @click="openDate(activeBarDay.date)">
            看当天 →
          </button>
        </div>

        <svg class="chart-svg" :viewBox="`0 0 ${CHART_W} ${BAR_H}`" role="group" aria-label="每日时间分布">
          <g v-for="tick in yHourTicks" :key="tick.h">
            <line :x1="BAR_PAD.left" :y1="tick.y" :x2="CHART_W - BAR_PAD.right" :y2="tick.y" stroke="var(--border)" />
            <text :x="BAR_PAD.left - 8" :y="tick.y + 4" text-anchor="end" class="axis-txt">{{ tick.h }}h</text>
          </g>

          <g
            v-for="b in stackedBars"
            :key="b.day.date"
            class="col-hit"
            tabindex="0"
            role="button"
            @mouseenter="selectedBarIdx = b.idx"
            @click="selectedBarIdx = b.idx"
            @keydown.enter.prevent="openDate(b.day.date)"
          >
            <rect :x="b.cx - b.slotW / 2" :y="BAR_PAD.top" :width="b.slotW" :height="barPlotH" fill="transparent" />
            <rect
              v-for="s in b.stacks"
              :key="s.category"
              :x="b.x"
              :y="s.y"
              :width="b.barW"
              :height="s.h"
              :fill="s.color"
              :opacity="selectedBarIdx !== null && selectedBarIdx !== b.idx ? 0.45 : 1"
            />
            <text v-if="b.showLabel" :x="b.cx" :y="BAR_H - 8" text-anchor="middle" class="axis-txt">
              {{ formatShortDate(b.day.date) }}
            </text>
          </g>
        </svg>

        <div v-if="usedCategories.length" class="legend">
          <span v-for="c in usedCategories" :key="c.key" class="legend-item">
            <span class="dot" :style="{ background: c.color }"></span>
            <span>{{ c.name }}</span>
          </span>
        </div>
      </section>

      <section class="app-card chart-card">
        <div class="chart-top">
          <div>
            <h2>每日作息节律</h2>
            <div v-if="activeRhythmDay" class="inspect-line tabular">
              <strong>{{ activeRhythmDay.date }}</strong>
              <span>晨起 {{ formatClock(activeRhythmDay.firstActiveAt) }}</span>
              <span>{{ activeRhythmDay.isToday ? '最新活跃' : '晚间熄屏' }} {{ formatClock(activeRhythmDay.lastActiveAt) }}</span>
            </div>
          </div>
          <button v-if="activeRhythmDay" type="button" class="btn btn-soft btn-sm" @click="openDate(activeRhythmDay.date)">
            看当天 →
          </button>
        </div>

        <svg class="chart-svg" :viewBox="`0 0 ${CHART_W} ${RHY_H}`" role="group" aria-label="每日作息节律">
          <g v-for="t in RHY_TICKS" :key="t.min">
            <line
              :x1="RHY_PAD.left"
              :y1="minToY(t.min)"
              :x2="CHART_W - RHY_PAD.right"
              :y2="minToY(t.min)"
              :stroke="t.min === 1200 ? 'var(--danger)' : 'var(--border)'"
              :stroke-dasharray="t.min === 1200 ? '4 4' : undefined"
              :opacity="t.min === 1200 ? 0.55 : 1"
            />
            <text :x="RHY_PAD.left - 8" :y="minToY(t.min) + 4" text-anchor="end" class="axis-txt">{{ t.label }}</text>
          </g>

          <g
            v-for="p in rhythmPoints"
            :key="p.day.date"
            class="col-hit"
            tabindex="0"
            role="button"
            @mouseenter="selectedRhythmIdx = p.idx"
            @click="selectedRhythmIdx = p.idx"
            @keydown.enter.prevent="openDate(p.day.date)"
          >
            <rect :x="p.x - p.slotW / 2" :y="RHY_PAD.top" :width="p.slotW" :height="rhyPlotH" fill="transparent" />
            <line
              v-if="p.yFirst !== null && p.yLast !== null"
              :x1="p.x"
              :y1="p.yFirst"
              :x2="p.x"
              :y2="p.yLast"
              stroke="var(--accent)"
              stroke-width="3"
              stroke-linecap="round"
              :opacity="selectedRhythmIdx === p.idx ? 0.75 : 0.28"
            />
            <circle v-if="p.yFirst !== null" :cx="p.x" :cy="p.yFirst" r="4.5" fill="var(--ok)" stroke="var(--surface)" stroke-width="1.5" />
            <circle
              v-if="p.yLast !== null"
              :cx="p.x"
              :cy="p.yLast"
              r="4.5"
              :fill="p.day.isToday ? 'var(--surface)' : 'var(--accent)'"
              :stroke="p.day.isToday ? 'var(--accent)' : 'var(--surface)'"
              stroke-width="2"
            />
            <text v-if="p.showLabel" :x="p.x" :y="RHY_H - 8" text-anchor="middle" class="axis-txt">
              {{ formatShortDate(p.day.date) }}
            </text>
          </g>
        </svg>
      </section>
    </template>
  </div>
</template>

<style scoped>
.trends-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.trends-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.page-title {
  margin: 0;
  font-size: 22px;
  font-weight: 800;
  letter-spacing: -0.02em;
}

.seg-toggle {
  display: inline-flex;
  padding: 3px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
}

.seg-btn {
  min-height: 32px;
  padding: 0 14px;
  border: 0;
  border-radius: var(--radius-pill);
  background: transparent;
  font-size: 13px;
  font-weight: 600;
  color: var(--ink-muted);
}

.seg-btn.active {
  background: var(--surface);
  color: var(--ink);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08);
}

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.kpi-card {
  padding: 16px 18px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12.5px;
}

.kpi-card strong {
  font-size: 20px;
  font-weight: 700;
}

.chart-card {
  padding: 20px 22px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.chart-top {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.chart-top h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
}

.inspect-line {
  margin-top: 4px;
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
  font-size: 12.5px;
  color: var(--ink-secondary);
}

.insp-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.chart-svg {
  width: 100%;
  height: auto;
  display: block;
}

.axis-txt {
  fill: var(--ink-muted);
  font-size: 11.5px;
  font-variant-numeric: tabular-nums;
}

.col-hit {
  cursor: pointer;
}

.legend {
  display: flex;
  flex-wrap: wrap;
  gap: 12px;
  padding-top: 10px;
  border-top: 1px solid var(--border-subtle);
}

.legend-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  color: var(--ink-muted);
}

@media (max-width: 640px) {
  .kpi-grid {
    grid-template-columns: 1fr 1fr;
  }

  .chart-card {
    padding: 16px;
  }
}
</style>
