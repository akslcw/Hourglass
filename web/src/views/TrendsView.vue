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

// Responsive SVG width so 390px mobile screens keep >= 11.5px legible SVG axis text!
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

watch(
  rangeDays,
  (n) => {
    void loadTrends(n)
  },
  { immediate: true },
)

const HOUR_MS = 3_600_000

const usedCategories = computed(() => {
  const seen = new Set<string>()
  for (const d of days.value) {
    for (const t of d.totals) {
      if (t.durationMs > 0) seen.add(t.category)
    }
  }
  return CATEGORIES.filter((c) => seen.has(c.key))
})

/** Completed physiological days (excludes incomplete `isToday` so partial days never skew wake/sleep averages!) */
const completedDays = computed(() =>
  days.value.filter((d) => !d.isToday && (d.activeMs > 0 || d.totals.some((t) => t.durationMs > 0))),
)

const sampleDaysForAvg = computed(() => (completedDays.value.length ? completedDays.value : days.value))

const totalActiveMs = computed(() => days.value.reduce((acc, d) => acc + d.activeMs, 0))
const avgActiveMs = computed(() =>
  sampleDaysForAvg.value.length
    ? sampleDaysForAvg.value.reduce((acc, d) => acc + d.activeMs, 0) / sampleDaysForAvg.value.length
    : 0,
)

function avgPhysiologicalClock(getter: (d: TrendDay) => number | null): { clock: string; count: number } {
  const offsets = completedDays.value
    .map(getter)
    .filter((v): v is number => v !== null && v > 0)
    .map((v) => physiologicalMinutes(v))
  if (!offsets.length) return { clock: '--:--', count: 0 }
  const avgOffset = offsets.reduce((a, b) => a + b, 0) / offsets.length
  return { clock: formatPhysiologicalOffset(avgOffset, true), count: offsets.length }
}

const avgWake = computed(() => avgPhysiologicalClock((d) => d.firstActiveAt))
const avgSleepOnset = computed(() => avgPhysiologicalClock((d) => d.lastActiveAt))

// Dynamic chart width matches container scale so 12px SVG axis text stays ~11.5-13px on both desktop & 390px mobile
const CHART_W = computed(() => (isMobileViewport.value ? 360 : 1220))
const BAR_H = 192
const BAR_PAD = { top: 14, right: 16, bottom: 28, left: 42 }
const barPlotW = computed(() => CHART_W.value - BAR_PAD.left - BAR_PAD.right)
const barPlotH = BAR_H - BAR_PAD.top - BAR_PAD.bottom

const maxHours = computed(() => {
  let maxMs = 0
  for (const d of days.value) {
    const sum = d.totals.reduce((s, t) => s + t.durationMs, 0)
    if (sum > maxMs) maxMs = sum
  }
  const h = Math.ceil(maxMs / HOUR_MS)
  return Math.max(4, h % 2 === 0 ? h : h + 1)
})

const yHourTicks = computed(() => {
  const max = maxHours.value
  const step = max <= 8 ? 2 : max <= 16 ? 4 : 6
  const out: { h: number; y: number }[] = []
  for (let h = 0; h <= max; h += step) {
    out.push({ h, y: BAR_PAD.top + barPlotH - (h / max) * barPlotH })
  }
  return out
})

const stackedBars = computed(() => {
  const list = days.value
  if (!list.length) return []
  const plotW = barPlotW.value
  const slotW = plotW / list.length
  const barW = Math.min(30, Math.max(5, slotW * 0.66))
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
        return {
          category: t.category,
          durationMs: t.durationMs,
          y: yTop,
          h: Math.max(0.5, yBottom - yTop),
          color: categoryColor(t.category),
        }
      })
    return {
      idx,
      day: d,
      cx,
      x,
      slotW,
      barW,
      stacks,
      totalMs: accMs,
      showLabel: idx === 0 || idx === list.length - 1 || idx % stride === 0,
    }
  })
})

const activeBarDay = computed(() =>
  selectedBarIdx.value !== null ? (days.value[selectedBarIdx.value] ?? null) : null,
)

