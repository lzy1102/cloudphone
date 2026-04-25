<template>
  <div class="visual-script-editor">
    <div class="toolbar">
      <el-button-group>
        <el-button size="small" @click="addBlock('tap')">
          <el-icon><Pointer /></el-icon> 点击
        </el-button>
        <el-button size="small" @click="addBlock('swipe')">
          <el-icon><Rank /></el-icon> 滑动
        </el-button>
        <el-button size="small" @click="addBlock('wait')">
          <el-icon><Timer /></el-icon> 等待
        </el-button>
        <el-button size="small" @click="addBlock('text')">
          <el-icon><Edit /></el-icon> 输入
        </el-button>
        <el-button size="small" @click="addBlock('key')">
          <el-icon><Key /></el-icon> 按键
        </el-button>
        <el-button size="small" @click="addBlock('long_press')">
          <el-icon><CircleCheck /></el-icon> 长按
        </el-button>
        <el-button size="small" @click="addBlock('find_image')">
          <el-icon><Picture /></el-icon> 找图
        </el-button>
        <el-button size="small" @click="addBlock('tap_image')">
          <el-icon><Aim /></el-icon> 图点
        </el-button>
        <el-button size="small" @click="addBlock('find_multi_color')">
          <el-icon><MagicStick /></el-icon> 找色
        </el-button>
        <el-button size="small" @click="addBlock('tap_multi_color')">
          <el-icon><Aim /></el-icon> 色点
        </el-button>
      </el-button-group>
    </div>

    <div class="blocks-container">
      <div
        v-for="(block, index) in blocks"
        :key="index"
        class="block-item"
        :class="`block-${block.type}`"
      >
        <div class="block-header">
          <span class="block-type">{{ getBlockLabel(block.type) }}</span>
          <el-button-group>
            <el-button size="small" text @click="moveUp(index)" :disabled="index === 0">
              <el-icon><ArrowUp /></el-icon>
            </el-button>
            <el-button size="small" text @click="moveDown(index)" :disabled="index === blocks.length - 1">
              <el-icon><ArrowDown /></el-icon>
            </el-button>
            <el-button size="small" text type="danger" @click="removeBlock(index)">
              <el-icon><Delete /></el-icon>
            </el-button>
          </el-button-group>
        </div>

        <div class="block-params">
          <!-- tap / long_press -->
          <template v-if="block.type === 'tap' || block.type === 'long_press'">
            <el-form-item label="X">
              <el-input-number v-model="block.params.x" :min="0" :max="10000" />
            </el-form-item>
            <el-form-item label="Y">
              <el-input-number v-model="block.params.y" :min="0" :max="10000" />
            </el-form-item>
            <el-form-item v-if="block.type === 'long_press'" label="时长(ms)">
              <el-input-number v-model="block.params.duration" :min="100" :max="10000" :step="100" />
            </el-form-item>
          </template>

          <!-- swipe -->
          <template v-if="block.type === 'swipe'">
            <el-form-item label="起点X">
              <el-input-number v-model="block.params.start_x" :min="0" :max="10000" />
            </el-form-item>
            <el-form-item label="起点Y">
              <el-input-number v-model="block.params.start_y" :min="0" :max="10000" />
            </el-form-item>
            <el-form-item label="终点X">
              <el-input-number v-model="block.params.end_x" :min="0" :max="10000" />
            </el-form-item>
            <el-form-item label="终点Y">
              <el-input-number v-model="block.params.end_y" :min="0" :max="10000" />
            </el-form-item>
            <el-form-item label="时长(ms)">
              <el-input-number v-model="block.params.duration" :min="100" :max="5000" :step="100" />
            </el-form-item>
          </template>

          <!-- wait -->
          <template v-if="block.type === 'wait'">
            <el-form-item label="等待(ms)">
              <el-input-number v-model="block.params.duration" :min="0" :max="60000" :step="100" />
            </el-form-item>
          </template>

          <!-- text -->
          <template v-if="block.type === 'text'">
            <el-form-item label="文本">
              <el-input v-model="block.params.text" placeholder="输入文本内容" />
            </el-form-item>
          </template>

          <!-- key -->
          <template v-if="block.type === 'key'">
            <el-form-item label="按键码">
              <el-input-number v-model="block.params.keycode" :min="0" :max="300" />
            </el-form-item>
          </template>

          <!-- find_image / tap_image -->
          <template v-if="block.type === 'find_image' || block.type === 'tap_image'">
            <el-form-item label="图片Base64">
              <el-input
                v-model="block.params.template"
                type="textarea"
                :rows="3"
                placeholder="图片的Base64编码"
              />
            </el-form-item>
            <el-form-item label="相似度">
              <el-slider v-model="block.params.threshold" :min="0.5" :max="1" :step="0.05" show-stops />
            </el-form-item>
            <el-form-item v-if="block.type === 'tap_image'" label="超时(s)">
              <el-input-number v-model="block.params.timeout" :min="1" :max="60" />
            </el-form-item>
          </template>

          <!-- find_multi_color / tap_multi_color -->
          <template v-if="block.type === 'find_multi_color' || block.type === 'tap_multi_color'">
            <el-form-item label="首色" class="full-width">
              <el-input v-model="block.params.first_color" placeholder="如 ffffff (不含#)">
                <template #prefix>
                  <div class="color-preview" :style="{ backgroundColor: '#' + block.params.first_color }"></div>
                </template>
              </el-input>
            </el-form-item>
            <el-form-item label="偏移颜色" class="full-width">
              <el-input
                v-model="block.params.offset_colors"
                type="textarea"
                :rows="2"
                placeholder="dx1|dy1|color1|dx2|dy2|color2 如 -7|-15|a7a8a8"
              />
            </el-form-item>
            <el-form-item label="匹配阈值">
              <el-slider v-model="block.params.threshold" :min="0.5" :max="1" :step="0.05" />
            </el-form-item>
            <el-form-item label="颜色容差">
              <el-input-number v-model="block.params.color_tolerance" :min="0" :max="50" />
            </el-form-item>
            <el-form-item v-if="block.type === 'tap_multi_color'" label="超时(s)">
              <el-input-number v-model="block.params.timeout" :min="1" :max="60" />
            </el-form-item>
          </template>
        </div>
      </div>

      <el-empty v-if="blocks.length === 0" description="点击上方按钮添加动作" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import {
  Pointer, Rank, Timer, Edit, Key, CircleCheck,
  Picture, Aim, ArrowUp, ArrowDown, Delete, MagicStick
} from '@element-plus/icons-vue'

