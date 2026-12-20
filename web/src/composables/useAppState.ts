import { reactive, ref } from 'vue'
import { ApiError, api, errorMessage, isUnreachable } from '../api'
import type { ChatMessage, Status } from '../api'
import { shiftDate, todayKey } from '../lib/date'

export interface ToastItem {
  id: number
  text: string
  tone: 'info' | 'ok' | 'error'
  undoLabel?: string
  onUndo?: () => void | Promise<void>
}

export interface PersistedChatBubble extends ChatMessage {
  model?: string
}

function initialDateFromUrl(): string {
  if (typeof window !== 'undefined') {
    const q = new URLSearchParams(window.location.search).get('date')
    if (q && /^\d{4}-\d{2}-\d{2}$/.test(q)) {
      return q
    }
  }
  return todayKey()
}

function syncDateToUrl(date: string) {
  if (typeof window === 'undefined') return
  const url = new URL(window.location.href)
  if (date === todayKey()) {
    url.searchParams.delete('date')
  } else {
    url.searchParams.set('date', date)
  }
  window.history.replaceState(window.history.state, '', url.pathname + url.search + url.hash)
}

const selectedDate = ref<string>(initialDateFromUrl())
const status = ref<Status | null>(null)
const unreachable = ref(false)
const authRequired = ref(false)
const statusBusy = ref(false)
const toasts = reactive<ToastItem[]>([])
/** Persists mentor chat messages across mobile drawer collapse & route switches */
const chatHistory = ref<PersistedChatBubble[]>([])
/** Dismissed offline gap IDs (session + localStorage backed, undoable) */
const dismissedOfflineIds = reactive<Set<string>>(new Set())

let toastSeq = 1

export function showToast(
  text: string,
  tone: ToastItem['tone'] = 'info',
  durationMs?: number,
  undo?: { label?: string; action: () => void | Promise<void> },
) {
  const id = toastSeq++
  const ms = durationMs ?? (undo ? 6000 : 3000)
  toasts.push({
    id,
    text,
    tone,
    undoLabel: undo ? (undo.label ?? '撤销') : undefined,
    onUndo: undo?.action,
  })
  window.setTimeout(() => {
    const idx = toasts.findIndex((t) => t.id === id)
    if (idx >= 0) toasts.splice(idx, 1)
  }, ms)
}

export async function triggerToastUndo(id: number) {
  const idx = toasts.findIndex((t) => t.id === id)
  if (idx < 0) return
  const item = toasts[idx]
  toasts.splice(idx, 1)
  if (item.onUndo) {
    try {
      await item.onUndo()
    } catch (e) {
      showToast(errorMessage(e), 'error')
    }
  }
}

export function dismissToast(id: number) {
  const idx = toasts.findIndex((t) => t.id === id)
  if (idx >= 0) toasts.splice(idx, 1)
}

export function ignoreOfflineGap(id: string) {
  dismissedOfflineIds.add(id)
  showToast('已忽略该段离线空白', 'info', 6000, {
    label: '撤销',
    action: () => {
      dismissedOfflineIds.delete(id)
    },
  })
}

export function markUnreachable(err: unknown) {
  if (isUnreachable(err)) {
    unreachable.value = true
  }
}

export function markReachable() {
  unreachable.value = false
}

export async function refreshStatus() {
  try {
    const s = await api.status()
    status.value = s
    unreachable.value = false
    authRequired.value = false
  } catch (e) {
    if (e instanceof ApiError && e.status === 401) {
      authRequired.value = true
      unreachable.value = false
      return
    }
    if (isUnreachable(e)) {
      unreachable.value = true
    }
  }
}

export async function pauseCollector(minutes: number) {
  statusBusy.value = true
  try {
    status.value = await api.pause(minutes)
    unreachable.value = false
    const label = minutes === 0 ? '已暂停采集，直到手动恢复' : `已暂停采集 ${minutes === 60 ? '1 小时' : `${minutes} 分钟`}`
    showToast(label, 'ok')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    statusBusy.value = false
  }
}

export async function resumeCollector() {
  statusBusy.value = true
  try {
    status.value = await api.resume()
    unreachable.value = false
    showToast('已恢复采集', 'ok')
  } catch (e) {
    markUnreachable(e)
    showToast(errorMessage(e), 'error')
  } finally {
    statusBusy.value = false
  }
}

export function setSelectedDate(date: string) {
  if (/^\d{4}-\d{2}-\d{2}$/.test(date)) {
    selectedDate.value = date
    syncDateToUrl(date)
  }
}

export function stepSelectedDate(delta: number) {
  setSelectedDate(shiftDate(selectedDate.value, delta))
}

export function resetToToday() {
  setSelectedDate(todayKey())
}

export function useAppState() {
  return {
    selectedDate,
    status,
    unreachable,
    authRequired,
    statusBusy,
    toasts,
    chatHistory,
    dismissedOfflineIds,
    showToast,
    triggerToastUndo,
    dismissToast,
    ignoreOfflineGap,
    refreshStatus,
    pauseCollector,
    resumeCollector,
    setSelectedDate,
    stepSelectedDate,
    resetToToday,
    markUnreachable,
    markReachable,
  }
}
