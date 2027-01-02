<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { api, errorMessage } from '../api'
import type { DailyBlockView, OrbitSnapshot, PlanProposal, Timeline } from '../api/types'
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
const { selectedDate, status, unreachable, stepSelectedDate, markReachable, markUnreachable, showToast } = useAppState()

const orbit = ref<OrbitSnapshot | null>(null)
const timeline = ref<Timeline | null>(null)
const loading = ref(true)
const drawerOpen = ref(false)
const manualMoment = ref<MomentMode | null>(null)
const closedForNight = ref(false)
const reviewBusy = ref(false)
const planDayBusy = ref(false)
const sayBarRef = ref<InstanceType<typeof SayBar> | null>(null)
const waitingMuse = ref(false)
const proposalBusyId = ref<string | null>(null)
let musePollTimer: ReturnType<typeof setTimeout> | null = null

function stopMusePoll() {
  if (musePollTimer) {
    clearTimeout(musePollTimer)
    musePollTimer = null
  }
  waitingMuse.value = false
}

function startMusePoll() {
  stopMusePoll()
  waitingMuse.value = true
  const baselinePropIds = new Set(todayProposals.value.map((p) => p.id))
  const baselineReplyAt = orbit.value?.todayMuseReply?.updatedAt ?? 0
  const baselineBriefAt = orbit.value?.museBrief?.updatedAt ?? 0
  let ticks = 0
  const scheduleNext = () => {
    const delayMs = ticks < 12 ? 5000 : 10000
    musePollTimer = setTimeout(async () => {
      ticks++
      await loadAll(selectedDate.value, true, true)
      const hasNewProp = todayProposals.value.some((p) => !baselinePropIds.has(p.id))
      const hasNewReply = (orbit.value?.todayMuseReply?.updatedAt ?? 0) > baselineReplyAt
      const hasNewBrief = (orbit.value?.museBrief?.updatedAt ?? 0) > baselineBriefAt
      if (hasNewProp || hasNewReply || hasNewBrief || ticks >= 24) {
        stopMusePoll()
      } else if (waitingMuse.value) {
        scheduleNext()
      }
    }, delayMs)
  }
  scheduleNext()
}

function proposalAuthorLabel(author?: string): string {
  if (!author || author === 'builtin') return '沙漏助手'
  return author
}

function proposalOpLabel(op: PlanProposal['ops'][number]): string {
  switch (op.op) {
    case 'mark_day_reported':
      return `报备 ${op.date ? op.date.slice(5) : ''} · ${op.title || '变动休整'}`.trim()
    case 'move_block':
      return `顺延至 ${op.date ? op.date.slice(5) : '次日'}${op.title ? ` · ${op.title}` : ''}`
    case 'upsert_block':
      return `+ ${SLOT_SHORT[op.slot ?? ''] || ''} ${op.title || ''}${op.targetMin ? ` (${op.targetMin}m)` : ''}`.trim()
    case 'upsert_anchor':
      return `锚点 · ${op.title || ''} ${op.timeOfDay || ''}`.trim()
    case 'delete_block':
      return '移除旧推进格'
    default:
      return op.title || op.op
  }
}

async function applyProposalInline(p: PlanProposal) {
  if (proposalBusyId.value) return
  proposalBusyId.value = p.id
  try {
    await api.applyProposal(p.id)
    showToast('已应用到日程轨道', 'ok')
    await loadAll(selectedDate.value, true, true)
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    proposalBusyId.value = null
  }
}

async function rejectProposalInline(p: PlanProposal) {
  if (proposalBusyId.value) return
  proposalBusyId.value = p.id
  try {
    await api.rejectProposal(p.id)
    showToast('已忽略该草案', 'info')
    await loadAll(selectedDate.value, true, true)
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    proposalBusyId.value = null
  }
}

onUnmounted(() => stopMusePoll())

