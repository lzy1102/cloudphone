import Foundation

/// 输入处理器
/// 处理触控、键盘、手势等输入事件
final class InputHandler {
    // HID 键码映射表
    // 参考: https://developer.apple.com/documentation/hiddriverkit/iosurface
    static let keyCodeMap: [String: Int] = [
        // 字母键
        "a": 0x04, "b": 0x05, "c": 0x06, "d": 0x07, "e": 0x08,
        "f": 0x09, "g": 0x0A, "h": 0x0B, "i": 0x0C, "j": 0x0D,
        "k": 0x0E, "l": 0x0F, "m": 0x10, "n": 0x11, "o": 0x12,
        "p": 0x13, "q": 0x14, "r": 0x15, "s": 0x16, "t": 0x17,
        "u": 0x18, "v": 0x19, "w": 0x1A, "x": 0x1B, "y": 0x1C,
        "z": 0x1D,

        // 数字键
        "1": 0x1E, "2": 0x1F, "3": 0x20, "4": 0x21, "5": 0x22,
        "6": 0x23, "7": 0x24, "8": 0x25, "9": 0x26, "0": 0x27,

        // 特殊键
        "enter": 0x28, "escape": 0x29, "backspace": 0x2A, "tab": 0x2B,
        "space": 0x2C, "minus": 0x2D, "equal": 0x2E, "left_bracket": 0x2F,
        "right_bracket": 0x30, "backslash": 0x31, "semicolon": 0x33,
        "quote": 0x34, "grave": 0x35, "comma": 0x36, "period": 0x37,
        "slash": 0x38,

        // 功能键
        "f1": 0x3A, "f2": 0x3B, "f3": 0x3C, "f4": 0x3D,
        "f5": 0x3E, "f6": 0x3F, "f7": 0x40, "f8": 0x41,
        "f9": 0x42, "f10": 0x43, "f11": 0x44, "f12": 0x45,

        // 方向键
        "right": 0x4F, "left": 0x50, "down": 0x51, "up": 0x52,

        // 修饰键
        "left_control": 0xE0, "left_shift": 0xE1, "left_alt": 0xE2,
        "left_gui": 0xE3, "right_control": 0xE4, "right_shift": 0xE5,
        "right_alt": 0xE6, "right_gui": 0xE7
    ]

    /// 获取字符的 HID 键码
    static func keyCode(for char: Character) -> Int? {
        let key = char.lowercased()
        return keyCodeMap[key]
    }

    /// 获取特殊键的 HID 键码
    static func keyCode(forSpecial key: String) -> Int? {
        return keyCodeMap[key.lowercased()]
    }
}

// MARK: - Touch Event Builder

/// 触控事件构建器
/// 支持构建复杂的手势序列
struct TouchEventBuilder {
    var events: [TouchEvent] = []

    /// 添加单次点击
    mutating func tap(x: Double, y: Double) {
        events.append(TouchEvent(x: x, y: y, phase: .began))
        events.append(TouchEvent(x: x, y: y, phase: .ended))
    }

    /// 添加双击
    mutating func doubleTap(x: Double, y: Double) {
        tap(x: x, y: y)
        tap(x: x, y: y)
    }

    /// 添加长按
    mutating func longPress(x: Double, y: Double, duration: TimeInterval = 0.5) {
        events.append(TouchEvent(x: x, y: y, phase: .began))
        // 实际实现中需要添加延迟
        events.append(TouchEvent(x: x, y: y, phase: .ended))
    }

    /// 添加滑动
    mutating func swipe(fromX: Double, fromY: Double, toX: Double, toY: Double, steps: Int = 10) {
        events.append(TouchEvent(x: fromX, y: fromY, phase: .began))

        for i in 1..<steps {
            let progress = Double(i) / Double(steps)
            let x = fromX + (toX - fromX) * progress
            let y = fromY + (toY - fromY) * progress
            events.append(TouchEvent(x: x, y: y, phase: .moved))
        }

        events.append(TouchEvent(x: toX, y: toY, phase: .ended))
    }

    /// 添加捏合手势
    mutating func pinch(
        centerX: Double, centerY: Double,
        startDistance: Double, endDistance: Double,
        steps: Int = 10
    ) {
        // 双指捏合需要两个触控点
        // 这里简化为单指事件序列
        // 实际实现需要多点触控支持
    }

    /// 构建事件序列
    func build() -> [TouchEvent] {
        return events
    }
}

// MARK: - Gesture Recognizer

/// 手势识别器
/// 将触控事件序列转换为手势
struct GestureRecognizer {
    /// 识别手势类型
    static func recognize(events: [TouchEvent]) -> Gesture? {
        guard !events.isEmpty else { return nil }

        let firstEvent = events.first!
        let lastEvent = events.last!

        // 单击
        if events.count == 2 &&
           firstEvent.phase == .began &&
           lastEvent.phase == .ended &&
           distance(firstEvent, lastEvent) < 10 {
            return .tap(x: firstEvent.x, y: firstEvent.y)
        }

        // 滑动
        if events.count > 2 &&
           firstEvent.phase == .began &&
           lastEvent.phase == .ended &&
           distance(firstEvent, lastEvent) > 50 {
            return .swipe(
                fromX: firstEvent.x, fromY: firstEvent.y,
                toX: lastEvent.x, toY: lastEvent.y
            )
        }

        return nil
    }

    private static func distance(_ a: TouchEvent, _ b: TouchEvent) -> Double {
        let dx = a.x - b.x
        let dy = a.y - b.y
        return (dx * dx + dy * dy).squareRoot()
    }
}

enum Gesture {
    case tap(x: Double, y: Double)
    case doubleTap(x: Double, y: Double)
    case longPress(x: Double, y: Double)
    case swipe(fromX: Double, fromY: Double, toX: Double, toY: Double)
    case pinch(centerX: Double, centerY: Double, scale: Double)
}
