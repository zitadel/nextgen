import Testing

@testable import ZitadelAuth

@Test private func DPoPVectors() async throws {
    let file = try vectors("dpop")
    try await each("dpop", "cases") { one in
        let clock = clockAt(one["now"])
        let checker = try ZitadelDPoPChecker(
            replay: ZitadelReplayGuard(try ZitadelMemoryCache(clock: clock)), clock: clock)
        var head = ZitadelHeaders()
        head.set("authorization", "DPoP \(one["token"]!.string!)")
        head.set("dpop", one["proof"]!.string!)
        let jkt = one["jkt"]!.string!
        var claims = ZitadelJSONObject()
        if !jkt.isEmpty { claims["cnf"] = ["jkt": .string(jkt)] }
        let bound = claims
        var result = "ok"
        do {
            _ = try await checker.check(
                ZitadelHttpRequest(method: one["method"]!.string!, url: one["url"]!.string!, headers: head),
                claims: bound)
        } catch let error as ZitadelAuthError {
            result = error.serverError ?? error.code.rawValue
        }
        #expect(result == one["result"]?.string, "\(one["name"]!.text())")
    }
}

@Test private func DPoPTargets() async throws {
    try await each("dpop", "targets") { one in
        let url = try #require(ZitadelURL(one["address"]!.string!))
        #expect(canonicalTarget(url) == one["htu"]?.string)
    }
}
