import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

@Test private func RoleVectors() async throws {
    let cases: [Vector] = [
        Vector(
            id: "v4 user",
            value: [
                "dialect": "v4",
                "claims": [
                    "sub": "1",
                    "client_id": "2@shop",
                    "amr": ["pwd"],
                    "urn:zitadel:iam:user:resourceowner:id": "acme",
                    "urn:zitadel:iam:org:project:roles": [
                        "admin": ["acme": "acme.example.com"],
                        "reader": ["other": "other.example.com"],
                    ],
                ],
                "kind": "user",
                "team": "acme",
                "roles": ["admin": ["acme"], "reader": ["other"]],
            ]),
        Vector(
            id: "v4 token without login claims",
            value: [
                "dialect": "v4",
                "claims": ["sub": "1", "client_id": "2@shop"],
                "kind": "service",
                "team": "",
                "roles": [:],
            ]),
        Vector(
            id: "v4 introspected machine",
            value: [
                "dialect": "v4",
                "claims": [
                    "sub": "3",
                    "client_id": "job",
                    "username": "job",
                    "amr": ["pwd"],
                    "auth_time": 1700000000,
                ],
                "kind": "service",
                "team": "",
                "roles": [:],
            ]),
        Vector(
            id: "client credentials",
            value: [
                "dialect": "v4",
                "claims": ["sub": "job", "client_id": "job", "amr": ["pwd"]],
                "kind": "service",
                "team": "",
                "roles": [:],
            ]),
        Vector(
            id: "v4 signed token of a person",
            value: [
                "dialect": "v4",
                "claims": ["sub": "1", "client_id": "2", "aud": ["9", "2", "7"]],
                "kind": "user",
                "team": "",
                "roles": [:],
            ]),
        Vector(
            id: "v4 signed token of a machine",
            value: [
                "dialect": "v4",
                "claims": ["sub": "3", "client_id": "job", "aud": ["7"]],
                "kind": "service",
                "team": "",
                "roles": [:],
            ]),
        Vector(
            id: "v4 personal access token",
            value: [
                "dialect": "v4",
                "claims": [
                    "sub": "405716508086960131",
                    "aud": ["405716530299404291", "405716530249072643"],
                ],
                "kind": "service",
                "team": "",
                "roles": [:],
            ]),
        Vector(
            id: "v4 jwt-bearer machine",
            value: [
                "dialect": "v4",
                "claims": [
                    "sub": "405716508086960131",
                    "client_id": "api-user",
                    "username": "api-user",
                    "aud": ["405716530249072643"],
                    "auth_time": 1798321896,
                ],
                "kind": "service",
                "team": "",
                "roles": [:],
            ]),
        Vector(
            id: "v5 user with roles",
            value: [
                "dialect": "v5",
                "claims": [
                    "sub": "u1",
                    "client_id": "app",
                    "sid": "z1",
                    "team_id": "acme",
                    "roles": ["admin", "reader"],
                ],
                "kind": "user",
                "team": "acme",
                "roles": ["admin": ["acme"], "reader": ["acme"]],
            ]),
        Vector(
            id: "v5 service",
            value: [
                "dialect": "v5",
                "claims": [
                    "sub": "svc",
                    "client_id": "svc",
                    "team_id": "acme",
                    "roles": ["writer"],
                ],
                "kind": "service",
                "team": "acme",
                "roles": ["writer": ["acme"]],
            ]),
        Vector(
            id: "v5 service with its client in the audience",
            value: [
                "dialect": "v5",
                "claims": ["sub": "svc-id", "client_id": "job", "aud": ["job"]],
                "kind": "service",
                "team": "",
                "roles": [:],
            ]),
    ]
    for one in cases {
        let dialect: any ZitadelDialect = one["dialect"]?.string == "v4" ? ZitadelV4Dialect() : ZitadelV5Dialect()
        let found = try dialect.principal(try #require(one["claims"]?.object), token: nil)
        let name = one.id
        #expect(found.kind.rawValue == one["kind"]?.string, "\(name)")
        #expect((found.team?.value ?? "") == one["team"]?.string, "\(name)")
        for (role, teams) in try #require(one["roles"]?.object) {
            for team in teams.strings! {
                #expect(found.hasRole(try ZitadelRole(role), team: try ZitadelTeamId(team)), "\(name) \(role)")
            }
        }
        let expected = try #require(one["roles"]?.object)
        for teams in expected.map(\.1) {
            for team in teams.strings! {
                for role in found.roles(in: try ZitadelTeamId(team)) {
                    #expect(expected[role.value]?.strings?.contains(team) == true, "\(name) has no other role")
                }
            }
        }
        #expect(found.roles().map(\.value).sorted() == expected.keys.sorted(), "\(name)")
    }
}