// Physiological Day Rhythm Scatter (04:00 at top -> next day 04:00 at bottom)
const RHY_H = 200
const RHY_PAD = { top: 14, right: 16, bottom: 28, left: 52 }
const rhyPlotW = computed(() => CHART_W.value - RHY_PAD.left - RHY_PAD.right)
const rhyPlotH = RHY_H - RHY_PAD.top - RHY_PAD.bottom
const RHY_OFFSET_TICKS = [
  { offsetMin: 0, label: '04:00' },
  { offsetMin: 240, label: '08:00' },
  { offsetMin: 480, label: '12:00' },
  { offsetMin: 720, label: '16:00' },
  { offsetMin: 960, label: '20:00' },
  { offsetMin: 1200, label: '00:00' },
  { offsetMin: 1440, label: '+04:00' },
]

function physioMinToY(offsetMin: number): number {
  const clamped = Math.max(0, Math.min(1440, offsetMin))
  return RHY_PAD.top + (clamped / 1440) * rhyPlotH
}

const rhythmPoints = computed(() => {
  const list = days.value
  if (!list.length) return []
  const plotW = rhyPlotW.value
  const slotW = plotW / list.length
  const stride = list.length > 14 ? (isMobileViewport.value ? 6 : 4) : isMobileViewport.value ? 2 : 1

  return list.map((d, idx) => {
    const x = RHY_PAD.left + slotW * (idx + 0.5)
    const firstValid = d.firstActiveAt !== null && d.firstActiveAt > 0 ? d.firstActiveAt : null
    const lastValid = d.lastActiveAt !== null && d.lastActiveAt > 0 ? d.lastActiveAt : null
    const yFirst = firstValid !== null ? physioMinToY(physiologicalMinutes(firstValid)) : null
    const yLast = lastValid !== null ? physioMinToY(physiologicalMinutes(lastValid)) : null
    return {
      idx,
      day: d,
      x,
      slotW,
      firstValid,
      lastValid,
      yFirst,
      yLast,
      showLabel: idx === 0 || idx === list.length - 1 || idx % stride === 0,
    }
  })
})

const activeRhythmDay = computed(() =>
  selectedRhythmIdx.value !== null ? (days.value[selectedRhythmIdx.value] ?? null) : null,
)

function openDateInTimeline(date: string) {
  setSelectedDate(date)
  void router.push({ path: '/', query: { date } })
}
</script>

