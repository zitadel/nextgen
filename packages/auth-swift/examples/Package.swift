// swift-tools-version: 6.0
import PackageDescription

// The web, API and hosted login examples. `mcp` is a package of its own.
let example: (String) -> Target = { name in
    .executableTarget(
        name: name,
        dependencies: [
            .product(name: "ZitadelAuth", package: "auth-swift"),
            .product(name: "ZitadelAuthHummingbird", package: "hummingbird-adapter"),
            .product(name: "Hummingbird", package: "hummingbird"),
        ],
        path: "\(name)/Sources")
}

let package = Package(
    name: "ZitadelAuthExamples",
    platforms: [.macOS(.v14)],
    dependencies: [
        .package(path: ".."),
        .package(path: "../hummingbird-adapter"),
        .package(url: "https://github.com/hummingbird-project/hummingbird.git", from: "2.30.0"),
    ],
    targets: ["web", "api", "hosted"].map(example)
)
