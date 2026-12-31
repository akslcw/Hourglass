<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { api, errorMessage } from '../api'
import type { ChecklistItem, PlanResponse, PlanTaskView } from '../api/types'
import { markReachable, markUnreachable, showToast, useAppState } from '../composables/useAppState'
import { copyText } from '../lib/clipboard'
import { formatDuration, formatDurationShort } from '../lib/format'

const { selectedDate } = useAppState()

const GEMINI_PROMPT = `请把我现有的阶段计划（笔记内容见下方）重新整理成「沙漏 Hourglass」可直接导入的标准 Markdown 格式。

请严格遵守以下格式规范（不要添加多余开场白或代码块外解释）：
1. 第一行用 \`# 阶段主题：...\` 概括当前阶段核心目标；
2. 第二行用 \`> 红线：...\` 写一句最核心的防偏航底线；
3. 用 \`## 目标：目标名 | 截止：YYYY-MM-DD\` 分组每个大目标（例如 阶段冲刺目标、长期项目）；
4. 每个大目标下拆出 2~4 个可执行的时间模块，格式：
   \`### 模块名称 | 每日：XX分钟 | 关键词：词1,词2,词3\`
   （关键词填我在电脑/手机推进该模块时常打开的 App、网站或文档关键词，用英文逗号分隔，方便沙漏自动归账）；
5. 每个模块下面列出 2~4 条具体、今天或本周就能勾掉的小待办，格式：
   \`- [ ] 具体待办内容\`

示例：
# 阶段主题：核心冲刺 + 长期项目
> 红线：晚间减少刷短视频与社交，优先保底核心模块推进

## 目标：阶段冲刺目标 | 截止：2027-03-15
### 专项练习 | 每日：90分钟 | 关键词：题库,练习,笔记
- [ ] 完成一套专项练习并复盘错题
- [ ] 整理高频考点笔记

## 目标：长期项目 | 截止：2027-05-01
### 资料与正文 | 每日：60分钟 | 关键词：zotero,arxiv,pdf,wps,word,latex
- [ ] 精读2篇核心参考资料并整理提纲

下面是我目前的原始计划内容，请帮我优化、去重、补齐合理每日时长后按上述格式输出：
（把你的计划粘贴在这里）`

const planData = ref<PlanResponse | null>(null)
const loading = ref(true)
const editingPlan = ref(false)
const planTitle = ref('')
const planGuardrail = ref('')
const saving = ref(false)

// Import drawer state
const importing = ref(false)
const importText = ref('')
const importBusy = ref(false)

// Add task state
const addingTask = ref(false)
const taskGroup = ref('')
const taskDeadline = ref('')
const taskTitle = ref('')
const taskTargetMin = ref(60)
const taskPattern = ref('')

// Inline checklist draft per task id
const chkDrafts = reactive<Record<string, string>>({})

async function loadPlan() {
  loading.value = true
  try {
    planData.value = await api.plan(selectedDate.value)
    planTitle.value = planData.value.plan?.title ?? ''
    planGuardrail.value = planData.value.plan?.guardrail ?? ''
    markReachable()
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    loading.value = false
  }
}

onMounted(() => void loadPlan())

const completionPct = computed(() => {
  const goal = planData.value?.todayPlannedMs ?? 0
  if (goal <= 0) return 0
  return Math.min(100, Math.round(((planData.value?.todayInvestedMs ?? 0) / goal) * 100))
})

interface GoalGroup {
  name: string
  deadline: string
  daysLeft: number | null
  todayMs: number
  plannedMs: number
  tasks: PlanTaskView[]
}

function calcDaysLeft(deadline?: string): number | null {
  if (!deadline || !/^\d{4}-\d{2}-\d{2}$/.test(deadline)) return null
  const [y, m, d] = deadline.split('-').map(Number)
  const target = new Date(y, m - 1, d).getTime()
  const now = new Date()
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime()
  return Math.ceil((target - today) / 86_400_000)
}

const groupedTasks = computed<GoalGroup[]>(() => {
  const tasks = planData.value?.tasks ?? []
  const order: string[] = []
  const map = new Map<string, GoalGroup>()
  for (const t of tasks) {
    const key = t.groupName?.trim() || '阶段任务'
    if (!map.has(key)) {
      order.push(key)
      map.set(key, {
        name: key,
        deadline: t.deadline?.trim() || '',
        daysLeft: calcDaysLeft(t.deadline?.trim()),
        todayMs: 0,
        plannedMs: 0,
        tasks: [],
      })
    }
    const g = map.get(key)!
    if (!g.deadline && t.deadline?.trim()) {
      g.deadline = t.deadline.trim()
      g.daysLeft = calcDaysLeft(g.deadline)
    }
    g.todayMs += t.todayMs
    if (t.status === 'active') g.plannedMs += t.targetDailyMin * 60_000
    g.tasks.push(t)
  }
  return order.map((k) => map.get(k)!)
})

