/**
 * 通知相关 API
 */
import { request, ApiResponse } from './request'

export interface Notification {
  id: string
  user_id?: string
  device_id?: string
  type: string
  title: string
  content: string
  priority: number
  is_read: boolean
  data?: Record<string, unknown>
  created_at: string
}

export interface NotificationListResponse {
  items: Notification[]
  total: number
  page: number
  page_size: number
}

export const notificationApi = {
  // 获取通知列表
  list(params?: {
    page?: number
    page_size?: number
    type?: string
    is_read?: boolean
  }): Promise<ApiResponse<NotificationListResponse>> {
    return request.get('/notifications', { params })
  },

  // 标记通知已读（批量）
  markAsRead(ids: string[]): Promise<ApiResponse<void>> {
    return request.post('/notifications/read', { ids })
  },

  // 标记所有通知已读
  markAllAsRead(): Promise<ApiResponse<void>> {
    return request.post('/notifications/read-all')
  },

  // 删除通知
  delete(id: string): Promise<ApiResponse<void>> {
    return request.delete(`/notifications/${id}`)
  },

  // 获取未读数量
  getUnreadCount(): Promise<ApiResponse<{ count: number }>> {
    return request.get('/notifications', { params: { page: 1, page_size: 1, is_read: false } })
  },
}
