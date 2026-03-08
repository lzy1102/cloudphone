<template>
  <div class="script-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>自动化脚本</span>
          <el-button type="primary" @click="showCreateDialog">
            <el-icon><Plus /></el-icon>
            新建脚本
          </el-button>
        </div>
      </template>

      <!-- 脚本列表 -->
      <el-table :data="scripts" v-loading="loading" stripe>
        <el-table-column prop="name" label="脚本名称" min-width="200">
          <template #default="{ row }">
            <div class="script-name">
              <el-icon :size="20"><Document /></el-icon>
              <span>{{ row.name }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="type" label="类型" width="120">
          <template #default="{ row }">
            <el-tag :type="getTypeColor(row.type)" size="small">
              {{ getTypeText(row.type) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="description" label="描述" min-width="200" show-overflow-tooltip />
        <el-table-column prop="updated_at" label="更新时间" width="180">
          <template #default="{ row }">
            {{ formatDate(row.updated_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="250" fixed="right">
          <template #default="{ row }">
            <el-button-group>
              <el-button size="small" @click="editScript(row)">
                <el-icon><Edit /></el-icon>
              </el-button>
              <el-button size="small" type="success" @click="runScript(row)">
                <el-icon><VideoPlay /></el-icon>
              </el-button>
              <el-button size="small" type="info" @click="showScheduleDialog(row)">
                <el-icon><Clock /></el-icon>
              </el-button>
              <el-button size="small" type="danger" @click="deleteScript(row)">
                <el-icon><Delete /></el-icon>
              </el-button>
            </el-button-group>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 定时任务 -->
    <el-card class="schedule-card">
      <template #header>
        <div class="card-header">
          <span>定时任务</span>
          <el-button size="small" @click="showTaskCreateDialog">
            <el-icon><Plus /></el-icon>
            新建任务
          </el-button>
        </div>
      </template>

      <el-table :data="schedules" v-loading="schedulesLoading" stripe>
        <el-table-column prop="name" label="任务名称" min-width="150" />
        <el-table-column prop="script_name" label="脚本" width="150" />
        <el-table-column prop="cron" label="执行计划" width="150">
          <template #default="{ row }">
            <el-tag size="small">{{ row.cron }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="row.status === 'active' ? 'success' : 'info'" size="small">
              {{ row.status === 'active' ? '运行中' : '已暂停' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="last_run" label="上次执行" width="180">
          <template #default="{ row }">
            {{ row.last_run ? formatDate(row.last_run) : '-' }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="150">
          <template #default="{ row }">
            <el-button-group>
              <el-button
                size="small"
                :type="row.status === 'active' ? 'warning' : 'success'"
                @click="toggleSchedule(row)"
              >
                <el-icon>
                  <VideoPause v-if="row.status === 'active'" />
                  <VideoPlay v-else />
                </el-icon>
              </el-button>
              <el-button size="small" type="danger" @click="deleteSchedule(row)">
                <el-icon><Delete /></el-icon>
              </el-button>
            </el-button-group>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 执行历史 -->
    <el-card class="history-card">
      <template #header>
        <span>执行历史</span>
      </template>

      <el-timeline>
        <el-timeline-item
          v-for="task in taskHistory"
          :key="task.id"
          :timestamp="formatDate(task.created_at)"
          placement="top"
          :type="task.status === 'success' ? 'success' : task.status === 'failed' ? 'danger' : 'primary'"
        >
          <el-card>
            <div class="task-info">
              <span class="task-name">{{ task.script_name }}</span>
              <el-tag :type="task.status === 'success' ? 'success' : task.status === 'failed' ? 'danger' : 'warning'" size="small">
                {{ task.status === 'success' ? '成功' : task.status === 'failed' ? '失败' : '运行中' }}
              </el-tag>
            </div>
            <div class="task-device">设备: {{ task.device_name }}</div>
            <div class="task-duration" v-if="task.duration">耗时: {{ task.duration }}秒</div>
          </el-card>
        </el-timeline-item>
      </el-timeline>
    </el-card>

    <!-- 创建/编辑脚本对话框 -->
    <el-dialog v-model="scriptDialogVisible" :title="editingScript ? '编辑脚本' : '新建脚本'" width="800px">
      <el-form :model="scriptForm" :rules="scriptRules" ref="scriptFormRef" label-width="100px">
        <el-form-item label="脚本名称" prop="name">
          <el-input v-model="scriptForm.name" placeholder="请输入脚本名称" />
        </el-form-item>
        <el-form-item label="脚本类型" prop="type">
          <el-select v-model="scriptForm.type" style="width: 100%">
            <el-option label="点击脚本" value="click" />
            <el-option label="滑动脚本" value="swipe" />
            <el-option label="输入脚本" value="input" />
            <el-option label="Python 脚本" value="python" />
          </el-select>
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="scriptForm.description" type="textarea" placeholder="脚本描述（可选）" />
        </el-form-item>
        <el-form-item label="脚本内容" prop="content">
          <el-input
            v-model="scriptForm.content"
            type="textarea"
            :rows="15"
            placeholder="请输入脚本内容"
            class="code-editor"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="scriptDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveScript" :loading="saving">保存</el-button>
      </template>
    </el-dialog>

    <!-- 运行脚本对话框 -->
    <el-dialog v-model="runDialogVisible" title="运行脚本" width="500px">
      <el-form :model="runForm" label-width="100px">
        <el-form-item label="脚本">
          <el-input :value="runForm.scriptName" disabled />
        </el-form-item>
        <el-form-item label="目标设备" prop="devices">
          <el-select v-model="runForm.devices" multiple placeholder="选择设备" style="width: 100%">
            <el-option
              v-for="device in availableDevices"
              :key="device.id"
              :label="device.name"
              :value="device.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="执行方式">
          <el-radio-group v-model="runForm.mode">
            <el-radio value="parallel">并行执行</el-radio>
            <el-radio value="sequential">顺序执行</el-radio>
          </el-radio-group>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="runDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmRun" :loading="running">执行</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { ElMessage, ElMessageBox, FormInstance, FormRules } from 'element-plus'
import {
  Plus, Document, Edit, VideoPlay, VideoPause, Clock, Delete
} from '@element-plus/icons-vue'
import { deviceApi, type Device } from '@/api/device'
import { scriptApi, scheduleApi, taskApi, type Script, type Schedule, type TaskHistory, type ScriptType } from '@/api/script'

// 脚本列表
const scripts = ref<Script[]>([])
const loading = ref(false)

// 定时任务
const schedules = ref<Schedule[]>([])
const schedulesLoading = ref(false)

// 执行历史
const taskHistory = ref<TaskHistory[]>([])

// 脚本对话框
const scriptDialogVisible = ref(false)
const editingScript = ref<Script | null>(null)
const scriptFormRef = ref<FormInstance>()
const scriptForm = reactive({
  name: '',
  type: 'click',
  description: '',
  content: '',
})
const scriptRules: FormRules = {
  name: [{ required: true, message: '请输入脚本名称', trigger: 'blur' }],
  type: [{ required: true, message: '请选择脚本类型', trigger: 'change' }],
  content: [{ required: true, message: '请输入脚本内容', trigger: 'blur' }],
}
const saving = ref(false)

// 运行对话框
const runDialogVisible = ref(false)
const runForm = reactive({
  scriptId: '',
  scriptName: '',
  devices: [] as string[],
  mode: 'parallel',
})
const availableDevices = ref<Device[]>([])
const running = ref(false)

// 加载数据
async function fetchScripts() {
  loading.value = true
  try {
    const res = await scriptApi.list()
    scripts.value = res.data || []
  } catch (error) {
    ElMessage.error('获取脚本列表失败')
  } finally {
    loading.value = false
  }
}

async function fetchSchedules() {
  schedulesLoading.value = true
  try {
    const res = await scheduleApi.list()
    schedules.value = res.data || []
  } catch (error) {
    console.error('获取定时任务失败', error)
  } finally {
    schedulesLoading.value = false
  }
}

async function fetchTaskHistory() {
  try {
    const res = await taskApi.history({ limit: 20 })
    taskHistory.value = res.data || []
  } catch (error) {
    console.error('获取执行历史失败', error)
  }
}

async function fetchDevices() {
  try {
    const res = await deviceApi.list({ page: 1, page_size: 100, status: 'running' })
    availableDevices.value = res.data.items || []
  } catch (error) {
    console.error('获取设备列表失败', error)
  }
}

// 显示创建对话框
function showCreateDialog() {
  editingScript.value = null
  scriptForm.name = ''
  scriptForm.type = 'click'
  scriptForm.description = ''
  scriptForm.content = ''
  scriptDialogVisible.value = true
}

// 编辑脚本
function editScript(script: Script) {
  editingScript.value = script
  scriptForm.name = script.name
  scriptForm.type = script.type
  scriptForm.description = script.description
  scriptForm.content = script.content
  scriptDialogVisible.value = true
}

// 保存脚本
async function saveScript() {
  const valid = await scriptFormRef.value?.validate()
  if (!valid) return

  saving.value = true
  try {
    if (editingScript.value) {
      await scriptApi.update(editingScript.value.id, {
        name: scriptForm.name,
        type: scriptForm.type as ScriptType,
        description: scriptForm.description,
        content: scriptForm.content,
      })
      ElMessage.success('脚本已更新')
    } else {
      await scriptApi.create({
        name: scriptForm.name,
        type: scriptForm.type as ScriptType,
        description: scriptForm.description,
        content: scriptForm.content,
      })
      ElMessage.success('脚本已创建')
    }
    scriptDialogVisible.value = false
    fetchScripts()
  } catch (error) {
    ElMessage.error('保存失败')
  } finally {
    saving.value = false
  }
}

// 运行脚本
function runScript(script: Script) {
  runForm.scriptId = script.id
  runForm.scriptName = script.name
  runForm.devices = []
  runForm.mode = 'parallel'
  fetchDevices()
  runDialogVisible.value = true
}

async function confirmRun() {
  if (runForm.devices.length === 0) {
    ElMessage.warning('请选择至少一个设备')
    return
  }

  running.value = true
  try {
    await scriptApi.run({
      script_id: runForm.scriptId,
      devices: runForm.devices,
      mode: runForm.mode as 'parallel' | 'sequential',
    })
    ElMessage.success('任务已提交')
    runDialogVisible.value = false
    fetchTaskHistory()
  } catch (error) {
    ElMessage.error('执行失败')
  } finally {
    running.value = false
  }
}

// 删除脚本
async function deleteScript(script: Script) {
  try {
    await ElMessageBox.confirm(`确定要删除脚本 "${script.name}" 吗？`, '删除确认', { type: 'warning' })
    await scriptApi.delete(script.id)
    ElMessage.success('删除成功')
    fetchScripts()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

// 显示定时任务对话框
function showScheduleDialog(_script: Script) {
  ElMessage.info('定时任务功能开发中')
}

// 显示任务创建对话框
function showTaskCreateDialog() {
  ElMessage.info('创建任务功能开发中')
}

// 切换定时任务状态
async function toggleSchedule(schedule: Schedule) {
  try {
    await scheduleApi.toggle(schedule.id)
    ElMessage.success(schedule.status === 'active' ? '已暂停' : '已启用')
    fetchSchedules()
  } catch (error) {
    ElMessage.error('操作失败')
  }
}

// 删除定时任务
async function deleteSchedule(schedule: Schedule) {
  try {
    await ElMessageBox.confirm(`确定要删除任务 "${schedule.name}" 吗？`, '删除确认', { type: 'warning' })
    await scheduleApi.delete(schedule.id)
    ElMessage.success('删除成功')
    fetchSchedules()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

// 格式化
function formatDate(date?: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

function getTypeColor(type: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger' | 'primary'> = {
    click: 'primary',
    swipe: 'success',
    input: 'warning',
    python: 'danger',
  }
  return map[type] || ''
}

function getTypeText(type: string) {
  const map: Record<string, string> = {
    click: '点击',
    swipe: '滑动',
    input: '输入',
    python: 'Python',
  }
  return map[type] || type
}

onMounted(() => {
  fetchScripts()
  fetchSchedules()
  fetchTaskHistory()
})
</script>

<style scoped>
.script-page {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.script-name {
  display: flex;
  align-items: center;
  gap: 8px;
}

.schedule-card,
.history-card {
  margin-top: 20px;
}

.task-info {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.task-name {
  font-weight: 500;
}

.task-device,
.task-duration {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  margin-top: 5px;
}

.code-editor :deep(textarea) {
  font-family: 'Monaco', 'Menlo', 'Ubuntu Mono', monospace;
  font-size: 13px;
}
</style>
