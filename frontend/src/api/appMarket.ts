import { request, ApiResponse, PageResponse } from './request'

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

  installApp(appId: string, deviceId: string): Promise<ApiResponse<null>> {
    return request.post(`/apps/${appId}/install`, { device_id: deviceId })
  },

  batchInstallApps(appIds: string[], deviceIds: string[]): Promise<ApiResponse<null>> {
    return request.post('/apps/batch/install', { app_ids: appIds, device_ids: deviceIds })
  },

  getInstalledApps(deviceId: string): Promise<ApiResponse<AppInfo[]>> {
    return request.get('/apps/installed', { params: { device_id: deviceId } })
  },

  uninstallApp(appId: string, deviceId: string): Promise<ApiResponse<null>> {
    return request.delete(`/apps/installed/${appId}`, { data: { device_id: deviceId } })
  },

  uploadApp(formData: FormData): Promise<ApiResponse<AppInfo>> {
    return request.post('/apps/upload', formData)
  },

  searchApps(keyword: string): Promise<ApiResponse<AppInfo[]>> {
    return request.get('/apps/search', { params: { keyword } })
  },
}
