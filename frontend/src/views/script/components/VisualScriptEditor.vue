<template>
  <div class="visual-script-editor">
    <div class="toolbar">
      <div class="toolbar-group">
        <span class="toolbar-label">操作</span>
        <el-button size="small" @click="addBlock('tap')"><el-icon><Pointer /></el-icon> 点击</el-button>
        <el-button size="small" @click="addBlock('swipe')"><el-icon><Rank /></el-icon> 滑动</el-button>
        <el-button size="small" @click="addBlock('wait')"><el-icon><Timer /></el-icon> 等待</el-button>
        <el-button size="small" @click="addBlock('text')"><el-icon><Edit /></el-icon> 输入</el-button>
        <el-button size="small" @click="addBlock('key')"><el-icon><Key /></el-icon> 按键</el-button>
        <el-button size="small" @click="addBlock('long_press')"><el-icon><CircleCheck /></el-icon> 长按</el-button>
      </div>
      <div class="toolbar-group">
        <span class="toolbar-label">识别</span>
        <el-button size="small" @click="addBlock('find_image')"><el-icon><Picture /></el-icon> 找图</el-button>
        <el-button size="small" @click="addBlock('tap_image')"><el-icon><Aim /></el-icon> 图点</el-button>
        <el-button size="small" @click="addBlock('find_multi_color')"><el-icon><MagicStick /></el-icon> 找色</el-button>
        <el-button size="small" @click="addBlock('tap_multi_color')"><el-icon><Aim /></el-icon> 色点</el-button>
      </div>
      <div class="toolbar-group">
        <span class="toolbar-label">控制</span>
        <el-button size="small" type="warning" @click="addBlock('if_image')"><el-icon><PictureFilled /></el-icon> 如果找到图</el-button>
        <el-button size="small" type="warning" @click="addBlock('if_color')"><el-icon><MagicStick /></el-icon> 如果找到色</el-button>
        <el-button size="small" type="success" @click="addBlock('loop')"><el-icon><Refresh /></el-icon> 循环</el-button>
        <el-button size="small" type="info" @click="addBlock('loop_wait')"><el-icon><RefreshRight /></el-icon> 等待循环</el-button>
      </div>
      <div class="toolbar-group toolbar-right">
        <el-button size="small" type="primary" @click="exportPython"><el-icon><Download /></el-icon> 导出Python</el-button>
      </div>
    </div>

    <!-- Python 导出预览弹窗 -->
    <el-dialog v-model="exportDialogVisible" title="导出为 Python 脚本" width="700px" top="5vh">
      <div class="export-hint">
        导出的 Python 脚本可直接在"新建脚本 → Python"中使用，API 完全一致，无缝衔接。
      </div>
      <el-input
        v-model="exportedPython"
        type="textarea"
        :rows="20"
        readonly
        class="export-code"
      />
      <template #footer>
        <el-button @click="exportDialogVisible = false">关闭</el-button>
        <el-button type="primary" @click="copyPython">复制代码</el-button>
        <el-button type="success" @click="createAsPython">作为Python脚本创建</el-button>
      </template>
    </el-dialog>

    <div
      class="blocks-container"
      @dragover.prevent="onDragOver"
      @drop="onDrop"
    >
      <div
        v-for="(block, index) in blocks"
        :key="block._id"
        class="block-item"
        :class="[`block-${block.type}`, { 'block-container': isContainerBlock(block.type), 'drag-over': dragOverIndex === index }]"
        draggable="true"
        @dragstart="onDragStart(index, $event)"
        @dragenter.prevent="dragOverIndex = index"
        @dragleave="dragOverIndex = -1"
      >
        <div class="block-header">
          <div class="block-header-left">
            <el-icon class="drag-handle"><DCaret /></el-icon>
            <span class="block-type" :style="{ color: getBlockColor(block.type) }">{{ getBlockLabel(block.type) }}</span>
            <span v-if="isContainerBlock(block.type)" class="block-badge">{{ getContainerBadge(block) }}</span>
          </div>
          <el-button-group>
            <el-button size="small" text @click="moveUp(index)" :disabled="index === 0">
              <el-icon><ArrowUp /></el-icon>
            </el-button>
            <el-button size="small" text @click="moveDown(index)" :disabled="index === blocks.length - 1">
              <el-icon><ArrowDown /></el-icon>
            </el-button>
            <el-button size="small" text @click="duplicateBlock(index)">
              <el-icon><CopyDocument /></el-icon>
            </el-button>
            <el-button size="small" text type="danger" @click="removeBlock(index)">
              <el-icon><Delete /></el-icon>
            </el-button>
          </el-button-group>
        </div>

        <div class="block-params">
          <template v-if="block.type === 'tap' || block.type === 'long_press'">
            <el-form-item label="X"><el-input-number v-model="block.params.x" :min="0" :max="10000" /></el-form-item>
            <el-form-item label="Y"><el-input-number v-model="block.params.y" :min="0" :max="10000" /></el-form-item>
            <el-form-item v-if="block.type === 'long_press'" label="时长(ms)">
              <el-input-number v-model="block.params.duration" :min="100" :max="10000" :step="100" />
            </el-form-item>
          </template>

          <template v-if="block.type === 'swipe'">
            <el-form-item label="起点X"><el-input-number v-model="block.params.start_x" :min="0" :max="10000" /></el-form-item>
            <el-form-item label="起点Y"><el-input-number v-model="block.params.start_y" :min="0" :max="10000" /></el-form-item>
            <el-form-item label="终点X"><el-input-number v-model="block.params.end_x" :min="0" :max="10000" /></el-form-item>
            <el-form-item label="终点Y"><el-input-number v-model="block.params.end_y" :min="0" :max="10000" /></el-form-item>
            <el-form-item label="时长(ms)"><el-input-number v-model="block.params.duration" :min="100" :max="5000" :step="100" /></el-form-item>
          </template>

          <template v-if="block.type === 'wait'">
            <el-form-item label="等待(ms)"><el-input-number v-model="block.params.duration" :min="0" :max="60000" :step="100" /></el-form-item>
          </template>

          <template v-if="block.type === 'text'">
            <el-form-item label="文本" class="full-width"><el-input v-model="block.params.text" placeholder="输入文本内容" /></el-form-item>
          </template>

          <template v-if="block.type === 'key'">
            <el-form-item label="按键码"><el-input-number v-model="block.params.keycode" :min="0" :max="300" /></el-form-item>
          </template>

          <template v-if="block.type === 'find_image' || block.type === 'tap_image'">
            <el-form-item label="图片Base64" class="full-width">
              <el-input v-model="block.params.template" type="textarea" :rows="2" placeholder="图片的Base64编码" />
            </el-form-item>
            <el-form-item label="相似度"><el-slider v-model="block.params.threshold" :min="0.5" :max="1" :step="0.05" /></el-form-item>
            <el-form-item v-if="block.type === 'tap_image'" label="超时(s)"><el-input-number v-model="block.params.timeout" :min="1" :max="60" /></el-form-item>
          </template>

          <template v-if="block.type === 'find_multi_color' || block.type === 'tap_multi_color'">
            <el-form-item label="首色" class="full-width">
              <el-input v-model="block.params.first_color" placeholder="如 ffffff (不含#)">
                <template #prefix><div class="color-preview" :style="{ backgroundColor: '#' + block.params.first_color }"></div></template>
              </el-input>
            </el-form-item>
            <el-form-item label="偏移颜色" class="full-width">
              <el-input v-model="block.params.offset_colors" type="textarea" :rows="2" placeholder="dx1|dy1|color1|dx2|dy2|color2" />
            </el-form-item>
            <el-form-item label="匹配阈值"><el-slider v-model="block.params.threshold" :min="0.5" :max="1" :step="0.05" /></el-form-item>
            <el-form-item label="颜色容差"><el-input-number v-model="block.params.color_tolerance" :min="0" :max="50" /></el-form-item>
            <el-form-item v-if="block.type === 'tap_multi_color'" label="超时(s)"><el-input-number v-model="block.params.timeout" :min="1" :max="60" /></el-form-item>
          </template>

          <!-- if_image: 条件判断 - 找图 -->
          <template v-if="block.type === 'if_image'">
            <el-form-item label="图片Base64" class="full-width">
              <el-input v-model="block.params.template" type="textarea" :rows="2" placeholder="要查找的图片" />
            </el-form-item>
            <el-form-item label="相似度"><el-slider v-model="block.params.threshold" :min="0.5" :max="1" :step="0.05" /></el-form-item>
            <el-form-item label="超时(s)"><el-input-number v-model="block.params.timeout" :min="1" :max="30" /></el-form-item>
          </template>

          <!-- if_color: 条件判断 - 找色 -->
          <template v-if="block.type === 'if_color'">
            <el-form-item label="首色" class="full-width">
              <el-input v-model="block.params.first_color" placeholder="如 ffffff (不含#)">
                <template #prefix><div class="color-preview" :style="{ backgroundColor: '#' + block.params.first_color }"></div></template>
              </el-input>
            </el-form-item>
            <el-form-item label="偏移颜色" class="full-width">
              <el-input v-model="block.params.offset_colors" type="textarea" :rows="2" placeholder="dx1|dy1|color1|dx2|dy2|color2" />
            </el-form-item>
            <el-form-item label="匹配阈值"><el-slider v-model="block.params.threshold" :min="0.5" :max="1" :step="0.05" /></el-form-item>
            <el-form-item label="颜色容差"><el-input-number v-model="block.params.color_tolerance" :min="0" :max="50" /></el-form-item>
          </template>

          <!-- loop: 循环 -->
          <template v-if="block.type === 'loop'">
            <el-form-item label="循环类型">
              <el-select v-model="block.params.loop_type">
                <el-option label="固定次数" value="count" />
                <el-option label="找图退出" value="until_image" />
                <el-option label="找色退出" value="until_color" />
              </el-select>
            </el-form-item>
            <el-form-item v-if="block.params.loop_type === 'count'" label="次数">
              <el-input-number v-model="block.params.count" :min="1" :max="10000" />
            </el-form-item>
            <el-form-item label="间隔(ms)"><el-input-number v-model="block.params.interval" :min="0" :max="60000" :step="100" /></el-form-item>
            <el-form-item v-if="block.params.loop_type === 'until_image'" label="图片Base64" class="full-width">
              <el-input v-model="block.params.template" type="textarea" :rows="2" placeholder="找到此图则退出循环" />
            </el-form-item>
            <el-form-item v-if="block.params.loop_type === 'until_image'" label="相似度">
              <el-slider v-model="block.params.threshold" :min="0.5" :max="1" :step="0.05" />
            </el-form-item>
            <el-form-item v-if="block.params.loop_type === 'until_color'" label="首色" class="full-width">
              <el-input v-model="block.params.first_color" placeholder="如 ffffff (不含#)">
                <template #prefix><div class="color-preview" :style="{ backgroundColor: '#' + block.params.first_color }"></div></template>
              </el-input>
            </el-form-item>
            <el-form-item v-if="block.params.loop_type === 'until_color'" label="偏移颜色" class="full-width">
              <el-input v-model="block.params.offset_colors" type="textarea" :rows="2" placeholder="dx1|dy1|color1" />
            </el-form-item>
            <el-form-item v-if="block.params.loop_type === 'until_image' || block.params.loop_type === 'until_color'" label="超时(s)">
              <el-input-number v-model="block.params.timeout" :min="1" :max="300" />
            </el-form-item>
          </template>

          <!-- loop_wait: 等待循环（等图/等色出现才继续） -->
          <template v-if="block.type === 'loop_wait'">
            <el-form-item label="等待类型">
              <el-select v-model="block.params.wait_type">
                <el-option label="等待图片出现" value="image" />
                <el-option label="等待颜色出现" value="color" />
              </el-select>
            </el-form-item>
            <el-form-item v-if="block.params.wait_type === 'image'" label="图片Base64" class="full-width">
              <el-input v-model="block.params.template" type="textarea" :rows="2" placeholder="等待此图出现" />
            </el-form-item>
            <el-form-item v-if="block.params.wait_type === 'image'" label="相似度">
              <el-slider v-model="block.params.threshold" :min="0.5" :max="1" :step="0.05" />
            </el-form-item>
            <el-form-item v-if="block.params.wait_type === 'color'" label="首色" class="full-width">
              <el-input v-model="block.params.first_color" placeholder="如 ffffff (不含#)">
                <template #prefix><div class="color-preview" :style="{ backgroundColor: '#' + block.params.first_color }"></div></template>
              </el-input>
            </el-form-item>
            <el-form-item v-if="block.params.wait_type === 'color'" label="偏移颜色" class="full-width">
              <el-input v-model="block.params.offset_colors" type="textarea" :rows="2" placeholder="dx1|dy1|color1" />
            </el-form-item>
            <el-form-item label="超时(s)"><el-input-number v-model="block.params.timeout" :min="1" :max="300" /></el-form-item>
            <el-form-item label="检查间隔(ms)"><el-input-number v-model="block.params.interval" :min="500" :max="10000" :step="500" /></el-form-item>
          </template>
        </div>

        <!-- 容器块的子步骤 -->
        <div v-if="isContainerBlock(block.type)" class="block-children">
          <div class="children-label">{{ getChildrenLabel(block.type) }}</div>
          <div class="children-blocks">
            <div
              v-for="(child, ci) in block.children"
              :key="child._id"
              class="child-block"
              :class="`block-${child.type}`"
            >
              <div class="child-header">
                <span class="child-type">{{ getBlockLabel(child.type) }}</span>
                <el-button-group>
                  <el-button size="small" text @click="moveChildUp(index, ci)" :disabled="ci === 0"><el-icon><ArrowUp /></el-icon></el-button>
                  <el-button size="small" text @click="moveChildDown(index, ci)" :disabled="ci === block.children!.length - 1"><el-icon><ArrowDown /></el-icon></el-button>
                  <el-button size="small" text type="danger" @click="removeChild(index, ci)"><el-icon><Delete /></el-icon></el-button>
                </el-button-group>
              </div>
              <div class="child-params">
                <template v-if="child.type === 'tap' || child.type === 'long_press'">
                  <span>X:{{ child.params.x }} Y:{{ child.params.y }}</span>
                  <span v-if="child.type === 'long_press'"> 时长:{{ child.params.duration }}ms</span>
                </template>
                <template v-if="child.type === 'swipe'">
                  <span>({{ child.params.start_x }},{{ child.params.start_y }})→({{ child.params.end_x }},{{ child.params.end_y }})</span>
                </template>
                <template v-if="child.type === 'wait'">
                  <span>等待 {{ child.params.duration }}ms</span>
                </template>
                <template v-if="child.type === 'text'">
                  <span>输入: {{ child.params.text || '(空)' }}</span>
                </template>
                <template v-if="child.type === 'key'">
                  <span>按键: {{ child.params.keycode }}</span>
                </template>
                <template v-if="child.type === 'tap_image'">
                  <span>找图点击 相似度:{{ child.params.threshold }}</span>
                </template>
                <template v-if="child.type === 'tap_multi_color'">
                  <span>找色点击 #{{ child.params.first_color }}</span>
                </template>
              </div>
            </div>
            <div class="add-child-bar">
              <el-dropdown trigger="click" @command="(cmd: string) => addChild(index, cmd)">
                <el-button size="small" type="primary" link>+ 添加子步骤</el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item command="tap">点击</el-dropdown-item>
                    <el-dropdown-item command="swipe">滑动</el-dropdown-item>
                    <el-dropdown-item command="wait">等待</el-dropdown-item>
                    <el-dropdown-item command="text">输入文本</el-dropdown-item>
                    <el-dropdown-item command="key">按键</el-dropdown-item>
                    <el-dropdown-item command="long_press">长按</el-dropdown-item>
                    <el-dropdown-item command="tap_image">找图点击</el-dropdown-item>
                    <el-dropdown-item command="tap_multi_color">找色点击</el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
            </div>
          </div>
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
  Picture, Aim, ArrowUp, ArrowDown, Delete, MagicStick,
  DCaret, CopyDocument, Refresh, RefreshRight, PictureFilled, Download
} from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'

