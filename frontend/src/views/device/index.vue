<template>
  <div class="device-list">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>设备管理</span>
          <el-button type="primary" @click="showCreateDialog">
            <el-icon><Plus /></el-icon>
            创建设备
          </el-button>
        </div>
      </template>

      <!-- 搜索栏 -->
      <el-form :inline="true" :model="searchForm" class="search-form">
        <el-form-item label="设备名称">
          <el-input v-model="searchForm.name" placeholder="请输入设备名称" clearable />
        </el-form-item>
        <el-form-item label="平台">
          <el-select v-model="searchForm.platform" placeholder="请选择平台" clearable>
            <el-option label="Android" value="android" />
            <el-option label="iOS" value="ios" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="searchForm.status" placeholder="请选择状态" clearable>
            <el-option label="运行中" value="running" />
            <el-option label="已停止" value="stopped" />
            <el-option label="创建中" value="creating" />
            <el-option label="错误" value="error" />
          </el-select>
        </el-form-item>
        <el-form-item label="标签">
          <el-input v-model="searchForm.tags" placeholder="标签" clearable />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="fetchDevices">
            <el-icon><Search /></el-icon>
            搜索
          </el-button>
          <el-button @click="resetSearch">重置</el-button>
        </el-form-item>
      </el-form>

      <!-- 批量操作 -->
      <div class="batch-actions" v-if="selectedDevices.length > 0">
        <el-button type="success" @click="batchStart">批量启动</el-button>
        <el-button type="warning" @click="batchStop">批量停止</el-button>
        <el-button type="danger" @click="batchDelete">批量删除</el-button>
        <span class="selected-count">已选择 {{ selectedDevices.length }} 个设备</span>
      </div>

      <!-- 设备列表 -->
      <el-table
        :data="devices"
        v-loading="loading"
        @selection-change="handleSelectionChange"
        stripe
      >
        <el-table-column type="selection" width="50" />
        <el-table-column prop="name" label="设备名称" min-width="150">
          <template #default="{ row }">
            <div class="device-name">
              <el-link type="primary" @click="goToDetail(row)">{{ row.name }}</el-link>
              <el-tag size="small" class="ml-2" :type="getPlatformTagType(row.platform)">
                {{ getPlatformText(row.platform) }}
              </el-tag>
              <el-tag v-if="row.tags?.length" size="small" class="ml-2">
                {{ row.tags[0] }}
              </el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="device_id" label="设备ID" width="180" />
        <el-table-column prop="status" label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="getStatusType(row.status)">
              {{ getStatusText(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="config.memory" label="配置" width="120">
          <template #default="{ row }">
            {{ row.config?.memory || 2 }}GB / {{ row.config?.storage || 16 }}GB
          </template>
        </el-table-column>
        <el-table-column prop="agent_id" label="节点" width="120">
          <template #default="{ row }">
            <el-tag size="small" type="info">{{ row.agent_id || '未分配' }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="创建时间" width="180">
          <template #default="{ row }">
            {{ formatDate(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="280" fixed="right">
          <template #default="{ row }">
            <el-button-group>
              <el-button size="small" type="primary" @click="goToDetail(row)">
                <el-icon><View /></el-icon>
              </el-button>
              <el-button
                size="small"
                :type="row.status === 'running' ? 'warning' : 'success'"
                @click="toggleDevice(row)"
              >
                <el-icon>
                  <VideoPlay v-if="row.status !== 'running'" />
                  <VideoPause v-else />
                </el-icon>
              </el-button>
              <el-button size="small" type="info" @click="showBackupDialog(row)">
                <el-icon><Folder /></el-icon>
              </el-button>
              <el-button size="small" type="danger" @click="deleteDevice(row)">
                <el-icon><Delete /></el-icon>
              </el-button>
            </el-button-group>
          </template>
        </el-table-column>
      </el-table>

      <!-- 分页 -->
      <el-pagination
        v-model:current-page="pagination.page"
        v-model:page-size="pagination.pageSize"
        :total="pagination.total"
        :page-sizes="[10, 20, 50, 100]"
        layout="total, sizes, prev, pager, next, jumper"
        class="pagination"
        @size-change="fetchDevices"
        @current-change="fetchDevices"
      />
    </el-card>

    <!-- 创建设备对话框 -->
    <el-dialog v-model="createDialogVisible" title="创建设备" width="500px">
      <el-form :model="createForm" :rules="createRules" ref="createFormRef" label-width="100px">
        <el-form-item label="设备名称" prop="name">
          <el-input v-model="createForm.name" placeholder="请输入设备名称" />
        </el-form-item>
        <el-form-item label="内存" prop="ram">
          <el-select v-model="createForm.ram" style="width: 100%">
            <el-option label="2 GB" :value="2" />
            <el-option label="4 GB" :value="4" />
            <el-option label="8 GB" :value="8" />
          </el-select>
        </el-form-item>
        <el-form-item label="存储" prop="storage">
          <el-select v-model="createForm.storage" style="width: 100%">
            <el-option label="16 GB" :value="16" />
            <el-option label="32 GB" :value="32" />
            <el-option label="64 GB" :value="64" />
          </el-select>
        </el-form-item>
        <el-form-item label="Android版本" prop="android_version">
          <el-select v-model="createForm.android_version" style="width: 100%">
            <el-option label="Android 10" value="10" />
            <el-option label="Android 11" value="11" />
            <el-option label="Android 12" value="12" />
            <el-option label="Android 13" value="13" />
          </el-select>
        </el-form-item>
        <el-form-item label="使用代理">
          <el-switch v-model="createForm.proxy_enabled" />
        </el-form-item>
        <el-form-item label="选择代理" v-if="createForm.proxy_enabled">
          <el-select v-model="createForm.proxy_id" placeholder="选择代理" style="width: 100%" filterable>
            <el-option
              v-for="proxy in proxies"
              :key="proxy.id"
              :label="`${proxy.name} (${proxy.host}:${proxy.port})`"
              :value="proxy.id"
            >
              <div style="display: flex; justify-content: space-between;">
                <span>{{ proxy.name }}</span>
                <el-tag size="small" :type="proxy.status === 'active' ? 'success' : 'info'">
                  {{ proxy.region || proxy.type.toUpperCase() }}
                </el-tag>
              </div>
            </el-option>
          </el-select>
          <div class="proxy-tip" v-if="proxies.length === 0">
            暂无可用代理，
            <el-link type="primary" @click="$router.push('/proxies')">去添加</el-link>
          </div>
        </el-form-item>
        <el-form-item label="自动启动">
          <el-switch v-model="createForm.auto_start" />
          <span class="form-tip">创建后自动启动设备</span>
        </el-form-item>
        <el-form-item label="标签">
          <el-select v-model="createForm.tags" multiple placeholder="选择标签" style="width: 100%">
            <el-option label="测试" value="test" />
            <el-option label="生产" value="production" />
            <el-option label="开发" value="development" />
          </el-select>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="createDevice" :loading="creating">创建</el-button>
      </template>
    </el-dialog>

    <!-- 备份对话框 -->
    <el-dialog v-model="backupDialogVisible" title="创建备份" width="400px">
      <el-form :model="backupForm" label-width="80px">
        <el-form-item label="设备">
          <el-input :value="backupForm.deviceName" disabled />
        </el-form-item>
        <el-form-item label="备份类型">
          <el-radio-group v-model="backupForm.type">
            <el-radio label="manual">手动备份</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="backupForm.description" type="textarea" placeholder="备份备注（可选）" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="backupDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="createBackup" :loading="backingUp">创建备份</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox, FormInstance, FormRules } from 'element-plus'
import {
  Plus, Search, View, VideoPlay, VideoPause, Folder, Delete
} from '@element-plus/icons-vue'
import { deviceApi } from '@/api/device'
import { backupApi } from '@/api/backup'
import { proxyApi, type Proxy } from '@/api/proxy'
import type { Device } from '@/api/device'

const router = useRouter()

// 搜索表单
const searchForm = reactive({
  name: '',
  platform: '',
  status: '',
  tags: '',
})

// 分页
const pagination = reactive({
  page: 1,
  pageSize: 20,
  total: 0,
})

// 设备列表
const devices = ref<Device[]>([])
const loading = ref(false)
const selectedDevices = ref<Device[]>([])

// 创建对话框
const createDialogVisible = ref(false)
const createFormRef = ref<FormInstance>()
const createForm = reactive({
  name: '',
  ram: 2,
  storage: 16,
  android_version: '12',
  tags: [] as string[],
  proxy_enabled: false,
  proxy_id: '',
  auto_start: true, // 默认自动启动
})
const createRules: FormRules = {
  name: [
    { required: true, message: '请输入设备名称', trigger: 'blur' },
    { min: 2, max: 50, message: '设备名称长度应为 2-50 个字符', trigger: 'blur' },
  ],
}
const creating = ref(false)

// 代理列表
const proxies = ref<Proxy[]>([])

// 备份对话框
const backupDialogVisible = ref(false)
const backupForm = reactive({
  deviceId: '',
  deviceName: '',
  type: 'manual',
  description: '',
})
const backingUp = ref(false)

// 获取设备列表
async function fetchDevices() {
  loading.value = true
  try {
    const res = await deviceApi.list({
      page: pagination.page,
      page_size: pagination.pageSize,
      name: searchForm.name || undefined,
      platform: searchForm.platform || undefined,
      status: searchForm.status || undefined,
      tags: searchForm.tags || undefined,
    })
    devices.value = res.data.items || []
    pagination.total = res.data.total || 0
  } catch (error) {
    ElMessage.error('获取设备列表失败')
  } finally {
    loading.value = false
  }
}

// 重置搜索
function resetSearch() {
  searchForm.name = ''
  searchForm.platform = ''
  searchForm.status = ''
  searchForm.tags = ''
  fetchDevices()
}

// 选择变化
function handleSelectionChange(selection: Device[]) {
  selectedDevices.value = selection
}

// 显示创建对话框
function showCreateDialog() {
  createForm.name = ''
  createForm.ram = 2
  createForm.storage = 16
  createForm.android_version = '12'
  createForm.tags = []
  createForm.proxy_enabled = false
  createForm.proxy_id = ''
  createDialogVisible.value = true
}

// 创建设备
async function createDevice() {
  const valid = await createFormRef.value?.validate()
  if (!valid) return

  creating.value = true
  try {
    // 构建请求
    const request: any = {
      name: createForm.name,
      config: {
        memory: createForm.ram,
        storage: createForm.storage,
        android_version: createForm.android_version,
      },
      tags: createForm.tags,
    }

    // 添加代理配置
    if (createForm.proxy_enabled && createForm.proxy_id) {
      const selectedProxy = proxies.value.find(p => p.id === createForm.proxy_id)
      if (selectedProxy) {
        request.proxy = {
          enabled: true,
          proxy_id: selectedProxy.id,
          name: selectedProxy.name,
          type: selectedProxy.type,
          host: selectedProxy.host,
          port: selectedProxy.port,
          url: selectedProxy.url || buildProxyUrl(selectedProxy),
          dns: selectedProxy.dns || '8.8.8.8',
          region: selectedProxy.region,
        }
      }
    }

    // 添加自动启动选项
    request.auto_start = createForm.auto_start

    await deviceApi.create(request)
    ElMessage.success(createForm.auto_start ? '设备创建并启动成功' : '设备创建成功')
    createDialogVisible.value = false
    fetchDevices()
  } catch (error) {
    ElMessage.error('创建设备失败')
  } finally {
    creating.value = false
  }
}

// 构建代理 URL
function buildProxyUrl(proxy: Proxy): string {
  const auth = proxy.username ? `${proxy.username}:${proxy.password}@` : ''
  return `${proxy.type}://${auth}${proxy.host}:${proxy.port}`
}

// 获取代理列表
async function fetchProxies() {
  try {
    const res = await proxyApi.list()
    proxies.value = res.data || []
  } catch (error) {
    console.error('获取代理列表失败')
  }
}

// 跳转详情
function goToDetail(device: Device) {
  router.push(`/devices/${device.id}`)
}

// 切换设备状态
async function toggleDevice(device: Device) {
  try {
    if (device.status === 'running') {
      await deviceApi.stop(device.id)
      ElMessage.success('设备已停止')
    } else {
      await deviceApi.start(device.id)
      ElMessage.success('设备已启动')
    }
    fetchDevices()
  } catch (error) {
    ElMessage.error('操作失败')
  }
}

// 删除设备
async function deleteDevice(device: Device) {
  try {
    await ElMessageBox.confirm(
      `确定要删除设备 "${device.name}" 吗？删除后可在回收站恢复。`,
      '删除设备',
      { type: 'warning' }
    )
    await deviceApi.delete(device.id)
    ElMessage.success('设备已移入回收站')
    fetchDevices()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

// 批量启动
async function batchStart() {
  const ids = selectedDevices.value.map(d => d.id)
  try {
    await deviceApi.batchStart(ids)
    ElMessage.success('批量启动成功')
    fetchDevices()
  } catch (error) {
    ElMessage.error('批量启动失败')
  }
}

// 批量停止
async function batchStop() {
  const ids = selectedDevices.value.map(d => d.id)
  try {
    await deviceApi.batchStop(ids)
    ElMessage.success('批量停止成功')
    fetchDevices()
  } catch (error) {
    ElMessage.error('批量停止失败')
  }
}

// 批量删除
async function batchDelete() {
  try {
    await ElMessageBox.confirm(
      `确定要删除选中的 ${selectedDevices.value.length} 个设备吗？`,
      '批量删除',
      { type: 'warning' }
    )
    const ids = selectedDevices.value.map(d => d.id)
    await deviceApi.batchDelete(ids)
    ElMessage.success('批量删除成功')
    fetchDevices()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('批量删除失败')
    }
  }
}

// 显示备份对话框
function showBackupDialog(device: Device) {
  backupForm.deviceId = device.id
  backupForm.deviceName = device.name
  backupForm.description = ''
  backupDialogVisible.value = true
}

// 创建备份
async function createBackup() {
  backingUp.value = true
  try {
    await backupApi.create({
      device_id: backupForm.deviceId,
      type: backupForm.type,
      description: backupForm.description,
    })
    ElMessage.success('备份任务已创建')
    backupDialogVisible.value = false
  } catch (error) {
    ElMessage.error('创建备份失败')
  } finally {
    backingUp.value = false
  }
}

// 状态样式
function getStatusType(status: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  const map: Record<string, '' | 'success' | 'warning' | 'info' | 'danger' | 'primary'> = {
    running: 'success',
    stopped: 'info',
    creating: 'warning',
    error: 'danger',
  }
  return map[status] || 'info'
}

function getStatusText(status: string) {
  const map: Record<string, string> = {
    running: '运行中',
    stopped: '已停止',
    creating: '创建中',
    error: '错误',
  }
  return map[status] || status
}

// 日期格式化
function formatDate(date: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

// 平台相关函数
function getPlatformText(platform?: string): string {
  if (platform === 'ios') return 'iOS'
  if (platform === 'android') return 'Android'
  return 'Android'
}

function getPlatformTagType(platform?: string): '' | 'success' | 'warning' | 'info' | 'danger' | 'primary' {
  if (platform === 'ios') return 'primary'
  return 'success'
}

onMounted(() => {
  fetchDevices()
  fetchProxies()
})
</script>

<style scoped>
.device-list {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.search-form {
  margin-bottom: 20px;
}

.form-tip {
  margin-left: 10px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
}

.batch-actions {
  margin-bottom: 15px;
  padding: 10px;
  background: var(--el-fill-color-light);
  border-radius: 4px;
}

.selected-count {
  margin-left: 15px;
  color: var(--el-text-color-secondary);
}

.device-name {
  display: flex;
  align-items: center;
}

.ml-2 {
  margin-left: 8px;
}

.pagination {
  margin-top: 20px;
  justify-content: flex-end;
}

.proxy-tip {
  font-size: 12px;
  color: var(--el-text-color-secondary);
  margin-top: 4px;
}
</style>