interface Block {
  type: string
  params: Record<string, any>
}

const props = defineProps<{
  modelValue: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
}>()

const blocks = ref<Block[]>([])

watch(() => props.modelValue, (val) => {
  try {
    const parsed = JSON.parse(val || '[]')
    if (Array.isArray(parsed)) {
      blocks.value = parsed
    }
  } catch {
    blocks.value = []
  }
}, { immediate: true })

watch(blocks, (val) => {
  emit('update:modelValue', JSON.stringify(val, null, 2))
}, { deep: true })

function addBlock(type: string) {
  const defaultParams: Record<string, any> = {
    tap: { x: 500, y: 500 },
    swipe: { start_x: 500, start_y: 800, end_x: 500, end_y: 400, duration: 300 },
    wait: { duration: 1000 },
    text: { text: '' },
    key: { keycode: 4 },
    long_press: { x: 500, y: 500, duration: 500 },
    find_image: { template: '', threshold: 0.8 },
    tap_image: { template: '', threshold: 0.8, timeout: 10 },
    find_multi_color: { first_color: '', offset_colors: '', threshold: 0.9, color_tolerance: 10 },
    tap_multi_color: { first_color: '', offset_colors: '', threshold: 0.9, color_tolerance: 10, timeout: 10 },
  }
  blocks.value.push({
    type,
    params: { ...defaultParams[type] },
  })
}

function removeBlock(index: number) {
  blocks.value.splice(index, 1)
}

function moveUp(index: number) {
  if (index > 0) {
    const temp = blocks.value[index]
    blocks.value[index] = blocks.value[index - 1]
    blocks.value[index - 1] = temp
  }
}

function moveDown(index: number) {
  if (index < blocks.value.length - 1) {
    const temp = blocks.value[index]
    blocks.value[index] = blocks.value[index + 1]
    blocks.value[index + 1] = temp
  }
}

function getBlockLabel(type: string): string {
  const labels: Record<string, string> = {
    tap: '点击',
    swipe: '滑动',
    wait: '等待',
    text: '输入文本',
    key: '按键',
    long_press: '长按',
    find_image: '查找图片',
    tap_image: '点击图片',
    find_multi_color: '多点找色',
    tap_multi_color: '找色点击',
  }
  return labels[type] || type
}
</script>

<style scoped>
.visual-script-editor {
  border: 1px solid #dcdfe6;
  border-radius: 4px;
  padding: 12px;
  background: #f5f7fa;
}

.toolbar {
  margin-bottom: 12px;
  padding-bottom: 12px;
  border-bottom: 1px solid #e4e7ed;
}

.blocks-container {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 400px;
  overflow-y: auto;
}

.block-item {
  background: white;
  border-radius: 4px;
  padding: 12px;
  border-left: 4px solid #409eff;
}

.block-tap { border-left-color: #409eff; }
.block-swipe { border-left-color: #67c23a; }
.block-wait { border-left-color: #e6a23c; }
.block-text { border-left-color: #f56c6c; }
.block-key { border-left-color: #909399; }
.block-long_press { border-left-color: #8e44ad; }
.block-find_image { border-left-color: #16a085; }
.block-tap_image { border-left-color: #d35400; }
.block-find_multi_color { border-left-color: #e91e63; }
.block-tap_multi_color { border-left-color: #ff5722; }

.block-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.block-type {
  font-weight: bold;
  font-size: 14px;
}

.block-params {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(150px, 1fr));
  gap: 8px;
}

.block-params :deep(.el-form-item) {
  margin-bottom: 0;
}

.block-params :deep(.el-form-item__label) {
  font-size: 12px;
  padding-right: 8px;
}

.block-params :deep(.full-width) {
  grid-column: 1 / -1;
}

.color-preview {
  width: 16px;
  height: 16px;
  border-radius: 3px;
  border: 1px solid rgba(0,0,0,0.15);
}
</style>
