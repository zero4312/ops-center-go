<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { message } from 'ant-design-vue'
import api from '@/api'
import { fmtTime, fmtCron, confirmDialog, tagColor } from '@/utils'
import { taskStatusMeta, itemStatusMeta } from '@/utils/constants'
import { useUserStore } from '@/stores/user'
import { useAppStore } from '@/stores/app'

const userStore = useUserStore()
const appStore = useAppStore()

const rows = ref<any[]>([])
const logs = ref<any[]>([])
const apps = ref<any[]>([])
const resourceOptions = ref<any[]>([])
const loading = ref(false)

async function load() {
  loading.value = true
  try {
    const r: any = await api.listPolicies()
    rows.value = r.items || []
  } finally {
    loading.value = false
  }
  const lr: any = await api.scheduleLogs()
  logs.value = lr.items || []
}

async function loadOptions() {
  const ar: any = await api.listApps()
  apps.value = ar.items || []
  const rr: any = await api.listResources({ page_size: 500 })
  resourceOptions.value = rr.items || []
}

/* ---------- 策略表单 ---------- */
function blankForm() {
  return {
    id: null as number | null,
    name: '', action: 'start', scope: 'app',
    target_app_id: null as number | null,
    target_resource_ids: [] as number[],
    cronMode: 'simple',
    cronMin: '0', cronHour: '9', cronDay: '*', cronMonth: '*', cronDow: '*',
    cron_expr: '0 9 * * *',
    end_date: null as string | null,
    remark: ''
  }
}
const form = reactive(blankForm())
const dialog = ref(false)

const minuteOptions = [{ v: '*', l: '每分' }].concat(
  Array.from({ length: 60 }, (_, i) => { const s = String(i).padStart(2, '0'); return { v: s, l: s } }))
const hourOptions = [{ v: '*', l: '每时' }].concat(
  Array.from({ length: 24 }, (_, i) => { const s = String(i).padStart(2, '0'); return { v: s, l: s } }))
const dayOptions = [{ v: '*', l: '每天' }].concat(
  Array.from({ length: 31 }, (_, i) => { const s = String(i + 1); return { v: s, l: s } }))
const monthOptions = [{ v: '*', l: '每月' }].concat(
  Array.from({ length: 12 }, (_, i) => { const s = String(i + 1); return { v: s, l: s } }))
const dowOptions = [
  { v: '*', l: '每天' },
  { v: '1-5', l: '工作日(周一~周五)' },
  { v: '1', l: '周一' }, { v: '2', l: '周二' }, { v: '3', l: '周三' },
  { v: '4', l: '周四' }, { v: '5', l: '周五' }, { v: '6', l: '周六' }, { v: '0', l: '周日' }
]

const builtCron = computed(() =>
  `${form.cronMin} ${form.cronHour} ${form.cronDay} ${form.cronMonth} ${form.cronDow}`)
const currentCron = computed(() => form.cronMode === 'simple' ? builtCron.value : (form.cron_expr || '').trim())

function isExpired(endDate: string) {
  const d = new Date(String(endDate).replace(' ', 'T'))
  return !!d && d.getTime() < Date.now()
}

function openCreate() {
  Object.assign(form, blankForm())
  dialog.value = true
}

function openEdit(row: any) {
  const segs = (row.cron_expr || '* * * * *').trim().split(/\s+/)
  const isSimple = segs.length === 5 && segs.every((s: string) => /^(\*|\d+|\d+-\d+)$/.test(s))
  Object.assign(form, {
    id: row.id, name: row.name, action: row.action, scope: row.scope,
    target_app_id: row.target_app_id, target_resource_ids: row.target_resource_ids || [],
    cronMode: isSimple ? 'simple' : 'advanced',
    cronMin: segs[0] || '*', cronHour: segs[1] || '*',
    cronDay: segs[2] || '*', cronMonth: segs[3] || '*', cronDow: segs[4] || '*',
    cron_expr: row.cron_expr,
    end_date: row.end_date ? String(row.end_date).replace('T', ' ').slice(0, 19) : null,
    remark: row.remark
  })
  dialog.value = true
}

async function save() {
  const payload: any = {
    name: form.name, action: form.action, scope: form.scope,
    cron_expr: currentCron.value, remark: form.remark,
    end_date: form.end_date || null
  }
  if (form.scope === 'app') payload.target_app_id = form.target_app_id
  else payload.target_resource_ids = form.target_resource_ids
  if (form.id) await api.updatePolicy(form.id, payload)
  else await api.createPolicy(payload)
  message.success('已保存')
  dialog.value = false
  load()
}

async function toggle(row: any) {
  await api.togglePolicy(row.id)
  load()
}

