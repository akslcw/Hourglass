<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { api, errorMessage } from '../api'
import type { AnchorView } from '../api/types'
import { useAppState } from '../composables/useAppState'
import { todayKey } from '../lib/date'
import PlanView from './PlanView.vue'

const { showToast } = useAppState()

const section = ref<'anchors' | 'blueprint'>('anchors')
const anchors = ref<AnchorView[]>([])
const driftLimitMin = ref(60)
const bedtime = ref('00:00')
const proposalOwner = ref<'muse_first' | 'builtin' | 'muse_only'>('muse_first')
const savingGuard = ref(false)

// One-sentence goal generator
const goalPrompt = ref('')
const goalBusy = ref(false)
const clearBusy = ref(false)
const planRefreshKey = ref(0)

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

async function loadOrbitConfig() {
  try {
    const orb = await api.orbit(todayKey())
    anchors.value = orb.anchors ?? []
    if (orb.guardrails) {
      driftLimitMin.value = orb.guardrails.driftLimitMin
      bedtime.value = orb.guardrails.bedtime
      proposalOwner.value = orb.guardrails.proposalOwner
    }
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

onMounted(() => void loadOrbitConfig())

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
    showToast(res.message || (res.proposal ? '已生成阶段蓝图草案，请回「今天」确认应用' : '已发给 Muse 规划'), 'ok')
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    goalBusy.value = false
  }
}

async function handleClearAllGoals() {
  if (clearBusy.value) return
  const ok = window.confirm('清空当前目标、任务、推进格、草案与事件锚点？\n（作息节点与历史时间记录会保留）')
  if (!ok) return
  clearBusy.value = true
  try {
    await api.clearGoals({ includeEventAnchors: true, includeTodos: false })
    showToast('已清空当前目标、推进格与事件锚点（作息节点与时间记录已保留）', 'ok')
    await loadOrbitConfig()
    planRefreshKey.value++
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    clearBusy.value = false
  }
}

