<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { api, errorMessage } from '../api'
import type { PlanResponse, Segment, Timeline } from '../api/types'
import { CATEGORIES, categoryColor, categoryName } from '../categories'
import { useAppState } from '../composables/useAppState'
import { useVisibilityPoll } from '../composables/useVisibilityPoll'
import { formatDateLabel, physiologicalDayBounds, todayKey } from '../lib/date'
import { clockToMs, formatClock, formatDurationShort } from '../lib/format'
import ActivityCard from '../components/ActivityCard.vue'
import AssistantPanel from '../components/AssistantPanel.vue'
import LifeCard from '../components/LifeCard.vue'
import OfflineCard from '../components/OfflineCard.vue'
import RhythmBar from '../components/RhythmBar.vue'
import StagePlanPanel from '../components/StagePlanPanel.vue'

const route = useRoute()
const {
  selectedDate,
  setSelectedDate,
  dismissedOfflineIds,
  markReachable,
  markUnreachable,
  showToast,
} = useAppState()

// Honor ?date=YYYY-MM-DD when navigating from /trends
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
const refreshing = ref(false)
const error = ref<string | null>(null)

// Mobile active pane switcher (uses v-show so state is NEVER destroyed)
const mobileSection = ref<'stream' | 'plan' | 'mentor'>('stream')

// Filters, sort order, fold expansion & highlight
const sortNewestFirst = ref(true)
const filterCategory = ref<string | null>(null)
const filterTaskId = ref<string | null>(null)
const highlightedSegId = ref<string | null>(null)
const showAllRows = ref(false)
const isCompactViewport = ref(typeof window !== 'undefined' ? window.innerWidth <= 768 : false)
function updateViewportFlag() {
  isCompactViewport.value = window.innerWidth <= 768
}
onMounted(() => window.addEventListener('resize', updateViewportFlag))
onUnmounted(() => window.removeEventListener('resize', updateViewportFlag))
const initialVisibleCount = computed(() => (isCompactViewport.value ? 3 : 5))

// Unified Top Quick-Capture Bar (Natural language OR structured exact range)
const quickText = ref('')
const quickTaskId = ref('')
const quickBusy = ref(false)
const structuredMode = ref(false)
const addCategory = ref('meal')
const addStart = ref('12:00')
const addEnd = ref('12:30')
const addNote = ref('')

const isToday = computed(() => selectedDate.value === todayKey())

function prefillSmartWindow() {
  const now = Date.now()
  addEnd.value = formatClock(now)
  addStart.value = formatClock(now - 30 * 60_000)
}

function toggleStructuredMode() {
  if (!structuredMode.value) {
    prefillSmartWindow()
  }
  structuredMode.value = !structuredMode.value
}

const filteredSegments = computed<Segment[]>(() => {
  if (!timeline.value) return []
  const list = timeline.value.segments.filter((s) => {
    if (s.kind === 'offline' && dismissedOfflineIds.has(s.id)) return false
    if (filterCategory.value && s.category !== filterCategory.value) return false
    if (filterTaskId.value && s.taskId !== filterTaskId.value) return false
    return true
  })
  return [...list].sort((a, b) =>
    sortNewestFirst.value ? b.startedAt - a.startedAt : a.startedAt - b.startedAt,
  )
})

const visibleSegments = computed<Segment[]>(() => {
  if (showAllRows.value || filterCategory.value || filterTaskId.value) {
    return filteredSegments.value
  }
  return filteredSegments.value.slice(0, initialVisibleCount.value)
})

const hiddenSegmentCount = computed(() =>
  Math.max(0, filteredSegments.value.length - visibleSegments.value.length),
)

const activeTaskFilterObj = computed(() =>
  filterTaskId.value ? (planData.value?.tasks.find((t) => t.id === filterTaskId.value) ?? null) : null,
)

async function loadAll(date = selectedDate.value, silent = false) {
  if (!silent) loading.value = true
  else refreshing.value = true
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
    refreshing.value = false
  }
}