private func object(_ json: String) throws -> ZitadelClaims { try #require(try ZitadelJSON.parse(json).object) }

@Test private func V4Principal() throws {
    let principal = try ZitadelV4Dialect().principal(
        object(
            #"{"sub":"u","auth_time":10,"scope":"a b","act":{"sub":"boss"},"urn:zitadel:iam:user:resourceowner:id":"t1","urn:zitadel:iam:org:project:roles":{"admin":{"t2":"x"}}}"#
        ), token: nil)
    let admin = try ZitadelRole("admin")
    #expect(principal.kind == .user && principal.team?.value == "t1" && principal.actor?.value == "boss")
    #expect(principal.hasRole(admin, team: try ZitadelTeamId("t2")))
    #expect(!principal.hasRole(admin, team: try ZitadelTeamId("t1")))
    #expect(principal.hasScope(try ZitadelScope("b")))
    #expect(!principal.holds(admin))
    #expect(principal.withTeam(try ZitadelTeamId("t2")).holds(admin))
    let other = try ZitadelV4Dialect().principal(
        object(#"{"sub":"u","urn:zitadel:iam:org:project:999:roles":{"owner":{"t1":"x"}}}"#),
        token: ZitadelAccessToken("secret-token"))
    #expect(!other.hasRole(try ZitadelRole("owner")))
    var dumped = ""
    dump(other, to: &dumped)
    #expect(!"\(other) \(dumped)".contains("secret-token"))
}

private func kind(_ json: String) throws -> ZitadelPrincipalKind {
    try ZitadelV4Dialect().principal(object(json), token: nil).kind
}

@Test private func ServiceIsNeverTakenForAUser() throws {
    #expect(try kind(#"{"sub":"s","client_id":"s"}"#) == .service)
    let error = #expect(throws: ZitadelAuthError.self) { _ = try kind("{}") }
    #expect(error?.code == .tokenInvalid)
    #expect(try kind(#"{"sub":"job","client_id":"job","auth_time":1}"#) == .service)
    #expect(try kind(#"{"sub":"123","client_id":"job"}"#) == .service)
}

@Test private func Scopes() throws {
    let team = try ZitadelTeamId("t")
    let scopes = ZitadelV4Dialect().scopes(
        team: team, idpHint: try ZitadelIdpId("i"), projects: [try ZitadelProjectId("p")]
    )
    .map(\.value)
    #expect(scopes.contains("urn:zitadel:iam:org:id:t"))
    #expect(scopes.contains("urn:zitadel:iam:org:idp:id:i"))
    #expect(scopes.contains("urn:zitadel:iam:org:project:id:p:aud"))
    #expect(ZitadelV5Dialect().scopes(team: nil, idpHint: nil, projects: []).isEmpty)
}

@Test private func V5Principal() throws {
    let team = try ZitadelTeamId("t")
    #expect(ZitadelV5Dialect().scopes(team: team, idpHint: nil, projects: []).map(\.value) == ["team:t"])
    let principal = try ZitadelV5Dialect().principal(
        object(#"{"sub":"u","sid":"s","team_id":"t","roles":["r"]}"#), token: nil)
    #expect(principal.hasRole(try ZitadelRole("r"), team: team))
}

@Test private func Expectation() async throws {
    let issuer = try ZitadelIssuer("https://i.example")
    #expect(throws: ZitadelAuthError.self) { try ZitadelExpectation(issuer: issuer, audiences: []).check() }
    try ZitadelExpectation(issuer: issuer, audiences: [ZitadelAudience("a")]).check()
    let signer = zitadelFakeSigner()
    let jwt = ZitadelJwt()
    let cases: [(String, Bool)] = [
        (#"{"iss":"i","aud":"a"}"#, true), (#"{"iss":"i","aud":["x","a"]}"#, true),
        (#"{"iss":"i","aud":"a/"}"#, false), (#"{"iss":"i/","aud":"a"}"#, false), (#"{"iss":"i"}"#, false),
    ]
    for (claims, accepted) in cases {
        var found = try object(claims)
        found["exp"] = ZitadelJSON(Int(Date().timeIntervalSince1970) + 60)
        let token = try await jwt.sign(.object(found), signer: signer, header: ZitadelJSONObject())
        let taken = await errorCode {
            _ = try await jwt.verify(
                token, keys: { _ in [try signer.publicKey()] },
                expecting: ZitadelJwt.Expectation(issuer: "i", audiences: ["a"]))
        }
        #expect((taken == nil) == accepted, "\(claims)")
    }
}

@Test private func ASignedV4TokenIsAUserOnlyWithTheApplicationInItsAudience() throws {
    #expect(try kind(#"{"sub":"1","client_id":"2","aud":["9","2","7"]}"#) == .user)
    #expect(try kind(#"{"sub":"3","client_id":"job","aud":["7"]}"#) == .service)
    #expect(try kind(#"{"sub":"1","client_id":"2"}"#) == .service)
    #expect(try kind(#"{"sub":"job","client_id":"job","aud":["job"]}"#) == .service)
    #expect(try kind(#"{"sub":"1","aud":["7"]}"#) == .service)
}

@Test private func AnIntrospectedMachineIsNotAUser() throws {
    let login = #""amr":["pwd"],"auth_time":1700000000"#
    #expect(try kind(#"{"sub":"3","client_id":"job","username":"job",\#(login)}"#) == .service)
    #expect(try kind(#"{"sub":"1","client_id":"2@shop","username":"ada",\#(login)}"#) == .user)
    #expect(try kind(#"{"sub":"1","client_id":"ada","username":"ada","sid":"s"}"#) == .user)
}
