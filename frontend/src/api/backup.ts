import { request, ApiResponse, PageResponse } from './request'

// 类型定义
export interface Backup {
  id: string
  device_id: string
  device_name?: string
  type: 'latest' | 'standby' | 'manual'
  status: 'pending' | 'creating' | 'completed' | 'failed'
  size: number
  storage_path: string
  description?: string
  created_at: string
  completed_at?: string
}

export interface DeviceBackupInfo {
  device_id: string
  device_name: string
  latest: Backup | null
  standby: Backup | null
}

export interface CreateBackupRequest {
  device_id: string
  type?: string
  description?: string
}

export interface ListBackupsParams {
  page?: number
  page_size?: number
  device_id?: string
  status?: string
}

export interface RestoreRequest {
  backup_id: string
  device_id: string
}

// API 方法
export const backupApi = {
  // 列出备份
  list(params: ListBackupsParams): Promise<ApiResponse<PageResponse<Backup>>> {
    return request.get('/backups', { params })
  },

  // 列出设备备份信息（按设备分组）
  listDeviceBackups(params: ListBackupsParams): Promise<ApiResponse<PageResponse<DeviceBackupInfo>>> {
    return request.get('/backups/devices', { params })
  },

  // 创建备份
  create(data: CreateBackupRequest): Promise<ApiResponse<Backup>> {
    return request.post('/backups', data)
  },

  // 获取设备备份信息
  getDeviceBackups(deviceId: string): Promise<ApiResponse<DeviceBackupInfo>> {
    return request.get(`/devices/${deviceId}/backups`)
  },

  // 下载备份
  download(backupId: string): Promise<ApiResponse<{ url: string }>> {
    return request.get(`/backups/${backupId}/download`)
  },

  // 验证备份
  verify(backupId: string): Promise<ApiResponse<{ valid: boolean; size: number }>> {
    return request.post(`/backups/${backupId}/verify`)
  },

  // 恢复备份
  restore(data: RestoreRequest): Promise<ApiResponse<null>> {
    return request.post(`/devices/${data.device_id}/restore`, {
      backup_id: data.backup_id,
    })
  },
}

// 回收站 API
export interface RecycleItem {
  id: string
  device_id: string
  device_name: string
  device_config: Record<string, any>
  backups: Backup[]
  storage_size: number
  deleted_at: string
  expires_at: string
}

export interface RecycleStats {
  total_items: number
  total_size: number
  max_items: number
}

export const recycleApi = {
  // 列出回收站
  list(params: { page?: number; page_size?: number }): Promise<ApiResponse<PageResponse<RecycleItem>>> {
    return request.get('/recycle-bin', { params })
  },

  // 获取统计
  stats(): Promise<ApiResponse<RecycleStats>> {
    return request.get('/recycle-bin/stats')
  },

  // 恢复
  restore(id: string): Promise<ApiResponse<null>> {
    return request.post(`/recycle-bin/${id}/restore`)
  },

  // 删除
  delete(id: string): Promise<ApiResponse<null>> {
    return request.delete(`/recycle-bin/${id}`)
  },

  // 清空
  clear(): Promise<ApiResponse<null>> {
    return request.delete('/recycle-bin')
  },
}

export default backupApi
