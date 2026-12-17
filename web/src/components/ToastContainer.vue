<script setup lang="ts">
import { useAppState } from '../composables/useAppState'

const { toasts, triggerToastUndo, dismissToast } = useAppState()
</script>

<template>
  <div class="toast-stack" aria-live="polite" aria-atomic="true">
    <TransitionGroup name="toast">
      <div v-for="t in toasts" :key="t.id" class="toast" :class="`toast-${t.tone}`">
        <span class="toast-text">{{ t.text }}</span>
        <div class="toast-actions">
          <button v-if="t.undoLabel" type="button" class="toast-undo-btn" @click="triggerToastUndo(t.id)">
            {{ t.undoLabel }}
          </button>
          <button type="button" class="toast-close-btn" aria-label="关闭通知" @click="dismissToast(t.id)">
            <svg viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
              <path d="M2.5 2.5 9.5 9.5M9.5 2.5 2.5 9.5" stroke-linecap="round" />
            </svg>
          </button>
        </div>
      </div>
    </TransitionGroup>
  </div>
</template>

<style scoped>
.toast-stack {
  position: fixed;
  left: 50%;
  transform: translateX(-50%);
  bottom: 24px;
  z-index: 80;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  pointer-events: none;
}

.toast {
  pointer-events: auto;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 14px 10px 18px;
  border-radius: var(--radius-pill);
  font-size: 13.5px;
  font-weight: 500;
  background: #171b24;
  color: #ffffff;
  box-shadow: var(--shadow-float);
  max-width: 92vw;
}

.toast-error {
  background: var(--danger);
}

.toast-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.toast-undo-btn {
  padding: 5px 12px;
  border: 0;
  border-radius: var(--radius-pill);
  background: rgba(255, 255, 255, 0.18);
  color: #ffffff;
  font-size: 12.5px;
  font-weight: 600;
}

.toast-undo-btn:hover {
  background: rgba(255, 255, 255, 0.28);
}

.toast-close-btn {
  width: 28px;
  height: 28px;
  border: 0;
  border-radius: 50%;
  background: transparent;
  color: rgba(255, 255, 255, 0.72);
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.toast-close-btn:hover {
  color: #ffffff;
}

.toast-close-btn svg {
  width: 11px;
  height: 11px;
}

.toast-enter-active,
.toast-leave-active {
  transition: opacity 180ms ease, transform 180ms ease;
}

.toast-enter-from,
.toast-leave-to {
  opacity: 0;
  transform: translateY(10px);
}
</style>
