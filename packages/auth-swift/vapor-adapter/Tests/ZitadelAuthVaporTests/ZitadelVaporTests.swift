import Testing
import Vapor
import VaporTesting
import ZitadelAuth
import ZitadelAuthVapor

private final class Passing: ZitadelGuardInterface {
    private let id: String

    init(_ id: String) {
        self.id = id
    }

    func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        guard let user = try? ZitadelUserId(id) else {
            return .refuse(ZitadelRefuse(status: 500, code: .serverRefused))
        }
        return .proceed(ZitadelProceed(principal: ZitadelPrincipal(kind: .user, id: user)))
    }
}

private final class Visitor: ZitadelGuardInterface {
    func decide(_ request: ZitadelHttpRequest, context: ZitadelGuardContext) async -> ZitadelGuardResult {
        .proceed(ZitadelProceed())
    }
}

private struct OnTheEventLoop: Middleware {
    func respond(to request: Request, chainingTo next: any Responder) -> EventLoopFuture<Response> {
        request.eventLoop.flatSubmit { next.respond(to: request) }
    }
}

@Suite struct AChainChecksTheCallerItReturns {
    @Test func refusesStackedGuardsThatFindDifferentCallers() async throws {
        try await withApp { app in
            app.grouped(ZitadelVaporGuard(Passing("bob")), OnTheEventLoop(), ZitadelVaporGuard(Passing("ada")))
                .get("page") { _ in "reached" }
            try await app.testing().test(.GET, "page") { response async in
                #expect(response.status == .forbidden)
            }
        }
    }
}

@Suite struct AVisitorWithoutASessionReachesTheHandler {
    @Test func letsASignedOutVisitorThrough() async throws {
        try await withApp { app in
            app.grouped(ZitadelVaporGuard(Visitor())).get("page") { _ in "reached" }
            try await app.testing().test(.GET, "page") { response async in
                #expect(response.status == .ok)
                #expect(response.body.string == "reached")
            }
        }
    }

    @Test func keepsTheStatusOfAnErrorOfTheHandler() async throws {
        try await withApp { app in
            app.grouped(ZitadelVaporGuard(Visitor())).get("page") { _ -> String in throw Abort(.notFound) }
            try await app.testing().test(.GET, "page") { response async in
                #expect(response.status == .notFound)
            }
        }
    }
}
