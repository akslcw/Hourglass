<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { RouterView, useRoute } from 'vue-router'
import { api, errorMessage } from './api'
import AppHeader from './components/AppHeader.vue'
import EngineBanner from './components/EngineBanner.vue'
import ToastContainer from './components/ToastContainer.vue'
import { useAppState } from './composables/useAppState'
import { useVisibilityPoll } from './composables/useVisibilityPoll'

const route = useRoute()
const { unreachable, authRequired, refreshStatus, stepSelectedDate, resetToToday } = useAppState()

const loginPassword = ref('')
const loginBusy = ref(false)
const loginError = ref('')

async function submitLogin() {
  if (!loginPassword.value.trim() || loginBusy.value) return
  loginBusy.value = true
  loginError.value = ''
  try {
    await api.login(loginPassword.value.trim())
    loginPassword.value = ''
    authRequired.value = false
    window.location.reload()
  } catch (e) {
    loginError.value = errorMessage(e)
  } finally {
    loginBusy.value = false
  }
}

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
  <div v-if="authRequired" class="login-screen">
    <form class="app-card login-card" @submit.prevent="submitLogin">
      <h1>沙漏 Hourglass</h1>
      <p class="muted">请输入个人访问口令以进入私人云端账本</p>
      <input
        v-model="loginPassword"
        type="password"
        class="input"
        placeholder="访问口令"
        autocomplete="current-password"
        autofocus
      />
      <p v-if="loginError" class="text-danger" style="margin: 0; font-size: 13px">{{ loginError }}</p>
      <button type="submit" class="btn btn-primary" :disabled="loginBusy || !loginPassword.trim()">
        {{ loginBusy ? '验证中…' : '进入沙漏' }}
      </button>
    </form>
  </div>

  <div v-else class="app-shell">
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

.login-screen {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
}

.login-card {
  width: 100%;
  max-width: 360px;
  padding: 28px 24px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.login-card h1 {
  margin: 0;
  font-size: 22px;
  font-weight: 800;
}

.login-card p {
  margin: 0;
  font-size: 13.5px;
}
</style>
