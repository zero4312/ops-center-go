import { createRouter, createWebHistory } from 'vue-router'

/* 路由路径与原前端保持一致 */
const routes = [
  { path: '/', redirect: '/overview' },
  { path: '/overview', name: 'overview', component: () => import('@/views/Overview.vue') },
  { path: '/resources', name: 'resources', component: () => import('@/views/Resources.vue') },
  { path: '/released', name: 'released', component: () => import('@/views/Released.vue') },
  { path: '/tasks', name: 'tasks', component: () => import('@/views/Tasks.vue') },
  { path: '/schedules', name: 'schedules', component: () => import('@/views/Schedules.vue') },
  { path: '/settings', name: 'settings', component: () => import('@/views/Settings.vue') },
  { path: '/accounts', name: 'accounts', component: () => import('@/views/Accounts.vue') },
  { path: '/users', name: 'users', component: () => import('@/views/Users.vue') },
  { path: '/audit', name: 'audit', component: () => import('@/views/Audit.vue') },
  { path: '/appmgr', name: 'appmgr', component: () => import('@/views/AppManager.vue') },
  { path: '/:pathMatch(.*)*', redirect: '/overview' }
]

const router = createRouter({
  history: createWebHistory(),
  routes
})

export default router
