<template>
  <div
    class="color-picker-overlay"
    :class="{ active: active, 'region-selecting': picker.selectingRegion.value }"
    @click="picker.handleClick"
    @contextmenu="picker.handleContextMenu"
    @mousemove="picker.handleMouseMove"
    tabindex="0"
    @keydown="picker.handleKeyDown"
  >
    <img v-if="picker.screenshotUrl.value && active" ref="screenshotImgRef" :src="picker.screenshotUrl.value" class="screenshot-image" />

    <div v-if="picker.selectingRegion.value && picker.regionStart.value" class="region-preview" :style="picker.regionPreviewStyle.value"></div>
    <div v-if="picker.region.value" class="region-overlay" :style="regionOverlayStyle"></div>

    <div v-for="(pt, idx) in picker.pickedPoints.value" :key="'mark-'+idx" class="point-marker" :style="getPointMarkerStyle(pt)">
      <span class="marker-index">{{ idx + 1 }}</span>
    </div>

    <div v-if="picker.screenshotUrl.value && active" class="frozen-indicator">
      <span>截图取色</span>
      <el-button size="small" text type="primary" @click.stop="picker.recapture" style="pointer-events: auto">重新截图</el-button>
    </div>

    <div v-if="active && picker.screenshotUrl.value" class="picker-cursor" :style="picker.cursorStyle.value">
      <div class="cursor-crosshair"></div>
    </div>

    <div v-if="active && picker.magnifier.value.pixels.length > 0" class="magnifier-panel" :style="magnifierPosition">
      <div class="magnifier-grid">
        <div v-for="(row, ry) in picker.magnifier.value.pixels" :key="ry" class="magnifier-row">
          <div
            v-for="(hex, rx) in row"
            :key="rx"
            class="magnifier-cell"
            :class="{ center: isMagnifierCenter(ry, rx) }"
            :style="{ backgroundColor: '#' + hex }"
          ></div>
        </div>
      </div>
      <div class="magnifier-info">
        <span class="info-coord">({{ picker.cursorDeviceX.value }}, {{ picker.cursorDeviceY.value }})</span>
        <span class="info-color" :style="{ color: picker.cursorColor.value }">{{ picker.formatColor(picker.readPixelColor(picker.cursorDeviceX.value, picker.cursorDeviceY.value) || '') }}</span>
        <span class="info-rgb">R{{ picker.cursorRGB.value[0] }} G{{ picker.cursorRGB.value[1] }} B{{ picker.cursorRGB.value[2] }}</span>
      </div>
    </div>

    <div v-if="active && picker.screenshotUrl.value && !picker.selectingRegion.value" class="info-bar">
      <span>({{ picker.cursorDeviceX.value }}, {{ picker.cursorDeviceY.value }})</span>
      <span class="info-sep">|</span>
      <span :style="{ color: picker.cursorColor.value }">{{ picker.cursorColor.value }}</span>
      <span class="info-sep">|</span>
      <span>Ctrl+左键/右键/数字键/Enter 取色 · 方向键微调</span>
    </div>

    <div v-if="picker.selectingRegion.value" class="info-bar region-hint">
      <span>{{ !picker.regionStart.value ? '点击设置选区左上角' : '点击设置选区右下角 · Esc取消' }}</span>
    </div>

    <div v-if="picker.pickedPoints.value.length > 0" class="picked-points-panel"
      :style="{ left: picker.panelX.value + 'px', top: picker.panelY.value + 'px' }"
      @mousedown.stop="picker.startDrag">
      <div class="panel-header">
        <span class="drag-handle">⣿ 取色结果 ({{ picker.pickedPoints.value.length }})</span>
        <el-button size="small" text type="danger" @click.stop="picker.clearPoints">
          <el-icon><Delete /></el-icon>
        </el-button>
      </div>
      <div class="points-list">
        <div v-for="(pt, idx) in picker.pickedPoints.value" :key="idx" class="point-item">
          <div class="point-index">{{ idx + 1 }}</div>
          <div class="point-color" :style="{ backgroundColor: '#' + pt.hexColor }"></div>
          <div class="point-info">
            <span class="point-hex">{{ picker.formatColor(pt.hexColor) }}</span>
            <span class="point-pos">({{ pt.deviceX }}, {{ pt.deviceY }})</span>
            <span v-if="idx > 0" class="point-offset">dx={{ pt.dx }}, dy={{ pt.dy }}</span>
          </div>
          <el-button size="small" text type="danger" @click.stop="picker.removePoint(idx)">
            <el-icon><Close /></el-icon>
          </el-button>
        </div>
      </div>
      <div v-if="picker.pickedPoints.value.length >= 1" class="output-section">
        <div class="result-label">输出模式:</div>
        <el-radio-group v-model="picker.outputMode.value" size="small" class="output-mode-group">
          <el-radio-button label="cmpColorEx">cmpColorEx</el-radio-button>
          <el-radio-button label="findMultiColor">findMultiColor</el-radio-button>
          <el-radio-button label="custom">自定义</el-radio-button>
        </el-radio-group>

        <div class="result-label" style="margin-top: 8px">颜色格式:</div>
        <el-radio-group v-model="picker.colorFormat.value" size="small">
          <el-radio-button label="bgr">BBGGRR</el-radio-button>
          <el-radio-button label="0xbgr">0xBBGGRR</el-radio-button>
          <el-radio-button label="rgb">RRGGBB</el-radio-button>
          <el-radio-button label="0xrgb">0xRRGGBB</el-radio-button>
          <el-radio-button label="sharp">#RRGGBB</el-radio-button>
        </el-radio-group>

        <div class="result-label" style="margin-top: 8px">相似度:</div>
        <div class="sim-row">
          <el-slider v-model="picker.similarity.value" :min="0.5" :max="1" :step="0.01" :show-tooltip="false" style="flex:1" />
          <span class="sim-value">{{ picker.similarity.value }}</span>
        </div>

        <div v-if="picker.outputMode.value === 'cmpColorEx' && picker.pickedPoints.value.length >= 1" class="output-block">
          <div class="result-label">cmpColorEx 参数:</div>
          <el-input size="small" :model-value="picker.cmpColorExStr.value" readonly>
            <template #append>
              <el-button @click.stop="copyText(picker.cmpColorExStr.value)">复制</el-button>
            </template>
          </el-input>
          <div class="result-label" style="margin-top:6px">完整代码:</div>
          <el-input size="small" type="textarea" :rows="3" :model-value="picker.cmpColorExCode.value" readonly class="code-output" />
        </div>

        <div v-if="picker.outputMode.value === 'findMultiColor' && picker.pickedPoints.value.length >= 2" class="output-block">
          <div class="result-label">first_color:</div>
          <el-input size="small" :model-value="picker.firstColor.value" readonly>
            <template #append>
              <el-button @click.stop="copyText(picker.firstColor.value)">复制</el-button>
            </template>
          </el-input>
          <div class="result-label">offset_colors:</div>
          <el-input size="small" :model-value="picker.offsetColors.value" readonly>
            <template #append>
              <el-button @click.stop="copyText(picker.offsetColors.value)">复制</el-button>
            </template>
          </el-input>
          <div class="result-label" style="margin-top:6px">完整代码:</div>
          <el-input size="small" type="textarea" :rows="8" :model-value="picker.findMultiColorCode.value" readonly class="code-output" />
        </div>

        <div v-if="picker.outputMode.value === 'custom'" class="output-block">
          <div class="result-label">自定义模板:</div>
          <el-input size="small" v-model="picker.customTemplate.value" placeholder="cmpColorEx(&quot;{points}&quot;,{sim})" />
          <div class="template-hint">可用: {points} {first_x} {first_y} {first_color} {sim} {region} {count}</div>
          <div class="result-label" style="margin-top:6px">输出结果:</div>
          <el-input size="small" type="textarea" :rows="3" :model-value="picker.customOutput.value" readonly class="code-output" />
        </div>
      </div>
      <div class="region-section">
        <div class="result-label">搜索区域:</div>
        <div v-if="picker.region.value" class="region-info">
          <span>({{ picker.region.value.x1 }}, {{ picker.region.value.y1 }}) - ({{ picker.region.value.x2 }}, {{ picker.region.value.y2 }})</span>
          <el-button size="small" text type="danger" @click.stop="picker.clearRegion">清除</el-button>
        </div>
        <el-button v-else size="small" @click.stop="picker.startRegionSelect()">框选区域</el-button>
      </div>
      <div v-if="picker.pickedPoints.value.length >= 2" class="test-section">
        <el-button size="small" type="primary" @click.stop="picker.testFindColor" :loading="picker.testing.value">
          测试找色
        </el-button>
        <el-tag v-if="picker.testResult.value !== null" :type="picker.testResult.value ? 'success' : 'danger'" size="small">
          {{ picker.testResult.value ? '找到' : '未找到' }}
        </el-tag>
      </div>
      <div class="code-actions">
        <el-button size="small" @click.stop="copyText(picker.generatedCode.value)">复制代码</el-button>
        <el-button size="small" type="success" @click.stop="saveAsScript">保存为脚本</el-button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'
