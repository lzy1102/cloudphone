<template>
  <div class="files-page">
    <el-card>
      <template #header>
        <div class="card-header">
          <span>文件库</span>
          <div class="header-actions">
            <el-input
              v-model="keyword"
              placeholder="搜索文件名"
              style="width: 200px"
              clearable
              @clear="loadFiles"
              @keyup.enter="loadFiles"
            >
              <template #prefix>
                <el-icon><Search /></el-icon>
              </template>
            </el-input>
            <el-button @click="loadFiles" :loading="loading">
              <el-icon><Refresh /></el-icon>
              刷新
            </el-button>
            <el-button type="primary" @click="triggerUpload">
              <el-icon><Upload /></el-icon>
              上传文件
            </el-button>
          </div>
        </div>
      </template>

      <el-table :data="files" v-loading="loading" stripe>
        <el-table-column label="文件名" min-width="300">
          <template #default="{ row }">
            <div class="file-info">
              <el-icon v-if="isImage(row.file_name)" :size="24" color="#67c23a" style="cursor:pointer" @click="previewImage(row)">
                <Picture />
              </el-icon>
              <el-icon v-else-if="isVideo(row.file_name)" :size="24" color="#e6a23c">
                <VideoCamera />
              </el-icon>
              <el-icon v-else-if="isApk(row.file_name)" :size="24" color="#409eff">
                <Files />
              </el-icon>
              <el-icon v-else :size="24" color="#909399"><Document /></el-icon>
              <span class="file-name" :class="{ 'clickable': isImage(row.file_name) }" @click="isImage(row.file_name) && previewImage(row)">{{ row.file_name }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="大小" width="120">
          <template #default="{ row }">
            {{ formatSize(row.file_size) }}
          </template>
        </el-table-column>
        <el-table-column label="上传时间" width="180">
          <template #default="{ row }">
            {{ formatTime(row.created_at) }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="200" fixed="right">
          <template #default="{ row }">
            <el-button size="small" text type="primary" @click="openPushDialog(row)">
              <el-icon><Iphone /></el-icon>
              推送到手机
            </el-button>
            <el-button size="small" text type="danger" @click="deleteFile(row)">
              <el-icon><Delete /></el-icon>
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-bar" v-if="total > 0">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[10, 20, 50]"
          layout="total, sizes, prev, pager, next"
          @size-change="loadFiles"
          @current-change="loadFiles"
        />
      </div>
    </el-card>

    <input
      ref="uploadInputRef"
      type="file"
      style="display: none"
      @change="handleFileSelected"
    />

    <el-dialog
      v-model="uploading"
      title="上传文件"
      width="400px"
      :close-on-click-modal="false"
      :show-close="false"
    >
      <el-progress :percentage="uploadProgress" :status="uploadProgress >= 100 ? 'success' : ''" />
      <div style="margin-top: 10px; color: #909399; text-align: center;">
        {{ uploadProgress >= 100 ? '上传完成' : '正在上传...' }}
      </div>
    </el-dialog>

    <el-dialog
      v-model="pushDialogVisible"
      title="推送到手机"
      width="500px"
      :close-on-click-modal="!pushing"
    >
      <div v-if="pushFile" style="margin-bottom: 16px;">
        <div style="font-weight: 500; margin-bottom: 8px;">文件：</div>
        <div style="color: #409eff; word-break: break-all;">{{ pushFile.file_name }}</div>
        <div style="color: #909399; font-size: 12px; margin-top: 4px;">
          {{ formatSize(pushFile.file_size) }}
        </div>
      </div>
      <el-form label-position="top">
        <el-form-item label="选择设备：">
          <el-select v-model="pushDeviceId" style="width: 100%;" filterable placeholder="选择运行中的设备">
            <el-option
              v-for="d in runningDevices"
              :key="d.id"
              :label="d.name"
              :value="d.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="上传到手机的位置：">
          <el-select v-model="pushRemotePath" style="width: 100%;">
            <el-option
              v-for="opt in pushPathOptions"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="pushRemotePath === 'custom'" label="自定义路径：">
          <el-input v-model="pushPathCustom" placeholder="/sdcard/Download/" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushDialogVisible = false" :disabled="pushing">取消</el-button>
        <el-button type="primary" @click="confirmPush" :loading="pushing" :disabled="!pushDeviceId">
          {{ pushing ? '推送中...' : '确认推送' }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 图片预览 -->
    <el-dialog v-model="imagePreviewVisible" :title="previewFileName" width="80%" top="5vh" :close-on-click-modal="true">
      <div class="image-preview-container">
        <img :src="previewImageUrl" :alt="previewFileName" class="preview-image" />
      </div>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Upload, Refresh, Delete, Document, Search, Iphone, Picture, VideoCamera, Files } from '@element-plus/icons-vue'
import { fileLibraryApi, type FileLibraryItem } from '@/api/fileLibrary'
import { deviceApi } from '@/api/device'
import { appConfig } from '@/config'

const loading = ref(false)
const uploading = ref(false)
const uploadProgress = ref(0)
const files = ref<FileLibraryItem[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)
const keyword = ref('')
const uploadInputRef = ref<HTMLInputElement>()

const pushDialogVisible = ref(false)
const pushing = ref(false)
const pushFile = ref<FileLibraryItem | null>(null)
const pushDeviceId = ref('')
const pushRemotePath = ref('/sdcard/Download/')
const pushPathCustom = ref('')
const runningDevices = ref<any[]>([])

const imagePreviewVisible = ref(false)
const previewImageUrl = ref('')
const previewFileName = ref('')

const IMAGE_EXTS = ['.jpg', '.jpeg', '.png', '.gif', '.webp', '.bmp', '.svg', '.ico']
const VIDEO_EXTS = ['.mp4', '.webm', '.avi', '.mov', '.mkv', '.flv']
const APK_EXTS = ['.apk', '.xapk', '.zip']

function getExt(name: string): string {
  const idx = name.lastIndexOf('.')
  return idx >= 0 ? name.substring(idx).toLowerCase() : ''
}

function isImage(name: string): boolean {
  return IMAGE_EXTS.includes(getExt(name))
}

function isVideo(name: string): boolean {
  return VIDEO_EXTS.includes(getExt(name))
}

function isApk(name: string): boolean {
  return APK_EXTS.includes(getExt(name))
}

function previewImage(row: any) {
  previewFileName.value = row.file_name
  previewImageUrl.value = `${appConfig.api.baseURL}/files/${row.id}/preview?t=${Date.now()}`
  imagePreviewVisible.value = true
}

const pushPathOptions = [
  { label: 'Download（下载目录）', value: '/sdcard/Download/' },
  { label: 'Pictures（图片目录）', value: '/sdcard/Pictures/' },
  { label: 'Music（音乐目录）', value: '/sdcard/Music/' },
  { label: 'Movies（视频目录）', value: '/sdcard/Movies/' },
  { label: 'Documents（文档目录）', value: '/sdcard/Documents/' },
  { label: '自定义路径', value: 'custom' },
]

async function loadFiles() {
  loading.value = true
  try {
    const res = await fileLibraryApi.list({
      page: page.value,
      page_size: pageSize.value,
      keyword: keyword.value || undefined,
    })
    files.value = res.data?.items || res.data?.list || []
    total.value = res.data?.total || 0
  } catch (e: any) {
    ElMessage.error(e?.message || '加载文件列表失败')
    files.value = []
  } finally {
    loading.value = false
  }
}

async function loadDevices() {
  try {
    const res = await deviceApi.list({ page: 1, page_size: 100, status: 'running' })
    runningDevices.value = res.data?.items || res.data?.list || []
  } catch {
    runningDevices.value = []
  }
}

function triggerUpload() {
  uploadInputRef.value?.click()
}

async function handleFileSelected(event: Event) {
  const input = event.target as HTMLInputElement
  if (!input.files || input.files.length === 0) return

  const file = input.files[0]
  uploading.value = true
  uploadProgress.value = 0

  try {
    const res = await fileLibraryApi.upload(file, (e) => {
      if (e.progress !== undefined) {
        uploadProgress.value = e.progress
      }
    })
    uploadProgress.value = 100
    ElMessage.success(`${file.name} 上传成功`)
    loadFiles()
  } catch (e: any) {
    ElMessage.error(`上传失败: ${e?.message || e}`)
  } finally {
    uploading.value = false
    if (uploadInputRef.value) uploadInputRef.value.value = ''
  }
}

async function deleteFile(file: FileLibraryItem) {
  try {
    await ElMessageBox.confirm(
      `确定要删除 "${file.file_name}" 吗？`,
      '删除确认',
      { type: 'warning' }
    )
    await fileLibraryApi.delete(file.id)
    ElMessage.success('删除成功')
    loadFiles()
  } catch (e: any) {
    if (e !== 'cancel') {
      ElMessage.error(e?.message || '删除失败')
    }
  }
}

async function openPushDialog(file: FileLibraryItem) {
  pushFile.value = file
  pushDeviceId.value = ''
  pushRemotePath.value = '/sdcard/Download/'
  pushPathCustom.value = ''
  pushDialogVisible.value = true
  loadDevices()
}

async function confirmPush() {
  if (!pushFile.value || !pushDeviceId.value) return

  const remotePath = pushRemotePath.value === 'custom'
    ? (pushPathCustom.value || '/sdcard/Download/')
    : pushRemotePath.value

  pushing.value = true
  try {
    const resp = await fileLibraryApi.pushToDevice(pushFile.value.id, pushDeviceId.value, remotePath)
    if (resp.code === 0 && resp.data) {
      const data = resp.data as { task_id: string; status: string; message: string }
      ElMessage.success(`推送任务已创建: ${data.task_id}`)
      pushDialogVisible.value = false
      // 开始轮询任务状态
      pollPushTaskStatus(data.task_id, pushFile.value.file_name)
    } else {
      ElMessage.error(resp.message || '推送失败')
      pushDialogVisible.value = false
    }
  } catch (e: any) {
    ElMessage.error(`推送失败: ${e?.message || e}`)
    pushDialogVisible.value = false
  } finally {
    pushing.value = false
  }
}

// 轮询推送任务状态
const activePushPolls: Array<Promise<any> & { cancel?: () => void }> = []

onUnmounted(() => {
  for (const poll of activePushPolls) {
    if (poll.cancel) poll.cancel()
  }
  activePushPolls.length = 0
})

async function pollPushTaskStatus(taskId: string, fileName: string) {
  const poll = fileLibraryApi.pollPushTask(taskId, (t) => {
    console.log(`[PushTask] ${fileName} progress: ${t.progress}%, status: ${t.status}, message: ${t.message}`)
  })
  activePushPolls.push(poll)
  try {
    const task = await poll
    if (task.status === 'success') {
      const remotePath = task.result?.remote_path || '/sdcard/Download/'
      ElMessage.success(`${fileName} 已推送到手机 ${remotePath}`)
    } else {
      ElMessage.error(`${fileName} 推送失败: ${task.error || '未知错误'}`)
    }
  } catch (err: any) {
    ElMessage.error(`${fileName} 推送失败: ${err.message}`)
  } finally {
    const idx = activePushPolls.indexOf(poll)
    if (idx >= 0) activePushPolls.splice(idx, 1)
  }
}

function formatSize(bytes: number): string {
  if (!bytes) return '0 B'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / (1024 * 1024)).toFixed(1)} MB`
  return `${(bytes / (1024 * 1024 * 1024)).toFixed(1)} GB`
}

function formatTime(val: any): string {
  if (!val) return '-'
  const d = new Date(typeof val === 'number' ? val : val)
  if (isNaN(d.getTime())) return '-'
  return d.toLocaleString('zh-CN')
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
  align-items: center;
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

.image-preview-container {
  display: flex;
  justify-content: center;
  align-items: center;
  min-height: 60vh;
}

.preview-image {
  max-width: 100%;
  max-height: 80vh;
  object-fit: contain;
  border-radius: 8px;
}

.pagination-bar {
  display: flex;
  justify-content: flex-end;
  margin-top: 16px;
}
</style>