async function dismissTodayReply() {
  try {
    await api.dismissMuseReply('today')
    if (orbit.value) orbit.value = { ...orbit.value, todayMuseReply: null }
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

const SLOT_SHORT: Record<string, string> = {
  morning: '上午',
  afternoon: '下午',
  evening: '晚间',
  flex: '换脑',
  habit: '小格',
}

async function loadAll(date = selectedDate.value, silent = false, forceSync = false) {
  if (!silent) loading.value = true
  try {
    const [orb, tl] = await Promise.all([api.orbit(date, forceSync), api.timeline(date)])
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

watch(selectedDate, (d) => void loadAll(d, false, true), { immediate: true })
useVisibilityPoll(() => loadAll(selectedDate.value, true, false), 30_000, false)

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

const todayProposals = computed(() =>
  orbit.value?.todayProposals ?? (orbit.value?.pendingProposals ?? []).filter((p) => p.scope !== 'blueprint'),
)
const pendingProposals = todayProposals
const todayMuseReply = computed(() => orbit.value?.todayMuseReply ?? null)
const offlineGaps = computed(() => orbit.value?.offlineGaps ?? [])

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

const autoMoment = computed<MomentMode>(() => {
  const now = new Date()
  const mins = now.getHours() * 60 + now.getMinutes()
  let nightStart = 22 * 60 + 30
  if (reconcileAnchor.value?.timeOfDay) {
    const [h, m] = reconcileAnchor.value.timeOfDay.split(':').map(Number)
    if (!Number.isNaN(h) && !Number.isNaN(m)) nightStart = Math.max(18 * 60, h * 60 + m - 60)
  }
  if (mins >= nightStart || mins < 4 * 60) return 'night'
  if (totalCount.value === 0 && pendingProposals.value.length > 0) return 'morning'
  if (mins < 10 * 60 + 30 && doneCount.value === 0 && orbit.value?.yesterdayReview) return 'morning'
  return 'day'
})

const currentMoment = computed<MomentMode>(() => manualMoment.value ?? autoMoment.value)

const isPastBedtime = computed(() => {
  const h = new Date().getHours()
  return h >= 0 && h < 4
})

const dateShort = computed(() => formatDateLabel(selectedDate.value))

// Horological Ring Calculations (Apple Watch concentric rings)
const driftRatio = computed(() => {
  const lim = Math.max(1, guardrails.value.driftLimitMin)
  return Math.min(1, guardrails.value.driftMin / lim)
})
const taskRatio = computed(() => {
  if (totalCount.value <= 0) return 0
  return Math.min(1, doneCount.value / totalCount.value)
})
const focusRatio = computed(() => {
  const targetMs = 6 * 60 * 60 * 1000
  return Math.min(1, (orbit.value?.activeMs ?? 0) / targetMs)
})

const RING_OUTER_C = 2 * Math.PI * 42
const RING_MID_C = 2 * Math.PI * 31
const RING_INNER_C = 2 * Math.PI * 20

// Cron-style 04:00–04:00 physiological timeline bar
const timelineSegments = computed(() => {
  const tl = timeline.value
  if (!tl || !tl.segments.length || !tl.dayStartAt || !tl.dayEndAt) return []
  const startAt = tl.dayStartAt
  const span = Math.max(1, tl.dayEndAt - startAt)
  return tl.segments
    .filter((s) => s.kind === 'activity' || s.kind === 'life' || s.kind === 'offline')
    .slice(0, 80)
    .map((s) => ({
      id: s.id,
      left: Math.max(0, ((s.startedAt - startAt) / span) * 100),
      width: Math.max(0.8, ((s.endedAt - s.startedAt) / span) * 100),
      color: s.kind === 'offline' ? '#f59e0b' : categoryColor(s.category),
    }))
})

const nowNeedle = computed(() => {
  const tl = timeline.value
  const nowMs = Date.now()
  if (tl?.dayStartAt && tl?.dayEndAt && nowMs >= tl.dayStartAt && nowMs <= tl.dayEndAt) {
    const pct = ((nowMs - tl.dayStartAt) / Math.max(1, tl.dayEndAt - tl.dayStartAt)) * 100
    return { show: true, left: Math.min(98, Math.max(2, pct)), clock: formatClock(nowMs) }
  }
  return { show: false, left: 50, clock: formatClock(nowMs) }
})

// Live chronological feed for right inspector (latest first)
const liveFeedItems = computed(() => {
  const items: Array<{
    id: string
    kind: 'activity' | 'life' | 'offline'
    startedAt: number
    endedAt: number
    durationMs: number
    title: string
    subtitle: string
    color: string
    isBreach: boolean
  }> = []

  for (const g of offlineGaps.value) {
    items.push({
      id: `gap-${g.id}`,
      kind: 'offline',
      startedAt: g.startedAt,
      endedAt: g.endedAt,
      durationMs: g.durationMs,
      title: '离屏空白',
      subtitle: g.sugLabel ? `${g.sugLabel}？` : '待确认归类',
      color: 'var(--warn)',
      isBreach: false,
    })
  }

  for (const s of timeline.value?.segments ?? []) {
    if (s.kind !== 'activity' && s.kind !== 'life') continue
    const dur = Math.max(0, s.endedAt - s.startedAt)
    if (dur < 60_000) continue
    const isLeisure = s.category === 'leisure'
    items.push({
      id: s.id,
      kind: s.kind,
      startedAt: s.startedAt,
      endedAt: s.endedAt,
      durationMs: dur,
      title: s.app || s.title || '活动记录',
      subtitle: s.title && s.title !== s.app ? s.title : (isLeisure ? '偏航' : '专注记录'),
      color: categoryColor(s.category),
      isBreach: isLeisure && guardrails.value.driftExceeded,
    })
  }

  return items.sort((a, b) => b.startedAt - a.startedAt).slice(0, 7)
})

const mentorHeadline = computed(() => {
  if (orbit.value?.museBrief?.content) return orbit.value.museBrief.content
  if (orbit.value?.todayReview?.content) return orbit.value.todayReview.content
  if (guardrails.value.driftExceeded) {
    const over = guardrails.value.driftMin - guardrails.value.driftLimitMin
    return `今日偏航已达 **${guardrails.value.driftMin}m**（超出 ${guardrails.value.driftLimitMin}m 红线 +${over}m）。${nowBlock.value ? `建议立刻回到「${nowBlock.value.title}」收口。` : '建议立刻收口，把注意力拉回主线。'}`
  }
  if (nowBlock.value) {
    return `当前主线推进中：**${nowBlock.value.title}**。保持专注节律，23:30 统一对账。`
  }
  return '节奏平稳。随时在上方一句话补记线下事，或直接向导师发问。'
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
  <div class="today-workspace">
    <!-- ==================== CENTER PRIMARY WORKSPACE ==================== -->
    <main class="primary-pane">
      <!-- Header: Date + Physiological Day + Date Step + Moment Switch -->
      <header class="pane-header">
        <div class="date-col">
          <div class="date-title-row">
            <h1>{{ dateShort }}</h1>
            <div class="date-step">
              <button type="button" class="step-btn" aria-label="前一天" @click="stepSelectedDate(-1)">‹</button>
              <button type="button" class="step-btn" aria-label="后一天" @click="stepSelectedDate(1)">›</button>
            </div>
          </div>
          <div class="date-sub tabular">
            生理日 04:00–04:00
            <template v-if="nextEventAnchor && nextEventAnchor.daysUntil !== undefined">
              · 距{{ nextEventAnchor.title }} {{ nextEventAnchor.daysUntil === 0 ? '今天' : `${nextEventAnchor.daysUntil} 天` }}
            </template>
          </div>
        </div>

        <div class="header-tools">
          <span class="mobile-status-chip">
            <span class="live-dot" :class="{ paused: Boolean(status?.pausedUntil && status.pausedUntil > Date.now()) || unreachable }"></span>
            {{ unreachable ? '离线' : status?.pausedUntil && status.pausedUntil > Date.now() ? '已暂停' : '采集中' }}
          </span>
          <div class="moment-switch" role="tablist" aria-label="时段视图">
            <button type="button" :class="{ active: currentMoment === 'morning' }" @click="manualMoment = 'morning'">晨起</button>
            <button type="button" :class="{ active: currentMoment === 'day' }" @click="manualMoment = 'day'">专注</button>
            <button type="button" :class="{ active: currentMoment === 'night' }" @click="manualMoment = 'night'">对账</button>
          </div>
        </div>
      </header>

      <!-- Inline Things 3 Quick Capture Bar -->
      <SayBar
        ref="sayBarRef"
        :date="selectedDate"
        scope="today"
        inline
        @committed="loadAll(selectedDate, true)"
        @muse-sent="startMusePoll"
      />

      <!-- Muse Auto-Poll Banner (up to 3 min) -->
      <div v-if="waitingMuse" class="muse-wait-banner">
        <span class="wait-dot"></span>
        <span>已交给 Muse，正在等待响应（最长 3 分钟自动同步刷新）…</span>
        <button type="button" class="text-action" @click="stopMusePoll">停止等待</button>
      </div>

      <!-- Pinned Muse Brief Card -->
      <section v-if="orbit?.museBrief?.content" class="app-card muse-brief-card">
        <div class="muse-brief-label">✦ {{ (orbit.museBrief.author || 'Muse').toUpperCase() }} 今日主线</div>
        <p class="muse-brief-text">{{ orbit.museBrief.content }}</p>
      </section>

      <!-- In-Place Today Muse Reply / Follow-up Card -->
      <section v-if="todayMuseReply?.content" class="app-card muse-reply-card">
        <div class="section-head">
          <strong style="font-size: 13.5px; color: var(--accent-text)">
            {{ todayMuseReply.author || 'Muse' }} 回信
          </strong>
          <div style="display: flex; gap: 10px">
            <button type="button" class="text-action" @click="sayBarRef?.focusWith('', 'muse')">回复</button>
            <button type="button" class="text-action" @click="dismissTodayReply">知道了</button>
          </div>
        </div>
        <div class="review-body" style="font-size: 13.5px; line-height: 1.6">
          <SafeMarkdown :content="todayMuseReply.content" />
        </div>
      </section>

      <!-- Inline Pending Proposals (Always visible at top across Morning / Day / Night) -->
      <section
        v-for="p in pendingProposals"
        :key="p.id"
        class="app-card proposal-inline-card"
        aria-label="待确认草案"
      >
        <div class="section-head">
          <strong style="font-size: 13.5px; color: var(--accent-text)">
            {{ proposalAuthorLabel(p.author) }} 草案（待确认）
          </strong>
          <span class="muted tabular" style="font-size: 12px">{{ p.ops.length }} 项变更</span>
        </div>
        <p class="proposal-inline-summary">{{ p.summary }}</p>
        <ul v-if="p.ops.length" class="proposal-inline-ops">
          <li v-for="(op, idx) in p.ops.slice(0, 6)" :key="idx">
            {{ proposalOpLabel(op) }}
          </li>
          <li v-if="p.ops.length > 6" class="muted">…另有 {{ p.ops.length - 6 }} 项变更</li>
        </ul>
        <div class="action-row">
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="proposalBusyId === p.id"
            @click="applyProposalInline(p)"
          >
            {{ proposalBusyId === p.id ? '应用中…' : '确认并应用' }}
          </button>
          <button
            type="button"
            class="btn btn-soft btn-sm"
            :disabled="proposalBusyId === p.id"
            @click="rejectProposalInline(p)"
          >
            暂不
          </button>
          <button type="button" class="btn btn-ghost btn-sm" @click="drawerOpen = true">查看明细</button>
        </div>
      </section>

      <!-- Signature Horological Strip (Apple Watch Concentric Rings + Cron 04:00–04:00 Bar) -->
      <section class="app-card horo-card" aria-label="今日表盘节律">
        <div class="horo-rings">
          <svg class="dial-svg" viewBox="0 0 100 100" aria-hidden="true">
            <!-- Outer Coral Ring: Drift Guardrail -->
            <circle cx="50" cy="50" r="42" fill="none" stroke="rgba(229,72,77,0.16)" stroke-width="7.5" />
            <circle
              cx="50"
              cy="50"
              r="42"
              fill="none"
              stroke="var(--danger)"
              stroke-width="7.5"
              stroke-linecap="round"
              :stroke-dasharray="`${Math.max(4, driftRatio * RING_OUTER_C)} ${RING_OUTER_C}`"
              transform="rotate(-90 50 50)"
            />
            <!-- Middle Emerald Ring: Daily Blocks Progress -->
            <circle cx="50" cy="50" r="31" fill="none" stroke="rgba(16,185,129,0.16)" stroke-width="7.5" />
            <circle
              cx="50"
              cy="50"
              r="31"
              fill="none"
              stroke="var(--ok)"
              stroke-width="7.5"
              stroke-linecap="round"
              :stroke-dasharray="`${Math.max(4, taskRatio * RING_MID_C)} ${RING_MID_C}`"
              transform="rotate(-90 50 50)"
            />
            <!-- Inner Sapphire Ring: Active Focus Time -->
            <circle cx="50" cy="50" r="20" fill="none" stroke="rgba(59,130,246,0.18)" stroke-width="7.5" />
            <circle
              cx="50"
              cy="50"
              r="20"
              fill="none"
              stroke="var(--accent)"
              stroke-width="7.5"
              stroke-linecap="round"
              :stroke-dasharray="`${Math.max(4, focusRatio * RING_INNER_C)} ${RING_INNER_C}`"
              transform="rotate(-90 50 50)"
            />
          </svg>

          <div class="dial-metrics tabular">
            <div class="m-row">
              <span class="m-k">专注</span>
              <span class="m-v">{{ formatDurationShort(orbit?.activeMs ?? 0) }}</span>
            </div>
            <div class="m-row">
              <span class="m-k">推进</span>
              <span class="m-v">{{ doneCount }}/{{ totalCount }} 格</span>
            </div>
            <div class="m-row">
              <span class="m-k">偏航</span>
              <span class="m-v" :class="{ 'text-danger': guardrails.driftExceeded }">
                {{ guardrails.driftMin }}/{{ guardrails.driftLimitMin }}m
              </span>
            </div>
            <div class="m-row">
              <span class="m-k">起床</span>
              <span class="m-v" :class="{ 'text-danger': guardrails.wakeExceeded }">
                {{ orbit?.wakeClock || '--:--' }}
              </span>
            </div>
          </div>
        </div>

        <button type="button" class="horo-timeline" title="查看完整时间流与回看" @click="router.push('/review')">
          <div v-if="nowNeedle.show" class="now-pill tabular" :style="{ left: `${nowNeedle.left}%` }">
            {{ nowNeedle.clock }}
          </div>
          <div class="cron-track">
            <span
              v-for="seg in timelineSegments"
              :key="seg.id"
              class="cron-seg"
              :style="{ left: `${seg.left}%`, width: `${seg.width}%`, background: seg.color }"
            ></span>
            <span v-if="nowNeedle.show" class="cron-needle" :style="{ left: `${nowNeedle.left}%` }"></span>
          </div>
          <div class="cron-ticks tabular">
            <span>04</span><span>08</span><span>12</span><span>16</span><span>20</span><span>00</span><span>04</span>
          </div>
        </button>
      </section>

      <!-- Mobile-only 1-line Mentor Alert Strip -->
      <button
        type="button"
        class="mobile-mentor-strip"
        :class="{ 'is-alert': guardrails.driftExceeded }"
        @click="drawerOpen = true"
      >
        <span class="strip-dot" :class="{ 'is-alert': guardrails.driftExceeded }"></span>
        <span class="strip-text">
          <strong>导师：</strong>{{ guardrails.driftExceeded ? `偏航 ${guardrails.driftMin}m 已超红线` : (nowBlock ? `当前焦点：${nowBlock.title}` : '今日节奏平稳') }}
        </span>
        <span class="chevron">›</span>
      </button>

      <div v-if="loading && !orbit" class="empty-state">正在同步生理日账本…</div>

      <!-- ==================== MOMENT 1: MORNING START ==================== -->
      <template v-else-if="currentMoment === 'morning'">
        <section v-if="orbit?.yesterdayReview" class="app-card section-card">
          <div class="section-head">
            <h2>昨晚对账</h2>
            <span class="muted">{{ orbit.yesterdayReview.model || '导师' }}</span>
          </div>
          <div class="review-body">
            <SafeMarkdown :content="orbit.yesterdayReview.content" />
          </div>
        </section>

        <section class="app-card section-card">
          <div class="section-head">
            <h2>{{ pendingProposals.length ? (proposalIsForTomorrow ? '明日草案（待确认）' : '今日草案（待确认）') : `今日推进格（${totalCount}）` }}</h2>
          </div>
          <p v-if="pendingProposals.length" class="muted" style="margin: 0 0 12px; font-size: 13.5px">
            {{ pendingProposals[0].summary }}
          </p>
          <div v-if="morningPreviewBlocks.length" class="task-list">
            <div v-for="b in morningPreviewBlocks" :key="b.id" class="task-row">
              <span class="slot-badge">{{ SLOT_SHORT[b.slot] || b.slot }}</span>
              <div class="task-main">
                <div class="task-title">{{ b.title }}</div>
                <div v-if="b.targetMin > 0" class="task-meta tabular">目标 {{ b.targetMin }}m</div>
              </div>
            </div>
          </div>
          <p v-else class="muted" style="margin: 0 0 12px; font-size: 13.5px">
            今天尚未排推进格，可一键从阶段计划生成。
          </p>
          <div class="action-row">
            <button type="button" class="btn btn-primary" @click="startToday">
              {{ pendingProposals.length ? '确认并开始今天' : '开始今天' }}
            </button>
            <button type="button" class="btn btn-soft" @click="sayBarRef?.focusWith('调整一下今天的安排：', 'change')">
              调一下
            </button>
          </div>
        </section>
      </template>

      <!-- ==================== MOMENT 3: NIGHT RECONCILE ==================== -->
      <template v-else-if="currentMoment === 'night'">
        <section v-if="closedForNight" class="app-card section-card center-card">
          <h2>今天已收工</h2>
          <p class="muted">明天 {{ wakeAnchor?.timeOfDay || '08:00' }} 见。</p>
          <p v-if="isPastBedtime" class="text-danger" style="font-size: 13px">已过 {{ guardrails.bedtime }}，放下屏幕早点睡。</p>
          <button type="button" class="btn btn-ghost btn-sm" @click="closedForNight = false">再看一眼</button>
        </section>

        <template v-else>
          <section class="app-card section-card">
            <div class="section-head">
              <h2>未完成推进格收口</h2>
              <span class="muted tabular">{{ doneCount }} / {{ totalCount }} 已落袋</span>
            </div>
            <div v-if="todoBlocks.length" class="triage-list">
              <div v-for="b in todoBlocks" :key="b.id" class="triage-row">
                <span class="triage-name">{{ b.title }}</span>
                <div class="triage-actions">
                  <button type="button" class="btn btn-soft btn-sm" @click="carryToTomorrow(b)">顺延明天</button>
                  <button type="button" class="btn btn-ghost btn-sm" @click="reportBlockOff(b)">报备</button>
                  <button type="button" class="btn btn-ghost btn-sm" @click="removeBlock(b)">移除</button>
                </div>
              </div>
            </div>
            <p v-else class="muted" style="margin: 0; font-size: 13.5px">今日推进格已全部清空。</p>
          </section>

          <section v-if="offlineGaps.length" class="app-card section-card">
            <div class="section-head">
              <h2>漏记离屏（{{ offlineGaps.length }} 段）</h2>
            </div>
            <div v-for="g in offlineGaps.slice(0, 3)" :key="g.id" class="triage-row">
              <span class="tabular" style="font-size: 13px">
                {{ formatClock(g.startedAt) }}–{{ formatClock(g.endedAt) }} · {{ formatDurationShort(g.durationMs) }}
              </span>
              <div class="triage-actions">
                <button type="button" class="btn btn-soft btn-sm" @click="quickFillGap(g.id, g.startedAt, g.endedAt, 'study', '纸质自习')">自习</button>
                <button type="button" class="btn btn-soft btn-sm" @click="quickFillGap(g.id, g.startedAt, g.endedAt, 'meal', '吃饭')">吃饭</button>
                <button type="button" class="btn btn-soft btn-sm" @click="quickFillGap(g.id, g.startedAt, g.endedAt, 'sleep', '午休')">午休</button>
              </div>
            </div>
          </section>

          <div class="action-row">
            <button type="button" class="btn btn-primary" @click="closedForNight = true">确认收工</button>
            <button type="button" class="btn btn-soft" :disabled="reviewBusy" @click="generateTonightReview">
              {{ reviewBusy ? '生成中…' : '生成今晚对账' }}
            </button>
          </div>
        </template>
      </template>

      <!-- ==================== MOMENT 2: DAY FOCUS (DEFAULT) ==================== -->
      <template v-else>
        <section class="tasks-block">
          <div class="section-head">
            <h2>今日任务</h2>
            <span class="muted tabular">{{ totalCount > 0 ? `已完成 ${doneCount}/${totalCount}` : '待排格' }}</span>
          </div>

          <!-- Empty / All-done / Reported-off Calm State -->
          <div v-if="!nowBlock && !doneBlocks.length" class="app-card section-card">
            <template v-if="reportedBlocks.length">
              <strong>今天是报备变动日</strong>
              <p class="muted" style="margin: 6px 0 0">{{ reportedBlocks[0].title }}</p>
            </template>
            <template v-else>
              <strong>今天还没有排推进格</strong>
              <p class="muted" style="margin: 6px 0 14px; font-size: 13.5px">从当前阶段计划切出今天的 3–4 个推进格，聚焦当下。</p>
              <div class="action-row">
                <button type="button" class="btn btn-primary btn-sm" :disabled="planDayBusy" @click="triggerPlanDay">
                  {{ planDayBusy ? '生成中…' : '帮我排今天' }}
                </button>
                <button type="button" class="btn btn-soft btn-sm" @click="router.push('/goals')">去定目标</button>
              </div>
            </template>
          </div>

          <!-- Things 3 Precision Checklist -->
          <div v-else class="task-list">
            <!-- Focused Active Row -->
            <div v-if="nowBlock" class="task-row is-focus">
              <button
                type="button"
                class="chk-btn is-focus-ring"
                aria-label="标记完成"
                @click="toggleBlock(nowBlock)"
              ></button>
              <div class="task-main">
                <div class="task-title">{{ nowBlock.title }}</div>
                <div class="task-meta tabular">
                  {{ SLOT_SHORT[nowBlock.slot] || nowBlock.slot }}
                  <template v-if="nowBlock.note"> · {{ nowBlock.note }}</template>
                  <template v-if="nowBlock.targetMin > 0">
                    · {{ nowBlock.actualMin > 0 ? `${nowBlock.actualMin} / ` : '' }}{{ nowBlock.targetMin }}m
                  </template>
                </div>
                <div v-if="nowBlock.targetMin > 0" class="focus-progress">
                  <div
                    class="focus-progress-fill"
                    :style="{ width: Math.min(100, Math.round(((nowBlock.actualMin || 0) / nowBlock.targetMin) * 100)) + '%' }"
                  ></div>
                </div>
              </div>
              <div class="task-row-actions">
                <button type="button" class="btn btn-ghost btn-sm" @click="sayBarRef?.focusWith(`挪一下「${nowBlock.title}」：`, 'change')">
                  变动
                </button>
                <button type="button" class="btn btn-primary btn-sm" @click="toggleBlock(nowBlock)">完成</button>
              </div>
            </div>

            <!-- Remaining Todo Rows -->
            <div v-for="b in restTodoBlocks" :key="b.id" class="task-row">
              <button
                type="button"
                class="chk-btn"
                :class="{ 'is-sq': b.slot === 'habit' }"
                aria-label="标记完成"
                @click="toggleBlock(b)"
              ></button>
              <div class="task-main">
                <div class="task-title">
                  {{ b.title }}
                  <span v-if="b.slot === 'habit'" class="pill-tag">小格</span>
                </div>
                <div class="task-meta tabular">
                  {{ SLOT_SHORT[b.slot] || b.slot }}
                  <template v-if="b.targetMin > 0"> · 目标 {{ b.targetMin }}m</template>
                </div>
              </div>
            </div>

            <!-- Completed Rows -->
            <div v-for="b in doneBlocks" :key="b.id" class="task-row is-done">
              <button
                type="button"
                class="chk-btn is-checked"
                aria-label="取消完成"
                @click="toggleBlock(b)"
              >
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="3.2" aria-hidden="true">
                  <path d="M20 6L9 17l-5-5" stroke-linecap="round" stroke-linejoin="round" />
                </svg>
              </button>
              <div class="task-main">
                <div class="task-title">{{ b.title }}</div>
                <div class="task-meta tabular">
                  {{ SLOT_SHORT[b.slot] || b.slot }}
                  <template v-if="b.actualMin > 0 || b.targetMin > 0"> · {{ b.actualMin || b.targetMin }}m</template>
                  · 已落袋
                </div>
              </div>
            </div>
          </div>
        </section>

        <!-- Unscheduled Todo Pool -->
        <section v-if="unscheduledTodos.length" class="tasks-block">
          <div class="section-head">
            <h2>待办池</h2>
            <span class="muted">{{ unscheduledTodos.length }} 项等待安排</span>
          </div>
          <div class="task-list">
            <div v-for="t in unscheduledTodos" :key="t.id" class="task-row">
              <button type="button" class="chk-btn is-sq" aria-label="完成待办" @click="toggleBlock(t)"></button>
              <div class="task-main">
                <div class="task-title">{{ t.title }}</div>
              </div>
            </div>
          </div>
        </section>

        <!-- Pending Confirm Banner (offline gaps; proposals are shown inline at top) -->
        <button v-if="offlineGaps.length > 0" type="button" class="app-card confirm-banner" @click="drawerOpen = true">
          <span class="confirm-left">
            <span class="warn-dot"></span>
            <strong>待你确认</strong>
            <span class="muted">{{ offlineGaps.length }} 段离屏</span>
          </span>
          <span class="chevron">›</span>
        </button>
      </template>
    </main>

    <!-- ==================== RIGHT INSPECTOR PANE (Desktop & Pad) ==================== -->
    <aside class="inspector-pane" aria-label="导师即时对账与实时时间流">
      <section class="ins-section">
        <div class="ins-head">
          <h2>导师即时对账</h2>
          <div class="ins-head-right">
            <button
              type="button"
              class="text-action"
              :disabled="reviewBusy"
              @click="generateTonightReview"
            >
              {{ reviewBusy ? '生成中…' : '刷新对账' }}
            </button>
            <span class="status-dot" :class="{ 'is-alert': guardrails.driftExceeded }"></span>
          </div>
        </div>
        <div class="mentor-card">
          <SafeMarkdown :content="mentorHeadline" />
        </div>
      </section>

      <section class="ins-section">
        <div class="ins-head">
          <h2>实时时间流</h2>
          <button type="button" class="text-action" @click="router.push('/review')">全部 ›</button>
        </div>

        <div v-if="!liveFeedItems.length" class="muted" style="font-size: 13px; padding: 12px 0">
          今日暂无时间流记录。
        </div>

        <div v-else class="feed-list">
          <div
            v-for="item in liveFeedItems"
            :key="item.id"
            class="feed-row"
            :class="{ 'is-breach': item.isBreach }"
          >
            <span class="feed-dot" :style="{ background: item.color }"></span>
            <div class="feed-body">
              <div class="feed-time tabular">{{ formatClock(item.startedAt) }}</div>
              <div class="feed-desc">{{ item.title }} · {{ item.subtitle }}</div>
            </div>
            <div class="feed-right">
              <div class="feed-dur tabular">{{ formatDurationShort(item.durationMs) }}</div>
              <button
                v-if="item.kind === 'offline'"
                type="button"
                class="confirm-chip"
                @click="drawerOpen = true"
              >
                确认
              </button>
            </div>
          </div>
        </div>
      </section>
    </aside>

    <!-- Confirm Drawer (Proposals + Offline Gaps) -->
    <ConfirmDrawer
      :open="drawerOpen"
      :proposals="pendingProposals"
      :offline-gaps="offlineGaps"
      :anchors="orbit?.anchors ?? []"
      @close="drawerOpen = false"
      @updated="loadAll(selectedDate, true)"
      @adjust="(seed) => { drawerOpen = false; sayBarRef?.focusWith(seed, 'change') }"
    />
  </div>
</template>

<style scoped>
.today-workspace {
  min-height: 100vh;
  display: grid;
  grid-template-columns: minmax(0, 1fr) var(--inspector-width);
}

/* Center Primary Pane */
.primary-pane {
  padding: 32px clamp(20px, 3.2vw, 44px) 64px;
  display: flex;
  flex-direction: column;
  gap: 22px;
  min-width: 0;
}

.pane-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
}

.date-title-row {
  display: flex;
  align-items: center;
  gap: 10px;
}

.date-col h1 {
  margin: 0;
  font-size: clamp(24px, 2.5vw, 30px);
  font-weight: 700;
  letter-spacing: -0.02em;
  line-height: 1.2;
}

.date-step {
  display: inline-flex;
  gap: 2px;
}

.step-btn {
  width: 26px;
  height: 26px;
  border-radius: 7px;
  border: 1px solid var(--border);
  background: var(--surface);
  color: var(--ink-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 15px;
  line-height: 1;
}

.step-btn:hover {
  background: var(--surface-hover);
  color: var(--ink);
}

.date-sub {
  margin-top: 5px;
  font-size: 13.5px;
  color: var(--ink-muted);
}

.header-tools {
  display: flex;
  align-items: center;
  gap: 10px;
}

.mobile-status-chip {
  display: none;
  align-items: center;
  gap: 6px;
  padding: 5px 10px;
  border-radius: var(--radius-pill);
  background: var(--surface);
  border: 1px solid var(--border);
  font-size: 12px;
  color: var(--ink-muted);
}

.live-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--ok);
}

.live-dot.paused {
  background: var(--warn);
}

.moment-switch {
  display: inline-flex;
  padding: 3px;
  border-radius: 10px;
  background: var(--surface-subtle);
  border: 1px solid var(--border);
}

.moment-switch button {
  padding: 5px 11px;
  border: 0;
  border-radius: 7px;
  background: transparent;
  color: var(--ink-muted);
  font-size: 12.5px;
  font-weight: 500;
}

.moment-switch button.active {
  background: var(--surface-elevated);
  color: var(--ink);
  font-weight: 600;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.08);
}

.muse-wait-banner {
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 10px 14px;
  border-radius: var(--radius-sm);
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  font-size: 13px;
  color: var(--ink-secondary);
}

.muse-wait-banner span:nth-child(2) {
  flex: 1;
}

.wait-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--accent);
}

.muse-reply-card {
  padding: 14px 16px;
  border-color: var(--accent-border);
  background: var(--accent-soft);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.focus-progress {
  margin-top: 8px;
  height: 4px;
  border-radius: 999px;
  background: var(--track-bg);
  overflow: hidden;
  max-width: 240px;
}

.focus-progress-fill {
  height: 100%;
  border-radius: 999px;
  background: var(--accent);
}

/* Signature Horological Strip */
.horo-card {
  padding: 22px 24px;
  display: grid;
  grid-template-columns: 244px minmax(0, 1fr);
  align-items: center;
  gap: 26px;
}

.horo-rings {
  display: flex;
  align-items: center;
  gap: 18px;
  padding-right: 20px;
  border-right: 1px solid var(--border);
}

.dial-svg {
  width: 84px;
  height: 84px;
  flex-shrink: 0;
}

.dial-metrics {
  flex: 1;
  display: flex;
  flex-direction: column;
  gap: 7px;
}

.m-row {
  display: flex;
  justify-content: space-between;
  align-items: baseline;
  font-size: 13.5px;
}

.m-k {
  color: var(--ink-muted);
}

.m-v {
  font-weight: 600;
  color: var(--ink);
}

.horo-timeline {
  border: 0;
  background: transparent;
  padding: 22px 0 0;
  margin: 0;
  position: relative;
  text-align: left;
  width: 100%;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.now-pill {
  position: absolute;
  top: 0;
  transform: translateX(-50%);
  background: var(--danger);
  color: #ffffff;
  font-size: 11px;
  font-weight: 700;
  padding: 1px 8px;
  border-radius: var(--radius-pill);
  line-height: 1.45;
}

.cron-track {
  position: relative;
  height: 32px;
  border-radius: 8px;
  background: var(--track-bg);
}

.cron-seg {
  position: absolute;
  top: 3px;
  bottom: 3px;
  border-radius: 5px;
}

.cron-needle {
  position: absolute;
  top: -5px;
  bottom: -7px;
  width: 2px;
  background: var(--danger);
}

.cron-ticks {
  display: flex;
  justify-content: space-between;
  font-size: 11.5px;
  color: var(--ink-faint);
}

/* Mobile Mentor Strip (hidden on desktop/pad) */
.mobile-mentor-strip {
  display: none;
  width: 100%;
  align-items: center;
  gap: 10px;
  padding: 11px 14px;
  border-radius: var(--radius-md);
  border: 1px solid var(--border);
  background: var(--surface);
  text-align: left;
  font-size: 13px;
  color: var(--ink-secondary);
}

.mobile-mentor-strip.is-alert {
  background: var(--danger-soft);
  border-color: color-mix(in srgb, var(--danger) 28%, transparent);
}

.strip-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--ok);
  flex-shrink: 0;
}

.strip-dot.is-alert {
  background: var(--danger);
}

.strip-text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* Tasks Section (Things 3 Style) */
.tasks-block {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.section-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 12px;
}

.section-head h2 {
  margin: 0;
  font-size: 16.5px;
  font-weight: 600;
  color: var(--ink);
}

.section-card {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.center-card {
  text-align: center;
  align-items: center;
  padding: 32px 20px;
}

.task-list {
  display: flex;
  flex-direction: column;
}

.task-row {
  display: flex;
  align-items: flex-start;
  gap: 14px;
  padding: 14px 16px;
  border-bottom: 1px solid var(--border);
  border-radius: 10px;
  transition: background-color 150ms ease;
}

.task-row:last-child {
  border-bottom-color: transparent;
}

.task-row.is-focus {
  background: var(--accent-soft);
  border: 1px solid var(--accent-border);
  margin-bottom: 4px;
}

.task-row.is-done .task-title {
  color: var(--ink-muted);
}

.chk-btn {
  width: 20px;
  height: 20px;
  border-radius: 50%;
  margin-top: 2px;
  padding: 0;
  flex-shrink: 0;
  border: 1.8px solid var(--ink-faint);
  background: transparent;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: border-color 150ms ease, background-color 150ms ease;
}

.chk-btn.is-sq {
  border-radius: 5px;
}

.chk-btn.is-focus-ring {
  border-color: var(--accent);
}

.chk-btn.is-checked {
  background: var(--ok);
  border-color: var(--ok);
  color: #ffffff;
}

.chk-btn svg {
  width: 12px;
  height: 12px;
}

.task-main {
  flex: 1;
  min-width: 0;
}

.task-title {
  font-size: 15px;
  font-weight: 500;
  color: var(--ink);
  line-height: 1.38;
}

.task-meta {
  font-size: 13px;
  color: var(--ink-muted);
  margin-top: 3px;
}

.task-row-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.pill-tag,
.slot-badge {
  display: inline-block;
  margin-left: 6px;
  padding: 1px 8px;
  border-radius: var(--radius-pill);
  font-size: 11.5px;
  font-weight: 600;
  color: var(--ink-muted);
  background: var(--surface-subtle);
  border: 1px solid var(--border);
  vertical-align: middle;
}

.slot-badge {
  margin-left: 0;
}

.confirm-banner {
  padding: 13px 16px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  text-align: left;
  font-size: 13.5px;
}

.confirm-left {
  display: inline-flex;
  align-items: center;
  gap: 9px;
}

.warn-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--warn);
}

