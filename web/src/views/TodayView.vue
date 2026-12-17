<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { api, errorMessage } from '../api'
import type { Timeline } from '../api/types'
import { CATEGORIES, categoryName } from '../categories'
import { useAppState } from '../composables/useAppState'
import { useVisibilityPoll } from '../composables/useVisibilityPoll'
import { dayBounds, formatDateLabel, todayKey } from '../lib/date'
import { clockToMs } from '../lib/format'
import ActivityCard from '../components/ActivityCard.vue'
import AssistantPanel from '../components/AssistantPanel.vue'
import LifeCard from '../components/LifeCard.vue'
import OfflineCard from '../components/OfflineCard.vue'
import RhythmBar from '../components/RhythmBar.vue'

const { selectedDate, markReachable, markUnreachable, showToast } = useAppState()

const timeline = ref<Timeline | null>(null)
const loading = ref(true)
const error = ref<string | null>(null)
const mobileAssistantOpen = ref(false)

// Manual quick-add life entry form
const addingLife = ref(false)
const addBusy = ref(false)
const addCategory = ref('meal')
const addTitle = ref('')
const addStart = ref('12:00')
const addEnd = ref('12:30')
const addNote = ref('')

const sortedSegments = computed(() => {
  if (!timeline.value) return []
  return [...timeline.value.segments].sort((a, b) => a.startedAt - b.startedAt)
})

const isToday = computed(() => selectedDate.value === todayKey())

async function loadTimeline(date = selectedDate.value, silent = false) {
  if (!silent) loading.value = true
  error.value = null
  try {
    const data = await api.timeline(date)
    if (date === selectedDate.value) {
      timeline.value = data
    }
    markReachable()
  } catch (e) {
    markUnreachable(e)
    error.value = errorMessage(e)
  } finally {
    if (!silent) loading.value = false
  }
}

watch(
  selectedDate,
  (d) => {
    void loadTimeline(d, false)
  },
  { immediate: true },
)

// Refresh today's timeline every 60s only while tab is visible
useVisibilityPoll(
  () => {
    if (selectedDate.value === todayKey()) {
      return loadTimeline(selectedDate.value, true)
    }
  },
  60_000,
  false,
)

async function submitAddLife() {
  const [dayStart] = dayBounds(selectedDate.value)
  const startedAt = clockToMs(dayStart, addStart.value)
  const endedAt = clockToMs(dayStart, addEnd.value)
  if (startedAt === null || endedAt === null) {
    showToast('时间格式应为 HH:mm', 'error')
    return
  }
  if (endedAt <= startedAt) {
    showToast('结束时间必须晚于开始时间', 'error')
    return
  }
  addBusy.value = true
  try {
    const title = addTitle.value.trim() || categoryName(addCategory.value)
    await api.createLifeEntry({
      startedAt,
      endedAt,
      category: addCategory.value,
      title,
      note: addNote.value.trim(),
    })
    addTitle.value = ''
    addNote.value = ''
    addingLife.value = false
    showToast(`已记录「${title}」`, 'ok')
    await loadTimeline(selectedDate.value, true)
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    addBusy.value = false
  }
}
</script>