import { Delete, Close } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import { useColorPicker, type PickedPoint } from '@/composables/useColorPicker'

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

const screenshotImgRef = ref<HTMLImageElement>()

const picker = useColorPicker({
  deviceId: () => props.deviceId,
  deviceWidth: () => props.deviceWidth,
  deviceHeight: () => props.deviceHeight,
  active: () => props.active,
  screenshotImgRef: () => screenshotImgRef.value,
})

const magnifierPosition = computed(() => {
  const x = picker.cursorX.value + 30
  const y = picker.cursorY.value - 60
  const overlay = document.querySelector('.color-picker-overlay') as HTMLElement
  if (!overlay) return { left: `${x}px`, top: `${y}px` }
  const rect = overlay.getBoundingClientRect()
  const panelW = picker.magnifierGridSize * picker.magnifierPixelSize + 8
  const panelH = picker.magnifierGridSize * picker.magnifierPixelSize + 50
  const finalX = x + panelW > rect.width ? picker.cursorX.value - panelW - 10 : x
  const finalY = y < 0 ? picker.cursorY.value + 30 : y
  return { left: `${finalX}px`, top: `${finalY}px` }
})

function isMagnifierCenter(ry: number, rx: number): boolean {
  const half = Math.floor(picker.magnifierGridSize / 2)
  return ry === half && rx === half
}

