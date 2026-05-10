import { request, ApiResponse } from './request'

export interface Agent {
  id: string
  agent_id: string
  name: string
  host: string
  port: number
  ip_address?: string
  status: 'online' | 'offline'
  max_devices: number
  device_count: number
  running_count: number
  version: string
  last_heartbeat: string
  labels?: Record<string, any>
  resources?: AgentResources
  created_at: string
  updated_at: string
}

export interface AgentResources {
  cpu_cores: number
  memory_mb: number
  used_cpu: number
  used_memory: number
  cpu_percent?: number
  memory_percent?: number
  disk_percent?: number
}

export interface AgentStats {
  total_agents: number
  online_agents: number
  offline_agents: number
}

export const agentApi = {
  list(status?: string): Promise<ApiResponse<Agent[]>> {
    const params: Record<string, string> = {}
    if (status) params.status = status
    return request.get('/agents', { params })
  },

  get(agentId: string): Promise<ApiResponse<Agent>> {
    return request.get(`/agents/${agentId}`)
  },

  stats(): Promise<ApiResponse<AgentStats>> {
    return request.get('/agents/stats')
  },
}
