<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, errorMessage } from '../api'
import type { AppSummary, PlanResponse, Segment, Timeline } from '../api/types'
import { categoryColor, categoryName } from '../categories'
import { useAppState } from '../composables/useAppState'
import { formatDateLabel, relativeDayName, todayKey } from '../lib/date'
import { formatDurationShort } from '../lib/format'
import ActivityCard from '../components/ActivityCard.vue'
import AppDetailModal from '../components/AppDetailModal.vue'
import LifeCard from '../components/LifeCard.vue'
import OfflineCard from '../components/OfflineCard.vue'
import RhythmBar from '../components/RhythmBar.vue'
import TrendsView from './TrendsView.vue'

const {
  selectedDate,
  stepSelectedDate,
  resetToToday,
  dismissedOfflineIds,
  markReachable,
  markUnreachable,
  showToast,
} = useAppState()

const scope = ref<'day' | 'week'>('day')
const viewMode = ref<'apps' | 'stream'>('apps')
const timeline = ref<Timeline | null>(null)
const planData = ref<PlanResponse | null>(null)
const loading = ref(true)
const error = ref<string | null>(null)
const classifyBusy = ref(false)
const filterCategory = ref<string | null>(null)
const filterDevice = ref<string | null>(null)
const selectedAppSummary = ref<AppSummary | null>(null)
const highlightedSegId = ref<string | null>(null)

const isToday = computed(() => selectedDate.value === todayKey())
const isFutureOrToday = computed(() => selectedDate.value >= todayKey())
const dateHeading = computed(() => {
  const rel = relativeDayName(selectedDate.value)
  const label = formatDateLabel(selectedDate.value)
  return rel ? `${rel} · ${label}` : label
})

async function loadDay(date = selectedDate.value, silent = false) {
  if (!silent) loading.value = true
  error.value = null
  try {
    const [tl, pl] = await Promise.all([api.timeline(date), api.plan(date)])
    if (date === selectedDate.value) {
      timeline.value = tl
      planData.value = pl
    }
    markReachable()
  } catch (e) {
    markUnreachable(e)
    error.value = errorMessage(e)
  } finally {
    if (!silent) loading.value = false
  }
}

watch(selectedDate, (d) => void loadDay(d, false), { immediate: true })

const deviceFilters = computed(() => {
  const list = timeline.value?.deviceTotals ?? []
  if (list.length <= 1) return []
  return list.map((d) => ({
    id: d.deviceId,
    label: d.deviceName || (d.platform.startsWith('android') ? 'Android' : '本机'),
  }))
})

const filteredAppSummaries = computed<AppSummary[]>(() => {
  const list = timeline.value?.appSummaries ?? []
  const out: AppSummary[] = []
  for (const app of list) {
    if (filterCategory.value && app.category !== filterCategory.value) continue
    if (filterDevice.value) {
      const devSegs = app.segments.filter((s) => (s.deviceId ?? '') === filterDevice.value)
      if (!devSegs.length) continue
      const devEntry = app.devices.find((d) => d.deviceId === filterDevice.value)
      const dur = devEntry ? devEntry.durationMs : devSegs.reduce((sum, s) => sum + s.durationMs, 0)
      out.push({
        ...app,
        totalMs: dur,
        sessionCount: devSegs.length,
        devices: devEntry ? [devEntry] : [],
        segments: devSegs,
      })
    } else {
      out.push(app)
    }
  }
  return out.sort((a, b) => b.totalMs - a.totalMs)
})

const maxAppMs = computed(() => Math.max(1, filteredAppSummaries.value[0]?.totalMs ?? 1))

const hasOtherApps = computed(() =>
  (timeline.value?.totals ?? []).some((t) => t.category === 'other' && t.durationMs >= 5 * 60_000),
)

async function runAIClassify() {
  if (classifyBusy.value) return
  classifyBusy.value = true
  try {
    const res = await api.classifyAI()
    if (res.classified.length > 0) {
      showToast(`AI 已自动归类 ${res.classified.length} 个应用（刷新 ${res.totalUpdatedSpans} 条记录）`, 'ok')
      await loadDay(selectedDate.value, true)
    } else {
      showToast('未发现需要重新归类的应用', 'info')
    }
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    classifyBusy.value = false
  }
}