function getPointMarkerStyle(pt: PickedPoint) {
  const imgRef = screenshotImgRef.value
  if (!imgRef) return { display: 'none' }

  const imgRect = imgRef.getBoundingClientRect()
  const contentRect = (() => {
    const naturalW = imgRef.naturalWidth || props.deviceWidth
    const naturalH = imgRef.naturalHeight || props.deviceHeight
    const elRatio = imgRect.width / imgRect.height
    const contentRatio = naturalW / naturalH
    let contentW: number, contentH: number
    if (contentRatio > elRatio) {
      contentW = imgRect.width
      contentH = imgRect.width / contentRatio
    } else {
      contentH = imgRect.height
      contentW = imgRect.height * contentRatio
    }
    return { left: (imgRect.width - contentW) / 2, top: (imgRect.height - contentH) / 2, width: contentW, height: contentH }
  })()

  const relX = (pt.deviceX / props.deviceWidth) * contentRect.width + contentRect.left
  const relY = (pt.deviceY / props.deviceHeight) * contentRect.height + contentRect.top

  return { left: `${relX}px`, top: `${relY}px` }
}

const regionOverlayStyle = computed(() => {
  const r = picker.region.value
  if (!r || !screenshotImgRef.value) return { display: 'none' }
  const imgRef = screenshotImgRef.value
  const imgRect = imgRef.getBoundingClientRect()
  const naturalW = imgRef.naturalWidth || props.deviceWidth
  const naturalH = imgRef.naturalHeight || props.deviceHeight
  const elRatio = imgRect.width / imgRect.height
  const contentRatio = naturalW / naturalH
  let contentW: number, contentH: number
  if (contentRatio > elRatio) {
    contentW = imgRect.width
    contentH = imgRect.width / contentRatio
  } else {
    contentH = imgRect.height
    contentW = imgRect.height * contentRatio
  }
  const offsetX = (imgRect.width - contentW) / 2
  const offsetY = (imgRect.height - contentH) / 2
  const left = (r.x1 / props.deviceWidth) * contentW + offsetX
  const top = (r.y1 / props.deviceHeight) * contentH + offsetY
  const width = ((r.x2 - r.x1) / props.deviceWidth) * contentW
  const height = ((r.y2 - r.y1) / props.deviceHeight) * contentH
  return { left: `${left}px`, top: `${top}px`, width: `${width}px`, height: `${height}px` }
})

function copyText(text: string) {
  navigator.clipboard.writeText(text).then(() => {
    ElMessage.success('已复制')
  }).catch(() => {
    ElMessage.error('复制失败')
  })
}

function saveAsScript() {
  const first = picker.pickedPoints.value[0]
  const scriptName = `找色_${first.hexColor}`
  emit('save-script', {
    name: scriptName,
    language: picker.outputMode.value === 'findMultiColor' ? 'python' : 'lua',
    content: picker.generatedCode.value,
  })
  ElMessage.success('已触发保存脚本')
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
  outline: none;
}

.color-picker-overlay.active {
  pointer-events: auto;
  cursor: crosshair;
}

.color-picker-overlay.region-selecting {
  cursor: crosshair !important;
}

.screenshot-image {
  position: absolute;
  top: 0;
  left: 0;
  width: 100%;
  height: 100%;
  object-fit: contain;
  z-index: 5;
  pointer-events: none;
}

.frozen-indicator {
  position: absolute;
  top: 8px;
  left: 50%;
  transform: translateX(-50%);
  z-index: 13;
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 12px;
  background: rgba(0, 0, 0, 0.7);
  color: #fff;
  border-radius: 12px;
  font-size: 12px;
  white-space: nowrap;
  pointer-events: none;
}

.picker-cursor {
  position: absolute;
  transform: translate(-50%, -50%);
  pointer-events: none;
  z-index: 11;
}

