<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { message } from 'ant-design-vue'
import api from '@/api'
import { fmtTime, confirmDialog, tagColor } from '@/utils'
import { taskStatusMeta, itemStatusMeta } from '@/utils/constants'
import { useUserStore } from '@/stores/user'
import { useAppStore } from '@/stores/app'

const userStore = useUserStore()
const appStore = useAppStore()

const allRows = ref<any[]>([])
const loadingAll = ref(false)
const filterAction = ref('')
const filterTrigger = ref('')
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)

async function loadAll() {
  loadingAll.value = true
  const p: any = { page: page.value, page_size: pageSize.value }
  if (filterAction.value) p.action = filterAction.value
  if (filterTrigger.value) p.trigger = filterTrigger.value
  try {
    const r: any = await api.listTasks(p)
    allRows.value = r.items || []
    total.value = r.total || 0
  } catch {
    // 拦截器已提示
  } finally {
    loadingAll.value = false
  }
}

function onFilterChange() {
  page.value = 1
  loadAll()
}
function onPage(p: number) {
  page.value = p
  loadAll()
}

const filteredRows = computed(() => allRows.value)

const detailVisible = ref(false)
const detail = ref<any>({})

async function openDetail(row: any) {
  const r: any = await api.getTask(row.id)
  detail.value = r
  detailVisible.value = true
}

async function closeOne(row: any) {
  const n = (row.target_instances || []).length
  const ok = await confirmDialog(
    '一键关机',
    `确定对开机会话 #${row.id} 下的 ${n} 个实例执行【节省关机】吗？关机后该会话将归档。`,
    { okText: '确定关机', cancelText: '取消', danger: true }
  )
  if (!ok) return
  await api.closeTask(row.id)
  message.success('已发起节省关机，会话已归档')
  appStore.pollRunning()
  loadAll()
  detailVisible.value = false
}

onMounted(loadAll)
</script>

<template>
  <div>
    <h2 class="page-title">执行记录</h2>

    <div style="display: flex; align-items: center; margin: 4px 0 10px">
      <span>共 {{ total }} 条</span>
      <div class="oc-spacer"></div>
      <a-select v-model:value="filterAction" size="small" style="width: 110px; margin-right: 8px"
                placeholder="全部动作" @change="onFilterChange">
        <a-select-option value="">全部动作</a-select-option>
        <a-select-option value="start">开机</a-select-option>
        <a-select-option value="stop">节省关机</a-select-option>
      </a-select>
      <a-select v-model:value="filterTrigger" size="small" style="width: 120px; margin-right: 8px"
                placeholder="全部来源" @change="onFilterChange">
        <a-select-option value="">全部来源</a-select-option>
        <a-select-option value="manual">手动</a-select-option>
        <a-select-option value="schedule">定时</a-select-option>
        <a-select-option value="auto">自动</a-select-option>
      </a-select>
      <a-button size="small" @click="loadAll"><template #icon><ReloadOutlined /></template>刷新</a-button>
    </div>

    <div class="oc-card task-cell-wrap" style="padding: 8px 0">
      <a-table :data-source="filteredRows" :loading="loadingAll" bordered size="small" stripe
               :pagination="false" row-key="id" :scroll="{ x: 1500 }">
        <a-table-column title="ID" data-index="id" :width="70" />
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
        <a-table-column title="策略" data-index="policy_name" :width="150" ellipsis />
        <a-table-column title="目标（实例）" :width="260">
          <template #default="{ record }">
            <div v-if="(record.target_instances || []).length">
              <div>{{ record.target_instances.map((i: any) => i.name).join('、') }}</div>
              <div class="text-muted" style="font-size: 12px; margin-top: 2px">
                总计 {{ record.total || record.target_instances.length }} 台实例
              </div>
            </div>
            <span v-else>—</span>
          </template>
        </a-table-column>
        <a-table-column title="操作人" :width="150">
          <template #default="{ record }">
            <span v-if="record.trigger === 'schedule'">{{ record.policy_name || record.operator }}</span>
            <span v-else>{{ record.operator }}</span>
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
        <a-table-column title="操作" :width="80" fixed="right">
          <template #default="{ record }">
            <a-button type="link" size="small" @click="openDetail(record)">详情</a-button>
          </template>
        </a-table-column>
      </a-table>
      <a-empty v-if="!loadingAll && !allRows.length" description="暂无执行记录" :image-size="60" />
      <a-pagination :total="total" :page-size="pageSize" :current="page" size="small"
                    :show-size-changer="false" @change="onPage" style="margin-top: 12px; justify-content: flex-end" />
    </div>

    <!-- 详情抽屉 -->
    <a-drawer v-model:open="detailVisible" :title="'执行记录 #' + (detail.id || '') + ' 明细'" width="60%">
      <div v-if="detail.id">
        <a-descriptions :column="3" bordered size="small" style="margin-bottom: 16px">
          <a-descriptions-item label="状态">
            <a-tag :color="detail.session_status === 'running' ? 'green' : 'default'">
              {{ detail.session_status === 'running' ? '运行中' : '已关闭' }}
            </a-tag>
          </a-descriptions-item>
          <a-descriptions-item label="触发">{{ detail.trigger === 'schedule' ? '定时' : '手动' }}</a-descriptions-item>
          <a-descriptions-item label="操作人">
            {{ detail.trigger === 'schedule' ? (detail.policy_name || detail.operator) : detail.operator }}
          </a-descriptions-item>
          <a-descriptions-item label="开机时间">{{ fmtTime(detail.started_at || detail.created_at) }}</a-descriptions-item>
          <a-descriptions-item label="关机时间">{{ detail.closed_at ? fmtTime(detail.closed_at) : '—' }}</a-descriptions-item>
          <a-descriptions-item label="结果（成/败/跳）">{{ detail.succeed }}/{{ detail.failed }}/{{ detail.skipped }}</a-descriptions-item>
        </a-descriptions>

        <div style="margin-bottom: 12px; display: flex; gap: 10px; align-items: center">
          <a-button v-if="detail.session_status === 'running'" type="primary" danger size="small"
                    :disabled="!userStore.canOperate" @click="closeOne(detail)">
            <template #icon><CloseCircleOutlined /></template>一键关机
          </a-button>
          <span class="text-muted" style="font-size: 12px">目标实例：{{ detail.instance_names || '—' }}</span>
        </div>

        <a-table :data-source="detail.items || []" bordered size="small" stripe :pagination="false" row-key="id">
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

        <template v-if="detail.close_task">
          <h4 style="margin: 16px 0 8px">一键关机结果（关机任务 #{{ detail.close_task.id }}）</h4>
          <a-table :data-source="detail.close_task.items || []" bordered size="small" stripe
                   :pagination="false" row-key="resource_name">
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
        </template>
      </div>
    </a-drawer>
  </div>
</template>
