<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, errorMessage } from '../api'
import type { TrendDay } from '../api/types'
import { CATEGORIES, categoryColor, categoryName } from '../categories'
import { useAppState } from '../composables/useAppState'
import { formatShortDate } from '../lib/date'
import { formatClock, formatDuration, minutesOfDay } from '../lib/format'

const { markReachable, markUnreachable } = useAppState()

const rangeDays = ref<7 | 30>(7)
const days = ref<TrendDay[]>([])
const loading = ref(true)
const error = ref<string | null>(null)

const hoveredBarIdx = ref<number | null>(null)
const hoveredRhythmIdx = ref<number | null>(null)

async function loadTrends(n: 7 | 30) {
  loading.value = true
  error.value = null
  try {
    const res = await api.trends(n)
    days.value = res.days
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

// Summary stats
const totalActiveMs = computed(() => days.value.reduce((acc, d) => acc + d.activeMs, 0))
const avgActiveMs = computed(() => (days.value.length ? totalActiveMs.value / days.value.length : 0))

function avgMinutesLabel(getter: (d: TrendDay) => number | null): string {
  const vals = days.value
    .map(getter)
    .filter((v): v is number => v !== null && v > 0)
    .map((v) => minutesOfDay(v))
  if (!vals.length) return '--:--'
  const avg = Math.round(vals.reduce((a, b) => a + b, 0) / vals.length)
  const h = Math.floor(avg / 60) % 24
  const m = avg % 60
  return `${String(h).padStart(2, '0')}:${String(m).padStart(2, '0')}`
}

const avgFirstActive = computed(() => avgMinutesLabel((d) => d.firstActiveAt))
const avgLastActive = computed(() => avgMinutesLabel((d) => d.lastActiveAt))

// Stacked bar chart geometry
const BAR_W = 760
const BAR_H = 230
const BAR_PAD = { top: 16, right: 16, bottom: 32, left: 42 }
const barPlotW = BAR_W - BAR_PAD.left - BAR_PAD.right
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
  const slotW = barPlotW / list.length
  const barW = Math.min(34, Math.max(8, slotW * 0.62))
  const order = new Map<string, number>(CATEGORIES.map((c, i) => [c.key, i]))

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
      barW,
      stacks,
      totalMs: accMs,
      showLabel: list.length <= 10 || idx === 0 || idx === list.length - 1 || idx % 5 === 0,
    }
  })
})

const hoveredBarDay = computed(() =>
  hoveredBarIdx.value !== null ? days.value[hoveredBarIdx.value] ?? null : null,
)

// Sleep / Rhythm scatter geometry (00:00 at top, 24:00 at bottom)
const RHY_W = 760
const RHY_H = 230
const RHY_PAD = { top: 16, right: 16, bottom: 32, left: 46 }
const rhyPlotW = RHY_W - RHY_PAD.left - RHY_PAD.right
const rhyPlotH = RHY_H - RHY_PAD.top - RHY_PAD.bottom
const RHY_HOURS = [0, 6, 12, 18, 24]

function minuteToY(min: number): number {
  const clamped = Math.max(0, Math.min(1440, min))
  return RHY_PAD.top + (clamped / 1440) * rhyPlotH
}

const rhythmPoints = computed(() => {
  const list = days.value
  if (!list.length) return []
  const slotW = rhyPlotW / list.length
  return list.map((d, idx) => {
    const x = RHY_PAD.left + slotW * (idx + 0.5)
    const firstValid = d.firstActiveAt !== null && d.firstActiveAt > 0 ? d.firstActiveAt : null
    const lastValid = d.lastActiveAt !== null && d.lastActiveAt > 0 ? d.lastActiveAt : null
    const yFirst = firstValid !== null ? minuteToY(minutesOfDay(firstValid)) : null
    const yLast = lastValid !== null ? minuteToY(minutesOfDay(lastValid)) : null
    return {
      idx,
      day: d,
      x,
      firstValid,
      lastValid,
      yFirst,
      yLast,
      showLabel: list.length <= 10 || idx === 0 || idx === list.length - 1 || idx % 5 === 0,
    }
  })
})

const hoveredRhythmDay = computed(() =>
  hoveredRhythmIdx.value !== null ? days.value[hoveredRhythmIdx.value] ?? null : null,
)
</script>

