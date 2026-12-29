import Foundation
import Testing

@testable import ZitadelAuth

private let sharedErrorCodes = [
    "assurance_required", "callback_invalid", "config_invalid", "credential_failed", "issuer_mismatch",
    "issuer_not_allowed", "login_refused", "login_required", "permission_missing", "proof_invalid",
    "proof_limit_reached", "proof_repeated", "renewal_refused", "server_refused", "server_unavailable",
    "session_too_large", "store_unavailable", "token_expired", "token_invalid", "try_again", "webhook_invalid",
]

private let sharedVariables = [
    "ZITADEL_ISSUER", "ZITADEL_CLIENT_ID", "ZITADEL_CLIENT_SECRET", "ZITADEL_REDIRECT_URL", "ZITADEL_SECRET",
    "ZITADEL_SESSION_IDLE", "ZITADEL_SESSION_MAX", "ZITADEL_URL", "ZITADEL_PROJECT_ID", "ZITADEL_PROJECT_SECRET",
]

private let sharedCookieParts = ["session", "attempt", "logout"]

private let sharedCacheKeys = [
    "zitadel:keys:", "zitadel:metadata:", "zitadel:token:", "zitadel:renewal:", "zitadel:introspection:",
    "zitadel:attempt:", "zitadel:replay:", "zitadel:mcp:", "zitadel:mcp:question:",
]

private let sourceText: String = {
    let root = URL(fileURLWithPath: #filePath)
        .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
        .appending(path: "Sources")
    let files = FileManager.default.enumerator(at: root, includingPropertiesForKeys: nil)?
        .compactMap { $0 as? URL } ?? []
    return files.filter { $0.pathExtension == "swift" }
        .compactMap { try? String(contentsOf: $0, encoding: .utf8) }
        .joined(separator: "\n")
}()

@Test private func HasTheSameErrorCodes() {
    #expect(ZitadelErrorCode.allCases.map(\.rawValue).sorted() == sharedErrorCodes.sorted())
}

@Test private func ReadsTheSameVariables() {
    for name in sharedVariables { #expect(sourceText.contains("\"\(name)\""), "\(name)") }
}

@Test private func SplitsTheSessionCookieInTheSameWay() {
    #expect(sourceText.contains("4000"))
}

@Test private func NamesTheCookiesTheSame() {
    for part in sharedCookieParts { #expect(sourceText.contains("\"\(part)\""), "\(part)") }
}

@Test private func UsesTheSameCacheKeys() {
    for prefix in sharedCacheKeys { #expect(sourceText.contains(prefix), "\(prefix)") }
}

@Test private func ServesTheHostedProxyUnderTheSamePath() {
    #expect(ZitadelHostedProxy.path == "/__nextgen")
}
