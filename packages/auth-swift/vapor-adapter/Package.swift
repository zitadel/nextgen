// swift-tools-version: 6.0
import PackageDescription

let package = Package(
    name: "ZitadelAuthVapor",
    platforms: [.macOS(.v14)],
    products: [.library(name: "ZitadelAuthVapor", targets: ["ZitadelAuthVapor"])],
    dependencies: [
        .package(path: ".."),
        .package(url: "https://github.com/vapor/vapor.git", from: "4.122.4"),
    ],
    targets: [
        .target(
            name: "ZitadelAuthVapor",
            dependencies: [
                .product(name: "ZitadelAuth", package: "auth-swift"),
                .product(name: "Vapor", package: "vapor"),
            ]),
        .testTarget(
            name: "ZitadelAuthVaporTests",
            dependencies: ["ZitadelAuthVapor", .product(name: "VaporTesting", package: "vapor")]),
    ]
)