<template>
  <div class="trends-page">
    <div class="trends-head">
      <div>
        <h1 class="page-title">趋势与作息</h1>
        <p class="page-sub muted">观察最近一段时间的时间分配与每日起止节律</p>
      </div>

      <div class="range-toggle" role="group" aria-label="选择统计天数">
        <button
          type="button"
          class="toggle-btn"
          :class="{ active: rangeDays === 7 }"
          @click="rangeDays = 7"
        >
          近 7 天
        </button>
        <button
          type="button"
          class="toggle-btn"
          :class="{ active: rangeDays === 30 }"
          @click="rangeDays = 30"
        >
          近 30 天
        </button>
      </div>
    </div>

    <div v-if="loading && !days.length" class="card empty-state">正在加载趋势数据…</div>

    <div v-else-if="error && !days.length" class="card empty-state">
      <strong>无法加载趋势数据</strong>
      <p>{{ error }}</p>
      <button type="button" class="btn btn-sm retry-btn" @click="loadTrends(rangeDays)">重试</button>
    </div>

    <template v-else>
      <div class="kpi-grid tabular">
        <div class="kpi card">
          <span class="kpi-label muted">总屏幕活跃</span>
          <strong class="kpi-value">{{ formatDuration(totalActiveMs) }}</strong>
        </div>
        <div class="kpi card">
          <span class="kpi-label muted">日均活跃</span>
          <strong class="kpi-value">{{ formatDuration(avgActiveMs) }}</strong>
        </div>
        <div class="kpi card">
          <span class="kpi-label muted">平均首次活跃</span>
          <strong class="kpi-value">{{ avgFirstActive }}</strong>
        </div>
        <div class="kpi card">
          <span class="kpi-label muted">平均最后活跃</span>
          <strong class="kpi-value">{{ avgLastActive }}</strong>
        </div>
      </div>

      <!-- Stacked Bar Chart -->
      <section class="chart-card card">
        <div class="chart-head">
          <div>
            <h2 class="chart-title">每日分类时长</h2>
            <div v-if="hoveredBarDay" class="hover-info tabular">
              <strong>{{ hoveredBarDay.date }}</strong>
              <span class="muted">· 活跃 {{ formatDuration(hoveredBarDay.activeMs) }}</span>
              <span
                v-for="t in hoveredBarDay.totals.slice(0, 4)"
                :key="t.category"
                class="hover-cat"
              >
                <span class="dot" :style="{ background: categoryColor(t.category) }"></span>
                {{ categoryName(t.category) }} {{ formatDuration(t.durationMs) }}
              </span>
            </div>
            <div v-else class="hover-info muted">悬停柱子查看当日各分类详情</div>
          </div>
        </div>

        <svg class="chart-svg" :viewBox="`0 0 ${BAR_W} ${BAR_H}`" role="img" aria-label="每日分类时长堆叠柱状图">
          <!-- Y grid -->
          <g v-for="tick in yHourTicks" :key="tick.h">
            <line
              :x1="BAR_PAD.left"
              :y1="tick.y"
              :x2="BAR_W - BAR_PAD.right"
              :y2="tick.y"
              stroke="var(--border)"
              stroke-dasharray="3 3"
            />
            <text
              :x="BAR_PAD.left - 8"
              :y="tick.y + 4"
              text-anchor="end"
              class="axis-label"
            >
              {{ tick.h }}h
            </text>
          </g>

          <!-- Stacked bars -->
          <g
            v-for="b in stackedBars"
            :key="b.day.date"
            class="bar-col"
            @mouseenter="hoveredBarIdx = b.idx"
            @mouseleave="hoveredBarIdx = null"
          >
            <rect
              :x="b.cx - barPlotW / Math.max(days.length, 1) / 2"
              :y="BAR_PAD.top"
              :width="barPlotW / Math.max(days.length, 1)"
              :height="barPlotH"
              fill="transparent"
            />
            <rect
              v-for="s in b.stacks"
              :key="s.category"
              :x="b.x"
              :y="s.y"
              :width="b.barW"
              :height="s.h"
              rx="2"
              :fill="s.color"
              :opacity="hoveredBarIdx !== null && hoveredBarIdx !== b.idx ? 0.45 : 0.95"
            />
            <text
              v-if="b.showLabel"
              :x="b.cx"
              :y="BAR_H - 10"
              text-anchor="middle"
              class="axis-label"
            >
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

      <!-- Sleep / Rhythm Scatter Chart -->
      <section class="chart-card card">
        <div class="chart-head">
          <div>
            <h2 class="chart-title">作息节律（首次 / 最后活跃时间）</h2>
            <div v-if="hoveredRhythmDay" class="hover-info tabular">
              <strong>{{ hoveredRhythmDay.date }}</strong>
              <span>首次活跃 {{ formatClock(hoveredRhythmDay.firstActiveAt && hoveredRhythmDay.firstActiveAt > 0 ? hoveredRhythmDay.firstActiveAt : null) }}</span>
              <span>最后活跃 {{ formatClock(hoveredRhythmDay.lastActiveAt && hoveredRhythmDay.lastActiveAt > 0 ? hoveredRhythmDay.lastActiveAt : null) }}</span>
            </div>
            <div v-else class="hover-info muted">纵向展示每天 00:00 – 24:00 的首次与最后活跃时刻</div>
          </div>
        </div>

        <svg class="chart-svg" :viewBox="`0 0 ${RHY_W} ${RHY_H}`" role="img" aria-label="每日作息节律散点图">
          <g v-for="h in RHY_HOURS" :key="h">
            <line
              :x1="RHY_PAD.left"
              :y1="minuteToY(h * 60)"
              :x2="RHY_W - RHY_PAD.right"
              :y2="minuteToY(h * 60)"
              stroke="var(--border)"
              stroke-dasharray="3 3"
            />
            <text
              :x="RHY_PAD.left - 8"
              :y="minuteToY(h * 60) + 4"
              text-anchor="end"
              class="axis-label"
            >
              {{ String(h).padStart(2, '0') }}:00
            </text>
          </g>

          <g
            v-for="p in rhythmPoints"
            :key="p.day.date"
            class="rhythm-col"
            @mouseenter="hoveredRhythmIdx = p.idx"
            @mouseleave="hoveredRhythmIdx = null"
          >
            <rect
              :x="p.x - rhyPlotW / Math.max(days.length, 1) / 2"
              :y="RHY_PAD.top"
              :width="rhyPlotW / Math.max(days.length, 1)"
              :height="rhyPlotH"
              fill="transparent"
            />

            <line
              v-if="p.yFirst !== null && p.yLast !== null"
              :x1="p.x"
              :y1="p.yFirst"
              :x2="p.x"
              :y2="p.yLast"
              stroke="var(--accent)"
              stroke-width="3"
              stroke-linecap="round"
              :opacity="hoveredRhythmIdx === p.idx ? 0.65 : 0.28"
            />

            <circle
              v-if="p.yFirst !== null"
              :cx="p.x"
              :cy="p.yFirst"
              :r="hoveredRhythmIdx === p.idx ? 5.5 : 4.2"
              fill="#e9b44c"
              stroke="var(--surface)"
              stroke-width="1.5"
            />

            <circle
              v-if="p.yLast !== null"
              :cx="p.x"
              :cy="p.yLast"
              :r="hoveredRhythmIdx === p.idx ? 5.5 : 4.2"
              fill="#5c6bc0"
              stroke="var(--surface)"
              stroke-width="1.5"
            />

            <text
              v-if="p.showLabel"
              :x="p.x"
              :y="RHY_H - 10"
              text-anchor="middle"
              class="axis-label"
            >
              {{ formatShortDate(p.day.date) }}
            </text>
          </g>
        </svg>

        <div class="legend">
          <span class="legend-item">
            <span class="dot" style="background: #e9b44c"></span>
            <span>首次活跃</span>
          </span>
          <span class="legend-item">
            <span class="dot" style="background: #5c6bc0"></span>
            <span>最后活跃</span>
          </span>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.trends-page {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.trends-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.page-title {
  margin: 0;
  font-size: 20px;
  font-weight: 700;
}

.page-sub {
  margin: 3px 0 0;
  font-size: 13px;
}

.range-toggle {
  display: inline-flex;
  padding: 3px;
  border-radius: var(--radius-md);
  background: var(--surface-subtle);
  border: 1px solid var(--border);
}

.toggle-btn {
  padding: 5px 14px;
  border: 0;
  border-radius: 8px;
  background: transparent;
  font-size: 13px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.toggle-btn.active {
  background: var(--surface);
  color: var(--ink);
  box-shadow: var(--shadow-sm);
}

.kpi-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
}

.kpi {
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.kpi-label {
  font-size: 12px;
}

.kpi-value {
  font-size: 19px;
  font-weight: 700;
  color: var(--ink);
}

.chart-card {
  padding: 18px;
}

.chart-head {
  margin-bottom: 10px;
}

.chart-title {
  margin: 0;
  font-size: 15px;
  font-weight: 650;
}

.hover-info {
  margin-top: 4px;
  min-height: 20px;
  font-size: 12.5px;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px;
}

.hover-cat {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.chart-svg {
  width: 100%;
  height: auto;
  display: block;
}

.axis-label {
  fill: var(--ink-muted);
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}

.bar-col,
.rhythm-col {
  cursor: pointer;
}

.legend {
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px solid var(--border);
  display: flex;
  flex-wrap: wrap;
  gap: 14px;
}

.legend-item {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12.5px;
  color: var(--ink-secondary);
}

.retry-btn {
  margin-top: 12px;
}

@media (max-width: 720px) {
  .kpi-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
