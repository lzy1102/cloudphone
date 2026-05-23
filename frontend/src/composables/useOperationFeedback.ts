import { ref, Ref } from 'vue'
import { ElMessage, ElLoading, ElMessageBox } from 'element-plus'
import { appConfig } from '@/config'

interface OperationState {
  loading: boolean
  progress: number
  status: 'idle' | 'pending' | 'success' | 'error'
  message: string
  error: string | null
  solution: string | null
}

export interface OperationOptions {
  title?: string
  successMessage?: string
  errorMessage?: string
  timeout?: number
  showProgress?: boolean
}

export function useOperationFeedback() {
  const operations: Ref<Map<string, OperationState>> = ref(new Map())
  const globalLoading = ref(false)
  const globalLoadingInstance = ref<any>(null)

  // 最大操作记录数（防止内存泄漏）
  const MAX_OPERATIONS = 50

  // 创建操作状态
  function createOperation(id: string): OperationState {
    // 超过上限时清理最旧的记录
    if (operations.value.size >= MAX_OPERATIONS) {
      const firstKey = operations.value.keys().next().value
      if (firstKey) operations.value.delete(firstKey)
    }

    const state: OperationState = {
      loading: false,
      progress: 0,
      status: 'idle',
      message: '',
      error: null,
      solution: null
    }
    operations.value.set(id, state)
    return state
  }

  // 获取操作状态
  function getOperation(id: string): OperationState | undefined {
    return operations.value.get(id)
  }

  // 开始操作
  function startOperation(id: string, message: string = '操作中...') {
    const state = getOperation(id) || createOperation(id)
    state.loading = true
    state.status = 'pending'
    state.message = message
    state.progress = 0
    state.error = null
    state.solution = null
  }

  // 更新操作进度
  function updateProgress(id: string, progress: number) {
    const state = getOperation(id)
    if (state) {
      state.progress = Math.max(0, Math.min(100, progress))
    }
  }

  // 完成操作
  function completeOperation(id: string, message: string = '操作成功') {
    const state = getOperation(id)
    if (state) {
      state.loading = false
      state.status = 'success'
      state.message = message
      state.progress = 100
    }
    
    // 显示成功消息
    ElMessage.success({
      message,
      duration: appConfig.feedback.successDuration
    })
  }

  // 操作失败
  function failOperation(id: string, error: any, message: string = '操作失败') {
    const state = getOperation(id)
    if (state) {
      state.loading = false
      state.status = 'error'
      // 优先使用后端返回的具体错误消息
      const specificMessage = error?.message || (typeof error === 'string' ? error : '未知错误')
      state.message = specificMessage !== message ? specificMessage : message
      state.error = specificMessage
      state.solution = getSolutionForError(specificMessage)
    }
    
    // 显示错误消息 - 使用后端具体消息，而非默认消息
    const displayMessage = state?.solution
      ? `${state?.message}\n${state.solution}`
      : (state?.message || message)
    ElMessage.error({
      message: displayMessage,
      duration: appConfig.feedback.errorDuration
    })
  }

  // 清除操作
  function clearOperation(id: string) {
    operations.value.delete(id)
  }

  // 显示全局加载
  function showGlobalLoading(message: string = '处理中...') {
    if (!globalLoading.value) {
      globalLoadingInstance.value = ElLoading.service({
        lock: true,
        text: message,
        background: 'rgba(0, 0, 0, 0.7)'
      })
      globalLoading.value = true
    }
  }

  // 隐藏全局加载
  function hideGlobalLoading() {
    if (globalLoading.value && globalLoadingInstance.value) {
      globalLoadingInstance.value.close()
      globalLoadingInstance.value = null
      globalLoading.value = false
    }
  }

  // 根据错误类型获取解决方案
  function getSolutionForError(error: any): string | null {
    if (!error) return null

    const errorMessage = typeof error === 'string' ? error : error.message || ''
    
    // 常见错误解决方案
    const errorSolutions: Record<string, string> = {
      '网络错误': '请检查网络连接后重试',
      '未授权': '请重新登录后重试',
      '资源不存在': '请确认操作对象是否存在',
      '服务器错误': '服务器暂时不可用，请稍后重试',
      '设备已在使用中': '该设备当前被其他用户使用，请稍后尝试',
      '设备启动失败': '请检查设备配置或联系管理员',
      '设备停止失败': '设备可能正在执行其他操作，请稍后重试',
      '设备删除失败': '设备可能有正在进行的任务，请先停止相关任务',
      '备份创建失败': '请确保设备处于运行状态且有足够存储空间',
      '已达上限': '请先停止其他设备或联系管理员提升配额',
      '余额不足': '请充值后重试',
      '配额已用尽': '请联系管理员提升配额',
    }

    // 匹配错误信息
    for (const [key, solution] of Object.entries(errorSolutions)) {
      if (errorMessage.includes(key)) {
        return solution
      }
    }

    return '请稍后重试或联系管理员'
  }

  // 执行带反馈的操作
  async function executeWithFeedback<T>(
    id: string,
    operation: () => Promise<T>,
    options: OperationOptions = {}
  ): Promise<T | null> {
    const {
      title = '操作',
      successMessage = `${title}成功`,
      errorMessage = `${title}失败`,
      timeout = appConfig.feedback.operationTimeout,
      showProgress = false
    } = options

    startOperation(id, `${title}中...`)
    
    // 确保在200ms内显示反馈
    const feedbackTimeout = setTimeout(() => {
      showGlobalLoading(`${title}中...`)
    }, appConfig.feedback.loadingDelay)

    try {
      // 设置操作超时
      const timeoutPromise = new Promise<never>((_, reject) => {
        setTimeout(() => reject(new Error('操作超时')), timeout)
      })

      const result = await Promise.race([operation(), timeoutPromise])
      
      clearTimeout(feedbackTimeout)
      hideGlobalLoading()
      completeOperation(id, successMessage)
      
      // 延迟清除操作状态
      setTimeout(() => clearOperation(id), appConfig.feedback.successClearDelay)
      
      return result
    } catch (error) {
      clearTimeout(feedbackTimeout)
      hideGlobalLoading()
      failOperation(id, error, errorMessage)
      
      // 延迟清除操作状态
      setTimeout(() => clearOperation(id), appConfig.feedback.errorClearDelay)
      
      return null
    }
  }

  return {
    operations,
    startOperation,
    updateProgress,
    completeOperation,
    failOperation,
    clearOperation,
    showGlobalLoading,
    hideGlobalLoading,
    executeWithFeedback
  }
}
