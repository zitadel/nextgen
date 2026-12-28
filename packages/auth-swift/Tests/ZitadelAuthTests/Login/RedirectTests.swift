import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test func ReturnToVectors() throws {
    let file = try vectors("return_to")
    let origin = file["origin"]!.string!
    for one in try list(file["safe"]) {
        let got = ZitadelReturnTo.resolve(one["value"]?.string, redirectURL: origin, fallback: "/fallback")
        #expect(ZitadelURL("https://app.example.com\(got)")?.path == one["path"]?.string, "\(one.text())")
    }
    for one in try list(file["refused"]) {
        let got = ZitadelReturnTo.resolve(one.string, redirectURL: origin, fallback: "/fallback")
        #expect(got == "/fallback", "\(one.text())")
    }
}

@Test func LoginPageVectors() throws {
    for one in try list(vectors("hosted")["loginRedirects"]) {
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

@Test func PendingSignInVectors() throws {
    let file = try vectors("hosted")["pendingSignIn"]
    for (name, pending) in [("pending", true), ("none", false)] {
        for one in try list(file?[name]) {
            let url = try #require(ZitadelURL("https://app.example.com/login?\(one.string!)"))
            #expect(pendingSignIn(url) == pending, "\(one.text())")
        }
    }
}

@Test func AttemptVectors() throws {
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
