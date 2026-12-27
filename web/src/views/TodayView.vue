<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api, errorMessage } from '../api'
import type { AppSummary, PlanResponse, Segment, Timeline } from '../api/types'
import { CATEGORIES, categoryColor, categoryName } from '../categories'
import { useAppState } from '../composables/useAppState'
import { useVisibilityPoll } from '../composables/useVisibilityPoll'
import { formatDateLabel, physiologicalDayBounds, relativeDayName, todayKey } from '../lib/date'
import { clockToMs, formatClock, formatDurationShort } from '../lib/format'
import ActivityCard from '../components/ActivityCard.vue'
import AppDetailModal from '../components/AppDetailModal.vue'
import AssistantPanel from '../components/AssistantPanel.vue'
import LifeCard from '../components/LifeCard.vue'
import OfflineCard from '../components/OfflineCard.vue'
import OrbitCard from '../components/OrbitCard.vue'
import RhythmBar from '../components/RhythmBar.vue'

const route = useRoute()
const {
  selectedDate,
  setSelectedDate,
  stepSelectedDate,
  resetToToday,
  dismissedOfflineIds,
  markReachable,
  markUnreachable,
  showToast,
} = useAppState()

watch(
  () => route.query.date,
  (q) => {
    if (typeof q === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(q) && q !== selectedDate.value) {
      setSelectedDate(q)
    }
  },
  { immediate: true },
)

const timeline = ref<Timeline | null>(null)
const planData = ref<PlanResponse | null>(null)
const loading = ref(true)
const error = ref<string | null>(null)

// Floating Mentor Sheet (v-show preserves conversation & review state)
const mentorOpen = ref(false)

// Timeline filters, view mode & module detail modal
const viewMode = ref<'apps' | 'stream'>('apps')
const filterCategory = ref<string | null>(null)
const filterDevice = ref<string | null>(null)
const selectedAppSummary = ref<AppSummary | null>(null)
const highlightedSegId = ref<string | null>(null)
const showAllRows = ref(false)
const DEFAULT_VISIBLE = 8

// Clean Quick-Note bar
const quickText = ref('')
const quickTaskId = ref('')
const quickBusy = ref(false)
const structuredMode = ref(false)
const addCategory = ref('meal')
const addStart = ref('12:00')
const addEnd = ref('12:30')

const isToday = computed(() => selectedDate.value === todayKey())
const isFutureOrToday = computed(() => selectedDate.value >= todayKey())

const dateHeading = computed(() => {
  const rel = relativeDayName(selectedDate.value)
  const label = formatDateLabel(selectedDate.value)
  return rel ? `${rel} · ${label}` : label
})

function toggleStructuredMode() {
  if (!structuredMode.value) {
    const now = Date.now()
    addEnd.value = formatClock(now)
    addStart.value = formatClock(now - 30 * 60_000)
  }
  structuredMode.value = !structuredMode.value
}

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

const visibleSegments = computed(() =>
  showAllRows.value || filterCategory.value || filterDevice.value
    ? filteredSegments.value
    : filteredSegments.value.slice(0, DEFAULT_VISIBLE),
)

const hiddenCount = computed(() => Math.max(0, filteredSegments.value.length - visibleSegments.value.length))

async function loadAll(date = selectedDate.value, silent = false) {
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
    loading.value = false
  }
}

watch(
  selectedDate,
  (d) => {
    filterCategory.value = null
    highlightedSegId.value = null
    showAllRows.value = false
    void loadAll(d, false)
  },
  { immediate: true },
)

useVisibilityPoll(
  () => {
    if (selectedDate.value === todayKey()) return loadAll(selectedDate.value, true)
  },
  60_000,
  false,
)

