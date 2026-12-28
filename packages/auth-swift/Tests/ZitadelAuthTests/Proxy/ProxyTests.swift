import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private func proxy() throws -> ZitadelHostedProxy {
    let session = ZitadelHostedSession(
        projectId: try ZitadelProjectId("abc"), projectSecret: try ZitadelSecret("project-secret"),
        http: always(200, nil))
    return try ZitadelHostedProxy(
        hosted: session, server: "https://zitadel.example.com", app: "https://app.example.com")
}

@Test private func ProxyPathVectors() async throws {
    let proxy = try proxy()
    try await each("hosted", "proxyPaths.forwarded") { one in
        if case .forward = proxy.route(one.string!) {} else { Issue.record("not forwarded: \(one.text())") }
    }
    try await each("hosted", "proxyPaths.refused") { one in
        if case .forward = proxy.route(one.string!) { Issue.record("forwarded: \(one.text())") }
    }
}

@Test private func ForwardedForVectors() async throws {
    try await each("hosted", "forwardedFor") { one in
        let headers = ZitadelProxyHeaders(
            appCookie: "c", app: "https://app.example.com", peer: one["peer"]?.string,
            trusted: one["trust"]?.bool ?? false)
        var incoming = ZitadelHeaders()
        if let sent = one["sent"]?.string, !sent.isEmpty { incoming.set("x-forwarded-for", sent) }
        let got = headers.request(incoming)["x-forwarded-for"]
        #expect((got ?? "") == (one["forwarded"]?.string ?? ""), "\(one["name"]!.text())")
    }
}

@Test private func TheServerIsToldHowItWasReached() async throws {
    let seen = ZitadelScriptedTransport(ZitadelFakeIssuer())
    let proxy = try ZitadelHostedProxy(
        hosted: ZitadelHostedSession(
            projectId: try ZitadelProjectId("p"), projectSecret: try ZitadelSecret(zitadelTestSecret), http: seen),
        server: "https://issuer.example.com")
    _ = await proxy.fetch(
        ZitadelHttpRequest(
            url: "https://app.example.com\(ZitadelHostedProxy.path)/sessions/me", peerAddress: "203.0.113.7"))
    #expect(seen.calls.first?.headers["x-forwarded-for"] == "203.0.113.7")
}
