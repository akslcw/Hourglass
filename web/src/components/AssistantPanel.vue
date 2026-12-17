<script setup lang="ts">
import { nextTick, ref, watch } from 'vue'
import { api, errorMessage } from '../api'
import type { ChatMessage, Review } from '../api/types'
import { categoryName } from '../categories'
import { formatClock } from '../lib/format'
import { markReachable, markUnreachable, showToast } from '../composables/useAppState'
import SafeMarkdown from './SafeMarkdown.vue'

const props = defineProps<{
  date: string
}>()

const emit = defineEmits<{
  timelineChanged: []
}>()

const activeTab = ref<'review' | 'chat'>('review')

// Review state
const review = ref<Review | null>(null)
const reviewLoading = ref(false)
const reviewGenerating = ref(false)
const reviewError = ref<string | null>(null)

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
  (d) => {
    void loadReview(d)
  },
  { immediate: true },
)

// Chat + Quick Note state (in-memory)
interface ChatBubble extends ChatMessage {
  model?: string
}

const messages = ref<ChatBubble[]>([])
const chatInput = ref('')
const chatSending = ref(false)
const chatListEl = ref<HTMLElement | null>(null)

const noteInput = ref('')
const noteSending = ref(false)

const STARTER_PROMPTS = [
  '今天时间主要花在哪了？',
  '这周我的作息规律吗？',
  '给我一点明天的专注建议',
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
  messages.value.push({ role: 'user', content })
  await scrollChatBottom()

  chatSending.value = true
  try {
    const payload: ChatMessage[] = messages.value.map((m) => ({ role: m.role, content: m.content }))
    const res = await api.chat(payload)
    markReachable()
    messages.value.push({ role: 'assistant', content: res.reply, model: res.model })
    await scrollChatBottom()
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    chatSending.value = false
  }
}

async function submitQuickNote() {
  const text = noteInput.value.trim()
  if (!text || noteSending.value) return
  noteSending.value = true
  try {
    const res = await api.note(text)
    markReachable()
    noteInput.value = ''
    const cat = categoryName(res.entry.category)
    showToast(`随手记已记录：${cat} · ${res.entry.title}`, 'ok')
    emit('timelineChanged')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    noteSending.value = false
  }
}

function modelLabel(model?: string): string {
  if (!model || model === 'template') return '模板'
  return model
}
</script>

<template>
  <section class="assistant-panel card" aria-label="生活助理">
    <div class="panel-tabs" role="tablist">
      <button
        type="button"
        role="tab"
        class="tab-btn"
        :class="{ active: activeTab === 'review' }"
        :aria-selected="activeTab === 'review'"
        @click="activeTab = 'review'"
      >
        今日复盘
      </button>
      <button
        type="button"
        role="tab"
        class="tab-btn"
        :class="{ active: activeTab === 'chat' }"
        :aria-selected="activeTab === 'chat'"
        @click="activeTab = 'chat'"
      >
        聊聊
      </button>
    </div>

    <!-- Tab: Review -->
    <div v-if="activeTab === 'review'" class="tab-body review-body" role="tabpanel">
      <div v-if="reviewLoading" class="review-empty muted">正在读取复盘…</div>

      <div v-else-if="reviewError && !review" class="review-empty">
        <p class="muted">{{ reviewError }}</p>
        <button type="button" class="btn btn-sm" @click="loadReview(date)">重试</button>
      </div>

      <div v-else-if="!review" class="review-empty">
        <div class="empty-title">这一天还没有复盘</div>
        <p class="muted">基于当天的活动与生活记录，生成一份安静清晰的小结。</p>
        <button type="button" class="btn btn-primary" :disabled="reviewGenerating" @click="generateReview">
          {{ reviewGenerating ? '生成中…' : '生成复盘' }}
        </button>
      </div>

      <div v-else class="review-content">
        <div class="review-meta">
          <div class="review-badges">
            <span class="pill" :class="{ 'pill-template': review.model === 'template' }">
              {{ modelLabel(review.model) }}
            </span>
            <span class="faint tabular meta-time">生成于 {{ formatClock(review.createdAt) }}</span>
          </div>
          <button type="button" class="btn btn-ghost btn-sm" :disabled="reviewGenerating" @click="generateReview">
            {{ reviewGenerating ? '生成中…' : '重新生成' }}
          </button>
        </div>

        <div class="review-md">
          <SafeMarkdown :content="review.content" />
        </div>
      </div>
    </div>

    <!-- Tab: Chat + Quick Note -->
    <div v-else class="tab-body chat-body" role="tabpanel">
      <form class="quick-note-box" @submit.prevent="submitQuickNote">
        <label class="sr-only" for="quick-note-input">随手记</label>
        <input
          id="quick-note-input"
          v-model="noteInput"
          type="text"
          class="input note-input"
          placeholder="随手记：如「刚去跑了半小时步」「和朋友吃晚饭」"
          :disabled="noteSending"
        />
        <button type="submit" class="btn btn-sm" :disabled="noteSending || !noteInput.trim()">
          {{ noteSending ? '记录中…' : '随手记' }}
        </button>
      </form>

      <div ref="chatListEl" class="chat-messages">
        <div v-if="!messages.length" class="chat-empty">
          <p class="muted">可以问问我你这周的时间分布、作息习惯，或者聊聊今天的感受。</p>
          <div class="starter-list">
            <button
              v-for="p in STARTER_PROMPTS"
              :key="p"
              type="button"
              class="starter-chip"
              @click="sendChat(p)"
            >
              {{ p }}
            </button>
          </div>
        </div>

        <div v-for="(m, idx) in messages" :key="idx" class="bubble-row" :class="`role-${m.role}`">
          <div class="bubble">
            <SafeMarkdown v-if="m.role === 'assistant'" :content="m.content" />
            <div v-else class="user-text">{{ m.content }}</div>
            <div v-if="m.role === 'assistant' && m.model" class="bubble-meta">
              <span class="pill">{{ modelLabel(m.model) }}</span>
            </div>
          </div>
        </div>

        <div v-if="chatSending" class="bubble-row role-assistant">
          <div class="bubble muted">正在思考…</div>
        </div>
      </div>

      <form class="chat-composer" @submit.prevent="sendChat()">
        <label class="sr-only" for="chat-input">和助理聊聊</label>
        <input
          id="chat-input"
          v-model="chatInput"
          type="text"
          class="input"
          placeholder="问问今天或这周的时间…"
          :disabled="chatSending"
        />
        <button type="submit" class="btn btn-primary" :disabled="chatSending || !chatInput.trim()">发送</button>
      </form>
    </div>
  </section>
