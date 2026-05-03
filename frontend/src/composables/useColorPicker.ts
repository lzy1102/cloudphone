import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { ElMessage } from 'element-plus'
import { deviceApi } from '@/api/device'
import { getObjectFitContentRect } from '@/utils/coords'

export interface PickedPoint {
  deviceX: number
  deviceY: number
  hexColor: string
  bgrColor: string
  r: number
  g: number
  b: number
  dx: number
  dy: number
}

export interface MagnifierData {
  pixels: string[][]
  centerX: number
  centerY: number
}

export interface RegionSelection {
  x1: number
  y1: number
  x2: number
  y2: number
}

export type ColorFormat = 'bgr' | '0xbgr' | 'rgb' | '0xrgb' | 'sharp'

export type OutputMode = 'cmpColorEx' | 'findMultiColor' | 'custom'

export interface ColorPickerOptions {
  deviceId: () => string
  deviceWidth: () => number
  deviceHeight: () => number
  active: () => boolean
  screenshotImgRef: () => HTMLImageElement | undefined
  overlaySelector?: () => HTMLElement | null
}

const MAGNIFIER_SIZE = 9
const MAGNIFIER_PIXEL_SIZE = 12

function rgbToBgr(hex: string): string {
  if (hex.length !== 6) return hex
  return hex.slice(4, 6) + hex.slice(2, 4) + hex.slice(0, 2)
}

