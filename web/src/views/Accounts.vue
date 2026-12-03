<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { message } from 'ant-design-vue'
import api from '@/api'
import { fmtTime, confirmDialog } from '@/utils'
import { useUserStore } from '@/stores/user'
import { useAppStore } from '@/stores/app'

const userStore = useUserStore()
const appStore = useAppStore()

const rows = ref<any[]>([])
const providers = ref<any[]>([])
const loading = ref(false)
const saving = ref(false)
const testingId = ref<number | null>(null)
const syncingId = ref<number | null>(null)

function blankForm() {
  return {
    id: null as number | null, name: '', provider: 'alibaba', region: 'cn-shanghai',
    access_key_id: '', access_key_secret: '', remark: ''
  }
}
const form = reactive(blankForm())
const vpcText = ref('')
const dialog = ref(false)

async function load() {
  loading.value = true
  try {
    const r: any = await api.listAccounts()
    rows.value = r.items || []
    providers.value = r.providers || []
  } finally {
    loading.value = false
  }
}

function openCreate() {
  Object.assign(form, blankForm())
  vpcText.value = ''
  dialog.value = true
}

function openEdit(row: any) {
  Object.assign(form, {
    id: row.id, name: row.name, provider: row.provider, region: row.region,
    access_key_id: row.access_key_id, access_key_secret: '', remark: row.remark
  })
  vpcText.value = (row.vpc_ids || []).join(',')
  dialog.value = true
}

async function save() {
  const payload: any = {
    name: form.name, provider: form.provider, region: form.region,
    access_key_id: form.access_key_id,
    vpc_ids: vpcText.value.split(',').map((s) => s.trim()).filter(Boolean),
    remark: form.remark
  }
  if (form.access_key_secret) payload.access_key_secret = form.access_key_secret
  saving.value = true
  try {
    if (form.id) await api.updateAccount(form.id, payload)
    else await api.createAccount(payload)
    message.success('已保存，建议立即测试连接')
    dialog.value = false
    load()
  } finally {
    saving.value = false
  }
}

async function test(row: any) {
  testingId.value = row.id
  try {
    const r: any = await api.testAccount(row.id)
    if (r.ok) message.success(r.message)
    else message.error(r.message)
    load()
  } finally {
    testingId.value = null
  }
}

async function sync(row: any) {
  syncingId.value = row.id
  try {
    const r: any = await api.syncAccount(row.id)
    message.success(r.message || '同步完成')
    load()
    appStore.loadApps()
  } finally {
    syncingId.value = null
  }
}

async function toggleAccount(row: any, v: boolean) {
  await api.updateAccount(row.id, { enabled: v })
  load()
}

async function remove(row: any) {
  const ok = await confirmDialog('警告', `删除云账号「${row.name}」及其下所有资源记录？`,
    { okText: '删除', cancelText: '取消', danger: true })
  if (!ok) return
  await api.deleteAccount(row.id)
  message.success('已删除')
  load()
  appStore.loadApps()
}

onMounted(load)
</script>

<template>
  <div>
    <h2 class="page-title">云账号管理</h2>
    <div class="oc-toolbar">
      <span class="text-muted" style="font-size: 13px">
        通过接入不同账号的 AK 扩展纳管范围；请使用 RAM 子用户最小权限 AK，勿用主账号 AK
      </span>
      <div class="oc-spacer"></div>
      <a-button type="primary" :disabled="!userStore.isAdmin" @click="openCreate">
        <template #icon><PlusOutlined /></template>新增账号
      </a-button>
    </div>
    <div class="oc-card" style="padding: 8px 0">
      <a-table :data-source="rows" :loading="loading" bordered size="small" stripe
               :pagination="false" row-key="id" :scroll="{ x: 1600 }">
        <a-table-column title="名称" data-index="name" :width="150" ellipsis />
        <a-table-column title="厂商" :width="90">
          <template #default="{ record }">
            <a-tag :color="record.provider === 'alibaba' ? 'blue' : 'green'">{{ record.provider_label }}</a-tag>
          </template>
        </a-table-column>
        <a-table-column title="地域" data-index="region" :width="130" />
        <a-table-column title="AccessKey" data-index="access_key_id" :width="180" ellipsis />
        <a-table-column title="密钥(SK)" data-index="access_key_secret_masked" :width="160" ellipsis />
        <a-table-column title="资源数" :width="120">
          <template #default="{ record }">
            <span>ECS {{ (record.resource_counts || {}).ECS || 0 }} / RDS {{ (record.resource_counts || {}).RDS || 0 }}</span>
          </template>
        </a-table-column>
        <a-table-column title="连接检查" :width="140">
          <template #default="{ record }">
            <a-tooltip :title="record.last_check_msg || ''" :disabled="!record.last_check_msg">
              <a-tag v-if="record.last_check_ok === true" color="green">正常</a-tag>
              <a-tag v-else-if="record.last_check_ok === false" color="red">失败</a-tag>
              <span v-else class="text-muted">未检测</span>
            </a-tooltip>
          </template>
        </a-table-column>
        <a-table-column title="最近同步" :width="170">
          <template #default="{ record }">{{ fmtTime(record.last_sync_at) }}</template>
        </a-table-column>
        <a-table-column title="启用" :width="80">
          <template #default="{ record }">
            <a-switch :checked="record.enabled" size="small" :disabled="!userStore.isAdmin"
                      @change="(v: any) => toggleAccount(record, v)" />
          </template>
        </a-table-column>
        <a-table-column title="操作" :width="230" fixed="right">
          <template #default="{ record }">
            <a-button type="link" size="small" :loading="testingId === record.id" :disabled="!userStore.canOperate"
                      @click="test(record)">测试</a-button>
            <a-button type="link" size="small" :loading="syncingId === record.id" :disabled="!userStore.canOperate"
                      @click="sync(record)">同步</a-button>
            <a-button type="link" size="small" :disabled="!userStore.isAdmin" @click="openEdit(record)">编辑</a-button>
            <a-button type="link" size="small" danger :disabled="!userStore.isAdmin" @click="remove(record)">删除</a-button>
          </template>
        </a-table-column>
      </a-table>
    </div>

    <a-modal v-model:open="dialog" :title="form.id ? '编辑账号' : '新增云账号'" :width="560"
             ok-text="保存" cancel-text="取消" :confirm-loading="saving" @ok="save">
      <a-form :label-col="{ span: 5 }" :wrapper-col="{ span: 19 }" style="margin-top: 12px">
        <a-form-item label="账号名称"><a-input v-model:value="form.name" placeholder="如：阿里云-生产A" /></a-form-item>
        <a-form-item label="云厂商">
          <a-select v-model:value="form.provider" style="width: 100%" :disabled="!!form.id">
            <a-select-option v-for="p in providers" :key="p.value" :value="p.value">{{ p.label }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="地域"><a-input v-model:value="form.region" placeholder="如：cn-shanghai / cn-beijing" /></a-form-item>
        <a-form-item label="AccessKeyId"><a-input v-model:value="form.access_key_id" placeholder="AK" /></a-form-item>
        <a-form-item label="AccessKeySecret">
          <a-input-password v-model:value="form.access_key_secret"
                            :placeholder="form.id ? '留空表示不修改' : 'SK'" />
        </a-form-item>
        <a-form-item label="限定 VPC">
          <a-input v-model:value="vpcText" placeholder="多个 VPC 用逗号分隔，留空表示不限" />
        </a-form-item>
        <a-form-item label="备注"><a-input v-model:value="form.remark" /></a-form-item>
      </a-form>
    </a-modal>
  </div>
</template>
