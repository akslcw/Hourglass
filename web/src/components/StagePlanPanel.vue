<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, errorMessage } from '../api'
import type { PlanResponse, PlanTaskView, Timeline } from '../api/types'
import { markReachable, markUnreachable, showToast } from '../composables/useAppState'
import { formatClock, formatDurationShort } from '../lib/format'

const props = defineProps<{
  planData: PlanResponse | null
  timeline: Timeline | null
  selectedTaskId: string | null
}>()

const emit = defineEmits<{
  changed: []
  selectTask: [taskId: string | null]
}>()

const editingPlan = ref(false)
const planTitle = ref('')
const planGuardrail = ref('')
const planSaving = ref(false)

const addingTask = ref(false)
const taskTitle = ref('')
const taskTargetMin = ref(60)
const taskPattern = ref('')
const taskBusy = ref(false)
const confirmDeleteId = ref<string | null>(null)

watch(
  () => props.planData?.plan,
  (p) => {
    if (!editingPlan.value) {
      planTitle.value = p?.title ?? ''
      planGuardrail.value = p?.guardrail ?? ''
    }
  },
  { immediate: true },
)

const wakeClock = computed(() => {
  const f = props.timeline?.firstActiveAt
  return f && f > 0 ? formatClock(f) : '--:--'
})

const investedText = computed(() => formatDurationShort(props.planData?.todayInvestedMs ?? 0))
const plannedText = computed(() => formatDurationShort(props.planData?.todayPlannedMs ?? 0))
const driftMs = computed(() => props.planData?.todayDriftMs ?? 0)
const driftText = computed(() => formatDurationShort(driftMs.value))
const activePlusLifeText = computed(() => {
  const a = props.timeline?.activeMs ?? 0
  const l = props.timeline?.lifeMs ?? 0
  return `${formatDurationShort(a)} / ${formatDurationShort(l)}`
})

function openEditPlan() {
  planTitle.value = props.planData?.plan?.title ?? ''
  planGuardrail.value = props.planData?.plan?.guardrail ?? ''
  editingPlan.value = true
}

async function submitPlan() {
  const title = planTitle.value.trim()
  if (!title) {
    showToast('请填写阶段总目标', 'error')
    return
  }
  planSaving.value = true
  try {
    await api.savePlan({ title, guardrail: planGuardrail.value.trim() }, props.planData?.date)
    markReachable()
    editingPlan.value = false
    showToast('阶段计划已更新', 'ok')
    emit('changed')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    planSaving.value = false
  }
}

async function submitAddTask() {
  const title = taskTitle.value.trim()
  if (!title) {
    showToast('请填写子任务名称', 'error')
    return
  }
  taskBusy.value = true
  try {
    await api.createPlanTask({
      title,
      targetDailyMin: Math.max(5, Math.round(Number(taskTargetMin.value) || 60)),
      matchPattern: taskPattern.value.trim(),
    })
    markReachable()
    taskTitle.value = ''
    taskPattern.value = ''
    taskTargetMin.value = 60
    addingTask.value = false
    showToast('已添加阶段子任务', 'ok')
    emit('changed')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    taskBusy.value = false
  }
}

async function toggleTaskDone(t: PlanTaskView) {
  taskBusy.value = true
  try {
    const next = t.status === 'done' ? 'active' : 'done'
    await api.updatePlanTask(t.id, { status: next })
    markReachable()
    emit('changed')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    taskBusy.value = false
  }
}

async function removeTask(t: PlanTaskView) {
  taskBusy.value = true
  try {
    await api.deletePlanTask(t.id)
    confirmDeleteId.value = null
    if (props.selectedTaskId === t.id) emit('selectTask', null)
    markReachable()
    showToast(`已删除子任务 [${t.code}]`, 'info', 6000, {
      label: '撤销',
      action: async () => {
        await api.createPlanTask({
          code: t.code,
          title: t.title,
          targetDailyMin: t.targetDailyMin,
          matchPattern: t.matchPattern,
        })
        emit('changed')
      },
    })
    emit('changed')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    taskBusy.value = false
  }
}

