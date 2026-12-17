<script setup lang="ts">
defineProps<{
  visible: boolean
}>()

const emit = defineEmits<{
  retry: []
}>()
</script>

<template>
  <div v-if="visible" class="engine-banner" role="alert">
    <div class="banner-inner">
      <div class="banner-copy">
        <span class="mod-tag">离线</span>
        <strong>本地引擎未运行</strong>
        <span>请在终端执行 <code>hourglass run</code> 启动采集与数据库服务。</span>
      </div>
      <button type="button" class="btn btn-sm" @click="emit('retry')">重新连接</button>
    </div>
  </div>
</template>

<style scoped>
.engine-banner {
  background: var(--surface-drift);
  border-bottom: 1px solid var(--accent);
}

.banner-inner {
  max-width: 1480px;
  margin: 0 auto;
  padding: 6px 10px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.banner-copy {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 12.5px;
  color: var(--ink);
}

.banner-copy code {
  font-family: var(--font-mono);
  padding: 1px 6px;
  background: var(--surface);
  border: 1px solid var(--border-strong);
  font-weight: 700;
}
</style>
