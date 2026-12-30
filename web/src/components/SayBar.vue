<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { api, errorMessage } from '../api'
import type { OrbitScope, SayIntent } from '../api/types'
import { useAppState } from '../composables/useAppState'
import SafeMarkdown from './SafeMarkdown.vue'

const props = defineProps<{
  date: string
  prefill?: string
  inline?: boolean
  scope?: OrbitScope
}>()

const emit = defineEmits<{
  committed: []
  museSent: []
}>()

const { showToast } = useAppState()

const text = ref('')
const manualIntent = ref<Exclude<SayIntent, 'auto'> | null>(null)
const menuOpen = ref(false)
const busy = ref(false)
const inputEl = ref<HTMLInputElement | null>(null)

const replyOpen = ref(false)
const replyQuestion = ref('')
const replyContent = ref('')
const replyModel = ref('')

const INTENTS: { key: Exclude<SayIntent, 'auto'>; label: string; hint: string }[] = [
  { key: 'muse', label: '@Muse', hint: '直达 Muse 收件箱，30 秒内唤醒亲自重排' },
  { key: 'todo', label: '待办', hint: '放进待办池，由 Muse 排进空闲时间' },
  { key: 'change', label: '变动', hint: '进入变动板，秒出重排草案' },
  { key: 'note', label: '补记', hint: '写入今日生活记录' },
  { key: 'block', label: '加格', hint: '直接加到今天日程' },
  { key: 'ask', label: '提问', hint: '让导师结合真实数据回答' },
]

function detectIntent(raw: string): Exclude<SayIntent, 'auto'> {
  const t = raw.trim()
  if (!t) return 'note'
  if (/^(@muse|muse[:：\s]|找\s*muse|喊\s*muse)/i.test(t)) return 'muse'
  if (/^(待办|代办|记得|别忘了|todo)/i.test(t)) return 'todo'
  if (/^(加一格|加格|补一格|排一格|新增推进格|加个任务)/.test(t)) return 'block'
  if (/[?？]/.test(t) || /(够吗|怎么样|怎么办|怎么排|帮我分析|给我建议|复盘一下|进度如何|为什么)/.test(t)) {
    return 'ask'
  }
  if (
    /\d{1,2}\s*[号日]/.test(t) ||
    /(明天|后天|下周|跨年|推迟|顺延|延期|延后|取消|跳过|暂停|重排|重新安排|匀一下|挪到|挪一下|改计划|改天|改期|调一下|调整|换到|帮我排|缓不过来|有事|请假|报备|不学了|不做了|学不动|休息|放假|没空|太累|状态不好|周[一二三四五六日天])/.test(t)
  ) {
    return 'change'
  }
  return 'note'
}

const activeIntent = computed<Exclude<SayIntent, 'auto'>>(() => manualIntent.value ?? detectIntent(text.value))
const activeIntentLabel = computed(() => INTENTS.find((i) => i.key === activeIntent.value)?.label ?? '补记')

function selectIntent(k: Exclude<SayIntent, 'auto'>) {
  manualIntent.value = k
  menuOpen.value = false
  inputEl.value?.focus()
}

async function submit() {
  const val = text.value.trim()
  if (!val || busy.value) return
  const chosen: SayIntent = manualIntent.value ?? 'auto'
  busy.value = true
  menuOpen.value = false
  try {
    const res = await api.say({
      text: val,
      intent: chosen,
      scope: props.scope ?? 'today',
      date: props.date,
    })
    text.value = ''
    manualIntent.value = null
    if (res.reply) {
      replyQuestion.value = val
      replyContent.value = res.reply
      replyModel.value = res.model || ''
      replyOpen.value = true
    }
    if (res.intent === 'muse' || (res.intent === 'change' && !res.proposal)) {
      emit('museSent')
    }
    if (res.intent !== 'ask' || res.proposal || res.block || res.entry) {
      if (res.message && (!res.reply || res.proposal || res.block || res.entry)) {
        showToast(res.message, 'ok')
      }
      emit('committed')
    }
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    busy.value = false
  }
}

function focusWith(seed = '', intent?: Exclude<SayIntent, 'auto'>) {
  if (seed) text.value = seed
  if (intent) manualIntent.value = intent
  nextTick(() => inputEl.value?.focus())
}

defineExpose({ focusWith })
</script>