const lifeAndOfflineSegments = computed<Segment[]>(() => {
  if (!timeline.value) return []
  return timeline.value.segments
    .filter((s) => {
      if (s.kind === 'activity') return false
      if (s.kind === 'offline' && dismissedOfflineIds.has(s.id)) return false
      if (filterCategory.value && s.category !== filterCategory.value) return false
      return true
    })
    .sort((a, b) => b.startedAt - a.startedAt)
})

const filteredSegments = computed<Segment[]>(() => {
  if (!timeline.value) return []
  const list = timeline.value.segments.filter((s) => {
    if (s.kind === 'offline' && dismissedOfflineIds.has(s.id)) return false
    if (filterCategory.value && s.category !== filterCategory.value) return false
    if (filterDevice.value) {
      if (s.kind !== 'activity') return false
      if ((s.deviceId ?? '') !== filterDevice.value) return false
    }
    return true
  })
  return [...list].sort((a, b) => (isToday.value ? b.startedAt - a.startedAt : a.startedAt - b.startedAt))
})
</script>

<template>
  <div class="review-page">
    <div class="review-top">
      <div class="seg-switch" role="tablist" aria-label="回看维度">
        <button type="button" :class="{ active: scope === 'day' }" @click="scope = 'day'">日视图</button>
        <button type="button" :class="{ active: scope === 'week' }" @click="scope = 'week'">周趋势</button>
      </div>

      <div v-if="scope === 'day'" class="date-ctl">
        <button type="button" class="day-arrow" aria-label="前一天" @click="stepSelectedDate(-1)">
          <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
            <path d="M10 3.5 5.5 8 10 12.5" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </button>
        <span class="date-txt tabular">{{ dateHeading }}</span>
        <button type="button" class="day-arrow" aria-label="后一天" :disabled="isFutureOrToday" @click="stepSelectedDate(1)">
          <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
            <path d="M6 3.5 10.5 8 6 12.5" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </button>
        <button v-if="!isToday" type="button" class="btn btn-soft btn-sm" @click="resetToToday">今天</button>
      </div>
    </div>

    <TrendsView v-if="scope === 'week'" />

    <template v-else>
      <RhythmBar
        v-if="timeline"
        :timeline="timeline"
        :plan-data="planData"
        :active-category="filterCategory"
        :highlighted-segment-id="highlightedSegId"
        @select-segment="(id) => (highlightedSegId = id)"
        @select-category="(c) => (filterCategory = c)"
      />

      <div class="filter-bar">
        <div class="seg-switch">
          <button type="button" :class="{ active: viewMode === 'apps' }" @click="viewMode = 'apps'">使用排行</button>
          <button type="button" :class="{ active: viewMode === 'stream' }" @click="viewMode = 'stream'">完整时间流</button>
        </div>

        <div v-if="deviceFilters.length || hasOtherApps" class="dev-pills">
          <button
            v-if="hasOtherApps"
            type="button"
            class="dev-pill is-ai"
            :disabled="classifyBusy"
            @click="runAIClassify"
          >
            {{ classifyBusy ? 'AI 归类中…' : 'AI 归类「其他」' }}
          </button>
          <button v-if="deviceFilters.length" type="button" class="dev-pill" :class="{ active: filterDevice === null }" @click="filterDevice = null">全部</button>
          <button
            v-for="d in deviceFilters"
            :key="d.id"
            type="button"
            class="dev-pill"
            :class="{ active: filterDevice === d.id }"
            @click="filterDevice = filterDevice === d.id ? null : d.id"
          >
            {{ d.label }}
          </button>
        </div>
      </div>

      <div v-if="loading && !timeline" class="empty-state">正在加载…</div>
      <div v-else-if="error && !timeline" class="app-card empty-state">
        <p class="text-danger">{{ error }}</p>
        <button type="button" class="btn btn-soft btn-sm" @click="loadDay(selectedDate, false)">重试</button>
      </div>

      <template v-else-if="viewMode === 'apps'">
        <div v-if="filteredAppSummaries.length" class="app-card module-card">
          <button
            v-for="mod in filteredAppSummaries"
            :key="mod.key"
            type="button"
            class="module-row"
            @click="selectedAppSummary = mod"
          >
            <span
              class="module-icon"
              :style="{ background: categoryColor(mod.category) + '1f', color: categoryColor(mod.category) }"
              aria-hidden="true"
            >
              {{ mod.label.slice(0, 1).toUpperCase() }}
            </span>
            <div class="module-body">
              <div class="module-top">
                <span class="module-name">{{ mod.label }}</span>
                <span class="module-cat muted">{{ categoryName(mod.category) }}</span>
                <strong class="module-dur tabular">{{ formatDurationShort(mod.totalMs) }}</strong>
              </div>
              <div class="module-bar-track">
                <div
                  class="module-bar-fill"
                  :style="{
                    width: Math.max(4, Math.round((mod.totalMs / maxAppMs) * 100)) + '%',
                    background: categoryColor(mod.category),
                  }"
                ></div>
              </div>
            </div>
          </button>
        </div>

        <template v-if="lifeAndOfflineSegments.length && !filterDevice">
          <template v-for="seg in lifeAndOfflineSegments" :key="seg.id">
            <LifeCard
              v-if="seg.kind === 'life'"
              :segment="seg"
              :date="selectedDate"
              :tasks="planData?.tasks"
              :highlighted="highlightedSegId === seg.id"
              @changed="loadDay(selectedDate, true)"
            />
            <OfflineCard
              v-else
              :segment="seg"
              :highlighted="highlightedSegId === seg.id"
              @created="loadDay(selectedDate, true)"
            />
          </template>
        </template>
      </template>

      <div v-else class="stream-list">
        <template v-for="seg in filteredSegments" :key="seg.id">
          <ActivityCard
            v-if="seg.kind === 'activity'"
            :segment="seg"
            :tasks="planData?.tasks"
            :highlighted="highlightedSegId === seg.id"
            @changed="loadDay(selectedDate, true)"
          />
          <LifeCard
            v-else-if="seg.kind === 'life'"
            :segment="seg"
            :date="selectedDate"
            :tasks="planData?.tasks"
            :highlighted="highlightedSegId === seg.id"
            @changed="loadDay(selectedDate, true)"
          />
          <OfflineCard
            v-else
            :segment="seg"
            :highlighted="highlightedSegId === seg.id"
            @created="loadDay(selectedDate, true)"
          />
        </template>
      </div>

      <AppDetailModal
        v-if="selectedAppSummary && timeline"
        :summary="selectedAppSummary"
        :date="selectedDate"
        :day-start-at="timeline.dayStartAt"
        :day-end-at="timeline.dayEndAt"
        :day-active-ms="timeline.activeMs"
        @close="selectedAppSummary = null"
        @changed="loadDay(selectedDate, true)"
      />
    </template>
  </div>