async function saveGuardrails() {
  savingGuard.value = true
  try {
    await api.saveGuardrails({
      driftLimitMin: Number(driftLimitMin.value) || 60,
      bedtime: bedtime.value,
      proposalOwner: proposalOwner.value,
    })
    showToast('红线与草案策略已保存', 'ok')
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    savingGuard.value = false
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
    <!-- One-Sentence Goal Generator (drives Stage Blueprint + Anchors + Schedule) -->
    <section class="app-card cfg-card">
      <div class="cfg-head">
        <strong>一句话定目标</strong>
        <span class="muted" style="font-size: 12px">自动生成阶段蓝图、锚点与推进格草案</span>
      </div>
      <textarea
        v-model="goalPrompt"
        class="textarea"
        rows="2"
        placeholder="例如：3个月通过职业资格考试，同时完成毕业设计，每天抽 20 分钟练英语或运动…"
        :disabled="goalBusy"
      ></textarea>
      <div style="display: flex; justify-content: space-between; align-items: center; gap: 8px; flex-wrap: wrap">
        <button
          type="button"
          class="text-btn is-danger"
          :disabled="clearBusy"
          @click="handleClearAllGoals"
        >
          {{ clearBusy ? '清空中…' : '清空旧目标' }}
        </button>
        <div style="display: flex; gap: 8px">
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
      </div>
    </section>

    <div class="seg-switch" role="tablist" aria-label="目标视图">
      <button type="button" :class="{ active: section === 'anchors' }" @click="section = 'anchors'">锚点与红线</button>
      <button type="button" :class="{ active: section === 'blueprint' }" @click="section = 'blueprint'">阶段蓝图</button>
    </div>

    <template v-if="section === 'anchors'">
      <!-- 1. Guardrails & Proposal Mode -->
      <section class="app-card cfg-card">
        <div class="cfg-head">
          <strong>红线与草案策略</strong>
          <button type="button" class="btn btn-primary btn-sm" :disabled="savingGuard" @click="saveGuardrails">
            {{ savingGuard ? '保存中…' : '保存' }}
          </button>
        </div>

        <div class="cfg-grid">
          <label class="field">
            <span class="field-lbl">每日刷屏上限（分钟）</span>
            <input v-model.number="driftLimitMin" type="number" min="10" max="480" class="input tabular" />
          </label>
          <label class="field">
            <span class="field-lbl">最晚放手机时间</span>
            <input v-model="bedtime" type="time" class="input tabular" />
          </label>
          <label class="field field-full">
            <span class="field-lbl">变动板草案默认由谁出</span>
            <select v-model="proposalOwner" class="select">
              <option value="muse_first">Muse 优先（10 分钟未回由内置助手补一版）</option>
              <option value="builtin">内置助手立即出草案</option>
              <option value="muse_only">只交给 Muse</option>
            </select>
          </label>
        </div>
      </section>

      <!-- 2. Immovable Anchors & Exam Scores -->
      <section class="app-card cfg-card">
        <div class="cfg-head">
          <strong>不可挪动锚点（{{ anchors.length }}）</strong>
          <button type="button" class="btn btn-soft btn-sm" @click="showAddAnchor = !showAddAnchor">
            {{ showAddAnchor ? '取消' : '+ 新增锚点' }}
          </button>
        </div>

        <form v-if="showAddAnchor" class="add-form" @submit.prevent="addAnchor">
          <select v-model="newKind" class="select">
            <option value="event">硬事件（如模考/验收）</option>
            <option value="rhythm">作息节点（如起床/对账）</option>
          </select>
          <input v-model="newTitle" class="input" placeholder="锚点名称，如：第一阶段整卷验收" />
          <input v-model="newTime" type="time" class="input tabular" />
          <select v-if="newKind === 'event'" v-model.number="newWeekday" class="select">
            <option v-for="(lbl, idx) in WEEKDAY_LABELS" :key="idx" :value="idx">{{ lbl }}</option>
          </select>
          <input v-if="newKind === 'event'" v-model="newDate" type="date" class="input tabular" placeholder="或指定单次日期" />
          <button type="submit" class="btn btn-primary btn-sm" :disabled="!newTitle.trim()">添加</button>
        </form>

        <div class="anchor-list">
          <div v-for="a in anchors" :key="a.id" class="anchor-item">
            <div class="anchor-main">
              <div class="anchor-top">
                <strong>{{ a.title }}</strong>
                <span class="anchor-meta tabular muted">
                  {{ a.kind === 'event' ? (a.date || (a.weekday >= 0 ? WEEKDAY_LABELS[a.weekday] : '')) : '每日节奏' }}
                  {{ a.timeOfDay }}
                </span>
              </div>

              <div v-if="a.scores?.length" class="score-list">
                <span v-for="(sc, i) in a.scores" :key="i" class="score-pill tabular">
                  {{ sc.date }} · {{ sc.score }}{{ sc.detail ? ` (${sc.detail})` : '' }}
                </span>
              </div>

              <form v-if="scoringAnchorId === a.id" class="score-form" @submit.prevent="submitScore(a.id)">
                <input v-model="scoreVal" class="input" placeholder="总分，如 71.5" style="max-width: 120px" />
                <input v-model="scoreDetail" class="input" placeholder="各模块正确率备注（可选）" />
                <button type="submit" class="btn btn-primary btn-sm" :disabled="!scoreVal.trim()">记分</button>
              </form>
            </div>

            <div class="anchor-ops">
              <button
                v-if="a.kind === 'event'"
                type="button"
                class="text-btn"
                @click="scoringAnchorId = scoringAnchorId === a.id ? null : a.id"
              >
                记成绩
              </button>
              <button type="button" class="text-btn is-danger" @click="removeAnchor(a.id)">删除</button>
            </div>
          </div>
        </div>
      </section>
    </template>

    <!-- 3. Stage Plan Blueprint (Material Library for AI) -->
    <PlanView v-else :key="planRefreshKey" />
  </div>
</template>

<style scoped>
.goals-page {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.seg-switch {
  align-self: flex-start;
  display: inline-flex;
  padding: 3px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
}

.seg-switch button {
  border: 0;
  background: transparent;
  padding: 5px 14px;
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

.cfg-card {
  padding: 16px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.cfg-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.cfg-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 10px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.field-full {
  grid-column: 1 / -1;
}

.field-lbl {
  font-size: 12px;
  color: var(--ink-muted);
}

.add-form {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(140px, 1fr));
  gap: 8px;
  padding: 12px;
  border-radius: var(--radius-md);
  background: var(--surface-subtle);
}

.anchor-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.anchor-item {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--surface-subtle);
}

.anchor-main {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.anchor-top {
  display: flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 8px;
  font-size: 13.5px;
}

.anchor-meta {
  font-size: 12px;
}

.score-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.score-pill {
  font-size: 11.5px;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  background: var(--surface);
  border: 1px solid var(--border);
}

.score-form {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 4px;
}

.anchor-ops {
  display: flex;
  gap: 10px;
  flex-shrink: 0;
}

.text-btn {
  border: 0;
  background: transparent;
  padding: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--accent-text);
}

.text-btn.is-danger {
  color: var(--ink-muted);
}

.text-btn.is-danger:hover {
  color: var(--danger-text);
}
</style>
