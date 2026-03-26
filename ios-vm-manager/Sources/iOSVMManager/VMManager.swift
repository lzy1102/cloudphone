import Foundation
import Virtualization
import AsyncAlgorithms

/// 虚拟机管理器
/// 负责创建、启动、停止、销毁 iOS 虚拟机
actor VMManager {
    private let dataDir: String
    private let defaultIPSW: String?
    private var vms: [String: iOSVirtualMachine] = [:]

    init(dataDir: String, defaultIPSW: String?) {
        self.dataDir = dataDir
        self.defaultIPSW = defaultIPSW
    }

    // MARK: - VM Lifecycle

    /// 创建并启动虚拟机
    func createVM(config: VMConfig) async throws -> VMInfo {
        let vmId = config.id ?? UUID().uuidString

        // 检查是否已存在
        if vms[vmId] != nil {
            throw VMError.alreadyExists(vmId)
        }

        // 获取 IPSW 路径
        let ipswPath = config.ipswPath ?? defaultIPSW
        guard let ipswPath = ipswPath else {
            throw VMError.ipswNotProvided
        }

        // 创建虚拟机
        let vm = try await iOSVirtualMachine(
            id: vmId,
            ipswPath: ipswPath,
            config: config,
            dataDir: dataDir
        )

        // 启动虚拟机
        try await vm.start()

        vms[vmId] = vm

        return VMInfo(
            id: vmId,
            status: .running,
            resolution: config.resolution,
            createdAt: Date()
        )
    }

    /// 获取虚拟机状态
    func getVM(id: String) throws -> VMInfo {
        guard let vm = vms[id] else {
            throw VMError.notFound(id)
        }
        return vm.info
    }

    /// 列出所有虚拟机
    func listVMs() -> [VMInfo] {
        vms.values.map { $0.info }
    }

    /// 停止并删除虚拟机
    func deleteVM(id: String) async throws {
        guard let vm = vms[id] else {
            throw VMError.notFound(id)
        }

        try await vm.stop()
        vms.removeValue(forKey: id)
    }

    /// 重启虚拟机
    func restartVM(id: String) async throws {
        guard let vm = vms[id] else {
            throw VMError.notFound(id)
        }

        try await vm.stop()
        try await vm.start()
    }

    // MARK: - Screen Capture

    /// 获取屏幕截图
    func captureScreen(id: String) async throws -> Data {
        guard let vm = vms[id] else {
            throw VMError.notFound(id)
        }
        return try await vm.captureScreen()
    }

    /// 开始屏幕流
    func startScreenStream(id: String, client: AsyncStream<Data>.Continuation) async throws {
        guard let vm = vms[id] else {
            throw VMError.notFound(id)
        }
        try await vm.startScreenStream(client: client)
    }

    // MARK: - Input

    /// 发送触控事件
    func sendTouch(id: String, event: TouchEvent) async throws {
        guard let vm = vms[id] else {
            throw VMError.notFound(id)
        }
        try await vm.sendTouch(event)
    }

    /// 发送键盘事件
    func sendKey(id: String, event: KeyEvent) async throws {
        guard let vm = vms[id] else {
            throw VMError.notFound(id)
        }
        try await vm.sendKey(event)
    }

    /// 发送文本
    func sendText(id: String, text: String) async throws {
        guard let vm = vms[id] else {
            throw VMError.notFound(id)
        }
        try await vm.sendText(text)
    }
}

// MARK: - Models

struct VMConfig: Codable {
    let id: String?
    let ipswPath: String?
    let resolution: Resolution
    let cpuCount: Int?
    let memoryMB: Int?

    init(
        id: String? = nil,
        ipswPath: String? = nil,
        resolution: Resolution = .init(width: 1170, height: 2532),
        cpuCount: Int? = nil,
        memoryMB: Int? = nil
    ) {
        self.id = id
        self.ipswPath = ipswPath
        self.resolution = resolution
        self.cpuCount = cpuCount
        self.memoryMB = memoryMB
    }
}

struct Resolution: Codable {
    let width: Int
    let height: Int
}

struct VMInfo: Codable {
    let id: String
    let status: VMStatus
    let resolution: Resolution
    let createdAt: Date
}

enum VMStatus: String, Codable {
    case creating
    case running
    case stopped
    case error
}

struct TouchEvent: Codable {
    let x: Double
    let y: Double
    let phase: TouchPhase

    enum TouchPhase: String, Codable {
        case began
        case moved
        case ended
        case cancelled
    }
}

struct KeyEvent: Codable {
    let keyCode: Int
    let isDown: Bool
}

enum VMError: Error, LocalizedError {
    case notFound(String)
    case alreadyExists(String)
    case ipswNotProvided
    case virtualizationFailed(String)
    case screenCaptureFailed

    var errorDescription: String? {
        switch self {
        case .notFound(let id):
            return "VM not found: \(id)"
        case .alreadyExists(let id):
            return "VM already exists: \(id)"
        case .ipswNotProvided:
            return "IPSW file path not provided"
        case .virtualizationFailed(let reason):
            return "Virtualization failed: \(reason)"
        case .screenCaptureFailed:
            return "Screen capture failed"
        }
    }
}