interface Block {
  type: string
  params: Record<string, any>
  children?: Block[]
  _id: string
}

const props = defineProps<{
  modelValue: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'create-as-python', code: string): void
}>()

const blocks = ref<Block[]>([])
const dragOverIndex = ref(-1)
const dragStartIndex = ref(-1)
const exportDialogVisible = ref(false)
const exportedPython = ref('')

let _idCounter = 0
function newId(): string {
  return `b_${Date.now()}_${++_idCounter}`
}

function stripIds(blocks: Block[]): any[] {
  return blocks.map(b => {
    const clean: any = { type: b.type, params: { ...b.params } }
    if (b.children && b.children.length > 0) {
      clean.children = stripIds(b.children)
    }
    return clean
  })
}

function addIds(blocks: any[]): Block[] {
  return blocks.map(b => ({
    ...b,
    _id: newId(),
    children: b.children ? addIds(b.children) : undefined,
  }))
}

watch(() => props.modelValue, (val) => {
  try {
    const parsed = JSON.parse(val || '[]')
    if (Array.isArray(parsed)) {
      blocks.value = addIds(parsed)
    }
  } catch {
    blocks.value = []
  }
}, { immediate: true })

watch(blocks, (val) => {
  emit('update:modelValue', JSON.stringify(stripIds(val), null, 2))
}, { deep: true })

