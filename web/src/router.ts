import { createRouter, createWebHistory } from 'vue-router'
import TodayView from './views/TodayView.vue'
import PlanView from './views/PlanView.vue'
import TrendsView from './views/TrendsView.vue'
import SettingsView from './views/SettingsView.vue'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'today', component: TodayView },
    { path: '/plan', name: 'plan', component: PlanView },
    { path: '/trends', name: 'trends', component: TrendsView },
    { path: '/settings', name: 'settings', component: SettingsView },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
  scrollBehavior() {
    return { top: 0 }
  },
})
