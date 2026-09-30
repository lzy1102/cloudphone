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
          <el-button @click="showTemplateDialog">
            <el-icon><Collection /></el-icon>
            使用模板
          </el-button>
        </div>
      </template>

      <!-- 搜索栏 -->
      <el-form :inline="true" :model="searchForm" class="search-form">
        <el-form-item label="设备名称/ID">
          <el-autocomplete
            v-model="searchForm.name"
            :fetch-suggestions="querySearch"
            placeholder="请输入设备名称或ID"
            clearable
            @select="handleSearchSelect"
            @input="handleSearchInput"
            class="search-input"
          >
            <template #prefix>
              <el-icon class="el-input__icon"><Search /></el-icon>
            </template>
          </el-autocomplete>
        </el-form-item>
        <el-form-item label="平台">
          <el-select v-model="searchForm.platform" placeholder="请选择平台" clearable @change="handleSearchChange">
            <el-option label="Android" value="android" />
            <el-option label="iOS" value="ios" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="searchForm.status" placeholder="请选择状态" clearable @change="handleSearchChange">
            <el-option label="运行中" value="running" />
            <el-option label="已停止" value="stopped" />
            <el-option label="创建中" value="creating" />
            <el-option label="错误" value="error" />
          </el-select>
        </el-form-item>
        <el-form-item label="标签">
          <el-input v-model="searchForm.tags" placeholder="标签" clearable @input="handleSearchInput" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="fetchDevices">
            <el-icon><Search /></el-icon>
            搜索
          </el-button>
          <el-button @click="resetSearch">重置</el-button>
        </el-form-item>
      </el-form>

      <!-- 搜索历史 -->
      <div class="search-history" v-if="searchHistory.length > 0">
        <span class="history-label">搜索历史：</span>
        <el-tag
          v-for="(item, index) in searchHistory"
          :key="index"
          size="small"
          @click="useSearchHistory(item)"
          closable
          @close="removeSearchHistory(index)"
        >
          {{ item }}
        </el-tag>
        <el-button
          size="small"
          text
          @click="clearSearchHistory"
          v-if="searchHistory.length > 0"
        >
          清空历史
        </el-button>
      </div>

      <!-- 批量操作 -->
      <div class="batch-actions" v-if="selectedDevices.length > 0">
        <el-button type="success" @click="batchStart">批量启动</el-button>
        <el-button type="warning" @click="batchStop">批量停止</el-button>
        <el-button type="danger" @click="batchDelete">批量删除</el-button>
        <span class="selected-count">已选择 {{ selectedDevices.length }} 个设备</span>
      </div>

      <!-- 设备列表 - 桌面端表格 -->
      <el-table
        :data="devices"
        v-loading="loading"
        @selection-change="handleSelectionChange"
        stripe
        class="device-table-desktop"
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
        <el-table-column prop="status" label="状态" width="120">
          <template #default="{ row }">
            <el-tag :type="getStatusType(row.status)" :class="{ 'status-pulse': isTransitionState(row.status) }">
              {{ getStatusText(row.status) }}
            </el-tag>
            <div v-if="isTransitionState(row.status)" class="status-progress">
              <span class="elapsed-time">{{ getElapsedTime(row.created_at) }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="config.memory" label="配置" width="120">
          <template #default="{ row }">
            {{ formatMemory(row.config?.memory) }} / {{ formatStorage(row.config?.storage) }}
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
              <el-button size="small" type="primary" @click="showEditNameDialog(row)">
                <el-icon><Edit /></el-icon>
              </el-button>
              <el-button size="small" type="info" @click="showBackupDialog(row)" v-if="isAdmin">
                <el-icon><Folder /></el-icon>
              </el-button>
              <el-button size="small" type="danger" @click="deleteDevice(row)">
                <el-icon><Delete /></el-icon>
              </el-button>
            </el-button-group>
          </template>
        </el-table-column>
      </el-table>

      <!-- 设备列表 - 移动端卡片 -->
      <div class="device-cards" v-loading="loading">
        <div v-for="device in devices" :key="device.id" class="device-card" @click="goToDetail(device)">
          <div class="card-header-row">
            <div class="card-title">
              <span class="card-name">{{ device.name }}</span>
              <el-tag size="small" :type="getPlatformTagType(device.platform)">
                {{ getPlatformText(device.platform) }}
              </el-tag>
            </div>
            <el-tag :type="getStatusType(device.status)" :class="{ 'status-pulse': isTransitionState(device.status) }">
              {{ getStatusText(device.status) }}
            </el-tag>
          </div>
          <div class="card-body">
            <div class="card-info">
              <span class="info-label">ID:</span> {{ device.device_id }}
            </div>
            <div class="card-info">
              <span class="info-label">配置:</span> {{ formatMemory(device.config?.memory) }} / {{ formatStorage(device.config?.storage) }}
            </div>
            <div class="card-info" v-if="device.agent_id">
              <span class="info-label">节点:</span> {{ device.agent_id }}
            </div>
          </div>
          <div class="card-actions" @click.stop>
            <el-button size="small" :type="device.status === 'running' ? 'warning' : 'success'" @click="toggleDevice(device)">
              <el-icon><VideoPlay v-if="device.status !== 'running'" /><VideoPause v-else /></el-icon>
              {{ device.status === 'running' ? '停止' : '启动' }}
            </el-button>
            <el-button size="small" type="primary" @click="goToDetail(device)">
              <el-icon><View /></el-icon> 控制
            </el-button>
          </div>
        </div>
        <el-empty v-if="!loading && devices.length === 0" description="暂无设备" />
      </div>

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
    <el-dialog v-model="createDialogVisible" title="创建设备" :width="isMobile ? '95%' : '560px'">
      <el-form :model="createForm" :rules="createRules" ref="createFormRef" label-width="100px">
        <el-form-item label="设备名称" prop="name">
          <el-input v-model="createForm.name" placeholder="请输入设备名称" />
        </el-form-item>
        <el-form-item label="平台" prop="platform">
          <el-select v-model="createForm.platform" style="width: 100%" @change="handlePlatformChange">
            <el-option label="Android" value="android" />
            <el-option label="iOS" value="ios" />
          </el-select>
        </el-form-item>

        <!-- 配置预设 -->
        <el-form-item label="配置方案">
          <el-radio-group v-model="configPreset" @change="handlePresetChange" class="preset-group">
            <el-radio-button value="light">
              <div class="preset-card">
                <div class="preset-name">轻量版</div>
                <div class="preset-spec">2核 / 2GB / 16GB</div>
              </div>
            </el-radio-button>
            <el-radio-button value="standard">
              <div class="preset-card">
                <div class="preset-name">标准版</div>
                <div class="preset-spec">2核 / 4GB / 32GB</div>
              </div>
            </el-radio-button>
            <el-radio-button value="performance">
              <div class="preset-card">
                <div class="preset-name">性能版</div>
                <div class="preset-spec">4核 / 6GB / 64GB</div>
              </div>
            </el-radio-button>
            <el-radio-button value="custom">自定义</el-radio-button>
          </el-radio-group>
        </el-form-item>

        <!-- 自定义配置（仅自定义模式显示） -->
        <template v-if="configPreset === 'custom'">
          <el-form-item label="CPU核心" prop="cpu">
            <el-select v-model="createForm.cpu" style="width: 100%">
              <el-option label="2 核" :value="2" />
              <el-option label="4 核" :value="4" />
            </el-select>
          </el-form-item>
          <el-form-item label="内存" prop="ram">
            <el-select v-model="createForm.ram" style="width: 100%">
              <el-option label="2 GB" :value="2" />
              <el-option label="3 GB" :value="3" />
              <el-option label="4 GB" :value="4" />
              <el-option label="6 GB" :value="6" />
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
        </template>

        <el-form-item label="指定节点">
          <el-select v-model="createForm.agent_id" placeholder="自动分配" style="width: 100%" clearable filterable>
            <el-option
              v-for="agent in agents"
              :key="agent.agent_id"
              :label="agent.name || agent.agent_id"
              :value="agent.agent_id"
            >
              <div style="display: flex; justify-content: space-between; align-items: center; width: 100%;">
                <span>{{ agent.name || agent.agent_id }}</span>
                <span style="color: var(--el-text-color-secondary); font-size: 12px; white-space: nowrap;">
                  {{ agent.device_count }}/{{ agent.max_devices || 50 }}
                  <el-tag v-if="agent.resources" size="small" :type="getAgentResourceType(agent.resources)" style="margin-left: 4px;">
                    CPU {{ agent.resources.cpu_percent?.toFixed(0) || 0 }}% · MEM {{ agent.resources.memory_percent?.toFixed(0) || 0 }}%
                  </el-tag>
                  <el-tag v-else size="small" type="success" style="margin-left: 4px;">在线</el-tag>
                </span>
              </div>
            </el-option>
            <template #empty>
              <span style="color: var(--el-text-color-secondary); font-size: 12px;">暂无在线节点</span>
            </template>
          </el-select>
          <div class="form-tip">不选择则自动分配到最优节点</div>
        </el-form-item>

        <!-- Android 特定配置 -->
        <el-form-item v-if="createForm.platform === 'android'" label="Android版本" prop="android_version">
          <el-select v-model="createForm.android_version" style="width: 100%">
            <el-option label="Android 10" value="10" />
            <el-option label="Android 11" value="11" />
            <el-option label="Android 12" value="12" />
            <el-option label="Android 13" value="13" />
          </el-select>
        </el-form-item>
        <!-- iOS 特定配置 -->
        <template v-if="createForm.platform === 'ios'">
          <el-form-item label="iOS版本" prop="ios_version">
            <el-select v-model="createForm.ios_version" style="width: 100%">
              <el-option label="iOS 26" value="26" />
            </el-select>
          </el-form-item>
          <el-form-item label="分辨率" prop="resolution">
            <el-select v-model="createForm.resolution" style="width: 100%">
              <el-option label="iPhone 12/13 (1170x2532)" value="1170x2532" />
              <el-option label="iPhone 14 Pro (1290x2796)" value="1290x2796" />
              <el-option label="iPad Pro (2048x2732)" value="2048x2732" />
            </el-select>
          </el-form-item>
        </template>

        <!-- 高级选项折叠面板 -->
        <el-collapse v-model="advancedOpen" class="advanced-collapse">
          <el-collapse-item title="高级选项" name="advanced">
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
            <el-form-item label="标签">
              <el-select v-model="createForm.tags" multiple placeholder="选择标签" style="width: 100%">
                <el-option label="测试" value="test" />
                <el-option label="生产" value="production" />
                <el-option label="开发" value="development" />
              </el-select>
            </el-form-item>
          </el-collapse-item>
        </el-collapse>

        <el-form-item label="自动启动">
          <el-switch v-model="createForm.auto_start" />
          <span class="form-tip">创建后自动启动设备</span>
        </el-form-item>
      </el-form>
      <template #footer>
        <div style="display: flex; justify-content: space-between; align-items: center; width: 100%;">
          <el-button size="small" @click="saveAsTemplate">
            <el-icon><Collection /></el-icon>
            保存为模板
          </el-button>
          <div>
            <el-button @click="createDialogVisible = false">取消</el-button>
            <el-button type="primary" @click="createDevice" :loading="creating">创建</el-button>
          </div>
        </div>
      </template>
    </el-dialog>

    <!-- 设备模板对话框 -->
    <el-dialog v-model="templateDialogVisible" title="使用模板创建设备" :width="isMobile ? '95%' : '520px'">
      <div v-if="templates.length === 0" style="text-align: center; padding: 40px 0; color: #909399;">
        <el-empty description="暂无保存的模板">
          <el-text size="small">在创建设备时点击"保存为模板"即可保存当前配置</el-text>
        </el-empty>
      </div>
      <div v-else class="template-list">
        <div
          v-for="tpl in templates"
          :key="tpl.id"
          class="template-item"
          :class="{ selected: selectedTemplateId === tpl.id }"
          @click="selectedTemplateId = tpl.id"
        >
          <div class="template-info">
            <div class="template-name">{{ tpl.name }}</div>
            <div class="template-spec">{{ tpl.spec }}</div>
          </div>
          <div class="template-actions">
            <el-button size="small" type="danger" link @click.stop="deleteTemplate(tpl)">
              <el-icon><Delete /></el-icon>
            </el-button>
          </div>
        </div>
      </div>
      <template #footer>
        <el-button @click="templateDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="useTemplate" :disabled="!selectedTemplateId">使用此模板</el-button>
      </template>
    </el-dialog>

    <!-- 保存模板名称对话框 -->
    <el-dialog v-model="saveTemplateDialogVisible" title="保存为模板" width="400px">
      <el-form label-width="80px">
        <el-form-item label="模板名称">
          <el-input v-model="saveTemplateName" placeholder="例如：我的标准配置" @keyup.enter="confirmSaveTemplate" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="saveTemplateDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmSaveTemplate">保存</el-button>
      </template>
    </el-dialog>

    <!-- 编辑设备名称对话框 -->
    <el-dialog v-model="editNameDialogVisible" title="编辑设备名称" width="400px">
      <el-form :model="editNameForm" :rules="editNameRules" ref="editNameFormRef" label-width="80px">
        <el-form-item label="设备名称" prop="name">
          <el-input v-model="editNameForm.name" placeholder="请输入设备名称" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="editNameDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="saveDeviceName" :loading="savingName">保存</el-button>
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
import { ref, reactive, onMounted, onUnmounted, computed } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox, FormInstance, FormRules } from 'element-plus'
import {
  Plus, Search, View, VideoPlay, VideoPause, Folder, Delete, Edit, Collection
} from '@element-plus/icons-vue'
import { deviceApi } from '@/api/device'
import { backupApi } from '@/api/backup'
import { proxyApi, type Proxy } from '@/api/proxy'
import { agentApi, type Agent } from '@/api/agent'
import type { Device } from '@/api/device'
import { useOperationFeedback } from '@/composables/useOperationFeedback'
import { useUserStore } from '@/stores/user'
import { useMobile } from '@/composables/useMobile'

