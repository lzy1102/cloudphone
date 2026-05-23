import axios, { AxiosInstance, AxiosRequestConfig, AxiosResponse, AxiosError } from 'axios'
import { ElMessage, ElMessageBox } from 'element-plus'
import NProgress from 'nprogress'
import Cookie from 'js-cookie'
import router from '@/router'
import { appConfig } from '@/config'

// 自定义 API 错误类型，携带后端返回的完整信息
interface ApiError extends Error {
  code?: number
  data?: any
}

const service: AxiosInstance = axios.create({
  baseURL: appConfig.api.baseURL,
  timeout: appConfig.api.timeout,
  headers: {
    'Content-Type': 'application/json',
  },
})

// 请求拦截器
service.interceptors.request.use(
  (config) => {
    NProgress.start()

    if (config.data instanceof FormData) {
      delete config.headers['Content-Type']
    }

    const token = Cookie.get(appConfig.cookie.tokenName)
    if (token) {
      config.headers.Authorization = `Bearer ${token}`
    }

    config.headers['X-Request-ID'] = generateRequestId()

    return config
  },
  (error) => {
    NProgress.done()
    return Promise.reject(error)
  }
)

// 响应拦截器
service.interceptors.response.use(
  (response: AxiosResponse) => {
    NProgress.done()

    const { data } = response

    // 业务错误处理 - 将后端错误信息附加到 Error 对象
    if (data.code && data.code !== 0) {
      const error = new Error(data.message || '请求失败') as ApiError
      error.code = data.code
      error.data = data
      return Promise.reject(error)
    }

    return data
  },
  (error: AxiosError) => {
    NProgress.done()

    const { response } = error

    if (response) {
      const responseData = response.data as any
      const detailMessage = responseData?.message || responseData?.error || ''

      switch (response.status) {
        case 401:
          // 未授权，跳转登录
          Cookie.remove(appConfig.cookie.tokenName)
          ElMessageBox.confirm('登录已过期，请重新登录', '提示', {
            confirmButtonText: '重新登录',
            cancelButtonText: '取消',
            type: 'warning',
          }).then(() => {
            router.push('/login')
          })
          break
        case 403:
          error.message = detailMessage || '没有权限访问'
          break
        case 404:
          error.message = detailMessage || '资源不存在'
          break
        case 409:
          error.message = detailMessage || '操作冲突'
          break
        case 422:
          error.message = detailMessage || '请求参数错误'
          break
        case 500:
          error.message = detailMessage || '服务器内部错误'
          break
        default:
          error.message = detailMessage || `请求失败 (HTTP ${response.status})`
      }
    } else if (error.code === 'ECONNABORTED') {
      error.message = '请求超时，请检查网络连接'
    } else {
      error.message = '网络错误，请检查网络连接'
    }

    return Promise.reject(error)
  }
)

// 生成请求 ID
function generateRequestId(): string {
  return `${Date.now()}-${Math.random().toString(36).substr(2, 9)}`
}

// 封装请求方法
export interface ApiResponse<T = any> {
  code: number
  message: string
  data: T
}

export interface PageResponse<T = any> {
  list: T[]
  items: T[]  // alias for list
  total: number
  page: number
  page_size: number
}

export const request = {
  get<T = any>(url: string, config?: AxiosRequestConfig): Promise<ApiResponse<T>> {
    return service.get(url, config)
  },

  post<T = any>(url: string, data?: any, config?: AxiosRequestConfig): Promise<ApiResponse<T>> {
    return service.post(url, data, config)
  },

  put<T = any>(url: string, data?: any, config?: AxiosRequestConfig): Promise<ApiResponse<T>> {
    return service.put(url, data, config)
  },

  delete<T = any>(url: string, config?: AxiosRequestConfig): Promise<ApiResponse<T>> {
    return service.delete(url, config)
  },

  patch<T = any>(url: string, data?: any, config?: AxiosRequestConfig): Promise<ApiResponse<T>> {
    return service.patch(url, data, config)
  },
}

export default service
