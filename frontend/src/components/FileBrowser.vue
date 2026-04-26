<template>
  <div class="file-browser">
    <div class="browser-header">
      <el-breadcrumb separator="/">
        <el-breadcrumb-item
          v-for="(seg, idx) in pathSegments"
          :key="idx"
          @click="navigateTo(seg.path)"
        >
          <span class="breadcrumb-link">{{ seg.name }}</span>
        </el-breadcrumb-item>
      </el-breadcrumb>
      <el-button size="small" @click="loadFiles(currentPath)" :loading="loading">
        <el-icon><Refresh /></el-icon>
      </el-button>
    </div>

    <div class="browser-body" v-loading="loading">
      <el-table
        :data="files"
        size="small"
        highlight-current-row
        @row-dblclick="onRowDblClick"
        style="width: 100%"
        :height="tableHeight"
      >
        <el-table-column label="名称" min-width="250">
          <template #default="{ row }">
            <div class="file-name" @click="onRowClick(row)">
              <el-icon v-if="row.is_dir" color="#409eff"><Folder /></el-icon>
              <el-icon v-else color="#909399"><Document /></el-icon>
              <span>{{ row.name }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="大小" width="120">
          <template #default="{ row }">
            {{ row.is_dir ? '-' : formatSize(row.size) }}
          </template>
        </el-table-column>
        <el-table-column label="修改时间" width="180">
          <template #default="{ row }">
            {{ row.mod_time || '-' }}
          </template>
        </el-table-column>
        <el-table-column label="操作" width="120" fixed="right">
          <template #default="{ row }">
            <el-button
              v-if="!row.is_dir"
              type="primary"
              link
              size="small"
              @click.stop="downloadFile(row)"
            >
              下载
            </el-button>
            <el-button
              type="danger"
              link
              size="small"
              @click.stop="deleteFile(row)"
            >
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div v-if="!loading && files.length === 0" class="empty-state">
        <el-empty description="空目录" :image-size="60" />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, watch } from 'vue'
import { Refresh, Folder, Document } from '@element-plus/icons-vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { deviceApi } from '@/api/device'

interface FileItem {
  name: string
  path: string
  is_dir: boolean
  size: number
  permissions: string
  mod_time: string
}

interface PathSegment {
  name: string
  path: string
}

const props = defineProps<{
  deviceId: string
  tableHeight?: number | string
}>()

const files = ref<FileItem[]>([])
const currentPath = ref('/sdcard/')
const loading = ref(false)

const pathSegments = computed<PathSegment[]>(() => {
  const parts = currentPath.value.split('/').filter(Boolean)
  const segs: PathSegment[] = [{ name: '根目录', path: '/' }]
  let accumulated = ''
  for (const part of parts) {
    accumulated += '/' + part
    segs.push({ name: part, path: accumulated + '/' })
  }
  return segs
})

async function loadFiles(path: string) {
  loading.value = true
  currentPath.value = path
  try {
    const res = await deviceApi.listFiles(props.deviceId, path)
    files.value = (res.data as any) || []
  } catch (e: any) {
    ElMessage.error('加载文件列表失败: ' + (e.message || e))
    files.value = []
  } finally {
    loading.value = false
  }
}

function navigateTo(path: string) {
  loadFiles(path)
}

function onRowDblClick(row: FileItem) {
  if (row.is_dir) {
    loadFiles(row.path)
  }
}

function onRowClick(row: FileItem) {
  if (row.is_dir) {
    loadFiles(row.path)
  }
}

function formatSize(bytes: number): string {
  if (bytes === 0) return '0 B'
  const units = ['B', 'KB', 'MB', 'GB', 'TB']
  const i = Math.floor(Math.log(bytes) / Math.log(1024))
  return (bytes / Math.pow(1024, i)).toFixed(i === 0 ? 0 : 1) + ' ' + units[i]
}

async function downloadFile(row: FileItem) {
  try {
    const res = await deviceApi.listFiles(props.deviceId, row.path)
    ElMessage.info('文件下载功能开发中')
  } catch (e: any) {
    ElMessage.error('下载失败: ' + (e.message || e))
  }
}

async function deleteFile(row: FileItem) {
  try {
    await ElMessageBox.confirm(
      `确定删除 ${row.is_dir ? '文件夹' : '文件'} "${row.name}" 吗？`,
      '确认删除',
      { confirmButtonText: '删除', cancelButtonText: '取消', type: 'warning' }
    )
    await deviceApi.deleteFile(props.deviceId, row.path)
    ElMessage.success('已删除')
    loadFiles(currentPath.value)
  } catch (e: any) {
    if (e !== 'cancel') {
      ElMessage.error('删除失败: ' + (e.message || e))
    }
  }
}

onMounted(() => {
  loadFiles('/sdcard/')
})

watch(() => props.deviceId, () => {
  loadFiles('/sdcard/')
})
</script>

<style scoped>
.file-browser {
  height: 100%;
  display: flex;
  flex-direction: column;
}

.browser-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 8px 12px;
  border-bottom: 1px solid #ebeef5;
  background: #fafafa;
}

.breadcrumb-link {
  cursor: pointer;
  color: #409eff;
}

.breadcrumb-link:hover {
  text-decoration: underline;
}

.browser-body {
  flex: 1;
  overflow: auto;
}

.file-name {
  display: flex;
  align-items: center;
  gap: 6px;
  cursor: pointer;
}

.file-name:hover {
  color: #409eff;
}

.empty-state {
  padding: 40px 0;
}
</style>
