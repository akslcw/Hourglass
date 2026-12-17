<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { api, errorMessage } from '../api'
import type { ChatMessage, PlanResponse, Review, Timeline } from '../api/types'
import { formatDateLabel, todayKey } from '../lib/date'
import { formatClock, formatDurationShort } from '../lib/format'
import { markReachable, markUnreachable, showToast, useAppState } from '../composables/useAppState'
import SafeMarkdown from './SafeMarkdown.vue'

const props = defineProps<{
  date: string
  planData?: PlanResponse | null
  timeline?: Timeline | null
}>()

const { chatHistory } = useAppState()

const activeTab = ref<'review' | 'chat'>('review')

// Review state
const review = ref<Review | null>(null)
const reviewLoading = ref(false)
const reviewGenerating = ref(false)
const reviewError = ref<string | null>(null)

const isToday = computed(() => props.date === todayKey())
const reviewTabTitle = computed(() => (isToday.value ? '今日导师复盘' : '当日复盘'))
const dateHeading = computed(() => (isToday.value ? '今日实时对账' : `${formatDateLabel(props.date)} 对账`))

async function loadReview(date: string) {
  reviewLoading.value = true
  reviewError.value = null
  try {
    review.value = await api.review(date)
    markReachable()
  } catch (e) {
    markUnreachable(e)
    reviewError.value = errorMessage(e)
  } finally {
    reviewLoading.value = false
  }
}

async function generateReview() {
  reviewGenerating.value = true
  reviewError.value = null
  try {
    review.value = await api.generateReview(props.date)
    markReachable()
    showToast('导师复盘已更新', 'ok')
  } catch (e) {
    markUnreachable(e)
    reviewError.value = errorMessage(e)
    showToast(errorMessage(e), 'error')
  } finally {
    reviewGenerating.value = false
  }
}

watch(
  () => props.date,
  (d) => {
    void loadReview(d)
  },
  { immediate: true },
)

// Chat state persisted in useAppState().chatHistory across mobile drawer collapse & route changes
const chatInput = ref('')
const chatSending = ref(false)
const lastFailedPrompt = ref<string | null>(null)
const chatListEl = ref<HTMLElement | null>(null)

const STARTER_PROMPTS = [
  '对照阶段计划，我今天哪里在逃避？',
  '近 7 天我的生理作息有变晚吗？',
  '给我接下来 2 小时的具体收敛指令',
]

async function scrollChatBottom() {
  await nextTick()
  if (chatListEl.value) {
    chatListEl.value.scrollTop = chatListEl.value.scrollHeight
  }
}

async function sendChat(text?: string) {
  const content = (text ?? chatInput.value).trim()
  if (!content || chatSending.value) return
  chatInput.value = ''
  lastFailedPrompt.value = null
  chatHistory.value.push({ role: 'user', content })
  await scrollChatBottom()

  chatSending.value = true
  try {
    const payload: ChatMessage[] = chatHistory.value.map((m) => ({ role: m.role, content: m.content }))
    const res = await api.chat(payload)
    markReachable()
    chatHistory.value.push({ role: 'assistant', content: res.reply, model: res.model })
    await scrollChatBottom()
  } catch (e) {
    markUnreachable(e)
    // Remove the unresponded user bubble & restore text so nothing is lost!
    chatHistory.value.pop()
    chatInput.value = content
    lastFailedPrompt.value = errorMessage(e)
    showToast(errorMessage(e), 'error')
  } finally {
    chatSending.value = false
  }
}

function clearChat() {
  chatHistory.value = []
  lastFailedPrompt.value = null
}

function modelLabel(model?: string): string {
  if (!model || model === 'template') return '规则模板'
  return model
}

const laggingTasks = computed(() =>
  (props.planData?.tasks ?? []).filter((t) => t.status === 'active' && t.todayMs < t.targetDailyMin * 60_000 * 0.6),
)
</script>

