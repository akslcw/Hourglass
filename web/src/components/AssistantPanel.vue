<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { RouterLink } from 'vue-router'
import { api, errorMessage } from '../api'
import type { ChatMessage, PlanResponse, Review, Timeline } from '../api/types'
import { todayKey } from '../lib/date'
import { formatClock, formatDurationShort } from '../lib/format'
import { markReachable, markUnreachable, showToast, useAppState } from '../composables/useAppState'
import SafeMarkdown from './SafeMarkdown.vue'

const props = defineProps<{
  date: string
  planData?: PlanResponse | null
  timeline?: Timeline | null
}>()

const emit = defineEmits<{ close: [] }>()

const { chatHistory } = useAppState()
const activeTab = ref<'review' | 'chat'>('review')

const review = ref<Review | null>(null)
const reviewLoading = ref(false)
const reviewGenerating = ref(false)
const reviewError = ref<string | null>(null)

const isToday = computed(() => props.date === todayKey())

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
    showToast('已生成复盘', 'ok')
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
  (d) => void loadReview(d),
  { immediate: true },
)

const chatInput = ref('')
const chatSending = ref(false)
const lastFailed = ref<string | null>(null)
const chatListEl = ref<HTMLElement | null>(null)

const STARTER_PROMPTS = [
  '对照阶段计划，我今天哪里偏航了？',
  '最近一周我的作息有变晚吗？',
  '给我接下来 2 小时的行动建议',
]

async function scrollChatBottom() {
  await nextTick()
  if (chatListEl.value) chatListEl.value.scrollTop = chatListEl.value.scrollHeight
}

async function sendChat(text?: string) {
  const content = (text ?? chatInput.value).trim()
  if (!content || chatSending.value) return
  chatInput.value = ''
  lastFailed.value = null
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
    chatHistory.value.pop()
    chatInput.value = content
    lastFailed.value = errorMessage(e)
    showToast(errorMessage(e), 'error')
  } finally {
    chatSending.value = false
  }
}

function modelLabel(model?: string): string {
  return !model || model === 'template' ? '离线模板' : model
}
</script>

<template>
  <section class="mentor-sheet" aria-label="导师复盘与对话">
    <header class="sheet-head">
      <div class="sheet-tabs" role="tablist">
        <button
          type="button"
          role="tab"
          class="sheet-tab"
          :class="{ active: activeTab === 'review' }"
          :aria-selected="activeTab === 'review'"
          @click="activeTab = 'review'"
        >
          {{ isToday ? '今日复盘' : '当日复盘' }}
        </button>
        <button
          type="button"
          role="tab"
          class="sheet-tab"
          :class="{ active: activeTab === 'chat' }"
          :aria-selected="activeTab === 'chat'"
          @click="activeTab = 'chat'"
        >
          聊聊
        </button>
      </div>

      <button type="button" class="close-btn" aria-label="收起导师面板" @click="emit('close')">
        <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
          <path d="M4 4l8 8M12 4l-8 8" stroke-linecap="round" />
        </svg>
      </button>
    </header>

    <!-- Tab 1: Review -->
    <div v-show="activeTab === 'review'" class="sheet-body" role="tabpanel">
      <div v-if="reviewLoading" class="sheet-empty muted">正在加载…</div>

      <div v-else-if="reviewError && !review" class="sheet-empty">
        <p class="text-danger">{{ reviewError }}</p>
        <button type="button" class="btn btn-soft btn-sm" @click="loadReview(date)">重试</button>
      </div>

      <div v-else-if="!review" class="sheet-empty">
        <div class="empty-title">{{ isToday ? '准备好复盘今天了吗？' : '这一天还没有复盘' }}</div>
        <p class="muted">
          结合你的时间流与阶段计划（今日推进 {{ formatDurationShort(planData?.todayInvestedMs ?? 0) }}），生成一份清醒、直指要害的复盘。
        </p>
        <button type="button" class="btn btn-primary" :disabled="reviewGenerating" @click="generateReview">
          {{ reviewGenerating ? '生成中…' : '生成导师复盘' }}
        </button>
        <RouterLink to="/settings" class="setup-link" @click="emit('close')">配置 AI 模型 →</RouterLink>
      </div>

      <div v-else class="review-wrap">
        <div class="review-meta">
          <span class="meta-pill">{{ modelLabel(review.model) }} · {{ formatClock(review.createdAt) }}</span>
          <button type="button" class="btn btn-ghost btn-sm" :disabled="reviewGenerating" @click="generateReview">
            {{ reviewGenerating ? '生成中…' : '重新生成' }}
          </button>
        </div>
        <SafeMarkdown :content="review.content" />
      </div>
    </div>

    <!-- Tab 2: Chat -->
    <div v-show="activeTab === 'chat'" class="sheet-body chat-pane" role="tabpanel">
      <div ref="chatListEl" class="chat-scroll">
        <div v-if="!chatHistory.length" class="chat-welcome">
          <p class="muted">随时问我你的时间分布、作息变化，或让我在偏航时拉你一把。</p>
          <div class="starters">
            <button v-for="p in STARTER_PROMPTS" :key="p" type="button" class="starter-pill" @click="sendChat(p)">
              {{ p }}
            </button>
          </div>
        </div>

        <div v-for="(m, idx) in chatHistory" :key="idx" class="bubble-row" :class="`role-${m.role}`">
          <div class="bubble">
            <SafeMarkdown v-if="m.role === 'assistant'" :content="m.content" />
            <div v-else class="user-text">{{ m.content }}</div>
          </div>
        </div>

        <div v-if="chatSending" class="bubble-row role-assistant">
          <div class="bubble muted">思考中…</div>
        </div>
      </div>

      <div v-if="lastFailed" class="chat-err">
        <span>{{ lastFailed }}</span>
        <button type="button" class="btn btn-soft btn-sm" @click="sendChat()">重试</button>
      </div>

      <form class="chat-bar" @submit.prevent="sendChat()">
        <label class="sr-only" for="mentor-chat-input">向导师提问</label>
        <input
          id="mentor-chat-input"
          v-model="chatInput"
          type="text"
          class="input chat-input"
          placeholder="问问导师…"
          :disabled="chatSending"
        />
        <button type="submit" class="btn btn-primary" :disabled="chatSending || !chatInput.trim()">发送</button>
      </form>
    </div>
  </section>
