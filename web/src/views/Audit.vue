<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import api from '@/api'
import { fmtTime } from '@/utils'

const rows = ref<any[]>([])
const loading = ref(false)
const q = reactive({ username: '', action: '' })

async function load() {
  loading.value = true
  try {
    const r: any = await api.auditLogs({
      username: q.username || undefined,
      action: q.action || undefined,
      limit: 300
    })
    rows.value = r.items || []
  } finally {
    loading.value = false
  }
}

onMounted(load)
</script>

<template>
  <div>
    <h2 class="page-title">审计日志</h2>
    <div class="oc-toolbar">
      <a-input v-model:value="q.username" placeholder="操作人" allow-clear style="width: 160px"
               @pressEnter="load" @change="(e: any) => { if (!e.target.value) load() }">
        <template #prefix><SearchOutlined /></template>
      </a-input>
      <a-input v-model:value="q.action" placeholder="动作（start/stop/login...）" allow-clear style="width: 220px"
               @pressEnter="load" @change="(e: any) => { if (!e.target.value) load() }">
        <template #prefix><SearchOutlined /></template>
      </a-input>
      <a-button @click="load"><template #icon><SearchOutlined /></template>查询</a-button>
      <a-button @click="load"><template #icon><ReloadOutlined /></template>刷新</a-button>
    </div>
    <div class="oc-card" style="padding: 8px 0">
      <a-table :data-source="rows" :loading="loading" bordered size="small" stripe
               :pagination="false" row-key="id" :scroll="{ x: 1000 }">
        <a-table-column title="时间" :width="170">
          <template #default="{ record }">{{ fmtTime(record.created_at) }}</template>
        </a-table-column>
        <a-table-column title="操作人" data-index="username" :width="120" />
        <a-table-column title="动作" data-index="action" :width="150" />
        <a-table-column title="对象" data-index="target" :width="180" ellipsis />
        <a-table-column title="详情" data-index="detail" ellipsis />
        <a-table-column title="IP" data-index="client_ip" :width="130" />
        <a-table-column title="结果" :width="80">
          <template #default="{ record }">
            <a-tag :color="record.result === 'success' ? 'green' : 'red'">{{ record.result }}</a-tag>
          </template>
        </a-table-column>
      </a-table>
    </div>
  </div>
</template>