<template>
  <div class="trends-mosaic">
    <div class="page-headline-bar">
      <h1 class="page-h1">节律趋势与分类统计</h1>
      <span class="page-h1-sub">按生理日（04:00–次日 04:00）聚合，未结束的当日不计入醒睡均值</span>
    </div>

    <!-- Top Header & Range Bar -->
    <section class="mod">
      <div class="mod-head">
        <div class="mod-head-left">
          <span class="mod-tag">概览</span>
          <h2 class="mod-title">周期核心指标</h2>
        </div>

        <div class="range-switch" role="group" aria-label="选择统计周期">
          <button
            type="button"
            class="range-btn"
            :class="{ active: rangeDays === 7 }"
            @click="rangeDays = 7"
          >
            近 7 天
          </button>
          <button
            type="button"
            class="range-btn"
            :class="{ active: rangeDays === 30 }"
            @click="rangeDays = 30"
          >
            近 30 天
          </button>
        </div>
      </div>

      <div v-if="loading && !days.length" class="empty-state">正在读取趋势数据…</div>
      <div v-else-if="error && !days.length" class="empty-state">
        <strong class="text-accent">无法加载趋势数据</strong>
        <p>{{ error }}</p>
        <button type="button" class="btn btn-sm" @click="loadTrends(rangeDays)">重试</button>
      </div>

      <!-- 4-Cell Ruled KPI Strip (excludes incomplete today from wake/sleep averages!) -->
      <div v-else class="kpi-strip tabular">
        <div class="kpi-cell">
          <span class="kpi-lbl">周期总屏幕活跃</span>
          <strong class="kpi-val">{{ formatDuration(totalActiveMs) }}</strong>
          <span class="kpi-sub muted">共 {{ days.length }} 个生理日</span>
        </div>
        <div class="kpi-cell">
          <span class="kpi-lbl">日均屏幕活跃</span>
          <strong class="kpi-val">{{ formatDuration(avgActiveMs) }}</strong>
          <span class="kpi-sub muted">完整样本 {{ sampleDaysForAvg.length }} 天</span>
        </div>
        <div class="kpi-cell">
          <span class="kpi-lbl">平均生理晨起</span>
          <strong class="kpi-val">{{ avgWake.clock }}</strong>
          <span class="kpi-sub muted">基于 {{ avgWake.count }} 个完整日（不含今日）</span>
        </div>
        <div class="kpi-cell">
          <span class="kpi-lbl">平均最后活跃</span>
          <strong class="kpi-val">{{ avgSleepOnset.clock }}</strong>
          <span class="kpi-sub muted">跨零点归入当日晚间 · 样本 {{ avgSleepOnset.count }} 天</span>
        </div>
      </div>
    </section>

    <template v-if="days.length">
      <!-- Chart 1: Stacked Category Duration Bars -->
      <section class="mod">
        <div class="mod-head">
          <div class="mod-head-left">
            <span class="mod-tag">时长</span>
            <h2 class="mod-title">每日分类总时长（屏幕 + 生活记录）</h2>
          </div>
          <span class="muted" style="font-size: 12px">点选柱子查看明细或跳至当日</span>
        </div>

        <div class="chart-inspector tabular">
          <template v-if="activeBarDay">
            <strong>{{ activeBarDay.date }}</strong>
            <span v-if="activeBarDay.isToday" class="tag-chip">今日进行中</span>
            <span class="muted">屏幕 {{ formatDurationShort(activeBarDay.activeMs) }}</span>
            <span
              v-for="t in activeBarDay.totals.slice(0, 5)"
              :key="t.category"
              class="insp-cat"
            >
              <span class="swatch" :style="{ background: categoryColor(t.category) }"></span>
              {{ categoryName(t.category) }} <strong>{{ formatDurationShort(t.durationMs) }}</strong>
            </span>
            <span v-if="activeBarDay.totals.length > 5" class="muted">
              +{{ activeBarDay.totals.length - 5 }} 项其他分类
            </span>
            <button
              type="button"
              class="btn btn-sm jump-day-btn"
              @click="openDateInTimeline(activeBarDay.date)"
            >
              查看当日时间轴 →
            </button>
          </template>
          <span v-else class="muted">点选任意日期柱子查看分类构成</span>
        </div>

        <div class="svg-box">
          <svg
            class="chart-svg"
            :viewBox="`0 0 ${CHART_W} ${BAR_H}`"
            role="group"
            aria-label="每日分类时长堆叠柱状图"
          >
            <g v-for="tick in yHourTicks" :key="tick.h">
              <line
                :x1="BAR_PAD.left"
                :y1="tick.y"
                :x2="CHART_W - BAR_PAD.right"
                :y2="tick.y"
                stroke="var(--border-subtle)"
              />
              <text :x="BAR_PAD.left - 6" :y="tick.y + 4" text-anchor="end" class="axis-label">
                {{ tick.h }}h
              </text>
            </g>

            <g
              v-for="b in stackedBars"
              :key="b.day.date"
              class="bar-col"
              tabindex="0"
              role="button"
              :aria-label="`${b.day.date} 总计 ${formatDuration(b.totalMs)}`"
              @mouseenter="selectedBarIdx = b.idx"
              @focus="selectedBarIdx = b.idx"
              @click="selectedBarIdx = b.idx"
              @dblclick="openDateInTimeline(b.day.date)"
              @keydown.enter.prevent="openDateInTimeline(b.day.date)"
              @keydown.space.prevent="selectedBarIdx = b.idx"
            >
              <rect
                :x="b.cx - b.slotW / 2"
                :y="BAR_PAD.top"
                :width="b.slotW"
                :height="barPlotH"
                :fill="selectedBarIdx === b.idx ? 'var(--accent-soft)' : 'transparent'"
              />
              <rect
                v-for="s in b.stacks"
                :key="s.category"
                :x="b.x"
                :y="s.y"
                :width="b.barW"
                :height="s.h"
                :fill="s.color"
                :opacity="selectedBarIdx !== null && selectedBarIdx !== b.idx ? 0.55 : 1"
              />
              <text
                v-if="b.showLabel"
                :x="b.cx"
                :y="BAR_H - 8"
                text-anchor="middle"
                class="axis-label"
              >
                {{ formatShortDate(b.day.date) }}
              </text>
            </g>
          </svg>
        </div>

        <div v-if="usedCategories.length" class="legend">
          <span v-for="c in usedCategories" :key="c.key" class="legend-item">
            <span class="swatch" :style="{ background: c.color }"></span>
            <span>{{ c.name }}</span>
          </span>
        </div>
      </section>

      <!-- Chart 2: Physiological Wake / Sleep Rhythm (04:00 -> +04:00) -->
      <section class="mod">
        <div class="mod-head">
          <div class="mod-head-left">
            <span class="mod-tag">作息</span>
            <h2 class="mod-title">生理日醒睡边界（04:00 起算，凌晨熬夜不污染晨起）</h2>
          </div>
        </div>

        <div class="chart-inspector tabular">
          <template v-if="activeRhythmDay">
            <strong>{{ activeRhythmDay.date }}</strong>
            <span v-if="activeRhythmDay.isToday" class="tag-chip">今日进行中</span>
            <span>晨起首次活跃：<strong>{{ formatClock(activeRhythmDay.firstActiveAt) }}</strong></span>
            <span>
              {{ activeRhythmDay.isToday ? '当前最新活跃：' : '晚间最后活跃：' }}
              <strong>{{ formatClock(activeRhythmDay.lastActiveAt) }}</strong>
            </span>
            <button
              type="button"
              class="btn btn-sm jump-day-btn"
              @click="openDateInTimeline(activeRhythmDay.date)"
            >
              查看当日时间轴 →
            </button>
          </template>
          <span v-else class="muted">点选日期列查看晨起与晚间最后活跃时刻</span>
        </div>

        <div class="svg-box">
          <svg
            class="chart-svg"
            :viewBox="`0 0 ${CHART_W} ${RHY_H}`"
            role="group"
            aria-label="生理日醒睡时刻区间图"
          >
            <g v-for="t in RHY_OFFSET_TICKS" :key="t.offsetMin">
              <line
                :x1="RHY_PAD.left"
                :y1="physioMinToY(t.offsetMin)"
                :x2="CHART_W - RHY_PAD.right"
                :y2="physioMinToY(t.offsetMin)"
                :stroke="t.offsetMin === 1200 ? 'var(--accent)' : 'var(--border-subtle)'"
                :stroke-dasharray="t.offsetMin === 1200 ? '4 3' : undefined"
              />
              <text
                :x="RHY_PAD.left - 6"
                :y="physioMinToY(t.offsetMin) + 4"
                text-anchor="end"
                class="axis-label"
              >
                {{ t.label }}
              </text>
            </g>

            <g
              v-for="p in rhythmPoints"
              :key="p.day.date"
              class="rhythm-col"
              tabindex="0"
              role="button"
              :aria-label="`${p.day.date} 作息`"
              @mouseenter="selectedRhythmIdx = p.idx"
              @focus="selectedRhythmIdx = p.idx"
              @click="selectedRhythmIdx = p.idx"
              @keydown.enter.prevent="openDateInTimeline(p.day.date)"
              @keydown.space.prevent="selectedRhythmIdx = p.idx"
            >
              <rect
                :x="p.x - p.slotW / 2"
                :y="RHY_PAD.top"
                :width="p.slotW"
                :height="rhyPlotH"
                :fill="selectedRhythmIdx === p.idx ? 'var(--accent-soft)' : 'transparent'"
              />

              <line
                v-if="p.yFirst !== null && p.yLast !== null"
                :x1="p.x"
                :y1="p.yFirst"
                :x2="p.x"
                :y2="p.yLast"
                stroke="var(--ink-muted)"
                stroke-width="2.5"
                :opacity="selectedRhythmIdx === p.idx ? 0.9 : 0.4"
              />

              <rect
                v-if="p.yFirst !== null"
                :x="p.x - 4"
                :y="p.yFirst - 4"
                width="8"
                height="8"
                fill="#15803d"
                stroke="var(--surface)"
                stroke-width="1.5"
              />

              <rect
                v-if="p.yLast !== null"
                :x="p.x - 4"
                :y="p.yLast - 4"
                width="8"
                height="8"
                :fill="p.day.isToday ? 'var(--surface)' : 'var(--accent)'"
                :stroke="p.day.isToday ? 'var(--accent)' : 'var(--surface)'"
                :stroke-width="p.day.isToday ? 2 : 1.5"
              />

              <text
                v-if="p.showLabel"
                :x="p.x"
                :y="RHY_H - 8"
                text-anchor="middle"
                class="axis-label"
              >
                {{ formatShortDate(p.day.date) }}
              </text>
            </g>
          </svg>
        </div>

        <div class="legend">
          <span class="legend-item">
            <span class="swatch" style="background: #15803d"></span>
            <span>生理晨起（首个非睡眠活动）</span>
          </span>
          <span class="legend-item">
            <span class="swatch" style="background: var(--accent)"></span>
            <span>晚间最后活跃（空心框为今日进行中，虚线为 00:00 熬夜警戒线）</span>
          </span>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.trends-mosaic {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.range-switch {
  display: inline-flex;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-xs);
  overflow: hidden;
}

