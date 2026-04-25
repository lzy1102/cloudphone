<template>
  <div class="files-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>文件管理</span>
          <div class="header-actions">
            <el-select
              v-model="selectedDeviceId"
              placeholder="选择设备"
              style="width: 200px"
              @change="onDeviceChange"
              filterable
            >
              <el-option
                v-for="d in runningDevices"
                :key="d.id"
                :label="d.name"
                :value="d.id"
              />
            </el-select>
            <el-button @click="loadFiles" :loading="loading" :disabled="!selectedDeviceId">
              <el-icon><Refresh /></el-icon>
              刷新
            </el-button>
            <el-button type="primary" @click="triggerFileUpload" :disabled="!selectedDeviceId">
              <el-icon><Upload /></el-icon>
              上传文件
            </el-button>
          </div>
        </div>
      </template>

      <template v-if="!selectedDeviceId">
        <el-empty description="请先选择一个运行中的设备" />
      </template>
      <template v-else>
        <div class="breadcrumb-bar">
          <el-breadcrumb separator="/">
            <el-breadcrumb-item
              v-for="(seg, idx) in pathSegments"
              :key="idx"
              @click="navigateTo(seg.path)"
            >
              <span class="breadcrumb-link">{{ seg.name }}</span>
            </el-breadcrumb-item>
          </el-breadcrumb>
        </div>

        <el-table :data="files" v-loading="loading" stripe @row-dblclick="onRowDblClick">
          <el-table-column label="名称" min-width="300">
            <template #default="{ row }">
              <div class="file-info" @click="row.is_dir && navigateTo(row.path)">
                <el-icon v-if="row.is_dir" :size="24" color="#e6a23c"><Folder /></el-icon>
                <el-icon v-else :size="24" color="#409eff"><Document /></el-icon>
                <span class="file-name" :class="{ clickable: row.is_dir }">{{ row.name }}</span>
              </div>
            </template>
          </el-table-column>
          <el-table-column label="大小" width="120">
            <template #default="{ row }">
              {{ row.is_dir ? '-' : formatSize(row.size) }}
            </template>
          </el-table-column>
          <el-table-column label="权限" width="120">
            <template #default="{ row }">
              {{ row.permissions || '-' }}
            </template>
          </el-table-column>
          <el-table-column label="操作" width="150" fixed="right">
            <template #default="{ row }">
              <el-button
                v-if="!row.is_dir"
                size="small"
                text
                type="danger"
                @click.stop="deleteFile(row)"
              >
                <el-icon><Delete /></el-icon>
                删除
              </el-button>
              <el-button
                v-if="row.is_dir"
                size="small"
                text
                @click.stop="navigateTo(row.path)"
              >
                打开
              </el-button>
            </template>
          </el-table-column>
        </el-table>

        <div class="status-bar">
          <span>{{ files.length }} 项</span>
          <span v-if="currentPath">当前路径: {{ currentPath }}</span>
        </div>
      </template>
    </el-card>

    <input
      ref="fileInputRef"
      type="file"
      style="display: none"
      @change="handleFileSelected"
    />

    <el-dialog
      v-model="uploadDialogVisible"
      title="上传文件到手机"
      width="480px"
      :close-on-click-modal="!uploading"
    >
      <div v-if="uploadFile" style="margin-bottom: 16px;">
        <div style="font-weight: 500; margin-bottom: 8px;">已选择文件：</div>
        <div style="color: #409eff; word-break: break-all;">{{ uploadFile.name }}</div>
        <div style="color: #909399; font-size: 12px; margin-top: 4px;">
          {{ (uploadFile.size / 1024 / 1024).toFixed(2) }} MB
        </div>
      </div>
      <el-form label-position="top">
        <el-form-item label="上传到：">
          <el-input v-model="uploadRemotePath" placeholder="/sdcard/Download/" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="uploadDialogVisible = false" :disabled="uploading">取消</el-button>
        <el-button type="primary" @click="confirmUpload" :loading="uploading">
          {{ uploading ? '推送中...' : '确认推送' }}
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Upload, Refresh, Delete, Folder, Document } from '@element-plus/icons-vue'
import { deviceApi } from '@/api/device'

interface FileEntry {
  name: string
  path: string
  is_dir: boolean
  size: number
  permissions: string
  mod_time: string
}

