import { request, ApiResponse, PageResponse } from './request'
import { appConfig } from '@/config'

export interface FileLibraryItem {
  id: string
  file_name: string
  object_name: string
  file_size: number
  bucket_name: string
  created_at: string
}

export interface PushTask {
  id: string
  type: 'push'
  user_id: string
  file_id: string
  file_name: string
  device_id: string
  status: 'pending' | 'running' | 'success' | 'failed' | 'cancelled'
  progress: number
  message: string
  result?: {
    remote_path: string
    file_name: string
    file_size: number
  }
  error?: string
  created_at: string
  started_at?: string
  completed_at?: string
}

export const fileLibraryApi = {
  upload(file: File, onUploadProgress?: (progressEvent: { loaded: number; total?: number; progress?: number }) => void): Promise<ApiResponse<FileLibraryItem>> {
    const formData = new FormData()
    formData.append('file', file)
    return request.post('/files/upload', formData, {
      timeout: appConfig.api.uploadTimeout,
      onUploadProgress: onUploadProgress
        ? (progressEvent: any) => {
            const progress = progressEvent.total
              ? Math.round((progressEvent.loaded * 100) / progressEvent.total)
              : 0
            onUploadProgress({ loaded: progressEvent.loaded, total: progressEvent.total, progress })
          }
        : undefined,
    })
  },

  list(params: {
    page?: number
    page_size?: number
    keyword?: string
  }): Promise<PageResponse<FileLibraryItem>> {
    return request.get('/files', { params })
  },

  delete(id: string): Promise<ApiResponse<null>> {
    return request.delete(`/files/${id}`)
  },

  // 异步推送文件到设备，返回 task_id
  pushToDevice(
    id: string,
    deviceId: string,
    remotePath?: string
  ): Promise<ApiResponse<{ task_id: string; status: string; message: string }>> {
    return request.post(`/files/${id}/push`, {
      device_id: deviceId,
      remote_path: remotePath || appConfig.device.defaultPushPath,
    })
  },

  // 查询推送任务状态
  getPushTask(taskId: string): Promise<ApiResponse<PushTask>> {
    return request.get(`/files/push/tasks/${taskId}`)
  },

  // 列出推送任务
  listPushTasks(): Promise<ApiResponse<PushTask[]>> {
    return request.get('/files/push/tasks')
  },

  // 轮询推送任务状态直到完成
  async pollPushTask(taskId: string, onProgress?: (task: PushTask) => void, interval = appConfig.api.pollInterval, timeout = appConfig.api.pollTimeout): Promise<PushTask> {
    const startTime = Date.now()
    let cancelled = false
    const promise = new Promise<PushTask>((resolve, reject) => {
      const check = async () => {
        if (cancelled) return
        try {
          const resp = await fileLibraryApi.getPushTask(taskId)
          const task = resp.data
          if (onProgress) {
            onProgress(task)
          }
          if (task.status === 'success' || task.status === 'failed' || task.status === 'cancelled') {
            resolve(task)
            return
          }
          if (Date.now() - startTime > timeout) {
            reject(new Error('推送超时'))
            return
          }
          setTimeout(check, interval)
        } catch (err: any) {
          reject(err)
        }
      }
      check()
    }) as Promise<PushTask> & { cancel: () => void }
    promise.cancel = () => { cancelled = true }
    return promise
  },
}
