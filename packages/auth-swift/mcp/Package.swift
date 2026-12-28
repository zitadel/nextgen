// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "ZitadelAuthMCP",
    platforms: [.macOS(.v14)],
    products: [.library(name: "ZitadelAuthMCP", targets: ["ZitadelAuthMCP"])],
    dependencies: [
        .package(path: ".."),
        .package(url: "https://github.com/modelcontextprotocol/swift-sdk.git", from: "1.0.0"),
        .package(url: "https://github.com/swift-server/async-http-client.git", from: "1.37.1"),
    ],
    targets: [
        .target(
            name: "ZitadelAuthMCP",
            dependencies: [
                .product(name: "ZitadelAuth", package: "auth-swift"),
                .product(name: "MCP", package: "swift-sdk"),
                .product(name: "AsyncHTTPClient", package: "async-http-client"),
            ])
    ]
)
