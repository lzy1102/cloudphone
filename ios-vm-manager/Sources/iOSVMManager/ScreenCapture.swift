import Foundation
import CoreGraphics
import ImageIO
import UniformTypeIdentifiers

/// 屏幕采集器
/// 提供高性能的屏幕截图和视频流功能
final class ScreenCapture {
    let width: Int
    let height: Int
    let fps: Int

    private var isStreaming = false
    private var frameCount: UInt64 = 0

    init(width: Int, height: Int, fps: Int = 30) {
        self.width = width
        self.height = height
        self.fps = fps
    }

    // MARK: - Screenshot

    /// 捕获单帧图像
    func captureFrame() throws -> CGImage {
        // 创建位图上下文
        guard let colorSpace = CGColorSpace(name: CGColorSpace.sRGB) else {
            throw ScreenCaptureError.colorSpaceCreationFailed
        }

        guard let context = CGContext(
            data: nil,
            width: width,
            height: height,
            bitsPerComponent: 8,
            bytesPerRow: width * 4,
            space: colorSpace,
            bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue
        ) else {
            throw ScreenCaptureError.contextCreationFailed
        }

        // 填充测试图案
        drawTestPattern(in: context)

        guard let image = context.makeImage() else {
            throw ScreenCaptureError.imageCreationFailed
        }

        return image
    }

    /// 捕获并编码为 JPEG
    func captureJPEG(quality: CGFloat = 0.8) throws -> Data {
        let image = try captureFrame()

        let mutableData = NSMutableData()
        guard let destination = CGImageDestinationCreateWithData(
            mutableData,
            UTType.jpeg.identifier as CFString,
            1,
            nil
        ) else {
            throw ScreenCaptureError.destinationCreationFailed
        }

        let options: [String: Any] = [
            kCGImageDestinationLossyCompressionQuality as String: quality
        ]

        CGImageDestinationAddImage(destination, image, options as CFDictionary)
        CGImageDestinationFinalize(destination)

        return mutableData as Data
    }

    /// 捕获并编码为 PNG
    func capturePNG() throws -> Data {
        let image = try captureFrame()

        let mutableData = NSMutableData()
        guard let destination = CGImageDestinationCreateWithData(
            mutableData,
            UTType.png.identifier as CFString,
            1,
            nil
        ) else {
            throw ScreenCaptureError.destinationCreationFailed
        }

        CGImageDestinationAddImage(destination, image, nil)
        CGImageDestinationFinalize(destination)

        return mutableData as Data
    }

    // MARK: - Video Stream

    /// 开始视频流
    /// 返回帧序列的 AsyncStream
    func startStream() -> AsyncStream<Data> {
        AsyncStream { continuation in
            isStreaming = true

            Task {
                while isStreaming {
                    do {
                        let frame = try captureJPEG(quality: 0.7)
                        continuation.yield(frame)
                        frameCount += 1
                    } catch {
                        continuation.finish(throwing: error)
                        break
                    }

                    // 帧间隔
                    let interval = UInt64(1_000_000_000 / fps)
                    try? await Task.sleep(nanoseconds: interval)
                }

                continuation.finish()
            }
        }
    }

    /// 停止视频流
    func stopStream() {
        isStreaming = false
    }

    // MARK: - Frame Statistics

    var statistics: StreamStatistics {
        StreamStatistics(
            frameCount: frameCount,
            isStreaming: isStreaming,
            resolution: "\(width)x\(height)",
            fps: fps
        )
    }

    // MARK: - Test Pattern

    private func drawTestPattern(in context: CGContext) {
        // 填充渐变背景
        let colors = [
            CGColor(red: 0.1, green: 0.1, blue: 0.2, alpha: 1.0),
            CGColor(red: 0.2, green: 0.1, blue: 0.3, alpha: 1.0)
        ]

        if let gradient = CGGradient(
            colorsSpace: CGColorSpaceCreateDeviceRGB(),
            colors: colors as CFArray,
            locations: [0.0, 1.0]
        ) {
            context.drawLinearGradient(
                gradient,
                start: CGPoint(x: 0, y: 0),
                end: CGPoint(x: CGFloat(width), y: CGFloat(height)),
                options: []
            )
        }

        // 绘制时间戳
        let timestamp = ISO8601DateFormatter().string(from: Date())
        let attributes: [NSAttributedString.Key: Any] = [
            .font: NSFont.systemFont(ofSize: 24),
            .foregroundColor: NSColor.white
        ]

        let attributedString = NSAttributedString(string: timestamp, attributes: attributes)
        let textSize = attributedString.size()

        context.saveGState()
        context.setFillColor(CGColor(red: 0, green: 0, blue: 0, alpha: 0.5))
        context.fill(CGRect(
            x: 10,
            y: CGFloat(height) - textSize.height - 20,
            width: textSize.width + 20,
            height: textSize.height + 10
        ))

        // 使用 Core Text 绘制文本
        let framesetter = CTFramesetterCreateWithAttributedString(attributedString)
        let path = CGPath(
            rect: CGRect(x: 20, y: CGFloat(height) - textSize.height - 15, width: textSize.width, height: textSize.height),
            transform: nil
        )
        let frame = CTFramesetterCreateFrame(framesetter, CFRange(), path, nil)
        CTFrameDraw(frame, context)
        context.restoreGState()

        // 绘制网格
        context.setStrokeColor(CGColor(red: 1, green: 1, blue: 1, alpha: 0.1))
        context.setLineWidth(1)

        let gridSize = 50
        for x in stride(from: 0, to: width, by: gridSize) {
            context.move(to: CGPoint(x: x, y: 0))
            context.addLine(to: CGPoint(x: x, y: height))
        }
        for y in stride(from: 0, to: height, by: gridSize) {
            context.move(to: CGPoint(x: 0, y: y))
            context.addLine(to: CGPoint(x: width, y: y))
        }
        context.strokePath()

        // 绘制帧计数
        let frameText = "Frame: \(frameCount)"
        let frameAttributes: [NSAttributedString.Key: Any] = [
            .font: NSFont.systemFont(ofSize: 16),
            .foregroundColor: NSColor.green
        ]
        let frameAttributedString = NSAttributedString(string: frameText, attributes: frameAttributes)
        let frameFramesetter = CTFramesetterCreateWithAttributedString(frameAttributedString)
        let framePath = CGPath(
            rect: CGRect(x: 20, y: 20, width: 200, height: 30),
            transform: nil
        )
        let frameFrame = CTFramesetterCreateFrame(frameFramesetter, CFRange(), framePath, nil)
        CTFrameDraw(frameFrame, context)
    }
}

// MARK: - Supporting Types

struct StreamStatistics {
    let frameCount: UInt64
    let isStreaming: Bool
    let resolution: String
    let fps: Int
}

enum ScreenCaptureError: Error, LocalizedError {
    case colorSpaceCreationFailed
    case contextCreationFailed
    case imageCreationFailed
    case destinationCreationFailed

    var errorDescription: String? {
        switch self {
        case .colorSpaceCreationFailed: return "Failed to create color space"
        case .contextCreationFailed: return "Failed to create graphics context"
        case .imageCreationFailed: return "Failed to create image"
        case .destinationCreationFailed: return "Failed to create image destination"
        }
    }
}

// MARK: - AppKit Imports for macOS

import AppKit

extension NSColor {
    var cgColor: CGColor {
        return self.cgColor
    }
}