<template>
  <div class="today-layout">
    <!-- Mobile collapsible assistant toggle -->
    <div class="mobile-assistant-bar">
      <button
        type="button"
        class="btn mobile-toggle-btn"
        :aria-expanded="mobileAssistantOpen"
        @click="mobileAssistantOpen = !mobileAssistantOpen"
      >
        <span>生活助理 · 复盘 / 聊聊</span>
        <span class="muted">{{ mobileAssistantOpen ? '收起 ▲' : '展开 ▼' }}</span>
      </button>
      <div v-if="mobileAssistantOpen" class="mobile-assistant-drawer">
        <AssistantPanel :date="selectedDate" @timeline-changed="loadTimeline(selectedDate, true)" />
      </div>
    </div>

    <main class="timeline-col">
      <RhythmBar v-if="timeline" :timeline="timeline" />

      <div class="section-head">
        <div class="section-title-group">
          <h1 class="section-title">时间轴</h1>
          <span class="muted section-sub">
            {{ formatDateLabel(selectedDate) }}
            <template v-if="timeline"> · 共 {{ sortedSegments.length }} 段</template>
          </span>
        </div>

        <div class="section-actions">
          <button type="button" class="btn btn-sm" @click="addingLife = !addingLife">
            {{ addingLife ? '收起' : '+ 补记生活' }}
          </button>
          <button type="button" class="btn btn-ghost btn-sm" @click="loadTimeline(selectedDate, false)">刷新</button>
        </div>
      </div>

      <form v-if="addingLife" class="add-life-form card" @submit.prevent="submitAddLife">
        <div class="add-grid">
          <label class="field">
            <span class="field-label">分类</span>
            <select v-model="addCategory" class="select">
              <option v-for="c in CATEGORIES" :key="c.key" :value="c.key">{{ c.name }}</option>
            </select>
          </label>
          <label class="field">
            <span class="field-label">标题</span>
            <input v-model="addTitle" type="text" class="input" placeholder="如：午饭、慢跑" />
          </label>
          <label class="field">
            <span class="field-label">开始</span>
            <input v-model="addStart" type="time" class="input tabular" />
          </label>
          <label class="field">
            <span class="field-label">结束</span>
            <input v-model="addEnd" type="time" class="input tabular" />
          </label>
        </div>
        <label class="field">
          <span class="field-label">备注（可选）</span>
          <input v-model="addNote" type="text" class="input" placeholder="记录一点细节…" />
        </label>
        <div class="add-actions">
          <button type="button" class="btn btn-ghost btn-sm" @click="addingLife = false">取消</button>
          <button type="submit" class="btn btn-primary btn-sm" :disabled="addBusy">
            {{ addBusy ? '保存中…' : '保存记录' }}
          </button>
        </div>
      </form>

      <div v-if="loading && !timeline" class="card empty-state">正在加载时间轴…</div>

      <div v-else-if="error && !timeline" class="card empty-state">
        <strong>暂时无法加载时间轴</strong>
        <p>{{ error }}</p>
        <button type="button" class="btn btn-sm retry-btn" @click="loadTimeline(selectedDate, false)">重试</button>
      </div>

      <div v-else-if="!sortedSegments.length" class="card empty-state">
        <strong>{{ isToday ? '今天还没有记录' : '这一天没有活动记录' }}</strong>
        <p>{{ isToday ? '沙漏会在后台安静记录你的屏幕活动，也可以随时补记生活事件。' : '可以切换其他日期查看，或补记当天的生活记录。' }}</p>
      </div>

      <div v-else class="timeline-list">
        <template v-for="seg in sortedSegments" :key="seg.id">
          <ActivityCard v-if="seg.kind === 'activity'" :segment="seg" />
          <LifeCard
            v-else-if="seg.kind === 'life'"
            :segment="seg"
            :date="selectedDate"
            @changed="loadTimeline(selectedDate, true)"
          />
          <OfflineCard
            v-else
            :segment="seg"
            @created="loadTimeline(selectedDate, true)"
          />
        </template>
      </div>
    </main>

    <aside class="assistant-col">
      <div class="assistant-sticky">
        <AssistantPanel :date="selectedDate" @timeline-changed="loadTimeline(selectedDate, true)" />
      </div>
    </aside>
  </div>
</template>

<style scoped>
.today-layout {
  display: grid;
  grid-template-columns: minmax(0, 1.48fr) minmax(320px, 1fr);
  gap: 20px;
  align-items: start;
}

.timeline-col {
  display: flex;
  flex-direction: column;
  gap: 14px;
  min-width: 0;
}

.assistant-col {
  min-width: 0;
}

.assistant-sticky {
  position: sticky;
  top: 74px;
}

.mobile-assistant-bar {
  display: none;
}

.section-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  margin-top: 4px;
  flex-wrap: wrap;
}

.section-title-group {
  display: inline-flex;
  align-items: baseline;
  gap: 10px;
}

.section-title {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
}

.section-sub {
  font-size: 13px;
}

.section-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.timeline-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.add-life-form {
  padding: 14px;
  display: flex;
  flex-direction: column;
  gap: 10px;
  background: var(--surface-life);
  border-color: var(--border-life);
}

.add-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.field-label {
  font-size: 11.5px;
  color: var(--ink-muted);
}

.add-actions {
  display: flex;
  justify-content: flex-end;
  gap: 6px;
}

.retry-btn {
  margin-top: 12px;
}

@media (max-width: 900px) {
  .today-layout {
    grid-template-columns: minmax(0, 1fr);
  }

  .assistant-col {
    display: none;
  }

  .mobile-assistant-bar {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .mobile-toggle-btn {
    width: 100%;
    justify-content: space-between;
    padding: 10px 14px;
    border-radius: var(--radius-md);
  }
}

@media (max-width: 600px) {
  .add-grid {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
</style>
