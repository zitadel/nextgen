import Foundation
import Testing
import ZitadelAuth

private func application(_ options: ZitadelProtectedResourceOptions) async throws -> App {
    let app = try await App.start()
    let resource = try app.auth.resource(ZitadelResourceUrl(api), options: options)
    app.guarded("/api", resource) { _ in text("") }
    return app
}

@Test("is a problem document when the API asks for it") private func IsAProblemDocumentWhenTheAPIAsksForIt() async throws {
    let answer = try await application(ZitadelProtectedResourceOptions(roles: [try ZitadelRole("owner")], problemDetails: true)).get("/api")
    #expect(answer.status == 401)
    #expect(answer.headers["content-type"]?.contains("application/problem+json") == true)
    #expect(answer.headers["www-authenticate"]?.contains("Bearer") == true)
}

@Test private func ARefusalHasNoBodyWithoutTheOption() async throws {
    let answer = try await application(ZitadelProtectedResourceOptions()).get("/api")
    #expect(answer.status == 401)
    #expect(answer.text == "")
}
