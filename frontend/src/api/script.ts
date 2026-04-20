import { request } from './request'

export type ScriptLanguage = 'visual' | 'python' | 'javascript' | 'lua'

export interface Script {
  id: string
  user_id: string
  name: string
  language: ScriptLanguage
  description: string
  content: string
  created_at: string
  updated_at: string
}

export interface CreateScriptRequest {
  name: string
  language: ScriptLanguage
  description?: string
  content: string
}

export interface UpdateScriptRequest {
  name?: string
  language?: ScriptLanguage
  description?: string
  content?: string
}

export type TaskStatus = 'pending' | 'running' | 'completed' | 'failed' | 'cancelled'

export interface AutomationTask {
  id: string
  user_id: string
  device_id: string
  script_id: string
  status: TaskStatus
  result?: string
  error?: string
  started_at?: string
  completed_at?: string
  created_at: string
}

export interface CreateTaskRequest {
  script_id: string
  device_id: string
}

export interface Schedule {
  id: string
  user_id: string
  device_id: string
  name: string
  type: string
  cron: string
  script_id: string
  enabled: boolean
  last_run_at?: string
  next_run_at?: string
  created_at: string
  updated_at: string
}

export interface CreateScheduleRequest {
  name: string
  type: string
  cron: string
  script_id: string
  device_id: string
}

export interface UpdateScheduleRequest {
  name?: string
  type?: string
  cron?: string
  script_id?: string
  device_id?: string
}

export const scriptApi = {
  list: () => request.get<Script[]>('/scripts'),
  get: (id: string) => request.get<Script>(`/scripts/${id}`),
  create: (data: CreateScriptRequest) => request.post<Script>('/scripts', data),
  update: (id: string, data: UpdateScriptRequest) => request.put<void>(`/scripts/${id}`, data),
  delete: (id: string) => request.delete<void>(`/scripts/${id}`),
}

export const taskApi = {
  list: () => request.get<AutomationTask[]>('/automation/tasks'),
  get: (id: string) => request.get<AutomationTask>(`/automation/tasks/${id}`),
  create: (data: CreateTaskRequest) => request.post<AutomationTask>('/automation/tasks', data),
  cancel: (id: string) => request.post<void>(`/automation/tasks/${id}/cancel`),
  retry: (id: string) => request.post<void>(`/automation/tasks/${id}/retry`),
}

export const scheduleApi = {
  list: () => request.get<Schedule[]>('/automation/schedules'),
  get: (id: string) => request.get<Schedule>(`/automation/schedules/${id}`),
  create: (data: CreateScheduleRequest) => request.post<Schedule>('/automation/schedules', data),
  update: (id: string, data: UpdateScheduleRequest) => request.put<void>(`/automation/schedules/${id}`, data),
  delete: (id: string) => request.delete<void>(`/automation/schedules/${id}`),
  trigger: (id: string) => request.post<void>(`/automation/schedules/${id}/trigger`),
  pause: (id: string) => request.post<void>(`/automation/schedules/${id}/pause`),
  resume: (id: string) => request.post<void>(`/automation/schedules/${id}/resume`),
}
