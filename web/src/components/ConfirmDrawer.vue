<script setup lang="ts">
import { ref } from 'vue'
import { api, errorMessage } from '../api'
import type { AnchorView, OfflineGapLite, PlanProposal } from '../api/types'
import { useAppState } from '../composables/useAppState'
import { formatClock, formatDurationShort } from '../lib/format'

const props = defineProps<{
  open: boolean
  proposals: PlanProposal[]
  offlineGaps: OfflineGapLite[]
  anchors: AnchorView[]
}>()

const emit = defineEmits<{
  close: []
  updated: []
  adjust: [seed: string]
}>()

const { showToast } = useAppState()
const busyId = ref<string | null>(null)

const SLOT_SHORT: Record<string, string> = {
  morning: '上午',
  afternoon: '下午',
  evening: '晚间',
  flex: '换脑',
  habit: '小格',
}

const GAP_TAGS = [
  { cat: 'study', label: '纸质自习' },
  { cat: 'meal', label: '吃饭' },
  { cat: 'sleep', label: '午休' },
  { cat: 'exercise', label: '运动' },
  { cat: 'commute', label: '外出' },
  { cat: 'rest', label: '休息' },
]

function shortDate(d?: string): string {
  if (!d) return ''
  const parts = d.split('-')
  if (parts.length !== 3) return d
  const dt = new Date(`${d}T12:00:00`)
  const wd = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'][dt.getDay()] || ''
  return `${parts[1]}.${parts[2]} ${wd}`
}

function opDiffText(op: PlanProposal['ops'][number]): string {
  switch (op.op) {
    case 'mark_day_reported':
      return `报备 · ${op.title || '变动休整'}`
    case 'upsert_block':
      return `+ ${SLOT_SHORT[op.slot ?? ''] || ''} ${op.title}${op.targetMin ? ` (${op.targetMin}m)` : ''}`.trim()
    case 'move_block':
      return `顺延至此（${op.note || SLOT_SHORT[op.slot ?? ''] || '调整'}）`
    case 'upsert_anchor':
      return `锚点 · ${op.title} ${op.timeOfDay || ''}`.trim()
    case 'upsert_blueprint':
      return `更新阶段蓝图：${op.blueprint?.title || op.title || ''}${op.blueprint?.tasks?.length ? `（${op.blueprint.tasks.length} 个模块）` : ''}`
    case 'delete_block':
      return '移除旧推进格'
    default:
      return op.title || op.op
  }
}

async function applyProposal(p: PlanProposal) {
  if (busyId.value) return
  busyId.value = p.id
  try {
    await api.applyProposal(p.id)
    showToast('已应用到日程轨道', 'ok')
    emit('updated')
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    busyId.value = null
  }
}

async function rejectProposal(p: PlanProposal) {
  if (busyId.value) return
  busyId.value = p.id
  try {
    await api.rejectProposal(p.id)
    showToast('已忽略该草案', 'info')
    emit('updated')
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    busyId.value = null
  }
}

async function fillGap(gap: OfflineGapLite, cat: string, label: string) {
  if (busyId.value) return
  busyId.value = gap.id
  try {
    await api.createLifeEntry({
      startedAt: gap.startedAt,
      endedAt: gap.endedAt,
      category: cat,
      title: label,
      note: '',
    })
    showToast(`已补全：${label}`, 'ok')
    emit('updated')
  } catch (e) {
    showToast(errorMessage(e), 'error')
  } finally {
    busyId.value = null
  }
}
</script>

