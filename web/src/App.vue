<script setup lang="ts">
import { onMounted, onUnmounted } from 'vue'
import { RouterView, useRoute } from 'vue-router'
import AppHeader from './components/AppHeader.vue'
import EngineBanner from './components/EngineBanner.vue'
import ToastContainer from './components/ToastContainer.vue'
import { useAppState } from './composables/useAppState'
import { useVisibilityPoll } from './composables/useVisibilityPoll'

const route = useRoute()
const { unreachable, refreshStatus, stepSelectedDate, resetToToday } = useAppState()

useVisibilityPoll(refreshStatus, 15_000, true)

function isEditableTarget(el: EventTarget | null): boolean {
  if (!(el instanceof HTMLElement)) return false
  const tag = el.tagName
  return tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT' || el.isContentEditable
}

function onGlobalKey(e: KeyboardEvent) {
  if (e.metaKey || e.ctrlKey || e.altKey || isEditableTarget(e.target)) return
  if (route.path !== '/') return
  if (e.key === '[') {
    e.preventDefault()
    stepSelectedDate(-1)
  } else if (e.key === ']') {
    e.preventDefault()
    stepSelectedDate(1)
  } else if (e.key === 't' || e.key === 'T') {
    e.preventDefault()
    resetToToday()
  } else if (e.key === 'n' || e.key === 'N') {
    const input = document.getElementById('top-quick-capture-input')
    if (input instanceof HTMLInputElement) {
      e.preventDefault()
      input.focus()
    }
  }
}

onMounted(() => {
  window.addEventListener('keydown', onGlobalKey)
})

onUnmounted(() => {
  window.removeEventListener('keydown', onGlobalKey)
})
</script>

<template>
  <div class="app-shell">
    <AppHeader />
    <EngineBanner :visible="unreachable" @retry="refreshStatus" />
    <div class="page-container">
      <RouterView />
    </div>
    <ToastContainer />
  </div>
</template>

<style scoped>
.app-shell {
  min-height: 100vh;
}
</style>
