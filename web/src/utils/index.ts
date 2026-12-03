import dayjs from 'dayjs'
import { h } from 'vue'
import { Tag, Modal } from 'ant-design-vue'

/* 后端返回 naive UTC 时间（如 2026-12-03T10:20:30），补 Z 按 UTC 解析后本地展示 */
export function fmtTime(s: string | null | undefined): string {
  if (!s) return '-'
  let str = String(s)
  if (!/Z|[+-]\d{2}:\d{2}$/.test(str)) str = str.replace(' ', 'T') + 'Z'
  const d = dayjs(str)
  if (!d.isValid()) return s
  return d.format('YYYY-MM-DD HH:mm:ss')
}

/* 将 5 段 cron 解析为中文描述 */
export function fmtCron(cron: string | null | undefined): string {
  if (!cron) return '-'
  const parts = cron.trim().split(/\s+/)
  if (parts.length !== 5) return cron
  const [m, h, d, mo, w] = parts
  const weekMap: Record<string, string> = {
    '0': '周日', '1': '周一', '2': '周二', '3': '周三', '4': '周四', '5': '周五', '6': '周六', '7': '周日'
  }
  let when = ''
  if (w !== '*' && !w.includes(',')) when = weekMap[w] || ''
  else if (d !== '*' && mo === '*' && w === '*') when = `每月 ${d} 日`
  else if (d === '*' && w === '*') when = '每天'
  else if (w.includes('-')) when = '工作日'
  return `${h}:${m} ${when}`.trim()
}

/* Element 风格 type → Ant Design Vue 标签颜色 */
const TAG_COLORS: Record<string, string> = {
  success: 'green',
  danger: 'red',
  warning: 'orange',
  info: 'default',
  primary: 'blue'
}

export function tagColor(type?: string): string {
  return TAG_COLORS[type || ''] || 'default'
}

/* 根据状态元数据渲染标签 */
export function statusTag(meta?: { type?: string; text?: string }, fallback?: string) {
  return h(Tag, { color: tagColor(meta?.type), bordered: false }, { default: () => meta?.text || fallback || '-' })
}

/* 统一的确认弹窗，返回 Promise<boolean> */
export function confirmDialog(
  title: string,
  content: string,
  opts?: { okText?: string; cancelText?: string; danger?: boolean }
): Promise<boolean> {
  return new Promise((resolve) => {
    Modal.confirm({
      title,
      content,
      okText: opts?.okText || '确定',
      cancelText: opts?.cancelText || '取消',
      okType: opts?.danger ? 'danger' : 'primary',
      centered: true,
      maskClosable: false,
      onOk: () => resolve(true),
      onCancel: () => resolve(false)
    })
  })
}

/* 计算百分比 */
export function pct(n: number, total: number): number {
  return total ? Math.round((n / total) * 100) : 0
}
