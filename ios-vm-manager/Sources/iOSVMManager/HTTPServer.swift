import Foundation
import AsyncAlgorithms
import Network

/// HTTP 服务器
/// 提供 REST API 供 Python Agent 调用
actor HTTPServer {
    let port: Int
    let vmManager: VMManager
    private var listener: NWListener?
    
    init(port: Int, vmManager: VMManager) {
        self.port = port
        self.vmManager = vmManager
    }
    
    func start() async throws {
        let handler = HTTPHandler(vmManager: vmManager)
        
        // 创建 TCP 监听器
        let params = NWParameters.tcp
        let tcpOptions = NWProtocolTCP.Options()
        tcpOptions.noDelay = true
        params.defaultProtocolStack.applicationProtocols.insert(NWProtocolTCP.Options(), at: 0)
        params.includePeerToPeer = false
        
        let listener = try NWListener(using: params, on: NWEndpoint.Port(rawValue: UInt16(port))!)
        
        self.listener = listener
        
        // 处理新连接
        listener.newConnectionHandler = { [weak self] connection in
            guard let self = self else { return }
            
            connection.stateUpdateHandler = { state in
                switch state {
                case .ready:
                    Task {
                        await self.handleConnection(connection, handler: handler)
                    }
                case .failed(let error):
                    print("Connection failed: \(error)")
                    connection.cancel()
                default:
                    break
                }
            }
            
            connection.start(queue: .global())
        }
        
        listener.stateUpdateHandler = { state in
            switch state {
            case .ready:
                print("HTTP server started on port \(port)")
            case .failed(let error):
                print("Server failed: \(error)")
            default:
                break
            }
        }
        
        listener.start(queue: .global())
        
        // 保持运行
        try await Task.sleep(nanoseconds: UInt64.max)
    }
}

// MARK: - Connection Handling

extension HTTPServer {
    private func handleConnection(_ connection: NWConnection, handler: HTTPHandler) async {
        var requestData = Data()
        let requestComplete = AsyncStream<Void> { continuation in
            connection.receive(minimumIncompleteLength: 1, maximumLength: 8192) { data, _, isComplete, error in
                if let data = data, !data.isEmpty {
                    requestData.append(data)
                }
                
                if isComplete || error != nil {
                    continuation.finish()
                    return
                }
                
                // 检查 HTTP 请求是否完整（简单检查）
                if let requestString = String(data: requestData, encoding: .utf8),
                   requestString.contains("\r\n\r\n") {
                    continuation.yield(())
                }
            }
        }
        
        for await _ in requestComplete {
            // 解析请求
            let request = parseRequest(from: requestData)
            
            // 处理请求
            let response = await handler.handleRequest(request)
            
            // 发送响应
            await sendResponse(response, to: connection)
            
            // 保持连接或关闭（简单实现中我们关闭连接）
            connection.cancel()
            break
        }
    }
    
    private func parseRequest(from data: Data) -> HTTPRequest {
        guard let requestString = String(data: data, encoding: .utf8) else {
            return HTTPRequest(method: "GET", path: "/", headers: [:], body: Data())
        }
        
        let lines = requestString.components(separatedBy: "\r\n")
        guard let firstLine = lines.first else {
            return HTTPRequest(method: "GET", path: "/", headers: [:], body: Data())
        }
        
        let parts = firstLine.components(separatedBy: .whitespaces)
        let method = parts.count > 0 ? parts[0] : "GET"
        let path = parts.count > 1 ? parts[1] : "/"
        
        // 解析头部
        var headers: [String: String] = [:]
        var bodyStartIndex = data.endIndex
        
        for (index, line) in lines.dropFirst().enumerated() {
            if line.isEmpty {
                // 空行表示头部结束，后面是 body
                let headerLines = lines.dropFirst().prefix(index)
                for headerLine in headerLines {
                    let headerParts = headerLine.components(separatedBy: ": ")
                    if headerParts.count == 2 {
                        headers[headerParts[0]] = headerParts[1]
                    }
                }
                
                // 查找 body 起始位置
                if let range = requestString.range(of: "\r\n\r\n") {
                    let bodyString = String(requestString[range.upperBound...])
                    return HTTPRequest(
                        method: method,
                        path: path,
                        headers: headers,
                        body: bodyString.data(using: .utf8) ?? Data()
                    )
                }
                break
            }
        }
        
        return HTTPRequest(method: method, path: path, headers: headers, body: Data())
    }
    
