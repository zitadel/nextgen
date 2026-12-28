import Testing

@testable import ZitadelAuth

@Test func DPoPVectors() async throws {
    let file = try vectors("dpop")
    for one in try list(file["cases"]) {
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

@Test func DPoPTargets() throws {
    for one in try list(vectors("dpop")["targets"]) {
        let url = try #require(ZitadelURL(one["address"]!.string!))
        #expect(canonicalTarget(url) == one["htu"]?.string)
    }
}
