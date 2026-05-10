import { request, ApiResponse, PageResponse } from './request'
import { appConfig } from '@/config'

// 类型定义
export type DevicePlatform = 'android' | 'ios'

export interface Device {
  id: string
  device_id: string
  name: string
  status: DeviceStatus
  platform: DevicePlatform
  config: DeviceConfig
  group_id?: string
  tags: string[]
  agent_id: string
  last_active_at?: string
  created_at: string
  auto_start_error?: string
}

export type DeviceStatus = 'creating' | 'pending' | 'starting' | 'running' | 'stopping' | 'stopped' | 'error'

export interface DeviceConfig {
  cpu: number
  memory: number
  storage: number
  width: number
  height: number
  dpi: number
  fps: number
  android_version?: string
  ios_version?: string
}

export interface DeviceGroup {
  id: string
  name: string
  parent_id?: string
  created_at: string
}

export interface DeviceGroupTreeNode {
  id: string
  name: string
  parent_id?: string
  children?: DeviceGroupTreeNode[]
  device_count?: number
  created_at: string
}

export interface RecordingInfo {
  id: string
  device_id: string
  file_name: string
  file_size: number
  duration: number
  created_at: string
  url?: string
}

export interface DeviceFileInfo {
  name: string
  path: string
  is_dir: boolean
  size: number
  modified: string
  permissions?: string
}

export interface FileUploadResult {
  path: string
  size: number
  message: string
}

export interface DeviceMetrics {
  cpu_usage: number
  memory_usage: number
  network_in: number
  network_out: number
}

export interface StreamSession {
  session_id: string
  user_token: string
  agent_token: string
  stream_url: string
  user_ws_url: string
  agent_ws_url: string
  expires_at: number
}

export interface BatchStreamSessionsResponse {
  sessions: Record<string, StreamSession & {
    device_id: string
    name: string
    session_id: string
    user_token: string
    user_ws_url: string
    expires_at: number
  }>
  errors: Record<string, string>
}

export interface PickColorResult {
  success: boolean
  color: {
    hex: string
    rgb: [number, number, number]
    bgr: [number, number, number]
    x: number
    y: number
  }
}

export interface PickColorsResult {
  success: boolean
  data: {
    first_color: string
    offset_colors: string
    points: {
      x: number
      y: number
      hex: string
      rgb: [number, number, number]
      dx: number
      dy: number
    }[]
  }
}

export interface FindMultiColorResult {
  success: boolean
  found: boolean
  x?: number
  y?: number
  positions?: [number, number][]
}

export interface CreateDeviceRequest {
  name: string
  agent_id?: string
  group_id?: string
  template_id?: string
  config?: Partial<DeviceConfig>
  tags?: string[]
  auto_start?: boolean
}

export interface ListDevicesParams {
  page?: number
  page_size?: number
  platform?: DevicePlatform
  status?: DeviceStatus
  group_id?: string
  tag?: string
  search?: string
}

