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

@Test private func KeyContracts() async throws {
    let key = try signer()
    let jwe = try seal(JweCase(id: "contract"))
    let pem = sealingRsa.pemRepresentation
    try await passes(
        zitadelSignerContract { key },
        zitadelDecrypterContract(
            { try ZitadelPemDecrypter(pem: pem) },
            jwe: jwe,
            plaintext: "hello"))
}

private actor AlwaysAdds: ZitadelCache {
    func get(_ key: String) async throws -> String? { nil }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {}
    func addIfAbsent(_ key: String, lifeSeconds: Int) async throws -> Bool { true }
    func addWithinLimit(_ key: String, lifeSeconds: Int, quota: ZitadelQuota) async throws
        -> ZitadelAddOutcome
    {
        .added
    }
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
        let parallel = zitadelCacheContract { AlwaysAdds() }.first { $0.name == "lets one of 1,000 parallel adds win" }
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

@Test private func TokenStoreContract() async throws {
    try await passes(zitadelTokenStoreContract { ZitadelMemoryTokenStore() })
}

private struct ReusableTokenStore: ZitadelTokenStore {
    let store = ZitadelMemoryTokenStore()
    func get(_ key: String) async throws -> String? { try await store.get(key) }
    func put(_ key: String, _ value: String, lifeSeconds: Int) async throws {
        try await store.put(key, value, lifeSeconds: lifeSeconds)
    }
    func take(_ key: String) async throws -> String? { try await store.get(key) }
}

@Test private func aTokenStoreThatGivesAValueTwiceIsRefused() async {
    #expect(await failure(zitadelTokenStoreContract { ReusableTokenStore() }.first) == "take gives a value twice")
}

@Test private func RegistrationContract() async throws {
    let issuer = "https://issuer.example.com"
    let server = try ZitadelServerMetadata.parse(
        ["issuer": .string(issuer), "token_endpoint": .string("\(issuer)/token")], issuer: issuer)
    try await passes(
        zitadelRegistrationContract(
            { try ZitadelFixedRegistration(issuer: ZitadelIssuer(issuer), clientId: ZitadelClientId("c")) },
            server: server))
}
