<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, RouterLink } from 'vue-router'
import { MOCK } from '../api'
import { useAppState } from '../composables/useAppState'
import { formatDateLabel, formatShortDate, relativeDayName, todayKey } from '../lib/date'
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

const dateInputEl = ref<HTMLInputElement | null>(null)
const showDateInline = ref(false)

const isTodayRoute = computed(() => route.path === '/')
const isToday = computed(() => selectedDate.value === todayKey())
const isFutureOrToday = computed(() => selectedDate.value >= todayKey())

const datePretty = computed(() => {
  const rel = relativeDayName(selectedDate.value)
  const label = formatDateLabel(selectedDate.value)
  return rel ? `${rel} · ${label}` : label
})

const dateCompact = computed(() => {
  const rel = relativeDayName(selectedDate.value)
  const short = formatShortDate(selectedDate.value)
  return rel ? `${rel} ${short}` : short
})

function openDatePicker() {
  const el = dateInputEl.value
  if (el && typeof el.showPicker === 'function') {
    try {
      el.showPicker()
      return
    } catch {
      /* fallback to inline date input */
    }
  }
  showDateInline.value = !showDateInline.value
}

function onDateInput(e: Event) {
  const val = (e.target as HTMLInputElement).value
  if (val) {
    setSelectedDate(val)
    showDateInline.value = false
  }
}
</script>

<template>
  <header class="app-header">
    <div class="header-bar">
      <div class="header-left">
        <RouterLink to="/" class="brand">
          <span class="brand-badge">沙漏</span>
          <span class="brand-en">HOURGLASS</span>
          <span v-if="MOCK" class="mock-tag">演示</span>
        </RouterLink>

        <nav class="main-nav" aria-label="主导航">
          <RouterLink to="/" class="nav-link" :class="{ active: route.path === '/' }">今日</RouterLink>
          <RouterLink to="/trends" class="nav-link" :class="{ active: route.path === '/trends' }">趋势</RouterLink>
          <RouterLink to="/settings" class="nav-link" :class="{ active: route.path === '/settings' }">设置</RouterLink>
        </nav>
      </div>

      <div class="header-right">
        <div v-if="isTodayRoute" class="date-switcher desktop-dates" aria-label="切换生理日">
          <button type="button" class="step-btn" title="前一天 ([)" aria-label="前一天" @click="stepSelectedDate(-1)">
            <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
              <path d="M10 3.5 5.5 8 10 12.5" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </button>

          <button
            type="button"
            class="date-trigger tabular"
            title="选择日期（生理日 04:00 起算）"
            @click="openDatePicker"
          >
            <svg class="cal-icon" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true">
              <rect x="2.5" y="3.5" width="11" height="10" rx="1" />
              <path d="M2.5 6.5h11M5.5 2v3M10.5 2v3" stroke-linecap="round" />
            </svg>
            <span>{{ datePretty }}</span>
          </button>

          <input
            ref="dateInputEl"
            type="date"
            :class="showDateInline ? 'date-inline-input tabular' : 'sr-only'"
            :tabindex="showDateInline ? 0 : -1"
            :value="selectedDate"
            :max="todayKey()"
            aria-label="指定日期"
            @change="onDateInput"
          />

          <button
            type="button"
            class="step-btn"
            title="后一天 (])"
            aria-label="后一天"
            :disabled="isFutureOrToday"
            @click="stepSelectedDate(1)"
          >
            <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
              <path d="M6 3.5 10.5 8 6 12.5" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </button>

          <button v-if="!isToday" type="button" class="today-btn" title="回到今天 (T)" @click="resetToToday">
            回今天
          </button>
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

    <!-- Mobile-only compact date strip ONLY on Today route (never dangles on /trends or /settings) -->
    <div v-if="isTodayRoute" class="mobile-date-strip">
      <button type="button" class="m-step-btn" aria-label="前一天" @click="stepSelectedDate(-1)">
        <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
          <path d="M10 3.5 5.5 8 10 12.5" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
      </button>
      <button type="button" class="m-date-btn tabular" @click="openDatePicker">
        {{ dateCompact }} · 生理日 04:00起
      </button>
      <button type="button" class="m-step-btn" aria-label="后一天" :disabled="isFutureOrToday" @click="stepSelectedDate(1)">
        <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
          <path d="M6 3.5 10.5 8 6 12.5" stroke-linecap="round" stroke-linejoin="round" />
        </svg>
      </button>
      <button v-if="!isToday" type="button" class="m-today-btn" @click="resetToToday">今天</button>
    </div>
  </header>