</template>

<style scoped>
.assistant-panel {
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.panel-tabs {
  display: grid;
  grid-template-columns: 1fr 1fr;
  padding: 6px;
  gap: 6px;
  border-bottom: 1px solid var(--border);
  background: var(--surface-subtle);
}

.tab-btn {
  padding: 7px 10px;
  border: 0;
  border-radius: 9px;
  background: transparent;
  font-size: 13.5px;
  font-weight: 600;
  color: var(--ink-secondary);
  transition: background-color 0.15s ease, color 0.15s ease;
}

.tab-btn:hover {
  color: var(--ink);
}

.tab-btn.active {
  background: var(--surface);
  color: var(--ink);
  box-shadow: var(--shadow-sm);
}

.tab-body {
  padding: 16px;
}

.review-empty {
  text-align: center;
  padding: 28px 12px;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 10px;
}

.empty-title {
  font-size: 15px;
  font-weight: 600;
  color: var(--ink);
}

.review-empty p {
  margin: 0;
  font-size: 13px;
  max-width: 260px;
}

.review-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  margin-bottom: 12px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--border);
}

.review-badges {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.pill-template {
  background: var(--accent-soft);
  color: var(--accent);
}

.meta-time {
  font-size: 12px;
}

.chat-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.quick-note-box {
  display: flex;
  gap: 7px;
  padding: 8px;
  border-radius: var(--radius-md);
  background: var(--surface-life);
  border: 1px solid var(--border-life);
}

.note-input {
  flex: 1;
  min-width: 0;
  padding: 6px 9px;
  font-size: 13px;
}

.chat-messages {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-height: 220px;
  max-height: 400px;
  overflow-y: auto;
  padding-right: 2px;
}

.chat-empty {
  padding: 16px 4px;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.chat-empty p {
  margin: 0;
  font-size: 13px;
}

.starter-list {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.starter-chip {
  padding: 5px 10px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border);
  background: var(--surface-subtle);
  font-size: 12.5px;
  color: var(--ink-secondary);
  text-align: left;
  transition: border-color 0.14s ease, color 0.14s ease;
}

.starter-chip:hover {
  border-color: var(--accent);
  color: var(--ink);
}

.bubble-row {
  display: flex;
}

.role-user {
  justify-content: flex-end;
}

.role-assistant {
  justify-content: flex-start;
}

.bubble {
  max-width: 90%;
  padding: 9px 12px;
  border-radius: 12px;
  font-size: 13.5px;
}

.role-user .bubble {
  background: var(--accent);
  color: #fff;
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

.bubble-meta {
  margin-top: 6px;
  display: flex;
  justify-content: flex-end;
}

.chat-composer {
  display: flex;
  gap: 7px;
  padding-top: 8px;
  border-top: 1px solid var(--border);
}

.chat-composer .input {
  flex: 1;
  min-width: 0;
}
</style>
