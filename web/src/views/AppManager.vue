<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { message } from 'ant-design-vue'
import api from '@/api'
import { confirmDialog } from '@/utils'
import { useUserStore } from '@/stores/user'
import { useAppStore } from '@/stores/app'

const userStore = useUserStore()
const appStore = useAppStore()

const rows = ref<any[]>([])
const loading = ref(false)
const saving = ref(false)
const createDialog = ref(false)
const form = reactive({ name: '', code: '', owner: '' })

async function load() {
  loading.value = true
  try {
    const r: any = await api.listApps()
    rows.value = r.items || []
  } finally {
    loading.value = false
  }
}

function openCreate() {
  Object.assign(form, { name: '', code: '', owner: '' })
  createDialog.value = true
}

async function create() {
  if (!form.name || !form.code) {
    message.warning('应用名称和编码必填')
    return
  }
  saving.value = true
  try {
    await api.createApp({ name: form.name, code: form.code, owner: form.owner, enabled: true })
    message.success('已创建应用')
    createDialog.value = false
    load()
    appStore.loadApps()
  } finally {
    saving.value = false
  }
}

async function disable(row: any) {
  const ok = await confirmDialog(
    '停用应用',
    `确认停用应用「${row.name}」？其下资源将回退到按实例名自动解析的归属，不再计入概览。`,
    { okText: '停用', cancelText: '取消', danger: true }
  )
  if (!ok) return
  await api.deleteApp(row.id)
  message.success('已停用')
  load()
  appStore.loadApps()
}

async function enable(row: any) {
  await api.updateApp(row.id, { enabled: true })
  message.success('已启用')
  load()
  appStore.loadApps()
}

onMounted(load)
</script>

<template>
  <div>
    <h2 class="page-title">应用管理</h2>
    <a-alert type="info" show-icon style="margin-bottom: 12px"
             message="停用（软删除）的应用不计入概览与资源筛选，其资源回退到按实例名自动解析的归属；可在本页重新启用。" />
    <div class="oc-toolbar">
      <a-button type="primary" :disabled="!userStore.canOperate" @click="openCreate">
        <template #icon><PlusOutlined /></template>新建应用
      </a-button>
      <div class="oc-spacer"></div>
      <span class="text-muted">共 {{ rows.length }} 个应用（含已停用）</span>
    </div>
    <div class="oc-card" style="padding: 8px 0">
      <a-table :data-source="rows" :loading="loading" bordered size="small" stripe
               :pagination="false" row-key="id" :scroll="{ x: 1000 }">
        <a-table-column title="应用名称" data-index="name" :width="170" ellipsis />
        <a-table-column title="编码" data-index="code" :width="140" ellipsis />
        <a-table-column title="负责人" data-index="owner" :width="110" />
        <a-table-column title="资源数" :width="90" align="center">
          <template #default="{ record }">{{ record.stats.total }}</template>
        </a-table-column>
        <a-table-column title="运行中" :width="80" align="center">
          <template #default="{ record }"><span class="text-success">{{ record.stats.running }}</span></template>
        </a-table-column>
        <a-table-column title="已停止" :width="80" align="center">
          <template #default="{ record }"><span class="text-danger">{{ record.stats.stopped }}</span></template>
        </a-table-column>
        <a-table-column title="状态" :width="100">
          <template #default="{ record }">
            <a-tag :color="record.enabled ? 'green' : 'default'">{{ record.enabled ? '启用' : '已停用' }}</a-tag>
          </template>
        </a-table-column>
        <a-table-column title="操作" :width="160" fixed="right">
          <template #default="{ record }">
            <a-button v-if="record.enabled" type="link" size="small" danger :disabled="!userStore.canOperate"
                      @click="disable(record)">停用</a-button>
            <a-button v-else type="link" size="small" :disabled="!userStore.canOperate"
                      @click="enable(record)">启用</a-button>
          </template>
        </a-table-column>
      </a-table>
    </div>

    <a-modal v-model:open="createDialog" title="新建应用" :width="460" ok-text="确定" cancel-text="取消"
             :confirm-loading="saving" @ok="create">
      <a-form :label-col="{ span: 4 }" :wrapper-col="{ span: 20 }" style="margin-top: 12px">
        <a-form-item label="应用名称" required>
          <a-input v-model:value="form.name" :maxlength="128" placeholder="如 APC-DEMO" />
        </a-form-item>
        <a-form-item label="编码" required>
          <a-input v-model:value="form.code" :maxlength="128" placeholder="唯一，如 DEMO" />
        </a-form-item>
        <a-form-item label="负责人">
          <a-input v-model:value="form.owner" :maxlength="64" />
        </a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