const router = useRouter()
const userStore = useUserStore()
const { isMobile } = useMobile()

// 操作反馈服务
const { executeWithFeedback } = useOperationFeedback()

// 是否为管理员
const isAdmin = computed(() => userStore.isAdmin)

// 搜索表单
const searchForm = reactive({
  name: '',
  platform: '',
  status: '',
  tags: '',
})

// 搜索历史
const searchHistory = ref<string[]>([])

// 搜索防抖定时器
let searchTimer: number | null = null
let creatingPollTimer: number | null = null

// 搜索建议
const searchSuggestions = ref<{ value: string, label: string }[]>([])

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
const configPreset = ref<'light' | 'standard' | 'performance' | 'custom'>('standard')
const advancedOpen = ref<string[]>([])

const CONFIG_PRESETS = {
  light: { cpu: 2, ram: 2, storage: 16 },
  standard: { cpu: 2, ram: 4, storage: 32 },
  performance: { cpu: 4, ram: 6, storage: 64 },
}

function handlePresetChange(preset: string) {
  const p = CONFIG_PRESETS[preset as keyof typeof CONFIG_PRESETS]
  if (p) {
    createForm.cpu = p.cpu
    createForm.ram = p.ram
    createForm.storage = p.storage
  }
}

const createForm = reactive({
  name: '',
  platform: 'android',
  agent_id: '',
  cpu: 2,
  ram: 2,
  storage: 16,
  android_version: '12',
  ios_version: '26',
  resolution: '1170x2532',
  tags: [] as string[],
  proxy_enabled: false,
  proxy_id: '',
  auto_start: true,
})