function isContainerBlock(type: string): boolean {
  return ['if_image', 'if_color', 'loop'].includes(type)
}

function getChildrenLabel(type: string): string {
  if (type === 'if_image' || type === 'if_color') return '找到时执行'
  if (type === 'loop') return '循环体'
  return '子步骤'
}

function getContainerBadge(block: Block): string {
  if (block.type === 'loop') {
    if (block.params.loop_type === 'count') return `×${block.params.count || 1}`
    if (block.params.loop_type === 'until_image') return '直到找图'
    if (block.params.loop_type === 'until_color') return '直到找色'
  }
  return ''
}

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
  if_image: { template: '', threshold: 0.8, timeout: 5 },
  if_color: { first_color: '', offset_colors: '', threshold: 0.9, color_tolerance: 10 },
  loop: { loop_type: 'count', count: 3, interval: 500, template: '', threshold: 0.8, first_color: '', offset_colors: '', timeout: 30 },
  loop_wait: { wait_type: 'image', template: '', threshold: 0.8, first_color: '', offset_colors: '', timeout: 30, interval: 1000 },
}

function addBlock(type: string) {
  const block: Block = {
    type,
    params: { ...defaultParams[type] },
    _id: newId(),
  }
  if (isContainerBlock(type)) {
    block.children = []
  }
  blocks.value.push(block)
}