function progressPct(t: PlanTaskView): number {
  const goal = Math.max(1, t.targetDailyMin * 60_000)
  return Math.min(100, Math.round((t.todayMs / goal) * 100))
}
</script>

<template>
  <div class="plan-stack">
    <!-- Module 1: 2x2 Ruled KPI Audit Grid (zero nested cards) -->
    <section class="mod" aria-label="生理日核心对账">
      <div class="mod-head">
        <div class="mod-head-left">
          <span class="mod-tag">指标</span>
          <h2 class="mod-title">生理日核心对账</h2>
        </div>
        <span class="muted tabular" style="font-size: 12px">04:00 起算</span>
      </div>

      <div class="audit-cells tabular">
        <div class="audit-cell">
          <span class="cell-label">生理晨起</span>
          <strong class="cell-val">{{ wakeClock }}</strong>
        </div>
        <div class="audit-cell">
          <span class="cell-label">计划实投 / 目标</span>
          <strong class="cell-val">{{ investedText }} <small class="muted">/ {{ plannedText }}</small></strong>
        </div>
        <div class="audit-cell">
          <span class="cell-label">舒适圈偏航</span>
          <strong class="cell-val" :class="{ 'text-accent': driftMs >= 30 * 60_000 }">{{ driftText }}</strong>
        </div>
        <div class="audit-cell">
          <span class="cell-label">屏幕 / 生活</span>
          <strong class="cell-val">{{ activePlusLifeText }}</strong>
        </div>
      </div>
    </section>

    <!-- Module 2: Stage Plan & Subtask Ledger -->
    <section class="mod" aria-label="阶段计划与子任务">
      <div class="mod-head">
        <div class="mod-head-left">
          <span class="mod-tag">计划</span>
          <h2 class="mod-title">阶段子任务绑定</h2>
        </div>
        <div class="head-btns">
          <button type="button" class="btn btn-ghost btn-sm" @click="editingPlan = !editingPlan">
            {{ editingPlan ? '收起' : planData?.plan ? '改目标' : '设目标' }}
          </button>
          <button type="button" class="btn btn-sm" @click="addingTask = !addingTask">
            {{ addingTask ? '取消' : '+ 子任务' }}
          </button>
        </div>
      </div>

      <!-- Stage Goal Summary or Edit Form -->
      <form v-if="editingPlan" class="inline-form" @submit.prevent="submitPlan" @keydown.esc="editingPlan = false">
        <label class="f-row">
          <span class="f-lbl">阶段总目标</span>
          <input v-model="planTitle" type="text" class="input" placeholder="如：两周内跑通双系统同步并读完 3 篇论文" />
        </label>
        <label class="f-row">
          <span class="f-lbl">舒适圈戒律</span>
          <input v-model="planGuardrail" type="text" class="input" placeholder="如：午后禁止刷短视频；23:30 前合盖" />
        </label>
        <div class="f-actions">
          <button type="button" class="btn btn-ghost btn-sm" @click="editingPlan = false">取消</button>
          <button type="submit" class="btn btn-primary btn-sm" :disabled="planSaving">保存计划</button>
        </div>
      </form>

      <div v-else-if="planData?.plan" class="plan-banner">
        <div class="plan-goal">{{ planData.plan.title }}</div>
        <div v-if="planData.plan.guardrail" class="plan-guardrail">
          <span class="guard-badge">戒律</span>
          <span>{{ planData.plan.guardrail }}</span>
        </div>
      </div>

      <div v-else class="plan-empty">
        <span>尚未设定当前阶段总目标与戒律。</span>
        <button type="button" class="btn btn-primary btn-sm" @click="openEditPlan">立即设定</button>
      </div>

      <!-- Add Subtask Inline Form -->
      <form v-if="addingTask" class="inline-form" @submit.prevent="submitAddTask" @keydown.esc="addingTask = false">
        <label class="f-row">
          <span class="f-lbl">子任务名称</span>
          <input v-model="taskTitle" type="text" class="input" placeholder="如：分布式论文第 4 章笔记" />
        </label>
        <div class="f-two">
          <label class="f-row">
            <span class="f-lbl">每日目标（分钟）</span>
            <input v-model.number="taskTargetMin" type="number" min="5" max="720" class="input tabular" />
          </label>
          <label class="f-row">
            <span class="f-lbl">自动匹配词（可选）</span>
            <input v-model="taskPattern" type="text" class="input" placeholder="命中窗口自动归入" />
          </label>
        </div>
        <div class="f-actions">
          <button type="button" class="btn btn-ghost btn-sm" @click="addingTask = false">取消</button>
          <button type="submit" class="btn btn-primary btn-sm" :disabled="taskBusy">添加子任务</button>
        </div>
      </form>

      <!-- Subtasks Divided List (zero nested card borders) -->
      <div v-if="planData?.tasks.length" class="task-list tabular">
        <div
          v-for="t in planData.tasks"
          :key="t.id"
          class="task-item"
          :class="{ 'is-selected': selectedTaskId === t.id, 'is-done': t.status === 'done' }"
        >
          <div class="task-top">
            <button
              type="button"
              class="task-filter-btn"
              :title="selectedTaskId === t.id ? '点击取消时间轴筛选' : '点击只看该子任务的时间段'"
              @click="emit('selectTask', selectedTaskId === t.id ? null : t.id)"
            >
              <span class="task-code">{{ t.code }}</span>
              <span class="task-name">{{ t.title }}</span>
            </button>
            <span class="task-nums">
              <strong>{{ formatDurationShort(t.todayMs) }}</strong>
              <span class="muted">/ {{ formatDurationShort(t.targetDailyMin * 60_000) }}</span>
            </span>
          </div>

          <div class="task-meter" aria-hidden="true">
            <span
              class="task-meter-fill"
              :class="{ 'fill-lag': t.todayMs === 0 && t.status === 'active' }"
              :style="{ width: `${Math.max(progressPct(t), t.todayMs > 0 ? 4 : 0)}%` }"
            ></span>
          </div>

          <div class="task-foot">
            <span class="muted">
              近7日 {{ formatDurationShort(t.weekMs) }}
              <template v-if="t.matchPattern"> · 自动词 <code>{{ t.matchPattern }}</code></template>
            </span>

            <div class="task-ops">
              <template v-if="confirmDeleteId !== t.id">
                <button type="button" class="op-link" :disabled="taskBusy" @click="toggleTaskDone(t)">
                  {{ t.status === 'done' ? '重开' : '完成' }}
                </button>
                <button type="button" class="op-link op-danger" :disabled="taskBusy" @click="confirmDeleteId = t.id">
                  删
                </button>
              </template>
              <template v-else>
                <button type="button" class="op-link op-danger" :disabled="taskBusy" @click="removeTask(t)">
                  确认删
                </button>
                <button type="button" class="op-link" @click="confirmDeleteId = null">取消</button>
              </template>
            </div>
          </div>
        </div>
      </div>

      <div v-else-if="!addingTask" class="empty-tasks muted">
        拆解 2–4 个具体子任务后，时间轴记录即可直接关联对账。
      </div>
    </section>
  </div>
