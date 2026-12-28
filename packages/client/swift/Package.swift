// swift-tools-version: 6.0
// SPDX-License-Identifier: MIT

import Foundation
import PackageDescription

/* Warnings are errors in the package's own debug builds (make, CI), switched on
   by SWIFT_SDK_STRICT_WARNINGS. They are not part of the manifest a consumer
   resolves: SwiftPM refuses to resolve a versioned dependency whose manifest
   carries unsafeFlags, so the flags exist only while the variable is set.
   Deprecation warnings stay warnings: the generated models reference their own
   deprecated members inside synthesized init/encode/decode methods, and Swift
   has no per-call suppression, so the build would fail wholesale whenever a
   property or schema is marked `deprecated: true`. `-Wwarning` downgrades the
   named diagnostic group back to a warning even with `-warnings-as-errors`
   set globally (Swift 5.10+). */
let strictSettings: [SwiftSetting] =
    ProcessInfo.processInfo.environment["SWIFT_SDK_STRICT_WARNINGS"] == nil
    ? []
    : [
        .unsafeFlags(
            [
                "-warnings-as-errors",
                "-Wwarning", "DeprecatedDeclaration"
            ],
            .when(configuration: .debug)
        )
    ]

let package = Package(
    name: "ZitadelClient",
    platforms: [
        .macOS(.v13),
        .iOS(.v16),
        .tvOS(.v16),
        .watchOS(.v9)
    ],
    products: [
        .library(
            name: "ZitadelClient",
            targets: ["ZitadelClient"]
        )
    ],
    dependencies: [
        /* The logger of LoggingCallHook. SwiftPM has no optional dependency for a tools version
           6.0 manifest; swift-log is an API only and nothing is logged until that hook is set. */
        .package(url: "https://github.com/apple/swift-log", from: "1.6.0"),
        .package(url: "https://github.com/swiftlang/swift-docc-plugin", from: "1.3.0")
    ],
    targets: [
        .target(
            name: "ZitadelClient",
            dependencies: [
                .product(name: "Logging", package: "swift-log")
            ],
            path: "Sources",
            swiftSettings: strictSettings
        ),
    ],
    // Swift 6 strict concurrency mode is enabled at the toolchain level
    // (swift 6.x targets); generated authenticator/AnyCodable templates
    // use class hierarchies + Any that aren't Sendable-compatible without
    // significant refactor. Keep on v5 mode for now.
    swiftLanguageModes: [.v5]
)
