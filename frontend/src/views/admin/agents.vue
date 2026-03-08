<template>
  <div class="admin-agents-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>节点管理</span>
          <el-button type="primary" @click="showCreateDialog">
            <el-icon><Plus /></el-icon>
            添加节点
          </el-button>
        </div>
      </template>

      <!-- 节点列表 -->
      <el-table :data="agents" v-loading="loading" stripe>
        <el-table-column prop="name" label="节点名称" width="150" />
        <el-table-column prop="host" label="地址" width="180">
          <template #default="{ row }">
            {{ row.host }}:{{ row.port }}
          </template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="row.status === 'online' ? 'success' : 'danger'" size="small">
              {{ row.status === 'online' ? '在线' : '离线' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="device_count" label="设备数" width="100">
          <template #default="{ row }">
            {{ row.running_devices }} / {{ row.total_devices }}
          </template>
        </el-table-column>
        <el-table-column prop="cpu_usage" label="CPU" width="120">
          <template #default="{ row }">
            <el-progress :percentage="row.cpu_usage" :stroke-width="8" :color="getProgressColor(row.cpu_usage)" />
          </template>
        </el-table-column>
        <el-table-column prop="memory_usage" label="内存" width="120">
          <template #default="{ row }">
            <el-progress :percentage="row.memory_usage" :stroke-width="8" :color="getProgressColor(row.memory_usage)" />
          </template>
        </el-table-column>
        <el-table-column prop="version" label="版本" width="100" />
        <el-table-column prop="last_heartbeat" label="最后心跳" width="160">
          <template #default="{ row }">
            {{ formatTime(row.last_heartbeat) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template #default="{ row }">
            <el-button size="small" text @click="viewAgent(row)">详情</el-button>
            <el-button size="small" text @click="editAgent(row)">编辑</el-button>
            <el-button size="small" text type="danger" @click="deleteAgent(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 创建/编辑节点对话框 -->
    <el-dialog v-model="dialogVisible" :title="editingAgent ? '编辑节点' : '添加节点'" width="500px">
      <el-form :model="agentForm" :rules="agentRules" ref="formRef" label-width="100px">
        <el-form-item label="节点名称" prop="name">
          <el-input v-model="agentForm.name" placeholder="例如: node-bj-01" />
        </el-form-item>
        <el-form-item label="主机地址" prop="host">
          <el-input v-model="agentForm.host" placeholder="IP 或域名" />
        </el-form-item>
        <el-form-item label="端口" prop="port">
          <el-input-number v-model="agentForm.port" :min="1" :max="65535" />
        </el-form-item>
        <el-form-item label="最大设备数">
          <el-input-number v-model="agentForm.max_devices" :min="1" :max="1000" />
        </el-form-item>
        <el-form-item label="区域">
          <el-input v-model="agentForm.region" placeholder="例如: 北京" />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="agentForm.description" type="textarea" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveAgent" :loading="saving">保存</el-button>
      </template>
    </el-dialog>

    <!-- 节点详情对话框 -->
    <el-dialog v-model="detailVisible" title="节点详情" width="700px">
      <el-descriptions :column="2" border>
        <el-descriptions-item label="节点名称">{{ detailAgent?.name }}</el-descriptions-item>
        <el-descriptions-item label="状态">
          <el-tag :type="detailAgent?.status === 'online' ? 'success' : 'danger'" size="small">
            {{ detailAgent?.status === 'online' ? '在线' : '离线' }}
          </el-tag>
        </el-descriptions-item>
        <el-descriptions-item label="地址">{{ detailAgent?.host }}:{{ detailAgent?.port }}</el-descriptions-item>
        <el-descriptions-item label="版本">{{ detailAgent?.version }}</el-descriptions-item>
        <el-descriptions-item label="总设备数">{{ detailAgent?.total_devices }}</el-descriptions-item>
        <el-descriptions-item label="运行设备数">{{ detailAgent?.running_devices }}</el-descriptions-item>
        <el-descriptions-item label="CPU使用率">{{ detailAgent?.cpu_usage }}%</el-descriptions-item>
        <el-descriptions-item label="内存使用率">{{ detailAgent?.memory_usage }}%</el-descriptions-item>
        <el-descriptions-item label="区域">{{ detailAgent?.region || '-' }}</el-descriptions-item>
        <el-descriptions-item label="最后心跳">{{ formatTime(detailAgent?.last_heartbeat) }}</el-descriptions-item>
      </el-descriptions>

      <el-divider>设备列表</el-divider>
      <el-table :data="agentDevices" max-height="300">
        <el-table-column prop="device_id" label="设备ID" width="150" />
        <el-table-column prop="name" label="名称" width="150" />
        <el-table-column prop="status" label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="row.status === 'running' ? 'success' : 'info'" size="small">
              {{ row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="cpu_usage" label="CPU" width="100" />
        <el-table-column prop="memory_usage" label="内存" width="100" />
      </el-table>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { ElMessage, ElMessageBox, FormInstance, FormRules } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'

interface Agent {
  id: string
  name: string
  host: string
  port: number
  status: string
  total_devices: number
  running_devices: number
  cpu_usage: number
  memory_usage: number
  version: string
  region?: string
  last_heartbeat: string
}

interface AgentDevice {
  device_id: string
  name: string
  status: string
  cpu_usage: number
  memory_usage: number
}

const loading = ref(false)
const saving = ref(false)
const dialogVisible = ref(false)
const detailVisible = ref(false)
const editingAgent = ref<Agent | null>(null)
const agents = ref<Agent[]>([])
const detailAgent = ref<Agent | null>(null)
const agentDevices = ref<AgentDevice[]>([])

const formRef = ref<FormInstance>()
const agentForm = reactive({
  name: '',
  host: '',
  port: 8080,
  max_devices: 50,
  region: '',
  description: '',
})

const agentRules: FormRules = {
  name: [{ required: true, message: '请输入节点名称', trigger: 'blur' }],
  host: [{ required: true, message: '请输入主机地址', trigger: 'blur' }],
  port: [{ required: true, message: '请输入端口', trigger: 'blur' }],
}

// 加载节点列表
async function loadAgents() {
  loading.value = true
  try {
    // const res = await adminApi.getAgents()
    // agents.value = res.data

    // 模拟数据
    agents.value = [
      {
        id: '1',
        name: 'node-bj-01',
        host: '192.168.1.100',
        port: 8080,
        status: 'online',
        total_devices: 20,
        running_devices: 15,
        cpu_usage: 45,
        memory_usage: 60,
        version: '1.0.0',
        region: '北京',
        last_heartbeat: new Date().toISOString(),
      },
      {
        id: '2',
        name: 'node-sh-01',
        host: '192.168.1.101',
        port: 8080,
        status: 'online',
        total_devices: 15,
        running_devices: 10,
        cpu_usage: 30,
        memory_usage: 40,
        version: '1.0.0',
        region: '上海',
        last_heartbeat: new Date(Date.now() - 60000).toISOString(),
      },
      {
        id: '3',
        name: 'node-gz-01',
        host: '192.168.1.102',
        port: 8080,
        status: 'offline',
        total_devices: 10,
        running_devices: 0,
        cpu_usage: 0,
        memory_usage: 0,
        version: '1.0.0',
        region: '广州',
        last_heartbeat: new Date(Date.now() - 3600000).toISOString(),
      },
    ]
  } catch (error) {
    ElMessage.error('加载失败')
  } finally {
    loading.value = false
  }
}

// 显示创建对话框
function showCreateDialog() {
  editingAgent.value = null
  agentForm.name = ''
  agentForm.host = ''
  agentForm.port = 8080
  agentForm.max_devices = 50
  agentForm.region = ''
  agentForm.description = ''
  dialogVisible.value = true
}

// 编辑节点
function editAgent(agent: Agent) {
  editingAgent.value = agent
  agentForm.name = agent.name
  agentForm.host = agent.host
  agentForm.port = agent.port
  agentForm.max_devices = agent.total_devices
  agentForm.region = agent.region || ''
  dialogVisible.value = true
}

// 保存节点
async function saveAgent() {
  const valid = await formRef.value?.validate()
  if (!valid) return

  saving.value = true
  try {
    if (editingAgent.value) {
      // await adminApi.updateAgent(editingAgent.value.id, agentForm)
      ElMessage.success('更新成功')
    } else {
      // await adminApi.createAgent(agentForm)
      ElMessage.success('添加成功')
    }
    dialogVisible.value = false
    loadAgents()
  } catch (error) {
    ElMessage.error('保存失败')
  } finally {
    saving.value = false
  }
}

// 删除节点
async function deleteAgent(agent: Agent) {
  try {
    await ElMessageBox.confirm(
      `确定要删除节点 "${agent.name}" 吗？该节点上的设备将被迁移。`,
      '删除确认',
      { type: 'warning' }
    )
    // await adminApi.deleteAgent(agent.id)
    ElMessage.success('删除成功')
    loadAgents()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

// 查看节点详情
async function viewAgent(agent: Agent) {
  detailAgent.value = agent
  // 加载节点上的设备
  // const res = await adminApi.getAgentDevices(agent.id)
  // agentDevices.value = res.data

  // 模拟数据
  agentDevices.value = [
    {
      device_id: 'd001',
      name: 'Device-001',
      status: 'running',
      cpu_usage: 15,
      memory_usage: 512,
    },
    {
      device_id: 'd002',
      name: 'Device-002',
      status: 'stopped',
      cpu_usage: 0,
      memory_usage: 0,
    },
  ]
  detailVisible.value = true
}

// 格式化时间
function formatTime(date?: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

// 获取进度条颜色
function getProgressColor(percentage: number) {
  if (percentage < 50) return '#67c23a'
  if (percentage < 80) return '#e6a23c'
  return '#f56c6c'
}

onMounted(() => {
  loadAgents()
})
</script>

<style scoped>
.admin-agents-page {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}
</style>
