/**
 * 多设备连接管理器
 * 管理多个 UnifiedDeviceClient 实例，提供自动重连、连接状态跟踪、设备移除等功能
 */
import { ref, reactive, computed, onMounted, onUnmounted, watch } from 'vue'
import {
  UnifiedDeviceClient,
  createUnifiedDeviceClient,
  ConnectionState,
} from '@/utils/deviceConnection'
import { deviceApi, StreamSession } from '@/api/device'

// 设备连接状态
export interface DeviceConnectionState {
  deviceId: string
  name: string
  status: 'connecting' | 'connected' | 'disconnected' | 'error'
  client: UnifiedDeviceClient | null
  session: StreamSession | null
  retryCount: number
  lastError: string | null
  protocol: 'webrtc' | 'websocket' | null
}

// 管理器配置
export interface MultiDeviceManagerOptions {
  maxDevices?: number // 最大设备数，默认 9
  autoReconnect?: boolean // 是否自动重连
  maxRetries?: number // 最大重试次数
  reconnectDelay?: number // 重连延迟（毫秒)
  onDeviceConnect?: (deviceId: string, protocol: 'webrtc' | 'websocket') => void
  onDeviceDisconnect?: (deviceId: string) => void
  onDeviceError?: (deviceId: string, error: Error) => void
}

// 默认配置
const DEFAULT_OPTIONS: Required<MultiDeviceManagerOptions> = {
  maxDevices: 9,
  autoReconnect: true,
  maxRetries: 3,
  reconnectDelay: 2000,
}

/**
 * 多设备管理器
 */
