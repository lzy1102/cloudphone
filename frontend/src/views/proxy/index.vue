<template>
  <div class="proxy-management">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>代理管理</span>
          <div class="header-actions">
            <el-button type="primary" @click="showImportDialog">
              <el-icon><Upload /></el-icon>
              批量导入
            </el-button>
            <el-button type="success" @click="showCreateDialog">
              <el-icon><Plus /></el-icon>
              添加代理
            </el-button>
          </div>
        </div>
      </template>

      <!-- 工具栏 -->
      <div class="toolbar">
        <el-button @click="testSelected" :disabled="selectedProxies.length === 0" :loading="testing">
          <el-icon><Connection /></el-icon>
          测试选中 ({{ selectedProxies.length }})
        </el-button>
        <el-button @click="testAll" :loading="testingAll">
          <el-icon><Monitor /></el-icon>
          测试全部
        </el-button>
        <el-button type="danger" @click="deleteSelected" :disabled="selectedProxies.length === 0">
          <el-icon><Delete /></el-icon>
          删除选中
        </el-button>
        <div class="stats-group">
          <el-tag type="info">共 {{ proxies.length }} 个</el-tag>
          <el-tag type="success">正常: {{ activeCount }}</el-tag>
          <el-tag type="warning">使用中: {{ usedCount }}</el-tag>
          <el-tag>平均延迟: {{ avgLatency }}ms</el-tag>
        </div>
      </div>

      <!-- 筛选 -->
      <div class="filter-bar">
        <el-radio-group v-model="filterStatus" size="small" @change="filterProxies">
          <el-radio-button label="">全部</el-radio-button>
          <el-radio-button label="unused">未使用</el-radio-button>
          <el-radio-button label="used">使用中</el-radio-button>
          <el-radio-button label="active">正常</el-radio-button>
          <el-radio-button label="inactive">异常</el-radio-button>
        </el-radio-group>
        <el-input
          v-model="searchText"
          placeholder="搜索名称/地址/地区"
          clearable
          style="width: 200px; margin-left: 10px;"
          @input="filterProxies"
        >
          <template #prefix>
            <el-icon><Search /></el-icon>
          </template>
        </el-input>
      </div>

      <!-- 代理列表 -->
      <el-table
        :data="filteredProxies"
        v-loading="loading"
        @selection-change="handleSelectionChange"
        stripe
        style="width: 100%"
      >
        <el-table-column type="selection" width="50" />
        <el-table-column prop="name" label="名称" min-width="140">
          <template #default="{ row }">
            <div class="proxy-name">
              <span>{{ row.name }}</span>
              <el-tag v-if="row.region" size="small" type="info" class="ml-1">{{ row.region }}</el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="type" label="类型" width="80">
          <template #default="{ row }">
            <el-tag :type="getTypeTag(row.type)" size="small">{{ row.type?.toUpperCase() }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="host" label="地址" min-width="160">
          <template #default="{ row }">
            <span class="proxy-host">{{ row.host }}:{{ row.port }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="status" label="状态" width="80">
          <template #default="{ row }">
            <el-tag :type="getStatusType(row.status)" size="small">
              {{ getStatusText(row.status) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="latency" label="延迟" width="80">
          <template #default="{ row }">
            <span :class="getLatencyClass(row.latency)">
              {{ row.latency ? `${row.latency}ms` : '-' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="is_used" label="使用状态" width="120">
          <template #default="{ row }">
            <template v-if="row.is_used">
              <el-tag type="warning" size="small">
                <el-icon><Link /></el-icon> 使用中
              </el-tag>
            </template>
            <template v-else>
              <el-tag type="info" size="small">未使用</el-tag>
            </template>
          </template>
        </el-table-column>
        <el-table-column prop="device_name" label="使用设备" min-width="120">
          <template #default="{ row }">
            <template v-if="row.is_used && row.device_name">
              <el-link type="primary" @click="goToDevice(row.device_id)">
                {{ row.device_name }}
              </el-link>
            </template>
            <template v-else>
              <span class="text-muted">-</span>
            </template>
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="添加时间" width="140">
          <template #default="{ row }">
            {{ formatDate(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="180" fixed="right">
          <template #default="{ row }">
            <el-button-group>
              <el-button size="small" @click="testProxy(row)" :loading="row.testing" title="测试">
                <el-icon><Connection /></el-icon>
              </el-button>
              <el-button size="small" type="primary" @click="showEditDialog(row)" title="编辑">
                <el-icon><Edit /></el-icon>
              </el-button>
              <el-button size="small" type="danger" @click="deleteProxy(row)" :disabled="row.is_used" title="删除">
                <el-icon><Delete /></el-icon>
              </el-button>
            </el-button-group>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <!-- 创建/编辑代理对话框 -->
    <el-dialog
      v-model="dialogVisible"
      :title="isEdit ? '编辑代理' : '添加代理'"
      width="550px"
      @close="resetForm"
    >
      <el-tabs v-model="activeTab">
        <!-- 手动输入 -->
        <el-tab-pane label="手动输入" name="manual">
          <el-form :model="form" :rules="rules" ref="formRef" label-width="100px">
            <el-form-item label="名称" prop="name">
              <el-input v-model="form.name" placeholder="例如: 美国-纽约-01" />
            </el-form-item>
            <el-form-item label="类型" prop="type">
              <el-select v-model="form.type" style="width: 100%">
                <el-option label="SOCKS5" value="socks5" />
                <el-option label="SOCKS5H" value="socks5h" />
                <el-option label="HTTP" value="http" />
                <el-option label="HTTPS" value="https" />
              </el-select>
            </el-form-item>
            <el-form-item label="主机地址" prop="host">
              <el-input v-model="form.host" placeholder="代理服务器 IP 或域名" />
            </el-form-item>
            <el-form-item label="端口" prop="port">
              <el-input-number v-model="form.port" :min="1" :max="65535" style="width: 100%" />
            </el-form-item>
            <el-form-item label="用户名">
              <el-input v-model="form.username" placeholder="认证用户名（可选）" />
            </el-form-item>
            <el-form-item label="密码">
              <el-input v-model="form.password" type="password" placeholder="认证密码（可选）" show-password />
            </el-form-item>
            <el-form-item label="DNS 服务器">
              <el-input v-model="form.dns" placeholder="例如: 8.8.8.8（可选）" />
            </el-form-item>
            <el-form-item label="地区标签">
              <el-select v-model="form.region" placeholder="选择或输入地区" allow-create filterable style="width: 100%">
                <el-option label="美国 (US)" value="US" />
                <el-option label="日本 (JP)" value="JP" />
                <el-option label="英国 (UK)" value="UK" />
                <el-option label="德国 (DE)" value="DE" />
                <el-option label="新加坡 (SG)" value="SG" />
                <el-option label="香港 (HK)" value="HK" />
                <el-option label="韩国 (KR)" value="KR" />
              </el-select>
            </el-form-item>
          </el-form>
        </el-tab-pane>

        <!-- 批量粘贴 -->
        <el-tab-pane label="批量粘贴" name="batch">
          <div class="batch-import">
            <el-alert type="info" :closable="false" class="import-tips">
              <template #title>支持格式（每行一个）</template>
              <div class="format-examples">
                <code>socks5:// or socks5h://user:pass@host:port</code>
                <code>http://host:port</code>
                <code>host:port</code> (默认类型)
                <code>host:port:user:pass</code>
              </div>
            </el-alert>
            <el-input
              v-model="batchText"
              type="textarea"
              :rows="8"
              placeholder="粘贴代理列表，每行一个..."
              class="batch-textarea"
            />
            <div class="batch-options">
              <el-form-item label="默认类型">
                <el-select v-model="batchType" style="width: 120px">
                  <el-option label="SOCKS5" value="socks5" />
                  <el-option label="SOCKS5H" value="socks5h" />
                  <el-option label="HTTP" value="http" />
                </el-select>
              </el-form-item>
              <el-form-item label="地区">
                <el-select v-model="batchRegion" placeholder="选择地区" allow-create filterable style="width: 120px">
                  <el-option label="US" value="US" />
                  <el-option label="JP" value="JP" />
                  <el-option label="UK" value="UK" />
                  <el-option label="DE" value="DE" />
                  <el-option label="SG" value="SG" />
                  <el-option label="HK" value="HK" />
                </el-select>
              </el-form-item>
              <el-tag type="info">已解析: {{ batchParsedCount }} 个</el-tag>
            </div>
          </div>
        </el-tab-pane>
      </el-tabs>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" @click="submitForm" :loading="submitting">
          {{ activeTab === 'batch' ? '批量添加' : (isEdit ? '保存' : '添加') }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 批量导入对话框 (保留独立入口) -->
    <el-dialog v-model="importDialogVisible" title="批量导入代理" width="650px">
      <el-alert type="info" :closable="false" class="import-tips">
        <template #title>支持格式（每行一个代理）</template>
        <div class="format-examples">
          <code>socks5://user:pass@host:port</code>
          <code>http://host:port</code>
          <code>host:port</code> (默认类型)
          <code>host:port:user:pass</code>
        </div>
      </el-alert>
      <el-input
        v-model="importText"
        type="textarea"
        :rows="12"
        placeholder="粘贴代理列表，每行一个..."
        class="import-textarea"
      />
      <div class="import-options">
        <el-form-item label="默认类型">
          <el-select v-model="importType" style="width: 120px">
            <el-option label="SOCKS5" value="socks5" />
            <el-option label="SOCKS5H" value="socks5h" />
            <el-option label="HTTP" value="http" />
          </el-select>
        </el-form-item>
        <el-form-item label="地区">
          <el-select v-model="importRegion" placeholder="选择地区" allow-create filterable style="width: 120px">
            <el-option label="US" value="US" />
            <el-option label="JP" value="JP" />
            <el-option label="UK" value="UK" />
            <el-option label="DE" value="DE" />
            <el-option label="SG" value="SG" />
            <el-option label="HK" value="HK" />
          </el-select>
        </el-form-item>
        <el-tag type="success" size="large">已解析: {{ parsedCount }} 个代理</el-tag>
      </div>
      <template #footer>
        <el-button @click="importDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="importProxies" :loading="importing" :disabled="parsedCount === 0">
          导入 ({{ parsedCount }} 个)
        </el-button>
      </template>
    </el-dialog>

    <!-- 测试结果对话框 -->
    <el-dialog v-model="testResultVisible" title="测试结果" width="650px">
      <el-table :data="testResults" max-height="400">
        <el-table-column prop="proxy_id" label="代理" width="180">
          <template #default="{ row }">
            {{ getProxyName(row.proxy_id) }}
          </template>
        </el-table-column>
        <el-table-column prop="success" label="状态" width="80">
          <template #default="{ row }">
            <el-tag :type="row.success ? 'success' : 'danger'" size="small">
              {{ row.success ? '成功' : '失败' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="latency" label="延迟" width="80">
          <template #default="{ row }">
            {{ row.latency ? `${row.latency}ms` : '-' }}
          </template>
        </el-table-column>
        <el-table-column prop="ip" label="出口IP" min-width="140">
          <template #default="{ row }">
            <div v-if="row.ip">
              {{ row.ip }}
              <el-tag v-if="row.country" size="small" type="info" class="ml-1">{{ row.country }}</el-tag>
            </div>
            <span v-else>-</span>
          </template>
        </el-table-column>
        <el-table-column prop="error" label="错误信息" min-width="140">
          <template #default="{ row }">
            <span v-if="row.error" class="error-text">{{ row.error }}</span>
            <span v-else>-</span>
          </template>
        </el-table-column>
      </el-table>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox, FormInstance, FormRules } from 'element-plus'
import {
  Plus, Upload, Connection, Monitor, Delete, Edit, Link, Search
} from '@element-plus/icons-vue'
import { proxyApi, type Proxy, type CreateProxyRequest, type TestProxyResult } from '@/api/proxy'

const router = useRouter()

// 代理列表
const proxies = ref<Proxy[]>([])
const filteredProxies = ref<Proxy[]>([])
const loading = ref(false)
const selectedProxies = ref<Proxy[]>([])

// 筛选
const filterStatus = ref('')
const searchText = ref('')

// 创建/编辑对话框
const dialogVisible = ref(false)
const isEdit = ref(false)
const editId = ref('')
const activeTab = ref('manual')
const formRef = ref<FormInstance>()
const form = reactive<CreateProxyRequest>({
  name: '',
  type: 'socks5',
  host: '',
  port: 1080,
  username: '',
  password: '',
  dns: '',
  region: '',
})
const rules: FormRules = {
  name: [{ required: true, message: '请输入名称', trigger: 'blur' }],
  type: [{ required: true, message: '请选择类型', trigger: 'change' }],
  host: [{ required: true, message: '请输入主机地址', trigger: 'blur' }],
  port: [{ required: true, message: '请输入端口', trigger: 'blur' }],
}
const submitting = ref(false)

// 批量粘贴 (在添加对话框中)
const batchText = ref('')
const batchType = ref<'socks5' | 'socks5h' | 'http'>('socks5')
const batchRegion = ref('')
const batchParsedCount = computed(() => parseProxies(batchText.value, batchType.value, batchRegion.value).length)

// 批量导入 (独立对话框)
const importDialogVisible = ref(false)
const importText = ref('')
const importType = ref<'socks5' | 'socks5h' | 'http'>('socks5')
const importRegion = ref('')
const importing = ref(false)
const parsedCount = computed(() => parseProxies(importText.value, importType.value, importRegion.value).length)

// 测试
const testing = ref(false)
const testingAll = ref(false)
const testResultVisible = ref(false)
const testResults = ref<TestProxyResult[]>([])

// 统计
const activeCount = computed(() => proxies.value.filter(p => p.status === 'active').length)
const usedCount = computed(() => proxies.value.filter(p => p.is_used).length)
const avgLatency = computed(() => {
  const valid = proxies.value.filter(p => p.latency && p.latency > 0)
  if (valid.length === 0) return 0
  return Math.round(valid.reduce((sum, p) => sum + (p.latency || 0), 0) / valid.length)
})

// 获取代理列表
async function fetchProxies() {
  loading.value = true
  try {
    const res = await proxyApi.list()
    proxies.value = res.data || []
    filterProxies()
  } catch (error) {
    ElMessage.error('获取代理列表失败')
  } finally {
    loading.value = false
  }
}

// 筛选代理
function filterProxies() {
  let result = [...proxies.value]

  // 状态筛选
  if (filterStatus.value) {
    switch (filterStatus.value) {
      case 'used':
        result = result.filter(p => p.is_used)
        break
      case 'unused':
        result = result.filter(p => !p.is_used)
        break
      case 'active':
        result = result.filter(p => p.status === 'active')
        break
      case 'inactive':
        result = result.filter(p => p.status === 'inactive')
        break
    }
  }

  // 搜索
  if (searchText.value) {
    const keyword = searchText.value.toLowerCase()
    result = result.filter(p =>
      p.name?.toLowerCase().includes(keyword) ||
      p.host?.toLowerCase().includes(keyword) ||
      p.region?.toLowerCase().includes(keyword)
    )
  }

  filteredProxies.value = result
}

// 选择变化
function handleSelectionChange(selection: Proxy[]) {
  selectedProxies.value = selection
}

// 显示创建对话框
function showCreateDialog() {
  isEdit.value = false
  editId.value = ''
  activeTab.value = 'manual'
  resetForm()
  batchText.value = ''
  dialogVisible.value = true
}

// 显示编辑对话框
function showEditDialog(proxy: Proxy) {
  isEdit.value = true
  editId.value = proxy.id
  activeTab.value = 'manual'
  Object.assign(form, {
    name: proxy.name,
    type: proxy.type,
    host: proxy.host,
    port: proxy.port,
    username: proxy.username || '',
    password: proxy.password || '',
    dns: proxy.dns || '',
    region: proxy.region || '',
  })
  dialogVisible.value = true
}

// 重置表单
function resetForm() {
  Object.assign(form, {
    name: '',
    type: 'socks5',
    host: '',
    port: 1080,
    username: '',
    password: '',
    dns: '',
    region: '',
  })
  formRef.value?.resetFields()
}

// 提交表单
async function submitForm() {
  if (activeTab.value === 'batch') {
    // 批量添加
    const proxiesToImport = parseProxies(batchText.value, batchType.value, batchRegion.value)
    if (proxiesToImport.length === 0) {
      ElMessage.warning('没有可导入的代理')
      return
    }
    submitting.value = true
    try {
      await proxyApi.import({ proxies: proxiesToImport })
      ElMessage.success(`成功添加 ${proxiesToImport.length} 个代理`)
      dialogVisible.value = false
      fetchProxies()
    } catch (error) {
      ElMessage.error('添加失败')
    } finally {
      submitting.value = false
    }
    return
  }

  // 手动添加/编辑
  const valid = await formRef.value?.validate()
  if (!valid) return

  submitting.value = true
  try {
    if (isEdit.value) {
      await proxyApi.update(editId.value, form)
      ElMessage.success('代理更新成功')
    } else {
      await proxyApi.create(form)
      ElMessage.success('代理添加成功')
    }
    dialogVisible.value = false
    fetchProxies()
  } catch (error: any) {
    ElMessage.error(error.response?.data?.message || '操作失败')
  } finally {
    submitting.value = false
  }
}

// 删除代理
async function deleteProxy(proxy: Proxy) {
  if (proxy.is_used) {
    ElMessage.warning('该代理正在被使用，无法删除')
    return
  }
  try {
    await ElMessageBox.confirm(`确定要删除代理 "${proxy.name}" 吗？`, '删除代理', { type: 'warning' })
    await proxyApi.delete(proxy.id)
    ElMessage.success('代理已删除')
    fetchProxies()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

// 批量删除
async function deleteSelected() {
  const usedProxies = selectedProxies.value.filter(p => p.is_used)
  if (usedProxies.length > 0) {
    ElMessage.warning(`选中的代理中有 ${usedProxies.length} 个正在使用，无法删除`)
    return
  }
  try {
    await ElMessageBox.confirm(
      `确定要删除选中的 ${selectedProxies.value.length} 个代理吗？`,
      '批量删除',
      { type: 'warning' }
    )
    await Promise.all(selectedProxies.value.map(p => proxyApi.delete(p.id)))
    ElMessage.success('批量删除成功')
    fetchProxies()
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('批量删除失败')
    }
  }
}

// 测试单个代理
async function testProxy(proxy: Proxy & { testing?: boolean }) {
  proxy.testing = true
  try {
    const res = await proxyApi.test(proxy.id)
    const result = res.data
    proxy.status = result.success ? 'active' : 'inactive'
    proxy.latency = result.latency
    ElMessage.success(result.success ? `测试成功，延迟: ${result.latency}ms` : '测试失败')
  } catch (error) {
    ElMessage.error('测试失败')
  } finally {
    proxy.testing = false
  }
}

// 测试选中
async function testSelected() {
  testing.value = true
  try {
    const ids = selectedProxies.value.map(p => p.id)
    const res = await proxyApi.batchTest(ids)
    testResults.value = res.data || []
    testResultVisible.value = true
    fetchProxies()
  } catch (error) {
    ElMessage.error('批量测试失败')
  } finally {
    testing.value = false
  }
}

// 测试全部
async function testAll() {
  testingAll.value = true
  try {
    const ids = proxies.value.map(p => p.id)
    const res = await proxyApi.batchTest(ids)
    testResults.value = res.data || []
    testResultVisible.value = true
    fetchProxies()
  } catch (error) {
    ElMessage.error('批量测试失败')
  } finally {
    testingAll.value = false
  }
}

// 显示导入对话框
function showImportDialog() {
  importText.value = ''
  importDialogVisible.value = true
}

// 解析代理文本
function parseProxies(text: string, defaultType: string = 'socks5', defaultRegion: string = ''): CreateProxyRequest[] {
  const lines = text.split('\n').map(l => l.trim()).filter(l => l)
  const result: CreateProxyRequest[] = []

  for (const line of lines) {
    try {
      let proxy: CreateProxyRequest = {
        name: '',
        type: defaultType as 'http' | 'https' | 'socks5' | 'socks5h',
        host: '',
        port: 0,
        region: defaultRegion,
      }

      // URL 格式: protocol://user:pass@host:port
      if (line.includes('://')) {
        const url = new URL(line)
        proxy.type = url.protocol.replace(':', '') as 'http' | 'https' | 'socks5' | 'socks5h'
        proxy.host = url.hostname
        proxy.port = parseInt(url.port) || 1080
        if (url.username) proxy.username = url.username
        if (url.password) proxy.password = url.password
      }
      // host:port:user:pass 格式
      else if (line.split(':').length >= 4) {
        const parts = line.split(':')
        proxy.host = parts[0]
        proxy.port = parseInt(parts[1]) || 1080
        if (parts.length >= 4) {
          proxy.username = parts[2]
          proxy.password = parts[3]
        }
      }
      // host:port 格式
      else if (line.includes(':')) {
        const [host, port] = line.split(':')
        proxy.host = host
        proxy.port = parseInt(port) || 1080
      }

      if (proxy.host && proxy.port) {
        proxy.name = `${proxy.region || 'Proxy'}-${proxy.host}`
        result.push(proxy)
      }
    } catch (e) {
      // 跳过解析失败的行
    }
  }

  return result
}

// 导入代理
async function importProxies() {
  const proxiesToImport = parseProxies(importText.value, importType.value, importRegion.value)
  if (proxiesToImport.length === 0) {
    ElMessage.warning('没有可导入的代理')
    return
  }

  importing.value = true
  try {
    await proxyApi.import({ proxies: proxiesToImport })
    ElMessage.success(`成功导入 ${proxiesToImport.length} 个代理`)
    importDialogVisible.value = false
    fetchProxies()
  } catch (error) {
    ElMessage.error('导入失败')
  } finally {
    importing.value = false
  }
}

// 跳转到设备详情
function goToDevice(deviceId: string) {
  if (deviceId) {
    router.push(`/devices/${deviceId}`)
  }
}

// 获取代理名称
function getProxyName(id: string) {
  return proxies.value.find(p => p.id === id)?.name || id
}

// 样式函数
function getTypeTag(type: string) {
  const map: Record<string, string> = {
    socks5: 'primary',
    socks5h: 'primary',
    http: 'success',
    https: 'warning',
  }
  return map[type] || 'info'
}

function getStatusType(status: string) {
  const map: Record<string, string> = {
    active: 'success',
    inactive: 'danger',
    testing: 'warning',
  }
  return map[status] || 'info'
}

function getStatusText(status: string) {
  const map: Record<string, string> = {
    active: '正常',
    inactive: '异常',
    testing: '测试中',
  }
  return map[status] || status
}

function getLatencyClass(latency?: number) {
  if (!latency) return ''
  if (latency < 100) return 'latency-good'
  if (latency < 300) return 'latency-normal'
  return 'latency-slow'
}

function formatDate(date: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

onMounted(() => {
  fetchProxies()
})
</script>

<style scoped>
.proxy-management {
  padding: 20px;
}

.card-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.header-actions {
  display: flex;
  gap: 10px;
}

.toolbar {
  margin-bottom: 15px;
  display: flex;
  align-items: center;
  gap: 10px;
}

.stats-group {
  margin-left: auto;
  display: flex;
  gap: 8px;
}

.filter-bar {
  margin-bottom: 15px;
  display: flex;
  align-items: center;
}

.proxy-name {
  display: flex;
  align-items: center;
}

.ml-1 {
  margin-left: 4px;
}

.proxy-host {
  font-family: monospace;
  color: var(--el-text-color-secondary);
  font-size: 13px;
}

.text-muted {
  color: var(--el-text-color-placeholder);
}

.latency-good {
  color: var(--el-color-success);
  font-weight: bold;
}

.latency-normal {
  color: var(--el-color-warning);
}

.latency-slow {
  color: var(--el-color-danger);
}

.batch-import {
  padding: 10px 0;
}

.import-tips {
  margin-bottom: 15px;
}

.format-examples {
  margin-top: 8px;
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.format-examples code {
  background: var(--el-fill-color-light);
  padding: 2px 6px;
  border-radius: 4px;
  font-size: 12px;
}

.batch-textarea,
.import-textarea {
  margin-bottom: 15px;
}

.batch-options,
.import-options {
  display: flex;
  align-items: center;
  gap: 15px;
  flex-wrap: wrap;
}

.batch-options .el-form-item,
.import-options .el-form-item {
  margin-bottom: 0;
}

.error-text {
  color: var(--el-color-danger);
  font-size: 12px;
}
</style>
