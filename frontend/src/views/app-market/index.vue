<template>
  <div class="app-market-page">
    <div class="page-header">
      <h2>应用商店</h2>
      <div class="header-actions">
        <el-input
          v-model="searchKeyword"
          placeholder="搜索应用..."
          style="width: 300px"
          clearable
          @keyup.enter="handleSearch"
        >
          <template #prefix>
            <el-icon><Search /></el-icon>
          </template>
        </el-input>
        <el-button type="primary" @click="showUploadDialog = true">
          <el-icon><Upload /></el-icon>
          上传应用
        </el-button>
      </div>
    </div>

    <div class="category-bar" v-if="categories.length > 0">
      <el-tag
        v-for="cat in categories"
        :key="cat.id"
        :type="selectedCategory === cat.id ? '' : 'info'"
        :effect="selectedCategory === cat.id ? 'dark' : 'plain'"
        class="category-tag"
        @click="selectCategory(cat.id)"
      >
        {{ cat.name }}
      </el-tag>
    </div>

    <div class="app-grid" v-loading="loading">
      <div v-if="apps.length === 0 && !loading" class="empty-state">
        <el-empty description="暂无应用">
          <el-button type="primary" @click="showUploadDialog = true">上传应用</el-button>
        </el-empty>
      </div>

      <div v-for="app in apps" :key="app.id" class="app-card">
        <div class="app-icon">
          <el-icon :size="40"><Box /></el-icon>
        </div>
        <div class="app-info">
          <div class="app-name">{{ app.name }}</div>
          <div class="app-desc">{{ app.description || '暂无描述' }}</div>
          <div class="app-meta">
            <el-tag
              size="small"
              :type="getCategoryTagType(app.category)"
              class="category-label"
              @click="showCategoryPicker(app)"
            >{{ getCategoryName(app.category) }}</el-tag>
            <span v-if="app.version">v{{ app.version }}</span>
            <span v-if="app.size">{{ formatSize(app.size) }}</span>
          </div>
        </div>
        <div class="app-actions">
          <el-button size="small" type="primary" @click="handleInstall(app)">安装</el-button>
          <el-button size="small" type="danger" plain @click="handleDeleteApp(app)">
            <el-icon><Delete /></el-icon>
          </el-button>
        </div>
      </div>
    </div>

    <div class="pagination" v-if="total > pageSize">
      <el-pagination
        v-model:current-page="currentPage"
        :page-size="pageSize"
        :total="total"
        layout="prev, pager, next"
        @current-change="fetchApps"
      />
    </div>

    <el-dialog v-model="installDialogVisible" title="安装到设备" width="400px">
      <div v-if="runningDevices.length === 0">
        <el-empty description="没有运行中的设备">
          <p style="color: #909399; font-size: 13px;">请先启动设备后再安装应用</p>
        </el-empty>
      </div>
      <div v-else>
        <p>选择要安装的设备：</p>
        <el-select v-model="selectedDeviceId" placeholder="选择设备" style="width: 100%">
          <el-option
            v-for="d in runningDevices"
            :key="d.device_id"
            :label="d.name"
            :value="d.device_id"
          />
        </el-select>
      </div>
      <template #footer>
        <el-button @click="installDialogVisible = false">取消</el-button>
        <el-button
          type="primary"
          @click="confirmInstall"
          :loading="installing"
          :disabled="runningDevices.length === 0 || !selectedDeviceId"
        >确认安装</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="showUploadDialog" title="上传应用" width="500px">
      <el-upload
        drag
        :auto-upload="false"
        :on-change="handleFileChange"
        accept=".apk,.zip,.xapk"
      >
        <el-icon :size="60"><Upload /></el-icon>
        <div>拖拽 APK / ZIP / XAPK 到此处，或 <em>点击上传</em></div>
        <div class="upload-tip">支持单 APK、分包 ZIP / XAPK</div>
      </el-upload>
      <div style="margin-top: 16px;">
        <span style="font-size: 14px; color: #606266; margin-right: 8px;">分类：</span>
        <el-select v-model="uploadCategory" placeholder="选择分类" style="width: 200px;">
          <el-option
            v-for="cat in categories.filter(c => c.id !== 'all')"
            :key="cat.id"
            :label="cat.name"
            :value="cat.id"
          />
        </el-select>
      </div>
      <template #footer>
        <el-button @click="showUploadDialog = false">取消</el-button>
        <el-button type="primary" @click="handleUpload" :loading="uploading" :disabled="!uploadFile">上传</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="categoryPickerVisible" title="修改分类" width="360px">
      <el-select v-model="editingCategory" placeholder="选择分类" style="width: 100%;">
        <el-option
          v-for="cat in categories.filter(c => c.id !== 'all')"
          :key="cat.id"
          :label="cat.name"
          :value="cat.id"
        />
      </el-select>
      <template #footer>
        <el-button @click="categoryPickerVisible = false">取消</el-button>
        <el-button type="primary" @click="confirmCategoryChange" :loading="changingCategory">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted, computed } from 'vue'
