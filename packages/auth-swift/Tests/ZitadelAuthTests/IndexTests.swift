import Testing

@testable import ZitadelAuth

private let sharedErrorCodes = [
    "assurance_required", "callback_invalid", "config_invalid", "credential_failed", "issuer_mismatch",
    "issuer_not_allowed", "login_refused", "login_required", "permission_missing", "proof_invalid",
    "proof_limit_reached", "proof_repeated", "renewal_refused", "server_refused", "server_unavailable",
    "session_too_large", "store_unavailable", "token_expired", "token_invalid", "try_again", "webhook_invalid",
]

@Test private func HasTheSameErrorCodes() {
    #expect(ZitadelErrorCode.allCases.map(\.rawValue).sorted() == sharedErrorCodes.sorted())
}

@Test private func ServesTheHostedProxyUnderTheSamePath() {
    #expect(ZitadelHostedProxy.path == "/__nextgen")
}
