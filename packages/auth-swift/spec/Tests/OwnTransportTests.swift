import Foundation
import Testing
import ZitadelAuth

@Test("carries every call to the server") private func EveryCallUsesTheTransportOfTheApplication() async throws {
    let calls = Locked<[String]>([])
    let counting = ZitadelClosureHttpClient { request in
        calls.change { $0.append(request.url) }
        return try await ZitadelURLSessionClient().send(request)
    }
    try await App.start(options: through(counting)).auth.ready()
    #expect(calls.value.contains { $0.hasSuffix("/zitadel/token") })
}

@Test private func ACallThatTheTransportCannotMakeFails() async throws {
    let faults = Faults()
    faults.state.change { $0.down = true }
    let app = try await App.start(options: through(faults))
    #expect(await errorCode { try await app.auth.ready() } == .serverUnavailable)
}
