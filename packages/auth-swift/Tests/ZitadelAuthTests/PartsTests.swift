import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private struct Credential: ZitadelCredential {
    func authenticate(_ request: ZitadelTokenRequest) async throws -> ZitadelTokenRequest { request }
}

// Swift has no decorator: the options replace the parts.
@Suite private struct PartsHaveDefaultsAndADecoratorSeesThem {
    @Test func fillsEveryPartWithADefault() throws {
        let parts = try Parts(ZitadelFakeIssuer().config(), ZitadelAuthOptions())
        #expect(parts.credential is ZitadelPublicCredential && parts.dialect is ZitadelV5Dialect)
    }

    @Test func readsZitadelV4OnlyWhenAnOptionAsksForIt() throws {
        var options = ZitadelAuthOptions()
        options.dialect = ZitadelV4Dialect()
        let parts = try Parts(ZitadelFakeIssuer().config(), options)
        #expect(parts.dialect is ZitadelV4Dialect)
    }

    @Test func usesThePartThatAnOptionNames() throws {
        let auth = try ZitadelAuth(
            ZitadelFakeIssuer().config(), options: ZitadelAuthOptions(credential: Credential()))
        #expect(auth.credential is Credential)
    }
}
