import { request, ApiResponse } from './request'

export interface Proxy {
  id: string
  name: string
  type: 'http' | 'https' | 'socks5' | 'socks5h'
  host: string
  port: number
  username?: string
  password?: string
  url?: string
  dns?: string
  region?: string
  status: 'active' | 'inactive' | 'testing'
  latency?: number
  // 使用状态
  is_used: boolean
  device_id?: string
  device_name?: string
  created_at: string
  updated_at: string
}

export interface CreateProxyRequest {
  name: string
  type: 'http' | 'https' | 'socks5' | 'socks5h'
  host: string
  port: number
  username?: string
  password?: string
  url?: string
  dns?: string
  region?: string
}

export interface ImportProxiesRequest {
  proxies: CreateProxyRequest[]
}

export interface TestProxyResult {
  proxy_id: string
  success: boolean
  latency: number
  error?: string
  ip?: string
  country?: string
}

export const proxyApi = {
  // 获取代理列表
  list: () => request.get<Proxy[]>('/proxies'),

  // 获取单个代理
  get: (id: string) => request.get<Proxy>(`/proxies/${id}`),

  // 创建代理
  create: (data: CreateProxyRequest) => request.post<Proxy>('/proxies', data),

  // 批量导入代理
  import: (data: ImportProxiesRequest) => request.post('/proxies/import', data),

  // 更新代理
  update: (id: string, data: Partial<CreateProxyRequest>) =>
    request.put<Proxy>(`/proxies/${id}`, data),

  // 删除代理
  delete: (id: string) => request.delete(`/proxies/${id}`),

  // 测试代理
  test: (id: string) => request.post<TestProxyResult>(`/proxies/${id}/test`),

  // 批量测试代理
  batchTest: (ids: string[]) =>
    request.post<TestProxyResult[]>('/proxies/batch/test', { ids }),
}
