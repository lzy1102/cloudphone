import { request, ApiResponse, PageResponse } from './request'
import { appConfig } from '@/config'

export interface AppInfo {
  id: string
  name: string
  package_name: string
  icon?: string
  category: string
  version: string
  size: number
  description: string
  download_url?: string
}

export interface AppCategory {
  id: string
  name: string
  icon?: string
  count: number
}

export interface InstallTask {
  id: string
  user_id: string
  app_id: string
  app_name: string
  device_id: string
  status: 'pending' | 'running' | 'success' | 'failed' | 'cancelled'
  progress: number
  message: string
  result?: {
    installed: string[]
    failed: string[]
  }
  error?: string
  created_at: string
  started_at?: string
  completed_at?: string
}

export interface InstallResult {
  installed: string[]
  failed: string[]
}

export const appMarketApi = {
  getCategories(): Promise<ApiResponse<AppCategory[]>> {
    return request.get('/apps/categories')
  },

  listApps(params: {
    category?: string
    keyword?: string
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PageResponse<AppInfo>>> {
    return request.get('/apps', { params })
  },

  getApp(appId: string): Promise<ApiResponse<AppInfo>> {
    return request.get(`/apps/${appId}`)
  },

  // 异步安装，返回 task_id
  installApp(appId: string, deviceId: string): Promise<ApiResponse<{ task_id: string; status: string; message: string }>> {
    return request.post(`/apps/${appId}/install`, { device_id: deviceId })
  },

  // 查询安装任务状态
  getInstallTask(taskId: string): Promise<ApiResponse<InstallTask>> {
    return request.get(`/apps/install/tasks/${taskId}`)
  },

  // 列出安装任务
  listInstallTasks(): Promise<ApiResponse<InstallTask[]>> {
    return request.get('/apps/install/tasks')
  },

  // 轮询安装状态直到完成
  async pollInstallTask(taskId: string, onProgress?: (task: InstallTask) => void, interval = appConfig.api.pollInterval, timeout = appConfig.api.pollTimeout): Promise<InstallTask> {
    const startTime = Date.now()
    let cancelled = false
    const promise = new Promise<InstallTask>((resolve, reject) => {
      const check = async () => {
        if (cancelled) return
        try {
          const resp = await appMarketApi.getInstallTask(taskId)
          const task = resp.data
          if (onProgress) {
            onProgress(task)
          }
          if (task.status === 'success' || task.status === 'failed' || task.status === 'cancelled') {
            resolve(task)
            return
          }
          if (Date.now() - startTime > timeout) {
            reject(new Error('安装超时'))
            return
          }
          setTimeout(check, interval)
        } catch (err) {
          reject(err)
        }
      }
      check()
    }) as Promise<InstallTask> & { cancel: () => void }
    promise.cancel = () => { cancelled = true }
    return promise
  },

  batchInstallApps(appIds: string[], deviceIds: string[]): Promise<ApiResponse<Record<string, Record<string, string>>>> {
    return request.post('/apps/batch/install', { app_ids: appIds, device_ids: deviceIds })
  },

  getInstalledApps(deviceId: string): Promise<ApiResponse<string[]>> {
    return request.get('/apps/installed', { params: { device_id: deviceId } })
  },

  uninstallApp(packageName: string, deviceId: string): Promise<ApiResponse<null>> {
    return request.delete(`/apps/installed/${packageName}`, { data: { device_id: deviceId } })
  },

  uploadApp(formData: FormData): Promise<ApiResponse<AppInfo>> {
    return request.post('/apps/upload', formData, { timeout: appConfig.api.uploadTimeout })
  },

  updateAppCategory(appId: string, category: string): Promise<ApiResponse<null>> {
    return request.put(`/apps/${appId}/category`, { category })
  },

  deleteApp(appId: string): Promise<ApiResponse<null>> {
    return request.delete(`/apps/${appId}`)
  },

  searchApps(keyword: string): Promise<ApiResponse<AppInfo[]>> {
    return request.get('/apps/search', { params: { keyword } })
  },
}
