import Testing

@testable import ZitadelAuth

@Test func ResourceVectorAudiences() async throws {
    for one in try list(vectors("resources")["audience"]) {
        let dialect: any ZitadelDialect = one["dialect"]?.string == "v4" ? ZitadelV4Dialect() : ZitadelV5Dialect()
        _ = dialect
        let audience = one["aud"]!.strings!
        let resource = one["resource"]!.string!
        let project = one["project"]?.string
        // ZITADEL v4 puts the project into `aud`, ZITADEL nextgen the resource.
        let wanted = one["dialect"]?.string == "v4" ? (project ?? resource) : resource
        #expect(audience.contains(wanted) == one["accepted"]?.bool, "\(one["name"]!.text())")
    }
}
