<script setup lang="ts">
import { computed } from 'vue'
import { useUserStore } from '@/stores/user'
import LoginView from '@/views/Login.vue'
import MainLayout from '@/layout/MainLayout.vue'

const userStore = useUserStore()
const showMain = computed(() => userStore.isLogin)
</script>

<template>
  <LoginView v-if="!showMain" />
  <MainLayout v-else />
</template>
