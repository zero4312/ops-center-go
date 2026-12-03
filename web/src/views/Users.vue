<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { message } from 'ant-design-vue'
import api from '@/api'
import { fmtTime, tagColor, confirmDialog } from '@/utils'
import { useUserStore } from '@/stores/user'

const userStore = useUserStore()

const rows = ref<any[]>([])
const roles = ref<any[]>([])
const loading = ref(false)

function blankForm() {
  return { id: null as number | null, username: '', password: '', full_name: '', role: 'readonly', email: '' }
}
const form = reactive(blankForm())
const dialog = ref(false)

async function load() {
  loading.value = true
  try {
    const r: any = await api.listUsers()
    rows.value = r.items || []
    roles.value = r.roles || []
  } finally {
    loading.value = false
  }
}

function openCreate() {
  Object.assign(form, blankForm())
  dialog.value = true
}

function openEdit(row: any) {
  Object.assign(form, {
    id: row.id, username: row.username, password: '', full_name: row.full_name,
    role: row.role, email: row.email
  })
  dialog.value = true
}

async function save() {
  const payload: any = { full_name: form.full_name, role: form.role, email: form.email }
  if (form.id) await api.updateUser(form.id, payload)
  else await api.createUser({ ...payload, username: form.username, password: form.password })
  message.success('已保存')
  dialog.value = false
  load()
}

/* 重置密码弹窗 */
const resetVisible = ref(false)
const resetUser = ref<any>({})
const resetPwd = ref('')
const resetting = ref(false)

function openReset(row: any) {
  resetUser.value = row
  resetPwd.value = ''
  resetVisible.value = true
}

async function doReset() {
  if (resetPwd.value.length < 8) {
    message.warning('至少 8 位')
    return
  }
  resetting.value = true
  try {
    await api.resetPassword(resetUser.value.id, resetPwd.value)
    message.success('密码已重置')
    resetVisible.value = false
  } finally {
    resetting.value = false
  }
}

async function remove(row: any) {
  const ok = await confirmDialog('警告', `删除用户「${row.username}」？`,
    { okText: '删除', cancelText: '取消', danger: true })
  if (!ok) return
  await api.deleteUser(row.id)
  message.success('已删除')
  load()
}

const ROLE_TAG: Record<string, string> = { admin: 'red', operator: 'orange', readonly: 'blue' }

onMounted(load)
</script>

<template>
  <div>
    <h2 class="page-title">用户与权限</h2>
    <div class="oc-toolbar">
      <span class="text-muted" style="font-size: 13px">角色：管理员（全部权限）/ 运维（开关机与策略）/ 只读（仅查看）</span>
      <div class="oc-spacer"></div>
      <a-button type="primary" :disabled="!userStore.isAdmin" @click="openCreate">
        <template #icon><PlusOutlined /></template>新增用户
      </a-button>
    </div>
    <div class="oc-card" style="padding: 8px 0">
      <a-table :data-source="rows" :loading="loading" bordered size="small" stripe
               :pagination="false" row-key="id" :scroll="{ x: 1100 }">
        <a-table-column title="用户名" data-index="username" :width="150" />
        <a-table-column title="姓名" data-index="full_name" :width="140" />
        <a-table-column title="角色" :width="110">
          <template #default="{ record }">
            <a-tag :color="ROLE_TAG[record.role] || 'blue'">{{ record.role_label }}</a-tag>
          </template>
        </a-table-column>
        <a-table-column title="邮箱" data-index="email" :width="160" ellipsis />
        <a-table-column title="状态" :width="90">
          <template #default="{ record }">
            <a-tag :color="record.enabled ? 'green' : 'default'">{{ record.enabled ? '启用' : '停用' }}</a-tag>
          </template>
        </a-table-column>
        <a-table-column title="最后登录" :width="170">
          <template #default="{ record }">{{ fmtTime(record.last_login_at) }}</template>
        </a-table-column>
        <a-table-column title="操作" :width="200" fixed="right">
          <template #default="{ record }">
            <a-button type="link" size="small" :disabled="!userStore.isAdmin" @click="openEdit(record)">编辑</a-button>
            <a-button type="link" size="small" :disabled="!userStore.isAdmin" @click="openReset(record)">重置密码</a-button>
            <a-button type="link" size="small" danger :disabled="!userStore.isAdmin || record.username === userStore.me.username"
                      @click="remove(record)">删除</a-button>
          </template>
        </a-table-column>
      </a-table>
    </div>

    <a-modal v-model:open="dialog" :title="form.id ? '编辑用户' : '新增用户'" :width="480"
             ok-text="保存" cancel-text="取消" @ok="save">
      <a-form :label-col="{ span: 5 }" :wrapper-col="{ span: 19 }" style="margin-top: 12px">
        <a-form-item label="用户名">
          <a-input v-model:value="form.username" :disabled="!!form.id" />
        </a-form-item>
        <a-form-item v-if="!form.id" label="密码">
          <a-input-password v-model:value="form.password" placeholder="至少 8 位" />
        </a-form-item>
        <a-form-item label="姓名"><a-input v-model:value="form.full_name" /></a-form-item>
        <a-form-item label="角色">
          <a-select v-model:value="form.role" style="width: 100%">
            <a-select-option v-for="r in roles" :key="r.value" :value="r.value">{{ r.label }}</a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="邮箱"><a-input v-model:value="form.email" /></a-form-item>
      </a-form>
    </a-modal>

    <a-modal v-model:open="resetVisible" title="重置密码" :width="420" ok-text="确定" cancel-text="取消"
             :confirm-loading="resetting" @ok="doReset">
      <p style="margin: 4px 0 12px; color: #606266">为「{{ resetUser.username }}」设置新密码（至少 8 位）</p>
      <a-input-password v-model:value="resetPwd" placeholder="至少 8 位" />
    </a-modal>
  </div>
</template>
