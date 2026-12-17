<script setup lang="ts">
defineProps<{
  visible: boolean
}>()

defineEmits<{
  retry: []
}>()
</script>

<template>
  <div v-if="visible" class="engine-banner" role="alert">
    <div class="engine-banner-inner">
      <div class="engine-banner-copy">
        <span class="banner-dot" aria-hidden="true"></span>
        <div>
          <strong>引擎未运行</strong>
          <span class="banner-hint">
            无法连接到本地 Hourglass 引擎，请在终端运行 <code>hourglass run</code> 启动服务。
          </span>
        </div>
      </div>
      <button type="button" class="btn btn-sm" @click="$emit('retry')">重试连接</button>
    </div>
  </div>
</template>

<style scoped>
.engine-banner {
  background: var(--warn-soft);
  border-bottom: 1px solid var(--border);
}

.engine-banner-inner {
  max-width: 1200px;
  margin: 0 auto;
  padding: 10px 20px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.engine-banner-copy {
  display: flex;
  align-items: center;
  gap: 10px;
  font-size: 13.5px;
}

.banner-dot {
  width: 9px;
  height: 9px;
  border-radius: 50%;
  background: var(--warn);
  flex-shrink: 0;
}

.banner-hint {
  margin-left: 8px;
  color: var(--ink-secondary);
}

code {
  font-family: var(--font-mono);
  font-size: 12.5px;
  padding: 1px 6px;
  border-radius: 5px;
  background: var(--surface);
  border: 1px solid var(--border);
}
</style>