<template>
  <section class="mod assistant-mod" aria-label="导师对账与问答">
    <div class="mod-head">
      <div class="mod-head-left">
        <span class="mod-tag">导师</span>
        <h2 class="mod-title">阶段对账与问答</h2>
      </div>

      <div class="tab-switch" role="tablist">
        <button
          type="button"
          role="tab"
          class="tab-pill"
          :class="{ active: activeTab === 'review' }"
          :aria-selected="activeTab === 'review'"
          @click="activeTab = 'review'"
        >
          {{ reviewTabTitle }}
        </button>
        <button
          type="button"
          role="tab"
          class="tab-pill"
          :class="{ active: activeTab === 'chat' }"
          :aria-selected="activeTab === 'chat'"
          @click="activeTab = 'chat'"
        >
          问答
          <span v-if="chatHistory.length" class="chat-count tabular">{{ chatHistory.length }}</span>
        </button>
      </div>
    </div>

    <!-- Tab 1: Review (v-show keeps scroll & DOM state intact) -->
    <div v-show="activeTab === 'review'" class="review-pane" role="tabpanel">
      <div v-if="reviewLoading" class="state-box muted">正在读取复盘…</div>

      <div v-else-if="reviewError && !review" class="state-box">
        <p class="text-accent">{{ reviewError }}</p>
        <button type="button" class="btn btn-sm" @click="loadReview(date)">重试读取</button>
      </div>

      <!-- High-signal Live Brief as flush ruled sections (zero nested bordered boxes) -->
      <div v-else-if="!review" class="live-brief">
        <div class="brief-section">
          <div class="brief-head">
            <strong>{{ dateHeading }} · 待生成正式复盘</strong>
          </div>
          <ul class="brief-list tabular">
            <li>
              <span>计划推进：</span>
              <strong>{{ formatDurationShort(planData?.todayInvestedMs ?? 0) }}</strong>
              <span class="muted"> / 目标 {{ formatDurationShort(planData?.todayPlannedMs ?? 0) }}</span>
            </li>
            <li>
              <span>舒适圈偏航：</span>
              <strong :class="{ 'text-accent': (planData?.todayDriftMs ?? 0) >= 30 * 60_000 }">
                {{ formatDurationShort(planData?.todayDriftMs ?? 0) }}
              </strong>
              <span class="muted">（未绑定娱乐/社交）</span>
            </li>
            <li v-if="laggingTasks.length">
              <span>待攻坚子任务：</span>
              <strong>{{ laggingTasks.map((t) => `[${t.code}] ${t.title}`).join('、') }}</strong>
            </li>
          </ul>

          <button type="button" class="btn btn-primary full-btn" :disabled="reviewGenerating" @click="generateReview">
            {{ reviewGenerating ? '正在对账生成…' : '生成导师对账复盘' }}
          </button>
        </div>

        <div class="mode-explain">
          <span>
            未配置 API Key 时使用<strong>离线规则模板</strong>直出对账；接入模型后由 AI 导师深度点评。
          </span>
          <RouterLink to="/settings" class="cfg-link">配置模型 →</RouterLink>
        </div>
      </div>

      <div v-else class="review-content">
        <div class="review-toolbar">
          <div class="review-badges">
            <span class="tag-chip">{{ modelLabel(review.model) }}</span>
            <span class="muted tabular" style="font-size: 12px">生成于 {{ formatClock(review.createdAt) }}</span>
          </div>
          <button type="button" class="btn btn-sm" :disabled="reviewGenerating" @click="generateReview">
            {{ reviewGenerating ? '生成中…' : '重新对账' }}
          </button>
        </div>

        <div class="review-md">
          <SafeMarkdown :content="review.content" />
        </div>
      </div>
    </div>

    <!-- Tab 2: Persistent Mentor Q&A -->
    <div v-show="activeTab === 'chat'" class="panel-body chat-body" role="tabpanel">
      <div ref="chatListEl" class="chat-messages">
        <div v-if="!chatHistory.length" class="chat-empty">
          <p class="muted">基于近 7 天生理日统计与阶段计划子任务进度向导师提问：</p>
          <div class="starter-list">
            <button
              v-for="p in STARTER_PROMPTS"
              :key="p"
              type="button"
              class="starter-btn"
              @click="sendChat(p)"
            >
              {{ p }}
            </button>
          </div>
        </div>

        <div v-for="(m, idx) in chatHistory" :key="idx" class="msg-row" :class="`role-${m.role}`">
          <div class="msg-box">
            <div class="msg-role">
              <span>{{ m.role === 'user' ? '你' : '导师' }}</span>
              <span v-if="m.role === 'assistant' && m.model" class="muted">{{ modelLabel(m.model) }}</span>
            </div>
            <SafeMarkdown v-if="m.role === 'assistant'" :content="m.content" />
            <div v-else class="user-text">{{ m.content }}</div>
          </div>
        </div>

        <div v-if="chatSending" class="msg-row role-assistant">
          <div class="msg-box muted">正在核对近 7 天记录与计划进度…</div>
        </div>
      </div>

      <div v-if="lastFailedPrompt" class="chat-err">
        <span>发送失败：{{ lastFailedPrompt }}（输入内容已保留）</span>
        <button type="button" class="btn btn-sm" @click="sendChat()">重试</button>
      </div>

      <form class="chat-composer" @submit.prevent="sendChat()">
        <label class="sr-only" for="mentor-chat-input">向导师提问</label>
        <input
          id="mentor-chat-input"
          v-model="chatInput"
          type="text"
          class="input"
          placeholder="向导师提问计划执行或作息趋势…"
          :disabled="chatSending"
        />
        <button type="submit" class="btn btn-primary" :disabled="chatSending || !chatInput.trim()">发送</button>
        <button
          v-if="chatHistory.length"
          type="button"
          class="btn btn-ghost btn-sm"
          title="清空当前对话"
          @click="clearChat"
        >
          清空
        </button>
      </form>
    </div>
  </section>