.range-btn {
  min-height: 22px;
  padding: 1px 10px;
  border: 0;
  background: var(--surface);
  font-size: 12px;
  font-weight: 700;
  color: var(--ink-secondary);
}

.range-btn + .range-btn {
  border-left: 1px solid var(--border-strong);
}

.range-btn.active {
  background: var(--ink);
  color: var(--surface);
}

.kpi-strip {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
}

.kpi-cell {
  padding: 10px 12px;
  border-right: 1px solid var(--border-subtle);
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.kpi-cell:last-child {
  border-right: 0;
}

.kpi-lbl {
  font-size: 12px;
  font-weight: 700;
  color: var(--ink-secondary);
}

.kpi-val {
  font-size: 20px;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: var(--ink);
}

.kpi-sub {
  font-size: 12px;
}

.chart-inspector {
  padding: 7px 10px;
  border-bottom: 1px solid var(--border-subtle);
  background: var(--surface);
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  font-size: 12.5px;
}

.insp-cat {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.jump-day-btn {
  margin-left: auto;
}

.svg-box {
  padding: 8px 10px 4px;
}

.chart-svg {
  width: 100%;
  height: auto;
  display: block;
}

.axis-label {
  fill: var(--ink-muted);
  font-size: 12px;
  font-weight: 600;
  font-variant-numeric: tabular-nums;
}

.bar-col,
.rhythm-col {
  cursor: pointer;
  outline: none;
}

.bar-col:focus-visible rect:first-child,
.rhythm-col:focus-visible rect:first-child {
  stroke: var(--accent);
  stroke-width: 1.5px;
}

.legend {
  padding: 7px 10px;
  border-top: 1px solid var(--border-subtle);
  background: var(--surface-subtle);
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
}

.legend-item {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-secondary);
}

@media (max-width: 768px) {
  .range-btn {
    min-height: 44px;
    min-width: 44px;
    padding: 6px 14px;
  }

  .kpi-strip {
    grid-template-columns: 1fr 1fr;
  }

  .kpi-cell:nth-child(2) {
    border-right: 0;
  }

  .kpi-cell:nth-child(-n + 2) {
    border-bottom: 1px solid var(--border-subtle);
  }

  .jump-day-btn {
    margin-left: 0;
  }
}
</style>
