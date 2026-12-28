import Testing

@testable import ZitadelAuth

private func proxy() throws -> ZitadelHostedProxy {
    let session = ZitadelHostedSession(
        projectId: try ZitadelProjectId("abc"), projectSecret: try ZitadelSecret("project-secret"),
        http: always(200, nil))
    return try ZitadelHostedProxy(
        hosted: session, server: "https://zitadel.example.com", app: "https://app.example.com")
}

@Test func ProxyPathVectors() async throws {
    let proxy = try proxy()
    try await each("hosted", "proxyPaths.forwarded") { one in
        if case .forward = proxy.route(one.string!) {} else { Issue.record("not forwarded: \(one.text())") }
    }
    try await each("hosted", "proxyPaths.refused") { one in
        if case .forward = proxy.route(one.string!) { Issue.record("forwarded: \(one.text())") }
    }
}

@Test func ForwardedForVectors() async throws {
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