// 平台变更处理
function handlePlatformChange(platform: string) {
  // 重置一些平台特定的默认值
  if (platform === 'ios') {
    createForm.ios_version = '26'
    createForm.resolution = '1170x2532'
  } else {
    createForm.android_version = '12'
  }
}
const createRules: FormRules = {
  name: [
    { required: true, message: '请输入设备名称', trigger: 'blur' },
    { min: 2, max: 50, message: '设备名称长度应为 2-50 个字符', trigger: 'blur' },
  ],
}
const creating = ref(false)

interface DeviceTemplate {
  id: string
  name: string
  spec: string
  platform: string
  cpu: number
  ram: number
  storage: number
  android_version: string
  ios_version: string
  resolution: string
  auto_start: boolean
  created_at: number
}

const STORAGE_KEY = 'cloudphone_device_templates'

function loadTemplates(): DeviceTemplate[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    return raw ? JSON.parse(raw) : []
  } catch {
    return []
  }
}

function saveTemplates(templates: DeviceTemplate[]) {
  localStorage.setItem(STORAGE_KEY, JSON.stringify(templates))
}

const templates = ref<DeviceTemplate[]>(loadTemplates())
const templateDialogVisible = ref(false)
const selectedTemplateId = ref('')
const saveTemplateName = ref('')
const saveTemplateDialogVisible = ref(false)

