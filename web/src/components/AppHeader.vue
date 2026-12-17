<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, RouterLink } from 'vue-router'
import { MOCK } from '../api'
import { useAppState } from '../composables/useAppState'
import { formatDateLabel, relativeDayName, todayKey } from '../lib/date'
import StatusPill from './StatusPill.vue'

const route = useRoute()
const {
  selectedDate,
  status,
  unreachable,
  statusBusy,
  setSelectedDate,
  stepSelectedDate,
  resetToToday,
  pauseCollector,
  resumeCollector,
} = useAppState()

const isTodayRoute = computed(() => route.path === '/')
const isToday = computed(() => selectedDate.value === todayKey())
const isFutureOrToday = computed(() => selectedDate.value >= todayKey())
const datePretty = computed(() => {
  const rel = relativeDayName(selectedDate.value)
  const label = formatDateLabel(selectedDate.value)
  return rel ? `${rel} · ${label}` : label
})

function onDateInput(e: Event) {
  const val = (e.target as HTMLInputElement).value
  if (val) setSelectedDate(val)
}
</script>

<template>
  <header class="app-header">
    <div class="header-inner">
      <div class="header-left">
        <RouterLink to="/" class="brand">
          <svg class="brand-mark" viewBox="0 0 64 64" fill="none" aria-hidden="true">
            <rect x="17" y="10" width="30" height="4.5" rx="2.25" fill="currentColor" />
            <rect x="17" y="49.5" width="30" height="4.5" rx="2.25" fill="currentColor" />
            <path
              d="M21 14.5h22v4.5c0 6.2-5.5 10.4-11 13-5.5-2.6-11-6.8-11-13v-4.5Z"
              stroke="currentColor"
              stroke-width="3"
              stroke-linejoin="round"
            />
            <path
              d="M21 49.5h22V45c0-6.2-5.5-10.4-11-13-5.5 2.6-11 6.8-11 13v4.5Z"
              stroke="currentColor"
              stroke-width="3"
              stroke-linejoin="round"
            />
            <path d="M25.5 21.5h13c-.8 3.2-3.5 5.6-6.5 7.2-3-1.6-5.7-4-6.5-7.2Z" fill="var(--accent)" />
            <path d="M24.5 46.5h15c-.8-3.8-3.9-6.8-7.5-8.5-3.6 1.7-6.7 4.7-7.5 8.5Z" fill="var(--accent)" />
          </svg>
          <span class="brand-name">沙漏</span>
          <span class="brand-sub">Hourglass</span>
          <span v-if="MOCK" class="mock-badge">演示</span>
        </RouterLink>

        <nav class="main-nav" aria-label="主导航">
          <RouterLink to="/" class="nav-link" :class="{ active: route.path === '/' }">今日</RouterLink>
          <RouterLink to="/trends" class="nav-link" :class="{ active: route.path === '/trends' }">趋势</RouterLink>
          <RouterLink to="/settings" class="nav-link" :class="{ active: route.path === '/settings' }">设置</RouterLink>
        </nav>
      </div>

      <div class="header-right">
        <div v-if="isTodayRoute" class="date-switcher" aria-label="切换日期">
          <button type="button" class="icon-btn" title="前一天" aria-label="前一天" @click="stepSelectedDate(-1)">
            <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6">
              <path d="M10 3.5 5.5 8 10 12.5" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </button>

          <label class="date-picker-label">
            <span class="date-display tabular">{{ datePretty }}</span>
            <input
              type="date"
              class="date-native"
              :value="selectedDate"
              :max="todayKey()"
              aria-label="选择日期"
              @change="onDateInput"
            />
          </label>

          <button
            type="button"
            class="icon-btn"
            title="后一天"
            aria-label="后一天"
            :disabled="isFutureOrToday"
            @click="stepSelectedDate(1)"
          >
            <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6">
              <path d="M6 3.5 10.5 8 6 12.5" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </button>

          <button v-if="!isToday" type="button" class="today-btn" @click="resetToToday">今天</button>
        </div>

        <StatusPill
          :status="status"
          :busy="statusBusy"
          :unreachable="unreachable"
          @pause="pauseCollector"
          @resume="resumeCollector"
        />
      </div>
    </div>
  </header>
</template>

<style scoped>
.app-header {
  position: sticky;
  top: 0;
  z-index: 30;
  background: color-mix(in srgb, var(--bg) 88%, transparent);
  backdrop-filter: blur(12px);
  border-bottom: 1px solid var(--border);
}

.header-inner {
  max-width: 1200px;
  margin: 0 auto;
  padding: 10px 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  flex-wrap: wrap;
}

.header-left,
.header-right {
  display: flex;
  align-items: center;
  gap: 14px;
  flex-wrap: wrap;
}

.brand {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  color: var(--ink);
  margin-right: 4px;
}

.brand-mark {
  width: 24px;
  height: 24px;
  color: var(--ink);
}

.brand-name {
  font-size: 16px;
  font-weight: 700;
  letter-spacing: 0.02em;
}

.brand-sub {
  font-size: 12px;
  color: var(--ink-muted);
  font-weight: 500;
}

.mock-badge {
  font-size: 11px;
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--accent-soft);
  color: var(--accent);
  font-weight: 600;
}

.main-nav {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 3px;
  border-radius: var(--radius-md);
  background: var(--surface-subtle);
}

.nav-link {
  padding: 5px 12px;
  border-radius: 9px;
  font-size: 13.5px;
  font-weight: 500;
  color: var(--ink-secondary);
  transition: background-color 0.15s ease, color 0.15s ease;
}

.nav-link:hover {
  color: var(--ink);
}

.nav-link.active {
  background: var(--surface);
  color: var(--ink);
  box-shadow: var(--shadow-sm);
}

.date-switcher {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px;
  border-radius: var(--radius-md);
  border: 1px solid var(--border);
  background: var(--surface);
}

.icon-btn {
  width: 28px;
  height: 28px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 0;
  border-radius: 7px;
  background: transparent;
  color: var(--ink-secondary);
  transition: background-color 0.12s ease, color 0.12s ease;
}

.icon-btn:hover:not(:disabled) {
  background: var(--surface-subtle);
  color: var(--ink);
}

.icon-btn svg {
  width: 15px;
  height: 15px;
}

.date-picker-label {
  position: relative;
  display: inline-flex;
  align-items: center;
  padding: 3px 9px;
  border-radius: 7px;
  cursor: pointer;
  transition: background-color 0.12s ease;
}

.date-picker-label:hover {
  background: var(--surface-subtle);
}

.date-display {
  font-size: 13px;
  font-weight: 500;
  white-space: nowrap;
}

.date-native {
  position: absolute;
  inset: 0;
  opacity: 0;
  cursor: pointer;
  width: 100%;
  height: 100%;
}

.today-btn {
  padding: 4px 9px;
  border: 0;
  border-radius: 7px;
  background: var(--accent-soft);
  color: var(--accent);
  font-size: 12.5px;
  font-weight: 600;
  margin-right: 2px;
}

.today-btn:hover {
  background: var(--accent);
  color: #fff;
}

@media (max-width: 720px) {
  .header-inner {
    padding: 9px 14px;
    gap: 10px;
  }

  .brand-sub {
    display: none;
  }

  .header-right {
    width: 100%;
    justify-content: space-between;
  }
}
</style>
