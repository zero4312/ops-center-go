<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import api from '@/api'
import { fmtTime } from '@/utils'
import { useAppStore } from '@/stores/app'

const appStore = useAppStore()
const rows = ref<any[]>([])
const total = ref(0)
const loading = ref(false)
const q = reactive({ keyword: '', page: 1, page_size: 50 })

async function load(page?: number) {
  if (page) q.page = page
  loading.value = true
  try {
    const r: any = await api.listResources({
      only_deleted: true,
      keyword: q.keyword || undefined,
      page: q.page,
      page_size: q.page_size
    })
    // 按释放时间倒序，最近释放的排在最前
    const items = (r.items || []).slice().sort((a: any, b: any) => {
      const ta = a.released_at ? String(a.released_at) : ''
      const tb = b.released_at ? String(b.released_at) : ''
      return tb.localeCompare(ta)
    })
    rows.value = items
    total.value = r.total
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div>
    <h2 class="page-title">
      已释放资源
      <a-tag color="blue" style="margin-left: 8px">{{ total }} 条记录</a-tag>
    </h2>
    <a-alert type="info" show-icon banner style="margin-bottom: 12px"
             message="以下资源在云上已被删除，自动从「资源清单」移出并保留在此记录释放时间，仅供追溯，不可操作。" />
    <div class="oc-toolbar">
      <a-input v-model:value="q.keyword" placeholder="实例名 / ID 搜索" allow-clear style="width: 220px"
               @pressEnter="load(1)" @change="(e: any) => { if (!e.target.value) load(1) }">
        <template #prefix><SearchOutlined /></template>
      </a-input>
      <a-button @click="load(1)"><template #icon><SearchOutlined /></template>查询</a-button>
      <div class="oc-spacer"></div>
      <span class="text-muted">按释放时间倒序</span>
    </div>

    <div class="oc-card" style="padding: 8px 0">
      <a-table :data-source="rows" :loading="loading" bordered size="small" stripe
               :pagination="false" row-key="id" :scroll="{ x: 1200 }">
        <a-table-column title="实例名称" data-index="resource_name" :width="200" ellipsis>
          <template #default="{ record }">
            <span :title="record.resource_name">{{ record.resource_name || record.resource_id }}</span>
          </template>
        </a-table-column>
        <a-table-column title="类型" :width="70">
          <template #default="{ record }">
            <a-tag :color="record.resource_type === 'ECS' ? 'blue' : 'green'">{{ record.resource_type }}</a-tag>
          </template>
        </a-table-column>
        <a-table-column title="云账号" data-index="account_name" :width="150" ellipsis />
        <a-table-column title="状态" :width="100">
          <template #default><a-tag color="orange">下线归档</a-tag></template>
        </a-table-column>
        <a-table-column title="应用" data-index="app_name" :width="140" ellipsis />
        <a-table-column title="实例ID" data-index="resource_id" :width="160" ellipsis />
        <a-table-column title="释放时间" :width="170">
          <template #default="{ record }">{{ fmtTime(record.released_at) }}</template>
        </a-table-column>
        <a-table-column title="上次同步" :width="170">
          <template #default="{ record }">{{ fmtTime(record.last_sync_at) }}</template>
        </a-table-column>
      </a-table>
    </div>

    <div style="display: flex; justify-content: flex-end; align-items: center">
      <span class="text-muted" style="margin-right: 12px">共 {{ total }} 条</span>
      <a-pagination :total="total" :page-size="q.page_size" :current="q.page"
                    :show-size-changer="false" @change="(p: number) => load(p)" />
    </div>
  </div>
</template>
