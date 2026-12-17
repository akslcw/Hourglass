<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { api, errorMessage } from '../api'
import type { PlanResponse, PlanTaskView } from '../api/types'
import { markReachable, markUnreachable, showToast, useAppState } from '../composables/useAppState'
import { formatDuration, formatDurationShort } from '../lib/format'

const { selectedDate } = useAppState()

const planData = ref<PlanResponse | null>(null)
const loading = ref(true)
const editingPlan = ref(false)
const planTitle = ref('')
const planGuardrail = ref('')
const saving = ref(false)

const addingTask = ref(false)
const taskTitle = ref('')
const taskTargetMin = ref(60)
const taskPattern = ref('')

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

async function addTask() {
  if (!taskTitle.value.trim()) {
    showToast('请填写子任务名称', 'error')
    return
  }
  saving.value = true
  try {
    await api.createPlanTask({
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

async function removeTask(t: PlanTaskView) {
  try {
    await api.deletePlanTask(t.id)
    showToast(`已删除「${t.title}」`, 'info', 6000, {
      label: '撤销',
      action: async () => {
        await api.createPlanTask({
          code: t.code,
          title: t.title,
          targetDailyMin: t.targetDailyMin,
          matchPattern: t.matchPattern,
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
            <button type="button" class="btn btn-soft btn-sm" @click="editingPlan = true">
              {{ planData?.plan ? '编辑' : '设定目标' }}
            </button>
          </div>

          <h1 class="goal-title">{{ planData?.plan?.title || '给自己定一个这一阶段想突破的目标' }}</h1>
          <p v-if="planData?.plan?.guardrail" class="goal-guardrail">{{ planData.plan.guardrail }}</p>

          <div class="goal-stats tabular">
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

        <form v-else class="goal-form" @submit.prevent="savePlan" @keydown.esc="editingPlan = false">
          <label class="field">
            <span>阶段目标</span>
            <input v-model="planTitle" type="text" class="input" placeholder="如：两周内独立交付核心功能并读完 3 篇论文" />
          </label>
          <label class="field">
            <span>给自己的戒律（导师会据此提醒你）</span>
            <input v-model="planGuardrail" type="text" class="input" placeholder="如：午后不刷短视频，23:30 前合盖休息" />
          </label>
          <div class="form-actions">
            <button type="button" class="btn btn-ghost btn-sm" @click="editingPlan = false">取消</button>
            <button type="submit" class="btn btn-primary btn-sm" :disabled="saving">保存</button>
          </div>
        </form>
      </section>

      <!-- Subtasks Section -->
      <section class="tasks-section">
        <div class="sec-head">
          <h2 class="sec-title">拆解的子任务</h2>
          <button type="button" class="btn btn-primary btn-sm" @click="addingTask = !addingTask">
            {{ addingTask ? '收起' : '+ 添加子任务' }}
          </button>
        </div>

        <form v-if="addingTask" class="app-card add-task-card" @submit.prevent="addTask" @keydown.esc="addingTask = false">
          <label class="field">
            <span>子任务名称</span>
            <input v-model="taskTitle" type="text" class="input" placeholder="如：分布式论文精读、晚间 5km 跑步" />
          </label>
          <div class="two-col">
            <label class="field">
              <span>每日目标（分钟）</span>
              <input v-model.number="taskTargetMin" type="number" min="5" max="720" class="input tabular" />
            </label>
            <label class="field">
              <span>自动归类关键词（可选）</span>
              <input v-model="taskPattern" type="text" class="input" placeholder="命中窗口名自动计入此任务" />
            </label>
          </div>
          <div class="form-actions">
            <button type="button" class="btn btn-ghost btn-sm" @click="addingTask = false">取消</button>
            <button type="submit" class="btn btn-primary btn-sm" :disabled="saving">添加</button>
          </div>
        </form>

        <div v-if="!planData?.tasks.length && !addingTask" class="app-card empty-state">
          <strong>还没有拆解子任务</strong>
          <p class="muted">把阶段目标拆成 2–3 个具体事项，时间轴上的记录就能自动汇总到进度里。</p>
        </div>

        <div v-else class="task-cards">
          <article v-for="t in planData?.tasks" :key="t.id" class="app-card task-card" :class="{ done: t.status === 'done' }">
            <div class="task-top">
              <div class="task-id-group">
                <span class="code-pill">{{ t.code }}</span>
                <strong class="task-name">{{ t.title }}</strong>
              </div>
              <div class="task-right tabular">
                <strong>{{ formatDurationShort(t.todayMs) }}</strong>
                <span class="muted"> / {{ formatDurationShort(t.targetDailyMin * 60_000) }}</span>
              </div>
            </div>

            <div class="progress-track" aria-hidden="true">
              <div class="progress-fill" :style="{ width: `${taskPct(t)}%` }"></div>
            </div>

            <div class="task-foot">
              <span class="muted tabular">
                近 7 天累计 {{ formatDurationShort(t.weekMs) }}
                <template v-if="t.matchPattern"> · 自动匹配「{{ t.matchPattern }}」</template>
              </span>
              <div class="task-btns">
                <button type="button" class="btn btn-ghost btn-sm" @click="toggleDone(t)">
                  {{ t.status === 'done' ? '重新激活' : '标为完成' }}
                </button>
                <button type="button" class="btn btn-ghost btn-sm text-danger" @click="removeTask(t)">删除</button>
              </div>
            </div>
          </article>
        </div>
      </section>
    </template>
  </div>
</template>

<style scoped>
.plan-page {
  display: flex;
  flex-direction: column;
  gap: 24px;
}

.goal-hero {
  background: var(--hero-bg);
  padding: 24px;
}

.goal-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.goal-label {
  font-size: 13px;
  font-weight: 600;
  color: var(--ink-muted);
}

.goal-title {
  margin: 10px 0 0;
  font-size: 22px;
  font-weight: 800;
  letter-spacing: -0.02em;
  line-height: 1.3;
}

.goal-guardrail {
  margin: 8px 0 0;
  font-size: 14px;
  color: var(--ink-secondary);
}

.goal-stats {
  margin-top: 20px;
  padding-top: 16px;
  border-top: 1px solid var(--border);
  display: flex;
  gap: 28px;
  flex-wrap: wrap;
}

.g-stat {
  display: flex;
  flex-direction: column;
  gap: 2px;
  font-size: 12.5px;
}

.g-stat strong {
  font-size: 18px;
  font-weight: 700;
}

.sec-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.sec-title {
  margin: 0;
  font-size: 17px;
  font-weight: 700;
}

.goal-form,
.add-task-card {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.add-task-card {
  padding: 18px;
  margin-bottom: 12px;
}

.two-col {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 10px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 5px;
  font-size: 13px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.form-actions {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
}

.task-cards {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.task-card {
  padding: 18px 20px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.task-card.done {
  opacity: 0.65;
}

.task-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.task-id-group {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.code-pill {
  padding: 3px 9px;
  border-radius: var(--radius-pill);
  background: var(--accent-soft);
  color: var(--accent-text);
  font-size: 12px;
  font-weight: 700;
}

.task-name {
  font-size: 15.5px;
  font-weight: 600;
}

.task-right {
  font-size: 14px;
  white-space: nowrap;
}

.progress-track {
  height: 8px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  overflow: hidden;
}

.progress-fill {
  height: 100%;
  border-radius: var(--radius-pill);
  background: var(--accent);
  transition: width 240ms ease;
}

.task-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
  font-size: 12.5px;
}

.task-btns {
  display: inline-flex;
  gap: 4px;
}

@media (max-width: 640px) {
  .two-col {
    grid-template-columns: 1fr;
  }
}
</style>
