<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { message } from 'ant-design-vue'
import api from '@/api'
import { useUserStore } from '@/stores/user'

const userStore = useUserStore()
const times = ref<string[]>(['09:00'])
const weekdaysOnly = ref(true)
const loading = ref(false)
const saving = ref(false)
const nextRuns = ref<string[]>([])

async function load() {
  loading.value = true
  try {
    const r: any = await api.getSyncCron()
    times.value = r.times && r.times.length ? r.times.slice() : ['09:00']
    weekdaysOnly.value = r.weekdays_only !== false
    nextRuns.value = r.next_runs || []
  } catch {
    // 拦截器已提示
  } finally {
    loading.value = false
  }
}

function addTime() { times.value.push('09:00') }
function removeTime(i: number) { times.value.splice(i, 1) }

async function save() {
  if (userStore.me.role === 'readonly') {
    message.warning('只读角色不可修改')
    return
  }
  if (!times.value.length) {
    message.warning('请至少保留一个时间点')
    return
  }
  saving.value = true
  try {
    const r: any = await api.saveSyncCron({ times: times.value, weekdays_only: weekdaysOnly.value })
    nextRuns.value = r.next_runs || []
    message.success('已保存，自动更新调度已立即生效')
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>

<template>
  <div>
    <h2 class="page-title">系统设置</h2>
    <a-spin :spinning="loading">
      <div class="oc-card">
        <div style="font-weight: 600; font-size: 15px; margin-bottom: 12px">每日自动更新资源</div>
      <a-alert type="info" show-icon style="margin-bottom: 16px"
               message="平台将按下列时间点的每日自动同步各云账号的 ECS / RDS 资源状态（全量）。保存后立即生效，无需重启。" />
      <a-form :label-col="{ span: 4 }" :wrapper-col="{ span: 20 }">
        <a-form-item label="更新时间点">
          <div style="width: 100%">
            <div v-for="(t, i) in times" :key="i" style="display: flex; gap: 8px; margin-bottom: 8px; align-items: center">
              <a-time-picker v-model:value="times[i]" value-format="HH:mm" format="HH:mm"
                             placeholder="选择时间" style="width: 170px" :disabled="saving" />
              <a-button v-if="times.length > 1" shape="circle" :disabled="saving" @click="removeTime(i)">
                <template #icon><DeleteOutlined /></template>
              </a-button>
            </div>
            <a-button :disabled="saving" @click="addTime">
              <template #icon><PlusOutlined /></template>
              添加时间点
            </a-button>
          </div>
        </a-form-item>
        <a-form-item label="仅工作日">
          <a-switch v-model:checked="weekdaysOnly" :disabled="saving" />
          <span class="text-muted" style="margin-left: 10px">开启后仅周一至周五更新（周末不更新）</span>
        </a-form-item>
        <a-form-item :wrapper-col="{ offset: 4, span: 20 }">
          <a-button type="primary" :loading="saving" @click="save">保存设置</a-button>
          <span v-if="userStore.me.role === 'readonly'" class="text-muted" style="margin-left: 10px">只读角色不可修改</span>
        </a-form-item>
      </a-form>
      <div v-if="nextRuns.length" style="margin-top: 8px">
        <div class="text-muted" style="margin-bottom: 8px">下次执行时间（北京时间）：</div>
        <a-tag v-for="(r, i) in nextRuns" :key="i" style="margin: 0 8px 8px 0">{{ r }}</a-tag>
      </div>
      </div>
    </a-spin>
  </div>
</template>