function showTemplateDialog() {
  templates.value = loadTemplates()
  selectedTemplateId.value = ''
  templateDialogVisible.value = true
}

function saveAsTemplate() {
  saveTemplateName.value = `${configPreset.value}配置`
  saveTemplateDialogVisible.value = true
}

function confirmSaveTemplate() {
  if (!saveTemplateName.value.trim()) {
    ElMessage.warning('请输入模板名称')
    return
  }
  const presetNames: Record<string, string> = { light: '轻量版', standard: '标准版', performance: '性能版', custom: '自定义' }
  const spec = `${createForm.cpu}核 / ${createForm.ram}GB / ${createForm.storage}GB`
  const tpl: DeviceTemplate = {
    id: `tpl_${Date.now()}`,
    name: saveTemplateName.value.trim(),
    spec,
    platform: createForm.platform,
    cpu: createForm.cpu,
    ram: createForm.ram,
    storage: createForm.storage,
    android_version: createForm.android_version,
    ios_version: createForm.ios_version,
    resolution: createForm.resolution,
    auto_start: createForm.auto_start,
    created_at: Date.now(),
  }
  templates.value = loadTemplates()
  templates.value.unshift(tpl)
  saveTemplates(templates.value)
  saveTemplateDialogVisible.value = false
  ElMessage.success(`模板"${tpl.name}"已保存`)
}

