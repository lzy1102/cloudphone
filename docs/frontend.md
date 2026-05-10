# 云手机系统前端开发文档

## 目录

- [1. 技术栈](#1-技术栈)
- [2. 项目结构](#2-项目结构)
- [3. 页面结构设计](#3-页面结构设计)
- [4. 核心组件设计](#4-核心组件设计)
- [5. 状态管理](#5-状态管理)
- [6. API 对接](#6-api-对接)
- [7. 实时通信](#7-实时通信)
- [8. 开发指南](#8-开发指南)

---

## 1. 技术栈

### 1.1 核心框架

| 技术 | 版本 | 用途 |
|------|------|------|
| Vue | 3.4+ | 渐进式前端框架 |
| TypeScript | 5.3+ | 类型安全 |
| Vite | 5.0+ | 构建工具 |

### 1.2 UI 组件库

| 技术 | 版本 | 用途 |
|------|------|------|
| Element Plus | 2.5+ | UI 组件库 |
| @element-plus/icons-vue | 2.3+ | 图标库 |

### 1.3 状态与路由

| 技术 | 版本 | 用途 |
|------|------|------|
| Pinia | 2.1+ | 状态管理 |
| Vue Router | 4.2+ | 路由管理 |

### 1.4 工具库

| 技术 | 版本 | 用途 |
|------|------|------|
| Axios | 1.6+ | HTTP 请求 |
| Day.js | 1.11+ | 日期处理 |
| JS Cookie | 3.0+ | Cookie 管理 |
| NProgress | 0.2+ | 进度条 |
| @vueuse/core | 10.7+ | 组合式工具集 |

---

## 2. 项目结构

```
frontend/
├── public/                 # 静态资源
├── src/
│   ├── api/               # API 接口
│   │   ├── index.ts       # API 入口
│   │   ├── request.ts     # Axios 封装
│   │   ├── auth.ts        # 认证 API
│   │   ├── device.ts      # 设备 API
│   │   ├── backup.ts      # 备份 API
│   │   ├── billing.ts     # 计费 API
│   │   ├── script.ts      # 脚本 API
│   │   ├── proxy.ts       # 代理 API
│   │   └── settings.ts    # 设置 API
│   ├── assets/            # 资源文件
│   │   └── logo.svg
│   ├── components/        # 公共组件
│   │   └── DeviceStreamPlayer.vue  # 设备流播放器
│   ├── layouts/           # 布局组件
│   │   └── DefaultLayout.vue
│   ├── router/            # 路由配置
│   │   └── index.ts
│   ├── stores/            # Pinia 状态管理
│   │   ├── index.ts
│   │   ├── user.ts        # 用户状态
│   │   └── device.ts      # 设备状态
│   ├── styles/            # 全局样式
│   │   └── index.scss
│   ├── utils/             # 工具函数
│   │   ├── deviceConnection.ts  # 统一设备连接
│   │   ├── websocket.ts        # WebSocket 客户端
│   │   ├── webrtc.ts           # WebRTC 客户端
│   │   ├── frameDecoder.ts     # 帧解码器
│   │   └── websocket.ts        # WebSocket 类型定义
│   ├── views/             # 页面组件
│   │   ├── login/         # 登录页
│   │   ├── register/      # 注册页
│   │   ├── dashboard/     # 仪表盘
│   │   ├── device/        # 设备管理
│   │   │   ├── index.vue  # 设备列表
│   │   │   └── detail.vue # 设备详情
│   │   ├── backup/        # 备份管理
│   │   ├── script/        # 自动化
│   │   ├── billing/       # 计费中心
│   │   ├── settings/      # 系统设置
│   │   ├── profile/       # 个人中心
│   │   ├── notifications/ # 通知中心
│   │   ├── device-groups/ # 设备分组
│   │   ├── proxy/         # 代理管理
│   │   ├── audit-logs/    # 审计日志
│   │   ├── files/         # 文件管理
│   │   ├── admin/         # 管理员功能
│   │   │   ├── users.vue  # 用户管理
│   │   │   ├── billing.vue # 计费管理
│   │   │   └── agents.vue # 节点管理
│   │   └── reseller/      # 代理商功能
│   │       └── users.vue  # 子用户管理
│   ├── App.vue            # 根组件
│   └── main.ts            # 应用入口
├── index.html             # HTML 模板
├── package.json           # 依赖配置
├── vite.config.ts         # Vite 配置
└── tsconfig.json          # TypeScript 配置
```

---

## 3. 页面结构设计

### 3.1 路由配置

路由采用**嵌套路由**和**路由守卫**实现权限控制。

```typescript
// src/router/index.ts
import { createRouter, createWebHistory, RouteRecordRaw } from 'vue-router'

export const constantRoutes: RouteRecordRaw[] = [
  {
    path: '/login',
    name: 'Login',
    component: () => import('@/views/login/index.vue'),
    meta: { title: '登录', hidden: true },
  },
  {
    path: '/register',
    name: 'Register',
    component: () => import('@/views/register/index.vue'),
    meta: { title: '注册', hidden: true },
  },
  {
    path: '/404',
    name: '404',
    component: () => import('@/views/error/404.vue'),
    meta: { title: '404', hidden: true },
  },
]

export const asyncRoutes: RouteRecordRaw[] = [
  {
    path: '/',
    component: () => import('@/layouts/DefaultLayout.vue'),
    redirect: '/dashboard',
    children: [
      {
        path: 'dashboard',
        name: 'Dashboard',
        component: () => import('@/views/dashboard/index.vue'),
        meta: { title: '仪表盘', icon: 'Odometer' },
      },
      {
        path: 'devices',
        name: 'Devices',
        component: () => import('@/views/device/index.vue'),
        meta: { title: '设备管理', icon: 'Monitor' },
      },
      {
        path: 'devices/:id',
        name: 'DeviceDetail',
        component: () => import('@/views/device/detail.vue'),
        meta: { title: '设备详情', hidden: true, activeMenu: '/devices' },
      },
      // ... 更多路由
    ],
  },
]

const router = createRouter({
  history: createWebHistory(),
  routes: [...constantRoutes, ...asyncRoutes],
})

// 路由守卫
router.beforeEach(async (to, _from, next) => {
  NProgress.start()
  document.title = `${to.meta.title || ''} - 云手机`

  const token = Cookie.get('token')
  if (!token) {
    if (to.path === '/login' || to.path === '/register') {
      next()
    } else {
      next(`/login?redirect=${to.path}`)
    }
    return
  }

  // 已登录，访问登录页则跳转首页
  if (to.path === '/login' || to.path === '/register') {
    next('/')
    return
  }

  // 权限检查
  const userStore = useUserStore()
  const roles = to.meta.roles as string[] | undefined
  if (roles && roles.length > 0) {
    if (!roles.includes(userStore.role)) {
      next('/404')
      return
    }
  }

  next()
})

export default router
```

### 3.2 页面组件树

```
App.vue
└── DefaultLayout.vue        # 主布局
    ├── el-aside             # 侧边栏
    │   ├── Logo
    │   └── el-menu         # 菜单
    ├── el-header            # 顶部导航
    │   ├── CollapseBtn
    │   ├── Breadcrumb
    │   └── UserDropdown
    └── el-main              # 内容区域
        └── router-view      # 页面内容
            ├── Dashboard
            ├── DeviceList
            │   └── DeviceStreamPlayer
            ├── DeviceDetail
            ├── BackupList
            ├── ScriptList
            ├── Billing
            ├── Settings
            └── ...
```

### 3.3 路由元信息

```typescript
declare module 'vue-router' {
  interface RouteMeta {
    title?: string           // 页面标题
    icon?: string            // 菜单图标
    hidden?: boolean         // 是否隐藏菜单
    activeMenu?: string      // 激活的菜单路径
    roles?: string[]         // 允许的角色
    keepAlive?: boolean      // 是否缓存
  }
}
```

---

## 4. 核心组件设计

### 4.1 DeviceStreamPlayer - 设备流播放器

**功能**：统一管理设备视频流播放，支持 WebRTC 和 WebSocket 双协议自动切换。

**位置**：`src/components/DeviceStreamPlayer.vue`

```vue
<template>
  <div class="device-player" ref="containerRef">
    <!-- WebRTC 视频元素 -->
    <video
      ref="videoRef"
      class="webrtc-video"
      :style="{ display: activeProtocol === 'webrtc' ? 'block' : 'none' }"
      autoplay playsinline muted
      @mousedown="handleMouseDown"
      @mousemove="handleMouseMove"
      @mouseup="handleMouseUp"
      @wheel="handleWheel"
      @contextmenu.prevent
    />

    <!-- WebSocket 视频画布 -->
    <canvas
      v-show="activeProtocol === 'websocket'"
      ref="canvasRef"
      class="video-canvas"
      :style="canvasStyle"
      @mousedown="handleMouseDown"
      @mousemove="handleMouseMove"
      @mouseup="handleMouseUp"
      @wheel="handleWheel"
      @contextmenu.prevent
    />

    <!-- 触摸指示器 -->
    <div v-if="touchIndicator.show" class="touch-indicator" :style="touchIndicator.style" />

    <!-- 加载状态 -->
    <div v-if="loading" class="loading-overlay">
      <el-icon class="is-loading" :size="48"><Loading /></el-icon>
      <p>{{ loadingText }}</p>
    </div>

    <!-- 控制栏 -->
    <div class="control-bar" v-show="connected">
      <div class="control-left">
        <el-button circle size="small" @click="sendBackKey">
          <el-icon><ArrowLeft /></el-icon>
        </el-button>
        <el-button circle size="small" @click="sendHomeKey">
          <el-icon><HomeFilled /></el-icon>
        </el-button>
      </div>
      <div class="control-right">
        <el-tag :type="protocolTagType" size="small">{{ protocolLabel }}</el-tag>
        <el-button circle size="small" @click="takeScreenshot">
          <el-icon><Camera /></el-icon>
        </el-button>
        <el-button circle size="small" @click="toggleFullscreen">
          <el-icon><FullScreen /></el-icon>
        </el-button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import { UnifiedDeviceClient, createUnifiedDeviceClient } from '@/utils/deviceConnection'
import { useUserStore } from '@/stores/user'
import { deviceApi } from '@/api/device'

interface Props {
  deviceId: string
  width?: number
  height?: number
  autoConnect?: boolean
  showStats?: boolean
  protocol?: 'auto' | 'webrtc' | 'websocket'
  webrtcTimeout?: number
}

const props = withDefaults(defineProps<Props>(), {
  width: 480,
  height: 854,
  autoConnect: true,
  showStats: false,
  protocol: 'auto',
  webrtcTimeout: 8000,
})

const emit = defineEmits<{
  connect: [protocol: 'webrtc' | 'websocket']
  disconnect: []
  error: [error: Error]
  screenshot: [data: string]
  fallback: [reason: string]
}>()

let client: UnifiedDeviceClient | null = null

async function connect() {
  const session = await deviceApi.getStreamSession(props.deviceId)
  
  client = createUnifiedDeviceClient({
    deviceId: props.deviceId,
    token: session.data.user_token,
    websocketUrl: `${session.data.user_ws_url}?session_key=${session.data.user_token}`,
    protocol: props.protocol,
    preferWebRTC: props.protocol === 'auto' || props.protocol === 'webrtc',
    onConnect: (protocol) => {
      activeProtocol.value = protocol
      emit('connect', protocol)
    },
    onDisconnect: () => emit('disconnect'),
    onError: (error) => emit('error', error),
    onFallback: (reason) => emit('fallback', reason),
  })

  await client.connect()
}

// 发送触摸事件
function sendTouchEvent(event: Partial<TouchEvent>) {
  client?.sendTouchEvent({ action: 'tap', x: 0, y: 0, ...event })
}

// 发送按键事件
function sendKeyEvent(event: KeyEvent) {
  client?.sendKeyEvent(event)
}

// 截图
function takeScreenshot() {
  const targetEl = activeProtocol.value === 'webrtc' ? videoRef.value : canvasRef.value
  // ... 截图逻辑
}

defineExpose({ connect, disconnect, takeScreenshot })
</script>
```

### 4.2 TouchController - 触摸控制器

**功能**：将鼠标/触摸事件转换为 Android 输入事件。

```typescript
// utils/touchController.ts
export class TouchController {
  /**
   * 坐标转换：屏幕坐标 -> 设备坐标
   */
  static screenToDevice(
    screenX: number,
    screenY: number,
    viewWidth: number,
    viewHeight: number,
    deviceWidth: number,
    deviceHeight: number
  ): { x: number; y: number } {
    const rect = { x: 0, y: 0, width: viewWidth, height: viewHeight }
    const scaleX = deviceWidth / rect.width
    const scaleY = deviceHeight / rect.height
    
    return {
      x: Math.round((screenX - rect.x) * scaleX),
      y: Math.round((screenY - rect.y) * scaleY),
    }
  }

  /**
   * 触摸事件映射
   */
  static mapMouseEvent(event: MouseEvent, action: 'down' | 'up' | 'move'): TouchEvent {
    const pos = this.screenToDevice(
      event.clientX,
      event.clientY,
      viewWidth,
      viewHeight,
      deviceWidth,
      deviceHeight
    )
    
    return {
      action,
      x: pos.x,
      y: pos.y,
      pointer: 0,
    }
  }

  /**
   * 滚轮事件映射
   */
  static mapWheelEvent(event: WheelEvent): ScrollEvent {
    const pos = this.screenToDevice(
      event.clientX,
      event.clientY,
      viewWidth,
      viewHeight,
      deviceWidth,
      deviceHeight
    )
    
    return {
      start_x: pos.x,
      start_y: pos.y,
      end_x: pos.x,
      end_y: pos.y + (event.deltaY > 0 ? 100 : -100),
      duration: 300,
    }
  }
}
```

### 4.3 ToolBar - 功能工具栏

**功能**：提供快捷操作按钮，如返回、主页、菜单、截图等。

```vue
<template>
  <div class="control-bar" v-show="connected">
    <!-- 左侧：导航键 -->
    <div class="control-left">
      <el-tooltip content="返回键 (BACK)">
        <el-button circle @click="sendKey(4)">
          <el-icon><ArrowLeft /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip content="主页键 (HOME)">
        <el-button circle @click="sendKey(3)">
          <el-icon><HomeFilled /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip content="菜单键 (APP_SWITCH)">
        <el-button circle @click="sendKey(187)">
          <el-icon><Menu /></el-icon>
        </el-button>
      </el-tooltip>
    </div>

    <!-- 右侧：功能按钮 -->
    <div class="control-right">
      <el-tag :type="protocolTagType">{{ protocolLabel }}</el-tag>
      <el-tooltip content="截图">
        <el-button circle @click="takeScreenshot">
          <el-icon><Camera /></el-icon>
        </el-button>
      </el-tooltip>
      <el-tooltip content="全屏">
        <el-button circle @click="toggleFullscreen">
          <el-icon><FullScreen /></el-icon>
        </el-button>
      </el-tooltip>
    </div>
  </div>
</template>
```

---

## 5. 状态管理

使用 Pinia 进行状态管理，采用 Composition API 风格。

### 5.1 userStore - 用户状态

```typescript
// src/stores/user.ts
import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import Cookie from 'js-cookie'
import { authApi, type User } from '@/api'

export const useUserStore = defineStore('user', () => {
  // 状态
  const user = ref<User | null>(null)
  const token = ref<string | null>(null)

  // 计算属性
  const isLoggedIn = computed(() => !!token.value)
  const username = computed(() => user.value?.username || '')
  const role = computed(() => user.value?.role || '')
  const balance = computed(() => user.value?.balance?.minutes || 0)
  const isAdmin = computed(() => {
    const r = role.value
    return r === 'super_admin' || r === 'admin'
  })

  // 方法
  async function login(email: string, password: string, twoFACode?: string) {
    const res = await authApi.login({ email, password, two_fa_code: twoFACode })
    const { access_token, user: userData } = res.data

    token.value = access_token
    Cookie.set('token', access_token, { expires: 7 })
    user.value = userData

    return res
  }

  async function logout() {
    try {
      await authApi.logout()
    } catch (e) {
      // 忽略错误
    }
    token.value = null
    user.value = null
    Cookie.remove('token')
  }

  async function fetchUser() {
    const res = await authApi.getCurrentUser()
    user.value = res.data
    return res.data
  }

  async function checkAuth() {
    const savedToken = Cookie.get('token')
    if (!savedToken) return false

    token.value = savedToken
    try {
      await fetchUser()
      return true
    } catch (e) {
      token.value = null
      user.value = null
      Cookie.remove('token')
      return false
    }
  }

  return {
    user, token,
    isLoggedIn, username, role, balance, isAdmin,
    login, logout, fetchUser, checkAuth,
  }
})
```

### 5.2 deviceStore - 设备状态

```typescript
// src/stores/device.ts
import { defineStore } from 'pinia'
import { ref, computed } from 'vue'
import { deviceApi, type Device, type DeviceStatus } from '@/api'

export const useDeviceStore = defineStore('device', () => {
  // 状态
  const devices = ref<Device[]>([])
  const currentDevice = ref<Device | null>(null)
  const total = ref(0)
  const loading = ref(false)
  const filters = ref({
    page: 1,
    page_size: 20,
    status: '' as DeviceStatus | '',
    group_id: '',
    search: '',
  })

  // 计算属性
  const runningDevices = computed(() =>
    devices.value.filter((d) => d.status === 'running')
  )
  const runningCount = computed(() => runningDevices.value.length)

  // 方法
  async function fetchDevices() {
    loading.value = true
    try {
      const res = await deviceApi.list({
        page: filters.value.page,
        page_size: filters.value.page_size,
        status: filters.value.status || undefined,
        group_id: filters.value.group_id || undefined,
        search: filters.value.search || undefined,
      })
      devices.value = res.data.items || res.data.list || []
      total.value = res.data.total
    } finally {
      loading.value = false
    }
  }

  async function fetchDevice(deviceId: string) {
    const res = await deviceApi.get(deviceId)
    currentDevice.value = res.data
    return res.data
  }

  async function startDevice(deviceId: string) {
    await deviceApi.start(deviceId)
    const device = devices.value.find((d) => d.device_id === deviceId)
    if (device) device.status = 'starting'
  }

  async function stopDevice(deviceId: string) {
    await deviceApi.stop(deviceId)
    const device = devices.value.find((d) => d.device_id === deviceId)
    if (device) device.status = 'stopping'
  }

  function updateDeviceStatus(deviceId: string, status: DeviceStatus) {
    const device = devices.value.find((d) => d.device_id === deviceId)
    if (device) device.status = status
    if (currentDevice.value?.device_id === deviceId) {
      currentDevice.value.status = status
    }
  }

  return {
    devices, currentDevice, total, loading, filters,
    runningDevices, runningCount,
    fetchDevices, fetchDevice, startDevice, stopDevice, updateDeviceStatus,
  }
})
```

### 5.3 sessionStore - 会话管理（可选扩展）

```typescript
// src/stores/session.ts
import { defineStore } from 'pinia'
import { ref } from 'vue'

interface ActiveSession {
  deviceId: string
  sessionId: string
  connectedAt: number
  lastActive: number
}

export const useSessionStore = defineStore('session', () => {
  const activeSessions = ref<Map<string, ActiveSession>>(new Map())

  function addSession(deviceId: string, sessionId: string) {
    activeSessions.value.set(deviceId, {
      deviceId,
      sessionId,
      connectedAt: Date.now(),
      lastActive: Date.now(),
    })
  }

  function removeSession(deviceId: string) {
    activeSessions.value.delete(deviceId)
  }

  function updateLastActive(deviceId: string) {
    const session = activeSessions.value.get(deviceId)
    if (session) {
      session.lastActive = Date.now()
    }
  }

  function getSession(deviceId: string) {
    return activeSessions.value.get(deviceId)
  }

  function hasActiveSession(deviceId: string): boolean {
    return activeSessions.value.has(deviceId)
  }

  return {
    activeSessions,
    addSession,
    removeSession,
    updateLastActive,
    getSession,
    hasActiveSession,
  }
})
```

### 5.4 settingStore - 用户配置

```typescript
// src/stores/setting.ts
import { defineStore } from 'pinia'
import { ref } from 'vue'

export const useSettingStore = defineStore('setting', () => {
  // 视频设置
  const videoQuality = ref<'low' | 'medium' | 'high'>('medium')
  const fps = ref(30)
  const bitrate = ref(2000)

  // 音频设置
  const audioEnabled = ref(false)

  // 控制设置
  const clipboardSync = ref(true)
  const keyboardMapping = ref('default')

  // 界面设置
  const theme = ref<'light' | 'dark'>('light')
  const language = ref('zh-CN')

  function updateVideoSettings(settings: Partial<typeof videoQuality.value | typeof fps.value | typeof bitrate.value>) {
    if (settings.videoQuality !== undefined) videoQuality.value = settings.videoQuality
    if (settings.fps !== undefined) fps.value = settings.fps
    if (settings.bitrate !== undefined) bitrate.value = settings.bitrate
  }

  function toggleTheme() {
    theme.value = theme.value === 'light' ? 'dark' : 'light'
  }

  return {
    videoQuality, fps, bitrate, audioEnabled,
    clipboardSync, keyboardMapping, theme, language,
    updateVideoSettings, toggleTheme,
  }
})
```

---

## 6. API 对接

### 6.1 RESTful API 调用封装

基于 Axios 进行二次封装，统一处理认证、错误、进度条。

```typescript
// src/api/request.ts
import axios, { AxiosInstance, AxiosRequestConfig, AxiosResponse, AxiosError } from 'axios'
import { ElMessage } from 'element-plus'
import NProgress from 'nprogress'
import Cookie from 'js-cookie'
import router from '@/router'

const service: AxiosInstance = axios.create({
  baseURL: import.meta.env.VITE_API_BASE_URL || '/api/v1',
  timeout: 30000,
  headers: { 'Content-Type': 'application/json' },
})

// 请求拦截器
service.interceptors.request.use(
  (config) => {
    NProgress.start()
    const token = Cookie.get('token')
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
    if (data.code && data.code !== 0) {
      ElMessage.error(data.message || '请求失败')
      return Promise.reject(new Error(data.message))
    }
    return data
  },
  (error: AxiosError) => {
    NProgress.done()
    const { response } = error
    if (response) {
      switch (response.status) {
        case 401:
          Cookie.remove('token')
          router.push('/login')
          break
        case 403:
          ElMessage.error('没有权限访问')
          break
        case 500:
          ElMessage.error('服务器错误')
          break
        default:
          ElMessage.error((response.data as any)?.message || '请求失败')
      }
    } else {
      ElMessage.error('网络错误，请检查网络连接')
    }
    return Promise.reject(error)
  }
)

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
}

export interface ApiResponse<T = any> {
  code: number
  message: string
  data: T
}

export interface PageResponse<T = any> {
  list: T[]
  items: T[]
  total: number
  page: number
  page_size: number
}
```

### 6.2 API 模块定义

```typescript
// src/api/device.ts
import { request, ApiResponse, PageResponse } from './request'

export interface Device {
  id: string
  device_id: string
  name: string
  status: DeviceStatus
  config: DeviceConfig
  agent_id: string
  tags: string[]
  created_at: string
}

export type DeviceStatus = 'creating' | 'pending' | 'starting' | 'running' | 'stopping' | 'stopped' | 'error'

export interface StreamSession {
  session_id: string
  user_token: string
  agent_token: string
  stream_url: string
  user_ws_url: string
  agent_ws_url: string
  expires_at: number
}

export const deviceApi = {
  // 获取设备列表
  list(params: {
    page?: number
    page_size?: number
    status?: DeviceStatus
    search?: string
  }): Promise<ApiResponse<PageResponse<Device>>> {
    return request.get('/devices', { params })
  },

  // 获取设备详情
  get(deviceId: string): Promise<ApiResponse<Device>> {
    return request.get(`/devices/${deviceId}`)
  },

  // 创建设备
  create(data: {
    name: string
    config?: Partial<DeviceConfig>
    tags?: string[]
    agent_id?: string
  }): Promise<ApiResponse<Device>> {
    return request.post('/devices', data)
  },

  // 启动设备
  start(deviceId: string): Promise<ApiResponse<null>> {
    return request.post(`/devices/${deviceId}/start`)
  },

  // 停止设备
  stop(deviceId: string): Promise<ApiResponse<null>> {
    return request.post(`/devices/${deviceId}/stop`)
  },

  // 获取流会话 Token
  getStreamSession(deviceId: string): Promise<ApiResponse<StreamSession>> {
    return request.get(`/devices/${deviceId}/stream-session`)
  },

  // 释放设备会话（释放设备锁）
  releaseSession(deviceId: string, sessionId: string): Promise<ApiResponse<null>> {
    return request.post(`/devices/${deviceId}/release-session`, { session_id: sessionId })
  },
}
```

```typescript
// src/api/agent.ts
import { request, ApiResponse } from './request'

export interface Agent {
  id: string
  agent_id: string
  name: string
  host: string
  port: number
  ip_address?: string
  status: 'online' | 'offline'
  max_devices: number
  device_count: number
  running_count: number
  version: string
  last_heartbeat: string
  labels?: Record<string, any>
  resources?: AgentResources
  created_at: string
  updated_at: string
}

export interface AgentResources {
  cpu_cores: number
  memory_mb: number
  used_cpu: number
  used_memory: number
  cpu_percent?: number
  memory_percent?: number
  disk_percent?: number
}

export interface AgentStats {
  total_agents: number
  online_agents: number
  offline_agents: number
}

export const agentApi = {
  list(status?: string): Promise<ApiResponse<Agent[]>> {
    const params: Record<string, string> = {}
    if (status) params.status = status
    return request.get('/agents', { params })
  },
  get(agentId: string): Promise<ApiResponse<Agent>> {
    return request.get(`/agents/${agentId}`)
  },
  stats(): Promise<ApiResponse<AgentStats>> {
    return request.get('/agents/stats')
  },
}
```

---

## 7. 实时通信

### 7.1 WebSocket 连接管理

```typescript
// src/utils/websocket.ts
export enum MessageType {
  CONNECT = 'connect',
  DISCONNECT = 'disconnect',
  PING = 'ping',
  PONG = 'pong',
  VIDEO_FRAME = 'video_frame',
  TOUCH = 'touch',
  KEY = 'key',
  TEXT = 'text',
  SCROLL = 'scroll',
}

export class DeviceWebSocketClient {
  private ws: WebSocket | null = null
  private reconnectAttempts = 0
  private isIntentionallyClosed = false

  connect(): void {
    const ws = new WebSocket(this.url)
    ws.binaryType = 'arraybuffer'

    ws.onopen = () => {
      this.reconnectAttempts = 0
      this.send(MessageType.CONNECT, { device_id: this.deviceId })
      this.startPing()
      this.options.onConnect?.()
    }

    ws.onmessage = (event) => {
      if (event.data instanceof ArrayBuffer) {
        this.handleBinaryMessage(event.data)
      } else {
        this.handleTextMessage(event.data)
      }
    }

    ws.onerror = (error) => {
      this.options.onError?.(error)
    }

    ws.onclose = () => {
      this.stopPing()
      if (!this.isIntentionallyClosed) {
        this.options.onDisconnect?.()
        this.attemptReconnect()
      }
    }

    this.ws = ws
  }

  disconnect(): void {
    this.isIntentionallyClosed = true
    this.stopPing()
    this.ws?.close()
  }

  sendTouchEvent(event: TouchEvent): void {
    this.send(MessageType.TOUCH, event)
  }

  sendKeyEvent(event: KeyEvent): void {
    this.send(MessageType.KEY, event)
  }
}
```

### 7.2 WebRTC 连接管理

```typescript
// src/utils/webrtc.ts
export class WebRTCDeviceClient {
  private pc: RTCPeerConnection | null = null
  private dataChannel: RTCDataChannel | null = null

  async connect(): Promise<void> {
    // 创建 RTCPeerConnection
    this.pc = new RTCPeerConnection({
      iceServers: this.iceServers,
    })

    // 创建数据通道
    this.dataChannel = this.pc.createDataChannel('input', {
      ordered: true,
    })

    this.dataChannel.onopen = () => {
      this.options.onConnect?.()
    }

    this.dataChannel.onmessage = (event) => {
      // 处理消息
    }

    // 处理 ICE 候选
    this.pc.onicecandidate = (event) => {
      if (event.candidate) {
        this.sendSignal({ type: 'ice', candidate: event.candidate })
      }
    }

    // 处理媒体轨道
    this.pc.ontrack = (event) => {
      if (event.track.kind === 'video') {
        this.options.onTrack?.(event.track, event.streams[0])
      }
    }

    // 创建 Offer
    const offer = await this.pc.createOffer()
    await this.pc.setLocalDescription(offer)
    this.sendSignal({ type: 'offer', sdp: offer })
  }

  sendTouchEvent(event: TouchEvent): void {
    this.dataChannel?.send(JSON.stringify({
      type: 'touch',
      ...event,
    }))
  }
}
```

### 7.3 统一设备连接

```typescript
// src/utils/deviceConnection.ts
export class UnifiedDeviceClient {
  private wsClient: DeviceWebSocketClient | null = null
  private webrtcClient: WebRTCDeviceClient | null = null
  private activeProtocol: 'webrtc' | 'websocket' | null = null

  async connect(): Promise<void> {
    // 优先尝试 WebRTC
    if (this.options.preferWebRTC && isWebRTCSupported()) {
      try {
        await this.connectWebRTC()
        return
      } catch (error) {
        console.warn('[UnifiedClient] WebRTC failed, falling back to WebSocket')
        this.options.onFallback?.(String(error))
      }
    }

    // 回退到 WebSocket
    await this.connectWebSocket()
  }

  sendTouchEvent(event: TouchEvent): void {
    if (this.activeProtocol === 'webrtc') {
      this.webrtcClient?.sendTouchEvent(event)
    } else {
      this.wsClient?.sendTouchEvent(event)
    }
  }
}
```

### 7.4 断线重连机制

```typescript
// 重连策略
export class ReconnectManager {
  private attempts = 0
  private maxAttempts = 5
  private baseDelay = 1000 // 1秒
  private maxDelay = 30000 // 30秒

  // 指数退避
  getNextDelay(): number {
    const delay = Math.min(
      this.baseDelay * Math.pow(2, this.attempts),
      this.maxDelay
    )
    // 添加随机抖动
    return delay + Math.random() * 1000
  }

  reset(): void {
    this.attempts = 0
  }

  shouldReconnect(): boolean {
    return this.attempts < this.maxAttempts
  }

  increment(): void {
    this.attempts++
  }
}
```

---

## 8. 开发指南

### 8.1 环境配置

```bash
# 安装依赖
npm install

# 开发模式
npm run dev

# 构建生产版本
npm run build

# 预览生产构建
npm run preview
```

### 8.2 环境变量

```bash
# .env.development
VITE_API_BASE_URL=http://localhost:8080/api/v1
VITE_WS_HOST=localhost:8081

# .env.production
VITE_API_BASE_URL=/api/v1
VITE_WS_HOST=your-domain.com
```

### 8.3 代码规范

```typescript
// 使用 TypeScript 类型
interface DeviceProps {
  deviceId: string
  width: number
  height: number
}

// 使用 Composition API
<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'

const count = ref(0)
const doubled = computed(() => count.value * 2)

onMounted(() => {
  console.log('mounted')
})
</script>
```

### 8.4 组件通信

```typescript
// 父组件
<DeviceStreamPlayer
  :device-id="deviceId"
  :width="480"
  :height="854"
  @connect="handleConnect"
  @disconnect="handleDisconnect"
/>

// 子组件
const emit = defineEmits<{
  connect: [protocol: 'webrtc' | 'websocket']
  disconnect: []
}>()

emit('connect', 'webrtc')
```

### 8.5 调试技巧

```typescript
// 开启 Vue DevTools
// 在 main.ts 中
if (import.meta.env.DEV) {
  app.config.devtools = true
}

// 使用 console.group 组织日志
console.group('[DevicePlayer] Connection')
console.log('Protocol:', protocol)
console.log('Latency:', latency)
console.groupEnd()
```

### 8.6 性能优化

```typescript
// 虚拟滚动
import { useVirtualList } from '@vueuse/core'

const { list, containerProps, wrapperProps } = useVirtualList(
  devices,
  { itemHeight: 60, overscan: 10 }
)

// 防抖/节流
import { useDebounceFn, useThrottleFn } from '@vueuse/core'

const handleSearch = useDebounceFn((value: string) => {
  // 搜索逻辑
}, 300)

// 图片懒加载
<img v-lazy="imageUrl" />
```

---

## 附录

### A. 常用命令

```bash
# 创建新组件
npm run create-component

# 代码检查
npm run lint

# 代码格式化
npm run format
```

### B. 相关文档

- [Vue 3 文档](https://cn.vuejs.org/)
- [Element Plus 文档](https://element-plus.org/zh-CN/)
- [Pinia 文档](https://pinia.vuejs.org/zh/)
- [Vite 文档](https://cn.vitejs.dev/)
- [TypeScript 文档](https://www.typescriptlang.org/zh/)

### C. 更新日志

- **v1.0.0** - 初始版本，基础功能完成
- **v1.1.0** - 添加 WebRTC 支持
- **v1.2.0** - 统一设备连接管理