async function submitQuickCapture() {
  if (quickBusy.value) return
  if (!structuredMode.value) {
    const text = quickText.value.trim()
    if (!text) return
    quickBusy.value = true
    try {
      const [dayStart, dayEnd] = physiologicalDayBounds(selectedDate.value)
      const now = Date.now()
      const atMs = isToday.value ? now : Math.min(now, dayEnd - 60_000, dayStart + 16 * 3_600_000)
      const res = await api.note(text, atMs, quickTaskId.value || undefined)
      markReachable()
      quickText.value = ''
      showToast(`已记下「${res.entry.title}」`, 'ok', 6000, {
        label: '撤销',
        action: async () => {
          await api.deleteLifeEntry(res.entry.id)
          await loadAll(selectedDate.value, true)
        },
      })
      await loadAll(selectedDate.value, true)
    } catch (e) {
      markUnreachable(e)
      showToast(errorMessage(e), 'error')
    } finally {
      quickBusy.value = false
    }
    return
  }

  const [dayStart] = physiologicalDayBounds(selectedDate.value)
  const startedAt = clockToMs(dayStart, addStart.value)
  const endedAt = clockToMs(dayStart, addEnd.value)
  if (startedAt === null || endedAt === null || endedAt <= startedAt) {
    showToast('请检查开始与结束时间', 'error')
    return
  }
  quickBusy.value = true
  try {
    const title = quickText.value.trim() || categoryName(addCategory.value)
    const created = await api.createLifeEntry({
      startedAt,
      endedAt,
      category: addCategory.value,
      title,
      note: '',
      taskId: quickTaskId.value || undefined,
    })
    markReachable()
    quickText.value = ''
    structuredMode.value = false
    showToast(`已记下「${title}」`, 'ok', 6000, {
      label: '撤销',
      action: async () => {
        await api.deleteLifeEntry(created.id)
        await loadAll(selectedDate.value, true)
      },
    })
    await loadAll(selectedDate.value, true)
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    quickBusy.value = false
  }
}

async function jumpToSegment(segId: string) {
  filterCategory.value = null
  showAllRows.value = true
  highlightedSegId.value = segId
  await nextTick()
  document.getElementById(`seg-${segId}`)?.scrollIntoView({ behavior: 'smooth', block: 'center' })
}
</script>

