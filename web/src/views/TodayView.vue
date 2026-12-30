<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api, errorMessage } from '../api'
import type { DailyBlockView, OrbitSnapshot, Timeline } from '../api/types'
import { categoryColor } from '../categories'
import { useAppState } from '../composables/useAppState'
import { useVisibilityPoll } from '../composables/useVisibilityPoll'
import { formatDateLabel, shiftDate } from '../lib/date'
import { formatClock, formatDurationShort } from '../lib/format'
import ConfirmDrawer from '../components/ConfirmDrawer.vue'
import SafeMarkdown from '../components/SafeMarkdown.vue'
import SayBar from '../components/SayBar.vue'

type MomentMode = 'morning' | 'day' | 'night'

const router = useRouter()
const { selectedDate, markReachable, markUnreachable, showToast } = useAppState()

const orbit = ref<OrbitSnapshot | null>(null)
const timeline = ref<Timeline | null>(null)
const loading = ref(true)
const drawerOpen = ref(false)
const manualMoment = ref<MomentMode | null>(null)
const closedForNight = ref(false)
const reviewBusy = ref(false)
const planDayBusy = ref(false)
const sayBarRef = ref<InstanceType<typeof SayBar> | null>(null)

const SLOT_SHORT: Record<string, string> = {
  morning: '上午',
  afternoon: '下午',
  evening: '晚间',
  flex: '换脑',
  habit: '小格',
}

async function loadAll(date = selectedDate.value, silent = false) {
  if (!silent) loading.value = true
  try {
    const [orb, tl] = await Promise.all([api.orbit(date), api.timeline(date)])
    if (date === selectedDate.value) {
      orbit.value = orb
      timeline.value = tl
    }
    markReachable()
  } catch (e) {
    markUnreachable(e)
  } finally {
    if (!silent) loading.value = false
  }
}

watch(selectedDate, (d) => void loadAll(d, false), { immediate: true })
useVisibilityPoll(() => loadAll(selectedDate.value, true), 30_000, false)

const actionableBlocks = computed(() =>
  (orbit.value?.dailyBlocks ?? []).filter((b) => b.status !== 'reported_off'),
)
const doneCount = computed(() => actionableBlocks.value.filter((b) => b.status === 'done').length)
const totalCount = computed(() => actionableBlocks.value.length)
const todoBlocks = computed(() => actionableBlocks.value.filter((b) => b.status !== 'done'))
const doneBlocks = computed(() => actionableBlocks.value.filter((b) => b.status === 'done'))
const reportedBlocks = computed(() =>
  (orbit.value?.dailyBlocks ?? []).filter((b) => b.status === 'reported_off'),
)
const unscheduledTodos = computed(() =>
  (orbit.value?.unscheduledTodos ?? []).filter((b) => b.status !== 'done'),
)
const nowBlock = computed<DailyBlockView | null>(() => todoBlocks.value[0] ?? null)
const restTodoBlocks = computed<DailyBlockView[]>(() => todoBlocks.value.slice(1))

const nextEventAnchor = computed(() =>
  (orbit.value?.anchors ?? []).find((a) => a.kind === 'event'),
)
const wakeAnchor = computed(() =>
  (orbit.value?.anchors ?? []).find((a) => a.kind === 'rhythm' && a.title.includes('起')),
)
const reconcileAnchor = computed(() =>
  (orbit.value?.anchors ?? []).find((a) => a.kind === 'rhythm' && !a.title.includes('起')),
)

const guardrails = computed(() => ({
  driftMin: orbit.value?.guardrails?.driftMin ?? 0,
  driftLimitMin: orbit.value?.guardrails?.driftLimitMin ?? 60,
  driftExceeded: orbit.value?.guardrails?.driftExceeded ?? false,
  wakeTargetClock: orbit.value?.guardrails?.wakeTargetClock ?? '08:00',
  wakeLateMin: orbit.value?.guardrails?.wakeLateMin ?? 0,
  wakeExceeded: orbit.value?.guardrails?.wakeExceeded ?? false,
  bedtime: orbit.value?.guardrails?.bedtime ?? '00:00',
}))

