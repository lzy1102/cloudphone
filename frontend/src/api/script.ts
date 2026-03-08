/**
 * 脚本和自动化任务 API
 */
import { request } from './request'



// 脚本类型
export type ScriptType = 'click' | 'swipe' | 'input' | 'python'

// 脚本
export interface Script {
  id: string
  name: string
  type: ScriptType
  description: string
  content: string
  created_at: string
  updated_at: string
}

// 创建脚本请求
export interface CreateScriptRequest {
  name: string
  type: ScriptType
  description?: string
  content: string
}

// 更新脚本请求
export interface UpdateScriptRequest {
  name?: string
  type?: ScriptType
  description?: string
  content?: string
}

// 定时任务
export interface Schedule {
  id: string
  name: string
  script_id: string
  script_name: string
  cron: string
  status: 'active' | 'paused'
  devices: string[]
  last_run?: string
  next_run?: string
  created_at: string
}

// 创建定时任务请求
export interface CreateScheduleRequest {
  name: string
  script_id: string
  cron: string
  devices: string[]
}

// 任务执行历史
export interface TaskHistory {
  id: string
  script_id: string
  script_name: string
  device_id: string
  device_name: string
  status: 'pending' | 'running' | 'success' | 'failed'
  duration?: number
  error_message?: string
  created_at: string
  completed_at?: string
}

// 运行脚本请求
export interface RunScriptRequest {
  script_id: string
  devices: string[]
  mode: 'parallel' | 'sequential'
}

// 运行脚本响应
export interface RunScriptResponse {
  task_ids: string[]
}

// 脚本 API
export const scriptApi = {
  // 脚本管理
  list: () => request.get<Script[]>('/scripts'),

  get: (id: string) => request.get<Script>(`/scripts/${id}`),

  create: (data: CreateScriptRequest) => request.post<Script>('/scripts', data),

  update: (id: string, data: UpdateScriptRequest) => request.put<Script>(`/scripts/${id}`, data),

  delete: (id: string) => request.delete<void>(`/scripts/${id}`),

  // 运行脚本
  run: (data: RunScriptRequest) => request.post<RunScriptResponse>('/scripts/run', data),
}

// 定时任务 API
export const scheduleApi = {
  list: () => request.get<Schedule[]>('/schedules'),

  get: (id: string) => request.get<Schedule>(`/schedules/${id}`),

  create: (data: CreateScheduleRequest) => request.post<Schedule>('/schedules', data),

  update: (id: string, data: Partial<CreateScheduleRequest>) => request.put<Schedule>(`/schedules/${id}`, data),

  delete: (id: string) => request.delete<void>(`/schedules/${id}`),

  toggle: (id: string) => request.post<Schedule>(`/schedules/${id}/toggle`),
}

// 任务历史 API
export const taskApi = {
  history: (params?: { script_id?: string; device_id?: string; limit?: number }) =>
    request.get<TaskHistory[]>('/tasks/history', { params }),

  get: (id: string) => request.get<TaskHistory>(`/tasks/${id}`),

  cancel: (id: string) => request.post<void>(`/tasks/${id}/cancel`),
}
