import Foundation
#if canImport(FoundationNetworking)
    import FoundationNetworking
#endif
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func Loopback() async throws {
    let issuer = ZitadelFakeIssuer()
    var config = try issuer.config()
    config.redirectURL = nil
    config.secrets = nil
    config.lifetime = nil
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
