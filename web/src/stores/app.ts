/* 应用状态：全局应用/环境筛选、运行中任务、同步资源 */
import { defineStore } from 'pinia'
import { ref } from 'vue'
import { message } from 'ant-design-vue'
import api from '@/api'
import type { AppItem } from '@/types'

export const useAppStore = defineStore('app', () => {
  const apps = ref<AppItem[]>([])
  const envs = ref<string[]>([])
  const currentAppId = ref<number | null>(null)
  const currentEnv = ref('')
  const runningCount = ref(0)
  const syncing = ref(false)

  async function loadApps() {
    const r: any = await api.listApps()
    // 仅保留启用中的应用，停用的不进入资源筛选下拉 / 关联应用选择
    apps.value = (r.items || []).filter((a: AppItem) => a.enabled)
  }

  async function loadEnvs() {
    const r: any = await api.environments()
    envs.value = r.items || []
  }

  async function pollRunning() {
    try {
      const r: any = await api.runningTasks()
      runningCount.value = r.count || 0
    } catch {
      // 轮询失败静默处理，避免干扰用户
    }
  }

  async function syncAll() {
    syncing.value = true
    try {
      const r: any = await api.syncAll()
      message.success(`同步完成：成功 ${r.succeed}/${r.total} 个账号`)
      await loadApps()
    } finally {
      syncing.value = false
    }
  }

  return { apps, envs, currentAppId, currentEnv, runningCount, syncing, loadApps, loadEnvs, pollRunning, syncAll }
})