<template>
  <div class="today-page">
    <!-- Calm Centered Date Switcher -->
    <div class="date-row">
      <button type="button" class="day-arrow" aria-label="前一天" @click="stepSelectedDate(-1)">
        <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
          <path d="M10 3.5 5.5 8 10 12.5" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
      </button>

      <h1 class="date-title tabular">{{ dateHeading }}</h1>

      <button
        type="button"
        class="day-arrow"
        aria-label="后一天"
        :disabled="isFutureOrToday"
        @click="stepSelectedDate(1)"
      >
        <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
          <path d="M6 3.5 10.5 8 6 12.5" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
      </button>

      <button v-if="!isToday" type="button" class="btn btn-soft btn-sm back-today" @click="resetToToday">
        回今天
      </button>
    </div>

    <!-- Orbit v0.6: Anchor Strip + Pending Proposals + Elastic Daily Blocks + Change Board -->
    <OrbitCard :date="selectedDate" @updated="loadAll(selectedDate, true)" />

    <!-- Hero Rhythm Overview Card -->
    <RhythmBar
      v-if="timeline"
      :timeline="timeline"
      :plan-data="planData"
      :active-category="filterCategory"
      :highlighted-segment-id="highlightedSegId"
      @select-segment="jumpToSegment"
      @select-category="(c) => (filterCategory = c)"
    />

    <!-- Airy Quick-Note Pill Input -->
    <form class="quick-bar app-card" @submit.prevent="submitQuickCapture" @keydown.esc="structuredMode = false">
      <div class="quick-row">
        <label class="sr-only" for="top-quick-capture-input">记一笔生活事件</label>
        <input
          id="top-quick-capture-input"
          v-model="quickText"
          type="text"
          class="quick-input"
          placeholder="记一笔刚做的事，比如“跑了 5 公里”或“吃午饭”…"
          :disabled="quickBusy"
        />
        <button
          type="button"
          class="btn btn-ghost btn-sm toggle-structured-btn"
          :aria-expanded="structuredMode"
          @click="toggleStructuredMode"
        >
          {{ structuredMode ? '收起' : '选时间' }}
        </button>
        <button
          type="submit"
          class="btn btn-primary btn-sm"
          :disabled="quickBusy || (!structuredMode && !quickText.trim())"
        >
          记录
        </button>
      </div>

      <div v-if="structuredMode" class="quick-extra">
        <select v-model="addCategory" class="select" aria-label="分类">
          <option v-for="c in CATEGORIES" :key="c.key" :value="c.key">{{ c.name }}</option>
        </select>
        <input v-model="addStart" type="time" class="input tabular" aria-label="开始时间" />
        <input v-model="addEnd" type="time" class="input tabular" aria-label="结束时间" />
        <select v-if="planData?.tasks.length" v-model="quickTaskId" class="select" aria-label="关联计划">
          <option value="">不关联计划</option>
          <option v-for="t in planData.tasks" :key="t.id" :value="t.id">{{ t.code }} · {{ t.title }}</option>
        </select>
      </div>
    </form>

    <!-- Clean Single-Column Usage Modules / Chronological Stream -->
    <section class="stream-section" aria-label="使用统计与时间流">
      <div class="list-toolbar">
        <div class="mode-switch" role="tablist" aria-label="视图切换">
          <button
            type="button"
            class="mode-btn"
            :class="{ 'is-active': viewMode === 'apps' }"
            @click="viewMode = 'apps'"
          >
            使用排行
          </button>
          <button
            type="button"
            class="mode-btn"
            :class="{ 'is-active': viewMode === 'stream' }"
            @click="viewMode = 'stream'"
          >
            完整时间流
          </button>
        </div>

        <div v-if="deviceFilters.length" class="device-filter-bar" role="tablist" aria-label="按设备筛选">
          <button
            type="button"
            class="dev-pill"
            :class="{ 'is-active': filterDevice === null }"
            @click="filterDevice = null"
          >
            全部设备
          </button>
          <button
            v-for="d in deviceFilters"
            :key="d.id"
            type="button"
            class="dev-pill"
            :class="{ 'is-active': filterDevice === d.id }"
            @click="filterDevice = filterDevice === d.id ? null : d.id"
          >
            {{ d.label }}
          </button>
        </div>
      </div>

      <div v-if="loading && !timeline" class="empty-state">正在加载…</div>

      <div v-else-if="error && !timeline" class="app-card empty-state">
        <p class="text-danger">{{ error }}</p>
        <button type="button" class="btn btn-soft btn-sm" @click="loadAll(selectedDate, false)">重试</button>
      </div>

      <!-- View 1: Duration-sorted cross-device modules (click any icon/row for Detail + Timeline + Breakdown) -->
      <template v-else-if="viewMode === 'apps'">
        <div v-if="!filteredAppSummaries.length && !lifeAndOfflineSegments.length" class="app-card empty-state">
          <strong>{{ filterCategory ? '这个分类今天还没有记录' : '今天还没有记录' }}</strong>
          <p class="muted">沙漏会在后台安静记录你的使用时间，也可以在上方随手记一笔。</p>
        </div>

        <div v-else class="apps-stack">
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
                  <div class="module-title-wrap">
                    <strong class="module-name">{{ mod.label }}</strong>
                    <span class="module-cat muted">{{ categoryName(mod.category) }}</span>
                    <span v-if="mod.devices.length > 1" class="module-multi-badge">
                      {{ mod.devices.map((d) => d.deviceName || (d.platform.startsWith('android') ? 'Android' : '本机')).join(' + ') }}
                    </span>
                    <span
                      v-else-if="mod.devices.length === 1 && mod.devices[0].platform.startsWith('android')"
                      class="module-multi-badge"
                    >
                      {{ mod.devices[0].deviceName || 'Android' }}
                    </span>
                  </div>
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
                @changed="loadAll(selectedDate, true)"
              />
              <OfflineCard
                v-else
                :segment="seg"
                :highlighted="highlightedSegId === seg.id"
                @created="loadAll(selectedDate, true)"
              />
            </template>
          </template>
        </div>
      </template>

      <!-- View 2: Full Chronological Stream -->
      <div v-else-if="!filteredSegments.length" class="app-card empty-state">
        <strong>{{ filterCategory ? '这个分类今天还没有记录' : '今天还没有记录' }}</strong>
        <p class="muted">沙漏会在后台安静记录你的使用时间，也可以在上方随手记一笔。</p>
      </div>

      <div v-else class="stream-list">
        <template v-for="seg in visibleSegments" :key="seg.id">
          <ActivityCard
            v-if="seg.kind === 'activity'"
            :segment="seg"
            :tasks="planData?.tasks"
            :highlighted="highlightedSegId === seg.id"
            @changed="loadAll(selectedDate, true)"
          />
          <LifeCard
            v-else-if="seg.kind === 'life'"
            :segment="seg"
            :date="selectedDate"
            :tasks="planData?.tasks"
            :highlighted="highlightedSegId === seg.id"
            @changed="loadAll(selectedDate, true)"
          />
          <OfflineCard
            v-else
            :segment="seg"
            :highlighted="highlightedSegId === seg.id"
            @created="loadAll(selectedDate, true)"
          />
        </template>

        <button v-if="hiddenCount > 0" type="button" class="btn btn-soft more-rows-btn" @click="showAllRows = true">
          展开更早的 {{ hiddenCount }} 条记录
        </button>
      </div>
    </section>

    <!-- App / Module Detail Modal (Detail + 24h Timeline + Session Breakdown) -->
    <AppDetailModal
      v-if="selectedAppSummary && timeline"
      :summary="selectedAppSummary"
      :date="selectedDate"
      :day-start-at="timeline.dayStartAt"
      :day-end-at="timeline.dayEndAt"
      :day-active-ms="timeline.activeMs"
      @close="selectedAppSummary = null"
      @changed="loadAll(selectedDate, true); selectedAppSummary = null"
    />

    <!-- Floating Mentor Button & Sheet (bottom-right, v-show preserves chat!) -->
    <button
      v-show="!mentorOpen"
      type="button"
      class="mentor-fab"
      aria-label="打开导师复盘与对话"
      @click="mentorOpen = true"
    >
      <svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
        <path d="M10 2.5 11.8 7.5 17 9.2l-5.2 1.7L10 16l-1.8-5.1L3 9.2l5.2-1.7L10 2.5Z" stroke-linejoin="round" />
      </svg>
      <span>导师</span>
    </button>

    <div v-show="mentorOpen" class="mentor-backdrop" @click.self="mentorOpen = false">
      <div class="mentor-drawer">
        <AssistantPanel
          :date="selectedDate"
          :plan-data="planData"
          :timeline="timeline"
          @close="mentorOpen = false"
        />
      </div>
    </div>
  </div>
