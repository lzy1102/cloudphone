<template>
  <div class="color-picker-overlay" :class="{ active: active }" @click="handleClick" @mousemove="handleMouseMove">
    <div v-if="active" class="picker-cursor" :style="cursorStyle">
      <div class="cursor-ring"></div>
      <div class="cursor-color" :style="{ backgroundColor: cursorColor }"></div>
    </div>

    <div v-if="pickedPoints.length > 0" class="picked-points-panel"
      :style="{ left: panelX + 'px', top: panelY + 'px' }"
      @mousedown.stop="startDrag">
      <div class="panel-header">
        <span class="drag-handle">⣿ 取色结果</span>
        <el-button size="small" text type="danger" @click.stop="clearPoints">
          <el-icon><Delete /></el-icon>
        </el-button>
      </div>
      <div class="points-list">
        <div v-for="(pt, idx) in pickedPoints" :key="idx" class="point-item">
          <div class="point-color" :style="{ backgroundColor: pt.hexColor }"></div>
          <div class="point-info">
            <span class="point-hex">{{ pt.hexColor }}</span>
            <span class="point-pos">({{ pt.deviceX }}, {{ pt.deviceY }})</span>
            <span v-if="idx > 0" class="point-offset">dx={{ pt.dx }}, dy={{ pt.dy }}</span>
          </div>
          <el-button size="small" text type="danger" @click.stop="removePoint(idx)">
            <el-icon><Close /></el-icon>
          </el-button>
        </div>
      </div>
      <div v-if="pickedPoints.length >= 2" class="offset-result">
        <div class="result-label">first_color:</div>
        <el-input size="small" :model-value="firstColor" readonly>
          <template #append>
            <el-button @click.stop="copyText(firstColor)">复制</el-button>
          </template>
        </el-input>
        <div class="result-label">offset_colors:</div>
        <el-input size="small" :model-value="offsetColors" readonly>
          <template #append>
            <el-button @click.stop="copyText(offsetColors)">复制</el-button>
          </template>
        </el-input>
      </div>
      <div v-if="pickedPoints.length >= 2" class="test-section">
        <el-button size="small" type="primary" @click.stop="testFindColor" :loading="testing">
          测试找色
        </el-button>
        <el-tag v-if="testResult !== null" :type="testResult ? 'success' : 'danger'" size="small">
          {{ testResult ? '找到' : '未找到' }}
        </el-tag>
      </div>
      <!-- 生成代码区域 -->
      <div v-if="pickedPoints.length >= 2" class="code-gen-section">
        <div class="result-label">生成脚本代码:</div>
        <div class="code-tabs">
          <el-radio-group v-model="codeType" size="small">
            <el-radio-button label="python">Python</el-radio-button>
            <el-radio-button label="visual">可视化积木</el-radio-button>
          </el-radio-group>
        </div>
        <el-input
          size="small"
          type="textarea"
          :rows="6"
          :model-value="generatedCode"
          readonly
          class="code-output"
        />
        <div class="code-actions">
          <el-button size="small" @click.stop="copyText(generatedCode)">复制代码</el-button>
          <el-button size="small" type="success" @click.stop="saveAsScript">保存为脚本</el-button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed, onMounted, onUnmounted } from 'vue'
import { Delete, Close } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { deviceApi } from '@/api/device'
import { getObjectFitContentRect } from '@/utils/coords'

interface PickedPoint {
  deviceX: number
  deviceY: number
  hexColor: string
  dx: number
  dy: number
}

const props = defineProps<{
  active: boolean
  deviceId: string
  deviceWidth: number
  deviceHeight: number
}>()

const emit = defineEmits<{
  (e: 'pick', point: { x: number; y: number; hex: string }): void
  (e: 'save-script', data: { name: string; language: string; content: string }): void
}>()

const pickedPoints = ref<PickedPoint[]>([])
const cursorX = ref(0)
const cursorY = ref(0)
const cursorColor = ref('#000000')
const testing = ref(false)
const testResult = ref<boolean | null>(null)
const codeType = ref<'python' | 'visual'>('python')

const panelX = ref(8)
const panelY = ref(8)
const dragging = ref(false)
const dragOffsetX = ref(0)
const dragOffsetY = ref(0)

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
  const overlay = document.querySelector('.color-picker-overlay') as HTMLElement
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

onMounted(() => {
  window.addEventListener('mousemove', onDrag)
  window.addEventListener('mouseup', stopDrag)
})

onUnmounted(() => {
  window.removeEventListener('mousemove', onDrag)
  window.removeEventListener('mouseup', stopDrag)
})

const cursorStyle = computed(() => ({
  left: `${cursorX.value}px`,
  top: `${cursorY.value}px`,
}))