const pendingProposals = computed(() => orbit.value?.pendingProposals ?? [])
const offlineGaps = computed(() => orbit.value?.offlineGaps ?? [])
const confirmCount = computed(() => pendingProposals.value.length + offlineGaps.value.length)

const confirmSummaryText = computed(() => {
  const parts: string[] = []
  if (pendingProposals.value.length) parts.push(`${pendingProposals.value.length} 份草案`)
  if (offlineGaps.value.length) parts.push(`${offlineGaps.value.length} 段离屏`)
  return parts.join(' · ')
})

const proposalIsForTomorrow = computed(() => {
  const firstProp = pendingProposals.value[0]
  if (!firstProp) return false
  const tom = shiftDate(selectedDate.value, 1)
  return firstProp.ops.some((op) => op.date === tom)
})
const morningPreviewBlocks = computed(() => {
  if (actionableBlocks.value.length) return actionableBlocks.value
  const firstProp = pendingProposals.value[0]
  if (!firstProp) return []
  return firstProp.ops
    .filter((op) => op.op === 'upsert_block' && op.title)
    .map((op, idx) => ({
      id: op.blockId || `preview-${idx}`,
      slot: (op.slot as DailyBlockView['slot']) || 'morning',
      title: op.title || '',
      targetMin: op.targetMin ?? 0,
      note: op.note || '',
    }))
})

// Auto-select moment by local clock (morning / day / night)
const autoMoment = computed<MomentMode>(() => {
  const now = new Date()
  const mins = now.getHours() * 60 + now.getMinutes()
  // Night reconcile: from 22:30 (or 1h before reconcile anchor) until 04:00
  let nightStart = 22 * 60 + 30
  if (reconcileAnchor.value?.timeOfDay) {
    const [h, m] = reconcileAnchor.value.timeOfDay.split(':').map(Number)
    if (!Number.isNaN(h) && !Number.isNaN(m)) nightStart = Math.max(18 * 60, h * 60 + m - 60)
  }
  if (mins >= nightStart || mins < 4 * 60) return 'night'
  // Whenever today has no confirmed blocks yet and a pending draft is ready, show the Morning Start card
  if (totalCount.value === 0 && pendingProposals.value.length > 0) {
    return 'morning'
  }
  if (mins < 10 * 60 + 30 && doneCount.value === 0 && orbit.value?.yesterdayReview) {
    return 'morning'
  }
  return 'day'
})

const currentMoment = computed<MomentMode>(() => manualMoment.value ?? autoMoment.value)

const isPastBedtime = computed(() => {
  const h = new Date().getHours()
  return h >= 0 && h < 4
})

const dateShort = computed(() => formatDateLabel(selectedDate.value))

// Mini 24h bar segments for the 1-line mirror row
const miniBars = computed(() => {
  const tl = timeline.value
  if (!tl || !tl.segments.length || !tl.dayStartAt || !tl.dayEndAt) return []
  const startAt = tl.dayStartAt
  const span = Math.max(1, tl.dayEndAt - startAt)
  return tl.segments
    .filter((s) => s.kind === 'activity')
    .slice(0, 60)
    .map((s) => ({
      id: s.id,
      left: Math.max(0, ((s.startedAt - startAt) / span) * 100),
      width: Math.max(0.6, ((s.endedAt - s.startedAt) / span) * 100),
      color: categoryColor(s.category),
    }))
})

async function toggleBlock(b: DailyBlockView) {
  const next = b.status === 'done' ? 'todo' : 'done'
  b.status = next
  try {
    await api.patchDailyBlock(b.id, { status: next })
    await loadAll(selectedDate.value, true)
  } catch (e) {
    showToast(errorMessage(e), 'error')
    await loadAll(selectedDate.value, true)
  }
}

