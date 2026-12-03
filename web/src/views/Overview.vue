<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useAppStore } from '@/stores/app'
import api from '@/api'

const appStore = useAppStore()
const summary = ref<any>({ by_type: {}, stop_saving_count: 0, total: 0 })
const appStats = ref<Record<string, { total: number; running: number; stopped: number }>>({})
const loadingApps = ref(false)

const runningTotal = computed(() =>
  Object.values(summary.value.by_type || {}).reduce((s: number, v: any) => s + (v.running || 0), 0))
const stoppedTotal = computed(() =>
  Object.values(summary.value.by_type || {}).reduce((s: number, v: any) => s + (v.stopped || 0), 0))

async function load() {
  const r: any = await api.summary({ app_id: appStore.currentAppId })
  summary.value = r
  loadAppStats()
}

async function loadAppStats() {
  loadingApps.value = true
  const map: Record<string, { total: number; running: number; stopped: number }> = {}
  const push = (items: any[]) => {
    items.forEach((it) => {
      const name = it.app_name || '未分类'
      if (!map[name]) map[name] = { total: 0, running: 0, stopped: 0 }
      map[name].total += 1
      if (it.power_state === 'running') map[name].running += 1
      else if (it.power_state === 'stopped') map[name].stopped += 1
    })
  }
  const collect = async (page: number, acc: any[]): Promise<any[]> => {
    const r: any = await api.listResources({ app_id: appStore.currentAppId, page, page_size: 500 })
    acc.push(...(r.items || []))
    if (r.items.length < r.page_size || page * r.page_size >= r.total || page >= 20) return acc
    return collect(page + 1, acc)
  }
  try {
    const items = await collect(1, [])
    push(items)
    appStats.value = map
  } finally {
    loadingApps.value = false
  }
}

watch(() => appStore.currentAppId, load)
onMounted(load)
</script>

<template>
  <div>
    <h2 class="page-title">{{ appStore.currentAppId ? '当前应用概览' : '全局概览' }}</h2>
    <a-row :gutter="14">
      <a-col :span="8">
        <div class="oc-card stat-card">
          <div class="stat-value text-primary">{{ summary.total }}</div>
          <div class="stat-label">资源总数</div>
        </div>
      </a-col>
      <a-col :span="8">
        <div class="oc-card stat-card">
          <div class="stat-value text-success">{{ runningTotal }}</div>
          <div class="stat-label">运行中</div>
        </div>
      </a-col>
      <a-col :span="8">
        <div class="oc-card stat-card">
          <div class="stat-value text-danger">{{ stoppedTotal }}</div>
          <div class="stat-label">已停止</div>
        </div>
      </a-col>
    </a-row>

    <div style="margin-top: 16px">
      <h3 style="margin: 0 0 12px; font-size: 15px">
        按应用
        <span class="text-muted" style="font-size: 12px; font-weight: normal; margin-left: 8px">
          共 {{ Object.keys(appStats).length }} 个应用
        </span>
      </h3>
      <a-spin :spinning="loadingApps">
        <div style="display: flex; flex-wrap: wrap; gap: 10px">
          <div v-for="(v, name) in appStats" :key="name" class="app-block" style="flex: 0 0 calc(12.5% - 9px); min-width: 120px">
            <div class="app-name" :title="name">{{ name }}</div>
            <div class="app-sub">
              <span class="text-muted">共 {{ v.total }} · </span>
              <span class="text-success">运行 {{ v.running }}</span>
              <span class="text-muted"> · </span>
              <span class="text-danger">停止 {{ v.stopped }}</span>
            </div>
          </div>
        </div>
      </a-spin>
      <a-empty v-if="!loadingApps && !Object.keys(appStats).length" description="暂无资源" :image-size="60" />
    </div>
  </div>
</template>