<template>
  <div class="say-dock" :class="{ 'is-inline': inline }">
    <!-- Single Global Input Bar -->
    <form class="say-bar" @submit.prevent="submit">
      <button
        type="button"
        class="muse-quick-btn"
        :class="{ 'is-on': activeIntent === 'muse' }"
        title="切换 @Muse 调度模式"
        @click="manualIntent = manualIntent === 'muse' ? null : 'muse'; inputEl?.focus()"
      >
        @Muse
      </button>

      <button
        v-if="(text.trim() || manualIntent) && activeIntent !== 'muse'"
        type="button"
        class="intent-pill"
        :class="`intent-${activeIntent}`"
        :aria-expanded="menuOpen"
        title="点击切换识别类型"
        @click="menuOpen = !menuOpen"
      >
        <span>{{ activeIntentLabel }}</span>
        <svg viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.6" aria-hidden="true">
          <path d="M3 4.5L6 7.5L9 4.5" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
      </button>

      <input
        id="top-quick-capture-input"
        ref="inputEl"
        v-model="text"
        type="text"
        class="say-input"
        placeholder="随手记一笔线下事，或直接对导师说…"
        :disabled="busy"
        @keydown.esc="menuOpen = false"
      />

      <button
        type="submit"
        class="say-send"
        :disabled="busy || !text.trim()"
        aria-label="发送"
      >
        <svg v-if="!busy" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.3" aria-hidden="true">
          <path d="M12 19V5M5 12l7-7 7 7" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
        <span v-else class="say-spinner" aria-hidden="true"></span>
      </button>
    </form>

    <!-- Intent Switcher Popover -->
    <div v-if="menuOpen" class="intent-menu app-card" role="menu">
      <button
        v-for="item in INTENTS"
        :key="item.key"
        type="button"
        class="intent-option"
        :class="{ 'is-active': activeIntent === item.key }"
        @click="selectIntent(item.key)"
      >
        <span class="intent-opt-label">{{ item.label }}</span>
        <span class="intent-opt-hint muted">{{ item.hint }}</span>
      </button>
    </div>

    <!-- Inline Mentor Answer Sheet -->
    <div v-if="replyOpen" class="reply-sheet app-card" role="dialog" aria-label="导师回复">
      <div class="reply-head">
        <span class="reply-q">{{ replyQuestion }}</span>
        <button type="button" class="reply-close" aria-label="关闭回复" @click="replyOpen = false">
          <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
            <path d="M4 4l8 8M12 4l-8 8" stroke-linecap="round" />
          </svg>
        </button>
      </div>
      <div class="reply-body">
        <SafeMarkdown :content="replyContent" />
      </div>
      <div v-if="replyModel" class="reply-foot muted">{{ replyModel }}</div>
    </div>
  </div>
</template>

<style scoped>
.say-dock {
  position: relative;
  width: 100%;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.say-bar {
  display: flex;
  align-items: center;
  gap: 8px;
  height: 50px;
  padding: 0 8px 0 16px;
  border-radius: var(--radius-md);
  background: var(--surface);
  border: 1px solid var(--border-strong);
  box-shadow: var(--shadow-card);
  transition: border-color 160ms ease, box-shadow 160ms ease;
}

.say-bar:focus-within {
  border-color: var(--accent);
  box-shadow: 0 0 0 3px var(--accent-soft);
}

.muse-quick-btn {
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border);
  background: var(--surface-subtle);
  color: var(--ink-muted);
  font-size: 11.5px;
  font-weight: 700;
  white-space: nowrap;
  flex-shrink: 0;
  transition: background-color 140ms ease, color 140ms ease, border-color 140ms ease;
}

.muse-quick-btn.is-on {
  background: var(--accent-soft);
  border-color: var(--accent-border);
  color: var(--accent-text);
}

.intent-pill {
  display: inline-flex;
  align-items: center;
  gap: 3px;
  padding: 4px 9px;
  border-radius: var(--radius-pill);
  border: 1px solid transparent;
  font-size: 11.5px;
  font-weight: 700;
  white-space: nowrap;
  flex-shrink: 0;
  background: var(--surface-subtle);
  color: var(--ink);
}

.intent-pill.intent-change {
  background: var(--accent-soft);
  color: var(--accent-text);
}

.intent-pill.intent-block {
  background: var(--ok-soft);
  color: var(--ok-text);
}

.intent-pill.intent-ask {
  background: var(--warn-soft);
  color: var(--warn-text);
}

.intent-pill svg {
  width: 11px;
  height: 11px;
}

.say-input {
  flex: 1;
  min-width: 0;
  border: 0;
  background: transparent;
  padding: 6px 2px;
  font-size: 14px;
  color: var(--ink);
}

.say-input:focus {
  outline: none;
}

.say-input::placeholder {
  color: var(--ink-faint);
}

.say-send {
  width: 34px;
  height: 34px;
  border-radius: 9px;
  border: 0;
  background: var(--btn-primary-bg);
  color: var(--btn-primary-ink);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
  transition: transform 140ms var(--ease-spring), opacity 140ms ease;
}

.say-send:active:not(:disabled) {
  transform: scale(0.94);
}

.say-send svg {
  width: 15px;
  height: 15px;
}

.say-spinner {
  width: 13px;
  height: 13px;
  border-radius: 50%;
  border: 2px solid currentColor;
  border-top-color: transparent;
  animation: spin 700ms linear infinite;
}

.intent-menu {
  padding: 6px;
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 4px;
  box-shadow: var(--shadow-menu);
}

.intent-option {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  border: 1px solid transparent;
  background: transparent;
  text-align: left;
  transition: background-color 140ms ease;
}

.intent-option:hover {
  background: var(--surface-subtle);
}

.intent-option.is-active {
  background: var(--accent-soft);
  border-color: var(--accent-border);
}

.intent-opt-label {
  font-size: 12.5px;
  font-weight: 700;
  color: var(--ink);
}

.intent-opt-hint {
  font-size: 11px;
}

.reply-sheet {
  padding: 14px 16px;
  max-height: 46vh;
  overflow-y: auto;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.reply-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 10px;
}

.reply-q {
  font-size: 13px;
  font-weight: 700;
  color: var(--ink);
}

.reply-close {
  width: 24px;
  height: 24px;
  border-radius: 50%;
  border: 0;
  background: var(--surface-subtle);
  color: var(--ink-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.reply-close svg {
  width: 12px;
  height: 12px;
}

.reply-body {
  font-size: 13.5px;
  line-height: 1.6;
}

.reply-foot {
  font-size: 11px;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}
</style>