</template>

<style scoped>
.plan-stack {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.head-btns {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

/* 2x2 Ruled Cells */
.audit-cells {
  display: grid;
  grid-template-columns: 1fr 1fr;
}

.audit-cell {
  padding: 8px 10px;
  display: flex;
  flex-direction: column;
  gap: 2px;
  border-bottom: 1px solid var(--border-subtle);
}

.audit-cell:nth-child(odd) {
  border-right: 1px solid var(--border-subtle);
}

.audit-cell:nth-last-child(-n + 2) {
  border-bottom: 0;
}

.cell-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--ink-muted);
}

.cell-val {
  font-size: 17px;
  font-weight: 800;
  letter-spacing: -0.02em;
  color: var(--ink);
}

.cell-val small {
  font-size: 12px;
  font-weight: 600;
}

/* Stage Plan Banner */
.plan-banner {
  padding: 10px;
  border-bottom: 1px solid var(--border);
  background: var(--surface);
}

.plan-goal {
  font-size: 14px;
  font-weight: 800;
  line-height: 1.35;
  color: var(--ink);
}

.plan-guardrail {
  margin-top: 6px;
  display: flex;
  align-items: baseline;
  gap: 6px;
  font-size: 12px;
  line-height: 1.45;
  color: var(--ink-secondary);
}

