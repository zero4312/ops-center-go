<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { message } from 'ant-design-vue'
import api from '@/api'
import { useAppStore } from '@/stores/app'
import { useUserStore } from '@/stores/user'
import { powerStateMeta } from '@/utils/constants'
import { confirmDialog } from '@/utils'

const appStore = useAppStore()
const userStore = useUserStore()
const router = useRouter()

const rows = ref<any[]>([])
const total = ref(0)
const loading = ref(false)
const refreshing = ref(false)
const accounts = ref<any[]>([])
const selected = ref<any[]>([])
const q = reactive({
  resource_type: '', power_state: '', account_id: '', keyword: '', page: 1, page_size: 50
})

const selectedRowKeys = computed(() => selected.value.map((r) => r.id))
const rowSelection = computed(() => ({
  selectedRowKeys: selectedRowKeys.value,
  onChange: (_keys: any[], selectedRows: any[]) => { selected.value = selectedRows }
}))

async function load(page?: number) {
  if (page) q.page = page
  loading.value = true
  try {
    const r: any = await api.listResources({
      app_id: appStore.currentAppId || undefined,
      env: appStore.currentEnv || undefined,
      resource_type: q.resource_type || undefined,
      power_state: q.power_state || undefined,
      account_id: q.account_id || undefined,
      keyword: q.keyword || undefined,
      page: q.page,
      page_size: q.page_size
    })
    rows.value = r.items || []
    total.value = r.total || 0
  } finally {
    loading.value = false
  }
}

async function loadOptions() {
  const r: any = await api.listAccounts()
  accounts.value = r.items || []
}

async function refreshStatus() {
  refreshing.value = true
  try {
    const r: any = await api.refreshStatus(selected.value.map((r) => r.id))
    message.success(`刷新完成：成功 ${r.succeed}，失败 ${r.failed}`)
    load()
  } finally {
    refreshing.value = false
  }
}

async function toggleManaged(row: any, v: boolean) {
  await api.updateResource(row.id, { managed: v })
  row.managed = v
  message.success(v ? '已纳入开关机范围' : '已排除出开关机范围')
}

/* 归属绑定对话框（单个 / 批量，支持新建应用） */
const bindDialog = ref(false)
const bindMode = ref<'row' | 'batch'>('row')
const bindRow = ref<any>({})
const bindAppId = ref<number | null>(null)
const bindCreateNew = ref(false)
const bindLoading = ref(false)
const bindNewApp = reactive({ name: '', code: '', owner: '' })

function openBind(row: any) {
  bindMode.value = 'row'
  bindRow.value = row
  bindAppId.value = row.app_id
  bindCreateNew.value = false
  Object.assign(bindNewApp, { name: '', code: '', owner: '' })
  bindDialog.value = true
}

function openBatchBind() {
  if (!selected.value.length) return
  bindMode.value = 'batch'
  bindAppId.value = null
  bindCreateNew.value = false
  Object.assign(bindNewApp, { name: '', code: '', owner: '' })
  bindDialog.value = true
}

async function doBind() {
  const ids = bindMode.value === 'batch' ? selected.value.map((r) => r.id) : [bindRow.value.id]
  if (!ids.length) return
  bindLoading.value = true
  try {
    if (bindCreateNew.value) {
      if (!bindNewApp.name || !bindNewApp.code) {
        message.warning('请填写新应用的名称与编码')
        return
      }
      const created: any = await api.createApp({ ...bindNewApp })
      const r: any = await api.batchAssign({ resource_ids: ids, app_id: created.id })
      message.success(r.message || '已更新归属')
    } else {
      const r: any = await api.batchAssign({ resource_ids: ids, app_id: bindAppId.value || null })
      message.success(r.message || '已更新归属')
    }
    bindDialog.value = false
    selected.value = []
    load()
    appStore.loadApps()
  } finally {
    bindLoading.value = false
  }
}

function confirmOperate(action: 'start' | 'stop', label: string) {
  const actionText = action === 'start' ? '开机' : '节省关机'
  return confirmDialog(
    '操作确认',
    `确定对「${label}」执行【${actionText}】吗？节省关机将回收计算资源以降低费用，开机可能因库存不足失败。`,
    { okText: '确定', cancelText: '取消', danger: action === 'stop' }
  )
}

async function operate(action: 'start' | 'stop') {
  if (!selected.value.length) return
  if (!(await confirmOperate(action, `${selected.value.length} 个资源`))) return
  const r: any = await api.execute({ action, resource_ids: selected.value.map((r) => r.id) })
  message.success(r.message)
  selected.value = []
  appStore.pollRunning()
  router.push('/tasks')
}

