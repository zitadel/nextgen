import Foundation
#if canImport(FoundationNetworking)
    import FoundationNetworking
#endif
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

private func webAuth(_ issuer: ZitadelFakeIssuer, steps: [any ZitadelAuthorizeStep] = []) throws -> ZitadelAuth {
    try ZitadelAuth(
        issuer.config(), options: ZitadelAuthOptions(services: issuer.services, authorizeSteps: steps))
}

private func callback(_ issuer: ZitadelFakeIssuer, _ auth: ZitadelAuth) async throws -> ZitadelHttpRequest {
    let started = try await auth.login.start()
    let answer = try await issuer.send(ZitadelHttpRequest(url: started.location))
    var headers = ZitadelHeaders()
    headers.set("cookie", started.cookies.map { String($0.prefix { $0 != ";" }) }.joined(separator: "; "))
    return ZitadelHttpRequest(url: answer.headers["location"] ?? "", headers: headers)
}

@Test private func FinishRefusals() async throws {
    let issuer = ZitadelFakeIssuer()
    let auth = try webAuth(issuer)
    issuer.claims["azp"] = .string("another-client")
    let request = try await callback(issuer, auth)
    do {
        _ = try await auth.login.finish(request)
        Issue.record("accepted")
    } catch let error as ZitadelAuthError {
        #expect(error.code == .tokenInvalid)
    }
    issuer.claims["azp"] = .string(issuer.clientId)
    _ = try await auth.login.finish(try await callback(issuer, auth))
}

private struct Replace: ZitadelAuthorizeStep {
    let name: String
    func prepare(_ request: ZitadelAuthorizeRequest) async throws -> ZitadelAuthorizeRequest {
        var out = request
        out.set(name, "other")
        return out
    }
    func accept(_ answer: ZitadelAuthorizeAnswer) async throws -> ZitadelAuthorizeAnswer { answer }
}

@Test private func OwnStepCannotReplaceSecurityValues() async throws {
    let issuer = ZitadelFakeIssuer()
    for name in ["scope", "request", "state"] {
        let auth = try webAuth(issuer, steps: [Replace(name: name)])
        do {
            _ = try await auth.login.start()
            Issue.record("accepted \(name)")
        } catch let error as ZitadelAuthError {
            #expect(error.field == "authorizeSteps")
        }
    }
}

@Test private func Loopback() async throws {
    let issuer = ZitadelFakeIssuer()
    var config = try issuer.config()
    config.redirectURL = nil
    config.secrets = nil
    let auth = try ZitadelAuth(config, options: ZitadelAuthOptions(services: issuer.services))
    let loopback = ZitadelLoopbackLogin(auth.login)

    let tokens = try await loopback.login { address in
        let back = try await issuer.send(ZitadelHttpRequest(url: address)).headers["location"] ?? ""
        let wrong = ZitadelURL(back)!.origin + "/callback?code=c&state=other"
        let session = URLSession(configuration: .ephemeral)
        let refused = try await session.data(from: URL(string: wrong)!).1
        #expect((refused as? HTTPURLResponse)?.statusCode == 404)
        let accepted = try await session.data(from: URL(string: back)!).1
        #expect((accepted as? HTTPURLResponse)?.statusCode == 200)
    }
    #expect(tokens.refreshToken != nil)

    do {
        _ = try await loopback.login(timeout: 0.05) { _ in }
        Issue.record("no wait")
    } catch let error as ZitadelAuthError {
        #expect(error.code == .tryAgain)
    }
    do {
        _ = try await loopback.login { _ in throw CancellationError() }
        Issue.record("opened")
    } catch let error as ZitadelAuthError {
        #expect(error.code == .loginRefused)
    }
}
