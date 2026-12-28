import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func ReturnToVectors() async throws {
    let file = try vectors("return_to")
    let origin = file["origin"]!.string!
    try await each("return_to", "safe") { one in
        let got = ZitadelReturnTo.resolve(one["value"]?.string, redirectURL: origin, fallback: "/fallback")
        #expect(ZitadelURL("https://app.example.com\(got)")?.path == one["path"]?.string, "\(one.text())")
    }
    try await each("return_to", "refused") { one in
        let got = ZitadelReturnTo.resolve(one.string, redirectURL: origin, fallback: "/fallback")
        #expect(got == "/fallback", "\(one.text())")
    }
}

@Test private func LoginPageVectors() async throws {
    try await each("hosted", "loginRedirects") { one in
        let request = try #require(ZitadelURL("https://app.example.com\(one["request"]!.string!)"))
        let options = one["options"]
        let page = loginPageURL(
            one["loginPath"]!.string!, request,
            ZitadelSignInOptions(
                accountName: options?["accountName"]?.string, flowPurpose: options?["flowPurpose"]?.string,
                teamId: options?["teamId"]?.string))
        let got = try #require(ZitadelURL("https://app.example.com\(page)"))
        #expect(got.path == one["path"]?.string)
        var query = ZitadelJSONObject()
        for (name, value) in got.queryItems { query[name] = .string(value) }
        #expect(canonical(.object(query)) == canonical(one["query"]), "\(one["name"]!.text())")
    }
}

@Test private func PendingSignInVectors() async throws {
    for (name, pending) in [("pending", true), ("none", false)] {
        try await each("hosted", "pendingSignIn.\(name)") { one in
            let url = try #require(ZitadelURL("https://app.example.com/login?\(one.string!)"))
            #expect(pendingSignIn(url) == pending, "\(one.text())")
        }
    }
}

@Test private func AttemptVectors() async throws {
    for name in ["cookie", "resources"] {
        let file = try vectors(name)
        let sealer = try ZitadelSealer([try ZitadelSecret(file["secret"]!.string!)])
        for one in try list(file["payloads"]) where one["purpose"]?.string == "attempt" {
            var head = ZitadelHeaders()
            head.set("cookie", "__Host-zitadel-attempt=\(one["sealed"]!.string!)")
            let found = ZitadelAttemptCookie(sealer: sealer, clock: clockAt(one["now"])).read(
                ZitadelHttpRequest(method: "GET", url: "https://app.example.com/", headers: head))
            #expect(found.map(\.state) == (try list(one["json"])).map { $0["state"]!.string! })
        }
    }
}