async function carryToTomorrow(b: DailyBlockView) {
  const tomorrow = shiftDate(selectedDate.value, 1)
  try {
    await api.patchDailyBlock(b.id, { date: tomorrow, status: 'carried' })
    showToast(`已顺延至明天：${b.title}`, 'ok')
    await loadAll(selectedDate.value, true)
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

async function removeBlock(b: DailyBlockView) {
  try {
    await api.deleteDailyBlock(b.id)
    showToast('已移除该格', 'info')
    await loadAll(selectedDate.value, true)
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

async function reportBlockOff(b: DailyBlockView) {
  try {
    await api.patchDailyBlock(b.id, { status: 'reported_off' })
    showToast('已标记为报备', 'ok')
    await loadAll(selectedDate.value, true)
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

async function startToday() {
  if (pendingProposals.value.length > 0) {
    try {
      await api.applyProposal(pendingProposals.value[0].id)
      showToast('今日推进格已生效', 'ok')
      await loadAll(selectedDate.value, true)
    } catch (e) {
      showToast(errorMessage(e), 'error')
      return
    }
  }
  manualMoment.value = 'day'
}

async function triggerPlanDay() {
  if (planDayBusy.value) return
  planDayBusy.value = true
  try {
    await api.planDay(selectedDate.value)
    manualMoment.value = null
    await loadAll(selectedDate.value, true)
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    planDayBusy.value = false
  }
}

async function generateTonightReview() {
  if (reviewBusy.value) return
  reviewBusy.value = true
  try {
    await api.generateReview(selectedDate.value)
    await loadAll(selectedDate.value, true)
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    reviewBusy.value = false
  }
}

async function quickFillGap(gapId: string, startedAt: number, endedAt: number, cat: string, title: string) {
  try {
    await api.createLifeEntry({ startedAt, endedAt, category: cat, title, note: '' })
    showToast(`已补全：${title}`, 'ok')
    await loadAll(selectedDate.value, true)
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
  void gapId
}
</script>

<template>
  <div class="today-v7">
    <!-- Single-line Status Bar (Date + Progress/Anchor + Live Drift Redline) -->
    <div class="status-strip">
      <div class="status-left">
        <span class="date-label tabular">{{ dateShort }}</span>
        <span class="sep">·</span>
        <span v-if="totalCount > 0" class="progress-text tabular">已挪 {{ doneCount }}/{{ totalCount }} 格</span>
        <button
          v-else-if="nextEventAnchor?.passedToday && !nextEventAnchor.hasTodayScore"
          type="button"
          class="anchor-action-link"
          @click="router.push('/goals')"
        >
          {{ nextEventAnchor.title }}已结束 · 记成绩 ›
        </button>
        <span v-else-if="nextEventAnchor && nextEventAnchor.daysUntil !== undefined" class="progress-text tabular">
          距{{ nextEventAnchor.title }} {{ nextEventAnchor.daysUntil === 0 ? '今天' : `${nextEventAnchor.daysUntil} 天` }}
        </span>
        <span v-else class="progress-text muted">待排格</span>
      </div>

      <div class="status-right">
        <span
          class="redline-pill tabular"
          :class="{ 'is-over': guardrails.driftExceeded }"
          :title="`每日刷屏红线 ${guardrails.driftLimitMin} 分钟`"
        >
          刷屏 {{ guardrails.driftMin }}m/{{ guardrails.driftLimitMin }}m
        </span>
      </div>
    </div>

    <!-- Pinned Muse Commander Directive ("Muse 今日指令") -->
    <section v-if="orbit?.museBrief?.content" class="app-card block-card muse-brief-card">
      <div class="card-head-row" style="margin-bottom: 4px">
        <span class="card-label" style="margin: 0; color: var(--accent)">
          ✦ {{ (orbit.museBrief.author || 'Muse').toUpperCase() }} 今日主线
        </span>
      </div>
      <div class="review-excerpt" style="font-size: 13.5px; line-height: 1.55">
        <SafeMarkdown :content="orbit.museBrief.content" />
      </div>
    </section>

    <div v-if="loading && !orbit" class="empty-state">正在加载…</div>

    <!-- ==================== MOMENT 1: MORNING START ==================== -->
    <template v-else-if="currentMoment === 'morning'">
      <section v-if="orbit?.yesterdayReview" class="app-card block-card">
        <div class="card-label">昨晚对账（{{ orbit.yesterdayReview.model || '助手' }}）</div>
        <div class="review-excerpt">
          <SafeMarkdown :content="orbit.yesterdayReview.content" />
        </div>
      </section>

      <section class="app-card block-card">
        <div class="card-head-row">
          <strong>
            {{ pendingProposals.length ? (proposalIsForTomorrow ? '明天的草案（待确认）' : '今天的草案（待确认）') : `今天的 ${totalCount} 格` }}
          </strong>
          <span v-if="nextEventAnchor && nextEventAnchor.daysUntil !== undefined" class="muted tabular" style="font-size: 12px">
            距{{ nextEventAnchor.title }} {{ nextEventAnchor.daysUntil }} 天
          </span>
        </div>

        <p v-if="pendingProposals.length" class="proposal-note">{{ pendingProposals[0].summary }}</p>

        <div v-if="morningPreviewBlocks.length" class="compact-list">
          <div v-for="b in morningPreviewBlocks" :key="b.id" class="compact-row">
            <span class="slot-tag">{{ SLOT_SHORT[b.slot] || b.slot }}</span>
            <span class="compact-title">{{ b.title }}</span>
            <span v-if="b.targetMin > 0" class="muted tabular">{{ b.targetMin }}m</span>
          </div>
        </div>
        <p v-else-if="!pendingProposals.length" class="muted" style="margin: 0; font-size: 13px">
          今天还没有排推进格，点下方按钮直接从阶段计划生成。
        </p>

        <div class="morning-actions">
          <button type="button" class="btn btn-primary" @click="startToday">
            {{ pendingProposals.length ? (proposalIsForTomorrow ? '确认明天安排' : '确认并开始今天') : '开始今天' }}
          </button>
          <button
            type="button"
            class="btn btn-soft"
            @click="sayBarRef?.focusWith('调整一下今天的安排：', 'change')"
          >
            调一下
          </button>
        </div>
      </section>
    </template>

    <!-- ==================== MOMENT 3: NIGHT RECONCILE ==================== -->
    <template v-else-if="currentMoment === 'night'">
      <section v-if="closedForNight" class="app-card sleep-card">
        <strong>今天已收工</strong>
        <p class="muted">明天 {{ wakeAnchor?.timeOfDay || '08:00' }} 见。</p>
        <p v-if="isPastBedtime" class="text-danger" style="font-size: 12.5px; margin: 4px 0 0">
          已过 {{ guardrails.bedtime }}，放下手机早点睡。
        </p>
        <button type="button" class="btn btn-ghost btn-sm" @click="closedForNight = false">再看一下</button>
      </section>

      <template v-else>
        <!-- 1. Progress & Triage Unfinished Blocks -->
        <section class="app-card block-card">
          <div class="card-head-row">
            <strong>推进 · {{ doneCount }} / {{ totalCount }} 格完成</strong>
            <span class="muted tabular" style="font-size: 12px">{{ reconcileAnchor?.timeOfDay || '23:30' }} 对账</span>
          </div>

          <div v-if="todoBlocks.length" class="triage-list">
            <div v-for="b in todoBlocks" :key="b.id" class="triage-row">
              <span class="triage-title">{{ b.title }}</span>
              <div class="triage-btns">
                <button type="button" class="mini-btn" @click="carryToTomorrow(b)">顺延明天</button>
                <button type="button" class="mini-btn" @click="reportBlockOff(b)">报备</button>
                <button type="button" class="mini-btn is-muted" @click="removeBlock(b)">删掉</button>
              </div>
            </div>
          </div>
          <p v-else class="muted" style="margin: 0; font-size: 13px">
            {{ totalCount > 0 ? '今天的推进格已全部清完。' : '今天没有待处理推进格。' }}
          </p>
        </section>

        <!-- 2. Truth (Real Screen + Drift + Wake) -->
        <section class="app-card block-card">
          <div class="card-label">真相</div>
          <div class="truth-grid">
            <div class="truth-item">
              <span class="muted">全设备屏幕</span>
              <strong class="tabular">{{ formatDurationShort(orbit?.activeMs ?? 0) }}</strong>
            </div>
            <div class="truth-item">
              <span class="muted">刷屏红线</span>
              <strong class="tabular" :class="{ 'text-danger': guardrails.driftExceeded }">
                {{ guardrails.driftMin }}m / {{ guardrails.driftLimitMin }}m
              </strong>
            </div>
            <div class="truth-item">
              <span class="muted">今日起床</span>
              <strong class="tabular">
                {{ orbit?.wakeClock || '--:--' }}
                <span class="muted" style="font-weight: 400; font-size: 12px; white-space: nowrap">（目标 {{ wakeAnchor?.timeOfDay || '08:00' }}）</span>
              </strong>
            </div>
          </div>
        </section>

        <!-- 3. Missing Offline Gaps -->
        <section v-if="offlineGaps.length" class="app-card block-card">
          <div class="card-label">漏记（{{ offlineGaps.length }} 段离屏）</div>
          <div v-for="g in offlineGaps.slice(0, 3)" :key="g.id" class="night-gap">
            <span class="tabular" style="font-size: 12.5px">
              {{ formatClock(g.startedAt) }}–{{ formatClock(g.endedAt) }} · {{ formatDurationShort(g.durationMs) }}
            </span>
            <div class="triage-btns">
              <button type="button" class="mini-btn" @click="quickFillGap(g.id, g.startedAt, g.endedAt, 'study', '纸质自习')">纸质自习</button>
              <button type="button" class="mini-btn" @click="quickFillGap(g.id, g.startedAt, g.endedAt, 'meal', '吃饭')">吃饭</button>
              <button type="button" class="mini-btn" @click="quickFillGap(g.id, g.startedAt, g.endedAt, 'sleep', '午休')">午休</button>
              <button type="button" class="mini-btn is-muted" @click="drawerOpen = true">更多</button>
            </div>
          </div>
        </section>

        <!-- 4. Mentor Reconcile -->
        <section class="app-card block-card">
          <div class="card-head-row">
            <strong>导师对账</strong>
            <button type="button" class="text-link" :disabled="reviewBusy" @click="generateTonightReview">
              {{ reviewBusy ? '生成中…' : orbit?.todayReview ? '重新生成' : '生成今晚对账' }}
            </button>
          </div>
          <div v-if="orbit?.todayReview" class="review-excerpt">
            <SafeMarkdown :content="orbit.todayReview.content" />
          </div>
          <p v-else class="muted" style="margin: 0; font-size: 13px">
            等待 Muse 在 {{ reconcileAnchor?.timeOfDay || '23:30' }} 写回今晚对账，或点右上角立刻生成一版。
          </p>
        </section>

        <button type="button" class="btn btn-primary finish-btn" @click="closedForNight = true">
          收工
        </button>
      </template>
    </template>

    <!-- ==================== MOMENT 2: DAY FOCUS (DEFAULT) ==================== -->
    <template v-else>
      <!-- Elevated "Now" Card (Only the single next unfinished block) -->
      <section v-if="nowBlock" class="app-card now-card">
        <div class="now-top">
          <span class="slot-tag">{{ SLOT_SHORT[nowBlock.slot] || nowBlock.slot }}</span>
          <span v-if="nowBlock.targetMin > 0" class="muted tabular" style="font-size: 12.5px">
            <template v-if="nowBlock.actualMin > 0">已投入 {{ nowBlock.actualMin }}m / </template>{{ nowBlock.targetMin }}m
          </span>
        </div>

        <h1 class="now-title">{{ nowBlock.title }}</h1>
        <p v-if="nowBlock.note" class="now-note muted">{{ nowBlock.note }}</p>

        <div v-if="nowBlock.targetMin > 0" class="now-bar">
          <div
            class="now-bar-fill"
            :style="{ width: Math.min(100, Math.round((nowBlock.actualMin / nowBlock.targetMin) * 100)) + '%' }"
          ></div>
        </div>

        <div class="now-actions">
          <button type="button" class="btn btn-primary btn-sm" @click="toggleBlock(nowBlock)">
            完成
          </button>
          <button
            type="button"
            class="btn btn-ghost btn-sm"
            @click="sayBarRef?.focusWith(`挪一下「${nowBlock.title}」：`, 'change')"
          >
            有变动
          </button>
        </div>
      </section>

      <!-- Reported-off or All-done or Empty Calm Card -->
      <section v-else class="app-card calm-card">
        <template v-if="reportedBlocks.length">
          <strong>今天是报备变动日</strong>
          <p class="muted">{{ reportedBlocks[0].title }}{{ reportedBlocks[0].note ? ` · ${reportedBlocks[0].note}` : '' }}</p>
        </template>
        <template v-else-if="totalCount > 0">
          <strong>今天 {{ totalCount }} 格已全部完成</strong>
          <p class="muted">剩下的时间放心休息，23:30 见。</p>
        </template>
        <template v-else>
          <strong>今天还没有排推进格</strong>
          <p class="muted">从当前阶段计划切出今天的 3–4 个弹性推进格，确认后再开始。</p>
          <div style="margin-top: 8px; display: flex; gap: 8px; flex-wrap: wrap">
            <button type="button" class="btn btn-primary btn-sm" :disabled="planDayBusy" @click="triggerPlanDay">
              {{ planDayBusy ? '生成中…' : '帮我排今天' }}
            </button>
            <button type="button" class="btn btn-soft btn-sm" @click="router.push('/goals')">
              去定一个目标
            </button>
            <button type="button" class="btn btn-soft btn-sm" @click="sayBarRef?.focusWith('', 'change')">
              自己说一句
            </button>
          </div>
        </template>
      </section>

      <!-- Compact Remaining / Done Blocks List -->
      <section v-if="restTodoBlocks.length || doneBlocks.length" class="block-list">
        <button
          v-for="b in restTodoBlocks"
          :key="b.id"
          type="button"
          class="list-row"
          @click="toggleBlock(b)"
        >
          <span class="chk-box" aria-hidden="true"></span>
          <span class="slot-mini">{{ SLOT_SHORT[b.slot] || b.slot }}</span>
          <span class="row-title">{{ b.title }}</span>
          <span v-if="b.targetMin > 0" class="muted tabular row-min">{{ b.targetMin }}m</span>
        </button>

        <button
          v-for="b in doneBlocks"
          :key="b.id"
          type="button"
          class="list-row is-done"
          @click="toggleBlock(b)"
        >
          <span class="chk-box is-checked" aria-hidden="true">✓</span>
          <span class="slot-mini">{{ SLOT_SHORT[b.slot] || b.slot }}</span>
          <span class="row-title">{{ b.title }}</span>
          <span v-if="b.targetMin > 0" class="muted tabular row-min">
            {{ b.actualMin > 0 ? `${b.actualMin}/${b.targetMin}m` : `${b.targetMin}m` }}
          </span>
        </button>
      </section>

      <!-- Unscheduled Todo Pool (waiting for Muse to slot into free time, or tap to finish) -->
      <section v-if="unscheduledTodos.length" class="app-card todo-pool">
        <div class="card-head-row">
          <strong style="font-size: 13px">待办池（{{ unscheduledTodos.length }}）</strong>
          <span class="muted" style="font-size: 11.5px">Muse 会自动安排进空闲时间</span>
        </div>
        <div class="block-list">
          <button
            v-for="t in unscheduledTodos"
            :key="t.id"
            type="button"
            class="todo-row"
            @click="toggleBlock(t)"
          >
            <span class="chk-box" aria-hidden="true"></span>
            <span class="row-title">{{ t.title }}</span>
          </button>
        </div>
      </section>

      <!-- Unified "待你确认" Inbox Row (only shown when proposals or offline gaps exist) -->
      <button
        v-if="confirmCount > 0"
        type="button"
        class="app-card inbox-row"
        @click="drawerOpen = true"
      >
        <span class="inbox-left">
          <span class="inbox-dot" aria-hidden="true"></span>
          <strong>待你确认</strong>
          <span class="muted inbox-hint">{{ confirmSummaryText }}</span>
        </span>
        <span class="chevron" aria-hidden="true">›</span>
      </button>

      <!-- 1-Line Mirror Row -> Navigates to /review -->
      <button type="button" class="app-card mirror-row" @click="router.push('/review')">
        <div class="mirror-top">
          <span class="muted">今日概况</span>
          <strong class="tabular">{{ formatDurationShort(orbit?.activeMs ?? 0) }}</strong>
          <span
            v-if="orbit?.wakeClock"
            class="tabular"
            :class="guardrails.wakeExceeded ? 'text-danger' : 'muted'"
          >
            起床 {{ orbit.wakeClock }}<template v-if="guardrails.wakeExceeded && guardrails.wakeLateMin">（晚 {{ guardrails.wakeLateMin }}m）</template>
          </span>
          <span class="chevron" style="margin-left: auto" aria-hidden="true">›</span>
        </div>
        <div class="mini-bar-track" aria-hidden="true">
          <span
            v-for="seg in miniBars"
            :key="seg.id"
            class="mini-bar-seg"
            :style="{ left: seg.left + '%', width: seg.width + '%', background: seg.color }"
          ></span>
        </div>
      </button>
    </template>

    <!-- Confirmation Drawer (Proposals + Offline Gaps) -->
    <ConfirmDrawer
      :open="drawerOpen"
      :proposals="pendingProposals"
      :offline-gaps="offlineGaps"
      :anchors="orbit?.anchors ?? []"
      @close="drawerOpen = false"
      @updated="loadAll(selectedDate, true)"
      @adjust="(seed) => sayBarRef?.focusWith(seed, 'change')"
    />

    <!-- Single Global Input Bar -->
    <SayBar
      ref="sayBarRef"
      :date="selectedDate"
      @committed="loadAll(selectedDate, true)"
    />
  </div>
</template>

<style scoped>
.today-v7 {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding-bottom: 84px;
}

.status-strip {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  padding: 2px 2px 4px;
}

.status-left {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
}

.date-label {
  font-weight: 700;
  color: var(--ink);
}

.sep {
  color: var(--ink-faint);
}

.progress-text {
  color: var(--ink-secondary);
  font-weight: 500;
}

.anchor-action-link {
  border: 0;
  background: transparent;
  padding: 0;
  font-size: 13px;
  font-weight: 600;
  color: var(--accent-text);
}

.status-right {
  display: flex;
  align-items: center;
  gap: 8px;
}

.redline-pill {
  font-size: 11.5px;
  font-weight: 600;
  padding: 3px 9px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  color: var(--ink-secondary);
}

.redline-pill.is-over {
  background: var(--danger-soft);
  color: var(--danger-text);
}

.moment-switch {
  display: inline-flex;
  padding: 2px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
}

.moment-switch button {
  border: 0;
  background: transparent;
  padding: 3px 8px;
  border-radius: var(--radius-pill);
  font-size: 11.5px;
  font-weight: 600;
  color: var(--ink-muted);
}

.moment-switch button.active {
  background: var(--surface);
  color: var(--ink);
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
}

.now-card {
  padding: 18px 18px 16px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.now-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.slot-tag {
  font-size: 11.5px;
  font-weight: 700;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  background: var(--accent-soft);
  color: var(--accent-text);
}

.now-title {
  margin: 0;
  font-size: 18px;
  font-weight: 700;
  line-height: 1.35;
  letter-spacing: -0.01em;
}

.now-note {
  margin: 0;
  font-size: 12.5px;
}

.now-bar {
  height: 5px;
  border-radius: 99px;
  background: var(--surface-subtle);
  overflow: hidden;
}

.now-bar-fill {
  height: 100%;
  background: var(--accent);
  border-radius: 99px;
  transition: width 260ms var(--ease-spring);
}

.now-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-top: 2px;
}

.calm-card {
  padding: 20px 18px;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.calm-card strong {
  font-size: 15.5px;
}

.calm-card p {
  margin: 0;
  font-size: 13px;
}

.block-list {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.list-row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 10px 14px;
  border-radius: var(--radius-md);
  border: 1px solid var(--border);
  background: var(--surface);
  text-align: left;
  transition: background-color 150ms ease, opacity 150ms ease;
}

.list-row:hover {
  background: var(--surface-subtle);
}

.list-row.is-done {
  opacity: 0.56;
}

.list-row.is-done .row-title {
  text-decoration: line-through;
}

.chk-box {
  width: 17px;
  height: 17px;
  border-radius: 5px;
  border: 1.5px solid var(--border-strong);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 11px;
  font-weight: 700;
  flex-shrink: 0;
}

.chk-box.is-checked {
  background: var(--ok);
  border-color: var(--ok);
  color: #ffffff;
}

.slot-mini {
  font-size: 11px;
  font-weight: 600;
  color: var(--ink-muted);
  flex-shrink: 0;
}

.row-title {
  flex: 1;
  min-width: 0;
  font-size: 13.5px;
  font-weight: 500;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.row-min {
  font-size: 12px;
  flex-shrink: 0;
}

.todo-pool {
  padding: 13px 15px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.todo-row {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  padding: 7px 6px;
  border: 0;
  border-radius: var(--radius-xs);
  background: transparent;
  text-align: left;
}

.todo-row:hover {
  background: var(--surface-subtle);
}

.inbox-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 12px 16px;
  border-color: color-mix(in srgb, var(--accent) 40%, var(--border));
  background: color-mix(in srgb, var(--accent-soft) 40%, var(--surface));
  text-align: left;
}

.inbox-left {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
}

.inbox-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
}

.inbox-hint {
  font-size: 12px;
}

.mirror-row {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 12px 16px;
  text-align: left;
}

.mirror-top {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}

.mini-bar-track {
  position: relative;
  height: 6px;
  border-radius: 99px;
  background: var(--surface-subtle);
  overflow: hidden;
}

.mini-bar-seg {
  position: absolute;
  top: 0;
  bottom: 0;
  border-radius: 99px;
}

.chevron {
  font-size: 18px;
  color: var(--ink-faint);
  line-height: 1;
}

/* Morning & Night cards */
.block-card {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.card-label {
  font-size: 12px;
  font-weight: 700;
  color: var(--ink-muted);
}

.card-head-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.review-excerpt {
  font-size: 13.5px;
  line-height: 1.6;
}

.proposal-note {
  margin: 0;
  font-size: 13px;
  color: var(--ink-secondary);
}

.compact-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.compact-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13.5px;
}

.compact-title {
  flex: 1;
  min-width: 0;
}

.morning-actions {
  display: flex;
  gap: 8px;
  margin-top: 4px;
}

.triage-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.triage-row {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--surface-subtle);
}

.triage-title {
  font-size: 13.5px;
  font-weight: 600;
}

.triage-btns {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.mini-btn {
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  font-size: 12px;
  font-weight: 600;
  color: var(--ink);
}

.mini-btn.is-muted {
  color: var(--ink-muted);
}

.truth-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(110px, 1fr));
  gap: 10px;
}

.truth-item {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 12px;
}

.truth-item strong {
  font-size: 14.5px;
}

.night-gap {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.text-link {
  border: 0;
  background: transparent;
  padding: 0;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--accent-text);
}

.finish-btn {
  width: 100%;
  min-height: 42px;
}

.sleep-card {
  padding: 36px 20px;
  text-align: center;
  align-items: center;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.sleep-card strong {
  font-size: 17px;
}

.sleep-card p {
  margin: 0;
  font-size: 13.5px;
}
</style>
