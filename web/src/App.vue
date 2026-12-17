<script setup lang="ts">
import { RouterView } from 'vue-router'
import AppHeader from './components/AppHeader.vue'
import EngineBanner from './components/EngineBanner.vue'
import ToastContainer from './components/ToastContainer.vue'
import { useAppState } from './composables/useAppState'
import { useVisibilityPoll } from './composables/useVisibilityPoll'

const { unreachable, refreshStatus } = useAppState()

// Poll /api/status every 15s only while tab is visible
useVisibilityPoll(refreshStatus, 15_000, true)
</script>

<template>
  <div class="app-shell">
    <AppHeader />
    <EngineBanner :visible="unreachable" @retry="refreshStatus" />
    <div class="page-container">
      <RouterView />
    </div>
    <ToastContainer />
  </div>
</template>

<style scoped>
.app-shell {
  min-height: 100vh;
}
</style>