function removeBlock(index: number) {
  blocks.value.splice(index, 1)
}

function duplicateBlock(index: number) {
  const src = blocks.value[index]
  const copy: Block = {
    type: src.type,
    params: JSON.parse(JSON.stringify(src.params)),
    children: src.children ? addIds(stripIds(src.children)) : undefined,
    _id: newId(),
  }
  blocks.value.splice(index + 1, 0, copy)
}

function moveUp(index: number) {
  if (index > 0) {
    const arr = blocks.value
    ;[arr[index], arr[index - 1]] = [arr[index - 1], arr[index]]
  }
}

function moveDown(index: number) {
  if (index < blocks.value.length - 1) {
    const arr = blocks.value
    ;[arr[index], arr[index + 1]] = [arr[index + 1], arr[index]]
  }
}

function addChild(parentIndex: number, type: string) {
  const parent = blocks.value[parentIndex]
  if (!parent.children) parent.children = []
  parent.children.push({
    type,
    params: { ...defaultParams[type] },
    _id: newId(),
  })
}

function removeChild(parentIndex: number, childIndex: number) {
  blocks.value[parentIndex].children?.splice(childIndex, 1)
}

function moveChildUp(parentIndex: number, childIndex: number) {
  const children = blocks.value[parentIndex].children!
  if (childIndex > 0) {
    ;[children[childIndex], children[childIndex - 1]] = [children[childIndex - 1], children[childIndex]]
  }
}

