<script setup lang="ts">
import { useAppState } from '../composables/useAppState'

const { toasts, triggerToastUndo, dismissToast } = useAppState()
</script>

<template>
  <div class="toast-stack" aria-live="polite" aria-atomic="true">
    <TransitionGroup name="toast">
      <div v-for="t in toasts" :key="t.id" class="toast" :class="`toast-${t.tone}`">
        <div class="toast-lead">
          <span class="toast-dot" aria-hidden="true"></span>
          <span class="toast-text">{{ t.text }}</span>
        </div>
        <div class="toast-actions">
          <button
            v-if="t.undoLabel"
            type="button"
            class="toast-undo-btn"
            @click="triggerToastUndo(t.id)"
          >
            {{ t.undoLabel }}
          </button>
          <button
            type="button"
            class="toast-close-btn"
            aria-label="关闭通知"
            @click="dismissToast(t.id)"
          >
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
  right: 12px;
  bottom: 12px;
  z-index: 70;
  display: flex;
  flex-direction: column;
  gap: 6px;
  pointer-events: none;
}

.toast {
  pointer-events: auto;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 10px;
  border-radius: var(--radius-sm);
  border: 1px solid #3f4752;
  font-size: 12.5px;
  font-weight: 600;
  background: #111111;
  color: #ffffff;
  box-shadow: var(--shadow-menu);
  max-width: 380px;
}

.toast-lead {
  display: inline-flex;
  align-items: center;
  gap: 7px;
}

.toast-dot {
  width: 7px;
  height: 7px;
  border-radius: 1px;
  background: #9ca3af;
  flex-shrink: 0;
}

.toast-ok .toast-dot {
  background: #22c55e;
}

.toast-error {
  background: var(--accent);
  border-color: var(--accent);
}

.toast-error .toast-dot {
  background: #ffffff;
}

.toast-text {
  line-height: 1.4;
}

.toast-actions {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.toast-undo-btn {
  padding: 3px 8px;
  border: 1px solid #ffffff;
  border-radius: var(--radius-xs);
  background: #ffffff;
  color: #111111;
  font-size: 12px;
  font-weight: 700;
}

.toast-undo-btn:hover {
  background: #e5e7eb;
}

.toast-close-btn {
  width: 24px;
  height: 24px;
  border: 0;
  background: transparent;
  color: #ffffff;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.toast-close-btn svg {
  width: 11px;
  height: 11px;
}

.toast-enter-active,
.toast-leave-active {
  transition: opacity 150ms cubic-bezier(0.16, 1, 0.3, 1), transform 150ms cubic-bezier(0.16, 1, 0.3, 1);
}

.toast-enter-from,
.toast-leave-to {
  opacity: 0;
  transform: translateY(6px);
}

@media (max-width: 768px) {
  .toast-stack {
    left: 8px;
    right: 8px;
    bottom: 8px;
  }

  .toast {
    max-width: none;
  }

  .toast-undo-btn,
  .toast-close-btn {
    min-height: 44px;
    min-width: 44px;
    padding: 6px 12px;
  }
}
</style>
