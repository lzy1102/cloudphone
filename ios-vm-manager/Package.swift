// swift-tools-version: 5.9
import PackageDescription

let package = Package(
    name: "iOSVMManager",
    platforms: [
        .macOS(.v14)
    ],
    products: [
        .executable(name: "ios-vm-manager", targets: ["iOSVMManager"])
    ],
    dependencies: [
        .package(url: "https://github.com/apple/swift-async-algorithms.git", from: "1.0.0"),
        .package(url: "https://github.com/swift-server/swift-openapi-generator.git", from: "1.0.0"),
        .package(url: "https://github.com/apple/swift-protobuf.git", from: "1.0.0"),
    ],
    targets: [
        .executableTarget(
            name: "iOSVMManager",
            dependencies: [
                .product(name: "AsyncAlgorithms", package: "swift-async-algorithms"),
            ],
            path: "Sources/iOSVMManager"
        ),
    ]
)
