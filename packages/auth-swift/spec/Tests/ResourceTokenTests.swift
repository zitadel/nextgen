import Foundation
import Testing
import ZitadelAuth

/// Logs in for the billing API, then asks for a token of the resource twice.
private func billed(_ issuer: String, _ resource: String) async throws -> (Faults, String) {
    let faults = Faults()
    let app = try await App.start(issuer, options: through(faults))
    let login = app.auth.login
    app.page(
        "/start",
        raw { request in
            try await login.start(
                ZitadelLoginStartOptions(returnTo: "/token", resources: [ZitadelResourceUrl(billing)]),
                request: request
            ).response
        })
    let tokens = app.auth.tokens
    app.guarded("/token", try app.auth.guards.login()) { caller in
        do {
            let wanted = try ZitadelResourceUrl(resource)
            var session = try await tokens.accessTokenFor(try #require(caller.session), resource: wanted)
            session = try await tokens.accessTokenFor(session, resource: wanted)
            return text(try session.accessToken(for: wanted).reveal().isEmpty ? "" : "token")
        } catch let error as ZitadelAuthError {
            return text(error.code.rawValue)
        } catch let error as ZitadelResourceTokenError {
            return text(error.error.code.rawValue)
        }
    }
    return (faults, try await app.get("/start").text)
}

@Test("is added to the session") private func IsAddedToTheSession() async throws {
    let (faults, body) = try await billed("plain", billing)
    #expect(body == "token")
    #expect(faults.state.value.renewals == 1)
}

@Test("is refused for an API that the login did not ask for") private func IsRefusedForAnAPIThatTheLoginDidNotAskFor() async throws {
    let (faults, body) = try await billed("plain", "https://payroll.example.com")
    #expect(body == "config_invalid")
    #expect(faults.state.value.renewals == 0)
}

@Test("is refused when the new token does not name the API") private func IsRefusedWhenTheNewTokenDoesNotNameTheAPI() async throws {
    // This issuer of the mock server names only the orders API in "aud".
    #expect(try await billed("zitadel", billing).1 == "token_invalid")
}

@Test private func AResourceWithoutAGrantStartsALoginForIt() async throws {
    let faults = Faults(code: "invalid_target")
    var options = through(faults)
    options.dialect = ZitadelV5Dialect()
    let app = try await App.start("plain", options: options)
    let tokens = app.auth.tokens
    let found = Locked<[String]>([])
    app.guarded("/token", try app.auth.guards.login()) { caller in
        faults.state.change { $0.refuse = true }
        var session = try #require(caller.session)
        let wanted = try ZitadelResourceUrl(billing)
        session.requestedResources = [wanted: nil]
        do {
            _ = try await tokens.accessTokenFor(session, resource: wanted)
        } catch let error as ZitadelAuthError {
            #expect(error.code == .loginRequired)
            found.change { $0.append(error.loginURL ?? "") }
        }
        return text("")
    }
    _ = try await app.get("/token")
    let location = try await app.send(found.value.first ?? "").location ?? ""
    #expect(query(location, "resource") == billing)
}
