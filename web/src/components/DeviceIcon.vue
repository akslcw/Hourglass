<script setup lang="ts">
import { computed } from 'vue'

const props = defineProps<{
  platform: string
}>()

const kind = computed<'phone' | 'tablet' | 'windows' | 'linux'>(() => {
  const p = (props.platform || '').toLowerCase()
  if (p.includes('phone') || p === 'android_phone') return 'phone'
  if (p.includes('tablet') || p === 'android_tablet') return 'tablet'
  if (p.includes('win')) return 'windows'
  return 'linux'
})

const label = computed(() => {
  switch (kind.value) {
    case 'phone':
      return 'Android 手机'
    case 'tablet':
      return 'Android 平板'
    case 'windows':
      return 'Windows 设备'
    default:
      return 'Linux 桌面'
  }
})
</script>

<template>
  <span class="device-icon" :title="label" :aria-label="label">
    <svg v-if="kind === 'phone'" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4">
      <rect x="4.5" y="1.75" width="7" height="12.5" rx="1.6" />
      <line x1="7" y1="12" x2="9" y2="12" stroke-linecap="round" />
    </svg>
    <svg v-else-if="kind === 'tablet'" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4">
      <rect x="2.75" y="1.75" width="10.5" height="12.5" rx="1.6" />
      <circle cx="8" cy="12" r="0.6" fill="currentColor" stroke="none" />
    </svg>
    <svg v-else-if="kind === 'windows'" viewBox="0 0 16 16" fill="currentColor">
      <path d="M2 3.4 7.3 2.6v4.8H2V3.4Zm6.1-.9L14 1.6v5.8H8.1V2.5ZM2 8.2h5.3v4.8L2 12.2V8.2Zm6.1 0H14v5.8l-5.9-.9V8.2Z" />
    </svg>
    <svg v-else viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.4">
      <rect x="2" y="2.5" width="12" height="8.5" rx="1.5" />
      <path d="M5.5 13.5h5M8 11v2.5" stroke-linecap="round" />
    </svg>
  </span>
</template>

<style scoped>
.device-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: var(--ink-faint);
  flex-shrink: 0;
}

.device-icon svg {
  width: 13px;
  height: 13px;
}
</style>
