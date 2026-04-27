export type Protocol = 'webrtc' | 'websocket' | 'auto'
export type ConnectionState = 'disconnected' | 'connecting' | 'connected' | 'fallback'

export interface StreamSession {
  session_id: string
  user_ws_url: string
  user_token: string
  agent_ws_url?: string
  agent_token?: string
}

export interface StreamPlayerOptions {
  deviceId: string
  canvas: HTMLCanvasElement
  protocol?: Protocol
  webrtcTimeout?: number
  targetLatency?: number
  maxLatency?: number
  enableDropping?: boolean
}

export interface StreamPlayerEvents {
  connect: (protocol: 'webrtc' | 'websocket') => void
  disconnect: () => void
  error: (error: Error) => void
  firstFrame: () => void
  stats: (stats: StreamStats) => void
}

export interface StreamStats {
  protocol: 'webrtc' | 'websocket'
  fps: number
  latency: number
  bytesReceived: number
  framesDecoded: number
  framesDropped: number
  videoWidth: number
  videoHeight: number
}

export interface TouchInput {
  action: 'down' | 'up' | 'move' | 'tap' | 'long_press'
  x: number
  y: number
  pointer?: number
  duration?: number
}

export interface KeyInput {
  keycode: number
  action: 'down' | 'up' | 'press'
}

export interface TextInput {
  text: string
}

export interface ScrollInput {
  start_x: number
  start_y: number
  end_x: number
  end_y: number
  duration?: number
}

export interface DebugInfo {
  webCodecsAvailable: boolean
  decoderInitAttempted: boolean
  decoderInitSuccess: boolean
  codecString: string
  spsFound: boolean
  ppsFound: boolean
  lastError: string
  framesDecoded: number
}
