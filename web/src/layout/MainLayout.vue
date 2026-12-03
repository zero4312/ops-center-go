<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useUserStore } from '@/stores/user'
import { useAppStore } from '@/stores/app'
import { menus, ROLE_LABELS, ROLE_TAG } from '@/utils/constants'
import ChangePasswordDialog from '@/components/ChangePasswordDialog.vue'

const userStore = useUserStore()
const appStore = useAppStore()
const route = useRoute()
const router = useRouter()

const view = computed(() => (route.name as string) || 'overview')
const roleLabel = computed(() => ROLE_LABELS[userStore.me.role] || userStore.me.role)
const roleTag = computed(() => ROLE_TAG[userStore.me.role] || 'blue')
const pwdDialog = ref(false)

function go(key: string) {
  if (route.name !== key) router.push('/' + key)
}

function logout() {
  userStore.logout()
  router.push('/overview')
}

function openPasswordDialog() {
  pwdDialog.value = true
}

let timer: number | null = null
function startPolling() {
  appStore.pollRunning()
  if (timer) window.clearTimeout(timer)
  timer = window.setTimeout(startPolling, 3000)
}
function stopPolling() {
  if (timer) {
    window.clearTimeout(timer)
    timer = null
  }
}

onMounted(() => {
  userStore.loadMe()
  appStore.loadApps()
  appStore.loadEnvs()
  startPolling()
})
onUnmounted(stopPolling)
</script>

<template>
  <div style="height: 100%">
    <div class="oc-header">
      <div class="oc-logo">ops<span>-center</span></div>

      <!-- 全局应用切换 -->
      <a-select v-model:value="appStore.currentAppId" class="oc-app-select" allow-clear
                placeholder="全部应用" show-search
                :filter-option="(input: string, option: any) => String(option.label || '').toLowerCase().includes(input.toLowerCase())">
        <a-select-option :value="null">全部应用</a-select-option>
        <a-select-option v-for="a in appStore.apps" :key="a.id" :value="a.id"
                         :label="a.name + '（' + a.stats.total + '）'">
          {{ a.name }}（{{ a.stats.total }}）
        </a-select-option>
      </a-select>

      <a-select v-model:value="appStore.currentEnv" allow-clear placeholder="全部环境"
                style="width: 120px; margin-left: 8px">
        <a-select-option value="">全部环境</a-select-option>
        <a-select-option v-for="e in appStore.envs" :key="e" :value="e">{{ e }}</a-select-option>
      </a-select>

      <!-- 运行中任务提示 -->
      <a-tag v-if="appStore.runningCount > 0" color="orange" style="margin-left: 12px; cursor: pointer"
             @click="go('tasks')">
        <LoadingOutlined spin style="margin-right: 4px" />
        {{ appStore.runningCount }} 个任务执行中
      </a-tag>

      <div class="oc-header-right">
        <a-button size="small" :loading="appStore.syncing" @click="appStore.syncAll">
          <template #icon><SyncOutlined /></template>
          同步资源
        </a-button>
        <a-dropdown trigger="click">
          <div class="oc-user">
            <UserOutlined />
            <span>{{ userStore.me.username }}</span>
            <a-tag :color="roleTag">{{ roleLabel }}</a-tag>
          </div>
          <template #overlay>
            <a-menu>
              <a-menu-item key="password" @click="openPasswordDialog">修改密码</a-menu-item>
              <a-menu-divider />
              <a-menu-item key="logout" @click="logout">退出登录</a-menu-item>
            </a-menu>
          </template>
        </a-dropdown>
      </div>
    </div>

    <div class="oc-body">
      <div class="oc-sidebar">
        <template v-for="(group, gi) in menus" :key="gi">
          <div class="oc-menu-group">{{ group.title }}</div>
          <div v-for="m in group.items" :key="m.key" class="oc-menu-item"
               :class="{ active: view === m.key }" @click="go(m.key)">
            <component :is="m.icon" />
            <span>{{ m.label }}</span>
          </div>
        </template>
      </div>

      <div class="oc-main">
        <router-view />
      </div>
    </div>

    <ChangePasswordDialog :open="pwdDialog" @update:open="pwdDialog = $event" />
  </div>
</template>
