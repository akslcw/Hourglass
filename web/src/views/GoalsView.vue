<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { api, errorMessage } from '../api'
import type { AnchorView, MuseNoteLite, PlanProposal } from '../api/types'
import SafeMarkdown from '../components/SafeMarkdown.vue'
import { useAppState } from '../composables/useAppState'
import { todayKey } from '../lib/date'
import PlanView from './PlanView.vue'

const { showToast } = useAppState()

const anchors = ref<AnchorView[]>([])
const blueprintProposals = ref<PlanProposal[]>([])
const blueprintMuseReply = ref<MuseNoteLite | null>(null)
const planRefreshKey = ref(0)

// Collapsible "定/改目标（交给 Muse）"
const composerOpen = ref(false)
const goalPrompt = ref('')
const goalBusy = ref(false)
const clearBusy = ref(false)
const proposalBusyId = ref<string | null>(null)

// 60s zero-traffic auto-poll for Muse blueprint response
const waitingMuse = ref(false)
let pollTimer: ReturnType<typeof setInterval> | null = null

// Add anchor inline form
const showAddAnchor = ref(false)
const newKind = ref<'event' | 'rhythm'>('event')
const newTitle = ref('')
const newTime = ref('09:00')
const newWeekday = ref(0)
const newDate = ref('')

// Record exam score inline form
const scoringAnchorId = ref<string | null>(null)
const scoreVal = ref('')
const scoreDetail = ref('')

const eventAnchors = computed(() => anchors.value.filter((a) => a.kind === 'event'))
const rhythmAnchors = computed(() => anchors.value.filter((a) => a.kind === 'rhythm'))

function stopPoll() {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
  waitingMuse.value = false
}