export function useColorPicker(options: ColorPickerOptions) {
  const getDeviceId = options.deviceId
  const getDeviceWidth = options.deviceWidth
  const getDeviceHeight = options.deviceHeight
  const getActive = options.active
  const getScreenshotImgRef = options.screenshotImgRef
  const getOverlayEl = options.overlaySelector ?? (() => document.querySelector('.color-picker-overlay') as HTMLElement | null)

  const pickedPoints = ref<PickedPoint[]>([])
  const cursorX = ref(0)
  const cursorY = ref(0)
  const cursorDeviceX = ref(0)
  const cursorDeviceY = ref(0)
  const cursorColor = ref('#000000')
  const cursorRGB = ref<[number, number, number]>([0, 0, 0])
  const testing = ref(false)
  const testResult = ref<boolean | null>(null)
  const colorFormat = ref<ColorFormat>('bgr')
  const outputMode = ref<OutputMode>('cmpColorEx')
  const customTemplate = ref('{points}')
  const similarity = ref(0.9)

  const screenshotCanvas = ref<HTMLCanvasElement | null>(null)
  const screenshotUrl = ref('')

  const magnifier = ref<MagnifierData>({ pixels: [], centerX: 0, centerY: 0 })

  const selectingRegion = ref(false)
  const regionStart = ref<{ screenX: number; screenY: number; deviceX: number; deviceY: number } | null>(null)
  const regionEnd = ref<{ screenX: number; screenY: number; deviceX: number; deviceY: number } | null>(null)
  const region = ref<RegionSelection | null>(null)
  const regionPreviewStyle = ref<Record<string, string>>({})

  const panelX = ref(8)
  const panelY = ref(8)
  const dragging = ref(false)
  const dragOffsetX = ref(0)
  const dragOffsetY = ref(0)

  const cursorStyle = computed(() => ({
    left: `${cursorX.value}px`,
    top: `${cursorY.value}px`,
  }))

  function formatColor(hex: string, fmt?: ColorFormat): string {
    const f = fmt ?? colorFormat.value
    const bgr = rgbToBgr(hex)
    switch (f) {
      case 'bgr': return bgr
      case '0xbgr': return `0x${bgr}`
      case 'rgb': return hex
      case '0xrgb': return `0x${hex}`
      case 'sharp': return `#${hex}`
      default: return bgr
    }
  }

  const firstColor = computed(() => {
    if (pickedPoints.value.length === 0) return ''
    return pickedPoints.value[0].hexColor
  })

  const firstColorBGR = computed(() => {
    if (pickedPoints.value.length === 0) return ''
    return pickedPoints.value[0].bgrColor
  })

  const offsetColors = computed(() => {
    if (pickedPoints.value.length < 2) return ''
    return pickedPoints.value
      .slice(1)
      .map((pt) => `${pt.dx}|${pt.dy}|${pt.hexColor}`)
      .join('|')
  })

  const cmpColorExStr = computed(() => {
    if (pickedPoints.value.length === 0) return ''
    return pickedPoints.value
      .map((pt) => `${pt.deviceX}|${pt.deviceY}|${pt.bgrColor}`)
      .join(',')
  })

  const cmpColorExCode = computed(() => {
    if (pickedPoints.value.length === 0) return ''
    const sim = similarity.value
    const regionStr = region.value
      ? `${region.value.x1},${region.value.y1},${region.value.x2},${region.value.y2}`
      : '0,0,0,0'
    return `cmpColorEx("${cmpColorExStr.value}",${sim})`
  })

  const findMultiColorCode = computed(() => {
    if (pickedPoints.value.length < 2) return ''
    const first = pickedPoints.value[0]
    const offsets = pickedPoints.value.slice(1)
    const offsetStr = offsets.map(pt => `${pt.dx}|${pt.dy}|${pt.hexColor}`).join('|')
    const regionStr = region.value ? `    region=[${region.value.x1}, ${region.value.y1}, ${region.value.x2}, ${region.value.y2}],\n` : ''

    return `# CloudPhone 多点找色脚本
# 首色位置: (${first.deviceX}, ${first.deviceY})
# 偏移颜色数: ${offsets.length}
${region.value ? `# 搜索区域: (${region.value.x1}, ${region.value.y1}) - (${region.value.x2}, ${region.value.y2})` : ''}

async def find_color_example():
    pos = await find_multi_color(
        "${first.hexColor}",
        "${offsetStr}",
${regionStr}        None,
        ${similarity.value}
    )
    if pos is not None:
        x, y = pos
        print(f"找到颜色，位置: ({x}, {y})")
        await tap(x, y)
    else:
        print("未找到颜色")

async def tap_color_example():
    await tap_multi_color(
        "${first.hexColor}",
        "${offsetStr}",
${regionStr}        None,
        ${similarity.value},
        timeout=10
    )`
  })

  const customOutput = computed(() => {
    if (pickedPoints.value.length === 0) return ''
    const tpl = customTemplate.value
    const pointsStr = pickedPoints.value
      .map((pt) => `${pt.deviceX}|${pt.deviceY}|${formatColor(pt.hexColor)}`)
      .join(',')
    const firstPt = pickedPoints.value[0]
    return tpl
      .replace(/\{points\}/g, pointsStr)
      .replace(/\{first_x\}/g, String(firstPt.deviceX))
      .replace(/\{first_y\}/g, String(firstPt.deviceY))
      .replace(/\{first_color\}/g, formatColor(firstPt.hexColor))
      .replace(/\{sim\}/g, String(similarity.value))
      .replace(/\{region\}/g, region.value ? `${region.value.x1},${region.value.y1},${region.value.x2},${region.value.y2}` : '0,0,0,0')
      .replace(/\{count\}/g, String(pickedPoints.value.length))
  })

  const generatedCode = computed(() => {
    switch (outputMode.value) {
      case 'cmpColorEx': return cmpColorExCode.value
      case 'findMultiColor': return findMultiColorCode.value
      case 'custom': return customOutput.value
      default: return cmpColorExCode.value
    }
  })

  function getDeviceCoords(e: MouseEvent) {
    const overlay = e.currentTarget as HTMLElement
    const overlayRect = overlay.getBoundingClientRect()
    const deviceWidth = getDeviceWidth()
    const deviceHeight = getDeviceHeight()

    let targetEl: HTMLElement | null = null
    let naturalW = deviceWidth
    let naturalH = deviceHeight

    const imgRef = getScreenshotImgRef()
    if (screenshotUrl.value && imgRef) {
      targetEl = imgRef
      naturalW = imgRef.naturalWidth || deviceWidth
      naturalH = imgRef.naturalHeight || deviceHeight
    } else {
      targetEl = overlay.parentElement?.querySelector('video, canvas') as HTMLElement | null
    }

    let contentX: number, contentY: number, contentW: number, contentH: number

    if (targetEl) {
      const targetRect = targetEl.getBoundingClientRect()
      const contentRect = getObjectFitContentRect(targetEl, naturalW, naturalH)
      contentX = e.clientX - targetRect.left - contentRect.left
      contentY = e.clientY - targetRect.top - contentRect.top
      contentW = contentRect.width
      contentH = contentRect.height
    } else {
      contentX = e.clientX - overlayRect.left
      contentY = e.clientY - overlayRect.top
      contentW = overlayRect.width
      contentH = overlayRect.height
    }

    if (contentW <= 0 || contentH <= 0) {
      return { deviceX: 0, deviceY: 0, relX: contentX, relY: contentY }
    }

    const clampedX = Math.max(0, Math.min(contentX, contentW))
    const clampedY = Math.max(0, Math.min(contentY, contentH))

    return {
      deviceX: Math.round((clampedX / contentW) * deviceWidth),
      deviceY: Math.round((clampedY / contentH) * deviceHeight),
      relX: clampedX,
      relY: clampedY,
    }
  }

  function captureFrame() {
    const overlay = getOverlayEl()
    const videoEl = overlay?.parentElement?.querySelector('video, canvas') as HTMLElement | null
    const deviceWidth = getDeviceWidth()
    const deviceHeight = getDeviceHeight()

    if (!videoEl) {
      ElMessage.error('未找到视频元素')
      return
    }

    const captureCanvas = document.createElement('canvas')
    const ctx = captureCanvas.getContext('2d')
    if (!ctx) return

    if (videoEl instanceof HTMLVideoElement) {
      if (videoEl.readyState < 2) {
        ElMessage.error('视频尚未加载，请稍后重试')
        return
      }
      captureCanvas.width = videoEl.videoWidth || deviceWidth
      captureCanvas.height = videoEl.videoHeight || deviceHeight
      ctx.drawImage(videoEl, 0, 0, captureCanvas.width, captureCanvas.height)
    } else if (videoEl instanceof HTMLCanvasElement) {
      if (videoEl.width <= 0 || videoEl.height <= 0) {
        ElMessage.error('视频画布尚未就绪，请稍后重试')
        return
      }
      captureCanvas.width = videoEl.width
      captureCanvas.height = videoEl.height
      ctx.drawImage(videoEl, 0, 0, captureCanvas.width, captureCanvas.height)
    }

    screenshotCanvas.value = captureCanvas
    screenshotUrl.value = captureCanvas.toDataURL('image/png')
  }

  function readPixelRGB(deviceX: number, deviceY: number): [number, number, number] | null {
    const canvas = screenshotCanvas.value
    if (!canvas) return null

    const ctx = canvas.getContext('2d')
    if (!ctx) return null

    const deviceWidth = getDeviceWidth()
    const deviceHeight = getDeviceHeight()

    const sx = Math.round(deviceX * canvas.width / deviceWidth)
    const sy = Math.round(deviceY * canvas.height / deviceHeight)

    const x = Math.max(0, Math.min(sx, canvas.width - 1))
    const y = Math.max(0, Math.min(sy, canvas.height - 1))

    const pixel = ctx.getImageData(x, y, 1, 1).data
    return [pixel[0], pixel[1], pixel[2]]
  }

  function readPixelColor(deviceX: number, deviceY: number): string | null {
    const rgb = readPixelRGB(deviceX, deviceY)
    if (!rgb) return null
    const [r, g, b] = rgb
    return ((1 << 24) + (r << 16) + (g << 8) + b).toString(16).slice(1).toUpperCase()
  }

  function updateMagnifier(deviceX: number, deviceY: number) {
    const canvas = screenshotCanvas.value
    if (!canvas) return

    const ctx = canvas.getContext('2d')
    if (!ctx) return

    const deviceWidth = getDeviceWidth()
    const deviceHeight = getDeviceHeight()

    const centerSx = Math.round(deviceX * canvas.width / deviceWidth)
    const centerSy = Math.round(deviceY * canvas.height / deviceHeight)

    const half = Math.floor(MAGNIFIER_SIZE / 2)
    const pixels: string[][] = []

    for (let dy = -half; dy <= half; dy++) {
      const row: string[] = []
      for (let dx = -half; dx <= half; dx++) {
        const px = Math.max(0, Math.min(centerSx + dx, canvas.width - 1))
        const py = Math.max(0, Math.min(centerSy + dy, canvas.height - 1))
        const pixel = ctx.getImageData(px, py, 1, 1).data
        const hex = ((1 << 24) + (pixel[0] << 16) + (pixel[1] << 8) + pixel[2]).toString(16).slice(1).toUpperCase()
        row.push(hex)
      }
      pixels.push(row)
    }

    magnifier.value = { pixels, centerX: deviceX, centerY: deviceY }
  }

  function recapture(e?: MouseEvent) {
    e?.stopPropagation()
    captureFrame()
  }

  function addPoint(deviceX: number, deviceY: number, hex: string) {
    const baseX = pickedPoints.value.length > 0 ? pickedPoints.value[0].deviceX : deviceX
    const baseY = pickedPoints.value.length > 0 ? pickedPoints.value[0].deviceY : deviceY

    const r = parseInt(hex.slice(0, 2), 16)
    const g = parseInt(hex.slice(2, 4), 16)
    const b = parseInt(hex.slice(4, 6), 16)
    const bgr = hex.slice(4, 6) + hex.slice(2, 4) + hex.slice(0, 2)

    pickedPoints.value.push({
      deviceX,
      deviceY,
      hexColor: hex,
      bgrColor: bgr,
      r, g, b,
      dx: deviceX - baseX,
      dy: deviceY - baseY,
    })

    testResult.value = null
  }

  function removePoint(idx: number) {
    pickedPoints.value.splice(idx, 1)
    if (idx === 0 && pickedPoints.value.length > 0) {
      const newBase = pickedPoints.value[0]
      pickedPoints.value.forEach((pt) => {
        pt.dx = pt.deviceX - newBase.deviceX
        pt.dy = pt.deviceY - newBase.deviceY
      })
    }
    testResult.value = null
  }

  function clearPoints() {
    pickedPoints.value = []
    testResult.value = null
  }

  function startRegionSelect() {
    selectingRegion.value = true
    regionStart.value = null
    regionEnd.value = null
    region.value = null
  }

  function cancelRegionSelect() {
    selectingRegion.value = false
    regionStart.value = null
    regionEnd.value = null
    regionPreviewStyle.value = {}
  }

  function confirmRegion() {
    if (regionStart.value && regionEnd.value) {
      const x1 = Math.min(regionStart.value.deviceX, regionEnd.value.deviceX)
      const y1 = Math.min(regionStart.value.deviceY, regionEnd.value.deviceY)
      const x2 = Math.max(regionStart.value.deviceX, regionEnd.value.deviceX)
      const y2 = Math.max(regionStart.value.deviceY, regionEnd.value.deviceY)
      region.value = { x1, y1, x2, y2 }
    }
    selectingRegion.value = false
    regionStart.value = null
    regionEnd.value = null
    regionPreviewStyle.value = {}
  }

  function clearRegion() {
    region.value = null
  }

  async function testFindColor() {
    if (pickedPoints.value.length < 1) return
    testing.value = true
    testResult.value = null
    try {
      if (outputMode.value === 'cmpColorEx') {
        const resp = await deviceApi.cmpColorEx(getDeviceId(), {
          color_str: cmpColorExStr.value,
          sim: similarity.value,
          ...(region.value ? { region: [region.value.x1, region.value.y1, region.value.x2, region.value.y2] } : {}),
          color_tolerance: 10,
        })
        const findData = resp.data
        testResult.value = findData?.found ?? false
      } else {
        if (pickedPoints.value.length < 2) return
        const resp = await deviceApi.findMultiColor(getDeviceId(), {
          first_color: firstColor.value,
          offset_colors: offsetColors.value,
          ...(region.value ? { region: [region.value.x1, region.value.y1, region.value.x2, region.value.y2] } : {}),
          threshold: similarity.value,
          color_tolerance: 10,
        })
        const findData = resp.data
        testResult.value = findData?.found ?? false
      }
    } catch {
      testResult.value = false
      ElMessage.error('找色测试失败')
    } finally {
      testing.value = false
    }
  }

  function pickAtCursor() {
    if (!screenshotCanvas.value) return
    const hex = readPixelColor(cursorDeviceX.value, cursorDeviceY.value)
    if (hex) {
      addPoint(cursorDeviceX.value, cursorDeviceY.value, hex)
    }
  }

  function handleMouseMove(e: MouseEvent) {
    if (!getActive()) return
    const overlay = e.currentTarget as HTMLElement
    const overlayRect = overlay.getBoundingClientRect()
    cursorX.value = e.clientX - overlayRect.left
    cursorY.value = e.clientY - overlayRect.top

    if (screenshotCanvas.value) {
      const { deviceX, deviceY } = getDeviceCoords(e)
      cursorDeviceX.value = deviceX
      cursorDeviceY.value = deviceY
      const hex = readPixelColor(deviceX, deviceY)
      if (hex) {
        cursorColor.value = '#' + hex
      }
      const rgb = readPixelRGB(deviceX, deviceY)
      if (rgb) {
        cursorRGB.value = rgb
      }
      updateMagnifier(deviceX, deviceY)

      if (selectingRegion.value && regionStart.value) {
        regionEnd.value = { screenX: cursorX.value, screenY: cursorY.value, deviceX, deviceY }
        updateRegionPreview()
      }
    }
  }

  function updateRegionPreview() {
    if (!regionStart.value || !regionEnd.value) {
      regionPreviewStyle.value = {}
      return
    }
    const left = Math.min(regionStart.value.screenX, regionEnd.value.screenX)
    const top = Math.min(regionStart.value.screenY, regionEnd.value.screenY)
    const width = Math.abs(regionEnd.value.screenX - regionStart.value.screenX)
    const height = Math.abs(regionEnd.value.screenY - regionStart.value.screenY)
    regionPreviewStyle.value = {
      left: `${left}px`,
      top: `${top}px`,
      width: `${width}px`,
      height: `${height}px`,
    }
  }

  function handleClick(e: MouseEvent) {
    if (!getActive()) return
    e.preventDefault()
    e.stopPropagation()

    if (!screenshotCanvas.value) {
      ElMessage.error('截图未就绪，请稍后重试')
      return
    }

    const { deviceX, deviceY } = getDeviceCoords(e)

    if (selectingRegion.value) {
      if (!regionStart.value) {
        regionStart.value = { screenX: cursorX.value, screenY: cursorY.value, deviceX, deviceY }
      } else {
        regionEnd.value = { screenX: cursorX.value, screenY: cursorY.value, deviceX, deviceY }
        confirmRegion()
      }
      return
    }

    if (e.ctrlKey || e.metaKey) {
      const hex = readPixelColor(deviceX, deviceY)
      if (hex) {
        addPoint(deviceX, deviceY, hex)
        return { x: deviceX, y: deviceY, hex }
      }
      return null
    }
  }

  function handleContextMenu(e: MouseEvent) {
    if (!getActive() || !screenshotCanvas.value) return
    e.preventDefault()
    e.stopPropagation()

    const { deviceX, deviceY } = getDeviceCoords(e)
    const hex = readPixelColor(deviceX, deviceY)
    if (hex) {
      addPoint(deviceX, deviceY, hex)
    }
  }

  function handleKeyDown(e: KeyboardEvent) {
    if (!getActive() || !screenshotCanvas.value) return

    const step = e.shiftKey ? 10 : 1
    const deviceWidth = getDeviceWidth()
    const deviceHeight = getDeviceHeight()

    if (['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight'].includes(e.key)) {
      e.preventDefault()
      if (e.key === 'ArrowUp') cursorDeviceY.value = Math.max(0, cursorDeviceY.value - step)
      if (e.key === 'ArrowDown') cursorDeviceY.value = Math.min(deviceHeight, cursorDeviceY.value + step)
      if (e.key === 'ArrowLeft') cursorDeviceX.value = Math.max(0, cursorDeviceX.value - step)
      if (e.key === 'ArrowRight') cursorDeviceX.value = Math.min(deviceWidth, cursorDeviceX.value + step)

      const hex = readPixelColor(cursorDeviceX.value, cursorDeviceY.value)
      if (hex) cursorColor.value = '#' + hex
      const rgb = readPixelRGB(cursorDeviceX.value, cursorDeviceY.value)
      if (rgb) cursorRGB.value = rgb
      updateMagnifier(cursorDeviceX.value, cursorDeviceY.value)
      return
    }

    if (e.key === 'Enter') {
      e.preventDefault()
      pickAtCursor()
      return
    }

    if (e.key >= '0' && e.key <= '9') {
      e.preventDefault()
      pickAtCursor()
      return
    }

    if (e.key === 'Escape') {
      if (selectingRegion.value) {
        cancelRegionSelect()
      }
      return
    }
  }

  function startDrag(e: MouseEvent) {
    const target = e.target as HTMLElement
    if (target.closest('.panel-header') && !target.closest('button') && !target.closest('.el-button')) {
      dragging.value = true
      const panel = target.closest('.picked-points-panel') as HTMLElement
      if (panel) {
        const rect = panel.getBoundingClientRect()
        dragOffsetX.value = e.clientX - rect.left
        dragOffsetY.value = e.clientY - rect.top
      }
      e.preventDefault()
    }
  }

  function onDrag(e: MouseEvent) {
    if (!dragging.value) return
    const overlay = getOverlayEl()
    if (!overlay) return
    const rect = overlay.getBoundingClientRect()
    let newX = e.clientX - rect.left - dragOffsetX.value
    let newY = e.clientY - rect.top - dragOffsetY.value
    newX = Math.max(0, Math.min(newX, rect.width - 260))
    newY = Math.max(0, Math.min(newY, rect.height - 100))
    panelX.value = newX
    panelY.value = newY
  }

  function stopDrag() {
    dragging.value = false
  }

  watch(() => getActive(), (newVal) => {
    if (newVal) {
      captureFrame()
    } else {
      screenshotCanvas.value = null
      screenshotUrl.value = ''
      cursorColor.value = '#000000'
      selectingRegion.value = false
      regionStart.value = null
      regionEnd.value = null
      regionPreviewStyle.value = {}
    }
  })

  onMounted(() => {
    window.addEventListener('mousemove', onDrag)
    window.addEventListener('mouseup', stopDrag)
  })

  onUnmounted(() => {
    window.removeEventListener('mousemove', onDrag)
    window.removeEventListener('mouseup', stopDrag)
  })

  return {
    pickedPoints,
    cursorX,
    cursorY,
    cursorDeviceX,
    cursorDeviceY,
    cursorColor,
    cursorRGB,
    cursorStyle,
    testing,
    testResult,
    colorFormat,
    outputMode,
    customTemplate,
    similarity,
    screenshotCanvas,
    screenshotUrl,
    magnifier,
    magnifierPixelSize: MAGNIFIER_PIXEL_SIZE,
    magnifierGridSize: MAGNIFIER_SIZE,
    panelX,
    panelY,
    selectingRegion,
    region,
    regionPreviewStyle,

    firstColor,
    firstColorBGR,
    offsetColors,
    cmpColorExStr,
    cmpColorExCode,
    findMultiColorCode,
    customOutput,
    generatedCode,
    formatColor,

    captureFrame,
    recapture,
    readPixelColor,
    readPixelRGB,
    getDeviceCoords,
    addPoint,
    removePoint,
    clearPoints,
    pickAtCursor,
    testFindColor,
    handleClick,
    handleContextMenu,
    handleMouseMove,
    handleKeyDown,
    startDrag,
    startRegionSelect,
    cancelRegionSelect,
    confirmRegion,
    clearRegion,
  }
}