import { Search, Box, Upload, Delete } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { appMarketApi, type AppInfo, type AppCategory } from '@/api/appMarket'
import { deviceApi, type Device } from '@/api/device'

const loading = ref(false)
const apps = ref<AppInfo[]>([])
const categories = ref<AppCategory[]>([])
const selectedCategory = ref('')
const searchKeyword = ref('')
const currentPage = ref(1)
const pageSize = 20
const total = ref(0)

const installDialogVisible = ref(false)
const installing = ref(false)
const selectedDeviceId = ref('')
const installingApp = ref<AppInfo | null>(null)
const devices = ref<Device[]>([])

const showUploadDialog = ref(false)
const uploading = ref(false)
const uploadFile = ref<File | null>(null)
const uploadCategory = ref('other')

const categoryPickerVisible = ref(false)
const changingCategory = ref(false)
const editingApp = ref<AppInfo | null>(null)
const editingCategory = ref('')

const runningDevices = computed(() => {
  const list = devices.value.filter((d) => d.status === 'running')
  console.log('[AppMarket] runningDevices:', list.length, list.map(d => ({ id: d.device_id, name: d.name, status: d.status })))
  return list
})

function formatSize(bytes: number): string {
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
}

function getCategoryName(catId: string): string {
  const cat = categories.value.find(c => c.id === catId)
  return cat ? cat.name : (catId || '未分类')
}

const categoryTagTypes: Record<string, string> = {
  game: 'danger',
  social: '',
  tool: 'warning',
  media: 'success',
  finance: '',
  shopping: 'warning',
  education: 'info',
  other: 'info',
}

function getCategoryTagType(catId: string): string {
  return categoryTagTypes[catId] || 'info'
}

function showCategoryPicker(app: AppInfo) {
  editingApp.value = app
  editingCategory.value = app.category || 'other'
  categoryPickerVisible.value = true
}

async function confirmCategoryChange() {
  if (!editingApp.value) return
  changingCategory.value = true
  try {
    await appMarketApi.updateAppCategory(editingApp.value.id, editingCategory.value)
    editingApp.value.category = editingCategory.value
    categoryPickerVisible.value = false
    ElMessage.success('分类已更新')
  } catch {
    ElMessage.error('更新分类失败')
  } finally {
    changingCategory.value = false
  }
}

async function fetchCategories() {
  try {
    const resp = await appMarketApi.getCategories()
    categories.value = resp.data || []
  } catch {}
}

async function fetchApps() {
  loading.value = true
  try {
    const resp = await appMarketApi.listApps({
      category: selectedCategory.value || undefined,
      keyword: searchKeyword.value || undefined,
      page: currentPage.value,
      page_size: pageSize,
    })
    apps.value = (resp.data as any)?.items || []
    total.value = (resp.data as any)?.total || 0
  } catch {
    apps.value = []
  } finally {
    loading.value = false
  }
}

async function fetchDevices() {
  try {
    const resp = await deviceApi.list({ page: 1, page_size: 100 })
    console.log('[AppMarket] fetchDevices resp:', resp)
    const data = resp.data as any
    devices.value = data?.items || data?.devices || data || []
    console.log('[AppMarket] devices loaded:', devices.value.length, devices.value.map((d: any) => ({ id: d.device_id || d.id, name: d.name, status: d.status })))
  } catch (err) {
    console.error('[AppMarket] fetchDevices error:', err)
  }
}

function selectCategory(catId: string) {
  selectedCategory.value = selectedCategory.value === catId ? '' : catId
  currentPage.value = 1
  fetchApps()
}

function handleSearch() {
  currentPage.value = 1
  fetchApps()
}

function handleInstall(app: AppInfo) {
  installingApp.value = app
  selectedDeviceId.value = ''
  installDialogVisible.value = true
}