</template>

<style scoped>
.assistant-mod {
  display: flex;
  flex-direction: column;
}

.tab-switch {
  display: inline-flex;
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-xs);
  overflow: hidden;
}

.tab-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  min-height: 22px;
  padding: 1px 8px;
  border: 0;
  background: var(--surface);
  font-size: 12px;
  font-weight: 700;
  color: var(--ink-secondary);
}

.tab-pill + .tab-pill {
  border-left: 1px solid var(--border-strong);
}

.tab-pill.active {
  background: var(--ink);
  color: var(--surface);
}

.chat-count {
  padding: 0 4px;
  background: var(--accent);
  color: #ffffff;
  font-size: 10.5px;
}

.review-pane {
  display: flex;
  flex-direction: column;
}

.panel-body,
.review-content {
  padding: 10px;
}

.state-box {
  padding: 16px 10px;
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
}

.live-brief {
  display: flex;
  flex-direction: column;
}

.brief-section {
  padding: 10px;
  background: var(--surface);
  border-bottom: 1px solid var(--border-subtle);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.brief-head {
  font-size: 13px;
  color: var(--ink);
}

.brief-list {
  margin: 0;
  padding-left: 16px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  font-size: 12.5px;
  color: var(--ink-secondary);
}

.full-btn {
  width: 100%;
  min-height: 32px;
}

.mode-explain {
  padding: 8px 10px;
  background: var(--surface-subtle);
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 12px;
  line-height: 1.45;
  color: var(--ink-muted);
}

.cfg-link {
  color: var(--accent-text);
  font-weight: 700;
  white-space: nowrap;
}

.cfg-link:hover {
  text-decoration: underline;
}

.review-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding-bottom: 8px;
  margin-bottom: 8px;
  border-bottom: 1px solid var(--border-subtle);
}

.review-badges {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.review-md {
  font-size: 13px;
  line-height: 1.6;
}

.chat-body {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.chat-messages {
  display: flex;
  flex-direction: column;
  gap: 8px;
  min-height: 210px;
  max-height: 440px;
  overflow-y: auto;
}

.chat-empty {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.chat-empty p {
  margin: 0;
  font-size: 12.5px;
}

.starter-list {
  display: flex;
  flex-direction: column;
  gap: 5px;
}

.starter-btn {
  text-align: left;
  padding: 6px 9px;
  border: 1px solid var(--border);
  border-radius: var(--radius-xs);
  background: var(--surface-subtle);
  font-size: 12px;
  font-weight: 600;
  color: var(--ink);
}

.starter-btn:hover {
  border-color: var(--ink);
  background: var(--surface-hover);
}

.msg-box {
  padding: 8px 10px;
  border: 1px solid var(--border);
  background: var(--surface-subtle);
  font-size: 12.5px;
  line-height: 1.55;
}

.role-user .msg-box {
  background: var(--surface);
  border-color: var(--ink);
}

.msg-role {
  display: flex;
  justify-content: space-between;
  font-size: 12px;
  font-weight: 800;
  margin-bottom: 3px;
  color: var(--ink-secondary);
}

.user-text {
  white-space: pre-wrap;
  word-break: break-word;
}

.chat-err {
  padding: 6px 8px;
  border: 1px solid var(--accent);
  background: var(--surface-drift);
  font-size: 12px;
  color: var(--ink);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.chat-composer {
  display: flex;
  gap: 5px;
  padding-top: 8px;
  border-top: 1px solid var(--border-subtle);
}

.chat-composer .input {
  flex: 1;
  min-width: 0;
}

@media (max-width: 768px) {
  .tab-pill {
    min-height: 44px;
    min-width: 44px;
    padding: 6px 12px;
  }

  .starter-btn {
    min-height: 44px;
  }
}
</style>
