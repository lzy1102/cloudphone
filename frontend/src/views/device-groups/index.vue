<template>
  <div class="device-groups-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>设备分组</span>
          <el-button type="primary" @click="showCreateDialog">
            <el-icon><Plus /></el-icon>
            新建分组
          </el-button>
        </div>
      </template>

      <!-- 分组树 -->
      <div class="groups-container">
        <div class="groups-tree">
          <el-tree
            :data="treeData"
            :props="defaultProps"
            node-key="id"
            highlight-current
            @node-click="handleNodeClick"
          >
            <template #default="{ node }">
              <span class="tree-node">
                <el-icon v-if="node.children?.length" :size="16"><Folder /></el-icon>
                <el-icon v-else :size="16"><FolderOpened /></el-icon>
                <span>{{ node.name }}</span>
                <span class="device-count">{{ node.device_count || 0 }} 台设备</span>
              </span>
            </template>
          </el-tree>
        </div>

        <!-- 分组详情 -->
        <div class="group-detail" v-if="selectedGroup">
          <div class="detail-header">
            <h3>{{ selectedGroup.name }}</h3>
            <div class="detail-actions">
              <el-button size="small" @click="editGroup">编辑</el-button>
              <el-button size="small" type="danger" @click="deleteGroup">删除</el-button>
            </div>
          </div>

          <!-- 分组设备列表 -->
          <div class="group-devices">
            <div class="devices-header">
              <span>分组设备 ({{ groupDevices.length }})</span>
              <el-button size="small" @click="showAddDevicesDialog">
                <el-icon><Plus /></el-icon>
                添加设备
              </el-button>
            </div>

            <el-table :data="groupDevices" stripe size="small">
              <el-table-column prop="name" label="设备名称" min-width="150" />
              <el-table-column prop="status" label="状态" width="100">
                <template #default="{ row }">
                  <el-tag :type="getStatusType(row.status)" size="small">
                    {{ getStatusText(row.status) }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column label="操作" width="100">
                <template #default="{ row }">
                  <el-button size="small" text type="danger" @click="removeDevice(row)">
                    移出
                  </el-button>
                </template>
              </el-table-column>
            </el-table>
          </div>
        </div>
      </div>
    </el-card>

    <!-- 创建/编辑分组对话框 -->
    <el-dialog v-model="dialogVisible" :title="editingGroup ? '编辑分组' : '新建分组'" width="400px">
      <el-form :model="groupForm" :rules="groupRules" ref="formRef" label-width="80px">
        <el-form-item label="分组名称" prop="name">
          <el-input v-model="groupForm.name" placeholder="请输入分组名称" />
        </el-form-item>
        <el-form-item label="父级分组">
          <el-tree-select
            v-model="groupForm.parent_id"
            :data="treeData"
            :props="defaultProps"
            placeholder="选择父级分组"
            clearable
          />
        </el-form-item>
        <el-form-item label="描述">
          <el-input v-model="groupForm.description" type="textarea" placeholder="分组描述（可选）" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveGroup" :loading="saving">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { ElMessage, ElMessageBox, FormInstance, FormRules } from 'element-plus'
import { Plus, Folder, FolderOpened } from '@element-plus/icons-vue'
import type { DeviceGroup } from '@/api/device'

interface TreeNode {
  id: string
  name: string
  device_count: number
  children?: TreeNode[]
}

interface GroupDevice {
  id: string
  name: string
  status: string
}

const loading = ref(false)
const saving = ref(false)
const dialogVisible = ref(false)
const editingGroup = ref<DeviceGroup | null>(null)
const selectedGroup = ref<DeviceGroup | null>(null)
const treeData = ref<TreeNode[]>([])
const groupDevices = ref<GroupDevice[]>([])

const formRef = ref<FormInstance>()
const groupForm = reactive({
  name: '',
  parent_id: '',
  description: '',
})

const groupRules: FormRules = {
  name: [{ required: true, message: '请输入分组名称', trigger: 'blur' }],
}

const defaultProps = {
  children: 'children',
  label: 'name',
}

// 加载分组树
async function loadGroups() {
  loading.value = true
  try {
    // const res = await deviceGroupApi.listTree()
    // treeData.value = res.data

    // 模拟数据
    treeData.value = [
      {
        id: 'default',
        name: '默认分组',
        device_count: 5,
        children: [
          { id: 'g1', name: '测试设备', device_count: 3 },
          { id: 'g2', name: '生产设备', device_count: 2 },
        ],
      },
    ]
  } finally {
    loading.value = false
  }
}

// 处理节点点击
function handleNodeClick(data: { node: TreeNode }) {
  selectedGroup.value = data.node as unknown as DeviceGroup
  loadGroupDevices(data.node.id)
}

// 加载分组设备
async function loadGroupDevices(_groupId: string) {
  try {
    // const res = await deviceGroupApi.getDevices(groupId)
    // groupDevices.value = res.data

    // 模拟数据
    groupDevices.value = [
      { id: 'd1', name: 'Device-001', status: 'running' },
      { id: 'd2', name: 'Device-002', status: 'stopped' },
      { id: 'd3', name: 'Device-003', status: 'running' },
    ]
  } catch (error) {
    console.error('加载设备失败', error)
  }
}

// 显示创建对话框
function showCreateDialog() {
  editingGroup.value = null
  groupForm.name = ''
  groupForm.parent_id = ''
  groupForm.description = ''
  dialogVisible.value = true
}

// 编辑分组
function editGroup() {
  if (!selectedGroup.value) return

  editingGroup.value = selectedGroup.value
  groupForm.name = selectedGroup.value.name
  groupForm.parent_id = (selectedGroup.value as any).parent_id || ''
  groupForm.description = (selectedGroup.value as any).description || ''
  dialogVisible.value = true
}

// 保存分组
async function saveGroup() {
  const valid = await formRef.value?.validate()
  if (!valid) return

  saving.value = true
  try {
    if (editingGroup.value) {
      // await deviceGroupApi.update(editingGroup.value.id, groupForm)
      ElMessage.success('更新成功')
    } else {
      // await deviceGroupApi.create(groupForm)
      ElMessage.success('创建成功')
    }
    dialogVisible.value = false
    loadGroups()
  } catch (error) {
    ElMessage.error('保存失败')
  } finally {
    saving.value = false
  }
}

// 删除分组
async function deleteGroup() {
  if (!selectedGroup.value) return

  try {
    await ElMessageBox.confirm('确定要删除此分组吗？分组下的设备将移至默认分组。', '删除确认', { type: 'warning' })

    // await deviceGroupApi.delete(selectedGroup.value.id)
    ElMessage.success('删除成功')
    selectedGroup.value = null
    groupDevices.value = []
    loadGroups()
  } catch (error) {
    if (error !== 'cancel')
    {
      ElMessage.error('删除失败')
    }
  }
}

// 显示添加设备对话框
function showAddDevicesDialog() {
  ElMessage.info('添加设备功能开发中')
}

// 移出设备
async function removeDevice(device: GroupDevice) {
  try {
    await ElMessageBox.confirm(`确定将设备 "${device.name}" 从此分组移出吗？`, '确认移出', { type: 'warning' })

    // await deviceGroupApi.removeDevice(selectedGroup.value!.id, device.id)
    groupDevices.value = groupDevices.value.filter(d => d.id !== device.id)
    ElMessage.success('移出成功')
  } catch (error) {
    if (error !== 'cancel')
    {
      ElMessage.error('移出失败')
    }
  }
}

// 获取状态类型
function getStatusType(status: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger' | 'primary'> = {
    running: 'success',
    stopped: 'info',
    creating: 'warning',
    error: 'danger',
  }
  return map[status] || ''
}

// 获取状态文本
function getStatusText(status: string) {
  const map: Record<string, string> = {
    running: '运行中',
    stopped: '已停止',
    creating: '创建中',
    error: '错误',
  }
  return map[status] || status
}

onMounted(() => {
  loadGroups()
})
</script>

<style scoped>
.device-groups-page {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.groups-container {
  display: flex;
  gap: 20px;
  min-height: 600px;
}

.groups-tree {
  width: 300px;
  flex-shrink: 0;
  background: var(--el-fill-color-lighter);
  border-radius: 8px;
  padding: 16px;
}

.tree-node {
  display: flex;
  align-items: center;
  gap: 8px;
  width: 100%;
}

.device-count {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  margin-left: auto;
}

.group-detail {
  flex: 1;
  min-width: 0;
}

.detail-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 20px;
}

.detail-actions {
  display: flex;
  gap: 10px;
}

.group-devices {
  background: var(--el-fill-color-lighter);
  border-radius: 8px;
  padding: 16px;
}

.devices-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
}
</style>