watch(
  selectedDate,
  (d) => {
    filterCategory.value = null
    highlightedSegId.value = null
    showAllRows.value = false
    sortNewestFirst.value = d === todayKey()
    void loadAll(d, false)
  },
  { immediate: true },
)

useVisibilityPoll(
  () => {
    if (selectedDate.value === todayKey()) {
      return loadAll(selectedDate.value, true)
    }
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
      const cat = categoryName(res.entry.category)
      showToast(`已记入：${cat} · ${res.entry.title}`, 'ok', 6000, {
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

  // Structured exact time window
  const [dayStart] = physiologicalDayBounds(selectedDate.value)
  const startedAt = clockToMs(dayStart, addStart.value)
  const endedAt = clockToMs(dayStart, addEnd.value)
  if (startedAt === null || endedAt === null) {
    showToast('时间格式应为 HH:mm', 'error')
    return
  }
  if (endedAt <= startedAt) {
    showToast('结束时间必须晚于开始时间', 'error')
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
      note: addNote.value.trim(),
      taskId: quickTaskId.value || undefined,
    })
    markReachable()
    quickText.value = ''
    addNote.value = ''
    structuredMode.value = false
    showToast(`已记录「${title}」`, 'ok', 6000, {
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
  filterTaskId.value = null
  showAllRows.value = true
  highlightedSegId.value = segId
  await nextTick()
  const el = document.getElementById(`seg-${segId}`)
  if (el) {
    el.scrollIntoView({ behavior: 'smooth', block: 'center' })
  }
}

async function jumpToLatest() {
  if (!timeline.value?.segments.length) return
  const latest = [...timeline.value.segments].sort((a, b) => b.startedAt - a.startedAt)[0]
  if (latest) {
    await jumpToSegment(latest.id)
  }
}

function clearFilters() {
  filterCategory.value = null
  filterTaskId.value = null
}
</script>

<template>
  <div class="workbench-root">
    <!-- Crisp Gothic Top Title Strip (establishes clear >=1.35x H1-to-H2 hierarchy) -->
    <div class="page-headline-bar">
      <h1 class="page-h1">
        {{ isToday ? '今日执行与时间对账' : `${formatDateLabel(selectedDate)} 执行对账` }}
      </h1>
      <span class="page-h1-sub tabular">
        生理日窗口 04:00 – 次日 04:00
        <template v-if="planData?.plan"> · 当前阶段：{{ planData.plan.title }}</template>
      </span>
    </div>

    <!-- Mobile Thumb-Zone Switcher (uses v-show below so chat & forms never reset!) -->
    <div class="mobile-pane-tabs" role="tablist" aria-label="切换工作台区域">
      <button
        type="button"
        role="tab"
        class="m-pane-btn"
        :class="{ active: mobileSection === 'stream' }"
        :aria-selected="mobileSection === 'stream'"
        @click="mobileSection = 'stream'"
      >
        时间轴
      </button>
      <button
        type="button"
        role="tab"
        class="m-pane-btn"
        :class="{ active: mobileSection === 'plan' }"
        :aria-selected="mobileSection === 'plan'"
        @click="mobileSection = 'plan'"
      >
        阶段计划
      </button>
      <button
        type="button"
        role="tab"
        class="m-pane-btn"
        :class="{ active: mobileSection === 'mentor' }"
        :aria-selected="mobileSection === 'mentor'"
        @click="mobileSection = 'mentor'"
      >
        导师复盘
      </button>
    </div>

    <div class="mosaic-grid">
      <!-- Left Rail: Core Audit KPIs & Stage Subtasks -->
      <aside class="col-plan" :class="{ 'm-hidden': mobileSection !== 'plan' }">
        <StagePlanPanel
          :plan-data="planData"
          :timeline="timeline"
          :selected-task-id="filterTaskId"
          @changed="loadAll(selectedDate, true)"
          @select-task="(id) => { filterTaskId = id; mobileSection = 'stream' }"
        />
      </aside>

      <!-- Center Column: Physiological Rhythm Bar + Unified Quick Capture + Proportional Stream -->
      <main class="col-center" :class="{ 'm-hidden': mobileSection !== 'stream' }">
        <RhythmBar
          v-if="timeline"
          :timeline="timeline"
          :active-category="filterCategory"
          :highlighted-segment-id="highlightedSegId"
          @select-segment="jumpToSegment"
          @select-category="(c) => (filterCategory = c)"
        />

        <section class="mod stream-mod" aria-label="生理日时间轴">
          <div class="mod-head stream-head">
            <div class="mod-head-left">
              <span class="mod-tag">时间轴</span>
              <h2 class="mod-title">
                {{ formatDateLabel(selectedDate) }}
                <template v-if="timeline"> ({{ filteredSegments.length }} 段)</template>
              </h2>
            </div>

            <div class="stream-tools">
              <button
                type="button"
                class="tool-btn"
                title="切换时间排序方向"
                @click="sortNewestFirst = !sortNewestFirst"
              >
                {{ sortNewestFirst ? '最新在前 ↓' : '04:00 正序 ↑' }}
              </button>
              <button
                v-if="timeline?.segments.length"
                type="button"
                class="tool-btn"
                @click="jumpToLatest"
              >
                {{ isToday ? '跳至当下' : '跳至末尾' }}
              </button>
              <button
                type="button"
                class="tool-btn"
                :disabled="refreshing"
                @click="loadAll(selectedDate, true)"
              >
                {{ refreshing ? '同步中…' : '刷新' }}
              </button>
            </div>
          </div>

          <!-- Unified Top Quick-Capture Bar (replaces split +补记生活 /二级随手记) -->
          <form
            class="capture-bar"
            @submit.prevent="submitQuickCapture"
            @keydown.esc="structuredMode = false"
          >
            <div class="capture-main">
              <label class="sr-only" for="top-quick-capture-input">随手记或补记生活事件</label>
              <input
                id="top-quick-capture-input"
                v-model="quickText"
                type="text"
                class="input capture-input"
                :placeholder="
                  structuredMode
                    ? '事项名称（留空按分类命名）…'
                    : isCompactViewport
                      ? '一句话快记或 #T1 绑任务…'
                      : '一句话快记或关联任务（例：跑完 5km #T3 / 午饭） [按 N]'
                "
                :disabled="quickBusy"
              />

              <select
                v-if="planData?.tasks.length"
                v-model="quickTaskId"
                class="select capture-task-select"
                aria-label="关联阶段子任务"
              >
                <option value="">不绑任务</option>
                <option v-for="t in planData.tasks" :key="t.id" :value="t.id">[{{ t.code }}] {{ t.title }}</option>
              </select>

              <button
                type="button"
                class="btn btn-sm toggle-structured-btn"
                :aria-expanded="structuredMode"
                @click="toggleStructuredMode"
              >
                {{ structuredMode ? '收起时段' : '精确时段' }}
              </button>

              <button
                type="submit"
                class="btn btn-primary capture-submit"
                :disabled="quickBusy || (!structuredMode && !quickText.trim())"
              >
                {{ quickBusy ? '记录中…' : '记入' }}
              </button>
            </div>

            <div v-if="structuredMode" class="capture-detail">
              <label class="c-field">
                <span>分类</span>
                <select v-model="addCategory" class="select">
                  <option v-for="c in CATEGORIES" :key="c.key" :value="c.key">{{ c.name }}</option>
                </select>
              </label>
              <label class="c-field">
                <span>开始</span>
                <input v-model="addStart" type="time" class="input tabular" />
              </label>
              <label class="c-field">
                <span>结束</span>
                <input v-model="addEnd" type="time" class="input tabular" />
              </label>
              <label class="c-field c-field-wide">
                <span>备注</span>
                <input v-model="addNote" type="text" class="input" placeholder="可选补充…" />
              </label>
            </div>
          </form>

          <!-- Active Filter Strip -->
          <div v-if="filterCategory || activeTaskFilterObj" class="filter-notice">
            <span>
              当前筛选：
              <strong v-if="filterCategory">{{ categoryName(filterCategory) }}</strong>
              <template v-if="filterCategory && activeTaskFilterObj"> + </template>
              <strong v-if="activeTaskFilterObj">[{{ activeTaskFilterObj.code }}] {{ activeTaskFilterObj.title }}</strong>
            </span>
            <button type="button" class="btn btn-sm" @click="clearFilters">清除筛选</button>
          </div>

          <!-- Stream Content -->
          <div v-if="loading && !timeline" class="empty-state">正在读取生理日时间轴…</div>

          <div v-else-if="error && !timeline" class="empty-state">
            <strong class="text-accent">无法读取时间轴</strong>
            <p>{{ error }}</p>
            <button type="button" class="btn btn-sm" @click="loadAll(selectedDate, false)">重试</button>
          </div>

          <div v-else-if="!filteredSegments.length" class="empty-state">
            <strong>{{ filterCategory || filterTaskId ? '该筛选条件下暂无记录' : '当前生理日尚无记录' }}</strong>
            <p class="muted">
              {{
                filterCategory || filterTaskId
                  ? '可清除筛选查看完整全天记录。'
                  : '引擎会在窗口切换时静默记录，也可直接在上方输入栏记入线下活动。'
              }}
            </p>
          </div>

          <div v-else class="stream-rows">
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

            <button
              v-if="hiddenSegmentCount > 0"
              type="button"
              class="expand-rows-btn tabular"
              @click="showAllRows = true"
            >
              展开其余 {{ hiddenSegmentCount }} 段较早记录（查看全天 {{ filteredSegments.length }} 段完整流水）
            </button>
            <button
              v-else-if="showAllRows && filteredSegments.length > initialVisibleCount && !filterCategory && !filterTaskId"
              type="button"
              class="expand-rows-btn tabular"
              @click="showAllRows = false"
            >
              收起较早记录（仅看最近 {{ initialVisibleCount }} 段）
            </button>
          </div>
        </section>
      </main>

      <!-- Right Rail: Persistent Sharp Life Mentor + Top Time Sinks Ranking -->
      <aside class="col-mentor" :class="{ 'm-hidden': mobileSection !== 'mentor' }">
        <div class="mentor-stack">
          <AssistantPanel :date="selectedDate" :plan-data="planData" :timeline="timeline" />

          <section v-if="timeline?.topItems?.length" class="mod rank-mod" aria-label="主要耗时事项排行">
            <div class="mod-head">
              <div class="mod-head-left">
                <span class="mod-tag">排行</span>
                <h2 class="mod-title">主要耗时事项 Top {{ timeline.topItems.length }}</h2>
              </div>
              <span class="muted" style="font-size: 12px">累计时长</span>
            </div>

            <div class="rank-list tabular">
              <div v-for="(item, idx) in timeline.topItems" :key="item.label + item.category" class="rank-row">
                <span class="rank-num" :class="{ 'rank-top': idx < 3 }">{{ idx + 1 }}</span>
                <span class="swatch" :style="{ background: categoryColor(item.category) }"></span>
                <span class="rank-name">{{ item.label }}</span>
                <strong class="rank-dur">{{ formatDurationShort(item.durationMs) }}</strong>
              </div>
            </div>
          </section>
        </div>
      </aside>
    </div>
  </div>
</template>

<style scoped>
.workbench-root {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.mobile-pane-tabs {
  display: none;
}

.mosaic-grid {
  display: grid;
  grid-template-columns: 292px minmax(0, 1fr) 334px;
  gap: 6px;
  align-items: start;
}

.col-center {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
}

.col-plan,
.col-mentor {
  min-width: 0;
}

.mentor-stack {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.stream-head {
  flex-wrap: wrap;
}

.tool-btn {
  min-height: 24px;
  padding: 2px 8px;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-xs);
  background: var(--surface);
  font-size: 12px;
  font-weight: 700;
  color: var(--ink);
}

.tool-btn:hover:not(:disabled) {
  background: var(--surface-hover);
  border-color: var(--ink);
}

/* Unified Capture Bar */
.capture-bar {
  padding: 8px 10px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-subtle);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.capture-main {
  display: flex;
  align-items: center;
  gap: 6px;
}

.capture-input {
  flex: 1;
  min-width: 0;
}

.capture-task-select {
  width: 156px;
  flex-shrink: 0;
}

.capture-submit {
  flex-shrink: 0;
}

.capture-detail {
  display: grid;
  grid-template-columns: 120px 104px 104px minmax(0, 1fr);
  gap: 6px;
  align-items: end;
}

.c-field {
  display: flex;
  flex-direction: column;
  gap: 3px;
  font-size: 12px;
  font-weight: 700;
  color: var(--ink-secondary);
}

.expand-rows-btn {
  width: 100%;
  min-height: 36px;
  padding: 8px 12px;
  border: 0;
  border-top: 1px solid var(--border);
  background: var(--surface-subtle);
  font-size: 12.5px;
  font-weight: 700;
  color: var(--ink);
  text-align: center;
}

.expand-rows-btn:hover {
  background: var(--surface-hover);
}

.rank-list {
  display: flex;
  flex-direction: column;
}

.rank-row {
  padding: 7px 10px;
  border-bottom: 1px solid var(--border-subtle);
  display: grid;
  grid-template-columns: 20px 8px minmax(0, 1fr) auto;
  align-items: center;
  gap: 7px;
  font-size: 12.5px;
}

.rank-row:last-child {
  border-bottom: 0;
}

.rank-num {
  width: 18px;
  height: 18px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  background: var(--surface-subtle);
  border: 1px solid var(--border);
  font-size: 12px;
  font-weight: 800;
  color: var(--ink-secondary);
}

.rank-num.rank-top {
  background: var(--ink);
  border-color: var(--ink);
  color: var(--surface);
}

.rank-name {
  font-weight: 600;
  color: var(--ink);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.rank-dur {
  font-weight: 800;
  color: var(--ink);
}

.stream-tools {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.filter-notice {
  padding: 6px 10px;
  border-bottom: 1px solid var(--border);
  background: var(--accent-soft);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
}

.stream-rows {
  display: flex;
  flex-direction: column;
}

@media (max-width: 1140px) {
  .mosaic-grid {
    grid-template-columns: 276px minmax(0, 1fr);
  }

  .col-mentor {
    grid-column: 1 / -1;
  }

  .mentor-sticky {
    position: static;
  }
}

@media (max-width: 768px) {
  .mobile-pane-tabs {
    display: grid;
    grid-template-columns: repeat(3, 1fr);
    border: 1px solid var(--border-strong);
    background: var(--surface);
  }

  .m-pane-btn {
    min-height: 44px;
    border: 0;
    border-right: 1px solid var(--border);
    background: var(--surface);
    font-size: 13px;
    font-weight: 700;
    color: var(--ink-secondary);
  }

  .m-pane-btn:last-child {
    border-right: 0;
  }

  .m-pane-btn.active {
    background: var(--ink);
    color: var(--surface);
  }

  .mosaic-grid {
    grid-template-columns: minmax(0, 1fr);
  }

  .m-hidden {
    display: none;
  }

  .tool-btn {
    min-height: 44px;
    min-width: 44px;
    padding: 6px 12px;
  }

  .expand-rows-btn {
    min-height: 44px;
  }

  .capture-main {
    flex-wrap: wrap;
  }

  .capture-input {
    flex-basis: 100%;
  }

  .capture-task-select {
    flex: 1;
    min-width: 0;
    width: auto;
  }

  .capture-detail {
    grid-template-columns: 1fr 1fr;
  }

  .c-field-wide {
    grid-column: 1 / -1;
  }
}
</style>