.guard-badge {
  flex-shrink: 0;
  padding: 0 5px;
  border: 1px solid var(--accent-text);
  color: var(--accent-text);
  font-size: 11px;
  font-weight: 700;
}

.plan-empty {
  padding: 10px;
  border-bottom: 1px solid var(--border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12px;
  color: var(--ink-muted);
}

.inline-form {
  padding: 10px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-subtle);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.f-row {
  display: flex;
  flex-direction: column;
  gap: 3px;
}

.f-two {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 6px;
}

.f-lbl {
  font-size: 12px;
  font-weight: 700;
  color: var(--ink-secondary);
}

.f-actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
}

/* Task Rows */
.task-list {
  display: flex;
  flex-direction: column;
}

.task-item {
  padding: 9px 10px;
  border-bottom: 1px solid var(--border-subtle);
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.task-item:last-child {
  border-bottom: 0;
}

.task-item.is-selected {
  background: var(--accent-soft);
}

.task-item.is-done {
  opacity: 0.68;
}

.task-top {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
}

.task-filter-btn {
  border: 0;
  padding: 0;
  background: transparent;
  text-align: left;
  display: inline-flex;
  align-items: baseline;
  gap: 6px;
  min-width: 0;
}

.task-filter-btn:hover .task-name {
  text-decoration: underline;
}

.task-code {
  padding: 1px 5px;
  background: var(--ink);
  color: var(--surface);
  font-size: 11px;
  font-weight: 800;
  border-radius: var(--radius-xs);
  flex-shrink: 0;
}

.is-selected .task-code {
  background: var(--accent);
  color: #ffffff;
}

.task-name {
  font-size: 13px;
  font-weight: 700;
  color: var(--ink);
  word-break: break-word;
}

.is-done .task-name {
  text-decoration: line-through;
}

.task-nums {
  font-size: 12px;
  white-space: nowrap;
  flex-shrink: 0;
}

.task-meter {
  height: 5px;
  background: var(--surface-hover);
  border: 1px solid var(--border);
  overflow: hidden;
}

.task-meter-fill {
  display: block;
  height: 100%;
  background: var(--ink);
}

.task-meter-fill.fill-lag {
  background: var(--accent);
}

.task-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
  font-size: 12px;
}

.task-foot code {
  font-family: var(--font-mono);
  padding: 0 4px;
  background: var(--surface-subtle);
  border: 1px solid var(--border);
}

.task-ops {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.op-link {
  border: 0;
  padding: 2px 4px;
  background: transparent;
  font-size: 12px;
  font-weight: 700;
  color: var(--ink-secondary);
}

.op-link:hover:not(:disabled) {
  color: var(--ink);
  text-decoration: underline;
}

.op-danger {
  color: var(--danger-text);
}

.empty-tasks {
  padding: 12px 10px;
  font-size: 12px;
}

@media (max-width: 768px) {
  .task-filter-btn {
    min-height: 44px;
    align-items: center;
  }

  .op-link {
    min-height: 44px;
    min-width: 44px;
    padding: 6px 10px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
  }
}
</style>
