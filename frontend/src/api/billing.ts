import { request, ApiResponse, PageResponse } from './request'

// 类型定义
export interface Balance {
  minutes: number
  total_purchased: number
  total_used: number
  total_gifted: number
  total_gifted_out: number
  // 扩展字段（兼容视图）
  balance?: number
  monthly_cost?: number
  monthly_usage?: number
}

export interface BillingSettings {
  auto_stop_on_empty?: boolean
  low_balance_alert?: boolean
  low_balance_threshold?: number
  auto_recharge?: boolean
  min_balance?: number
  auto_recharge_amount?: number
}

export interface Transaction {
  id: string
  user_id: string
  type: 'income' | 'expense'
  amount: number
  balance: number
  description: string
  related_type?: string
  created_at: string
}

export interface UsageStats {
  total_minutes: number
  daily_usage: DailyUsage[]
}

export interface DailyUsage {
  date: string
  usage: number
}

export interface BillingOverview {
  today_income: number
  today_expense: number
  month_income: number
  month_expense: number
  total_transactions: number
}

export interface ResellerBalance {
  own_balance: number
  sub_users_count: number
  sub_users_balance: number
  total_gifted: number
}

export interface QuotaPrice {
  type: string
  quantity: number
  cost_minutes: number
  description: string
}

export interface QuotaPurchaseRequest {
  type: string      // "storage", "backups", "devices"
  quantity: number  // 购买数量
}

export interface QuotaPurchaseResponse {
  quota_type: string
  added: number
  new_limit: number
  cost_minutes: number
}

export interface BillingSession {
  id: string
  user_id: string
  device_id: string
  start_time: string
  end_time?: string
  duration_minutes: number
  cost_minutes: number
  status: 'active' | 'completed' | 'interrupted'
}

export interface SubUser {
  id: string
  username: string
  email: string
  status: 'active' | 'suspended'
  balance_minutes: number
  created_at: string
}

export interface SubUserCreateResult {
  id: string
  username: string
  email: string
  message: string
}

// API 方法
export const billingApi = {
  // 获取余额
  getBalance(): Promise<ApiResponse<Balance>> {
    return request.get('/billing/balance')
  },

  // 获取设置
  getSettings(): Promise<ApiResponse<BillingSettings>> {
    return request.get('/billing/settings')
  },

  // 获取交易记录
  getTransactions(params: {
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PageResponse<Transaction>>> {
    return request.get('/billing/transactions', { params })
  },

  // 获取使用统计
  getUsage(startDate?: string, endDate?: string): Promise<ApiResponse<UsageStats>> {
    return request.get('/billing/usage', {
      params: { start_date: startDate, end_date: endDate },
    })
  },

  // 获取使用会话
  getSessions(params: {
    page?: number
    page_size?: number
  }): Promise<ApiResponse<PageResponse<BillingSession>>> {
    return request.get('/billing/sessions', { params })
  },

  // 更新计费设置
  updateSettings(data: BillingSettings): Promise<ApiResponse<null>> {
    return request.put('/billing/settings', data)
  },

  // 充值
  recharge(data: { amount: number; method: string }): Promise<ApiResponse<{ pay_url: string }>> {
    return request.post('/billing/recharge', data)
  },

  // 获取配额价格表
  getQuotaPrices(): Promise<ApiResponse<QuotaPrice[]>> {
    return request.get('/billing/quota/prices')
  },

  // 购买配额
  purchaseQuota(data: QuotaPurchaseRequest): Promise<ApiResponse<QuotaPurchaseResponse>> {
    return request.post('/billing/quota/purchase', data)
  },
}

// 代理商 API
export const resellerApi = {
  // 获取代理商余额
  getBalance(): Promise<ApiResponse<ResellerBalance>> {
    return request.get('/reseller/balance')
  },

  // 赠送时长
  giftBalance(userId: string, minutes: number): Promise<ApiResponse<null>> {
    return request.post(`/reseller/users/${userId}/gift`, { minutes })
  },

  // 获取子用户
  getSubUsers(): Promise<ApiResponse<SubUser[]>> {
    return request.get('/reseller/users')
  },

  // 创建子用户
  createSubUser(data: {
    username: string
    email: string
    password: string
  }): Promise<ApiResponse<SubUserCreateResult>> {
    return request.post('/reseller/users', data)
  },
}

// 管理员 API
export const adminBillingApi = {
  // 获取计费概览
  getOverview(): Promise<ApiResponse<BillingOverview>> {
    return request.get('/admin/billing/overview')
  },

  // 增加用户余额
  addBalance(userId: string, minutes: number, reason: string): Promise<ApiResponse<null>> {
    return request.post(`/admin/users/${userId}/balance`, { minutes, reason })
  },

  // 获取所有交易记录
  getTransactions(params: {
    page?: number
    page_size?: number
    user_id?: string
    type?: string
  }): Promise<ApiResponse<PageResponse<Transaction>>> {
    return request.get('/admin/billing/transactions', { params })
  },
}

export default billingApi
