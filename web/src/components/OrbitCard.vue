<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, errorMessage } from '../api'
import type { DailyBlockView, OrbitSnapshot, PlanProposal } from '../api/types'
import { useAppState } from '../composables/useAppState'

const props = defineProps<{
  date: string
}>()

const emit = defineEmits<{
  updated: []
}>()

const { showToast } = useAppState()

const orbit = ref<OrbitSnapshot | null>(null)
const loading = ref(false)
const noteText = ref('')
const noteBusy = ref(false)
const proposalBusyId = ref<string | null>(null)
const expandedProposalId = ref<string | null>(null)
const showWeek = ref(false)
const showAddBlock = ref(false)
const newBlockTitle = ref('')
const newBlockSlot = ref<'morning' | 'afternoon' | 'evening' | 'flex' | 'habit'>('morning')
const newBlockMin = ref(45)

const SLOT_LABELS: Record<string, string> = {
  morning: '上午 · 黄金攻坚',
  afternoon: '下午 · 稳住节奏',
  evening: '晚间 · 收尾复盘',
  flex: '弹性换脑',
  habit: '每日小格',
}

const WEEKDAY_CN = ['日', '一', '二', '三', '四', '五', '六']

async function load(silent = false) {
  if (!silent) loading.value = true
  try {
    orbit.value = await api.orbit(props.date)
  } catch {
    // Non-fatal: older backend or offline
  } finally {
    loading.value = false
  }
}

watch(() => props.date, () => load(false), { immediate: true })

const groupedBlocks = computed(() => {
  const list = orbit.value?.dailyBlocks ?? []
  const order = ['morning', 'afternoon', 'evening', 'flex', 'habit']
  return order
    .map((slot) => ({
      slot,
      label: SLOT_LABELS[slot] ?? slot,
      items: list.filter((b) => b.slot === slot),
    }))
    .filter((g) => g.items.length > 0)
})

const progressSummary = computed(() => {
  const list = (orbit.value?.dailyBlocks ?? []).filter((b) => b.status !== 'reported_off')
  const done = list.filter((b) => b.status === 'done').length
  return { done, total: list.length }
})

const isReportedDay = computed(() =>
  (orbit.value?.dailyBlocks ?? []).some((b) => b.status === 'reported_off'),
)

async function toggleBlock(b: DailyBlockView) {
  if (b.status === 'reported_off') return
  const next = b.status === 'done' ? 'todo' : 'done'
  b.status = next
  try {
    await api.patchDailyBlock(b.id, { status: next })
    await load(true)
    emit('updated')
  } catch (e) {
    showToast(errorMessage(e), 'error')
    await load(true)
  }
}