const firstColor = computed(() => {
  if (pickedPoints.value.length === 0) return ''
  return pickedPoints.value[0].hexColor
})

const offsetColors = computed(() => {
  if (pickedPoints.value.length < 2) return ''
  return pickedPoints.value
    .slice(1)
    .map((pt) => `${pt.dx}|${pt.dy}|${pt.hexColor}`)
    .join('|')
})

// 生成 Python 找色代码
const pythonCode = computed(() => {
  if (pickedPoints.value.length < 2) return ''
  const first = pickedPoints.value[0]
  const offsets = pickedPoints.value.slice(1)
  const offsetStr = offsets.map(pt => `${pt.dx}|${pt.dy}|${pt.hexColor.replace('#', '')}`).join('|')

  return `# CloudPhone 多点找色脚本
# 首色位置: (${first.deviceX}, ${first.deviceY})
# 偏移颜色数: ${offsets.length}

async def find_color_example():
    # 查找颜色，返回位置或 None
    pos = await find_multi_color(
        "${first.hexColor.replace('#', '')}",
        "${offsetStr}",
        None,
        0.9
    )
    if pos is not None:
        x, y = pos
        print(f"找到颜色，位置: ({x}, {y})")
        await tap(x, y)
    else:
        print("未找到颜色")

# 直接点击（如果找到）
async def tap_color_example():
    await tap_multi_color(
        "${first.hexColor.replace('#', '')}",
        "${offsetStr}",
        None,
        0.9,
        timeout=10
    )`
})

// 生成可视化积木 JSON
const visualCode = computed(() => {
  if (pickedPoints.value.length < 2) return ''
  const first = pickedPoints.value[0]
  const offsets = pickedPoints.value.slice(1)
  const offsetStr = offsets.map(pt => `${pt.dx}|${pt.dy}|${pt.hexColor.replace('#', '')}`).join('|')

  const blocks = [
    {
      type: 'find_multi_color',
      params: {
        first_color: first.hexColor.replace('#', ''),
        offset_colors: offsetStr,
        threshold: 0.9,
        color_tolerance: 10
      }
    },
    {
      type: 'tap_multi_color',
      params: {
        first_color: first.hexColor.replace('#', ''),
        offset_colors: offsetStr,
        threshold: 0.9,
        color_tolerance: 10,
        timeout: 10
      }
    }
  ]

  return JSON.stringify(blocks, null, 2)
})

const generatedCode = computed(() => {
  return codeType.value === 'python' ? pythonCode.value : visualCode.value
})

function getDeviceCoords(e: MouseEvent) {
  const overlay = e.currentTarget as HTMLElement
  const overlayRect = overlay.getBoundingClientRect()

  // 查找实际的视频元素 (video 或 canvas)
  const videoEl = overlay.parentElement?.querySelector('video, canvas') as HTMLElement | null

  let contentX: number, contentY: number, contentW: number, contentH: number

  if (videoEl) {
    const videoRect = videoEl.getBoundingClientRect()
    // 考虑 object-fit: contain 导致的黑边
    const contentRect = getObjectFitContentRect(videoEl, props.deviceWidth, props.deviceHeight)
    contentX = e.clientX - videoRect.left - contentRect.left
    contentY = e.clientY - videoRect.top - contentRect.top
    contentW = contentRect.width
    contentH = contentRect.height
  } else {
    // 回退：使用 overlay 本身
    contentX = e.clientX - overlayRect.left
    contentY = e.clientY - overlayRect.top
    contentW = overlayRect.width
    contentH = overlayRect.height
  }

  // 边界检查
  if (contentW <= 0 || contentH <= 0) {
    return { deviceX: 0, deviceY: 0, relX: contentX, relY: contentY }
  }

  // 将坐标限制在视频内容区域内
  const clampedX = Math.max(0, Math.min(contentX, contentW))
  const clampedY = Math.max(0, Math.min(contentY, contentH))

  return {
    deviceX: Math.round((clampedX / contentW) * props.deviceWidth),
    deviceY: Math.round((clampedY / contentH) * props.deviceHeight),
    relX: clampedX,
    relY: clampedY,
  }
}

function handleMouseMove(e: MouseEvent) {
  if (!props.active) return
  const overlay = e.currentTarget as HTMLElement
  const overlayRect = overlay.getBoundingClientRect()
  cursorX.value = e.clientX - overlayRect.left
  cursorY.value = e.clientY - overlayRect.top
}

