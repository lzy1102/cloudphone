import { ref, nextTick } from 'vue'

interface TourStep {
  target: string
  title: string
  content: string
  placement?: 'top' | 'bottom' | 'left' | 'right'
}

const STORAGE_KEY = 'cloudphone_tour_completed'

export function useOnboardingTour() {
  const active = ref(false)
  const currentStep = ref(0)

  const steps: TourStep[] = [
    {
      target: '.stream-card',
      title: '实时画面',
      content: '这里是设备的实时屏幕。你可以在上面进行点击、滑动、长按等操作。',
      placement: 'right',
    },
    {
      target: '.stream-actions',
      title: '快捷工具',
      content: '取色器可获取屏幕颜色值，截图按钮保存当前画面，全屏按钮展开画面。',
      placement: 'bottom',
    },
    {
      target: '.el-page-header .el-button-group',
      title: '设备控制',
      content: '启动/停止设备、重启、备份、推送文件等操作都在这里。',
      placement: 'bottom',
    },
    {
      target: '.info-card',
      title: '设备信息',
      content: '查看设备配置、状态、节点等详细信息。',
      placement: 'left',
    },
    {
      target: '.file-browser-card, .backup-card',
      title: '文件与备份',
      content: '浏览设备文件系统，管理备份快照。',
      placement: 'left',
    },
  ]

  function shouldShow(): boolean {
    return !localStorage.getItem(STORAGE_KEY)
  }

  function markCompleted() {
    localStorage.setItem(STORAGE_KEY, 'true')
  }

  async function startTour() {
    currentStep.value = 0
    active.value = true
    await nextTick()
    highlightStep(0)
  }

  function highlightStep(index: number) {
    document.querySelectorAll('.tour-highlight').forEach(el => {
      el.classList.remove('tour-highlight')
    })

    if (index >= steps.length) {
      finishTour()
      return
    }

    const target = document.querySelector(steps[index].target)
    if (target) {
      target.classList.add('tour-highlight')
      target.scrollIntoView({ behavior: 'smooth', block: 'center' })
    }
  }

  function nextStep() {
    currentStep.value++
    if (currentStep.value >= steps.length) {
      finishTour()
    } else {
      highlightStep(currentStep.value)
    }
  }

  function prevStep() {
    if (currentStep.value > 0) {
      currentStep.value--
      highlightStep(currentStep.value)
    }
  }

  function finishTour() {
    active.value = false
    markCompleted()
    document.querySelectorAll('.tour-highlight').forEach(el => {
      el.classList.remove('tour-highlight')
    })
  }

  function skipTour() {
    active.value = false
    markCompleted()
    document.querySelectorAll('.tour-highlight').forEach(el => {
      el.classList.remove('tour-highlight')
    })
  }

  return {
    active,
    currentStep,
    steps,
    shouldShow,
    startTour,
    nextStep,
    prevStep,
    finishTour,
    skipTour,
    highlightStep,
  }
}
