// swift-tools-version: 6.0
import PackageDescription

// End-to-end specs: the library, its Hummingbird adapter and its MCP adapter against the
// mock OAuth server in Docker.
let package = Package(
    name: "ZitadelAuthSpecs",
    platforms: [.macOS(.v15)],
    dependencies: [
        .package(path: ".."),
        .package(path: "../hummingbird-adapter"),
        .package(path: "../mcp-adapter"),
        .package(url: "https://github.com/apple/swift-crypto.git", "4.0.0"..<"6.0.0"),
        .package(url: "https://github.com/hummingbird-project/hummingbird.git", from: "2.30.0"),
        .package(url: "https://github.com/modelcontextprotocol/swift-sdk.git", from: "1.0.0"),
    ],
    targets: [
        .testTarget(
            name: "ZitadelAuthSpecs",
            dependencies: [
                .product(name: "ZitadelAuth", package: "auth-swift"),
                .product(name: "ZitadelAuthTestKit", package: "auth-swift"),
                .product(name: "ZitadelAuthHummingbird", package: "hummingbird-adapter"),
                .product(name: "ZitadelAuthMCP", package: "mcp-adapter"),
                .product(name: "Crypto", package: "swift-crypto"),
                .product(name: "Hummingbird", package: "hummingbird"),
                .product(name: "MCP", package: "swift-sdk"),
            ],
            path: "Tests")
    ]
)
