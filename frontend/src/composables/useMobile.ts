import { ref, computed } from 'vue'

const MOBILE_BREAKPOINT = 768

function checkUserAgent(): boolean {
  if (typeof navigator === 'undefined') return false
  return /Android|webOS|iPhone|iPad|iPod|BlackBerry|IEMobile|Opera Mini/i.test(navigator.userAgent)
}

const isMobileUA = checkUserAgent()
const screenWidth = ref(window.innerWidth)
const isMobile = ref(screenWidth.value < MOBILE_BREAKPOINT || isMobileUA)

function updateSize() {
  screenWidth.value = window.innerWidth
  isMobile.value = screenWidth.value < MOBILE_BREAKPOINT || isMobileUA
}

let initialized = false

export function useMobile() {
  if (!initialized) {
    initialized = true
    updateSize()
    window.addEventListener('resize', updateSize)
  }

  const isTablet = computed(() => !isMobile.value && screenWidth.value >= 768 && screenWidth.value < 1024)
  const isDesktop = computed(() => !isMobile.value && screenWidth.value >= 1024)
  const isTouchDevice = computed(() => isMobileUA || 'ontouchstart' in window)

  return {
    isMobile,
    isTablet,
    isDesktop,
    isTouchDevice,
    isMobileUA,
    screenWidth,
  }
}