.cursor-crosshair {
  width: 20px;
  height: 20px;
  position: relative;
}

.cursor-crosshair::before,
.cursor-crosshair::after {
  content: '';
  position: absolute;
  background: #fff;
  box-shadow: 0 0 0 1px rgba(0,0,0,0.6);
}

.cursor-crosshair::before {
  width: 1px;
  height: 20px;
  left: 50%;
  top: 0;
  transform: translateX(-50%);
}

.cursor-crosshair::after {
  width: 20px;
  height: 1px;
  top: 50%;
  left: 0;
  transform: translateY(-50%);
}

.point-marker {
  position: absolute;
  transform: translate(-50%, -50%);
  z-index: 8;
  pointer-events: none;
}

.marker-index {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: rgba(64, 158, 255, 0.9);
  color: #fff;
  font-size: 10px;
  font-weight: bold;
  box-shadow: 0 0 0 2px #fff, 0 0 4px rgba(0,0,0,0.4);
}

.magnifier-panel {
  position: absolute;
  z-index: 14;
  background: rgba(30, 30, 30, 0.95);
  border: 1px solid rgba(255, 255, 255, 0.2);
  border-radius: 6px;
  padding: 4px;
  pointer-events: none;
}

.magnifier-grid {
  display: grid;
}

.magnifier-row {
  display: flex;
}

.magnifier-cell {
  width: 12px;
  height: 12px;
  border: 1px solid rgba(255, 255, 255, 0.1);
  box-sizing: border-box;
}

.magnifier-cell.center {
  border: 2px solid #fff;
  box-shadow: 0 0 4px rgba(255, 255, 255, 0.5);
}

.magnifier-info {
  display: flex;
  gap: 6px;
  padding: 4px 2px 2px;
  font-size: 10px;
  color: rgba(255, 255, 255, 0.8);
  font-family: 'Consolas', 'Monaco', monospace;
  white-space: nowrap;
}

.info-bar {
  position: absolute;
  bottom: 0;
  left: 0;
  right: 0;
  z-index: 13;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 4px 10px;
  background: rgba(0, 0, 0, 0.7);
  color: rgba(255, 255, 255, 0.8);
  font-size: 11px;
  font-family: 'Consolas', 'Monaco', monospace;
  pointer-events: none;
}

.region-hint {
  justify-content: center;
  color: #409eff;
  font-weight: bold;
}

.info-sep {
  color: rgba(255, 255, 255, 0.3);
}

.region-preview {
  position: absolute;
  border: 2px dashed #409eff;
  background: rgba(64, 158, 255, 0.1);
  z-index: 7;
  pointer-events: none;
}

.region-overlay {
  position: absolute;
  border: 1px solid rgba(64, 158, 255, 0.8);
  background: rgba(64, 158, 255, 0.08);
  z-index: 6;
  pointer-events: none;
}

.picked-points-panel {
  position: absolute;
  width: 340px;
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
  gap: 6px;
  padding: 6px 12px;
  border-bottom: 1px solid #f5f5f5;
}

.point-item:last-child {
  border-bottom: none;
}

.point-index {
  width: 18px;
  height: 18px;
  border-radius: 50%;
  background: #409eff;
  color: #fff;
  font-size: 10px;
  font-weight: bold;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.point-color {
  width: 18px;
  height: 18px;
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
  font-family: 'Consolas', 'Monaco', monospace;
  color: #303133;
}

.point-pos {
  color: #909399;
  font-size: 11px;
}

.point-offset {
  color: #409eff;
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 11px;
}

.output-section {
  padding: 8px 12px;
  border-top: 1px solid #eee;
}

.output-mode-group {
  margin-bottom: 4px;
}

.result-label {
  font-size: 12px;
  color: #606266;
  margin: 4px 0 2px;
}

.sim-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.sim-value {
  font-family: 'Consolas', 'Monaco', monospace;
  font-size: 12px;
  color: #409eff;
  min-width: 32px;
}

.output-block {
  margin-top: 6px;
}

.template-hint {
  font-size: 10px;
  color: #909399;
  margin-top: 2px;
}

.region-section {
  padding: 8px 12px;
  border-top: 1px solid #eee;
}

.region-info {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 12px;
  font-family: 'Consolas', 'Monaco', monospace;
  color: #606266;
}

.test-section {
  padding: 8px 12px;
  border-top: 1px solid #eee;
  display: flex;
  align-items: center;
  gap: 8px;
}

.code-output :deep(.el-textarea__inner) {
  font-family: 'Consolas', 'Monaco', 'Courier New', monospace;
  font-size: 11px;
  line-height: 1.5;
}

.code-actions {
  display: flex;
  gap: 8px;
  padding: 8px 12px;
  border-top: 1px solid #eee;
}
</style>