async function operateOne(action: 'start' | 'stop', row: any) {
  if (!(await confirmOperate(action, row.resource_name))) return
  const r: any = await api.execute({ action, resource_ids: [row.id] })
  message.success(r.message)
  appStore.pollRunning()
}

async function operateApp(action: 'start' | 'stop') {
  if (!appStore.currentAppId) return
  const app = appStore.apps.find((a) => a.id === appStore.currentAppId)
  const label = app ? app.name : '全部资源'
  if (!(await confirmOperate(action, '本应用 ' + label))) return
  const r: any = await api.execute({ action, app_id: appStore.currentAppId })
  message.success(r.message)
  appStore.pollRunning()
  router.push('/tasks')
}

watch(() => appStore.currentAppId, () => load(1))
watch(() => appStore.currentEnv, () => load(1))
onMounted(() => {
  loadOptions()
  load()
})
</script>

<template>
  <div>
    <h2 class="page-title">资源清单</h2>
    <div class="oc-toolbar">
      <a-select v-model:value="q.resource_type" allow-clear placeholder="资源类型" style="width: 120px" @change="load(1)">
        <a-select-option value="ECS">ECS</a-select-option>
        <a-select-option value="RDS">RDS</a-select-option>
      </a-select>
      <a-select v-model:value="q.power_state" allow-clear placeholder="状态" style="width: 120px" @change="load(1)">
        <a-select-option value="running">运行中</a-select-option>
        <a-select-option value="stopped">已停止</a-select-option>
        <a-select-option value="other">其他</a-select-option>
      </a-select>
      <a-select v-model:value="q.account_id" allow-clear placeholder="云账号" style="width: 150px" @change="load(1)">
        <a-select-option v-for="a in accounts" :key="a.id" :value="a.id">{{ a.name }}</a-select-option>
      </a-select>
      <a-input v-model:value="q.keyword" placeholder="实例名 / ID / IP 搜索" allow-clear style="width: 200px"
               @pressEnter="load(1)" @change="(e: any) => { if (!e.target.value) load(1) }">
        <template #prefix><SearchOutlined /></template>
      </a-input>
      <a-button @click="load(1)"><template #icon><SearchOutlined /></template>查询</a-button>
      <div class="oc-spacer"></div>
      <a-button :loading="refreshing" :disabled="!userStore.canOperate" @click="refreshStatus">
        <template #icon><ReloadOutlined /></template>刷新状态
      </a-button>
      <a-button type="primary" :disabled="!selected.length || !userStore.canOperate" @click="operate('start')">
        <template #icon><PlayCircleOutlined /></template>开机 ({{ selected.length }})
      </a-button>
      <a-button type="primary" danger :disabled="!selected.length || !userStore.canOperate" @click="operate('stop')">
        <template #icon><PauseCircleOutlined /></template>节省关机 ({{ selected.length }})
      </a-button>
      <a-button :disabled="!selected.length || !userStore.canOperate" @click="openBatchBind">
        <template #icon><LinkOutlined /></template>关联应用 ({{ selected.length }})
      </a-button>
      <a-dropdown-button v-if="appStore.currentAppId" type="primary" :disabled="!userStore.canOperate"
                         @click="operateApp('stop')">
        本应用节省关机
        <template #overlay>
          <a-menu>
            <a-menu-item key="stop" @click="operateApp('stop')">应用整体节省关机</a-menu-item>
            <a-menu-item key="start" @click="operateApp('start')">应用整体开机</a-menu-item>
          </a-menu>
        </template>
        <template #icon><DownOutlined /></template>
      </a-dropdown-button>
    </div>

    <div class="oc-card" style="padding: 8px 0">
      <a-table :data-source="rows" :loading="loading" :row-selection="rowSelection" bordered
               size="small" row-key="id" :pagination="false" :scroll="{ x: 1900 }">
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
        <a-table-column title="应用" :width="140">
          <template #default="{ record }">
            <span :style="{ color: record.app_id ? '#303133' : '#c0c4cc' }">
              {{ record.app_name }}
              <a-tag v-if="record.is_manual" style="margin-left: 2px">手工</a-tag>
            </span>
          </template>
        </a-table-column>
        <a-table-column title="状态" :width="90">
          <template #default="{ record }">
            <span>
              <span class="dot" :class="'dot-' + record.power_state"></span>
              {{ (powerStateMeta[record.power_state] || {}).text || record.status }}
            </span>
          </template>
        </a-table-column>
        <a-table-column title="环境" data-index="env" :width="70" />
        <a-table-column title="实例规格" :width="150" ellipsis>
          <template #default="{ record }">
            <span :title="record.engine_version ? '引擎版本：' + record.engine_version : ''">{{ record.spec || '-' }}</span>
          </template>
        </a-table-column>
        <a-table-column title="CPU(核)" :width="80">
          <template #default="{ record }">{{ record.cpu != null ? record.cpu : '-' }}</template>
        </a-table-column>
        <a-table-column title="内存(GB)" :width="80">
          <template #default="{ record }">{{ record.memory_gb != null ? record.memory_gb : '-' }}</template>
        </a-table-column>
        <a-table-column title="计费" :width="90">
          <template #default="{ record }">{{ record.charge_label || '-' }}</template>
        </a-table-column>
        <a-table-column title="内网IP" data-index="private_ip" :width="130" ellipsis />
        <a-table-column title="停机可省" :width="95">
          <template #default="{ record }">
            <a-tooltip :title="record.stop_saving_reason || ''" :disabled="!record.stop_saving_reason">
              <a-tag v-if="record.stop_saving === true" color="orange">可省</a-tag>
              <a-tag v-else-if="record.stop_saving === false">不省</a-tag>
              <span v-else class="text-muted">未知</span>
            </a-tooltip>
          </template>
        </a-table-column>
        <a-table-column title="纳管" :width="80">
          <template #default="{ record }">
            <a-switch :checked="record.managed" size="small" :disabled="!userStore.canOperate"
                      @change="(v: any) => toggleManaged(record, v)" />
          </template>
        </a-table-column>
        <a-table-column title="操作" :width="180" fixed="right">
          <template #default="{ record }">
            <a-button type="link" size="small" :disabled="!userStore.canOperate" @click="operateOne('start', record)">开机</a-button>
            <a-button type="link" size="small" danger :disabled="!userStore.canOperate" @click="operateOne('stop', record)">节省关机</a-button>
            <a-button type="link" size="small" :disabled="!userStore.canOperate" @click="openBind(record)">归属</a-button>
          </template>
        </a-table-column>
      </a-table>
    </div>

    <div style="display: flex; justify-content: flex-end; align-items: center">
      <span class="text-muted" style="margin-right: 12px">共 {{ total }} 条</span>
      <a-pagination :total="total" :page-size="q.page_size" :current="q.page"
                    :show-size-changer="false" @change="(p: number) => load(p)" />
    </div>

    <!-- 归属绑定对话框 -->
    <a-modal v-model:open="bindDialog" :title="bindMode === 'batch' ? '批量关联应用' : '资源归属应用'" :width="500"
             ok-text="确定" cancel-text="取消" :confirm-loading="bindLoading" @ok="doBind">
      <p style="margin: 0 0 12px; font-size: 13px; color: #606266">
        <template v-if="bindMode === 'batch'">
          已选 <b>{{ selected.length }}</b> 个资源：
          <span class="text-muted" style="font-size: 12px">
            {{ selected.slice(0, 3).map((r) => r.resource_name).join('、') }}{{ selected.length > 3 ? ' 等' : '' }}
          </span>
        </template>
        <template v-else>
          资源：<b>{{ bindRow.resource_name }}</b>（{{ bindRow.resource_id }}）<br>
          <span style="color: #909399">当前归属：{{ bindRow.app_name }}{{ bindRow.is_manual ? '（手工）' : '' }}</span>
        </template>
      </p>
      <a-form :label-col="{ span: 4 }" :wrapper-col="{ span: 20 }">
        <a-form-item label="目标应用">
          <a-select v-model:value="bindAppId" allow-clear show-search :disabled="bindCreateNew"
                    placeholder="选择应用（清空=恢复自动解析）" style="width: 100%">
            <a-select-option v-for="a in appStore.apps" :key="a.id" :value="a.id">{{ a.name }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item :wrapper-col="{ offset: 4, span: 20 }">
          <a-checkbox v-model:checked="bindCreateNew">新建应用并关联</a-checkbox>
        </a-form-item>
        <template v-if="bindCreateNew">
          <a-form-item label="应用名称" required>
            <a-input v-model:value="bindNewApp.name" placeholder="如 APC-DEMO" :maxlength="128" />
          </a-form-item>
          <a-form-item label="应用编码" required>
            <a-input v-model:value="bindNewApp.code" placeholder="如 DEMO（唯一）" :maxlength="128" />
          </a-form-item>
          <a-form-item label="负责人">
            <a-input v-model:value="bindNewApp.owner" placeholder="选填" :maxlength="64" />
          </a-form-item>
        </template>
      </a-form>
      <a-alert v-if="!bindCreateNew" type="info" show-icon
               message="手工关联优先于按实例名自动解析；清空选择可恢复自动解析。" />
    </a-modal>
  </div>
</template>