function moveChildDown(parentIndex: number, childIndex: number) {
  const children = blocks.value[parentIndex].children!
  if (childIndex < children.length - 1) {
    ;[children[childIndex], children[childIndex + 1]] = [children[childIndex + 1], children[childIndex]]
  }
}

function onDragStart(index: number, event: DragEvent) {
  dragStartIndex.value = index
  event.dataTransfer!.effectAllowed = 'move'
}

function onDragOver(event: DragEvent) {
  event.dataTransfer!.dropEffect = 'move'
}

function onDrop() {
  if (dragStartIndex.value >= 0 && dragOverIndex.value >= 0 && dragStartIndex.value !== dragOverIndex.value) {
    const item = blocks.value.splice(dragStartIndex.value, 1)[0]
    blocks.value.splice(dragOverIndex.value, 0, item)
  }
  dragStartIndex.value = -1
  dragOverIndex.value = -1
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
    if_image: '如果找到图',
    if_color: '如果找到色',
    loop: '循环',
    loop_wait: '等待出现',
  }
  return labels[type] || type
}

function getBlockColor(type: string): string {
  const colors: Record<string, string> = {
    tap: '#409eff',
    swipe: '#67c23a',
    wait: '#e6a23c',
    text: '#f56c6c',
    key: '#909399',
    long_press: '#8e44ad',
    find_image: '#16a085',
    tap_image: '#d35400',
    find_multi_color: '#e91e63',
    tap_multi_color: '#ff5722',
    if_image: '#e6a23c',
    if_color: '#e91e63',
    loop: '#67c23a',
    loop_wait: '#409eff',
  }
  return colors[type] || '#409eff'
}