export function useMultiDeviceManager(options: MultiDeviceManagerOptions = {}) {
  const opts = { ...DEFAULT_OPTIONS, ...options }

    // 设备连接状态映射
    const deviceStates = reactive<Map<string, DeviceConnectionState>>({})

    // 计算属性
    const connectedCount = computed(() => {
        return Array.from(deviceStates.values()).filter(s => s.status === 'connected').length
    })

    const connectingCount = computed(() => {
        return Array.from(deviceStates.values()).filter(s => s.status === 'connecting').length
    })

    const errorCount = computed(() => {
        return Array.from(deviceStates.values()).filter(s => s.status === 'error').length
    })

    /**
     * 添加设备
     */
    async function addDevice(deviceId: string, name: string): Promise<boolean> {
        // 检查设备数量限制
        if (Object.keys(deviceStates).length >= opts.maxDevices!) {
            throw new Error(`已达到最大设备数量限制 (${opts.maxDevices})`)
        }

        // 如果设备已存在，先移除
        if (deviceStates[deviceId]) {
            await removeDevice(deviceId)
        }

        // 初始化设备状态
        deviceStates[deviceId] = {
            deviceId,
            name,
            status: 'connecting',
            client: null,
            session: null,
            retryCount: 0,
            lastError: null,
            protocol: null,
        }

        try {
            // 获取流会话
            const sessionRes = await deviceApi.getStreamSession(deviceId)
            const session = sessionRes.data

            // 创建客户端
            const client = createUnifiedDeviceClient({
                deviceId,
                token: session.user_token,
                websocketUrl: `${session.user_ws_url}?session_key=${session.user_token}`,
                protocol: 'auto',
                preferWebRTC: true,
                webrtcTimeout: 8000,
                onConnect: (protocol) => {
                    if (deviceStates[deviceId]) {
                        deviceStates[deviceId].status = 'connected'
                        deviceStates[deviceId].protocol = protocol
                        opts.onDeviceConnect?.(deviceId, protocol)
                    }
                },
                onDisconnect: () => {
                    if (deviceStates[deviceId]) {
                        deviceStates[deviceId].status = 'disconnected'
                        deviceStates[deviceId].protocol = null
                        opts.onDeviceDisconnect?.(deviceId)

                        // 自动重连
                        if (opts.autoReconnect) {
                            handleReconnect(deviceId)
                        }
                    }
                },
                onError: (error) => {
                    if (deviceStates[deviceId]) {
                        deviceStates[deviceId].status = 'error'
                        deviceStates[deviceId].lastError = error.message
                        opts.onDeviceError?.(deviceId, error)

                        // 自动重连
                        if (opts.autoReconnect) {
                            handleReconnect(deviceId)
                        }
                    }
                },
            })

            // 保存客户端和会话
            deviceStates[deviceId].client = client
            deviceStates[deviceId].session = session

            // 连接
            await client.connect()
            return true
        } catch (error) {
            // 连接失败
            if (deviceStates[deviceId]) {
                deviceStates[deviceId].status = 'error'
                deviceStates[deviceId].lastError = error instanceof Error ? error.message : String(error)
            }
            opts.onDeviceError?.(deviceId, error instanceof Error ? error : new Error(String(error)))
            return false
        }
    }

    /**
     * 夌理自动重连
     */
    async function handleReconnect(deviceId: string) {
        const state = deviceStates[deviceId]
        if (!state || state.retryCount >= opts.maxRetries!) {
            return
        }

        state.retryCount++
        state.status = 'connecting'

        // 延迟后重试
        await new Promise(resolve => setTimeout(resolve, opts.reconnectDelay))

        try {
            // 重新获取会话
            const sessionRes = await deviceApi.getStreamSession(deviceId)
            const session = sessionRes.data

            // 更新会话
            state.session = session

            // 创建新客户端
            const client = createUnifiedDeviceClient({
                deviceId,
                token: session.user_token,
                websocketUrl: `${session.user_ws_url}?session_key=${session.user_token}`,
                protocol: 'auto',
                preferWebRTC: true,
                webrtcTimeout: 8000,
                onConnect: (protocol) => {
                    if (deviceStates[deviceId]) {
                        deviceStates[deviceId].status = 'connected'
                        deviceStates[deviceId].protocol = protocol
                        deviceStates[deviceId].retryCount = 0
                        opts.onDeviceConnect?.(deviceId, protocol)
                    }
                },
                onDisconnect: () => {
                    if (deviceStates[deviceId]) {
                        deviceStates[deviceId].status = 'disconnected'
                        deviceStates[deviceId].protocol = null
                        opts.onDeviceDisconnect?.(deviceId)

                        if (opts.autoReconnect && deviceStates[deviceId].retryCount < opts.maxRetries!) {
                            handleReconnect(deviceId)
                        }
                    }
                },
                onError: (error) => {
                    if (deviceStates[deviceId]) {
                        deviceStates[deviceId].status = 'error'
                        deviceStates[deviceId].lastError = error.message
                        opts.onDeviceError?.(deviceId, error)

                        if (opts.autoReconnect && deviceStates[deviceId].retryCount < opts.maxRetries!) {
                            handleReconnect(deviceId)
                        }
                    }
                },
            })

            state.client = client
            await client.connect()
        } catch (error) {
            console.error(`[MultiDeviceManager] Reconnect failed for ${deviceId}:`, error)
            if (deviceStates[deviceId]) {
                deviceStates[deviceId].status = 'error'
                deviceStates[deviceId].lastError = error instanceof Error ? error.message : String(error)
            }
        }
    }

    /**
     * 移除设备
     */
    async function removeDevice(deviceId: string) {
        const state = deviceStates[deviceId]
        if (!state) return

        // 断开连接
        if (state.client) {
            state.client.disconnect()
        }

        // 释放会话
        if (state.session) {
            try {
                await deviceApi.releaseSession(deviceId, state.session.session_id)
            } catch (error) {
                console.warn(`[MultiDeviceManager] Failed to release session for ${deviceId}:`, error)
            }
        }

        // 删除状态
        delete deviceStates[deviceId]
    }

    /**
     * 获取设备状态
     */
    function getDeviceState(deviceId: string): DeviceConnectionState | undefined {
        return deviceStates[deviceId]
    }

    /**
     * 获取所有设备 ID
     */
    function getDeviceIds(): string[] {
        return Object.keys(deviceStates)
    }

    /**
     * 发送触摸事件
     */
    function sendTouchEvent(deviceId: string, event: any) {
        const state = deviceStates[deviceId]
        if (state?.client && state.status === 'connected') {
            state.client.sendTouchEvent(event)
        }
    }

    /**
     * 发送按键事件
     */
    function sendKeyEvent(deviceId: string, event: any) {
        const state = deviceStates[deviceId]
        if (state?.client && state.status === 'connected') {
            state.client.sendKeyEvent(event)
        }
    }

    /**
     * 清理所有设备
     */
    async function cleanup() {
        const deviceIds = Object.keys(deviceStates)
        for (const deviceId of deviceIds) {
            await removeDevice(deviceId)
        }
    }

    // 组件卸载时清理
    onUnmounted(() => {
        cleanup()
    })

    return {
        deviceStates,
        connectedCount,
        connectingCount,
        errorCount,
        addDevice,
        removeDevice,
        getDeviceState,
        getDeviceIds,
        sendTouchEvent,
        sendKeyEvent,
        cleanup,
    }
}
