/* 通用类型定义（字段与后端保持一致） */
export interface UserInfo {
  id?: number
  username: string
  full_name?: string
  role: string
  email?: string
}

export interface AppItem {
  id: number
  name: string
  code?: string
  owner?: string
  enabled: boolean
  stats: { total: number; running: number; stopped: number; other?: number; types?: Record<string, number> }
}

export interface ResourceItem {
  id: number
  resource_id: string
  resource_name: string
  resource_type: string
  provider: string
  region: string
  status: string
  power_state: string
  env: string
  spec: string
  engine_version?: string
  cpu: number | null
  memory_gb: number | null
  charge_label: string
  private_ip: string
  stop_saving: boolean | null
  stop_saving_reason: string
  managed: boolean
  released_at?: string
  last_sync_at?: string
  account_id: number
  account_name: string
  app_id: number | null
  app_name: string
  is_manual: boolean
}
