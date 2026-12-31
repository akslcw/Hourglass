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
      <div class="login-brand">
        <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
          <path d="M5 3h14M5 21h14M7 3v3.5a5 5 0 0 0 5 5 5 5 0 0 0 5-5V3M7 21v-3.5a5 5 0 0 1 5-5 5 5 0 0 1 5 5V21" />
        </svg>
        <h1>沙漏 Hourglass</h1>
      </div>
      <p class="muted">请输入个人访问口令以进入私人时间账本</p>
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
    <div class="shell-main">
      <EngineBanner :visible="unreachable" @retry="refreshStatus" />
      <div class="page-container" :class="{ 'is-today': route.path === '/' }">
        <RouterView v-slot="{ Component }">
          <Transition name="hg-plane" mode="out-in">
            <component :is="Component" />
          </Transition>
        </RouterView>
      </div>
    </div>
    <ToastContainer />
  </div>
</template>

<style scoped>
.app-shell {
  min-height: 100vh;
  background: var(--bg);
}

.shell-main {
  min-height: 100vh;
  margin-left: var(--rail-width);
  transition: margin-left 180ms var(--ease-spring);
}

@media (max-width: 1099px) and (min-width: 768px) {
  .shell-main {
    margin-left: 84px;
  }
}

@media (max-width: 767px) {
  .shell-main {
    margin-left: 0;
  }
}

.login-screen {
  min-height: 100vh;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 20px;
  background: var(--bg);
}

.login-card {
  width: 100%;
  max-width: 360px;
  padding: 28px 24px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.login-brand {
  display: flex;
  align-items: center;
  gap: 10px;
}

.login-brand svg {
  width: 22px;
  height: 22px;
  color: var(--ink);
}

.hg-plane-enter-active {
  transition: opacity 165ms cubic-bezier(0.22, 1, 0.36, 1), transform 165ms cubic-bezier(0.22, 1, 0.36, 1);
}

.hg-plane-leave-active {
  transition: opacity 105ms ease-out;
}

.hg-plane-enter-from {
  opacity: 0;
  transform: translateY(3px);
}

.hg-plane-leave-to {
  opacity: 0;
}

@media (prefers-reduced-motion: reduce) {
  .hg-plane-enter-active,
  .hg-plane-leave-active {
    transition: none;
  }
}

.login-card h1 {
  margin: 0;
  font-size: 20px;
  font-weight: 700;
  letter-spacing: -0.01em;
}

.login-card p {
  margin: 0;
  font-size: 13.5px;
}
</style>
