import Foundation
import Virtualization
import AsyncAlgorithms
import CoreGraphics

/// iOS 虚拟机实例
/// 封装 VZVirtualMachine 并提供屏幕采集和输入控制功能
actor iOSVirtualMachine {
    let id: String
    let config: VMConfig
    let dataDir: String

    private var vzVM: VZVirtualMachine?
    private var graphicsDevice: VZMacGraphicsDevice?
    private var keyboard: VZUSBKeyboardConfiguration?
    private var pointingDevice: VZUSBScreenCoordinatePointingDeviceConfiguration?

    private(set) var info: VMInfo
    private var screenStreamContinuation: AsyncStream<Data>.Continuation?

    init(id: String, ipswPath: String, config: VMConfig, dataDir: String) async throws {
        self.id = id
        self.config = config
        self.dataDir = dataDir

        self.info = VMInfo(
            id: id,
            status: .creating,
            resolution: config.resolution,
            createdAt: Date()
        )

        // 配置虚拟机
        try await configureVM(ipswPath: ipswPath)
    }

    // MARK: - Configuration

    private func configureVM(ipswPath: String) async throws {
        // 检查 IPSW 文件
        guard FileManager.default.fileExists(atPath: ipswPath) else {
            throw VMError.virtualizationFailed("IPSW file not found: \(ipswPath)")
        }

        // 创建虚拟机配置
        let vzConfig = VZVirtualMachineConfiguration()

        // 基本配置
        vzConfig.cpuCount = config.cpuCount ?? 4
        vzConfig.memorySize = UInt64((config.memoryMB ?? 4096) * 1024 * 1024)

        // 引导加载器
        // 注意: iOS 虚拟化需要使用私有 API
        // 这里使用 macOS 引导加载器作为占位符
        // 实际 iOS 虚拟化需要使用 vPhone 技术中的 PlatformVersion=3
        let bootloader = VZMacOSBootLoader()
        vzConfig.bootLoader = bootloader

        // 存储配置
        let diskPath = "\(dataDir)/\(id)/disk.img"
        try FileManager.default.createDirectory(atPath: "\(dataDir)/\(id)", withIntermediateDirectories: true)

        // 创建磁盘镜像 (64GB)
        try createDiskImage(at: diskPath, size: 64 * 1024 * 1024 * 1024)
        let diskAttachment = try VZDiskImageStorageDeviceAttachment(
            url: URL(fileURLWithPath: diskPath),
            readOnly: false
        )
        let disk = VZVirtioBlockDeviceConfiguration(attachment: diskAttachment)
        vzConfig.storageDevices = [disk]

        // 网络配置
        let network = VZVirtioNetworkDeviceConfiguration()
        network.attachment = VZNATNetworkDeviceAttachment()
        vzConfig.networkDevices = [network]

        // 图形设备配置
        let graphicsConfig = VZMacGraphicsDeviceConfiguration()
        let display = VZMacGraphicsDisplayConfiguration(
            widthInPixels: config.resolution.width,
            heightInPixels: config.resolution.height,
            refreshRateInHertz: 60
        )
        graphicsConfig.displays = [display]
        vzConfig.graphicsDevices = [graphicsConfig]
        self.graphicsDevice = graphicsConfig

        // 输入设备配置
        let keyboard = VZUSBKeyboardConfiguration()
        vzConfig.keyboards = [keyboard]
        self.keyboard = keyboard

        let pointingDevice = VZUSBScreenCoordinatePointingDeviceConfiguration()
        vzConfig.pointingDevices = [pointingDevice]
        self.pointingDevice = pointingDevice

        // 验证配置
        try vzConfig.validate()

        // 创建虚拟机实例
        self.vzVM = VZVirtualMachine(configuration: vzConfig)
    }

    private func createDiskImage(at path: String, size: UInt64) throws {
        let url = URL(fileURLWithPath: path)
        let exists = FileManager.default.fileExists(atPath: path)

        if !exists {
            // 创建空磁盘镜像
            let data = Data(count: 0)
            try data.write(to: url)

            // 使用 dd 或 truncate 创建指定大小的文件
            let process = Process()
            process.executableURL = URL(fileURLWithPath: "/usr/bin/truncate")
            process.arguments = ["-s", "\(size)", path]
            try process.run()
            process.waitUntilExit()
        }
    }

    // MARK: - Lifecycle

    func start() async throws {
        guard let vzVM = vzVM else {
            throw VMError.virtualizationFailed("VM not configured")
        }

        do {
            try await vzVM.start()
            info = VMInfo(
                id: id,
                status: .running,
                resolution: config.resolution,
                createdAt: info.createdAt
            )
        } catch {
            info = VMInfo(
                id: id,
                status: .error,
                resolution: config.resolution,
                createdAt: info.createdAt
            )
            throw VMError.virtualizationFailed(error.localizedDescription)
        }
    }

    func stop() async throws {
        guard let vzVM = vzVM else { return }

        // 停止屏幕流
        screenStreamContinuation?.finish()
        screenStreamContinuation = nil

        do {
            try await vzVM.stop()
            info = VMInfo(
                id: id,
                status: .stopped,
                resolution: config.resolution,
                createdAt: info.createdAt
            )
        } catch {
            throw VMError.virtualizationFailed(error.localizedDescription)
        }
    }

    // MARK: - Screen Capture

    func captureScreen() async throws -> Data {
        guard let graphicsDevice = graphicsDevice else {
            throw VMError.screenCaptureFailed
        }

        // 获取第一个显示器的截图
        guard let display = graphicsDevice.displays.first else {
            throw VMError.screenCaptureFailed
        }

        // 使用 VZMacGraphicsDisplay 的截图功能
        // 注意: 实际实现需要使用私有 API 或其他方法
        // 这里提供的是概念性代码
        let screenshot = try await captureDisplay(display)

        // 转换为 JPEG 数据
        guard let imageData = screenshot.jpegData(compressionQuality: 0.8) else {
            throw VMError.screenCaptureFailed
        }

        return imageData
    }

    private func captureDisplay(_ display: VZMacGraphicsDisplayConfiguration) async throws -> CGImage {
        // 实际实现需要使用 CoreGraphics 截取虚拟机显示
        // 这可能需要使用私有 API 或其他技术
        // 返回一个占位图像
        let width = config.resolution.width
        let height = config.resolution.height

        guard let context = CGContext(
            data: nil,
            width: width,
            height: height,
            bitsPerComponent: 8,
            bytesPerRow: width * 4,
            space: CGColorSpaceCreateDeviceRGB(),
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
        ) else {
            throw VMError.screenCaptureFailed
        }

        // 填充灰色背景
        context.setFillColor(CGColor(gray: 0.5, alpha: 1.0))
        context.fill(CGRect(x: 0, y: 0, width: width, height: height))

        guard let image = context.makeImage() else {
            throw VMError.screenCaptureFailed
        }

        return image
    }

    func startScreenStream(client: AsyncStream<Data>.Continuation) async throws {
        self.screenStreamContinuation = client

        // 启动屏幕流任务
        Task {
            while !Task.isCancelled {
                do {
                    let frame = try await captureScreen()
                    client.yield(frame)
                } catch {
                    client.finish(throwing: error)
                    break
                }

                // 30 FPS
                try await Task.sleep(nanoseconds: 33_333_333)
            }
        }
    }

    // MARK: - Input

    func sendTouch(_ event: TouchEvent) async throws {
        guard let pointingDevice = pointingDevice else {
            throw VMError.virtualizationFailed("Pointing device not configured")
        }

        // 计算归一化坐标
        let normalizedX = event.x / Double(config.resolution.width)
        let normalizedY = event.y / Double(config.resolution.height)

        // 创建输入事件
        // 注意: 实际实现需要使用 VZUSBScreenCoordinatePointingDeviceConfiguration 的私有 API
        // 这里提供概念性代码
        let position = VZPoint(x: normalizedX, y: normalizedY)

        // 发送触控事件
        // 实际代码需要调用私有 API
    }

    func sendKey(_ event: KeyEvent) async throws {
        guard let keyboard = keyboard else {
            throw VMError.virtualizationFailed("Keyboard not configured")
        }

        // 创建键盘事件
        // 注意: VZUSBKeyboardConfiguration 不直接支持事件注入
        // 需要使用 VZVirtualMachine 的私有方法或事件源
    }

    func sendText(_ text: String) async throws {
        // 将文本转换为按键序列
        for char in text {
            let keyCode = try keyCodeForCharacter(char)
            try await sendKey(KeyEvent(keyCode: keyCode, isDown: true))
            try await Task.sleep(nanoseconds: 10_000_000) // 10ms
            try await sendKey(KeyEvent(keyCode: keyCode, isDown: false))
            try await Task.sleep(nanoseconds: 50_000_000) // 50ms
        }
    }

    private func keyCodeForCharacter(_ char: Character) throws -> Int {
        // 简化的键码映射
        let keyMap: [Character: Int] = [
            "a": 4, "b": 5, "c": 6, "d": 7, "e": 8,
            "f": 9, "g": 10, "h": 11, "i": 12, "j": 13,
            "k": 14, "l": 15, "m": 16, "n": 17, "o": 18,
            "p": 19, "q": 20, "r": 21, "s": 22, "t": 23,
            "u": 24, "v": 25, "w": 26, "x": 27, "y": 28,
            "z": 29, " ": 44, "\n": 40
        ]

        guard let keyCode = keyMap[char.lowercased().first] else {
            throw VMError.virtualizationFailed("Unsupported character: \(char)")
        }

        return keyCode
    }
}

// MARK: - Helper Types

struct VZPoint {
    let x: Double
    let y: Double
}
