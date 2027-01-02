// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "ZitadelAuthHummingbird",
    platforms: [.macOS(.v14)],
    products: [.library(name: "ZitadelAuthHummingbird", targets: ["ZitadelAuthHummingbird"])],
    dependencies: [
        .package(path: ".."),
        .package(url: "https://github.com/hummingbird-project/hummingbird.git", from: "2.30.0"),
    ],
    targets: [
        .target(
            name: "ZitadelAuthHummingbird",
            dependencies: [
                .product(name: "ZitadelAuth", package: "auth-swift"),
                .product(name: "Hummingbird", package: "hummingbird"),
            ]),
        .testTarget(
            name: "ZitadelAuthHummingbirdTests",
            dependencies: [
                "ZitadelAuthHummingbird",
                .product(name: "HummingbirdTesting", package: "hummingbird"),
            ]),
    ]
)