// API 方法
export const deviceApi = {
  // 列出设备
  list(params: ListDevicesParams): Promise<ApiResponse<PageResponse<Device>>> {
    return request.get('/devices', { params })
  },

  // 获取设备详情
  get(deviceId: string): Promise<ApiResponse<Device>> {
    return request.get(`/devices/${deviceId}`)
  },

  // 创建设备
  create(data: CreateDeviceRequest): Promise<ApiResponse<Device>> {
    return request.post('/devices', data)
  },

  // 更新设备
  update(deviceId: string, data: Partial<Device>): Promise<ApiResponse<null>> {
    return request.put(`/devices/${deviceId}`, data)
  },

  // 删除设备
  delete(deviceId: string): Promise<ApiResponse<null>> {
    return request.delete(`/devices/${deviceId}`)
  },

  // 启动设备
  start(deviceId: string): Promise<ApiResponse<null>> {
    return request.post(`/devices/${deviceId}/start`)
  },

  // 停止设备
  stop(deviceId: string): Promise<ApiResponse<null>> {
    return request.post(`/devices/${deviceId}/stop`)
  },

  // 重启设备
  restart(deviceId: string): Promise<ApiResponse<null>> {
    return request.post(`/devices/${deviceId}/restart`)
  },

  // 克隆设备
  clone(deviceId: string, name: string): Promise<ApiResponse<Device>> {
    return request.post(`/devices/${deviceId}/clone`, { name })
  },

  // 批量启动
  batchStart(ids: string[]): Promise<ApiResponse<null>> {
    return request.post('/devices/batch/start', { ids })
  },

  // 批量停止
  batchStop(ids: string[]): Promise<ApiResponse<null>> {
    return request.post('/devices/batch/stop', { ids })
  },

  // 批量删除
  batchDelete(ids: string[]): Promise<ApiResponse<null>> {
    return request.post('/devices/batch/delete', { ids })
  },

  // 批量重启
  batchRestart(ids: string[]): Promise<ApiResponse<null>> {
    return request.post('/devices/batch/restart', { ids })
  },

  // 截图
  capture(deviceId: string): Promise<ApiResponse<{ url: string }>> {
    return request.post(`/devices/${deviceId}/screenshot`)
  },

  // 批量截图
  batchCapture(ids: string[]): Promise<ApiResponse<Record<string, string>>> {
    return request.post('/devices/batch/capture', { ids })
  },

  // 获取设备指标
  getMetrics(deviceId: string): Promise<ApiResponse<DeviceMetrics>> {
    return request.get(`/devices/${deviceId}/metrics`)
  },

  // 获取截图
  getScreenshotUrl(deviceId: string): string {
    return `${appConfig.api.baseURL}/devices/${deviceId}/screenshot?t=${Date.now()}`
  },

  // 开始录制
  startRecording(deviceId: string): Promise<ApiResponse<null>> {
    return request.post(`/devices/${deviceId}/recording/start`)
  },

  // 停止录制
  stopRecording(deviceId: string): Promise<ApiResponse<{ url: string }>> {
    return request.post(`/devices/${deviceId}/recording/stop`)
  },

  // 获取录制列表
  getRecordings(deviceId: string): Promise<ApiResponse<RecordingInfo[]>> {
    return request.get(`/devices/${deviceId}/recordings`)
  },

  // 获取流会话 token
  getStreamSession(deviceId: string): Promise<ApiResponse<StreamSession>> {
    return request.get(`/devices/${deviceId}/stream-session`)
  },

  // 批量获取流会话 token
  getBatchStreamSessions(deviceIds: string[]): Promise<ApiResponse<BatchStreamSessionsResponse>> {
    return request.post('/devices/stream-sessions/batch', { device_ids: deviceIds })
  },

  // 释放设备会话（释放设备锁)
  releaseSession(deviceId: string, sessionId: string): Promise<ApiResponse<null>> {
    return request.post(`/devices/${deviceId}/release-session`, { session_id: sessionId })
  },

  // 刷新设备锁（续期，连接期间每 10 秒调用一次）
  refreshSession(deviceId: string, sessionId: string): Promise<ApiResponse<null>> {
    return request.post(`/devices/${deviceId}/refresh-session`, { session_id: sessionId })
  },

  // 批量控制设备
  batchControl(data: {
    device_ids: string[]
    control_type: 'touch' | 'swipe' | 'key' | 'text'
    x?: number
    y?: number
    x2?: number
    y2?: number
    duration?: number
    text?: string
    key_code?: number
    coord_system?: 'normalized' | 'pixel'
  }): Promise<ApiResponse<{
    results: Record<string, string>
    errors: Record<string, string>
  }>> {
    return request.post('/devices/batch/control', data)
  },

  // 列出文件
  listFiles(deviceId: string, dir: string): Promise<ApiResponse<DeviceFileInfo[]>> {
    return request.get(`/devices/${deviceId}/files`, { params: { dir } })
  },

  // 上传文件到设备
  uploadFileToDevice(deviceId: string, file: File, remotePath?: string): Promise<ApiResponse<FileUploadResult>> {
    const formData = new FormData()
    formData.append('file', file)
    if (remotePath) {
      formData.append('path', remotePath)
    }
    return request.post(`/devices/${deviceId}/files/upload`, formData, {
      timeout: appConfig.api.uploadTimeout,
    })
  },

  // 删除文件
  deleteFile(deviceId: string, path: string): Promise<ApiResponse<null>> {
    return request.delete(`/devices/${deviceId}/files`, { params: { path } })
  },

  // 取色 - 获取屏幕指定位置的像素颜色
  pickColor(deviceId: string, x: number, y: number): Promise<ApiResponse<PickColorResult>> {
    return request.post(`/devices/${deviceId}/pick-color`, { x, y })
  },

  // 多点取色 - 获取屏幕多个位置的像素颜色
  pickColors(deviceId: string, points: { x: number; y: number }[]): Promise<ApiResponse<PickColorsResult>> {
    return request.post(`/devices/${deviceId}/pick-colors`, { points })
  },

  // 多点找色 - 在屏幕中查找颜色组合
  findMultiColor(deviceId: string, data: {
    first_color: string
    offset_colors: string
    region?: number[]
    threshold?: number
    color_tolerance?: number
  }): Promise<ApiResponse<FindMultiColorResult>> {
    return request.post(`/devices/${deviceId}/find-multi-color`, data)
  },

  cmpColorEx(deviceId: string, data: {
    color_str: string
    sim?: number
    region?: number[]
    color_tolerance?: number
  }): Promise<ApiResponse<FindMultiColorResult>> {
    return request.post(`/devices/${deviceId}/cmp-color-ex`, data)
  },

  // 设置剪贴板
  setClipboard(deviceId: string, text: string, paste?: boolean): Promise<ApiResponse<null>> {
    return request.post(`/devices/${deviceId}/clipboard`, { text, paste: paste ?? false })
  },

  // 获取剪贴板
  getClipboard(deviceId: string): Promise<ApiResponse<null>> {
    return request.get(`/devices/${deviceId}/clipboard`)
  },

  // 旋转设备
  rotateDevice(deviceId: string): Promise<ApiResponse<null>> {
    return request.post(`/devices/${deviceId}/rotate`)
  },

  // 模拟定位
  mockLocation(deviceId: string, latitude: number, longitude: number): Promise<ApiResponse<null>> {
    return request.post(`/devices/${deviceId}/location`, { latitude, longitude })
  },
}

// 设备分组 API
export const deviceGroupApi = {
  // 列出分组
  list(): Promise<ApiResponse<DeviceGroup[]>> {
    return request.get('/device-groups')
  },

  // 获取分组树
  getTree(): Promise<ApiResponse<DeviceGroupTreeNode[]>> {
    return request.get('/device-groups/tree')
  },

  // 创建分组
  create(name: string, parentId?: string): Promise<ApiResponse<DeviceGroup>> {
    return request.post('/device-groups', { name, parent_id: parentId })
  },

  // 更新分组
  update(groupId: string, name: string): Promise<ApiResponse<null>> {
    return request.put(`/device-groups/${groupId}`, { name })
  },

  // 删除分组
  delete(groupId: string): Promise<ApiResponse<null>> {
    return request.delete(`/device-groups/${groupId}`)
  },

  // 获取分组设备
  getDevices(groupId: string): Promise<ApiResponse<Device[]>> {
    return request.get(`/device-groups/${groupId}/devices`)
  },
}

export default deviceApi
