<script setup lang="ts">
import { ref } from 'vue'
import { message } from 'ant-design-vue'
import { useRouter } from 'vue-router'
import { useUserStore } from '@/stores/user'
import { useAppStore } from '@/stores/app'

const username = ref('admin')
const password = ref('')
const loading = ref(false)
const userStore = useUserStore()
const appStore = useAppStore()
const router = useRouter()

async function doLogin() {
  if (!username.value || !password.value) {
    message.warning('请输入用户名和密码')
    return
  }
  loading.value = true
  try {
    await userStore.login(username.value, password.value)
    await Promise.all([
      userStore.loadMe(),
      appStore.loadApps(),
      appStore.loadEnvs(),
      appStore.pollRunning()
    ])
    router.push('/overview')
  } catch {
    // 错误提示已由响应拦截器统一处理
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="login-wrap">
    <div class="login-card">
      <div class="login-title">ops-center 运维中台</div>
      <div class="login-sub">多云 ECS / RDS 统一纳管与开关机</div>
      <a-form layout="vertical" @finish="doLogin">
        <a-form-item>
          <a-input v-model:value="username" placeholder="用户名" size="large" autocomplete="username">
            <template #prefix><UserOutlined /></template>
          </a-input>
        </a-form-item>
        <a-form-item>
          <a-input-password v-model:value="password" placeholder="密码" size="large"
                            autocomplete="current-password" @pressEnter="doLogin">
            <template #prefix><LockOutlined /></template>
          </a-input-password>
        </a-form-item>
        <a-button type="primary" size="large" block html-type="submit" :loading="loading">登 录</a-button>
      </a-form>
    </div>
  </div>
</template>