</template>

<style scoped>
.today-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.date-row {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 10px;
}

.date-title {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
  letter-spacing: -0.01em;
  color: var(--ink);
}

.day-arrow {
  width: 34px;
  height: 34px;
  border-radius: 50%;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--ink-secondary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: background-color 140ms ease;
}

.day-arrow:hover:not(:disabled) {
  background: var(--surface-hover);
  color: var(--ink);
}

.day-arrow svg {
  width: 15px;
  height: 15px;
}

.back-today {
  margin-left: 4px;
}

/* Quick Note Bar */
.quick-bar {
  padding: 8px 10px 8px 16px;
  border-radius: var(--radius-lg);
}

.quick-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.quick-input {
  flex: 1;
  min-width: 0;
  border: 0;
  background: transparent;
  padding: 6px 0;
  font-size: 14px;
  color: var(--ink);
}

.quick-input:focus {
  outline: none;
}

.quick-extra {
  margin-top: 10px;
  padding-top: 10px;
  border-top: 1px solid var(--border-subtle);
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(120px, 1fr));
  gap: 8px;
}

.list-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  margin-bottom: 12px;
}

.mode-switch {
  display: inline-flex;
  padding: 3px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  border: 1px solid var(--border);
}

.mode-btn {
  height: 28px;
  padding: 0 13px;
  border: 0;
  border-radius: var(--radius-pill);
  background: transparent;
  color: var(--ink-muted);
  font-size: 12.5px;
  font-weight: 600;
  transition: background-color 140ms ease, color 140ms ease;
}