    private func sendResponse(_ response: HTTPResponse, to connection: NWConnection) async {
        var responseString = "HTTP/1.1 \(response.status) \(response.statusText)\r\n"
        
        // 添加 Content-Length 头部
        var headers = response.headers
        headers["Content-Length"] = String(response.body.count)
        
        for (key, value) in headers {
            responseString += "\(key): \(value)\r\n"
        }
        
        responseString += "\r\n"
        
        var responseData = responseString.data(using: .utf8) ?? Data()
        responseData.append(response.body)
        
        connection.send(content: responseData, completion: .contentProcessed { error in
            if let error = error {
                print("Failed to send response: \(error)")
            }
            connection.cancel()
        })
    }
}

// MARK: - HTTP Handler

struct HTTPHandler {
    let vmManager: VMManager
    
    func handleRequest(_ request: HTTPRequest) async -> HTTPResponse {
        do {
            return try await route(request)
        } catch let error as VMError {
            let errorResponse: [String: String] = ["error": error.errorDescription ?? "Unknown error"]
            let body = try? JSONSerialization.data(withJSONObject: errorResponse)
            
            return HTTPResponse(
                status: 400,
                statusText: "Bad Request",
                headers: ["Content-Type": "application/json"],
                body: body ?? Data()
            )
        } catch {
            let errorResponse: [String: String] = ["error": error.localizedDescription]
            let body = try? JSONSerialization.data(withJSONObject: errorResponse)
            
            return HTTPResponse(
                status: 500,
                statusText: "Internal Server Error",
                headers: ["Content-Type": "application/json"],
                body: body ?? Data()
            )
        }
    }
    
    // MARK: - Routes
    
