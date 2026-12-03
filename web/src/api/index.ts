/* ops-center 前端 API 封装（axios） */
import axios, { type AxiosInstance } from 'axios'
import { message } from 'ant-design-vue'

export const TOKEN_KEY = 'ops_center_token'

const http: AxiosInstance = axios.create({
  baseURL: '/api',
  timeout: 60000,
  headers: { 'Content-Type': 'application/json' }
})

// 请求拦截：附带 JWT
http.interceptors.request.use((cfg) => {
  const t = localStorage.getItem(TOKEN_KEY)
  if (t) cfg.headers.Authorization = 'Bearer ' + t
  return cfg
})

// 响应拦截：统一错误提示 + 401 跳转登录
http.interceptors.response.use(
  (resp) => resp.data,
  (err) => {
    const status = err.response && err.response.status
    const detail = (err.response && err.response.data && err.response.data.detail) || err.message || '请求失败'
    if (status === 401 && !String((err.config && err.config.url) || '').includes('/auth/login')) {
      localStorage.removeItem(TOKEN_KEY)
      if (window.location.pathname !== '/login') window.location.href = '/login'
      return Promise.reject(new Error(detail))
    }
    message.error(detail)
    return Promise.reject(new Error(detail))
  }
)

export const api = {
  // 认证
  login: (username: string, password: string) => http.post('/auth/login', { username, password }),
  me: () => http.get('/auth/me'),
  changePassword: (old_password: string, new_password: string) =>
    http.post('/auth/change-password', { old_password, new_password }),

  // 云账号
  listAccounts: () => http.get('/accounts'),
  createAccount: (d: any) => http.post('/accounts', d),
  updateAccount: (id: number, d: any) => http.put('/accounts/' + id, d),
  deleteAccount: (id: number) => http.delete('/accounts/' + id),
  testAccount: (id: number) => http.post('/accounts/' + id + '/test'),
  syncAccount: (id: number) => http.post('/accounts/' + id + '/sync'),
  syncAll: () => http.post('/accounts/sync-all'),

  // 应用
  listApps: () => http.get('/apps'),
  createApp: (d: any) => http.post('/apps', d),
  updateApp: (id: number, d: any) => http.put('/apps/' + id, d),
  deleteApp: (id: number) => http.delete('/apps/' + id),
  bindResources: (id: number, ids: number[]) => http.post('/apps/' + id + '/bind', { resource_ids: ids }),
  unbindResources: (id: number, ids: number[]) => http.post('/apps/' + id + '/unbind', { resource_ids: ids }),
  recomputeApps: () => http.post('/apps/recompute'),

  // 资源
  listResources: (p: any) => http.get('/resources', { params: p }),
  summary: (p: any) => http.get('/resources/summary', { params: p }),
  environments: () => http.get('/resources/environments'),
  refreshResource: (id: number) => http.post('/resources/' + id + '/refresh'),
  refreshStatus: (ids: number[]) => http.post('/resources/refresh-status', { ids: ids || [] }),
  updateResource: (id: number, d: any) => http.put('/resources/' + id, d),
  batchAssign: (d: any) => http.post('/resources/batch-assign', d),

  // 开关机与任务
  execute: (d: any) => http.post('/operations/execute', d),
  listTasks: (p: any) => http.get('/operations', { params: p }),
  runningTasks: () => http.get('/operations/running'),
  getTask: (id: number) => http.get('/operations/' + id),
  closeTask: (id: number) => http.post('/operations/' + id + '/close'),

  // 定时策略
  listPolicies: () => http.get('/schedules'),
  createPolicy: (d: any) => http.post('/schedules', d),
  updatePolicy: (id: number, d: any) => http.put('/schedules/' + id, d),
  deletePolicy: (id: number) => http.delete('/schedules/' + id),
  togglePolicy: (id: number) => http.post('/schedules/' + id + '/toggle'),
  runPolicy: (id: number) => http.post('/schedules/' + id + '/run'),
  scheduleLogs: () => http.get('/schedules/logs'),

  // 用户与审计
  listUsers: () => http.get('/users'),
  createUser: (d: any) => http.post('/users', d),
  updateUser: (id: number, d: any) => http.put('/users/' + id, d),
  deleteUser: (id: number) => http.delete('/users/' + id),
  resetPassword: (id: number, p: string) => http.post('/users/' + id + '/reset-password', { new_password: p }),
  auditLogs: (p: any) => http.get('/users/audit-logs', { params: p }),

  // 系统设置
  getSyncCron: () => http.get('/settings/sync-cron'),
  saveSyncCron: (d: any) => http.put('/settings/sync-cron', d)
}

export default api
