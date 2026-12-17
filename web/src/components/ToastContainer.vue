<script setup lang="ts">
import { useAppState } from '../composables/useAppState'

const { toasts } = useAppState()
</script>

<template>
  <div class="toast-stack" aria-live="polite" aria-atomic="true">
    <TransitionGroup name="toast">
      <div v-for="t in toasts" :key="t.id" class="toast" :class="`toast-${t.tone}`">
        {{ t.text }}
      </div>
    </TransitionGroup>
  </div>
</template>

<style scoped>
.toast-stack {
  position: fixed;
  right: 20px;
  bottom: 20px;
  z-index: 60;
  display: flex;
  flex-direction: column;
  gap: 8px;
  pointer-events: none;
}

.toast {
  pointer-events: auto;
  padding: 9px 14px;
  border-radius: var(--radius-md);
  font-size: 13.5px;
  font-weight: 500;
  background: var(--ink);
  color: var(--bg);
  box-shadow: var(--shadow-md);
  max-width: 340px;
}

.toast-ok {
  background: var(--ok);
  color: #fff;
}

.toast-error {
  background: var(--danger);
  color: #fff;
}

.toast-enter-active,
.toast-leave-active {
  transition: opacity 0.2s ease, transform 0.2s ease;
}

.toast-enter-from,
.toast-leave-to {
  opacity: 0;
  transform: translateY(8px);
}

@media (max-width: 640px) {
  .toast-stack {
    left: 14px;
    right: 14px;
    bottom: 14px;
    align-items: center;
  }
}
</style>
