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
          <svg viewBox="0 0 108 108" fill="none">
            <rect width="108" height="108" rx="26" fill="#181615" />
            <path d="M34.4 29.1 Q34.4 27 36.5 27 L71.5 27 Q73.6 27 73.6 29.1 C73.6 40.7 64.8 49.4 54 49.4 C43.2 49.4 34.4 40.7 34.4 29.1 Z" fill="#F4EFE6" />
            <circle cx="54" cy="54" r="2.8" fill="#F2AE72" />
            <path d="M34.4 78.9 Q34.4 81 36.5 81 L71.5 81 Q73.6 81 73.6 78.9 C73.6 67.3 64.8 58.6 54 58.6 C43.2 58.6 34.4 67.3 34.4 78.9 Z" fill="#D97742" />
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
  width: 100%;
  max-width: 780px;
  margin: 0 auto;
  height: 54px;
  padding: 0 clamp(10px, 2.8vw, 18px);
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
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
  border-radius: 8px;
  overflow: hidden;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.brand-icon svg {
  width: 28px;
  height: 28px;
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
  padding: 6px 13px;
  border-radius: var(--radius-pill);
  font-size: 13px;
  font-weight: 600;
  color: var(--ink-muted);
  white-space: nowrap;
  transition: background-color 180ms var(--ease-spring), color 180ms var(--ease-spring), box-shadow 180ms var(--ease-spring);
}

.nav-link:hover {
  color: var(--ink);
}

.nav-link.active {
  background: var(--surface);
  color: var(--ink);
  box-shadow: 0 1px 4px rgba(0, 0, 0, 0.08);
}

@media (max-width: 560px) {
  .header-inner {
    height: 50px;
    padding: 0 10px;
    gap: 6px;
  }

  .brand-name {
    display: none;
  }

  .nav-link {
    padding: 6px 10px;
    font-size: 12.5px;
  }
}
</style>
