import { reactive, ref } from 'vue'
import { api, errorMessage, isUnreachable } from '../api'
import type { Status } from '../api'
import { shiftDate, todayKey } from '../lib/date'

export interface ToastItem {
  id: number
  text: string
  tone: 'info' | 'ok' | 'error'
}

const selectedDate = ref<string>(todayKey())
const status = ref<Status | null>(null)
const unreachable = ref(false)
const statusBusy = ref(false)
const toasts = reactive<ToastItem[]>([])
let toastSeq = 1

export function showToast(text: string, tone: ToastItem['tone'] = 'info', durationMs = 2800) {
  const id = toastSeq++
  toasts.push({ id, text, tone })
  window.setTimeout(() => {
    const idx = toasts.findIndex((t) => t.id === id)
    if (idx >= 0) toasts.splice(idx, 1)
  }, durationMs)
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
  } catch (e) {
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
  }
}

export function stepSelectedDate(delta: number) {
  selectedDate.value = shiftDate(selectedDate.value, delta)
}

export function resetToToday() {
  selectedDate.value = todayKey()
}

export function useAppState() {
  return {
    selectedDate,
    status,
    unreachable,
    statusBusy,
    toasts,
    showToast,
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
