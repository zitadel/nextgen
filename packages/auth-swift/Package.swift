// swift-tools-version:6.0
import PackageDescription

let package = Package(
    name: "auth-swift",
    platforms: [.macOS(.v14)],
    products: [
        .library(name: "ZitadelAuth", targets: ["ZitadelAuth"]),
        .library(name: "ZitadelAuthTestKit", targets: ["ZitadelAuthTestKit"]),
    ],
    dependencies: [
        .package(url: "https://github.com/apple/swift-crypto.git", "4.0.0"..<"6.0.0")
    ],
    targets: [
        // The system libcurl, for requests to a checked address.
        .target(name: "CZitadelCurl", linkerSettings: [.linkedLibrary("curl")]),
        .target(
            name: "ZitadelAuth",
            dependencies: [
                "CZitadelCurl",
                .product(name: "Crypto", package: "swift-crypto"),
                .product(name: "_CryptoExtras", package: "swift-crypto"),
            ]),
        .target(name: "ZitadelAuthTestKit", dependencies: ["ZitadelAuth"]),
        .testTarget(name: "ZitadelAuthTests", dependencies: ["ZitadelAuth", "ZitadelAuthTestKit"]),
    ]
)