.mode-btn.is-active {
  background: var(--surface);
  color: var(--ink);
  box-shadow: 0 1px 3px rgba(28, 25, 23, 0.08);
}

.device-filter-bar {
  display: flex;
  align-items: center;
  gap: 7px;
  flex-wrap: wrap;
}

.apps-stack {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.module-card {
  padding: 6px 10px;
  display: flex;
  flex-direction: column;
}

.module-row {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 12px 10px;
  border: 0;
  border-bottom: 1px solid var(--border-subtle);
  background: transparent;
  text-align: left;
  border-radius: var(--radius-sm);
  transition: background-color 140ms ease;
}

.module-row:last-child {
  border-bottom: 0;
}

.module-row:hover {
  background: var(--surface-subtle);
}

.module-icon {
  width: 38px;
  height: 38px;
  border-radius: 11px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 15px;
  font-weight: 700;
  flex-shrink: 0;
}

.module-body {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.module-top {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
}

.module-title-wrap {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  flex-wrap: wrap;
}

.module-name {
  font-size: 14.5px;
  font-weight: 600;
  color: var(--ink);
}

.module-cat {
  font-size: 12px;
}

.module-multi-badge {
  font-size: 11px;
  font-weight: 600;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  color: var(--ink-secondary);
}

.module-dur {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--ink-secondary);
  flex-shrink: 0;
}

.module-bar-track {
  width: 100%;
  height: 4px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  overflow: hidden;
}

.module-bar-fill {
  height: 100%;
  border-radius: var(--radius-pill);
}

.dev-pill {
  height: 30px;
  padding: 0 13px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--ink-secondary);
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
  transition: background-color 140ms ease, color 140ms ease, border-color 140ms ease;
}

.dev-pill:hover {
  background: var(--surface-hover);
  color: var(--ink);
}

.dev-pill.is-active {
  background: var(--ink);
  border-color: var(--ink);
  color: var(--surface);
}

.stream-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.more-rows-btn {
  width: 100%;
  min-height: 42px;
}

/* Floating Mentor FAB & Sheet */
.mentor-fab {
  position: fixed;
  right: 24px;
  bottom: 24px;
  z-index: 50;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 48px;
  padding: 0 20px;
  border: 0;
  border-radius: var(--radius-pill);
  background: var(--mentor-fab-bg);
  color: var(--mentor-fab-ink);
  font-size: 14px;
  font-weight: 700;
  box-shadow: var(--shadow-float);
  transition: transform 160ms ease, box-shadow 160ms ease;
}

.mentor-fab:hover {
  transform: translateY(-2px);
}

.mentor-fab svg {
  width: 17px;
  height: 17px;
}

.mentor-backdrop {
  position: fixed;
  inset: 0;
  z-index: 60;
  pointer-events: none;
  display: flex;
  justify-content: flex-end;
  align-items: flex-end;
  padding: 20px;
}

.mentor-drawer {
  pointer-events: auto;
  width: 400px;
  max-width: calc(100vw - 24px);
  height: min(620px, calc(100vh - 90px));
}

@media (max-width: 640px) {
  .mentor-fab {
    right: 16px;
    bottom: 18px;
  }

  .mentor-backdrop {
    padding: 0;
    background: rgba(0, 0, 0, 0.35);
    pointer-events: auto;
  }

  .mentor-drawer {
    width: 100%;
    max-width: 100%;
    height: 78vh;
  }

  .mentor-drawer :deep(.mentor-sheet) {
    border-bottom-left-radius: 0;
    border-bottom-right-radius: 0;
  }
}
</style>