const loading = ref(false)
const uploading = ref(false)
const files = ref<FileEntry[]>([])
const currentPath = ref('/sdcard/')
const selectedDeviceId = ref('')
const runningDevices = ref<any[]>([])
const uploadDialogVisible = ref(false)
const uploadFile = ref<File | null>(null)
const uploadRemotePath = ref('')
const fileInputRef = ref<HTMLInputElement>()

const pathSegments = computed(() => {
  const parts = currentPath.value.replace(/\/+$/, '').split('/')
  const segs: { name: string; path: string }[] = [{ name: '/', path: '/' }]
  let accumulated = ''
  for (const p of parts) {
    if (!p) continue
    accumulated += '/' + p
    segs.push({ name: p, path: accumulated + '/' })
  }
  return segs
})

async function loadDevices() {
  try {
    const res = await deviceApi.list({ page: 1, page_size: 100, status: 'running' })
    runningDevices.value = res.data?.items || res.data?.list || []
  } catch {
    runningDevices.value = []
  }
}

function onDeviceChange() {
  currentPath.value = '/sdcard/'
  loadFiles()
}

async function loadFiles() {
  if (!selectedDeviceId.value) return
  loading.value = true
  try {
    const res = await deviceApi.listFiles(selectedDeviceId.value, currentPath.value)
    files.value = res.data || []
  } catch (e: any) {
    ElMessage.error(e?.message || '加载文件列表失败')
    files.value = []
  } finally {
    loading.value = false
  }
}

function navigateTo(path: string) {
  currentPath.value = path
  loadFiles()
}

function onRowDblClick(row: FileEntry) {
  if (row.is_dir) {
    navigateTo(row.path)
  }
}

async function deleteFile(file: FileEntry) {
  try {
    await ElMessageBox.confirm(
      `确定要删除 "${file.name}" 吗？${file.is_dir ? '这将删除整个目录及其内容！' : ''}`,
      '删除确认',
      { type: 'warning' }
    )
    await deviceApi.deleteFile(selectedDeviceId.value, file.path)
    ElMessage.success('删除成功')
    loadFiles()
  } catch (e: any) {
    if (e !== 'cancel') {
      ElMessage.error(e?.message || '删除失败')
    }
  }
}

function triggerFileUpload() {
  fileInputRef.value?.click()
}

function handleFileSelected(event: Event) {
  const input = event.target as HTMLInputElement
  if (!input.files || input.files.length === 0) return
  uploadFile.value = input.files[0]
  uploadRemotePath.value = currentPath.value
  uploadDialogVisible.value = true
}

async function confirmUpload() {
  if (!uploadFile.value || !selectedDeviceId.value) return
  uploading.value = true
  try {
    const resp = await deviceApi.uploadFileToDevice(
      selectedDeviceId.value,
      uploadFile.value,
      uploadRemotePath.value
    )
    const actualPath = resp.data?.remote_path || uploadRemotePath.value
    ElMessage.success(`${uploadFile.value.name} 已推送到 ${actualPath}`)
    uploadDialogVisible.value = false
    loadFiles()
  } catch (e: any) {
    ElMessage.error(`推送失败: ${e?.message || e}`)
  } finally {
    uploading.value = false
    if (fileInputRef.value) fileInputRef.value.value = ''
  }
}

function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GB`
}

onMounted(() => {
  loadDevices()
})
</script>

<style scoped>
.files-page {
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
  align-items: center;
}

.breadcrumb-bar {
  margin-bottom: 16px;
  padding: 8px 12px;
  background: var(--el-fill-color-light);
  border-radius: 6px;
}

.breadcrumb-link {
  cursor: pointer;
  color: var(--el-color-primary);
}

.breadcrumb-link:hover {
  text-decoration: underline;
}

.file-info {
  display: flex;
  align-items: center;
  gap: 8px;
}

.file-name {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.file-name.clickable {
  cursor: pointer;
  color: var(--el-color-primary);
}

.file-name.clickable:hover {
  text-decoration: underline;
}

.status-bar {
  display: flex;
  justify-content: space-between;
  padding: 8px 0;
  color: var(--el-text-color-secondary);
  font-size: 12px;
  border-top: 1px solid var(--el-border-color-lighter);
  margin-top: 12px;
}
</style>
