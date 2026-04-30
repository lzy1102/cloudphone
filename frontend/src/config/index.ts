export const appConfig = {
  api: {
    baseURL: import.meta.env.VITE_API_BASE_URL || '/api/v1',
    webrtcURL: import.meta.env.VITE_WEBRTC_API_URL || '/api/webrtc',
    wsBasePath: import.meta.env.VITE_WS_BASE_PATH || '/ws/device/',
    timeout: 30000,
    uploadTimeout: 600000,
    pollInterval: 2000,
    pollTimeout: 600000,
  },

  webrtc: {
    connectionTimeout: 10000,
    iceGatheringTimeout: 5000,
    heartbeatInterval: 30000,
    statsInterval: 1000,
    iceServers: [
      { urls: 'stun:stun.miwifi.com:3478' },
      { urls: 'stun:stun.messenger.mia.com:3478' },
      { urls: 'stun:stun.callwithus.com:3478' },
      { urls: 'stun:stun.l.google.com:19302' },
      { urls: 'stun:stun1.l.google.com:19302' },
      { urls: 'stun:stun2.l.google.com:19302' },
      { urls: 'stun:stun3.l.google.com:19302' },
      { urls: 'stun:stun4.l.google.com:19302' },
      { urls: 'stun:stun.cloudflare.com:3478' },
      { urls: 'stun:global.stun.twilio.com:3478' },
    ] as RTCIceServer[],
  },

  websocket: {
    reconnectInterval: 3000,
    maxReconnectAttempts: 5,
    maxBackoffDelay: 30000,
    heartbeatInterval: 10000,
    pageHiddenTimeout: 30000,
  },

  player: {
    maxReconnectAttempts: 10,
    maxBackoffDelay: 15000,
  },

  preview: {
    maxReconnectAttempts: 3,
    maxBackoffDelay: 10000,
  },

  device: {
    defaultPushPath: '/sdcard/Download/',
    defaultBrowsePath: '/sdcard/',
    webrtcTimeout: 8000,
  },

  cookie: {
    tokenName: 'token',
    tokenExpires: 7,
  },

  feedback: {
    successDuration: 2000,
    errorDuration: 3000,
    loadingDelay: 100,
    operationTimeout: 30000,
    successClearDelay: 3000,
    errorClearDelay: 5000,
  },

  decoder: {
    targetLatency: 30,
    maxLatency: 50,
    maxBufferSize: 4,
  },
} as const

export type AppConfig = typeof appConfig
