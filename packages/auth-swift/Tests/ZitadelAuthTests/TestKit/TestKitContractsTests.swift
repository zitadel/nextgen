import Crypto
import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private func passes(_ list: [ZitadelContractCase]...) async throws {
    for one in list.joined() {
        do {
            try await one.run()
        } catch {
            Issue.record("\(one.name): \(error)")
        }
    }
}

private func secret() throws -> ZitadelSecret { try ZitadelSecret(String(repeating: "s", count: 32)) }

private func sealer() throws -> ZitadelSealer { try ZitadelSealer([try secret()]) }

private let lifetime = ZitadelLifetime(idleSeconds: 3600, maxSeconds: 86_400)

private func signer() throws -> ZitadelPemSigner {
    try ZitadelPemSigner(
        pem: P256.Signing.PrivateKey().pemRepresentation, algorithm: "ES256", keyId: try ZitadelKeyId("k1"))
}

private struct Hook: ZitadelLoginHook {
    func afterLogin(_ session: ZitadelUserSession) async throws -> ZitadelUserSession { session }
}

private func signedRequest(_ signer: any ZitadelSigner) async throws -> ZitadelHttpRequest {
    try await ZitadelHttpSignatureSender(signer).prove(
        ZitadelHttpRequest(method: "POST", url: "https://api.example.com/", body: Data("{}".utf8)), token: nil,
        nonce: nil)
}

@Test private func ApplicationContracts() async throws {
    let issuer = ZitadelFakeIssuer()
    let auth = try ZitadelAuth(issuer.config(), options: ZitadelAuthOptions(services: issuer.services))
    let token = try ZitadelAccessToken(try await issuer.token())
    let audience = try ZitadelAudience(issuer.clientId)
    let name = try ZitadelIssuer(issuer.issuer)
    let keys = ZitadelKeySet(url: "\(issuer.issuer)/keys", services: issuer.services)
    let logout = try ZitadelAuth(
        issuer.config(),
        options: ZitadelAuthOptions(
            services: issuer.services,
            sessionSource: ZitadelStoredSession(
                store: ZitadelMemoryStore(), sealer: try sealer(), lifetime: lifetime)))
    let receiver = try logout.logout.backChannel()
    try await passes(
        zitadelTokenSourceContract { auth.tokens.service() },
        zitadelLoginHookContract { Hook() },
        zitadelLogoutReceiverContract { receiver },
        zitadelTokenVerifierContract(
            {
                ZitadelLocalVerifier(
                    keys: { { try await keys.keys($0) } }, dialect: auth.dialect, clock: issuer.clock)
            }, valid: token, expecting: ZitadelExpectation(issuer: name, audiences: [audience])),
        zitadelGuardContract { try auth.guards.login() },
        zitadelDialectContract { ZitadelV4Dialect() },
        zitadelDialectContract { ZitadelV5Dialect() })
}

@Test private func CredentialAndGrantContracts() async throws {
    let client = try ZitadelClientId("c")
    let hidden = try secret()
    let key = try signer()
    try await passes(
        zitadelCredentialContract { ZitadelPublicCredential(client) },
        zitadelCredentialContract { ZitadelSecretCredential(client, hidden) },
        zitadelGrantContract { ZitadelServiceGrant() },
        zitadelGrantContract {
            ZitadelCodeGrant(code: "c", verifier: "v", redirectURL: "https://app.example.com/cb")
        },
        zitadelGrantContract { ZitadelRefreshGrant(try ZitadelRefreshToken("r")) },
        zitadelGrantContract {
            ZitadelAssertionGrant(signer: key, subject: "u", audience: "https://id.example.com")
        })
}

@Test private func DeciderContract() async throws {
    let principal = try ZitadelV4Dialect().principal(
        ZitadelJSONObject([("sub", "a")]), token: try ZitadelAccessToken("t"))
    let question = ZitadelQuestion(principal: principal, subject: .role(try ZitadelRole("r")))
    try await passes(zitadelDeciderContract({ ZitadelRoleDecider() }, questions: [question]))
}