async function copyGeminiPrompt() {
  if (await copyText(GEMINI_PROMPT)) {
    showToast('已复制 Gemini 整理提示词，直接发给 Gemini 即可', 'ok')
  } else {
    showToast('自动复制受限，请检查浏览器权限', 'error')
  }
}

async function runImport(mode: 'replace' | 'append') {
  if (!importText.value.trim() || importBusy.value) return
  importBusy.value = true
  try {
    planData.value = await api.importPlan({ text: importText.value, mode })
    planTitle.value = planData.value.plan?.title ?? ''
    planGuardrail.value = planData.value.plan?.guardrail ?? ''
    importText.value = ''
    importing.value = false
    showToast(mode === 'replace' ? '已平移并替换当前阶段计划' : '已追加导入到阶段计划', 'ok')
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    importBusy.value = false
  }
}

async function savePlan() {
  if (!planTitle.value.trim()) {
    showToast('请写下当前阶段目标', 'error')
    return
  }
  saving.value = true
  try {
    planData.value = await api.savePlan(
      { title: planTitle.value.trim(), guardrail: planGuardrail.value.trim() },
      selectedDate.value,
    )
    editingPlan.value = false
    showToast('阶段目标已保存', 'ok')
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    saving.value = false
  }
}

async function clearAllGoals() {
  const ok = window.confirm('清空当前目标、任务、推进格、草案与事件锚点？\n（作息节点与历史时间记录会保留）')
  if (!ok) return
  try {
    await api.clearGoals({ includeEventAnchors: true, includeTodos: false })
    showToast('已清空当前目标（作息节点与时间记录已保留）', 'ok')
    await loadPlan()
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

async function addTask() {
  if (!taskTitle.value.trim()) {
    showToast('请填写子任务名称', 'error')
    return
  }
  saving.value = true
  try {
    await api.createPlanTask({
      groupName: taskGroup.value.trim(),
      deadline: taskDeadline.value.trim(),
      title: taskTitle.value.trim(),
      targetDailyMin: Math.max(5, Math.round(Number(taskTargetMin.value) || 60)),
      matchPattern: taskPattern.value.trim(),
    })
    taskTitle.value = ''
    taskPattern.value = ''
    taskTargetMin.value = 60
    addingTask.value = false
    showToast('已添加子任务', 'ok')
    await loadPlan()
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    saving.value = false
  }
}

async function toggleDone(t: PlanTaskView) {
  try {
    await api.updatePlanTask(t.id, { status: t.status === 'done' ? 'active' : 'done' })
    await loadPlan()
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

async function updateChecklist(t: PlanTaskView, next: ChecklistItem[]) {
  t.checklist = next
  try {
    await api.updatePlanTask(t.id, { checklist: next })
  } catch (e) {
    showToast(errorMessage(e), 'error')
    await loadPlan()
  }
}

function toggleCheckItem(t: PlanTaskView, itemId: string) {
  const cur = t.checklist ?? []
  const next = cur.map((it) => (it.id === itemId ? { ...it, done: !it.done } : it))
  void updateChecklist(t, next)
}

function addCheckItem(t: PlanTaskView) {
  const text = (chkDrafts[t.id] ?? '').trim()
  if (!text) return
  chkDrafts[t.id] = ''
  const cur = t.checklist ?? []
  const next: ChecklistItem[] = [
    ...cur,
    { id: `chk-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 6)}`, text, done: false },
  ]
  void updateChecklist(t, next)
}

function removeCheckItem(t: PlanTaskView, itemId: string) {
  const cur = t.checklist ?? []
  void updateChecklist(
    t,
    cur.filter((it) => it.id !== itemId),
  )
}

async function removeTask(t: PlanTaskView) {
  try {
    await api.deletePlanTask(t.id)
    showToast(`已删除「${t.title}」`, 'info', 6000, {
      label: '撤销',
      action: async () => {
        await api.createPlanTask({
          code: t.code,
          groupName: t.groupName,
          deadline: t.deadline,
          title: t.title,
          targetDailyMin: t.targetDailyMin,
          matchPattern: t.matchPattern,
          checklist: t.checklist,
        })
        await loadPlan()
      },
    })
    await loadPlan()
  } catch (e) {
    showToast(errorMessage(e), 'error')
  }
}

function taskPct(t: PlanTaskView): number {
  const goal = Math.max(1, t.targetDailyMin * 60_000)
  return Math.min(100, Math.round((t.todayMs / goal) * 100))
}
</script>

<template>
  <div class="plan-page">
    <div v-if="loading && !planData" class="empty-state">正在加载…</div>

    <template v-else>
      <!-- Hero Stage Goal Card -->
      <section class="app-card goal-hero">
        <template v-if="!editingPlan">
          <div class="goal-head">
            <span class="goal-label">当前阶段计划</span>
            <div class="head-actions">
              <button
                v-if="planData?.plan || planData?.tasks.length"
                type="button"
                class="btn btn-ghost btn-sm text-danger"
                @click="clearAllGoals"
              >
                清空目标
              </button>
              <button type="button" class="btn btn-soft btn-sm" @click="importing = !importing">
                {{ importing ? '收起导入' : '从 Markdown 导入' }}
              </button>
              <button type="button" class="btn btn-soft btn-sm" @click="editingPlan = true">
                {{ planData?.plan ? '编辑' : '设定目标' }}
              </button>
            </div>
          </div>

          <h1 class="goal-title">{{ planData?.plan?.title || '还没有设定阶段目标' }}</h1>
          <p v-if="!planData?.plan && !planData?.tasks.length" class="goal-guardrail">
            在上方「定 / 改目标（交给 Muse）」输入你的方向，或点击上方「从 Markdown 导入」/「设定目标」开始规划。
          </p>
          <p v-else-if="planData?.plan?.guardrail" class="goal-guardrail">{{ planData.plan.guardrail }}</p>

          <div v-if="planData?.plan || planData?.tasks.length" class="goal-stats tabular">
            <div class="g-stat">
              <span class="muted">今日已推进</span>
              <strong>{{ formatDuration(planData?.todayInvestedMs ?? 0) }}</strong>
            </div>
            <div class="g-stat">
              <span class="muted">今日达成</span>
              <strong>{{ completionPct }}%</strong>
            </div>
            <div class="g-stat">
              <span class="muted">娱乐/社交偏航</span>
              <strong :class="{ 'text-danger': (planData?.todayDriftMs ?? 0) >= 30 * 60_000 }">
                {{ formatDuration(planData?.todayDriftMs ?? 0) }}
              </strong>
            </div>
          </div>
        </template>

        <form v-else class="edit-form" @submit.prevent="savePlan">
          <label class="field">
            <span>阶段主题</span>
            <input v-model="planTitle" type="text" class="input" placeholder="例如：阶段冲刺目标 + 长期项目" />
          </label>
          <label class="field">
            <span>底线与防偏航原则（可选）</span>
            <input v-model="planGuardrail" type="text" class="input" placeholder="例如：晚间减少刷短视频，优先保底核心模块推进" />
          </label>
          <div class="form-actions">
            <button type="button" class="btn btn-ghost btn-sm" @click="editingPlan = false">取消</button>
            <button type="submit" class="btn btn-primary btn-sm" :disabled="saving">保存</button>
          </div>
        </form>
      </section>

      <!-- One-click Import Card (Markdown) -->
      <section v-if="importing" class="app-card import-card">
        <div class="import-head">
          <div>
            <h2>从 Markdown / AI 整理结果一键导入</h2>
            <p class="muted" style="margin: 4px 0 0; font-size: 13px">
              先点右侧复制提示词让 AI 整理你的计划，再把结果直接粘贴到下方即可自动拆出目标、倒计时、匹配词与待办勾选。
            </p>
          </div>
          <button type="button" class="btn btn-soft btn-sm" @click="copyGeminiPrompt">复制 AI 整理提示词</button>
        </div>

        <textarea
          v-model="importText"
          class="textarea import-textarea"
          rows="8"
          placeholder="把整理好的 Markdown 计划清单粘贴到这里…"
        ></textarea>

        <div class="form-actions">
          <button type="button" class="btn btn-ghost btn-sm" @click="importing = false">取消</button>
          <button
            type="button"
            class="btn btn-soft btn-sm"
            :disabled="importBusy || !importText.trim()"
            @click="runImport('append')"
          >
            追加到现有计划
          </button>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="importBusy || !importText.trim()"
            @click="runImport('replace')"
          >
            {{ importBusy ? '导入中…' : '替换当前计划' }}
          </button>
        </div>
      </section>

      <!-- Tasks Header -->
      <section class="tasks-section">
        <div class="section-head">
          <h2>目标与拆解</h2>
          <button type="button" class="btn btn-primary btn-sm" @click="addingTask = !addingTask">
            {{ addingTask ? '收起' : '+ 新增模块' }}
          </button>
        </div>

        <form v-if="addingTask" class="app-card add-task-form" @submit.prevent="addTask">
          <div class="two-col">
            <label class="field">
              <span>所属大目标（可选）</span>
              <input v-model="taskGroup" type="text" class="input" placeholder="例如：阶段冲刺目标、长期项目" />
            </label>
            <label class="field">
              <span>截止日期（可选）</span>
              <input v-model="taskDeadline" type="date" class="input tabular" />
            </label>
          </div>
          <label class="field">
            <span>模块名称</span>
            <input v-model="taskTitle" type="text" class="input" placeholder="例如：核心专项练习、正文撰写" />
          </label>
          <div class="two-col">
            <label class="field">
              <span>每日目标（分钟）</span>
              <input v-model.number="taskTargetMin" type="number" min="5" max="720" class="input tabular" />
            </label>
            <label class="field">
              <span>自动匹配关键词（逗号分隔）</span>
              <input v-model="taskPattern" type="text" class="input" placeholder="例如：题库,练习,笔记" />
            </label>
          </div>
          <div class="form-actions">
            <button type="button" class="btn btn-ghost btn-sm" @click="addingTask = false">取消</button>
            <button type="submit" class="btn btn-primary btn-sm" :disabled="saving">添加</button>
          </div>
        </form>

        <div v-if="!planData?.tasks.length" class="app-card empty-state">
          <strong>还没有拆解计划模块</strong>
          <p class="muted">可在上方「一句话定目标」生成，或点「从 Markdown 导入」/「+ 新增模块」手动添加。</p>
        </div>

        <!-- Grouped Goal Blocks with Countdown + Keep-Style Checklist -->
        <div v-else class="group-stack">
          <div v-for="group in groupedTasks" :key="group.name" class="goal-group">
            <div class="group-head">
              <div class="group-title-wrap">
                <h3>{{ group.name }}</h3>
                <span v-if="group.daysLeft !== null" class="countdown-pill tabular">
                  {{ group.daysLeft > 0 ? `剩 ${group.daysLeft} 天` : group.daysLeft === 0 ? '就是今天' : '已过截止' }}
                </span>
                <span v-if="group.deadline" class="muted tabular" style="font-size: 12px">{{ group.deadline }}</span>
              </div>
              <span class="group-progress muted tabular">
                今日 {{ formatDurationShort(group.todayMs) }} / {{ formatDurationShort(group.plannedMs) }}
              </span>
            </div>

            <div class="task-list">
              <article v-for="t in group.tasks" :key="t.id" class="app-card task-card" :class="{ 'is-done': t.status === 'done' }">
                <div class="task-top">
                  <div class="task-title-wrap">
                    <span class="task-code tabular">{{ t.code }}</span>
                    <strong>{{ t.title }}</strong>
                  </div>
                  <div class="task-actions">
                    <button type="button" class="btn btn-ghost btn-sm" @click="toggleDone(t)">
                      {{ t.status === 'done' ? '恢复' : '完成' }}
                    </button>
                    <button type="button" class="btn btn-ghost btn-sm text-danger" @click="removeTask(t)">删除</button>
                  </div>
                </div>

                <div class="task-progress-row tabular">
                  <div class="progress-track">
                    <div class="progress-fill" :style="{ width: `${taskPct(t)}%` }"></div>
                  </div>
                  <span class="progress-text">
                    今日 {{ formatDurationShort(t.todayMs) }} / {{ t.targetDailyMin }}m · 近7天 {{ formatDurationShort(t.weekMs) }}
                  </span>
                </div>

                <div v-if="t.matchPattern" class="task-pattern muted">自动匹配：{{ t.matchPattern }}</div>

                <!-- Keep-style Daily Checklist -->
                <div class="checklist-box">
                  <div v-for="item in t.checklist ?? []" :key="item.id" class="chk-row" :class="{ 'is-checked': item.done }">
                    <button type="button" class="chk-toggle" :aria-pressed="item.done" @click="toggleCheckItem(t, item.id)">
                      <span class="chk-box">{{ item.done ? '✓' : '' }}</span>
                      <span class="chk-text">{{ item.text }}</span>
                    </button>
                    <button type="button" class="chk-del" aria-label="删除待办" @click="removeCheckItem(t, item.id)">×</button>
                  </div>

                  <form class="chk-add-form" @submit.prevent="addCheckItem(t)">
                    <input
                      v-model="chkDrafts[t.id]"
                      type="text"
                      class="chk-input"
                      placeholder="+ 记一条具体小待办（回车添加）"
                    />
                  </form>
                </div>
              </article>
            </div>
          </div>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.plan-page {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.goal-hero {
  background: var(--hero-bg);
  padding: 24px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.goal-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.head-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.goal-label {
  font-size: 13px;
  font-weight: 600;
  color: var(--ink-muted);
}

.goal-title {
  margin: 0;
  font-size: 24px;
  font-weight: 800;
  letter-spacing: -0.02em;
  line-height: 1.3;
}

.goal-guardrail {
  margin: 0;
  font-size: 14px;
  color: var(--ink-secondary);
}

.goal-stats {
  display: flex;
  flex-wrap: wrap;
  gap: 24px;
  padding-top: 8px;
  border-top: 1px solid var(--border-subtle);
}

.g-stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.g-stat span {
  font-size: 12px;
}

.g-stat strong {
  font-size: 18px;
  font-weight: 700;
}

.import-card {
  padding: 20px 22px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.import-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.import-head h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
}

.import-textarea {
  font-family: var(--font-mono);
  font-size: 12.5px;
  line-height: 1.55;
}

.tasks-section {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.section-head h2 {
  margin: 0;
  font-size: 17px;
  font-weight: 700;
}

.edit-form,
.add-task-form {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.add-task-form {
  padding: 18px 20px;
}

.two-col {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field span {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.form-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.group-stack {
  display: flex;
  flex-direction: column;
  gap: 22px;
}

.goal-group {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.group-head {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  padding: 0 4px;
}

.group-title-wrap {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.group-title-wrap h3 {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
}

.countdown-pill {
  font-size: 11.5px;
  font-weight: 700;
  padding: 2px 9px;
  border-radius: var(--radius-pill);
  background: var(--accent-soft);
  color: var(--accent-text);
}

.group-progress {
  font-size: 12.5px;
}

.task-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.task-card {
  padding: 16px 18px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.task-card.is-done {
  opacity: 0.6;
}

.task-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.task-title-wrap {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.task-code {
  font-size: 11.5px;
  font-weight: 700;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  color: var(--ink-secondary);
}

.task-actions {
  display: flex;
  gap: 4px;
  flex-shrink: 0;
}

.task-progress-row {
  display: flex;
  align-items: center;
  gap: 12px;
}

.progress-track {
  flex: 1;
  height: 7px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  overflow: hidden;
}

.progress-fill {
  height: 100%;
  border-radius: var(--radius-pill);
  background: var(--accent);
  transition: width 220ms ease;
}

.progress-text {
  font-size: 12.5px;
  color: var(--ink-secondary);
  flex-shrink: 0;
}

.task-pattern {
  font-size: 12px;
}

.checklist-box {
  margin-top: 4px;
  padding-top: 10px;
  border-top: 1px solid var(--border-subtle);
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.chk-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.chk-toggle {
  flex: 1;
  min-width: 0;
  display: flex;
  align-items: center;
  gap: 9px;
  padding: 3px 0;
  border: 0;
  background: transparent;
  text-align: left;
  font-size: 13.5px;
  color: var(--ink);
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
  color: var(--btn-primary-ink);
  transition: background-color 140ms ease, border-color 140ms ease;
}

.chk-row.is-checked .chk-box {
  background: var(--ok);
  border-color: var(--ok);
}

.chk-row.is-checked .chk-text {
  color: var(--ink-muted);
  text-decoration: line-through;
}

.chk-del {
  border: 0;
  background: transparent;
  color: var(--ink-faint);
  font-size: 15px;
  padding: 2px 6px;
  border-radius: 6px;
}

.chk-del:hover {
  background: var(--surface-subtle);
  color: var(--danger-text);
}

.chk-add-form {
  margin-top: 2px;
}

.chk-input {
  width: 100%;
  border: 0;
  background: transparent;
  padding: 4px 0;
  font-size: 13px;
  color: var(--ink);
}

.chk-input::placeholder {
  color: var(--ink-faint);
}

.chk-input:focus {
  outline: none;
}

@media (max-width: 600px) {
  .two-col {
    grid-template-columns: 1fr;
  }
}
</style>
