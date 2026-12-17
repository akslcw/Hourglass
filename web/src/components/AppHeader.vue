<script setup lang="ts">
import { useRoute, RouterLink } from 'vue-router'
import { MOCK } from '../api'
import { useAppState } from '../composables/useAppState'
import StatusPill from './StatusPill.vue'

const route = useRoute()
const { status, unreachable, statusBusy, pauseCollector, resumeCollector } = useAppState()
</script>

<template>
  <header class="app-header">
    <div class="header-inner">
      <RouterLink to="/" class="brand">
        <span class="brand-icon" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2">
            <path d="M6 3h12M6 21h12M7 3v3.5c0 2.8 2.5 4.5 5 5.5 2.5-1 5-2.7 5-5.5V3M7 21v-3.5c0-2.8 2.5-4.5 5-5.5 2.5 1 5 2.7 5 5.5V21" stroke-linecap="round" stroke-linejoin="round" />
          </svg>
        </span>
        <span class="brand-name">沙漏</span>
        <span v-if="MOCK" class="demo-dot">演示</span>
      </RouterLink>

      <nav class="main-nav" aria-label="主导航">
        <RouterLink to="/" class="nav-link" :class="{ active: route.path === '/' }">今天</RouterLink>
        <RouterLink to="/plan" class="nav-link" :class="{ active: route.path === '/plan' }">计划</RouterLink>
        <RouterLink to="/trends" class="nav-link" :class="{ active: route.path === '/trends' }">趋势</RouterLink>
        <RouterLink to="/settings" class="nav-link" :class="{ active: route.path === '/settings' }">设置</RouterLink>
      </nav>

      <StatusPill
        :status="status"
        :busy="statusBusy"
        :unreachable="unreachable"
        @pause="pauseCollector"
        @resume="resumeCollector"
      />
    </div>
  </header>
</template>

<style scoped>
.app-header {
  position: sticky;
  top: 0;
  z-index: 40;
  background: color-mix(in srgb, var(--bg) 82%, transparent);
  backdrop-filter: blur(18px);
  -webkit-backdrop-filter: blur(18px);
  border-bottom: 1px solid var(--border);
}

.header-inner {
  max-width: 780px;
  margin: 0 auto;
  height: 58px;
  padding: 0 18px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.brand {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  color: var(--ink);
  flex-shrink: 0;
}

.brand-icon {
  width: 28px;
  height: 28px;
  border-radius: 9px;
  background: var(--accent-soft);
  color: var(--accent-text);
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.brand-icon svg {
  width: 16px;
  height: 16px;
}

.brand-name {
  font-size: 16px;
  font-weight: 700;
  letter-spacing: -0.01em;
}

.demo-dot {
  font-size: 11px;
  font-weight: 600;
  padding: 2px 7px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  color: var(--ink-muted);
}

.main-nav {
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 4px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
}

.nav-link {
  padding: 6px 14px;
  border-radius: var(--radius-pill);
  font-size: 13.5px;
  font-weight: 600;
  color: var(--ink-muted);
  transition: background-color 160ms ease, color 160ms ease;
}

.nav-link:hover {
  color: var(--ink);
}

.nav-link.active {
  background: var(--surface);
  color: var(--ink);
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.08);
}

@media (max-width: 640px) {
  .header-inner {
    padding: 0 12px;
    gap: 8px;
  }

  .brand-name {
    display: none;
  }

  .nav-link {
    padding: 8px 11px;
    font-size: 13px;
  }
}
</style>
