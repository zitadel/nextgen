import Testing

@testable import ZitadelAuth

@Test func RoleVectors() throws {
    for one in try list(vectors("roles")["cases"]) {
        let dialect: any ZitadelDialect = one["dialect"]?.string == "v4" ? ZitadelV4Dialect() : ZitadelV5Dialect()
        let found = try dialect.principal(try #require(one["claims"]?.object), token: nil)
        let name = one["name"]!.text()
        #expect(found.kind.rawValue == one["kind"]?.string, "\(name)")
        #expect((found.team?.value ?? "") == one["team"]?.string, "\(name)")
        for (role, teams) in try #require(one["roles"]?.object) {
            for team in teams.strings! {
                #expect(found.holds(try ZitadelRole(role), team: try ZitadelTeamId(team)), "\(name) \(role)")
            }
        }
        if one["roles"]?.object?.keys.isEmpty == true { #expect(found.roles().isEmpty, "\(name)") }
    }
}