<template>
  <div v-if="open" class="drawer-backdrop" @click.self="emit('close')">
    <div class="drawer-panel app-card" role="dialog" aria-label="待你确认">
      <div class="drawer-head">
        <h2>待你确认</h2>
        <button type="button" class="close-btn" aria-label="关闭" @click="emit('close')">
          <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
            <path d="M4 4l8 8M12 4l-8 8" stroke-linecap="round" />
          </svg>
        </button>
      </div>

      <div class="drawer-body">
        <!-- 1. Pending Proposals with Per-Day Diff -->
        <div v-for="p in proposals" :key="p.id" class="prop-block">
          <div class="prop-author">
            {{ p.author === 'builtin' ? '沙漏助手' : p.author }} 重排草案
          </div>
          <p class="prop-summary">{{ p.summary }}</p>

          <div class="diff-list">
            <div v-for="(op, idx) in p.ops" :key="idx" class="diff-row">
              <span class="diff-date tabular">{{ shortDate(op.date) || '日程' }}</span>
              <span class="diff-text">{{ opDiffText(op) }}</span>
            </div>
            <div
              v-for="a in anchors.filter((x) => x.kind === 'event' && x.pinned)"
              :key="a.id"
              class="diff-row is-anchor"
            >
              <span class="diff-date tabular">{{ shortDate(a.nextDate || a.date) || '锚点' }}</span>
              <span class="diff-text">
                <svg class="lock-svg" viewBox="0 0 14 14" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
                  <rect x="3" y="6.2" width="8" height="5.8" rx="1.5" />
                  <path d="M4.8 6.2V4.5a2.2 2.2 0 0 1 4.4 0v1.7" />
                </svg>
                {{ a.title }} {{ a.timeOfDay }}（锚点不动）
              </span>
            </div>
          </div>

          <div class="prop-actions">
            <button type="button" class="btn btn-primary btn-sm" :disabled="busyId === p.id" @click="applyProposal(p)">
              应用
            </button>
            <button type="button" class="btn btn-soft btn-sm" :disabled="busyId === p.id" @click="rejectProposal(p)">
              不要
            </button>
            <button
              type="button"
              class="btn btn-ghost btn-sm"
              @click="emit('close'); emit('adjust', `调整一下刚才的草案：`)"
            >
              再调一下
            </button>
          </div>
        </div>

        <!-- 2. Unrecorded Offline Gaps -->
        <div v-if="offlineGaps.length" class="gaps-section">
          <div class="section-lbl">未补全的离屏时段</div>
          <div v-for="g in offlineGaps" :key="g.id" class="gap-row">
            <div class="gap-meta tabular">
              <strong>{{ formatClock(g.startedAt) }}–{{ formatClock(g.endedAt) }}</strong>
              <span class="muted">{{ formatDurationShort(g.durationMs) }}</span>
              <span v-if="g.sugLabel" class="gap-sug">建议：{{ g.sugLabel }}</span>
            </div>
            <div class="gap-tags">
              <button
                v-for="t in GAP_TAGS"
                :key="t.label"
                type="button"
                class="gap-chip"
                :class="{ 'is-sug': g.sugLabel === t.label }"
                :disabled="busyId === g.id"
                @click="fillGap(g, t.cat, t.label)"
              >
                {{ t.label }}
              </button>
            </div>
          </div>
        </div>

        <p v-if="!proposals.length && !offlineGaps.length" class="empty-note muted">
          目前没有待确认项。
        </p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.drawer-backdrop {
  position: fixed;
  inset: 0;
  z-index: 80;
  background: rgba(0, 0, 0, 0.42);
  display: flex;
  align-items: flex-end;
  justify-content: center;
  padding: 16px;
}

.drawer-panel {
  width: 100%;
  max-width: 560px;
  max-height: 80vh;
  overflow-y: auto;
  padding: 18px;
  display: flex;
  flex-direction: column;
  gap: 14px;
  box-shadow: var(--shadow-float);
}

.drawer-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.drawer-head h2 {
  margin: 0;
  font-size: 16px;
  font-weight: 700;
}

.close-btn {
  width: 28px;
  height: 28px;
  border-radius: 50%;
  border: 0;
  background: var(--surface-subtle);
  color: var(--ink-muted);
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.close-btn svg {
  width: 13px;
  height: 13px;
}

.drawer-body {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.prop-block {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding-bottom: 14px;
  border-bottom: 1px solid var(--border);
}

.prop-author {
  font-size: 12.5px;
  font-weight: 700;
  color: var(--accent-text);
}

.prop-summary {
  margin: 0;
  font-size: 14px;
  line-height: 1.55;
}

.diff-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  border-radius: var(--radius-sm);
  background: var(--surface-subtle);
}

.diff-row {
  display: flex;
  align-items: baseline;
  gap: 10px;
  font-size: 12.5px;
}

.diff-row.is-anchor {
  color: var(--ink-muted);
}

.diff-date {
  width: 72px;
  flex-shrink: 0;
  font-weight: 600;
  color: var(--ink-secondary);
}

.diff-text {
  display: inline-flex;
  align-items: center;
  gap: 5px;
}

.lock-svg {
  width: 13px;
  height: 13px;
  flex-shrink: 0;
  color: var(--accent-text);
}

.prop-actions {
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.gaps-section {
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.section-lbl {
  font-size: 12px;
  font-weight: 700;
  color: var(--ink-muted);
}

.gap-row {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.gap-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
}

.gap-sug {
  font-size: 11.5px;
  color: var(--accent-text);
}

.gap-tags {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.gap-chip {
  padding: 5px 11px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border-strong);
  background: var(--surface);
  font-size: 12px;
  font-weight: 600;
  color: var(--ink);
}

.gap-chip.is-sug {
  background: var(--accent-soft);
  border-color: var(--accent);
  color: var(--accent-text);
}

.empty-note {
  margin: 8px 0;
  text-align: center;
  font-size: 13px;
}
</style>
