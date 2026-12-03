/* 用户状态：登录、当前用户、角色权限 */
import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import api, { TOKEN_KEY } from '@/api'
import type { UserInfo } from '@/types'

export const useUserStore = defineStore('user', () => {
  const token = ref(localStorage.getItem(TOKEN_KEY) || '')
  const me = ref<UserInfo>({ username: '', role: 'readonly', full_name: '' })
  const isLogin = computed(() => !!token.value)
  const isAdmin = computed(() => me.value.role === 'admin')
  const canOperate = computed(() => me.value.role === 'admin' || me.value.role === 'operator')

  async function login(username: string, password: string) {
    const r: any = await api.login(username, password)
    token.value = r.token
    localStorage.setItem(TOKEN_KEY, r.token)
    me.value = r.user
  }

  function logout() {
    localStorage.removeItem(TOKEN_KEY)
    token.value = ''
    me.value = { username: '', role: 'readonly', full_name: '' }
  }

  async function loadMe() {
    try {
      me.value = await api.me() as UserInfo
    } catch {
      logout()
    }
  }

  function changePassword(oldPassword: string, newPassword: string) {
    return api.changePassword(oldPassword, newPassword)
  }

  return { token, me, isLogin, isAdmin, canOperate, login, logout, loadMe, changePassword }
})
