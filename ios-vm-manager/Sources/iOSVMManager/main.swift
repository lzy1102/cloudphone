import Foundation
import Virtualization

/// iOS VM Manager - iOS 虚拟机管理服务
/// 在 Apple Silicon Mac 上运行，提供 HTTP API 供 Python Agent 调用
///
/// 用法:
///   ios-vm-manager --port 8090 --ipsw /path/to/iOS.ipsw
///
/// API:
///   POST /vms - 创建虚拟机
///   GET /vms/:id - 获取虚拟机状态
///   DELETE /vms/:id - 删除虚拟机
///   GET /vms/:id/screen - 获取屏幕截图
///   POST /vms/:id/input - 发送输入事件

@main
struct iOSVMManager {
    static func main() async throws {
        let args = CommandLine.arguments
        var port: Int = 8090
        var ipswPath: String?
        var dataDir: String = "/var/lib/ios-vm-manager"

        // 解析命令行参数
        var i = 1
        while i < args.count {
            switch args[i] {
            case "--port", "-p":
                i += 1
                port = Int(args[i]) ?? 8090
            case "--ipsw", "-i":
                i += 1
                ipswPath = args[i]
            case "--data-dir", "-d":
                i += 1
                dataDir = args[i]
            case "--help", "-h":
                printUsage()
                return
            default:
                print("Unknown argument: \(args[i])")
                printUsage()
                return
            }
            i += 1
        }

        print("""
        ╔════════════════════════════════════════════╗
        ║        iOS VM Manager v1.0.0              ║
        ║    Apple Silicon iOS Virtualization       ║
        ╚════════════════════════════════════════════╝

        Configuration:
          - Port: \(port)
          - IPSW: \(ipswPath ?? "not specified")
          - Data Dir: \(dataDir)
        """)

        // 检查平台支持
        guard isAppleSilicon() else {
            fatalError("iOS VM Manager requires Apple Silicon Mac")
        }

        // 创建数据目录
        try FileManager.default.createDirectory(atPath: dataDir, withIntermediateDirectories: true)

        // 初始化 VM Manager
        let manager = VMManager(dataDir: dataDir, defaultIPSW: ipswPath)

        // 启动 HTTP 服务器
        let server = HTTPServer(port: port, vmManager: manager)
        try await server.start()
    }

    static func printUsage() {
        print("""
        Usage: ios-vm-manager [options]

        Options:
          --port, -p <port>       HTTP server port (default: 8090)
          --ipsw, -i <path>       Default iOS IPSW file path
          --data-dir, -d <path>   Data directory (default: /var/lib/ios-vm-manager)
          --help, -h              Show this help message
        """)
    }

    static func isAppleSilicon() -> Bool {
        #if arch(arm64)
        return true
        #else
        return false
        #endif
    }
}