function blockToPython(block: any, indent: number = 0): string {
  const pad = '    '.repeat(indent)
  const p = block.params || block
  const type = block.type

  switch (type) {
    case 'tap':
      return `${pad}await tap(${p.x}, ${p.y})`
    case 'swipe':
      return `${pad}await swipe(${p.start_x}, ${p.start_y}, ${p.end_x}, ${p.end_y}, ${p.duration || 300})`
    case 'wait':
      return `${pad}await wait(${p.duration})`
    case 'text':
      return `${pad}await text(${JSON.stringify(p.text || '')})`
    case 'key':
      return `${pad}await key(${p.keycode})`
    case 'long_press':
      return `${pad}await long_press(${p.x}, ${p.y}, ${p.duration || 500})`
    case 'find_image':
      return `${pad}pos = await find_image(${JSON.stringify(p.template || '')}, ${p.threshold || 'None'})`
    case 'tap_image':
      return `${pad}await tap_image(${JSON.stringify(p.template || '')}, ${p.threshold || 'None'}, ${p.timeout || 10})`
    case 'find_multi_color':
      return `${pad}pos = await find_multi_color(${JSON.stringify(p.first_color || '')}, ${JSON.stringify(p.offset_colors || '')}, None, ${p.threshold || 0.9})`
    case 'tap_multi_color':
      return `${pad}await tap_multi_color(${JSON.stringify(p.first_color || '')}, ${JSON.stringify(p.offset_colors || '')}, None, ${p.threshold || 0.9}, ${p.timeout || 10})`
    case 'if_image': {
      const lines: string[] = []
      lines.push(`${pad}pos = await find_image(${JSON.stringify(p.template || '')}, ${p.threshold || 'None'})`)
      lines.push(`${pad}if pos is not None:`)
      const children = block.children || []
      if (children.length === 0) {
        lines.push(`${pad}    pass`)
      } else {
        for (const child of children) {
          lines.push(blockToPython(child, indent + 1))
        }
      }
      return lines.join('\n')
    }
    case 'if_color': {
      const lines: string[] = []
      lines.push(`${pad}pos = await find_multi_color(${JSON.stringify(p.first_color || '')}, ${JSON.stringify(p.offset_colors || '')}, None, ${p.threshold || 0.9})`)
      lines.push(`${pad}if pos is not None:`)
      const children = block.children || []
      if (children.length === 0) {
        lines.push(`${pad}    pass`)
      } else {
        for (const child of children) {
          lines.push(blockToPython(child, indent + 1))
        }
      }
      return lines.join('\n')
    }
    case 'loop': {
      const lines: string[] = []
      const loopType = p.loop_type || 'count'
      const interval = p.interval || 500
      const children = block.children || []

      if (loopType === 'count') {
        const count = p.count || 1
        lines.push(`${pad}for i in range(${count}):`)
        if (children.length === 0) {
          lines.push(`${pad}    pass`)
        } else {
          for (const child of children) {
            lines.push(blockToPython(child, indent + 1))
          }
        }
        if (interval > 0 && children.length > 0) {
          lines.push(`${pad}    if i < ${count} - 1:`)
          lines.push(`${pad}        await wait(${interval})`)
        }
      } else if (loopType === 'until_image') {
        lines.push(`${pad}while True:`)
        lines.push(`${pad}    pos = await find_image(${JSON.stringify(p.template || '')}, ${p.threshold || 'None'})`)
        lines.push(`${pad}    if pos is not None:`)
        lines.push(`${pad}        break`)
        for (const child of children) {
          lines.push(blockToPython(child, indent + 1))
        }
        if (interval > 0) {
          lines.push(`${pad}    await wait(${interval})`)
        }
        lines.push(`${pad}    # timeout: ${p.timeout || 30}s`)
      } else if (loopType === 'until_color') {
        lines.push(`${pad}while True:`)
        lines.push(`${pad}    pos = await find_multi_color(${JSON.stringify(p.first_color || '')}, ${JSON.stringify(p.offset_colors || '')}, None, ${p.threshold || 0.9})`)
        lines.push(`${pad}    if pos is not None:`)
        lines.push(`${pad}        break`)
        for (const child of children) {
          lines.push(blockToPython(child, indent + 1))
        }
        if (interval > 0) {
          lines.push(`${pad}    await wait(${interval})`)
        }
        lines.push(`${pad}    # timeout: ${p.timeout || 30}s`)
      }
      return lines.join('\n')
    }
    case 'loop_wait': {
      const waitType = p.wait_type || 'image'
      if (waitType === 'image') {
        return `${pad}await wait_for_image(${JSON.stringify(p.template || '')}, ${p.threshold || 'None'}, ${p.timeout || 30}, ${(p.interval || 1000) / 1000})`
      } else {
        return `${pad}await find_multi_color_loop(${JSON.stringify(p.first_color || '')}, ${JSON.stringify(p.offset_colors || '')}, None, ${p.threshold || 0.9}, ${p.timeout || 30}, ${(p.interval || 1000) / 1000})`
      }
    }
    default:
      return `${pad}# unknown block: ${type}`
  }
}

