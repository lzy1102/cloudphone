export function getStatusText(status: string): string {
  const map: Record<string, string> = {
    running: '运行中',
    stopped: '已停止',
    starting: '启动中',
    stopping: '停止中',
    creating: '创建中',
    deleting: '删除中',
    error: '错误',
    paused: '已暂停',
    offline: '离线',
    pending: '等待中',
  }
  return map[status] || status
}

export function getStatusType(status: string): '' | 'success' | 'warning' | 'danger' | 'info' {
  const map: Record<string, '' | 'success' | 'warning' | 'danger' | 'info'> = {
    running: 'success',
    stopped: 'info',
    starting: 'warning',
    stopping: 'warning',
    creating: 'warning',
    deleting: 'danger',
    error: 'danger',
    paused: 'warning',
    offline: 'info',
    pending: 'warning',
  }
  return map[status] || 'info'
}