private let jwePrivateKeyPem = #"""
    -----BEGIN PRIVATE KEY-----
    MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQDhsvRvmAqU/WfV
    YAAUTL/IAxriV2B1qRbLSULfA7FQafWrOQo35/HZ1x5SGjZkEJE/4DO51pFBcvo2
    ++vBwbY2DZq4xerSjHiRivAJFWxg0dnp+VRTMzNMA2d2DQpepclv6BluSHLOxep4
    0Y/KOJcFQ9hQ8nq2oi0NQ20Z225P122DiX/SR6myhkp0tJgtf5ONRZl8FMTP2Bh0
    0/KuK+S98O5H324CTWYuHfF2tv9wDELeZY9YUnyiiSOstgOZ5MOOLOQspYY+rxf6
    ox9Ga9GtqhuDwCOxkmg9clyPzSYd6Qi6wSElnozF7nuiugDn8ZwMPn90Wc3L9usC
    K6FU4MmxAgMBAAECggEAFiP1AKF8oEL/lZn2SAeDZL6RO5TwvHoa51RHgBMfqNDM
    LcDJtNRHEGSe79TscwKBDTAUQu2+kBoUW6J47SfwlPreq7OWppLrHPPxOiLk39aW
    NvKjiAnkxVcsJhN/aet/iD/PhtcKlCgsKS/9mAvXHMgcB0zSJupf2wY7RKcW+jPr
    t6RMLs2AKYox5rfop+vj9ImWtjqCVl9HsjD6Sj4982WRCvw+hHWXOeP91bXo537c
    TG/8kCG2K2//USdmu+lCOFLPLAiRO9fY2eNsXz4bW85k5QLfEHzINNMxBCcc/Ekn
    EuKAhqsThYifjGyP7ZUMB91a8daGasnmg/nqxSmwFQKBgQD3Gia57oSncKJtijWt
    OFUXPLcfM4WI3QxPN06NRqnVJcYJQriSt7iLrKjLsHYAJ4gnxCv9BysBCU9xDPZJ
    DrX8X1Y0xncv5vUi11yljck2ToIZRFRyezoc/luxATDzItOovjduJs1U0Qk+KXCa
    uE+pE1cZJnq7cGxcc9h64wzRVwKBgQDp04EfXDqCPGF542AphV7kn/mVFtsblHBb
    jvcP0sLCjtRFAMzN9q1lGTOJLQnSlu4dHxJPN2FJ8AZ/40tM/NP79eU9SFOjN8my
    zxX3AcPAr6Q3yfZXSRDzD86QL/Qx48iWqEG6mBk+nzzhNb+R0pNFZv1ZCVzuY1VO
    VPenp+ywNwKBgEypBFKyuNzpiLrLIhP3Yg6ve3Bmn4ryaRs6YVhbD91ctq+wz2pV
    LR/IFSX8PN+XZBpSNgNt8d2Ecez0xIOt2K/PNANzfw6RbIO+pLOH5WC/woTsOfa6
    XDEaiH/FitYje97iBHhb+V/S6jcqzBB0FeKyaVcYJQN5wWR9XC/juNpJAoGBANiK
    OoXkT3rUmCDc5O0OyjZHwEbFh9wet37TAxHwSNUMmJ/egcwrqaB6mjNrNjGD/LeT
    Us1xp/NlCV/eCpodeeNYcRczp+D7hRrGlLzPMY18G0RfEHb8/2lZNh5pime5XsXG
    xDgdKyPHLAYUVHii3ifjnLOb7CgIbbPBFCh7ZsI5AoGAHNFetSNcRzQ542aY6L5B
    91IJnurhbNuF2E+t5jo4hBP2Ced4SSJAdqrZUZP1EO6xT0rV32C4hw46wFeIQBmc
    TXCtZ12XooRKOw1clnb1TzJZPC58+j3rW3Dxvq8qpaez4met0ZYSx4oYic9hg/8h
    Rn2g69lia6pzpn8YKu87Ap8=
    -----END PRIVATE KEY-----

    """#

@Test private func KeyContracts() async throws {
    let key = try signer()
    try await passes(
        zitadelSignerContract { key },
        zitadelDecrypterContract(
            { try ZitadelPemDecrypter(pem: jwePrivateKeyPem) },
            jwe:
                "eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.lNWKiho2zRMLOY7SpItfwKMpCv__2hVgbCUDYiPW-29M_aYNhSt9G67oLkmOK49_Ieg0UM0dQOkDT1KbHLE76sRR01gpdevySY-Hp9G_XRhCLIbBsvBWDy1ude8K-IOhgX3EAuvmi5GtjJkMkI48U4fGEfyljjKVdtYsu80PMpR2Z1KzMgYHBrG9QUTqxonSv6u3eUGASjxnCW0ibXTn-IAf_9DM6_wStG1k1z3l-oIfoz1Fi4SzsxHoPnv9nkFlIr2llCFLFDYqgl9G1n-_xUkF1MwnCfng4oDenqm5QBVhH68CL89K34RbNE7p2R14xH7aIUi1gGNc8gGBLaqFUQ.hlwyyiApf4dO4vSQ.DakDlCE.6WI-Z0YP15eP72Ya_YbDtA",
            plaintext: "hello"))
}

private actor AlwaysAdds: ZitadelCache {
    func get(_ key: String) async throws -> String? { nil }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {}
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool { true }
}

private final class OpenGuard: ZitadelGuardInterface {
    func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        .proceed(ZitadelProceed())
    }
}

private func failure(_ one: ZitadelContractCase?) async -> String {
    do {
        try await one?.run()
        return ""
    } catch {
        return "\(error)"
    }
}

@Suite private struct PortContracts {
    @Test func pass() async throws {
        try await passes(
            zitadelCacheContract { try ZitadelMemoryCache() },
            zitadelLockerContract { ZitadelMemoryLocker() },
            zitadelClockContract { ZitadelSystemClock() })
    }

    @Test func failsForAnImplementationThatBreaksARule() async {
        let parallel = zitadelCacheContract { AlwaysAdds() }.last
        #expect(await failure(parallel) == "not exactly one add won")
        #expect(await failure(zitadelGuardContract { OpenGuard() }.first).contains("passes without a caller"))
    }
}

@Test private func ProofAndStepContracts() async throws {
    let key = try signer()
    let api = try ZitadelResourceUrl("https://api.example.com")
    try await passes(
        zitadelProofSenderContract { ZitadelHttpSignatureSender(key) },
        zitadelProofCheckerContract(
            { try ZitadelHttpSignatureChecker(keys: [try key.publicKey()]) }, claims: ZitadelJSONObject(),
            proven: { try await signedRequest(key) }),
        zitadelAuthorizeStepContract { ZitadelStateStep(ZitadelSystemRandom()) },
        zitadelAuthorizeStepContract { ZitadelPkceStep(ZitadelSystemRandom()) },
        zitadelAuthorizeStepContract { ZitadelIssuerStep() },
        zitadelAuthorizeStepContract { ZitadelResourceStep([api]) },
        zitadelAuthorizeStepContract { try ZitadelAssuranceStep(ZitadelAssurance()) })
}

@Test private func SessionContracts() async throws {
    let closed = try sealer()
    try await passes(
        zitadelUserSessionSourceContract { try ZitadelCookieSession(sealer: closed, lifetime: lifetime) },
        zitadelUserSessionStoreContract { ZitadelMemoryStore() },
        zitadelSessionIndexContract { ZitadelMemoryStore() })
}