function exportPython() {
  if (blocks.value.length === 0) {
    ElMessage.warning('脚本为空，无法导出')
    return
  }

  const cleanBlocks = stripIds(blocks.value)
  const bodyLines = cleanBlocks.map(b => blockToPython(b, 1)).join('\n')

  exportedPython.value = `# CloudPhone 自动化脚本
# 由可视化编辑器导出，可直接在"新建脚本 → Python"中使用

async def main():
${bodyLines}
`
  exportDialogVisible.value = true
}

function copyPython() {
  navigator.clipboard.writeText(exportedPython.value).then(() => {
    ElMessage.success('已复制到剪贴板')
  }).catch(() => {
    ElMessage.error('复制失败，请手动选择复制')
  })
}

function createAsPython() {
  emit('create-as-python', exportedPython.value)
  exportDialogVisible.value = false
  ElMessage.success('已切换为Python脚本，请填写名称后保存')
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
  display: flex;
  flex-wrap: wrap;
  gap: 8px;
}

.toolbar-group {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-wrap: wrap;
}

.toolbar-label {
  font-size: 12px;
  color: #909399;
  margin-right: 4px;
  white-space: nowrap;
}

.toolbar-right {
  margin-left: auto;
}

.export-hint {
  font-size: 13px;
  color: #67c23a;
  margin-bottom: 12px;
  padding: 8px 12px;
  background: #f0f9eb;
  border-radius: 4px;
}

