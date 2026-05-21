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

      <el-table :data="scripts" v-loading="loading" stripe>
        <el-table-column prop="name" label="脚本名称" min-width="200">
          <template #default="{ row }">
            <div class="script-name">
              <el-icon :size="20"><Document /></el-icon>
              <span>{{ row.name }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="language" label="类型" width="120">
          <template #default="{ row }">
            <el-tag :type="getLanguageColor(row.language)" size="small">
              {{ getLanguageText(row.language) }}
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
        <el-table-column prop="cron" label="执行计划" width="150">
          <template #default="{ row }">
            <el-tag size="small">{{ row.cron }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="row.enabled ? 'success' : 'info'" size="small">
              {{ row.enabled ? '运行中' : '已暂停' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="上次执行" width="180">
          <template #default="{ row }">
            {{ row.last_run_at ? formatDate(row.last_run_at) : '-' }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="200">
          <template #default="{ row }">
            <el-button-group>
              <el-button
                size="small"
                :type="row.enabled ? 'warning' : 'success'"
                @click="toggleSchedule(row)"
              >
                <el-icon>
                  <VideoPause v-if="row.enabled" />
                  <VideoPlay v-else />
                </el-icon>
              </el-button>
              <el-button size="small" @click="triggerSchedule(row)" title="立即执行">
                <el-icon><VideoPlay /></el-icon>
              </el-button>
              <el-button size="small" type="danger" @click="deleteSchedule(row)">
                <el-icon><Delete /></el-icon>
              </el-button>
            </el-button-group>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-card class="history-card">
      <template #header>
        <span>执行历史</span>
      </template>

      <el-table :data="tasks" v-loading="tasksLoading" stripe>
        <el-table-column prop="script_id" label="脚本ID" width="220" show-overflow-tooltip />
        <el-table-column prop="device_id" label="设备ID" width="220" show-overflow-tooltip />
        <el-table-column label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="getStatusColor(row.status)" size="small">
              {{ getStatusText(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="error" label="错误信息" min-width="200" show-overflow-tooltip />
        <el-table-column label="创建时间" width="180">
          <template #default="{ row }">
            {{ formatDate(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="180">
          <template #default="{ row }">
            <el-button-group>
              <el-button
                size="small"
                type="info"
                @click="showTaskLog(row)"
              >
                <el-icon><View /></el-icon>
              </el-button>
              <el-button
                v-if="row.status === 'failed' || row.status === 'cancelled'"
                size="small"
                type="warning"
                @click="retryTask(row)"
              >
                重试
              </el-button>
              <el-button
                v-if="row.status === 'pending' || row.status === 'running'"
                size="small"
                type="danger"
                @click="cancelTask(row)"
              >
                取消
              </el-button>
            </el-button-group>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 任务日志对话框 -->
    <el-dialog v-model="taskLogVisible" title="任务执行日志" width="700px">
      <div class="task-log-header">
        <el-tag :type="getTaskStatusType(selectedTask?.status)">{{ getTaskStatusText(selectedTask?.status) }}</el-tag>
        <span class="task-log-time">{{ selectedTask?.started_at ? formatDate(selectedTask.started_at) : '-' }} → {{ selectedTask?.completed_at ? formatDate(selectedTask.completed_at) : '-' }}</span>
      </div>
      <div class="task-log-content">
        <div class="log-section">
          <div class="log-label">执行结果：</div>
          <pre class="log-text">{{ selectedTask?.result || '无输出' }}</pre>
        </div>
        <div class="log-section" v-if="selectedTask?.error">
          <div class="log-label log-error">错误信息：</div>
          <pre class="log-text log-error-text">{{ selectedTask.error }}</pre>
        </div>
      </div>
    </el-dialog>

    <el-dialog v-model="scriptDialogVisible" :title="editingScript ? '编辑脚本' : '新建脚本'" width="800px">
      <el-form :model="scriptForm" :rules="scriptRules" ref="scriptFormRef" label-width="100px">
        <el-form-item label="脚本名称" prop="name">
          <el-input v-model="scriptForm.name" placeholder="请输入脚本名称" />
        </el-form-item>
        <el-form-item label="脚本语言" prop="language">
          <el-select v-model="scriptForm.language" style="width: 100%">
            <el-option label="可视化脚本" value="visual" />
            <el-option label="Python" value="python" />
          </el-select>
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="scriptForm.description" type="textarea" placeholder="脚本描述（可选）" />
        </el-form-item>
        <el-form-item label="脚本内容" prop="content">
          <div class="script-content-area">
            <!-- 文件上传 -->
            <el-upload
              class="script-uploader"
              action="#"
              :auto-upload="false"
              :on-change="handleFileChange"
              :show-file-list="false"
              accept=".py,.json,.txt"
            >
              <el-button type="info" size="small">
                <el-icon><Upload /></el-icon>
                上传文件
              </el-button>
            </el-upload>
            <!-- 代码编辑器 -->
            <el-input
              v-model="scriptForm.content"
              type="textarea"
              :rows="15"
              :placeholder="getContentPlaceholder()"
              class="code-editor"
            />
          </div>
        </el-form-item>
        <!-- 可视化脚本积木编辑器 -->
        <el-form-item v-if="scriptForm.language === 'visual'" label="积木编辑">
          <VisualScriptEditor v-model="scriptForm.content" @create-as-python="onCreateAsPython" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="scriptDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveScript" :loading="saving">保存</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="runDialogVisible" title="运行脚本" width="500px">
      <el-form :model="runForm" label-width="100px">
        <el-form-item label="脚本">
          <el-input :value="runForm.scriptName" disabled />
        </el-form-item>
        <el-form-item label="目标设备" prop="device_id">
          <el-select v-model="runForm.device_id" placeholder="选择设备" style="width: 100%">
            <el-option
              v-for="device in availableDevices"
              :key="device.id"
              :label="device.name"
              :value="device.id"
            />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="runDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmRun" :loading="running">执行</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="scheduleDialogVisible" title="创建定时任务" width="500px">
      <el-form :model="scheduleForm" :rules="scheduleRules" ref="scheduleFormRef" label-width="100px">
        <el-form-item label="任务名称" prop="name">
          <el-input v-model="scheduleForm.name" placeholder="请输入任务名称" />
        </el-form-item>
        <el-form-item label="Cron 表达式" prop="cron">
          <el-input v-model="scheduleForm.cron" placeholder="例如: 0 0 * * * (每天零点)" />
        </el-form-item>
        <el-form-item label="目标设备" prop="device_id">
          <el-select v-model="scheduleForm.device_id" placeholder="选择设备" style="width: 100%">
            <el-option
              v-for="device in availableDevices"
              :key="device.id"
              :label="device.name"
              :value="device.id"
            />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="scheduleDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveSchedule" :loading="scheduleSaving">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, ElMessageBox, FormInstance, FormRules } from 'element-plus'
import {
  Plus, Document, Edit, VideoPlay, VideoPause, Clock, Delete, Upload, View
} from '@element-plus/icons-vue'
import { deviceApi, type Device } from '@/api/device'
import {
  scriptApi, scheduleApi, taskApi,
  type Script, type Schedule, type AutomationTask, type ScriptLanguage,
} from '@/api/script'
import VisualScriptEditor from './components/VisualScriptEditor.vue'

const route = useRoute()

const scripts = ref<Script[]>([])
const loading = ref(false)

const schedules = ref<Schedule[]>([])
const schedulesLoading = ref(false)

const tasks = ref<AutomationTask[]>([])
const tasksLoading = ref(false)

const scriptDialogVisible = ref(false)
const editingScript = ref<Script | null>(null)
const scriptFormRef = ref<FormInstance>()
const scriptForm = reactive({
  name: '',
  language: 'visual' as ScriptLanguage,
  description: '',
  content: '',
})
const scriptRules: FormRules = {
  name: [{ required: true, message: '请输入脚本名称', trigger: 'blur' }],
  language: [{ required: true, message: '请选择脚本语言', trigger: 'change' }],
  content: [{ required: true, message: '请输入脚本内容', trigger: 'blur' }],
}
const saving = ref(false)

const runDialogVisible = ref(false)
const runForm = reactive({
  scriptId: '',
  scriptName: '',
  device_id: '',
})
const availableDevices = ref<Device[]>([])
const running = ref(false)

const taskLogVisible = ref(false)
const selectedTask = ref<AutomationTask | null>(null)

function showTaskLog(task: AutomationTask) {
  selectedTask.value = task
  taskLogVisible.value = true
}

function getTaskStatusType(status: string): '' | 'success' | 'warning' | 'info' | 'danger' {
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger'> = {
    pending: 'info',
    running: 'warning',
    completed: 'success',
    failed: 'danger',
    cancelled: 'info',
  }
  return map[status] || 'info'
}

function getTaskStatusText(status: string): string {
  const map: Record<string, string> = {
    pending: '等待中',
    running: '运行中',
    completed: '已完成',
    failed: '失败',
    cancelled: '已取消',
  }
  return map[status] || status
}

const scheduleDialogVisible = ref(false)
const scheduleFormRef = ref<FormInstance>()
const scheduleForm = reactive({
  name: '',
  cron: '',
  script_id: '',
  device_id: '',
})
const scheduleRules: FormRules = {
  name: [{ required: true, message: '请输入任务名称', trigger: 'blur' }],
  cron: [{ required: true, message: '请输入 Cron 表达式', trigger: 'blur' }],
  device_id: [{ required: true, message: '请选择设备', trigger: 'change' }],
}
const scheduleSaving = ref(false)

async function fetchScripts() {
  loading.value = true
  try {
    const res = await scriptApi.list()
    scripts.value = res.data || []
  } catch {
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
  } catch {
    console.error('获取定时任务失败')
  } finally {
    schedulesLoading.value = false
  }
}

async function fetchTasks() {
  tasksLoading.value = true
  try {
    const res = await taskApi.list()
    tasks.value = res.data || []
  } catch {
    console.error('获取执行历史失败')
  } finally {
    tasksLoading.value = false
  }
}

async function fetchDevices() {
  try {
    const res = await deviceApi.list({ page: 1, page_size: 100, status: 'running' })
    availableDevices.value = res.data.items || []
  } catch {
    console.error('获取设备列表失败')
  }
}

function showCreateDialog() {
  editingScript.value = null
  scriptForm.name = ''
  scriptForm.language = 'visual'
  scriptForm.description = ''
  scriptForm.content = ''
  scriptDialogVisible.value = true
}

function editScript(script: Script) {
  editingScript.value = script
  scriptForm.name = script.name
  scriptForm.language = script.language
  scriptForm.description = script.description
  scriptForm.content = script.content
  scriptDialogVisible.value = true
}

function onCreateAsPython(code: string) {
  scriptForm.value.language = 'python'
  scriptForm.value.content = code
}

async function saveScript() {
  const valid = await scriptFormRef.value?.validate()
  if (!valid) return

  saving.value = true
  try {
    if (editingScript.value) {
      await scriptApi.update(editingScript.value.id, {
        name: scriptForm.name,
        language: scriptForm.language,
        description: scriptForm.description,
        content: scriptForm.content,
      })
      ElMessage.success('脚本已更新')
    } else {
      await scriptApi.create({
        name: scriptForm.name,
        language: scriptForm.language,
        description: scriptForm.description,
        content: scriptForm.content,
      })
      ElMessage.success('脚本已创建')
    }
    scriptDialogVisible.value = false
    fetchScripts()
  } catch {
    ElMessage.error('保存失败')
  } finally {
    saving.value = false
  }
}

function runScript(script: Script) {
  runForm.scriptId = script.id
  runForm.scriptName = script.name
  runForm.device_id = ''
  fetchDevices()
  runDialogVisible.value = true
}

async function confirmRun() {
  if (!runForm.device_id) {
    ElMessage.warning('请选择设备')
    return
  }

  running.value = true
  try {
    await taskApi.create({
      script_id: runForm.scriptId,
      device_id: runForm.device_id,
    })
    ElMessage.success('任务已提交')
    runDialogVisible.value = false
    fetchTasks()
  } catch {
    ElMessage.error('执行失败')
  } finally {
    running.value = false
  }
}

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

function showScheduleDialog(script: Script) {
  scheduleForm.name = script.name + ' 定时任务'
  scheduleForm.script_id = script.id
  scheduleForm.cron = ''
  scheduleForm.device_id = ''
  fetchDevices()
  scheduleDialogVisible.value = true
}

function showTaskCreateDialog() {
  ElMessage.info('请先在脚本列表中点击时钟图标创建定时任务')
}

async function saveSchedule() {
  const valid = await scheduleFormRef.value?.validate()
  if (!valid) return

  scheduleSaving.value = true
  try {
    await scheduleApi.create({
      name: scheduleForm.name,
      type: 'script',
      cron: scheduleForm.cron,
      script_id: scheduleForm.script_id,
      device_id: scheduleForm.device_id,
    })
    ElMessage.success('定时任务已创建')
    scheduleDialogVisible.value = false
    fetchSchedules()
  } catch {
    ElMessage.error('创建失败')
  } finally {
    scheduleSaving.value = false
  }
}

async function toggleSchedule(schedule: Schedule) {
  try {
    if (schedule.enabled) {
      await scheduleApi.pause(schedule.id)
      ElMessage.success('已暂停')
    } else {
      await scheduleApi.resume(schedule.id)
      ElMessage.success('已启用')
    }
    fetchSchedules()
  } catch {
    ElMessage.error('操作失败')
  }
}

async function triggerSchedule(schedule: Schedule) {
  try {
    await scheduleApi.trigger(schedule.id)
    ElMessage.success('已触发执行')
    fetchTasks()
  } catch {
    ElMessage.error('触发失败')
  }
}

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

async function cancelTask(task: AutomationTask) {
  try {
    await taskApi.cancel(task.id)
    ElMessage.success('任务已取消')
    fetchTasks()
  } catch {
    ElMessage.error('取消失败')
  }
}

async function retryTask(task: AutomationTask) {
  try {
    await taskApi.retry(task.id)
    ElMessage.success('任务已重试')
    fetchTasks()
  } catch {
    ElMessage.error('重试失败')
  }
}

function formatDate(date?: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

function getLanguageColor(lang: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger' | 'primary'> = {
    visual: 'primary',
    python: 'danger',
  }
  return map[lang] || 'info'
}

function getLanguageText(lang: string) {
  const map: Record<string, string> = {
    visual: '可视化',
    python: 'Python',
  }
  return map[lang] || lang
}

function getStatusColor(status: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger' | 'primary'> = {
    pending: 'info',
    running: 'primary',
    completed: 'success',
    failed: 'danger',
    cancelled: 'warning',
  }
  return map[status] || ''
}

function getStatusText(status: string) {
  const map: Record<string, string> = {
    pending: '等待中',
    running: '运行中',
    completed: '已完成',
    failed: '失败',
    cancelled: '已取消',
  }
  return map[status] || status
}

function getContentPlaceholder(): string {
  const placeholders: Record<string, string> = {
    visual: '[\n  {"type": "tap", "params": {"x": 540, "y": 960}},\n  {"type": "wait", "params": {"duration": 1000}}\n]',
    python: 'import asyncio\n\nasync def main():\n    await tap(540, 960)\n    await wait(1000)\n    await text("Hello")\n\nasyncio.run(main())',
  }
  return placeholders[scriptForm.language] || '请输入脚本内容'
}

function handleFileChange(file: any) {
  const reader = new FileReader()
  reader.onload = (e) => {
    scriptForm.content = e.target?.result as string
    ElMessage.success(`已加载文件: ${file.name}`)
  }
  reader.onerror = () => {
    ElMessage.error('文件读取失败')
  }
  reader.readAsText(file.raw)
}

onMounted(() => {
  fetchScripts()
  fetchSchedules()
  fetchTasks()

  // 处理从取色面板跳转过来的预填充数据
  const query = route.query
  if (query.prefill === '1') {
    scriptForm.name = (query.name as string) || ''
    scriptForm.language = (query.language as ScriptLanguage) || 'python'
    scriptForm.description = '由取色面板自动生成'
    scriptForm.content = query.content ? decodeURIComponent(query.content as string) : ''
    editingScript.value = null
    scriptDialogVisible.value = true
  }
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

.code-editor :deep(textarea) {
  font-family: 'Monaco', 'Menlo', 'Ubuntu Mono', monospace;
  font-size: 13px;
}

.task-log-header {
  display: flex;
  align-items: center;
  gap: 12px;
  margin-bottom: 16px;
}

.task-log-time {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.task-log-content {
  max-height: 60vh;
  overflow-y: auto;
}

.log-section {
  margin-bottom: 16px;
}

.log-label {
  font-weight: 600;
  font-size: 13px;
  margin-bottom: 8px;
  color: var(--el-text-color-regular);
}

.log-label.log-error {
  color: var(--el-color-danger);
}

.log-text {
  background: var(--el-fill-color-light);
  padding: 12px;
  border-radius: 4px;
  font-family: 'Monaco', 'Menlo', 'Ubuntu Mono', monospace;
  font-size: 12px;
  line-height: 1.6;
  white-space: pre-wrap;
  word-break: break-all;
  margin: 0;
  max-height: 300px;
  overflow-y: auto;
}

.log-error-text {
  color: var(--el-color-danger);
  background: var(--el-color-danger-light-9);
}
</style>
