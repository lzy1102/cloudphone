/**
 * 设置和通知相关 API
 */
import { request, ApiResponse } from './request'

// 通知设置
export interface NotificationSettings {
  email_enabled: boolean
  push_enabled: boolean
  device_notify: boolean
  billing_notify: boolean
  security_notify: boolean
}

// API Key
export interface APIKey {
  id: string
  name: string
  key: string
  permissions: string[]
  created_at: string
  last_used_at?: string
  expires_at?: string
}

// 创建 API Key 请求
export interface CreateAPIKeyRequest {
  name: string
  description?: string
  permissions?: string[]
  expires_in?: number
}

// 审计日志
export interface AuditLog {
  id: string
  action: string
  resource_type?: string
  resource_id?: string
  ip_address?: string
  status: string
  user_agent?: string
  error?: string
  created_at: string
}

// 用户配额
export interface UserQuotaInfo {
  max_devices: number
  max_running_devices: number
  max_storage_gb: number
  current_devices: number
  current_running: number
  current_storage_gb: number
}

// 登录记录
export interface LoginRecord {
  id: string
  login_at: string
  ip_address: string
  location?: string
  device?: string
  user_agent: string
  status: 'success' | 'failed'
  is_current?: boolean
}

// 活跃会话
export interface ActiveSession {
  id: string
  device_name?: string
  device_type: 'desktop' | 'mobile' | 'tablet'
  ip_address: string
  location?: string
  last_active: string
  is_current: boolean
}

// 文件信息
export interface FileItem {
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

// 设置 API
export const settingsApi = {
  // 获取通知设置
  getNotificationSettings(): Promise<ApiResponse<NotificationSettings>> {
    return request.get('/users/me/settings/notifications')
  },

  // 更新通知设置
  updateNotificationSettings(data: Partial<NotificationSettings>): Promise<ApiResponse<NotificationSettings>> {
    return request.put('/users/me/settings/notifications', data)
  },

  // 获取 API Keys
  getAPIKeys(): Promise<ApiResponse<APIKey[]>> {
    return request.get('/users/me/api-keys')
  },

  // 创建 API Key
  createAPIKey(data: CreateAPIKeyRequest): Promise<ApiResponse<{ key: APIKey }>> {
    return request.post('/users/me/api-keys', data)
  },

  // 删除 API Key
  deleteAPIKey(id: string): Promise<ApiResponse<void>> {
    return request.delete(`/users/me/api-keys/${id}`)
  },

  // 获取审计日志
  getAuditLogs(params?: { page?: number; page_size?: number; action?: string }): Promise<ApiResponse<{ items: AuditLog[]; total: number }>> {
    return request.get('/users/me/audit-logs', { params })
  },

  // 获取配额信息
  getQuota(): Promise<ApiResponse<UserQuotaInfo>> {
    return request.get('/users/me/quota')
  },

  // 修改密码
  changePassword(data: { old_password: string; new_password: string }): Promise<ApiResponse<void>> {
    return request.put('/users/me/password', data)
  },

  // 验证邮箱
  resendVerification(): Promise<ApiResponse<void>> {
    return request.post('/users/me/resend-verification')
  },

  // 获取登录历史
  getLoginHistory(params?: { page?: number; page_size?: number }): Promise<ApiResponse<{ items: LoginRecord[]; total: number }>> {
    return request.get('/users/me/login-history', { params })
  },

  // 清除登录历史
  clearLoginHistory(): Promise<ApiResponse<void>> {
    return request.delete('/users/me/login-history')
  },

  // 获取活跃会话
  getActiveSessions(): Promise<ApiResponse<ActiveSession[]>> {
    return request.get('/users/me/sessions')
  },

  // 终止会话
  terminateSession(sessionId: string): Promise<ApiResponse<void>> {
    return request.delete(`/users/me/sessions/${sessionId}`)
  },

  // 终止所有其他会话
  terminateAllSessions(): Promise<ApiResponse<void>> {
    return request.post('/users/me/sessions/terminate-all')
  },

  // 获取文件列表
  getFiles(params?: { page?: number; page_size?: number; type?: string; keyword?: string }): Promise<ApiResponse<{ items: FileItem[]; total: number }>> {
    return request.get('/files', { params })
  },

  // 上传文件
  uploadFile(formData: FormData): Promise<ApiResponse<FileItem>> {
    return request.post('/files', formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
    })
  },

  // 删除文件
  deleteFile(id: string): Promise<ApiResponse<void>> {
    return request.delete(`/files/${id}`)
  },

  // 批量删除文件
  batchDeleteFiles(ids: string[]): Promise<ApiResponse<void>> {
    return request.post('/files/batch-delete', { ids })
  },
}