</template>

<style scoped>
.review-page {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.review-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 10px;
}

.seg-switch {
  display: inline-flex;
  padding: 3px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
}

.seg-switch button {
  border: 0;
  background: transparent;
  padding: 5px 13px;
  border-radius: var(--radius-pill);
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-muted);
}

.seg-switch button.active {
  background: var(--surface);
  color: var(--ink);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08);
}

.date-ctl {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.day-arrow {
  width: 28px;
  height: 28px;
  border-radius: 50%;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--ink);
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.day-arrow svg {
  width: 14px;
  height: 14px;
}

.date-txt {
  font-size: 13.5px;
  font-weight: 700;
}

.filter-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 8px;
}

.dev-pills {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.dev-pill {
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border);
  background: var(--surface);
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-muted);
}

.dev-pill.active {
  background: var(--btn-primary-bg);
  color: var(--btn-primary-ink);
  border-color: transparent;
}

.dev-pill.is-ai {
  background: var(--accent-soft);
  border-color: color-mix(in srgb, var(--accent) 45%, transparent);
  color: var(--accent-text);
}

.module-card {
  overflow: hidden;
}

.module-row {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 16px;
  border: 0;
  border-bottom: 1px solid var(--border-subtle);
  background: transparent;
  text-align: left;
}

.module-row:last-child {
  border-bottom: 0;
}

.module-row:hover {
  background: var(--surface-subtle);
}

.module-icon {
  width: 34px;
  height: 34px;
  border-radius: 10px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-weight: 700;
  font-size: 14px;
  flex-shrink: 0;
}

.module-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.module-top {
  display: flex;
  align-items: baseline;
  gap: 6px;
}

.module-name {
  font-size: 13.5px;
  font-weight: 600;
}

.module-cat {
  font-size: 11.5px;
}

.module-dur {
  margin-left: auto;
  font-size: 13px;
}

.module-bar-track {
  height: 4px;
  border-radius: 99px;
  background: var(--surface-subtle);
  overflow: hidden;
}

.module-bar-fill {
  height: 100%;
  border-radius: 99px;
}

.stream-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}
</style>