.chevron {
  font-size: 18px;
  color: var(--ink-faint);
  line-height: 1;
}

.action-row {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.triage-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.triage-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 0;
  border-bottom: 1px solid var(--border);
}

.triage-row:last-child {
  border-bottom: 0;
}

.triage-name {
  font-size: 14px;
  font-weight: 500;
}

.triage-actions {
  display: inline-flex;
  gap: 6px;
  flex-shrink: 0;
}

/* Right Inspector Pane */
.inspector-pane {
  background: var(--inspector-bg);
  border-left: 1px solid var(--border);
  padding: 32px 24px 48px;
  display: flex;
  flex-direction: column;
  gap: 28px;
  min-width: 0;
}

.ins-section {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.ins-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.ins-head h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--ink);
}

.ins-head-right {
  display: inline-flex;
  align-items: center;
  gap: 10px;
}

.text-action {
  border: 0;
  background: transparent;
  padding: 0;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-muted);
}

.text-action:hover {
  color: var(--ink);
}

.status-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  background: var(--ok);
}

.status-dot.is-alert {
  background: var(--danger);
}

.mentor-card {
  background: var(--surface-elevated);
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  padding: 15px 16px;
  font-size: 13.5px;
  line-height: 1.6;
  color: var(--ink-secondary);
}