function useTemplate() {
  const tpl = templates.value.find(t => t.id === selectedTemplateId.value)
  if (!tpl) return
  createForm.platform = tpl.platform
  createForm.cpu = tpl.cpu
  createForm.ram = tpl.ram
  createForm.storage = tpl.storage
  createForm.android_version = tpl.android_version
  createForm.ios_version = tpl.ios_version
  createForm.resolution = tpl.resolution
  createForm.auto_start = tpl.auto_start
  configPreset.value = 'custom'
  templateDialogVisible.value = false
  ElMessage.success(`已应用模板"${tpl.name}"`)
}

function deleteTemplate(tpl: DeviceTemplate) {
  ElMessageBox.confirm(`确定删除模板"${tpl.name}"吗？`, '删除确认', { type: 'warning' }).then(() => {
    templates.value = templates.value.filter(t => t.id !== tpl.id)
    saveTemplates(templates.value)
    if (selectedTemplateId.value === tpl.id) selectedTemplateId.value = ''
    ElMessage.success('模板已删除')
  }).catch(() => {})
}

// 代理列表
const proxies = ref<Proxy[]>([])

// Agent 列表
const agents = ref<Agent[]>([])

// 编辑设备名称对话框
const editNameDialogVisible = ref(false)
const editNameFormRef = ref<FormInstance>()
const editNameForm = reactive({
  deviceId: '',
  name: '',
})
const editNameRules: FormRules = {
  name: [
    { required: true, message: '请输入设备名称', trigger: 'blur' },
    { min: 2, max: 50, message: '设备名称长度应为 2-50 个字符', trigger: 'blur' },
  ],
}
const savingName = ref(false)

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

    // 过渡态（creating/starting/stopping）都要轮询：设备 creating → starting
    // 需要 1-3 分钟（容器启动+开机+代理触发），只看 creating 会在 starting 卡死
    const hasTransition = devices.value.some(d => isTransitionState(d.status))
    if (hasTransition && !creatingPollTimer) {
      creatingPollTimer = window.setInterval(() => {
        if (devices.value.some(d => isTransitionState(d.status))) {
          deviceApi.list({
            page: pagination.page,
            page_size: pagination.pageSize,
          }).then(res => {
            devices.value = res.data.items || []
            pagination.total = res.data.total || 0
            if (!devices.value.some(d => isTransitionState(d.status))) {
              clearInterval(creatingPollTimer)
              creatingPollTimer = null
            }
          })
        } else {
          clearInterval(creatingPollTimer)
          creatingPollTimer = null
        }
      }, 5000)
    }
  } catch (error: any) {
    ElMessage.error(error?.message || '获取设备列表失败')
  } finally {
    loading.value = false
  }
}

// 初始化搜索历史
function initSearchHistory() {
  const savedHistory = localStorage.getItem('deviceSearchHistory')
  if (savedHistory) {
    try {
      searchHistory.value = JSON.parse(savedHistory)
    } catch (error) {
      console.error('解析搜索历史失败', error)
    }
  }
}

// 保存搜索历史
function saveSearchHistory() {
  try {
    localStorage.setItem('deviceSearchHistory', JSON.stringify(searchHistory.value))
  } catch (error) {
    console.warn('保存搜索历史失败', error)
  }
}

// 添加搜索历史
function addSearchHistory(keyword: string) {
  if (!keyword.trim()) return
  
  // 移除重复项
  const index = searchHistory.value.indexOf(keyword)
  if (index > -1) {
    searchHistory.value.splice(index, 1)
  }
  
  // 添加到开头
  searchHistory.value.unshift(keyword)
  
  // 限制历史记录数量
  if (searchHistory.value.length > 10) {
    searchHistory.value = searchHistory.value.slice(0, 10)
  }
  
  saveSearchHistory()
}

// 移除搜索历史
function removeSearchHistory(index: number) {
  searchHistory.value.splice(index, 1)
  saveSearchHistory()
}