    private func route(_ request: HTTPRequest) async throws -> HTTPResponse {
        let path = request.path
        let method = request.method
        
        // 健康检查
        if path == "/health" && method == "GET" {
            let response = ["status": "ok"]
            let body = try JSONSerialization.data(withJSONObject: response)
            
            return HTTPResponse(
                status: 200,
                statusText: "OK",
                headers: ["Content-Type": "application/json"],
                body: body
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
                return HTTPResponse(status: 400, statusText: "Bad Request", headers: [:], body: Data())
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
        }
        
        return HTTPResponse(status: 404, statusText: "Not Found", headers: [:], body: Data())
    }
    
    // MARK: - VM Operations
    
    private func createVM(_ request: HTTPRequest) async throws -> HTTPResponse {
        // 解析配置 - 手动解析而不是依赖 Codable 以避免问题
        let json = try JSONSerialization.jsonObject(with: request.body) as? [String: Any]
        
        var config = VMConfig()
        
        if let id = json?["id"] as? String {
            config.id = id
        }
        
        if let ipswPath = json?["ipswPath"] as? String {
            config.ipswPath = ipswPath
        }
        
        if let resolutionDict = json?["resolution"] as? [String: Int],
           let width = resolutionDict["width"],
           let height = resolutionDict["height"] {
            config.resolution = Resolution(width: width, height: height)
        }
        
        if let cpuCount = json?["cpuCount"] as? Int {
            config.cpuCount = cpuCount
        }
        
        if let memoryMB = json?["memoryMB"] as? Int {
            config.memoryMB = memoryMB
        }
        
        let info = try await vmManager.createVM(config: config)
        
        // 手动 JSON 编码以避免 Codable 问题
        let infoDict: [String: Any] = [
            "id": info.id,
            "status": info.status.rawValue,
            "resolution": [
                "width": info.resolution.width,
                "height": info.resolution.height
            ],
            "createdAt": ISO8601DateFormatter().string(from: info.createdAt)
        ]
        
        let body = try JSONSerialization.data(withJSONObject: infoDict)
        
        return HTTPResponse(
            status: 201,
            statusText: "Created",
            headers: ["Content-Type": "application/json"],
            body: body
        )
    }
    
    private func listVMs() async throws -> HTTPResponse {
        let vms = await vmManager.listVMs()
        
        // 手动构建 JSON 数组
        var vmDicts: [[String: Any]] = []
        for vm in vms {
            let dict: [String: Any] = [
                "id": vm.id,
                "status": vm.status.rawValue,
                "resolution": [
                    "width": vm.resolution.width,
                    "height": vm.resolution.height
                ],
                "createdAt": ISO8601DateFormatter().string(from: vm.createdAt)
            ]
            vmDicts.append(dict)
        }
        
        let body = try JSONSerialization.data(withJSONObject: vmDicts)
        
        return HTTPResponse(
            status: 200,
            statusText: "OK",
            headers: ["Content-Type": "application/json"],
            body: body
        )
    }
    
    private func getVM(_ vmId: String) async throws -> HTTPResponse {
        let info = try await vmManager.getVM(id: vmId)
        
        let infoDict: [String: Any] = [
            "id": info.id,
            "status": info.status.rawValue,
            "resolution": [
                "width": info.resolution.width,
                "height": info.resolution.height
            ],
            "createdAt": ISO8601DateFormatter().string(from: info.createdAt)
        ]
        
        let body = try JSONSerialization.data(withJSONObject: infoDict)
        
        return HTTPResponse(
            status: 200,
            statusText: "OK",
            headers: ["Content-Type": "application/json"],
            body: body
        )
    }
    
    private func deleteVM(_ vmId: String) async throws -> HTTPResponse {
        try await vmManager.deleteVM(id: vmId)
        
        return HTTPResponse(
            status: 204,
            statusText: "No Content",
            headers: [:],
            body: Data()
        )
    }
    
    private func restartVM(_ vmId: String) async throws -> HTTPResponse {
        try await vmManager.restartVM(id: vmId)
        let info = try await vmManager.getVM(id: vmId)
        
        let infoDict: [String: Any] = [
            "id": info.id,
            "status": info.status.rawValue,
            "resolution": [
                "width": info.resolution.width,
                "height": info.resolution.height
            ],
            "createdAt": ISO8601DateFormatter().string(from: info.createdAt)
        ]
        
        let body = try JSONSerialization.data(withJSONObject: infoDict)
        
        return HTTPResponse(
            status: 200,
            statusText: "OK",
            headers: ["Content-Type": "application/json"],
            body: body
        )
    }
    
    private func captureScreen(_ vmId: String) async throws -> HTTPResponse {
        let imageData = try await vmManager.captureScreen(id: vmId)
        
        return HTTPResponse(
            status: 200,
            statusText: "OK",
            headers: ["Content-Type": "image/jpeg"],
            body: imageData
        )
    }
    
    private func sendInput(_ vmId: String, _ request: HTTPRequest) async throws -> HTTPResponse {
        let json = try JSONSerialization.jsonObject(with: request.body) as? [String: Any]
        guard let type = json?["type"] as? String else {
            throw VMError.virtualizationFailed("Input type required")
        }
        
        switch type {
        case "touch":
            guard let touchDict = json?["touch"] as? [String: Any],
                  let x = touchDict["x"] as? Double,
                  let y = touchDict["y"] as? Double,
                  let phaseString = touchDict["phase"] as? String,
                  let phase = TouchEvent.TouchPhase(rawValue: phaseString) else {
                throw VMError.virtualizationFailed("Invalid touch event")
            }
            
            let touchEvent = TouchEvent(x: x, y: y, phase: phase)
            try await vmManager.sendTouch(id: vmId, event: touchEvent)
            
        case "key":
            guard let keyDict = json?["key"] as? [String: Any],
                  let keyCode = keyDict["keyCode"] as? Int,
                  let isDown = keyDict["isDown"] as? Bool else {
                throw VMError.virtualizationFailed("Invalid key event")
            }
            
            let keyEvent = KeyEvent(keyCode: keyCode, isDown: isDown)
            try await vmManager.sendKey(id: vmId, event: keyEvent)
            
        case "text":
            guard let text = json?["text"] as? String else {
                throw VMError.virtualizationFailed("Text required")
            }
            
            try await vmManager.sendText(id: vmId, text: text)
            
        default:
            throw VMError.virtualizationFailed("Unknown input type: \(type)")
        }
        
        let response = ["status": "ok"]
        let body = try JSONSerialization.data(withJSONObject: response)
        
        return HTTPResponse(
            status: 200,
            statusText: "OK",
            headers: ["Content-Type": "application/json"],
            body: body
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
    let statusText: String
    let headers: [String: String]
    let body: Data
    
    init(status: Int, statusText: String = "", headers: [String: String] = [:], body: Data = Data()) {
        self.status = status
        self.statusText = statusText.isEmpty ? HTTPResponse.defaultStatusText(for: status) : statusText
        self.headers = headers
        self.body = body
    }
    
    private static func defaultStatusText(for status: Int) -> String {
        switch status {
        case 200: return "OK"
        case 201: return "Created"
        case 204: return "No Content"
        case 400: return "Bad Request"
        case 404: return "Not Found"
        case 500: return "Internal Server Error"
        default: return "Unknown"
        }
    }
}
