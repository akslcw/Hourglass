<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { api, errorMessage } from '../api'
import type { AppSummary } from '../api/types'
import { CATEGORIES, categoryColor, categoryName } from '../categories'
import { physiologicalDayBounds } from '../lib/date'
import { formatDuration, formatDurationShort, formatRange } from '../lib/format'
import { useAppState } from '../composables/useAppState'
import DeviceIcon from './DeviceIcon.vue'

const props = defineProps<{
  summary: AppSummary
  date: string
  dayStartAt?: number
  dayEndAt?: number
  dayActiveMs: number
}>()

const emit = defineEmits<{
  close: []
  changed: []
}>()

const { showToast } = useAppState()
const busy = ref(false)
const showCategoryPicker = ref(false)

const accent = computed(() => categoryColor(props.summary.category))
const sharePct = computed(() => {
  if (!props.dayActiveMs || props.dayActiveMs <= 0) return 0
  return Math.min(100, Math.round((props.summary.totalMs / props.dayActiveMs) * 100))
})

const bounds = computed<[number, number]>(() => {
  if (props.dayStartAt && props.dayEndAt) return [props.dayStartAt, props.dayEndAt]
  return physiologicalDayBounds(props.date)
})

const barBlocks = computed(() => {
  const [start, end] = bounds.value
  const span = Math.max(1, end - start)
  return props.summary.segments.map((s) => {
    const left = Math.max(0, Math.min(100, ((s.startedAt - start) / span) * 100))
    const right = Math.max(0, Math.min(100, ((s.endedAt - start) / span) * 100))
    const width = Math.max(0.6, right - left)
    return { id: s.id, left, width, seg: s }
  })
})

const sessionsDesc = computed(() => [...props.summary.segments].sort((a, b) => b.startedAt - a.startedAt))

function onKey(e: KeyboardEvent) {
  if (e.key === 'Escape') emit('close')
}

onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))