.export-code :deep(.el-textarea__inner) {
  font-family: 'Consolas', 'Monaco', 'Courier New', monospace;
  font-size: 13px;
  line-height: 1.6;
}

.blocks-container {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 500px;
  overflow-y: auto;
}

.block-item {
  background: white;
  border-radius: 6px;
  padding: 12px;
  border-left: 4px solid #409eff;
  transition: box-shadow 0.2s, transform 0.15s;
  cursor: grab;
}

.block-item:hover {
  box-shadow: 0 2px 8px rgba(0,0,0,0.08);
}

.block-item.drag-over {
  border-top: 2px solid #409eff;
}

.block-item.block-container {
  background: #fafcff;
  border: 1px solid #d9ecff;
  border-left: 4px solid #e6a23c;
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
.block-if_image { border-left-color: #e6a23c; }
.block-if_color { border-left-color: #e91e63; }
.block-loop { border-left-color: #67c23a; }
.block-loop_wait { border-left-color: #409eff; }

.block-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 8px;
}

.block-header-left {
  display: flex;
  align-items: center;
  gap: 6px;
}

.drag-handle {
  cursor: grab;
  color: #c0c4cc;
  font-size: 16px;
}

.block-type {
  font-weight: bold;
  font-size: 14px;
}

.block-badge {
  background: #e6a23c;
  color: white;
  font-size: 11px;
  padding: 1px 6px;
  border-radius: 10px;
  font-weight: normal;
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

.block-children {
  margin-top: 10px;
  padding-top: 8px;
  border-top: 1px dashed #dcdfe6;
}

.children-label {
  font-size: 12px;
  color: #909399;
  margin-bottom: 6px;
}

.children-blocks {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding-left: 12px;
  border-left: 2px solid #e4e7ed;
}

.child-block {
  background: white;
  border-radius: 4px;
  padding: 6px 10px;
  border-left: 3px solid #409eff;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.child-block.block-tap { border-left-color: #409eff; }
.child-block.block-swipe { border-left-color: #67c23a; }
.child-block.block-wait { border-left-color: #e6a23c; }
.child-block.block-text { border-left-color: #f56c6c; }
.child-block.block-key { border-left-color: #909399; }
.child-block.block-long_press { border-left-color: #8e44ad; }
.child-block.block-tap_image { border-left-color: #d35400; }
.child-block.block-tap_multi_color { border-left-color: #ff5722; }

.child-header {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.child-type {
  font-size: 12px;
  font-weight: 500;
  color: #303133;
}

.child-params {
  font-size: 11px;
  color: #909399;
  flex: 1;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.add-child-bar {
  padding: 4px 0;
}

.color-preview {
  width: 16px;
  height: 16px;
  border-radius: 3px;
  border: 1px solid rgba(0,0,0,0.15);
}
</style>