// 清空搜索历史
function clearSearchHistory() {
  searchHistory.value = []
  saveSearchHistory()
}

// 使用搜索历史
function useSearchHistory(keyword: string) {
  searchForm.name = keyword
  fetchDevices()
}

// 搜索输入处理（带防抖）
function handleSearchInput() {
  if (searchTimer) {
    clearTimeout(searchTimer)
  }
  
  searchTimer = window.setTimeout(() => {
    fetchDevices()
  }, 300) // 300ms防抖
}

// 搜索变化处理
function handleSearchChange() {
  fetchDevices()
}

// 搜索选择处理
function handleSearchSelect(item: { value: string }) {
  addSearchHistory(item.value)
  fetchDevices()
}

// 搜索建议查询
function querySearch(query: string, callback: (data: { value: string, label: string }[]) => void) {
  if (!query) {
    callback([])
    return
  }
  
  // 从设备列表中过滤匹配的设备名称和ID
  const filtered = devices.value.filter(device => {
    const nameMatch = device.name.toLowerCase().includes(query.toLowerCase())
    const idMatch = device.device_id.toLowerCase().includes(query.toLowerCase())
    return nameMatch || idMatch
  })
  
  // 构建搜索建议
  const suggestions = filtered.map(device => ({
    value: device.name,
    label: `${device.name} (ID: ${device.device_id})`
  }))
  
  // 添加搜索历史作为建议
  const historySuggestions = searchHistory.value
    .filter(item => item.toLowerCase().includes(query.toLowerCase()))
    .map(item => ({
      value: item,
      label: `历史: ${item}`
    }))
  
  // 合并去重
  const allSuggestions = [...suggestions, ...historySuggestions]
  const uniqueSuggestions = allSuggestions.filter((item, index, self) => 
    index === self.findIndex(t => t.value === item.value)
  )
  
  callback(uniqueSuggestions.slice(0, 5)) // 最多显示5个建议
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
  createForm.platform = 'android'
  createForm.agent_id = ''
  createForm.cpu = 2
  createForm.ram = 4
  createForm.storage = 32
  createForm.android_version = '12'
  createForm.ios_version = '26'
  createForm.resolution = '1170x2532'
  createForm.tags = []
  createForm.proxy_enabled = false
  createForm.proxy_id = ''
  createForm.auto_start = true
  configPreset.value = 'standard'
  advancedOpen.value = []
  createDialogVisible.value = true
}

