<template>
  <div class="files-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>文件管理</span>
          <div class="header-actions">
            <el-button type="primary" @click="showUploadDialog">
              <el-icon><Upload /></el-icon>
              上传文件
            </el-button>
            <el-button @click="loadFiles" :loading="loading">
              <el-icon><Refresh /></el-icon>
              刷新
            </el-button>
          </div>
        </div>
      </template>

      <!-- 筛选条件 -->
      <el-form :inline="true" class="filter-form">
        <el-form-item label="文件类型">
          <el-select v-model="filter.type" placeholder="全部" clearable @change="loadFiles" style="width: 150px">
            <el-option label="图片" value="image" />
            <el-option label="视频" value="video" />
            <el-option label="文档" value="document" />
            <el-option label="压缩包" value="archive" />
            <el-option label="APK" value="apk" />
            <el-option label="其他" value="other" />
          </el-select>
        </el-form-item>
        <el-form-item label="搜索">
          <el-input
            v-model="filter.keyword"
            placeholder="文件名"
            clearable
            @keyup.enter="loadFiles"
            style="width: 200px"
          >
            <template #append>
              <el-button @click="loadFiles">
                <el-icon><Search /></el-icon>
              </el-button>
            </template>
          </el-input>
        </el-form-item>
      </el-form>

      <!-- 存储统计 -->
      <div class="storage-info">
        <span>已使用: {{ formatSize(storage.used) }} / {{ formatSize(storage.total) }}</span>
        <el-progress :percentage="storage.percentage" :stroke-width="10" style="width: 200px" />
      </div>

      <!-- 文件列表 -->
      <el-table :data="files" v-loading="loading" stripe>
        <el-table-column type="selection" width="50" />
        <el-table-column label="文件" min-width="250">
          <template #default="{ row }">
            <div class="file-info">
              <div class="file-icon">
                <el-icon v-if="getFileIcon(row.type) === 'image'" :size="32"><Picture /></el-icon>
                <el-icon v-else-if="getFileIcon(row.type) === 'video'" :size="32"><VideoCamera /></el-icon>
                <el-icon v-else-if="getFileIcon(row.type) === 'document'" :size="32"><Document /></el-icon>
                <el-icon v-else-if="getFileIcon(row.type) === 'archive'" :size="32"><Files /></el-icon>
                <el-icon v-else :size="32"><Document /></el-icon>
              </div>
              <div class="file-details">
                <div class="file-name">{{ row.name }}</div>
                <div class="file-meta">{{ formatSize(row.size) }} · {{ row.type }}</div>
              </div>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="created_at" label="上传时间" width="180">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column prop="device_name" label="关联设备" width="120">
          <template #default="{ row }">
            {{ row.device_name || '-' }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="200">
          <template #default="{ row }">
            <el-button size="small" text @click="downloadFile(row)">
              <el-icon><Download /></el-icon>
              下载
            </el-button>
            <el-button size="small" text @click="copyLink(row)">
              <el-icon><Link /></el-icon>
              复制链接
            </el-button>
            <el-button size="small" text type="danger" @click="deleteFile(row)">
              <el-icon><Delete /></el-icon>
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <!-- 批量操作 -->
      <div class="batch-actions" v-if="selectedFiles.length > 0">
        <span>已选择 {{ selectedFiles.length }} 个文件</span>
        <el-button size="small" type="danger" @click="batchDelete">批量删除</el-button>
      </div>

      <!-- 分页 -->
      <el-pagination
        v-model:current-page="currentPage"
        v-model:page-size="pageSize"
        :total="total"
        :page-sizes="[20, 50, 100]"
        layout="total, sizes, prev, pager, next"
        background
        @current-change="loadFiles"
        @size-change="loadFiles"
      />
    </el-card>

    <!-- 上传对话框 -->
    <el-dialog v-model="uploadDialogVisible" title="上传文件" width="500px">
      <el-upload
        ref="uploadRef"
        class="upload-area"
        drag
        :auto-upload="false"
        :on-change="handleFileChange"
        :file-list="uploadFileList"
        multiple
      >
        <el-icon class="el-icon--upload" :size="48"><UploadFilled /></el-icon>
        <div class="el-upload__text">
          将文件拖到此处，或 <em>点击上传</em>
        </div>
        <template #tip>
          <div class="el-upload__tip">
            单个文件不超过 100MB，支持常见文件格式
          </div>
        </template>
      </el-upload>
      <template #footer>
        <el-button @click="uploadDialogVisible = false">取消</el-button>
        <el-button type="primary" @click="uploadFiles" :loading="uploading">
          开始上传
        </el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, reactive, computed, onMounted } from 'vue'
import { ElMessage, ElMessageBox, UploadFile } from 'element-plus'
import {
  Upload, Refresh, Search, Download, Link, Delete,
  Picture, VideoCamera, Document, Files, UploadFilled,
} from '@element-plus/icons-vue'

interface FileItem {
  id: string
  name: string
  type: string
  size: number
  mime_type: string
  url: string
  device_id?: string
  device_name?: string
  created_at: string
}

const loading = ref(false)
const uploading = ref(false)
const uploadDialogVisible = ref(false)
const files = ref<FileItem[]>([])
const selectedFiles = ref<FileItem[]>([])
const total = ref(0)
const currentPage = ref(1)
const pageSize = ref(20)
const uploadRef = ref()
const uploadFileList = ref<UploadFile[]>([])

const filter = reactive({
  type: '',
  keyword: '',
})

const storage = reactive<{
  used: number
  total: number
  percentage: number
}>({
  used: 1024 * 1024 * 500, // 500MB
  total: 1024 * 1024 * 1024 * 5, // 5GB
  percentage: 10,
})