async function addQuickBlock() {
  const t = newBlockTitle.value.trim()
  if (!t) return
  try {
    await api.upsertDailyBlock({
      date: props.date,
      slot: newBlockSlot.value,
      title: t,
      targetMin: Number(newBlockMin.value) || 30,
      status: 'todo',
    })
    newBlockTitle.value = ''
    showAddBlock.value = false
    await load(true)
    emit('updated')
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

async function submitChangeNote(autoPropose: boolean) {
  const text = noteText.value.trim()
  if (!text || noteBusy.value) return
  noteBusy.value = true
  try {
    const res = await api.createChangeNote({
      content: text,
      autoPropose,
      date: props.date,
    })
    noteText.value = ''
    if (res.proposal) {
      showToast('已生成重排草案，请确认是否应用', 'ok')
    } else {
      showToast('已记入变动板，等待 Muse 或 AI 处理', 'ok')
    }
    await load(true)
    emit('updated')
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    noteBusy.value = false
  }
}

async function handleApply(p: PlanProposal) {
  if (proposalBusyId.value) return
  proposalBusyId.value = p.id
  try {
    await api.applyProposal(p.id)
    showToast('草案已应用到今日轨道', 'ok')
    await load(true)
    emit('updated')
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    proposalBusyId.value = null
  }
}

async function handleReject(p: PlanProposal) {
  if (proposalBusyId.value) return
  proposalBusyId.value = p.id
  try {
    await api.rejectProposal(p.id)
    showToast('已忽略该草案', 'info')
    await load(true)
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    proposalBusyId.value = null
  }
}

function opHumanText(op: PlanProposal['ops'][number]): string {
  switch (op.op) {
    case 'mark_day_reported':
      return `报备 ${op.date}：${op.title || '变动休整'}`
    case 'upsert_block':
      return `${op.date} [${SLOT_LABELS[op.slot ?? '']?.split(' ')[0] ?? op.slot}] ${op.title}${op.targetMin ? ` (${op.targetMin}m)` : ''}`
    case 'move_block':
      return `顺延至 ${op.date} (${op.note || op.slot || '调整'})`
    case 'upsert_anchor':
      return `锚点：${op.title} ${op.timeOfDay || ''}`
    case 'delete_block':
      return `移除旧推进格`
    default:
      return op.title || op.op
  }
}

defineExpose({ reload: () => load(true) })
</script>

<template>
  <section v-if="orbit" class="orbit-wrap" aria-label="今日轨道与变动板">
    <!-- 1. Top Anchor Strip (immovable skeleton) -->
    <div v-if="orbit.anchors.length" class="anchor-strip">
      <div v-for="a in orbit.anchors" :key="a.id" class="anchor-chip" :class="{ 'is-event': a.kind === 'event' }">
        <span class="anchor-dot" aria-hidden="true">{{ a.kind === 'event' ? '🎯' : a.title.includes('起') ? '☀️' : '🌙' }}</span>
        <span class="anchor-title">{{ a.title }}</span>
        <span v-if="a.timeOfDay" class="anchor-time tabular">{{ a.timeOfDay }}</span>
        <span v-if="a.kind === 'event' && a.daysUntil !== undefined" class="anchor-badge tabular">
          {{ a.daysUntil === 0 ? '就在今天' : `剩 ${a.daysUntil} 天` }}
        </span>
        <span v-else-if="a.actualClock" class="anchor-actual tabular">今 {{ a.actualClock }}</span>
      </div>
    </div>

    <!-- 2. Pending AI / Muse Proposals (approval-gated) -->
    <div v-for="prop in orbit.pendingProposals" :key="prop.id" class="app-card proposal-card">
      <div class="proposal-head">
        <span class="proposal-author">✨ {{ prop.author === 'builtin' ? '沙漏助手' : prop.author }} 重排草案</span>
        <button
          type="button"
          class="btn-link"
          @click="expandedProposalId = expandedProposalId === prop.id ? null : prop.id"
        >
          {{ expandedProposalId === prop.id ? '收起明细' : `查看 ${prop.ops.length} 项改动` }}
        </button>
      </div>
      <p class="proposal-summary">{{ prop.summary }}</p>
      <ul v-if="expandedProposalId === prop.id" class="proposal-ops">
        <li v-for="(op, idx) in prop.ops" :key="idx">{{ opHumanText(op) }}</li>
      </ul>
      <div class="proposal-actions">
        <button
          type="button"
          class="btn btn-primary btn-sm"
          :disabled="proposalBusyId === prop.id"
          @click="handleApply(prop)"
        >
          ✓ 确认应用
        </button>
        <button
          type="button"
          class="btn btn-soft btn-sm"
          :disabled="proposalBusyId === prop.id"
          @click="handleReject(prop)"
        >
          暂不
        </button>
      </div>
    </div>

    <!-- 3. Elastic Daily Blocks + One-Line Change Board -->
    <div class="app-card orbit-card">
      <div class="orbit-head">
        <div class="orbit-head-left">
          <strong class="orbit-title">今日推进格</strong>
          <span v-if="isReportedDay" class="status-tag is-reported">已报备变动日</span>
          <span v-else-if="progressSummary.total > 0" class="status-tag tabular">
            已挪 {{ progressSummary.done }} / {{ progressSummary.total }} 格
          </span>
        </div>
        <div class="orbit-head-actions">
          <button type="button" class="btn-link" @click="showWeek = !showWeek">
            {{ showWeek ? '收起本周' : '本周节奏' }}
          </button>
          <button type="button" class="btn-link" @click="showAddBlock = !showAddBlock">
            {{ showAddBlock ? '取消' : '+ 补一格' }}
          </button>
        </div>
      </div>

      <!-- Optional collapsible Mon..Sun week rhythm dots -->
      <div v-if="showWeek && orbit.weekRhythm.length" class="week-strip">
        <div
          v-for="wd in orbit.weekRhythm"
          :key="wd.date"
          class="week-cell"
          :class="{ 'is-today': wd.date === date }"
        >
          <span class="week-lbl">{{ WEEKDAY_CN[wd.weekday] }}</span>
          <span
            class="week-dot"
            :class="{
              'is-anchor': wd.hasAnchor,
              'is-reported': wd.reportedOff,
              'is-done': !wd.reportedOff && wd.totalCount > 0 && wd.doneCount === wd.totalCount,
              'is-partial': !wd.reportedOff && wd.doneCount > 0 && wd.doneCount < wd.totalCount,
            }"
            :title="wd.anchorTitle || `${wd.doneCount}/${wd.totalCount}`"
          >
            {{ wd.hasAnchor ? '🎯' : wd.reportedOff ? '休' : '' }}
          </span>
        </div>
      </div>

      <!-- Optional inline quick block adder -->
      <form v-if="showAddBlock" class="add-block-row" @submit.prevent="addQuickBlock">
        <input v-model="newBlockTitle" class="input add-block-input" placeholder="如：资料分析 4 篇限时 32 分钟" />
        <select v-model="newBlockSlot" class="select add-block-slot" aria-label="时段">
          <option value="morning">上午</option>
          <option value="afternoon">下午</option>
          <option value="evening">晚间</option>
          <option value="flex">换脑</option>
          <option value="habit">小格</option>
        </select>
        <input v-model.number="newBlockMin" type="number" min="5" max="240" class="input add-block-min tabular" aria-label="目标分钟" />
        <button type="submit" class="btn btn-primary btn-sm" :disabled="!newBlockTitle.trim()">加格</button>
      </form>

      <!-- Elastic slot groups -->
      <div v-if="groupedBlocks.length" class="slots-stack">
        <div v-for="grp in groupedBlocks" :key="grp.slot" class="slot-group">
          <div class="slot-label">{{ grp.label }}</div>
          <div
            v-for="b in grp.items"
            :key="b.id"
            class="block-row"
            :class="{ 'is-done': b.status === 'done', 'is-reported': b.status === 'reported_off' }"
            @click="toggleBlock(b)"
          >
            <span class="block-check" aria-hidden="true">
              {{ b.status === 'done' ? '✓' : b.status === 'reported_off' ? '休' : '' }}
            </span>
            <div class="block-main">
              <div class="block-top">
                <span class="block-title">{{ b.title }}</span>
                <span v-if="b.targetMin > 0" class="block-min tabular">
                  <template v-if="b.actualMin > 0">{{ b.actualMin }} / </template>{{ b.targetMin }}m
                </span>
              </div>
              <div v-if="b.targetMin > 0 && b.actualMin > 0" class="block-bar">
                <div
                  class="block-bar-fill"
                  :style="{ width: Math.min(100, Math.round((b.actualMin / b.targetMin) * 100)) + '%' }"
                ></div>
              </div>
              <p v-if="b.note" class="block-note muted">{{ b.note }}</p>
            </div>
          </div>
        </div>
      </div>

      <p v-else class="orbit-empty muted">
        今天还没有排推进格——在下方写一句人话，让内置 AI 或 Muse 帮你理出来。
      </p>

      <!-- 4. One-Line Natural-Language Change Board -->
      <form class="change-board" @submit.prevent="submitChangeNote(true)">
        <input
          v-model="noteText"
          type="text"
          class="change-input"
          placeholder="一句话变动板：如“31号跨年，1号缓不过来”或“今天帮我排3格”…"
          :disabled="noteBusy"
        />
        <div class="change-actions">
          <button
            type="button"
            class="btn btn-soft btn-sm"
            :disabled="noteBusy || !noteText.trim()"
            @click="submitChangeNote(false)"
          >
            留给 Muse
          </button>
          <button
            type="submit"
            class="btn btn-primary btn-sm"
            :disabled="noteBusy || !noteText.trim()"
          >
            {{ noteBusy ? '梳理中…' : '✨ AI 出草案' }}
          </button>
        </div>
      </form>
    </div>
  </section>
</template>

<style scoped>
.orbit-wrap {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.anchor-strip {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.anchor-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 11px;
  border-radius: var(--radius-pill);
  background: var(--surface);
  border: 1px solid var(--border);
  font-size: 12px;
  color: var(--ink-secondary);
}

.anchor-chip.is-event {
  border-color: color-mix(in srgb, var(--accent) 40%, var(--border));
  background: var(--accent-soft);
  color: var(--ink);
}

.anchor-title {
  font-weight: 600;
}

.anchor-time,
.anchor-actual {
  color: var(--ink-muted);
  font-size: 11.5px;
}

.anchor-badge {
  font-weight: 700;
  color: var(--accent-text);
  font-size: 11.5px;
}

.proposal-card {
  padding: 14px 16px;
  border-color: color-mix(in srgb, var(--accent) 45%, var(--border));
  background: color-mix(in srgb, var(--accent-soft) 55%, var(--surface));
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.proposal-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.proposal-author {
  font-size: 12.5px;
  font-weight: 700;
  color: var(--accent-text);
}

.proposal-summary {
  margin: 0;
  font-size: 13.5px;
  line-height: 1.5;
}

.proposal-ops {
  margin: 0;
  padding-left: 18px;
  font-size: 12.5px;
  color: var(--ink-secondary);
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.proposal-actions {
  display: flex;
  gap: 8px;
  margin-top: 2px;
}

.orbit-card {
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.orbit-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.orbit-head-left {
  display: flex;
  align-items: center;
  gap: 8px;
}

.orbit-title {
  font-size: 14px;
  font-weight: 700;
}

.status-tag {
  font-size: 11.5px;
  font-weight: 600;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  color: var(--ink-secondary);
}

.status-tag.is-reported {
  background: var(--warn-soft);
  color: var(--warn-text);
}

.orbit-head-actions {
  display: flex;
  align-items: center;
  gap: 10px;
}

.btn-link {
  border: 0;
  background: transparent;
  padding: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-muted);
}

.btn-link:hover {
  color: var(--ink);
}

.week-strip {
  display: grid;
  grid-template-columns: repeat(7, 1fr);
  gap: 6px;
  padding: 8px 10px;
  border-radius: var(--radius-md);
  background: var(--surface-subtle);
}

.week-cell {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 4px;
}

.week-cell.is-today .week-lbl {
  color: var(--accent-text);
  font-weight: 700;
}

.week-lbl {
  font-size: 11px;
  color: var(--ink-muted);
}

.week-dot {
  width: 22px;
  height: 22px;
  border-radius: 50%;
  border: 1.5px solid var(--border-strong);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 10px;
}

.week-dot.is-done {
  background: var(--ok);
  border-color: var(--ok);
}

.week-dot.is-partial {
  background: var(--ok-soft);
  border-color: var(--ok);
}

.week-dot.is-reported {
  background: var(--warn-soft);
  border-color: var(--warn);
  color: var(--warn-text);
  font-weight: 700;
}

.week-dot.is-anchor {
  border-color: var(--accent);
  background: var(--accent-soft);
}

.add-block-row {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  align-items: center;
}

.add-block-input {
  flex: 1 1 160px;
  min-height: 34px;
  padding: 4px 10px;
  font-size: 13px;
}

.add-block-slot {
  width: 78px;
  min-height: 34px;
  padding: 4px 8px;
  font-size: 12.5px;
}

.add-block-min {
  width: 64px;
  min-height: 34px;
  padding: 4px 8px;
  font-size: 12.5px;
}

.slots-stack {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.slot-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.slot-label {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--ink-muted);
}

.block-row {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 9px 11px;
  border-radius: var(--radius-sm);
  background: var(--surface-subtle);
  cursor: pointer;
  transition: background-color 160ms var(--ease-spring), opacity 160ms ease;
}

.block-row:hover {
  background: var(--surface-hover);
}

.block-row.is-done {
  opacity: 0.65;
}

.block-row.is-done .block-title {
  text-decoration: line-through;
}

.block-row.is-reported {
  background: var(--warn-soft);
  cursor: default;
}

.block-check {
  width: 18px;
  height: 18px;
  margin-top: 2px;
  border-radius: 6px;
  border: 1.5px solid var(--border-strong);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  font-size: 11px;
  font-weight: 700;
  flex-shrink: 0;
}

.block-row.is-done .block-check {
  background: var(--ok);
  border-color: var(--ok);
  color: #ffffff;
}

.block-row.is-reported .block-check {
  border-color: var(--warn);
  color: var(--warn-text);
}

.block-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.block-top {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.block-title {
  font-size: 13.5px;
  font-weight: 600;
  word-break: break-word;
}

.block-min {
  font-size: 11.5px;
  color: var(--ink-muted);
  white-space: nowrap;
}

.block-bar {
  height: 4px;
  border-radius: 99px;
  background: var(--border);
  overflow: hidden;
}

.block-bar-fill {
  height: 100%;
  background: var(--accent);
  border-radius: 99px;
}

.block-note {
  margin: 0;
  font-size: 11.5px;
}

.orbit-empty {
  margin: 0;
  font-size: 12.5px;
}

.change-board {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-top: 8px;
  border-top: 1px solid var(--border);
}

.change-input {
  width: 100%;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-sm);
  background: var(--bg);
  padding: 8px 12px;
  font-size: 13px;
  color: var(--ink);
}

.change-input:focus {
  outline: none;
  border-color: var(--accent);
}

.change-actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
}
</style>
