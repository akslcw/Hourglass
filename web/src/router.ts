import { createRouter, createWebHistory } from 'vue-router'
import TodayView from './views/TodayView.vue'
import ReviewView from './views/ReviewView.vue'
import GoalsView from './views/GoalsView.vue'
import SettingsView from './views/SettingsView.vue'

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    { path: '/', name: 'today', component: TodayView },
    { path: '/review', name: 'review', component: ReviewView },
    { path: '/goals', name: 'goals', component: GoalsView },
    { path: '/settings', name: 'settings', component: SettingsView },
    { path: '/trends', redirect: '/review' },
    { path: '/plan', redirect: '/goals' },
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
  scrollBehavior() {
    return { top: 0 }
  },
})