async function confirmInstall() {
  if (!selectedDeviceId.value || !installingApp.value) return
  installing.value = true
  try {
    const resp = await appMarketApi.installApp(installingApp.value.id, selectedDeviceId.value)
    if (resp.code === 0 && resp.data) {
      const data = resp.data as { task_id: string; status: string; message: string }
      ElMessage.success(`安装任务已创建: ${data.task_id}`)
      installDialogVisible.value = false
      // 开始轮询任务状态
      pollTaskStatus(data.task_id, installingApp.value.name)
    } else {
      ElMessage.error(resp.message || '安装失败')
      installDialogVisible.value = false
    }
  } catch (err: any) {
    ElMessage.error(err.message || '安装失败')
    installDialogVisible.value = false
  } finally {
    installing.value = false
  }
}

// 轮询安装任务状态
const activePolls: Array<Promise<any> & { cancel?: () => void }> = []

onUnmounted(() => {
  for (const poll of activePolls) {
    if (poll.cancel) poll.cancel()
  }
  activePolls.length = 0
})

async function pollTaskStatus(taskId: string, appName: string) {
  const poll = appMarketApi.pollInstallTask(taskId, (t) => {
    console.log(`[InstallTask] ${appName} progress: ${t.progress}%, status: ${t.status}, message: ${t.message}`)
  })
  activePolls.push(poll)
  try {
    const task = await poll
    if (task.status === 'success') {
      ElMessage.success(`${appName} 安装成功`)
    } else {
      ElMessage.error(`${appName} 安装失败: ${task.error || '未知错误'}`)
    }
  } catch (err: any) {
    ElMessage.error(`${appName} 安装失败: ${err.message}`)
  } finally {
    const idx = activePolls.indexOf(poll)
    if (idx >= 0) activePolls.splice(idx, 1)
  }
}

function handleFileChange(file: any) {
  uploadFile.value = file.raw
}

async function handleUpload() {
  if (!uploadFile.value) return
  uploading.value = true
  try {
    const formData = new FormData()
    formData.append('file', uploadFile.value)
    if (uploadCategory.value) {
      formData.append('category', uploadCategory.value)
    }
    await appMarketApi.uploadApp(formData)
    ElMessage.success('上传成功')
    showUploadDialog.value = false
    uploadFile.value = null
    uploadCategory.value = 'other'
    fetchApps()
  } catch {
    ElMessage.error('上传失败')
  } finally {
    uploading.value = false
  }
}

async function handleDeleteApp(app: AppInfo) {
  try {
    await ElMessageBox.confirm(`确定要删除应用「${app.name}」吗？`, '删除确认', {
      confirmButtonText: '删除',
      cancelButtonText: '取消',
      type: 'warning',
    })
  } catch {
    return
  }
  try {
    await appMarketApi.deleteApp(app.id)
    ElMessage.success('删除成功')
    fetchApps()
  } catch {
    ElMessage.error('删除失败')
  }
}

onMounted(() => {
  fetchCategories()
  fetchApps()
  fetchDevices()
})
</script>

<style scoped>
.app-market-page {
  padding: 20px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 20px;
}

.page-header h2 {
  margin: 0;
  font-size: 20px;
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 12px;
}

.category-bar {
  display: flex;
  gap: 8px;
  margin-bottom: 20px;
  flex-wrap: wrap;
}

.category-tag {
  cursor: pointer;
}

.app-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(300px, 1fr));
  gap: 16px;
  min-height: 200px;
}

.empty-state {
  grid-column: 1 / -1;
  display: flex;
  justify-content: center;
  align-items: center;
  min-height: 300px;
}

.app-card {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 16px;
  background: #fff;
  border-radius: 8px;
  border: 1px solid #ebeef5;
  transition: box-shadow 0.2s;
}

.app-card:hover {
  box-shadow: 0 2px 12px rgba(0, 0, 0, 0.1);
}

.app-icon {
  width: 56px;
  height: 56px;
  border-radius: 12px;
  background: #f0f2f5;
  display: flex;
  align-items: center;
  justify-content: center;
  color: #409eff;
  flex-shrink: 0;
}

.app-info {
  flex: 1;
  min-width: 0;
}

.app-name {
  font-weight: 600;
  font-size: 14px;
  margin-bottom: 4px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.app-desc {
  font-size: 12px;
  color: #909399;
  margin-bottom: 4px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.app-meta {
  font-size: 11px;
  color: #c0c4cc;
  display: flex;
  gap: 8px;
  align-items: center;
}

.category-label {
  cursor: pointer;
}

.app-actions {
  display: flex;
  flex-direction: column;
  gap: 6px;
  flex-shrink: 0;
}

.pagination {
  display: flex;
  justify-content: center;
  margin-top: 20px;
}
</style>