// 创建设备
async function createDevice() {
  const valid = await createFormRef.value?.validate()
  if (!valid) return

  creating.value = true
  try {
    // 构建请求 - 根据平台动态配置
    const config: any = {
      cpu: createForm.cpu,
      memory: createForm.ram,
      storage: createForm.storage,
    }

    if (createForm.platform === 'android') {
      config.android_version = createForm.android_version
      // Android 默认分辨率（此前未下发宽高，DB 存 0，redroid 以 0x0 启动导致视频黑屏）
      config.width = 720
      config.height = 1280
      config.dpi = 320
    } else {
      // iOS 配置
      config.os_version = createForm.ios_version
      // 解析分辨率
      const [width, height] = createForm.resolution.split('x').map(Number)
      config.width = width
      config.height = height
    }

    const request: any = {
      name: createForm.name,
      platform: createForm.platform,
      config,
      tags: createForm.tags,
    }

    if (createForm.agent_id) {
      request.agent_id = createForm.agent_id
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

    const result = await executeWithFeedback('create-device', () => deviceApi.create(request), {
      title: '创建设备',
      successMessage: '设备创建请求已提交',
      errorMessage: '创建设备失败'
    })

    if (result) {
      createDialogVisible.value = false
      fetchDevices()
      if (result.status === 'creating') {
        ElMessage.info({ message: '设备正在创建中，请稍候...', duration: 5000 })
      }
    }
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
  } catch (error: any) {
    ElMessage.error(error?.message || '获取代理列表失败')
  }
}

// 获取 Agent 列表
async function fetchAgents() {
  try {
    const res = await agentApi.list('online')
    agents.value = res.data || []
  } catch (error: any) {
    ElMessage.error(error?.message || '获取节点列表失败')
  }
}

// 跳转详情
function goToDetail(device: Device) {
  router.push(`/devices/${device.id}`)
}

// 切换设备状态
async function toggleDevice(device: Device) {
  if (device.status === 'running') {
    const result = await executeWithFeedback(`stop-device-${device.id}`, () => deviceApi.stop(device.id), {
      title: '停止设备',
      successMessage: '设备已停止',
      errorMessage: '设备停止失败'
    })
    if (result) {
      fetchDevices()
    }
  } else {
    const result = await executeWithFeedback(`start-device-${device.id}`, () => deviceApi.start(device.id), {
      title: '启动设备',
      successMessage: '设备已启动',
      errorMessage: '设备启动失败'
    })
    if (result) {
      fetchDevices()
    }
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
    const result = await executeWithFeedback(`delete-device-${device.id}`, () => deviceApi.delete(device.id), {
      title: '删除设备',
      successMessage: '设备已移入回收站',
      errorMessage: '删除失败'
    })
    if (result) {
      fetchDevices()
    }
  } catch (error) {
    if (error !== 'cancel') {
      // 错误已由 executeWithFeedback 处理
    }
  }
}

// 批量启动
async function batchStart() {
  const ids = selectedDevices.value.map(d => d.id)
  const result = await executeWithFeedback('batch-start', () => deviceApi.batchStart(ids), {
    title: '批量启动',
    successMessage: '批量启动成功',
    errorMessage: '批量启动失败'
  })
  if (result) {
    fetchDevices()
  }
}

// 批量停止
async function batchStop() {
  const ids = selectedDevices.value.map(d => d.id)
  const result = await executeWithFeedback('batch-stop', () => deviceApi.batchStop(ids), {
    title: '批量停止',
    successMessage: '批量停止成功',
    errorMessage: '批量停止失败'
  })
  if (result) {
    fetchDevices()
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
    const result = await executeWithFeedback('batch-delete', () => deviceApi.batchDelete(ids), {
      title: '批量删除',
      successMessage: '批量删除成功',
      errorMessage: '批量删除失败'
    })
    if (result) {
      fetchDevices()
    }
  } catch (error) {
    if (error !== 'cancel') {
      // 错误已由 executeWithFeedback 处理
    }
  }
}

// 显示编辑设备名称对话框
function showEditNameDialog(device: Device) {
  editNameForm.deviceId = device.id
  editNameForm.name = device.name
  editNameDialogVisible.value = true
}

// 保存设备名称
async function saveDeviceName() {
  const valid = await editNameFormRef.value?.validate()
  if (!valid) return

  savingName.value = true
  try {
    const result = await executeWithFeedback(
      `update-device-name-${editNameForm.deviceId}`,
      () => deviceApi.update(editNameForm.deviceId, { name: editNameForm.name.trim() }),
      {
        title: '更新设备名称',
        successMessage: '设备名称已更新',
        errorMessage: '更新设备名称失败',
      }
    )
    if (result) {
      editNameDialogVisible.value = false
      fetchDevices()
    }
  } finally {
    savingName.value = false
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
    const result = await executeWithFeedback('create-backup', () => backupApi.create({
      device_id: backupForm.deviceId,
      type: backupForm.type,
      description: backupForm.description,
    }), {
      title: '创建备份',
      successMessage: '备份任务已创建',
      errorMessage: '创建备份失败'
    })
    if (result) {
      backupDialogVisible.value = false
    }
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
    starting: 'warning',
    stopping: 'warning',
    pending: 'info',
    error: 'danger',
    deleted: 'info',
  }
  return map[status] || 'info'
}

function getStatusText(status: string) {
  const map: Record<string, string> = {
    running: '运行中',
    stopped: '已停止',
    creating: '创建中',
    starting: '启动中',
    stopping: '停止中',
    pending: '等待中',
    error: '错误',
    deleted: '已删除',
  }
  return map[status] || status
}

// 日期格式化
function formatDate(date: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

function formatMemory(memory?: number) {
  if (!memory) return '2 GB'
  if (memory < 100) return `${memory} GB`
  return `${(memory / 1024).toFixed(0)} GB`
}

function formatStorage(storage?: number) {
  if (!storage) return '8 GB'
  if (storage < 200) return `${storage} GB`
  return `${(storage / 1024).toFixed(0)} GB`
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

function getAgentResourceType(resources: any): '' | 'success' | 'warning' | 'danger' {
  const cpu = resources.cpu_percent || 0
  const mem = resources.memory_percent || 0
  const max = Math.max(cpu, mem)
  if (max > 85) return 'danger'
  if (max > 65) return 'warning'
  return 'success'
}

// 判断是否为过渡状态
function isTransitionState(status: string): boolean {
  return ['creating', 'starting', 'stopping'].includes(status)
}

// 计算过渡状态已耗时
function getElapsedTime(createdAt: string): string {
  if (!createdAt) return ''
  const elapsed = Math.floor((Date.now() - new Date(createdAt).getTime()) / 1000)
  if (elapsed < 60) return `${elapsed}s`
  return `${Math.floor(elapsed / 60)}m${elapsed % 60}s`
}

onMounted(() => {
  initSearchHistory()
  fetchDevices()
  fetchProxies()
  fetchAgents()
})

onUnmounted(() => {
  if (searchTimer) {
    clearTimeout(searchTimer)
    searchTimer = null
  }
  if (creatingPollTimer) {
    clearInterval(creatingPollTimer)
    creatingPollTimer = null
  }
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

.search-input {
  width: 300px;
}

.search-history {
  margin-bottom: 15px;
  padding: 10px;
  background: var(--el-fill-color-light);
  border-radius: 4px;
  display: flex;
  align-items: center;
  flex-wrap: wrap;
}

.history-label {
  margin-right: 10px;
  color: var(--el-text-color-secondary);
  font-size: 14px;
  white-space: nowrap;
}

.search-history .el-tag {
  margin-right: 8px;
  margin-bottom: 8px;
  cursor: pointer;
}

.search-history .el-tag:hover {
  background-color: var(--el-color-primary-light-9);
  border-color: var(--el-color-primary-light-7);
}

.search-history .el-button {
  margin-left: 10px;
  white-space: nowrap;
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

/* 过渡状态脉冲动画 */
.status-pulse {
  animation: status-pulse 1.5s ease-in-out infinite;
}

@keyframes status-pulse {
  0%, 100% {
    opacity: 1;
  }
  50% {
    opacity: 0.6;
  }
}

.status-progress {
  margin-top: 4px;
  text-align: center;
}

.elapsed-time {
  font-size: 11px;
  color: var(--el-text-color-secondary);
  font-variant-numeric: tabular-nums;
}

/* 配置预设卡片 */
.preset-group {
  display: flex;
  gap: 8px;
  flex-wrap: wrap;
}

.preset-card {
  text-align: center;
  padding: 4px 8px;
}

.preset-name {
  font-weight: 600;
  font-size: 13px;
}

.preset-spec {
  font-size: 11px;
  color: var(--el-text-color-secondary);
  margin-top: 2px;
}

/* 高级选项折叠 */
.advanced-collapse {
  margin-bottom: 12px;
  border: none;
}

.advanced-collapse .el-collapse-item__header {
  font-size: 13px;
  color: var(--el-text-color-secondary);
  height: 32px;
  line-height: 32px;
}

.advanced-collapse .el-collapse-item__content {
  padding-bottom: 8px;
}

/* 响应式：桌面端显示表格，移动端显示卡片 */
@media (max-width: 768px) {
  .device-table-desktop {
    display: none;
  }
  .device-cards {
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
}

@media (min-width: 769px) {
  .device-table-desktop {
    display: block;
  }
  .device-cards {
    display: none;
  }
}

/* 移动端设备卡片 */
.device-card {
  background: var(--el-bg-color);
  border: 1px solid var(--el-border-color-light);
  border-radius: 8px;
  padding: 12px 16px;
  cursor: pointer;
  transition: box-shadow 0.2s;
}

.device-card:active {
  box-shadow: 0 2px 8px rgba(0, 0, 0, 0.1);
}

.card-header-row {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.card-title {
  display: flex;
  align-items: center;
  gap: 8px;
}

.card-name {
  font-weight: 600;
  font-size: 15px;
}

.card-body {
  font-size: 13px;
  color: var(--el-text-color-regular);
}

.card-info {
  margin-bottom: 4px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.info-label {
  color: var(--el-text-color-secondary);
  margin-right: 4px;
}

.card-actions {
  display: flex;
  gap: 8px;
  margin-top: 12px;
  padding-top: 12px;
  border-top: 1px solid var(--el-border-color-lighter);
}

.template-list {
  display: flex;
  flex-direction: column;
  gap: 12px;
  max-height: 400px;
  overflow-y: auto;
}

.template-item {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 16px;
  border: 1px solid var(--el-border-color-lighter);
  border-radius: 8px;
  cursor: pointer;
  transition: all 0.2s;
}

.template-item:hover {
  border-color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
}

.template-item.selected {
  border-color: var(--el-color-primary);
  background: var(--el-color-primary-light-9);
}

.template-info {
  flex: 1;
}

.template-name {
  font-weight: 500;
  font-size: 14px;
  margin-bottom: 4px;
}

.template-spec {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.template-actions {
  display: flex;
  gap: 8px;
}
</style>