async function loadOrbitConfig(forceSync = false) {
  try {
    const orb = await api.orbit(todayKey(), forceSync)
    anchors.value = orb.anchors ?? []
    blueprintProposals.value =
      orb.blueprintProposals ?? (orb.pendingProposals ?? []).filter((p) => p.scope === 'blueprint')
    blueprintMuseReply.value = orb.blueprintMuseReply ?? null
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

function startMusePoll() {
  stopPoll()
  waitingMuse.value = true
  const basePropIds = new Set(blueprintProposals.value.map((p) => p.id))
  const baseReplyAt = blueprintMuseReply.value?.updatedAt ?? 0
  let ticks = 0
  const scheduleNext = () => {
    const delayMs = ticks < 12 ? 5000 : 10000
    pollTimer = setTimeout(async () => {
      ticks++
      await loadOrbitConfig(true)
      const gotProp = blueprintProposals.value.some((p) => !basePropIds.has(p.id))
      const gotReply = (blueprintMuseReply.value?.updatedAt ?? 0) > baseReplyAt
      if (gotProp || gotReply || ticks >= 24) {
        stopPoll()
      } else if (waitingMuse.value) {
        scheduleNext()
      }
    }, delayMs) as unknown as ReturnType<typeof setInterval>
  }
  scheduleNext()
}

onMounted(() => void loadOrbitConfig())
onUnmounted(() => stopPoll())

function blueprintOf(p: PlanProposal) {
  return p.ops.find((op) => op.blueprint)?.blueprint ?? null
}

async function submitOneSentenceGoal(immediate: boolean) {
  const txt = goalPrompt.value.trim()
  if (!txt || goalBusy.value) return
  goalBusy.value = true
  try {
    const res = await api.generateGoalBlueprint({
      text: txt,
      immediate,
      date: todayKey(),
    })
    goalPrompt.value = ''
    composerOpen.value = false
    await loadOrbitConfig()
    if (res.proposal) {
      showToast('新蓝图草案已就地生成，请在下方确认应用', 'ok')
    } else {
      showToast(res.message || '已交给 Muse 规划，正在等待响应…', 'ok')
      startMusePoll()
    }
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    goalBusy.value = false
  }
}

async function applyBlueprint(p: PlanProposal) {
  if (proposalBusyId.value) return
  proposalBusyId.value = p.id
  try {
    await api.applyProposal(p.id)
    showToast('新阶段蓝图已生效', 'ok')
    await loadOrbitConfig()
    planRefreshKey.value++
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    proposalBusyId.value = null
  }
}

async function rejectBlueprint(p: PlanProposal) {
  if (proposalBusyId.value) return
  proposalBusyId.value = p.id
  try {
    await api.rejectProposal(p.id)
    showToast('已忽略该蓝图草案', 'info')
    await loadOrbitConfig()
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    proposalBusyId.value = null
  }
}

async function dismissBlueprintReply() {
  try {
    await api.dismissMuseReply('blueprint')
    blueprintMuseReply.value = null
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

async function handleClearAllGoals() {
  if (clearBusy.value) return
  const ok = window.confirm('清空当前目标、任务、推进格、草案与事件锚点？\n（作息节点与历史时间记录会保留）')
  if (!ok) return
  clearBusy.value = true
  try {
    await api.clearGoals({ includeEventAnchors: true, includeTodos: false })
    showToast('已清空当前目标、推进格与事件锚点', 'ok')
    await loadOrbitConfig()
    planRefreshKey.value++
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    clearBusy.value = false
  }
}

async function addAnchor() {
  if (!newTitle.value.trim()) return
  try {
    await api.upsertAnchor({
      kind: newKind.value,
      title: newTitle.value.trim(),
      timeOfDay: newTime.value,
      date: newKind.value === 'event' ? newDate.value.trim() : '',
      weekday: newKind.value === 'event' && !newDate.value.trim() ? Number(newWeekday.value) : -1,
      pinned: true,
    })
    newTitle.value = ''
    newDate.value = ''
    showAddAnchor.value = false
    showToast('已添加锚点', 'ok')
    await loadOrbitConfig()
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

async function removeAnchor(id: string) {
  try {
    await api.deleteAnchor(id)
    showToast('已删除锚点', 'info')
    await loadOrbitConfig()
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

async function submitScore(anchorId: string) {
  if (!scoreVal.value.trim()) return
  try {
    await api.addAnchorScore(anchorId, {
      score: scoreVal.value.trim(),
      detail: scoreDetail.value.trim(),
    })
    scoreVal.value = ''
    scoreDetail.value = ''
    scoringAnchorId.value = null
    showToast('模考成绩已记档', 'ok')
    await loadOrbitConfig()
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

const WEEKDAY_LABELS = ['每周日', '每周一', '每周二', '每周三', '每周四', '每周五', '每周六']
</script>

<template>
  <div class="goals-page">
    <!-- Compact Page Header + Collapsible Muse Goal Entry -->
    <header class="goals-header">
      <div>
        <h1>蓝图</h1>
        <p class="muted" style="margin: 4px 0 0; font-size: 13.5px">聚焦当前阶段模块推进与硬锚点；红线与策略已统一收归「设置」</p>
      </div>
      <div class="header-actions">
        <button type="button" class="btn btn-primary btn-sm" @click="composerOpen = !composerOpen">
          {{ composerOpen ? '收起输入框' : '定 / 改目标（交给 Muse）' }}
        </button>
      </div>
    </header>

    <!-- Collapsible One-Sentence Goal Composer -->
    <section v-if="composerOpen" class="app-card cfg-card">
      <div class="cfg-head">
        <strong>告诉 Muse 你的阶段目标或调整想法</strong>
        <button type="button" class="text-btn is-danger" :disabled="clearBusy" @click="handleClearAllGoals">
          {{ clearBusy ? '清空中…' : '清空旧目标' }}
        </button>
      </div>
      <textarea
        v-model="goalPrompt"
        class="textarea"
        rows="2"
        placeholder="例如：3个月备考省考，同时推进后端项目，每周日模考…"
        :disabled="goalBusy"
      ></textarea>
      <div class="action-end">
        <button
          type="button"
          class="btn btn-soft btn-sm"
          :disabled="goalBusy || !goalPrompt.trim()"
          @click="submitOneSentenceGoal(true)"
        >
          {{ goalBusy ? '生成中…' : '立即生成蓝图草案' }}
        </button>
        <button
          type="button"
          class="btn btn-primary btn-sm"
          :disabled="goalBusy || !goalPrompt.trim()"
          @click="submitOneSentenceGoal(false)"
        >
          交给 Muse 规划
        </button>
      </div>
    </section>

    <!-- 60s Zero-Traffic Auto-Poll Banner -->
    <div v-if="waitingMuse" class="muse-wait-banner">
      <span class="wait-dot"></span>
      <span>已交给 Muse，正在等待响应（约 30 秒，每 5 秒自动刷新）…</span>
      <button type="button" class="text-btn" @click="stopPoll">停止等待</button>
    </div>

    <!-- In-Place Blueprint Muse Reply / Follow-up Card -->
    <section v-if="blueprintMuseReply?.content" class="app-card muse-reply-card">
      <div class="cfg-head">
        <strong style="color: var(--accent-text)">{{ blueprintMuseReply.author || 'Muse' }} 蓝图追问 / 回信</strong>
        <div style="display: flex; gap: 10px">
          <button type="button" class="text-btn" @click="composerOpen = true">就地回复</button>
          <button type="button" class="text-btn" @click="dismissBlueprintReply">知道了</button>
        </div>
      </div>
      <div style="font-size: 13.5px; line-height: 1.6">
        <SafeMarkdown :content="blueprintMuseReply.content" />
      </div>
    </section>

    <!-- In-Place Blueprint Proposals (Preview + Apply / Reject right here, never jump to Today) -->
    <section v-for="p in blueprintProposals" :key="p.id" class="app-card proposal-card">
      <div class="cfg-head">
        <div>
          <strong>待确认新阶段蓝图</strong>
          <span class="muted" style="margin-left: 8px; font-size: 12px">来自 {{ p.author || 'Muse' }}</span>
        </div>
      </div>
      <p v-if="p.summary" class="muted" style="margin: 0; font-size: 13px">{{ p.summary }}</p>

      <div v-if="blueprintOf(p)" class="bp-preview">
        <div class="bp-title">{{ blueprintOf(p)!.title }}</div>
        <div v-if="blueprintOf(p)!.guardrail" class="bp-guard muted">{{ blueprintOf(p)!.guardrail }}</div>
        <div v-if="blueprintOf(p)!.tasks?.length" class="bp-tasks">
          <div v-for="(t, idx) in blueprintOf(p)!.tasks" :key="idx" class="bp-task-row">
            <span class="bp-code tabular">{{ t.code || `T${idx + 1}` }}</span>
            <span class="bp-name">{{ t.title }}</span>
            <span v-if="t.groupName" class="bp-group">{{ t.groupName }}</span>
            <span v-if="t.targetDailyMin" class="bp-min tabular">{{ t.targetDailyMin }}m/天</span>
          </div>
        </div>
      </div>

      <div class="action-end">
        <button
          type="button"
          class="btn btn-soft btn-sm"
          :disabled="proposalBusyId === p.id"
          @click="rejectBlueprint(p)"
        >
          暂不
        </button>
        <button
          type="button"
          class="btn btn-primary btn-sm"
          :disabled="proposalBusyId === p.id"
          @click="applyBlueprint(p)"
        >
          {{ proposalBusyId === p.id ? '应用中…' : '确认应用新蓝图' }}
        </button>
      </div>
    </section>

    <!-- First-Viewport Core: Current Stage Blueprint & Task Progress -->
    <PlanView :key="planRefreshKey" />

    <!-- Hard Event Anchors (Exam Countdown & Score Recording) + Rhythm Anchors -->
    <section class="app-card cfg-card">
      <div class="cfg-head">
        <strong>硬锚点与模考记档（{{ anchors.length }}）</strong>
        <button type="button" class="btn btn-soft btn-sm" @click="showAddAnchor = !showAddAnchor">
          {{ showAddAnchor ? '取消' : '+ 新增锚点' }}
        </button>
      </div>

      <form v-if="showAddAnchor" class="add-form" @submit.prevent="addAnchor">
        <select v-model="newKind" class="select">
          <option value="event">硬事件（如周日模考/验收）</option>
          <option value="rhythm">作息节点（如起床/对账）</option>
        </select>
        <input v-model="newTitle" class="input" placeholder="锚点名称，如：周日粉笔模考" />
        <input v-model="newTime" type="time" class="input tabular" />
        <select v-if="newKind === 'event'" v-model.number="newWeekday" class="select">
          <option v-for="(lbl, idx) in WEEKDAY_LABELS" :key="idx" :value="idx">{{ lbl }}</option>
        </select>
        <input v-if="newKind === 'event'" v-model="newDate" type="date" class="input tabular" />
        <button type="submit" class="btn btn-primary btn-sm" :disabled="!newTitle.trim()">添加</button>
      </form>

      <div class="anchor-list">
        <div v-for="a in [...eventAnchors, ...rhythmAnchors]" :key="a.id" class="anchor-item">
          <div class="anchor-main">
            <div class="anchor-title">
              <strong>{{ a.title }}</strong>
              <span class="anchor-pill">{{ a.kind === 'event' ? '硬锚点' : '作息' }}</span>
              <span v-if="a.daysUntil !== undefined && a.kind === 'event'" class="anchor-count tabular">
                {{ a.daysUntil === 0 ? '今天' : `${a.daysUntil} 天后` }}
              </span>
            </div>
            <div class="muted tabular" style="font-size: 12.5px">
              {{ a.timeOfDay }}
              <template v-if="a.date"> · {{ a.date }}</template>
              <template v-else-if="a.weekday >= 0"> · {{ WEEKDAY_LABELS[a.weekday] }}</template>
            </div>
            <div v-if="a.scores?.length" class="score-row">
              <span v-for="sc in a.scores.slice(0, 4)" :key="sc.createdAt" class="score-chip tabular">
                {{ sc.date }}: {{ sc.score }}
              </span>
            </div>
          </div>

          <div class="anchor-actions">
            <button
              v-if="a.kind === 'event'"
              type="button"
              class="btn btn-soft btn-sm"
              @click="scoringAnchorId = scoringAnchorId === a.id ? null : a.id"
            >
              记成绩
            </button>
            <button type="button" class="text-btn is-danger" @click="removeAnchor(a.id)">删除</button>
          </div>

          <form v-if="scoringAnchorId === a.id" class="score-form" @submit.prevent="submitScore(a.id)">
            <input v-model="scoreVal" class="input" placeholder="分数（如 72.5）" />
            <input v-model="scoreDetail" class="input" placeholder="备注（可选）" />
            <button type="submit" class="btn btn-primary btn-sm" :disabled="!scoreVal.trim()">保存成绩</button>
          </form>
        </div>
      </div>
    </section>
  </div>
</template>

<style scoped>
.goals-page {
  display: flex;
  flex-direction: column;
  gap: 18px;
}

.goals-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 16px;
  flex-wrap: wrap;
}

.goals-header h1 {
  margin: 0;
  font-size: 26px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.cfg-card,
.proposal-card {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.proposal-card {
  border-color: var(--accent-border);
}

.cfg-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.action-end {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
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
  padding: 16px 18px;
  border-color: var(--accent-border);
  background: var(--accent-soft);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.bp-preview {
  background: var(--surface-subtle);
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.bp-title {
  font-size: 15px;
  font-weight: 700;
}

.bp-guard {
  font-size: 12.5px;
}

.bp-tasks {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 4px;
}

.bp-task-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  padding: 6px 8px;
  border-radius: 8px;
  background: var(--surface);
  border: 1px solid var(--border);
}

.bp-code {
  font-weight: 700;
  font-size: 11.5px;
  color: var(--accent-text);
  min-width: 24px;
}

.bp-name {
  flex: 1;
  font-weight: 500;
}

.bp-group {
  font-size: 11.5px;
  color: var(--ink-muted);
  padding: 1px 7px;
  border-radius: 999px;
  background: var(--surface-subtle);
}

.bp-min {
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.add-form {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 8px;
}

.anchor-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.anchor-item {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 14px;
  border-radius: var(--radius-md);
  background: var(--surface-subtle);
  border: 1px solid var(--border);
}

.anchor-main {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.anchor-title {
  display: flex;
  align-items: center;
  gap: 8px;
}

.anchor-pill {
  font-size: 11px;
  font-weight: 600;
  padding: 1px 7px;
  border-radius: 999px;
  background: var(--surface);
  color: var(--ink-muted);
  border: 1px solid var(--border);
}

.anchor-count {
  font-size: 12px;
  font-weight: 700;
  color: var(--accent-text);
}

.score-row {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
  margin-top: 4px;
}

.score-chip {
  font-size: 11.5px;
  padding: 2px 8px;
  border-radius: 6px;
  background: var(--surface);
  border: 1px solid var(--border);
}

.anchor-actions {
  display: inline-flex;
  align-items: center;
  gap: 10px;
}

.score-form {
  width: 100%;
  display: grid;
  grid-template-columns: 1fr 1fr auto;
  gap: 8px;
  margin-top: 6px;
}

.text-btn {
  border: 0;
  background: transparent;
  padding: 0;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-muted);
}

.text-btn:hover {
  color: var(--ink);
}

.text-btn.is-danger {
  color: var(--danger-text);
}
</style>
