<script setup lang="ts">
import { ref } from 'vue'
import { message } from 'ant-design-vue'
import { useUserStore } from '@/stores/user'

const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ (e: 'update:open', v: boolean): void }>()

const oldPwd = ref('')
const newPwd = ref('')
const loading = ref(false)
const userStore = useUserStore()

function close() {
  emit('update:open', false)
  oldPwd.value = ''
  newPwd.value = ''
}

async function save() {
  if (!newPwd.value || newPwd.value.length < 8) {
    message.warning('新密码至少 8 位')
    return
  }
  loading.value = true
  try {
    await userStore.changePassword(oldPwd.value, newPwd.value)
    message.success('密码已修改')
    close()
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <a-modal :open="props.open" title="修改密码" :width="420" ok-text="确定" cancel-text="取消"
           :confirm-loading="loading" @cancel="close" @ok="save">
    <a-form :label-col="{ span: 5 }" :wrapper-col="{ span: 19 }" style="margin-top: 12px">
      <a-form-item label="原密码">
        <a-input v-model:value="oldPwd" type="password" autocomplete="off" />
      </a-form-item>
      <a-form-item label="新密码">
        <a-input v-model:value="newPwd" type="password" autocomplete="new-password" placeholder="至少 8 位" />
      </a-form-item>
    </a-form>
  </a-modal>
</template>