.feed-list {
  display: flex;
  flex-direction: column;
}

.feed-row {
  display: grid;
  grid-template-columns: 14px minmax(0, 1fr) auto;
  gap: 11px;
  align-items: start;
  padding: 13px 10px;
  margin: 0 -10px;
  border-radius: 10px;
  border-bottom: 1px solid var(--border);
}

.feed-row:last-child {
  border-bottom-color: transparent;
}

.feed-row.is-breach {
  background: var(--danger-soft);
  border-bottom-color: transparent;
}

.feed-dot {
  width: 8px;
  height: 8px;
  border-radius: 50%;
  margin-top: 6px;
}

.feed-body {
  min-width: 0;
}

.feed-time {
  font-size: 13.5px;
  font-weight: 600;
  color: var(--ink);
}

.feed-row.is-breach .feed-time,
.feed-row.is-breach .feed-dur {
  color: var(--danger-text);
}

.feed-desc {
  font-size: 12.5px;
  color: var(--ink-muted);
  margin-top: 2px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.feed-right {
  text-align: right;
  display: flex;
  flex-direction: column;
  align-items: flex-end;
  gap: 4px;
}

.feed-dur {
  font-size: 14px;
  font-weight: 600;
  color: var(--ink);
}

.confirm-chip {
  border: 0;
  padding: 2px 9px;
  border-radius: 6px;
  font-size: 11.5px;
  font-weight: 600;
  background: var(--warn-soft);
  color: var(--warn-text);
}

/* Pad Breakpoint (768px – 1099px): Stack Horological Card cleanly inside 2-pane split */
@media (max-width: 1180px) and (min-width: 768px) {
  .today-workspace {
    grid-template-columns: minmax(0, 1fr) 316px;
  }

  .horo-card {
    grid-template-columns: 1fr;
    gap: 16px;
  }

  .horo-rings {
    padding-right: 0;
    padding-bottom: 14px;
    border-right: 0;
    border-bottom: 1px solid var(--border);
  }

  .dial-metrics {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 8px 20px;
  }
}

/* Phone Breakpoint (< 768px): Single Column Thumb-first Layout */
@media (max-width: 767px) {
  .today-workspace {
    grid-template-columns: 1fr;
    padding-bottom: 84px;
  }

  .primary-pane {
    padding: 16px 16px 24px;
    gap: 14px;
  }

  .mobile-status-chip {
    display: inline-flex;
  }

  .moment-switch {
    display: none;
  }

  .horo-card {
    grid-template-columns: 1fr;
    padding: 16px;
    gap: 14px;
  }

  .horo-rings {
    padding-right: 0;
    padding-bottom: 12px;
    border-right: 0;
    border-bottom: 1px solid var(--border);
  }

  .dial-svg {
    width: 74px;
    height: 74px;
  }

  .dial-metrics {
    display: grid;
    grid-template-columns: repeat(2, 1fr);
    gap: 8px 14px;
  }

  .mobile-mentor-strip {
    display: flex;
  }

  .inspector-pane {
    border-left: 0;
    border-top: 1px solid var(--border);
    padding: 20px 16px 32px;
    gap: 20px;
  }
}

.muse-brief-card {
  padding: 13px 16px;
  background: var(--accent-soft);
  border-color: rgba(59, 130, 246, 0.32);
}

.muse-brief-label {
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.04em;
  color: var(--accent-text);
  margin-bottom: 4px;
}

.muse-brief-text {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.55;
  color: var(--text);
}

.proposal-inline-card {
  padding: 16px 18px;
  background: var(--accent-soft);
  border-color: rgba(59, 130, 246, 0.42);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.proposal-inline-summary {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.55;
  color: var(--text);
}

.proposal-inline-ops {
  margin: 0;
  padding-left: 18px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12.5px;
  color: var(--text-soft);
}
</style>