</template>

<style scoped>
.mentor-sheet {
  display: flex;
  flex-direction: column;
  height: 100%;
  background: var(--surface);
  border: 1px solid var(--border-strong);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-float);
  overflow: hidden;
}

.sheet-head {
  padding: 12px 14px;
  border-bottom: 1px solid var(--border);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.sheet-tabs {
  display: inline-flex;
  padding: 3px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
}

.sheet-tab {
  min-height: 32px;
  padding: 0 14px;
  border: 0;
  border-radius: var(--radius-pill);
  background: transparent;
  font-size: 13px;
  font-weight: 600;
  color: var(--ink-muted);
}

.sheet-tab.active {
  background: var(--surface);
  color: var(--ink);
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08);
}

.close-btn {
  width: 34px;
  height: 34px;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: var(--ink-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.close-btn:hover {
  background: var(--surface-subtle);
  color: var(--ink);
}

.close-btn svg {
  width: 15px;
  height: 15px;
}

.sheet-body {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  padding: 18px;
}

.sheet-empty {
  padding: 28px 10px;
  text-align: center;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 12px;
}

.empty-title {
  font-size: 16px;
  font-weight: 700;
  color: var(--ink);
}

.sheet-empty p {
  margin: 0;
  font-size: 13.5px;
  max-width: 280px;
}

.setup-link {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--accent-text);
}

.review-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 12px;
}

.meta-pill {
  font-size: 12px;
  font-weight: 600;
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  color: var(--ink-muted);
}

.chat-pane {
  display: flex;
  flex-direction: column;
  gap: 12px;
  padding: 14px;
  overflow: hidden;
}

.chat-scroll {
  flex: 1;
  min-height: 0;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.chat-welcome p {
  margin: 0 0 12px;
  font-size: 13.5px;
}

.starters {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.starter-pill {
  text-align: left;
  padding: 10px 14px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--border);
  background: var(--surface-subtle);
  font-size: 13px;
  font-weight: 500;
  color: var(--ink);
}

.starter-pill:hover {
  background: var(--surface-hover);
}

.bubble-row {
  display: flex;
}

.role-user {
  justify-content: flex-end;
}

.bubble {
  max-width: 88%;
  padding: 10px 14px;
  border-radius: 16px;
  font-size: 13.5px;
}

.role-user .bubble {
  background: var(--accent);
  color: #ffffff;
  border-bottom-right-radius: 4px;
}

.role-assistant .bubble {
  background: var(--surface-subtle);
  color: var(--ink);
  border-bottom-left-radius: 4px;
}

.user-text {
  white-space: pre-wrap;
  word-break: break-word;
}

.chat-err {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 8px 12px;
  border-radius: var(--radius-sm);
  background: var(--danger-soft);
  color: var(--danger-text);
  font-size: 12.5px;
}

.chat-bar {
  display: flex;
  gap: 8px;
}

.chat-input {
  flex: 1;
  border-radius: var(--radius-pill);
}
</style>
