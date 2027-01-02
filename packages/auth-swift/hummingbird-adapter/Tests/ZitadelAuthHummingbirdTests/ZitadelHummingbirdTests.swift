import Hummingbird
import HummingbirdTesting
import Testing
import ZitadelAuth
import ZitadelAuthHummingbird

private final class Visitor: ZitadelGuardInterface {
    func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        .proceed(ZitadelProceed())
    }
}

@Suite struct AVisitorWithoutASessionReachesTheHandler {
    @Test func letsASignedOutVisitorThrough() async throws {
        let router = Router()
        router.add(middleware: ZitadelHummingbirdGuard<BasicRequestContext>(Visitor()))
        router.get("page") { _, _ in "reached" }
        let app = Application(router: router)
        try await app.test(.router) { client in
            try await client.execute(uri: "/page", method: .get) { response in
                #expect(response.status == .ok)
                #expect(String(buffer: response.body) == "reached")
            }
        }
    }

    @Test func keepsTheStatusOfAnErrorOfTheHandler() async throws {
        let router = Router()
        router.add(middleware: ZitadelHummingbirdGuard<BasicRequestContext>(Visitor()))
        router.get("page") { _, _ -> String in throw HTTPError(.notFound) }
        let app = Application(router: router)
        try await app.test(.router) { client in
            try await client.execute(uri: "/page", method: .get) { response in
                #expect(response.status == .notFound)
            }
        }
    }
}