async function runNow(row: any) {
  const ok = await confirmDialog('提示', `立即执行策略「${row.name}」吗？`, { okText: '确定', cancelText: '取消' })
  if (!ok) return
  const r: any = await api.runPolicy(row.id)
  message.success(r.message)
  appStore.pollRunning()
  load()
}

async function remove(row: any) {
  const ok = await confirmDialog('警告', `删除策略「${row.name}」？`, { okText: '删除', cancelText: '取消', danger: true })
  if (!ok) return
  await api.deletePolicy(row.id)
  message.success('已删除')
  load()
}

/* ---------- 执行历史 ---------- */
const historyVisible = ref(false)
const historyRows = ref<any[]>([])
const historyLoading = ref(false)
const historyPolicyName = ref('')

async function openHistory(row: any) {
  historyPolicyName.value = row.name
  historyVisible.value = true
  historyLoading.value = true
  try {
    const r: any = await api.listTasks({ policy_id: row.id, page_size: 200 })
    historyRows.value = r.items || []
  } finally {
    historyLoading.value = false
  }
}

const historyDetailVisible = ref(false)
const historyDetail = ref<any>({})
async function openHistoryDetail(row: any) {
  const r: any = await api.getTask(row.id)
  historyDetail.value = r
  historyDetailVisible.value = true
}

onMounted(() => {
  load()
  loadOptions()
})
</script>

