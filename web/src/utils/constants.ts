/* 全局常量与状态元数据（与后端枚举保持一致） */
export const powerStateMeta: Record<string, { type: string; text: string }> = {
  running: { type: 'success', text: '运行中' },
  stopped: { type: 'danger', text: '已停止' },
  other: { type: 'info', text: '其他' }
}

export const taskStatusMeta: Record<string, { type: string; text: string }> = {
  pending: { type: 'info', text: '待执行' },
  running: { type: 'warning', text: '执行中' },
  success: { type: 'success', text: '成功' },
  partial: { type: 'warning', text: '部分成功' },
  failed: { type: 'danger', text: '失败' },
  cancelled: { type: 'info', text: '已取消' }
}

export const itemStatusMeta: Record<string, { type: string; text: string }> = {
  pending: { type: 'info', text: '待执行' },
  running: { type: 'warning', text: '执行中' },
  success: { type: 'success', text: '成功' },
  failed: { type: 'danger', text: '失败' },
  skipped: { type: 'info', text: '跳过' }
}

export const ROLE_LABELS: Record<string, string> = {
  admin: '管理员',
  operator: '运维',
  readonly: '只读'
}

export const ROLE_TAG: Record<string, string> = {
  admin: 'red',
  operator: 'orange',
  readonly: 'blue'
}

/* 侧边栏菜单（按原前端分组） */
export const menus = [
  {
    title: '资源视图',
    items: [
      { key: 'overview', label: '概览', icon: 'BarChartOutlined' },
      { key: 'resources', label: '资源清单', icon: 'AppstoreOutlined' },
      { key: 'released', label: '已释放资源', icon: 'DeleteOutlined' }
    ]
  },
  {
    title: '运维操作',
    items: [
      { key: 'tasks', label: '执行记录', icon: 'UnorderedListOutlined' },
      { key: 'schedules', label: '定时开关机', icon: 'ClockCircleOutlined' }
    ]
  },
  {
    title: '系统管理',
    items: [
      { key: 'settings', label: '系统设置', icon: 'SettingOutlined' },
      { key: 'accounts', label: '云账号', icon: 'LinkOutlined' },
      { key: 'users', label: '用户与权限', icon: 'TeamOutlined' },
      { key: 'audit', label: '审计日志', icon: 'FileTextOutlined' },
      { key: 'appmgr', label: '应用管理', icon: 'ContainerOutlined' }
    ]
  }
]
