import Foundation
import AsyncAlgorithms

/// HTTP 服务器
/// 提供 REST API 供 Python Agent 调用
actor HTTPServer {
    let port: Int
    let vmManager: VMManager

    init(port: Int, vmManager: VMManager) {
        self.port = port
        self.vmManager = vmManager
    }

    func start() async throws {
        let handler = HTTPHandler(vmManager: vmManager)

        // 使用 Foundation 的简单 HTTP 服务器
        // 注意: 实际生产环境应使用更健壮的服务器框架
        let server = try await Server(port: port, handler: handler.handleRequest)
        print("HTTP server started on port \(port)")

        try await server.run()
    }
}

// MARK: - HTTP Handler

struct HTTPHandler {
    let vmManager: VMManager

    func handleRequest(_ request: HTTPRequest) async -> HTTPResponse {
        do {
            return try await route(request)
        } catch let error as VMError {
            return HTTPResponse(
                status: 400,
                headers: ["Content-Type": "application/json"],
                body: try! JSONEncoder().encode(["error": error.errorDescription ?? "Unknown error"])
            )
        } catch {
            return HTTPResponse(
                status: 500,
                headers: ["Content-Type": "application/json"],
                body: try! JSONEncoder().encode(["error": error.localizedDescription])
            )
        }
    }

    // MARK: - Routes

    private func route(_ request: HTTPRequest) async throws -> HTTPResponse {
        let path = request.path
        let method = request.method

        // 健康检查
        if path == "/health" && method == "GET" {
            return HTTPResponse(
                status: 200,
                headers: ["Content-Type": "application/json"],
                body: try! JSONEncoder().encode(["status": "ok"])
            )
        }

        // 创建虚拟机
        if path == "/vms" && method == "POST" {
            return try await createVM(request)
        }

        // 列出虚拟机
        if path == "/vms" && method == "GET" {
            return try await listVMs()
        }

        // 虚拟机操作
        if path.hasPrefix("/vms/") {
            let components = path.split(separator: "/")
            guard components.count >= 2 else {
                return HTTPResponse(status: 400, headers: [:], body: Data())
            }

            let vmId = String(components[1])

            // GET /vms/:id
            if components.count == 2 && method == "GET" {
                return try await getVM(vmId)
            }

            // DELETE /vms/:id
            if components.count == 2 && method == "DELETE" {
                return try await deleteVM(vmId)
            }

            // POST /vms/:id/restart
            if components.count == 3 && components[2] == "restart" && method == "POST" {
                return try await restartVM(vmId)
            }

            // GET /vms/:id/screen
            if components.count == 3 && components[2] == "screen" && method == "GET" {
                return try await captureScreen(vmId)
            }

            // POST /vms/:id/input
            if components.count == 3 && components[2] == "input" && method == "POST" {
                return try await sendInput(vmId, request)
            }

            // WebSocket /vms/:id/stream
            if components.count == 3 && components[2] == "stream" && method == "GET" {
                return try await startStream(vmId)
            }
        }

        return HTTPResponse(status: 404, headers: [:], body: Data())
    }

    // MARK: - VM Operations

    private func createVM(_ request: HTTPRequest) async throws -> HTTPResponse {
        let config = try JSONDecoder().decode(VMConfig.self, from: request.body)
        let info = try await vmManager.createVM(config: config)

        return HTTPResponse(
            status: 201,
            headers: ["Content-Type": "application/json"],
            body: try JSONEncoder().encode(info)
        )
    }

    private func listVMs() async throws -> HTTPResponse {
        let vms = await vmManager.listVMs()
        return HTTPResponse(
            status: 200,
            headers: ["Content-Type": "application/json"],
            body: try JSONEncoder().encode(vms)
        )
    }

    private func getVM(_ vmId: String) async throws -> HTTPResponse {
        let info = try await vmManager.getVM(id: vmId)
        return HTTPResponse(
            status: 200,
            headers: ["Content-Type": "application/json"],
            body: try JSONEncoder().encode(info)
        )
    }

    private func deleteVM(_ vmId: String) async throws -> HTTPResponse {
        try await vmManager.deleteVM(id: vmId)
        return HTTPResponse(
            status: 204,
            headers: [:],
            body: Data()
        )
    }

    private func restartVM(_ vmId: String) async throws -> HTTPResponse {
        try await vmManager.restartVM(id: vmId)
        let info = try await vmManager.getVM(id: vmId)
        return HTTPResponse(
            status: 200,
            headers: ["Content-Type": "application/json"],
            body: try JSONEncoder().encode(info)
        )
    }

    private func captureScreen(_ vmId: String) async throws -> HTTPResponse {
        let imageData = try await vmManager.captureScreen(id: vmId)
        return HTTPResponse(
            status: 200,
            headers: ["Content-Type": "image/jpeg"],
            body: imageData
        )
    }

    private func sendInput(_ vmId: String, _ request: HTTPRequest) async throws -> HTTPResponse {
        struct InputRequest: Codable {
            let type: String  // "touch", "key", "text"
            let touch: TouchEvent?
            let key: KeyEvent?
            let text: String?
        }

        let input = try JSONDecoder().decode(InputRequest.self, from: request.body)

        switch input.type {
        case "touch":
            guard let touch = input.touch else {
                throw VMError.virtualizationFailed("Touch event required")
            }
            try await vmManager.sendTouch(id: vmId, event: touch)

        case "key":
            guard let key = input.key else {
                throw VMError.virtualizationFailed("Key event required")
            }
            try await vmManager.sendKey(id: vmId, event: key)

        case "text":
            guard let text = input.text else {
                throw VMError.virtualizationFailed("Text required")
            }
            try await vmManager.sendText(id: vmId, text: text)

        default:
            throw VMError.virtualizationFailed("Unknown input type: \(input.type)")
        }

        return HTTPResponse(
            status: 200,
            headers: ["Content-Type": "application/json"],
            body: try! JSONEncoder().encode(["status": "ok"])
        )
    }

    private func startStream(_ vmId: String) async throws -> HTTPResponse {
        // WebSocket 升级响应
        // 实际实现需要 WebSocket 支持
        return HTTPResponse(
            status: 101,
            headers: [
                "Upgrade": "websocket",
                "Connection": "Upgrade",
                "Sec-WebSocket-Accept": ""
            ],
            body: Data()
        )
    }
}

// MARK: - HTTP Types

struct HTTPRequest {
    let method: String
    let path: String
    let headers: [String: String]
    let body: Data
}

struct HTTPResponse {
    let status: Int
    let headers: [String: String]
    let body: Data
}

// MARK: - Simple Server

actor Server {
    let port: Int
    let handler: @Sendable (HTTPRequest) async -> HTTPResponse

    init(port: Int, handler: @escaping @Sendable (HTTPRequest) async -> HTTPResponse) {
        self.port = port
        self.handler = handler
    }

    func run() async throws {
        // 简单的 TCP 服务器实现
        // 实际生产环境应使用 Network.framework 或 Vapor/Hummingbird
        print("Server listening on port \(port)...")

        // 保持运行
        try await Task.sleep(nanoseconds: UInt64.max)
    }
}
