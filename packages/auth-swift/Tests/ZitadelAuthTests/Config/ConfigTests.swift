import Testing

@testable import ZitadelAuth

@Test private func LoginPathVectors() async throws {
    func config(_ path: String) throws -> ZitadelAuthConfig {
        ZitadelAuthConfig(
            issuer: try ZitadelIssuer("https://zitadel.example.com"), projectId: try ZitadelProjectId("abc"),
            projectSecret: try ZitadelSecret("s"), loginPath: path)
    }
    let valid: [ZitadelJSON] = ["/login", "/auth/sign-in", "/login/", "/login?lang=de", "/a.b/login"]
    for one in valid { try config(one.string!).check() }
    // An empty path means the default one.
    let invalid: [ZitadelJSON] = [
        "",
        "login",
        "//evil.example",
        "https://evil.example/login",
        "/\\evil.example",
        "/a//b",
        "/../admin",
        "/a/%2e%2e/b",
        "/./login",
        "/\tlogin",
        "/log\nin",
    ]
    for one in invalid {
        if one.string != "" {
            #expect(throws: ZitadelAuthError.self, "\(one.string!)") { try config(one.string!).check() }
        }
    }
}

@Test private func SignInOptionVectors() async throws {
    func options(_ value: ZitadelJSON) -> ZitadelSignInOptions {
        ZitadelSignInOptions(
            accountName: value["accountName"]?.string, flowPurpose: value["flowPurpose"]?.string,
            teamId: value["teamId"]?.string)
    }
    let valid: [ZitadelJSON] = [
        [:],
        ["accountName": "ada@example.com", "flowPurpose": "reauth", "teamId": "acme"],
        ["flowPurpose": "link_account"],
    ]
    for one in valid { try options(one).check() }
    let invalid: [ZitadelJSON] = [
        ["flowPurpose": "other"],
        [
            "accountName":
                "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        ],
        ["accountName": "a\u{0}b"],
        ["accountName": "a\u{202E}b"],
        [
            "teamId":
                "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        ],
        ["teamId": "a\nb"],
    ]
    for one in invalid {
        #expect(throws: ZitadelAuthError.self, "\(one.text())") { try options(one).check() }
    }
}

private let env = [
    "ZITADEL_ISSUER": "https://a.example", "ZITADEL_CLIENT_ID": "c",
    "ZITADEL_REDIRECT_URL": "https://app.example/auth/callback",
    "ZITADEL_SECRET": String(repeating: "a", count: 32) + "," + String(repeating: "b", count: 32),
    "ZITADEL_SESSION_IDLE": "60", "ZITADEL_SESSION_MAX": "120",
]
private let hostedEnv = [
    "ZITADEL_URL": "https://id.example.com", "ZITADEL_PROJECT_ID": "abc", "ZITADEL_PROJECT_SECRET": "s",
]

private func field(_ body: () throws -> Void) -> String? {
    do {
        try body()
        return nil
    } catch { return (error as? ZitadelAuthError)?.field }
}

private func base() throws -> ZitadelAuthConfig {
    ZitadelAuthConfig(issuer: try ZitadelIssuer("https://a.example"), clientId: try ZitadelClientId("app"))
}

@Test private func FromEnv() throws {
    let config = try ZitadelAuthConfig.fromEnv(env)
    #expect(config.lifetime == ZitadelLifetime(idleSeconds: 60, maxSeconds: 120))
    #expect(config.secrets?.count == 2 && config.clientSecret == nil)
    let small = try ZitadelAuthConfig.fromEnv(["ZITADEL_ISSUER": "https://a.example", "ZITADEL_CLIENT_ID": "c"])
    #expect(small.redirectURL == nil)
}

@Test private func FromEnvNamesTheVariable() {
    for name in env.keys {
        var changed = env
        changed[name] = nil
        #expect(field { _ = try ZitadelAuthConfig.fromEnv(changed) } == name)
    }
    for (name, value) in [
        ("ZITADEL_CLIENT_SECRET", ""), ("ZITADEL_ISSUER", ""), ("ZITADEL_CLIENT_ID", ""),
        ("ZITADEL_SESSION_IDLE", "x"), ("ZITADEL_SESSION_MAX", "0"), ("ZITADEL_SECRET", "a,,b"),
    ] {
        var changed = env
        changed[name] = value
        #expect(field { _ = try ZitadelAuthConfig.fromEnv(changed) } == name, "\(name)=\(value)")
    }
}

@Test private func WithDefaults() throws {
    let config = try base()
    try config.check()
    #expect(config.leewaySeconds == 60 && config.defaultReturnTo == "/" && config.redirectURL == nil)
    var zero = config
    zero.leewaySeconds = 0
    try zero.check()
    var wrong = config
    wrong.defaultReturnTo = "//evil.example"
    #expect(field { try wrong.check() } == "defaultReturnTo")
    wrong = config
    wrong.leewaySeconds = -1
    #expect(field { try wrong.check() } == "leewaySeconds")
    wrong.leewaySeconds = 301
    #expect(field { try wrong.check() } == "leewaySeconds")
    wrong.leewaySeconds = 300
    try wrong.check()
    #expect(field { _ = try ZitadelIssuer("http://id.example.com") } == "issuer")
    #expect(field { _ = try ZitadelClientId("") } == "clientId")
}

@Test private func ValidateWebLogin() throws {
    let good = try ZitadelAuthConfig.fromEnv(env)
    try good.check()
    let changes: [(String, (inout ZitadelAuthConfig) throws -> Void)] = [
        ("redirectUrl", { $0.redirectURL = "http://app.example/cb" }),
        ("redirectUrl", { $0.redirectURL = "https://app.example/cb#part" }),
        ("redirectUrl", { $0.redirectURL = "https://app.example/cb#" }),
        ("secrets", { $0.secrets = [try ZitadelSecret("short")] }),
        ("lifetime.max", { $0.lifetime = ZitadelLifetime(idleSeconds: 10, maxSeconds: 5) }),
        ("redirectUrl", { $0.redirectURL = nil }),
        ("secrets", { $0.secrets = nil }),
        ("lifetime", { $0.lifetime = nil }),
        ("lifetime.idle", { $0.lifetime = ZitadelLifetime(idleSeconds: 0, maxSeconds: 5) }),
        ("clientId", { $0.clientId = nil }),
    ]
    for (name, change) in changes {
        var config = good
        try change(&config)
        #expect(field { try config.check() } == name, "\(name)")
    }
}

@Test private func HostedSettingsFromEnv() throws {
    let config = try ZitadelAuthConfig.fromEnv(hostedEnv)
    #expect(config.isHosted && config.issuer.value == "https://id.example.com" && config.projectId?.value == "abc")
    #expect(config.projectSecret?.reveal() == "s")
    for name in ["ZITADEL_URL", "ZITADEL_PROJECT_SECRET"] {
        var changed = hostedEnv
        changed[name] = nil
        #expect(field { _ = try ZitadelAuthConfig.fromEnv(changed) } == name)
    }
}

@Test private func AnAPINeedsNoClientID() throws {
    try ZitadelAuthConfig(issuer: try ZitadelIssuer("https://a.example")).check()
}

@Test private func AClientIDKeepsTheOIDCSettings() throws {
    let config = try ZitadelAuthConfig.fromEnv(env.merging(["ZITADEL_PROJECT_ID": "abc"]) { $1 })
    #expect(!config.isHosted && config.issuer.value == "https://a.example" && config.clientId?.value == "c")
}

@Test private func HostedDefaults() throws {
    let config = try ZitadelAuthConfig.fromEnv(hostedEnv)
    #expect(config.loginPath == "/login" && config.proxyTimeout == 5 && !config.trustForwardedHeaders)
    var wrong = config
    wrong.projectSecret = nil
    #expect(field { try wrong.check() } == "projectSecret")
    wrong = config
    wrong.proxyTimeout = -1
    #expect(field { try wrong.check() } == "proxyTimeout")
    wrong = config
    wrong.signIn = ZitadelSignInOptions(flowPurpose: "other")
    #expect(field { try wrong.check() } == "flowPurpose")
    var redirect = config
    redirect.redirectURL = "https://app.example/auth/callback"
    try redirect.check()
}
