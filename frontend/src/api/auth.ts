import { request, ApiResponse } from './request'

// 类型定义
export interface LoginRequest {
  email: string
  password: string
  two_fa_code?: string
}

export interface RegisterRequest {
  username: string
  email: string
  password: string
  phone?: string
}

export interface LoginResponse {
  access_token: string
  refresh_token: string
  expires_in: number
  user: User
}

export interface User {
  id: string
  user_id: string
  username: string
  email: string
  phone?: string
  role: string
  status: string
  email_verified: boolean
  two_fa_enabled: boolean
  plan?: UserPlan
  quota?: UserQuota
  usage?: UserUsage
  balance?: UserBalance
  profile?: UserProfile
  // 直接访问的字段（从 profile 提升）
  avatar?: string
  nickname?: string
  bio?: string
  created_at: string
}

export interface UserPlan {
  plan_id: string
  name: string
  started_at: string
  expires_at: string
  is_trial: boolean
}

export interface UserQuota {
  max_devices: number
  max_running_devices: number
  max_backups: number
  max_backup_storage_gb: number
  max_proxies: number
  max_scripts: number
}

export interface UserUsage {
  devices: number
  running_devices: number
  backups: number
  backup_storage_gb: number
  proxies: number
  scripts: number
}

export interface UserBalance {
  minutes: number
  total_purchased: number
  total_used: number
  total_gifted: number
  total_gifted_out: number
  last_deduct_time: string
}

export interface UserProfile {
  avatar?: string
  nickname?: string
  company?: string
}

export interface Session {
  id: string
  device_name: string
  ip_address: string
  user_agent: string
  created_at: string
  last_used_at: string
}

// API 方法
export const authApi = {
  // 登录
  login(data: LoginRequest): Promise<ApiResponse<LoginResponse>> {
    return request.post('/auth/login', data)
  },

  // 注册
  register(data: RegisterRequest): Promise<ApiResponse<{ user_id: string }>> {
    return request.post('/auth/register', data)
  },

  // 登出
  logout(): Promise<ApiResponse<null>> {
    return request.post('/auth/logout')
  },

  // 获取当前用户
  getCurrentUser(): Promise<ApiResponse<User>> {
    return request.get('/users/me')
  },

  // 更新用户资料
  updateProfile(data: { nickname?: string; avatar?: string; bio?: string }): Promise<ApiResponse<User>> {
    return request.put('/users/me/profile', data)
  },

  // 获取会话列表
  getSessions(): Promise<ApiResponse<Session[]>> {
    return request.get('/auth/sessions')
  },

  // 删除会话
  deleteSession(sessionId: string): Promise<ApiResponse<null>> {
    return request.delete(`/auth/sessions/${sessionId}`)
  },

  // 登出所有设备
  logoutAll(): Promise<ApiResponse<null>> {
    return request.post('/auth/sessions/logout-all')
  },

  // 忘记密码
  forgotPassword(email: string): Promise<ApiResponse<null>> {
    return request.post('/auth/forgot-password', { email })
  },

  // 重置密码
  resetPassword(token: string, password: string): Promise<ApiResponse<null>> {
    return request.post('/auth/reset-password', { token, password })
  },

  // 验证邮箱
  verifyEmail(token: string): Promise<ApiResponse<null>> {
    return request.post('/auth/verify-email', { token })
  },

  // 启用 2FA
  enable2FA(): Promise<ApiResponse<{ secret: string }>> {
    return request.post('/auth/2fa/enable')
  },

  // 验证 2FA
  verify2FA(code: string): Promise<ApiResponse<null>> {
    return request.post('/auth/2fa/verify', { code })
  },

  // 禁用 2FA
  disable2FA(code: string): Promise<ApiResponse<null>> {
    return request.post('/auth/2fa/disable', { code })
  },
}

export default authApi