<template>
  <div>
    <h2 class="page-title">定时开关机</h2>
    <div class="oc-toolbar">
      <span class="text-muted" style="font-size: 13px">cron 为 5 段式（分 时 日 月 周），时区 Asia/Shanghai</span>
      <div class="oc-spacer"></div>
      <a-button type="primary" :disabled="!userStore.canOperate" @click="openCreate">
        <template #icon><PlusOutlined /></template>新建策略
      </a-button>
    </div>

    <div class="oc-card" style="padding: 8px 0">
      <a-table :data-source="rows" :loading="loading" bordered size="small" stripe
               :pagination="false" row-key="id" :scroll="{ x: 1850 }">
        <a-table-column title="策略名称" data-index="name" :width="160" ellipsis />
        <a-table-column title="动作" :width="90">
          <template #default="{ record }">
            <a-tag :color="record.action === 'start' ? 'green' : 'red'">{{ record.action_label }}</a-tag>
          </template>
        </a-table-column>
        <a-table-column title="目标" data-index="target_desc" :width="160" ellipsis />
        <a-table-column title="执行时间" :width="160">
          <template #default="{ record }">
            <span class="mono">{{ record.cron_expr }}</span>
            <div class="text-muted" style="font-size: 12px">{{ fmtCron(record.cron_expr) }}</div>
          </template>
        </a-table-column>
        <a-table-column title="下次执行" :width="170">
          <template #default="{ record }">{{ fmtTime(record.next_run_at) }}</template>
        </a-table-column>
        <a-table-column title="终止期限" :width="180">
          <template #default="{ record }">
            <span v-if="record.end_date">{{ fmtTime(record.end_date) }}</span>
            <span v-else class="text-muted">长期有效</span>
            <div v-if="record.end_date && isExpired(record.end_date)" style="font-size: 12px; margin-top: 2px">
              <a-tag>已过期·已停用</a-tag>
            </div>
          </template>
        </a-table-column>
        <a-table-column title="上次执行" :width="170">
          <template #default="{ record }">
            <div>{{ fmtTime(record.last_run_at) }}</div>
            <div v-if="record.last_status" style="font-size: 12px">
              <a-tag :color="tagColor((taskStatusMeta[record.last_status] || {}).type)">
                {{ (taskStatusMeta[record.last_status] || {}).text }}
              </a-tag>
            </div>
          </template>
        </a-table-column>
        <a-table-column title="启用" :width="80">
          <template #default="{ record }">
            <a-switch :checked="record.enabled" size="small" :disabled="!userStore.canOperate"
                      @change="() => toggle(record)" />
          </template>
        </a-table-column>
        <a-table-column title="操作" :width="280" fixed="right">
          <template #default="{ record }">
            <a-button type="link" size="small" :disabled="!userStore.canOperate" @click="runNow(record)">立即执行</a-button>
            <a-button type="link" size="small" @click="openHistory(record)">执行历史</a-button>
            <a-button type="link" size="small" :disabled="!userStore.canOperate" @click="openEdit(record)">编辑</a-button>
            <a-button type="link" size="small" danger :disabled="!userStore.canOperate" @click="remove(record)">删除</a-button>
          </template>
        </a-table-column>
      </a-table>
    </div>

    <div class="oc-card">
      <h3 style="margin: 0 0 12px; font-size: 15px">最近执行记录</h3>
      <a-table :data-source="logs" bordered size="small" stripe :pagination="false" row-key="id">
        <a-table-column title="策略" data-index="policy_name" :width="150" ellipsis />
        <a-table-column title="触发时间" :width="170">
          <template #default="{ record }">{{ fmtTime(record.fired_at) }}</template>
        </a-table-column>
        <a-table-column title="状态" :width="100">
          <template #default="{ record }">
            <a-tag :color="tagColor((taskStatusMeta[record.status] || {}).type)">
              {{ (taskStatusMeta[record.status] || {}).text || record.status }}
            </a-tag>
          </template>
        </a-table-column>
        <a-table-column title="成功/失败/跳过" :width="130">
          <template #default="{ record }">
            <span class="text-success">{{ record.succeed }}</span> /
            <span class="text-danger">{{ record.failed }}</span> /
            <span class="text-muted">{{ record.skipped }}</span>
          </template>
        </a-table-column>
        <a-table-column title="备注" data-index="message" ellipsis />
      </a-table>
    </div>

    <!-- 新建 / 编辑策略 -->
    <a-modal v-model:open="dialog" :title="form.id ? '编辑策略' : '新建策略'" :width="520"
             ok-text="保存" cancel-text="取消" @ok="save">
      <a-form :label-col="{ span: 5 }" :wrapper-col="{ span: 19 }" style="margin-top: 12px">
        <a-form-item label="策略名称">
          <a-input v-model:value="form.name" placeholder="如：每日 09:00 开机" />
        </a-form-item>
        <a-form-item label="动作">
          <a-radio-group v-model:value="form.action">
            <a-radio-button value="start">开机</a-radio-button>
            <a-radio-button value="stop">节省关机</a-radio-button>
          </a-radio-group>
        </a-form-item>
        <a-form-item label="作用范围">
          <a-radio-group v-model:value="form.scope">
            <a-radio-button value="app">按应用</a-radio-button>
            <a-radio-button value="resource">指定资源</a-radio-button>
          </a-radio-group>
        </a-form-item>
        <a-form-item v-if="form.scope === 'app'" label="目标应用">
          <a-select v-model:value="form.target_app_id" placeholder="选择应用" style="width: 100%" show-search>
            <a-select-option v-for="a in apps" :key="a.id" :value="a.id">
              {{ a.name }}（{{ a.stats.total }}）
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item v-else label="目标资源">
          <a-select v-model:value="form.target_resource_ids" multiple show-search
                    placeholder="选择资源（可多选）" style="width: 100%" :max-tag-count="1">
            <a-select-option v-for="r in resourceOptions" :key="r.id" :value="r.id">
              {{ r.resource_name }}
            </a-select-option>
          </a-select>
        </a-form-item>
        <a-form-item label="cron 模式">
          <a-radio-group v-model:value="form.cronMode">
            <a-radio-button value="simple">下拉选择</a-radio-button>
            <a-radio-button value="advanced">高级表达式</a-radio-button>
          </a-radio-group>
        </a-form-item>
        <a-form-item v-if="form.cronMode === 'simple'" label="执行时间">
          <div style="display: flex; gap: 6px; align-items: center; flex-wrap: wrap">
            <span class="text-muted">分</span>
            <a-select v-model:value="form.cronMin" style="width: 86px">
              <a-select-option v-for="o in minuteOptions" :key="o.v" :value="o.v">{{ o.l }}</a-select-option>
            </a-select>
            <span class="text-muted">时</span>
            <a-select v-model:value="form.cronHour" style="width: 86px">
              <a-select-option v-for="o in hourOptions" :key="o.v" :value="o.v">{{ o.l }}</a-select-option>
            </a-select>
            <span class="text-muted">日</span>
            <a-select v-model:value="form.cronDay" style="width: 86px">
              <a-select-option v-for="o in dayOptions" :key="o.v" :value="o.v">{{ o.l }}</a-select-option>
            </a-select>
            <span class="text-muted">月</span>
            <a-select v-model:value="form.cronMonth" style="width: 86px">
              <a-select-option v-for="o in monthOptions" :key="o.v" :value="o.v">{{ o.l }}</a-select-option>
            </a-select>
            <span class="text-muted">周</span>
            <a-select v-model:value="form.cronDow" style="width: 120px">
              <a-select-option v-for="o in dowOptions" :key="o.v" :value="o.v">{{ o.l }}</a-select-option>
            </a-select>
          </div>
          <div class="text-muted" style="font-size: 12px; margin-top: 4px">
            当前表达式：<span class="mono">{{ builtCron }}</span>（{{ fmtCron(builtCron) }}）
          </div>
        </a-form-item>
        <a-form-item v-else label="cron 表达式">
          <a-input v-model:value="form.cron_expr" placeholder="0 9 * * 1-5">
            <template #addonAfter>Asia/Shanghai</template>
          </a-input>
          <div class="text-muted" style="font-size: 12px; margin-top: 4px">当前解析：{{ fmtCron(form.cron_expr) }}</div>
        </a-form-item>
        <a-form-item label="终止期限">
          <a-date-picker v-model:value="form.end_date" :show-time="{ format: 'HH:mm:ss' }"
                         value-format="YYYY-MM-DD HH:mm:ss" format="YYYY-MM-DD HH:mm:ss"
                         placeholder="留空 = 长期有效" :allow-clear="true" style="width: 100%" />
          <div class="text-muted" style="font-size: 12px; margin-top: 4px">到期后将自动停用该策略；留空表示长期有效</div>
        </a-form-item>
        <a-form-item label="备注">
          <a-input v-model:value="form.remark" type="textarea" :rows="2" />
        </a-form-item>
      </a-form>
    </a-modal>

    <!-- 执行历史 -->
    <a-modal v-model:open="historyVisible" :title="'执行历史 · ' + historyPolicyName" :width="860" :footer="null">
      <a-table :data-source="historyRows" :loading="historyLoading" bordered size="small" stripe
               :pagination="false" row-key="id">
        <a-table-column title="任务ID" data-index="id" :width="80" />
        <a-table-column title="执行时间" :width="170">
          <template #default="{ record }">{{ fmtTime(record.started_at || record.created_at) }}</template>
        </a-table-column>
        <a-table-column title="动作" :width="90">
          <template #default="{ record }">
            <a-tag :color="record.action === 'start' ? 'green' : 'red'">{{ record.action_label }}</a-tag>
          </template>
        </a-table-column>
        <a-table-column title="来源" :width="80">
          <template #default="{ record }">
            {{ record.trigger === 'schedule' ? '定时' : record.trigger === 'auto' ? '自动' : '手动' }}
          </template>
        </a-table-column>
        <a-table-column title="状态" :width="100">
          <template #default="{ record }">
            <a-tag :color="tagColor((taskStatusMeta[record.status] || {}).type)">
              {{ (taskStatusMeta[record.status] || {}).text }}
            </a-tag>
          </template>
        </a-table-column>
        <a-table-column title="成功/失败/跳过" :width="130">
          <template #default="{ record }">
            <span class="text-success">{{ record.succeed }}</span> /
            <span class="text-danger">{{ record.failed }}</span> /
            <span class="text-muted">{{ record.skipped }}</span>
          </template>
        </a-table-column>
        <a-table-column title="操作" :width="80">
          <template #default="{ record }">
            <a-button type="link" size="small" @click="openHistoryDetail(record)">详情</a-button>
          </template>
        </a-table-column>
      </a-table>
      <a-empty v-if="!historyLoading && !historyRows.length" description="该策略暂无执行记录" :image-size="60" />
    </a-modal>

    <a-drawer v-model:open="historyDetailVisible" :title="'任务 #' + (historyDetail.id || '') + ' 明细'" width="60%">
      <div v-if="historyDetail.id">
        <a-descriptions :column="3" bordered size="small" style="margin-bottom: 16px">
          <a-descriptions-item label="状态">
            <a-tag :color="tagColor((taskStatusMeta[historyDetail.status] || {}).type)">
              {{ (taskStatusMeta[historyDetail.status] || {}).text }}
            </a-tag>
          </a-descriptions-item>
          <a-descriptions-item label="动作">{{ historyDetail.action_label }}</a-descriptions-item>
          <a-descriptions-item label="来源">
            {{ historyDetail.trigger === 'schedule' ? '定时' : historyDetail.trigger === 'auto' ? '自动' : '手动' }}
          </a-descriptions-item>
          <a-descriptions-item label="操作人">{{ historyDetail.operator }}</a-descriptions-item>
          <a-descriptions-item label="执行时间">{{ fmtTime(historyDetail.started_at || historyDetail.created_at) }}</a-descriptions-item>
          <a-descriptions-item label="结果（成/败/跳）">
            {{ historyDetail.succeed }}/{{ historyDetail.failed }}/{{ historyDetail.skipped }}
          </a-descriptions-item>
        </a-descriptions>
        <a-table :data-source="historyDetail.items || []" bordered size="small" stripe
                 :pagination="false" row-key="id">
          <a-table-column title="资源" data-index="resource_name" :width="180" ellipsis />
          <a-table-column title="类型" data-index="resource_type" :width="70" />
          <a-table-column title="账号" data-index="account_name" :width="120" ellipsis />
          <a-table-column title="状态" :width="90">
            <template #default="{ record }">
              <a-tag :color="tagColor((itemStatusMeta[record.status] || {}).type)">
                {{ (itemStatusMeta[record.status] || {}).text }}
              </a-tag>
            </template>
          </a-table-column>
          <a-table-column title="结果" data-index="message" ellipsis />
        </a-table>
      </div>
    </a-drawer>
  </div>
</template>
