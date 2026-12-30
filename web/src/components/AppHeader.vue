<script setup lang="ts">
import { useRoute, RouterLink } from 'vue-router'
import { MOCK } from '../api'
import { useAppState } from '../composables/useAppState'
import StatusPill from './StatusPill.vue'

const route = useRoute()
const { status, unreachable, statusBusy, pauseCollector, resumeCollector } = useAppState()

const NAV_ITEMS = [
  { to: '/', label: '今天', icon: 'today' },
  { to: '/review', label: '时间账本', icon: 'review' },
  { to: '/goals', label: '阶段蓝图', icon: 'goals' },
  { to: '/settings', label: '设置', icon: 'settings' },
] as const
</script>

<template>
  <aside class="nav-shell" aria-label="主导航">
    <div class="rail-top">
      <RouterLink to="/" class="brand" aria-label="沙漏首页">
        <span class="brand-mark" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
            <path d="M5 3h14M5 21h14M7 3v3.5a5 5 0 0 0 5 5 5 5 0 0 0 5-5V3M7 21v-3.5a5 5 0 0 1 5-5 5 5 0 0 1 5 5V21" />
          </svg>
        </span>
        <span class="brand-name">沙漏</span>
        <span v-if="MOCK" class="demo-dot">演示</span>
      </RouterLink>

      <nav class="rail-nav">
        <RouterLink
          v-for="item in NAV_ITEMS"
          :key="item.to"
          :to="item.to"
          class="nav-link"
          :class="{ active: route.path === item.to }"
        >
          <span class="nav-icon" aria-hidden="true">
            <svg v-if="item.icon === 'today'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="12" cy="12" r="9" />
              <path d="M12 7v5l3 2" />
            </svg>
            <svg v-else-if="item.icon === 'review'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
              <path d="M3 12a9 9 0 1 0 3-6.7L3 8" />
              <path d="M3 3v5h5" />
            </svg>
            <svg v-else-if="item.icon === 'goals'" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="12" cy="12" r="8" />
              <circle cx="12" cy="12" r="3" />
            </svg>
            <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
              <circle cx="12" cy="12" r="3" />
              <path d="M12 2v3M12 19v3M4.9 4.9l2.1 2.1M17 17l2.1 2.1M2 12h3M19 12h3M4.9 19.1L7 17M17 7l2.1-2.1" />
            </svg>
          </span>
          <span class="nav-label">{{ item.label }}</span>
        </RouterLink>
      </nav>
    </div>

    <div class="rail-foot">
      <StatusPill
        :status="status"
        :busy="statusBusy"
        :unreachable="unreachable"
        @pause="pauseCollector"
        @resume="resumeCollector"
      />
    </div>
  </aside>
</template>

<style scoped>
/* Desktop Left Navigation Rail (≥ 1100px) */
.nav-shell {
  position: fixed;
  top: 0;
  left: 0;
  bottom: 0;
  width: var(--rail-width);
  background: var(--rail-bg);
  border-right: 1px solid var(--border);
  padding: 24px 16px 20px;
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  z-index: 50;
}

.rail-top {
  display: flex;
  flex-direction: column;
  gap: 22px;
}

.brand {
  display: inline-flex;
  align-items: center;
  gap: 10px;
  padding: 4px 10px;
  color: var(--ink);
}

.brand-mark {
  width: 24px;
  height: 24px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.brand-mark svg {
  width: 21px;
  height: 21px;
}

.brand-name {
  font-size: 17px;
  font-weight: 700;
  letter-spacing: 0.01em;
}

.demo-dot {
  font-size: 11px;
  font-weight: 600;
  padding: 2px 7px;
  border-radius: var(--radius-pill);
  background: var(--surface-subtle);
  color: var(--ink-muted);
}

.rail-nav {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.nav-link {
  display: flex;
  align-items: center;
  gap: 11px;
  height: 40px;
  padding: 0 12px;
  border-radius: var(--radius-sm);
  font-size: 14.5px;
  font-weight: 500;
  color: var(--ink-muted);
  transition: background-color 160ms var(--ease-spring), color 160ms ease, box-shadow 160ms ease;
}

.nav-link:hover {
  color: var(--ink);
  background: var(--surface-hover);
}

.nav-link.active {
  background: var(--surface-elevated);
  color: var(--ink);
  font-weight: 600;
  box-shadow: 0 1px 3px rgba(0, 0, 0, 0.08), inset 0 1px 0 rgba(255, 255, 255, 0.05);
}

.nav-icon {
  width: 18px;
  height: 18px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.nav-icon svg {
  width: 18px;
  height: 18px;
}

.rail-foot {
  border-top: 1px solid var(--border);
  padding-top: 14px;
  display: flex;
  align-items: center;
}

/* Pad / Tablet Compact Navigation Rail (768px – 1099px) */
@media (max-width: 1099px) and (min-width: 768px) {
  .nav-shell {
    width: 84px;
    padding: 18px 8px 18px;
    align-items: center;
  }

  .rail-top {
    align-items: center;
    width: 100%;
  }

  .brand {
    padding: 8px;
    border-radius: 12px;
    background: var(--surface-elevated);
    border: 1px solid var(--border);
  }

  .brand-name,
  .demo-dot {
    display: none;
  }

  .rail-nav {
    width: 100%;
    align-items: center;
    gap: 10px;
  }

  .nav-link {
    flex-direction: column;
    justify-content: center;
    height: auto;
    width: 64px;
    padding: 6px 0;
    gap: 4px;
    font-size: 11.5px;
  }

  .nav-link.active {
    background: transparent;
    box-shadow: none;
    color: var(--ink);
  }

  .nav-link.active .nav-icon {
    width: 52px;
    height: 30px;
    border-radius: 15px;
    background: var(--accent-soft);
    color: var(--accent);
  }

  .rail-foot {
    justify-content: center;
    width: 100%;
  }

  .rail-foot :deep(.pill) {
    padding: 4px 8px;
    font-size: 11px;
    white-space: nowrap;
  }

  .rail-foot :deep(.pill-label) {
    display: none;
  }
}

/* Phone Material-3 Bottom Navigation Bar (< 768px) */
@media (max-width: 767px) {
  .nav-shell {
    top: auto;
    left: 0;
    right: 0;
    bottom: 0;
    width: 100%;
    height: auto;
    padding: 8px 10px calc(8px + env(safe-area-inset-bottom, 0px));
    border-right: 0;
    border-top: 1px solid var(--border);
    background: color-mix(in srgb, var(--rail-bg) 94%, transparent);
    backdrop-filter: blur(18px);
    -webkit-backdrop-filter: blur(18px);
    flex-direction: row;
  }

  .rail-top {
    width: 100%;
    gap: 0;
  }

  .brand,
  .rail-foot {
    display: none;
  }

  .rail-nav {
    width: 100%;
    display: grid;
    grid-template-columns: repeat(4, 1fr);
    gap: 4px;
  }

  .nav-link {
    flex-direction: column;
    justify-content: center;
    height: 48px;
    padding: 2px 0;
    gap: 3px;
    font-size: 11.5px;
  }

  .nav-link.active {
    background: transparent;
    box-shadow: none;
    color: var(--ink);
  }

  .nav-link.active .nav-icon {
    width: 54px;
    height: 28px;
    border-radius: 14px;
    background: var(--accent-soft);
    color: var(--accent);
  }
}
</style>
