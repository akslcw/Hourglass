<script setup lang="ts">
defineProps<{ visible: boolean }>()
const emit = defineEmits<{ retry: [] }>()
</script>

<template>
  <div v-if="visible" class="engine-banner" role="alert">
    <div class="banner-inner">
      <span>本地服务未连接，请在终端运行 <code>hourglass run</code></span>
      <button type="button" class="btn btn-sm" @click="emit('retry')">重连</button>
    </div>
  </div>
</template>

<style scoped>
.engine-banner {
  background: var(--danger-soft);
  border-bottom: 1px solid var(--border);
}

.banner-inner {
  max-width: 780px;
  margin: 0 auto;
  padding: 10px 18px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 13px;
  color: var(--danger-text);
  font-weight: 500;
}

.banner-inner code {
  font-family: var(--font-mono);
  padding: 2px 7px;
  border-radius: 6px;
  background: var(--surface);
  color: var(--ink);
}
</style>