// Update percentage when used/total changes
import { watch } from 'vue'
watch([() => storage.used, () => storage.total], () => {
  storage.percentage = Math.round((storage.used / storage.total) * 100)
}, { immediate: true })

// 加载文件列表
async function loadFiles() {
  loading.value = true
  try {
    // const res = await fileApi.list({
    //   page: currentPage.value,
    //   page_size: pageSize.value,
    //   type: filter.type || undefined,
    //   keyword: filter.keyword || undefined,
    // })
    // files.value = res.data.items
    // total.value = res.data.total

    // 模拟数据
    files.value = [
      {
        id: '1',
        name: 'screenshot_001.png',
        type: 'image/png',
        size: 1024 * 1024 * 2,
        mime_type: 'image/png',
        url: '/files/1',
        device_name: 'Device-001',
        created_at: new Date().toISOString(),
      },
      {
        id: '2',
        name: 'recording_001.mp4',
        type: 'video/mp4',
        size: 1024 * 1024 * 50,
        mime_type: 'video/mp4',
        url: '/files/2',
        device_name: 'Device-002',
        created_at: new Date(Date.now() - 86400000).toISOString(),
      },
      {
        id: '3',
        name: 'backup_001.tar.gz',
        type: 'application/gzip',
        size: 1024 * 1024 * 100,
        mime_type: 'application/gzip',
        url: '/files/3',
        created_at: new Date(Date.now() - 172800000).toISOString(),
      },
      {
        id: '4',
        name: 'app_v1.0.0.apk',
        type: 'application/vnd.android.package-archive',
        size: 1024 * 1024 * 30,
        mime_type: 'application/vnd.android.package-archive',
        url: '/files/4',
        device_name: 'Device-001',
        created_at: new Date(Date.now() - 259200000).toISOString(),
      },
    ]
    total.value = 4
  } catch (error) {
    ElMessage.error('加载失败')
  } finally {
    loading.value = false
  }
}

// 显示上传对话框
function showUploadDialog() {
  uploadFileList.value = []
  uploadDialogVisible.value = true
}

// 处理文件选择
function handleFileChange(_file: UploadFile) {
  // 可以在这里进行文件验证
}

// 上传文件
async function uploadFiles() {
  if (uploadFileList.value.length === 0) {
    ElMessage.warning('请选择要上传的文件')
    return
  }

  uploading.value = true
  try {
    // const formData = new FormData()
    // uploadFileList.value.forEach(file => {
    //   formData.append('files', file.raw!)
    // })
    // await fileApi.upload(formData)
    ElMessage.success('上传成功')
    uploadDialogVisible.value = false
    loadFiles()
  } catch (error) {
    ElMessage.error('上传失败')
  } finally {
    uploading.value = false
  }
}

// 下载文件
function downloadFile(file: FileItem) {
  // 创建下载链接
  const link = document.createElement('a')
  link.href = file.url
  link.download = file.name
  link.click()
}

// 复制链接
function copyLink(file: FileItem) {
  const url = `${window.location.origin}${file.url}`
  navigator.clipboard.writeText(url)
  ElMessage.success('链接已复制')
}

// 删除文件
async function deleteFile(file: FileItem) {
  try {
    await ElMessageBox.confirm(`确定要删除文件 "${file.name}" 吗？`, '删除确认', { type: 'warning' })
    // await fileApi.delete(file.id)
    files.value = files.value.filter(f => f.id !== file.id)
    ElMessage.success('删除成功')
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

// 批量删除
async function batchDelete() {
  try {
    await ElMessageBox.confirm(`确定要删除选中的 ${selectedFiles.value.length} 个文件吗？`, '删除确认', { type: 'warning' })
    // await fileApi.batchDelete(selectedFiles.value.map(f => f.id))
    files.value = files.value.filter(f => !selectedFiles.value.find(sf => sf.id === f.id))
    selectedFiles.value = []
    ElMessage.success('删除成功')
  } catch (error) {
    if (error !== 'cancel') {
      ElMessage.error('删除失败')
    }
  }
}

// 获取文件图标类型
function getFileIcon(mimeType: string): string {
  if (mimeType.startsWith('image/')) return 'image'
  if (mimeType.startsWith('video/')) return 'video'
  if (mimeType.includes('zip') || mimeType.includes('tar') || mimeType.includes('gzip')) return 'archive'
  if (mimeType.includes('pdf') || mimeType.includes('document') || mimeType.includes('text')) return 'document'
  return 'other'
}

// 格式化文件大小
function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GB`
}

// 格式化时间
function formatTime(date?: string) {
  if (!date) return '-'
  return new Date(date).toLocaleString('zh-CN')
}

onMounted(() => {
  loadFiles()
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
}

.filter-form {
  margin-bottom: 20px;
}

.storage-info {
  display: flex;
  align-items: center;
  gap: 16px;
  margin-bottom: 20px;
  padding: 12px 16px;
  background: var(--el-fill-color-light);
  border-radius: 8px;
}

.file-info {
  display: flex;
  align-items: center;
  gap: 12px;
}

.file-icon {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 48px;
  height: 48px;
  border-radius: 8px;
  background: var(--el-fill-color);
  color: var(--el-color-primary);
}

.file-details {
  min-width: 0;
}

.file-name {
  font-weight: 500;
  margin-bottom: 4px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.file-meta {
  font-size: 12px;
  color: var(--el-text-color-secondary);
}

.batch-actions {
  display: flex;
  align-items: center;
  gap: 16px;
  padding: 12px 0;
  border-top: 1px solid var(--el-border-color-lighter);
  margin-top: 16px;
}

.upload-area {
  width: 100%;
}

.upload-area :deep(.el-upload-dragger) {
  width: 100%;
}
</style>
