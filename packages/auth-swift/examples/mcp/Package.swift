// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "ZitadelAuthExampleMCP",
    platforms: [.macOS(.v14)],
    dependencies: [
        .package(path: "../.."),
        .package(path: "../../mcp-adapter"),
        .package(url: "https://github.com/modelcontextprotocol/swift-sdk.git", from: "1.0.0"),
        .package(url: "https://github.com/hummingbird-project/hummingbird.git", from: "2.30.0"),
    ],
    targets: [
        .executableTarget(
            name: "TodoServer",
            dependencies: [
                .product(name: "ZitadelAuth", package: "auth-swift"),
                .product(name: "ZitadelAuthMCP", package: "mcp-adapter"),
                .product(name: "MCP", package: "swift-sdk"),
                .product(name: "Hummingbird", package: "hummingbird"),
            ])
    ]
)