</template>

<style scoped>
.app-header {
  position: sticky;
  top: 0;
  z-index: 40;
  background: var(--surface);
  border-bottom: 1px solid var(--border-strong);
}

.header-bar {
  max-width: 1480px;
  margin: 0 auto;
  min-height: 44px;
  padding: 0 10px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.header-left,
.header-right {
  display: flex;
  align-items: center;
  gap: 10px;
}

.brand {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 4px 2px;
}

.brand-badge {
  background: var(--accent);
  color: #ffffff;
  font-size: 12.5px;
  font-weight: 800;
  padding: 2px 6px;
  border-radius: var(--radius-xs);
  letter-spacing: 0.04em;
}

.brand-en {
  font-size: 14px;
  font-weight: 900;
  letter-spacing: -0.02em;
  color: var(--ink);
}

.mock-tag {
  font-size: 11px;
  font-weight: 700;
  padding: 1px 5px;
  border: 1px solid var(--border-strong);
  background: var(--surface-subtle);
  color: var(--ink-secondary);
}

.main-nav {
  display: inline-flex;
  align-items: stretch;
  border-left: 1px solid var(--border);
  padding-left: 6px;
  gap: 2px;
}

.nav-link {
  position: relative;
  display: inline-flex;
  align-items: center;
  min-height: 44px;
  padding: 0 12px;
  font-size: 13px;
  font-weight: 700;
  color: var(--ink-secondary);
}

.nav-link:hover {
  color: var(--ink);
  background: var(--surface-subtle);
}

.nav-link.active {
  color: var(--ink);
}

.nav-link.active::after {
  content: "";
  position: absolute;
  left: 0;
  right: 0;
  bottom: 0;
  height: 3px;
  background: var(--accent);
}

.date-switcher {
  display: inline-flex;
  align-items: center;
  border: 1px solid var(--border-strong);
  background: var(--surface-subtle);
  border-radius: var(--radius-sm);
}

.step-btn {
  width: 28px;
  height: 28px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: 0;
  background: transparent;
  color: var(--ink);
}

.step-btn:hover:not(:disabled) {
  background: var(--surface-hover);
}

.step-btn svg {
  width: 14px;
  height: 14px;
}

.date-trigger {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  height: 28px;
  padding: 0 10px;
  border: 0;
  border-left: 1px solid var(--border);
  border-right: 1px solid var(--border);
  background: var(--surface);
  font-size: 12.5px;
  font-weight: 700;
  color: var(--ink);
}

.date-trigger:hover {
  background: var(--surface-hover);
}

.cal-icon {
  width: 13px;
  height: 13px;
  color: var(--ink-muted);
}

.date-inline-input {
  height: 28px;
  border: 0;
  border-right: 1px solid var(--border);
  padding: 0 6px;
  background: var(--surface);
  font-size: 12px;
}

.today-btn {
  height: 28px;
  padding: 0 9px;
  border: 0;
  border-left: 1px solid var(--border);
  background: var(--accent);
  color: #ffffff;
  font-size: 12px;
  font-weight: 700;
}

.today-btn:hover {
  background: var(--accent-hover);
}

.mobile-date-strip {
  display: none;
}

@media (max-width: 768px) {
  .header-bar {
    min-height: 48px;
    padding: 0 6px;
    gap: 6px;
  }

  .brand-en {
    display: none;
  }

  .main-nav {
    padding-left: 2px;
    gap: 0;
  }

  .nav-link {
    min-height: 48px;
    padding: 0 10px;
    font-size: 13.5px;
  }

  .desktop-dates {
    display: none;
  }

  .mobile-date-strip {
    display: flex;
    align-items: center;
    border-top: 1px solid var(--border);
    background: var(--surface-subtle);
  }

  .m-step-btn {
    min-width: 44px;
    min-height: 44px;
    border: 0;
    background: transparent;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--ink);
  }

  .m-step-btn svg {
    width: 16px;
    height: 16px;
  }

  .m-date-btn {
    flex: 1;
    min-height: 44px;
    border: 0;
    border-left: 1px solid var(--border);
    border-right: 1px solid var(--border);
    background: var(--surface);
    font-size: 13px;
    font-weight: 700;
    color: var(--ink);
  }

  .m-today-btn {
    min-height: 44px;
    padding: 0 12px;
    border: 0;
    background: var(--accent);
    color: #ffffff;
    font-size: 12.5px;
    font-weight: 700;
  }
}
</style>