async function handleClick(e: MouseEvent) {
  if (!props.active) return
  e.preventDefault()
  e.stopPropagation()

  const { deviceX, deviceY } = getDeviceCoords(e)

  try {
    const resp = await deviceApi.pickColor(props.deviceId, deviceX, deviceY)
    const colorData = resp.data?.color
    if (colorData?.hex) {
      const baseX = pickedPoints.value.length > 0 ? pickedPoints.value[0].deviceX : deviceX
      const baseY = pickedPoints.value.length > 0 ? pickedPoints.value[0].deviceY : deviceY

      pickedPoints.value.push({
        deviceX,
        deviceY,
        hexColor: `#${colorData.hex}`,
        dx: deviceX - baseX,
        dy: deviceY - baseY,
      })

      testResult.value = null
      emit('pick', { x: deviceX, y: deviceY, hex: colorData.hex })
    }
  } catch {
    ElMessage.error('取色失败')
  }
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

async function testFindColor() {
  if (!firstColor.value || !offsetColors.value) return
  testing.value = true
  testResult.value = null
  try {
    const resp = await deviceApi.findMultiColor(props.deviceId, {
      first_color: firstColor.value.replace('#', ''),
      offset_colors: offsetColors.value.replace(/#/g, ''),
      threshold: 0.9,
      color_tolerance: 10,
    })
    const findData = resp.data
    testResult.value = findData?.found ?? false
  } catch {
    testResult.value = false
    ElMessage.error('找色测试失败')
  } finally {
    testing.value = false
  }
}

function copyText(text: string) {
  navigator.clipboard.writeText(text).then(() => {
    ElMessage.success('已复制')
  }).catch(() => {
    ElMessage.error('复制失败')
  })
}

function saveAsScript() {
  const first = pickedPoints.value[0]
  const scriptName = `找色_${first.hexColor.replace('#', '')}`

  if (codeType.value === 'python') {
    emit('save-script', {
      name: scriptName,
      language: 'python',
      content: pythonCode.value,
    })
  } else {
    emit('save-script', {
      name: scriptName,
      language: 'visual',
      content: visualCode.value,
    })
  }
  ElMessage.success('已触发保存脚本，请填写名称后确认')
}
</script>

<style scoped>
.color-picker-overlay {
  position: absolute;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  z-index: 10;
  pointer-events: none;
}

.color-picker-overlay.active {
  pointer-events: auto;
  cursor: crosshair;
}

.picker-cursor {
  position: absolute;
  transform: translate(-50%, -50%);
  pointer-events: none;
  z-index: 11;
}

.cursor-ring {
  width: 24px;
  height: 24px;
  border: 2px solid #fff;
  border-radius: 50%;
  box-shadow: 0 0 0 1px rgba(0,0,0,0.5), 0 0 4px rgba(0,0,0,0.3);
}

.cursor-color {
  width: 16px;
  height: 16px;
  border-radius: 50%;
  margin: 2px auto;
  box-shadow: inset 0 0 0 1px rgba(0,0,0,0.2);
}

.picked-points-panel {
  position: absolute;
  width: 320px;
  max-height: 85%;
  background: rgba(255, 255, 255, 0.95);
  border-radius: 8px;
  box-shadow: 0 2px 12px rgba(0,0,0,0.15);
  overflow-y: auto;
  z-index: 12;
  pointer-events: auto;
  user-select: none;
}

.panel-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 8px 12px;
  border-bottom: 1px solid #eee;
  font-weight: bold;
  font-size: 13px;
  cursor: move;
}

.drag-handle {
  cursor: move;
  color: #909399;
  letter-spacing: 1px;
}

.points-list {
  padding: 4px 0;
}

.point-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 6px 12px;
  border-bottom: 1px solid #f5f5f5;
}

.point-item:last-child {
  border-bottom: none;
}

.point-color {
  width: 20px;
  height: 20px;
  border-radius: 4px;
  border: 1px solid rgba(0,0,0,0.15);
  flex-shrink: 0;
}

.point-info {
  flex: 1;
  display: flex;
  flex-direction: column;
  font-size: 12px;
  line-height: 1.4;
}

.point-hex {
  font-family: monospace;
  color: #303133;
}

.point-pos {
  color: #909399;
}

.point-offset {
  color: #409eff;
  font-family: monospace;
}

.offset-result {
  padding: 8px 12px;
  border-top: 1px solid #eee;
}

.result-label {
  font-size: 12px;
  color: #606266;
  margin: 4px 0 2px;
}

.test-section {
  padding: 8px 12px;
  border-top: 1px solid #eee;
  display: flex;
  align-items: center;
  gap: 8px;
}

.code-gen-section {
  padding: 8px 12px;
  border-top: 1px solid #eee;
}

.code-tabs {
  margin: 6px 0;
}

.code-output :deep(.el-textarea__inner) {
  font-family: 'Consolas', 'Monaco', 'Courier New', monospace;
  font-size: 11px;
  line-height: 1.5;
}

.code-actions {
  display: flex;
  gap: 8px;
  margin-top: 8px;
}
</style>