async function createRule(ruleType: 'category' | 'privacy_skip', category = '') {
  if (busy.value) return
  const pattern = (props.summary.primaryApp || props.summary.label).trim()
  if (!pattern) return
  busy.value = true
  try {
    const created = await api.createRule({
      ruleType,
      matchField: 'any',
      pattern,
      category,
      label: ruleType === 'category' ? props.summary.label : '',
    })
    showCategoryPicker.value = false
    const msg =
      ruleType === 'privacy_skip'
        ? `已隐私屏蔽「${props.summary.label}」（已隐藏今日及后续记录，可在设置恢复）`
        : `「${props.summary.label}」已归类为${categoryName(category)}`
    showToast(msg, 'ok', 6000, {
      label: '撤销',
      action: async () => {
        await api.deleteRule(created.id)
        emit('changed')
      },
    })
    emit('changed')
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <div class="modal-backdrop" role="dialog" aria-modal="true" :aria-label="`${summary.label} 详情`" @click.self="emit('close')">
    <div class="modal-sheet app-card">
      <!-- 1. Header & Detail Overview -->
      <div class="sheet-head">
        <div class="head-left">
          <div class="mod-icon" :style="{ background: accent + '1f', color: accent }">
            {{ summary.label.slice(0, 1).toUpperCase() }}
          </div>
          <div>
            <h2 class="mod-title">{{ summary.label }}</h2>
            <div class="mod-meta">
              <span class="cat-chip">
                <span class="dot" :style="{ background: accent }"></span>
                {{ categoryName(summary.category) }}
              </span>
              <span class="muted tabular">共 {{ summary.sessionCount }} 段 · 占今日 {{ sharePct }}%</span>
            </div>
          </div>
        </div>
        <button type="button" class="close-btn" aria-label="关闭" @click="emit('close')">✕</button>
      </div>

      <div class="detail-hero">
        <div class="hero-dur tabular">{{ formatDuration(summary.totalMs) }}</div>
        <div v-if="summary.devices.length" class="dev-chips tabular">
          <span v-for="d in summary.devices" :key="d.deviceId || d.platform" class="dev-chip">
            <DeviceIcon :platform="d.platform" />
            <span>{{ d.deviceName || (d.platform.startsWith('android') ? 'Android' : '本机') }}</span>
            <strong>{{ formatDurationShort(d.durationMs) }}</strong>
          </span>
        </div>
      </div>

      <!-- 2. Module-Specific 24h Timeline -->
      <div class="sec-block">
        <div class="sec-label">今日分布时间轴</div>
        <div class="mini-bar-track">
          <div
            v-for="b in barBlocks"
            :key="b.id"
            class="mini-bar-seg"
            :style="{ left: b.left + '%', width: b.width + '%', background: accent }"
            :title="`${formatRange(b.seg.startedAt, b.seg.endedAt)} · ${formatDurationShort(b.seg.durationMs)}`"
          ></div>
        </div>
        <div class="mini-ticks tabular muted">
          <span>04:00</span>
          <span>10:00</span>
          <span>16:00</span>
          <span>22:00</span>
          <span>04:00</span>
        </div>
      </div>

      <!-- 3. Chronological Session Breakdown -->
      <div class="sec-block">
        <div class="sec-label">使用明细（{{ sessionsDesc.length }} 条）</div>
        <div class="session-list">
          <div v-for="seg in sessionsDesc" :key="seg.id" class="session-row">
            <div class="session-left">
              <div class="session-time tabular">
                <DeviceIcon v-if="seg.devicePlatform" :platform="seg.devicePlatform" />
                <strong>{{ formatRange(seg.startedAt, seg.endedAt) }}</strong>
                <span v-if="seg.deviceName" class="sess-dev muted">{{ seg.deviceName }}</span>
                <span v-if="seg.taskCode" class="task-pill">{{ seg.taskCode }}</span>
              </div>
              <div v-if="seg.title || seg.project || seg.site" class="session-sub muted">
                {{ seg.project || seg.site || seg.title }}
              </div>
            </div>
            <span class="session-dur tabular">{{ formatDurationShort(seg.durationMs) }}</span>
          </div>
        </div>
      </div>

      <!-- Quick Rules Footer -->
      <div class="sheet-foot">
        <button type="button" class="btn btn-soft btn-sm" :disabled="busy" @click="showCategoryPicker = !showCategoryPicker">
          更改分类
        </button>
        <button type="button" class="btn btn-ghost btn-sm text-danger" :disabled="busy" @click="createRule('privacy_skip')">
          隐私屏蔽
        </button>
      </div>

      <div v-if="showCategoryPicker" class="cat-grid">
        <button
          v-for="c in CATEGORIES.filter((x) => !x.life)"
          :key="c.key"
          type="button"
          class="cat-opt"
          :class="{ 'is-cur': c.key === summary.category }"
          :disabled="busy"
          @click="createRule('category', c.key)"
        >
          <span class="dot" :style="{ background: c.color }"></span>
          <span>{{ c.name }}</span>
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.modal-backdrop {
  position: fixed;
  inset: 0;
  z-index: 80;
  background: rgba(18, 17, 16, 0.45);
  backdrop-filter: blur(6px);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}

.modal-sheet {
  width: 100%;
  max-width: 540px;
  max-height: 85vh;
  overflow-y: auto;
  padding: 22px 24px;
  display: flex;
  flex-direction: column;
  gap: 18px;
  box-shadow: var(--shadow-float);
}

.sheet-head {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
}

.head-left {
  display: flex;
  align-items: center;
  gap: 12px;
}

.mod-icon {
  width: 44px;
  height: 44px;
  border-radius: 13px;
  display: flex;
  align-items: center;
  justify-content: center;
  font-size: 18px;
  font-weight: 700;
  flex-shrink: 0;
}

.mod-title {
  margin: 0;
  font-size: 19px;
  font-weight: 700;
  letter-spacing: -0.02em;
}

.mod-meta {
  margin-top: 3px;
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  flex-wrap: wrap;
}

.cat-chip {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-weight: 600;
  color: var(--ink-secondary);
}

.close-btn {
  width: 32px;
  height: 32px;
  border-radius: var(--radius-pill);
  border: 0;
  background: var(--surface-subtle);
  color: var(--ink-secondary);
  font-size: 13px;
}

.close-btn:hover {
  background: var(--surface-hover);
  color: var(--ink);
}

.detail-hero {
  padding: 16px 18px;
  border-radius: var(--radius-md);
  background: var(--hero-bg);
  border: 1px solid var(--border);
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.hero-dur {
  font-size: 30px;
  font-weight: 700;
  letter-spacing: -0.03em;
  line-height: 1.15;
}

.dev-chips {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.dev-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  border-radius: var(--radius-pill);
  background: var(--surface);
  border: 1px solid var(--border);
  font-size: 12px;
  color: var(--ink-secondary);
}

.sec-block {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.sec-label {
  font-size: 12.5px;
  font-weight: 600;
  color: var(--ink-muted);
}

.mini-bar-track {
  position: relative;
  height: 14px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  overflow: hidden;
}

.mini-bar-seg {
  position: absolute;
  top: 0;
  bottom: 0;
  border-radius: 4px;
}

.mini-ticks {
  display: flex;
  justify-content: space-between;
  font-size: 11px;
}

.session-list {
  display: flex;
  flex-direction: column;
  max-height: 260px;
  overflow-y: auto;
  border: 1px solid var(--border);
  border-radius: var(--radius-md);
  background: var(--surface);
}

.session-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 14px;
  border-bottom: 1px solid var(--border-subtle);
}

.session-row:last-child {
  border-bottom: 0;
}

.session-left {
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.session-time {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 13px;
  flex-wrap: wrap;
}

.sess-dev {
  font-size: 12px;
}

.task-pill {
  font-size: 11px;
  font-weight: 600;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  background: var(--accent-soft);
  color: var(--accent-text);
}

.session-sub {
  font-size: 12px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.session-dur {
  font-size: 13px;
  font-weight: 600;
  color: var(--ink-secondary);
  flex-shrink: 0;
}

.sheet-foot {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-top: 4px;
  border-top: 1px solid var(--border-subtle);
}

.cat-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 7px;
}

.cat-opt {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border);
  background: var(--surface-subtle);
  font-size: 12.5px;
  font-weight: 600;
}

.cat-opt.is-cur {
  border-color: var(--accent);
  background: var(--accent-soft);
  color: var(--accent-text);
}
</style>
