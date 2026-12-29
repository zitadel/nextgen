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

@Suite private struct FromEnv {
    @Test func readsEveryVariable() throws {
        let config = try ZitadelAuthConfig.fromEnv(env)
        #expect(config.lifetime == ZitadelLifetime(idleSeconds: 60, maxSeconds: 120))
        #expect(config.secrets?.count == 2 && config.clientSecret == nil)
    }

    @Test func needsOnlyTwoVariablesWithoutWebLogin() throws {
        let small = try ZitadelAuthConfig.fromEnv(["ZITADEL_ISSUER": "https://a.example", "ZITADEL_CLIENT_ID": "c"])
        #expect(small.redirectURL == nil)
    }
}

@Suite private struct FromEnvNamesTheVariable {
    @Test func namesTheMissingVariable() {
        for name in env.keys {
            var changed = env
            changed[name] = nil
            #expect(field { _ = try ZitadelAuthConfig.fromEnv(changed) } == name)
        }
    }

    @Test func refusesASecretThatIsSetButEmpty() {
        var changed = env
        changed["ZITADEL_CLIENT_SECRET"] = ""
        #expect(field { _ = try ZitadelAuthConfig.fromEnv(changed) } == "ZITADEL_CLIENT_SECRET")
    }

    @Test func namesTheWrongVariableSetTo() {
        for (name, value) in [
            ("ZITADEL_ISSUER", ""), ("ZITADEL_CLIENT_ID", ""),
            ("ZITADEL_SESSION_IDLE", "x"), ("ZITADEL_SESSION_MAX", "0"), ("ZITADEL_SECRET", "a,,b"),
        ] {
            var changed = env
            changed[name] = value
            #expect(field { _ = try ZitadelAuthConfig.fromEnv(changed) } == name, "\(name)=\(value)")
        }
    }
}

@Suite private struct WithDefaults {
    @Test func fillsTheLeewayAndTheReturnAddress() throws {
        let config = try base()
        try config.check()
        #expect(config.leewaySeconds == 60 && config.defaultReturnTo == "/" && config.redirectURL == nil)
    }

    @Test func keepsALeewayOf0() throws {
        var zero = try base()
        zero.leewaySeconds = 0
        try zero.check()
        #expect(zero.leewaySeconds == 0)
    }

    @Test func keepsALeewayOf5Minutes() throws {
        var wide = try base()
        wide.leewaySeconds = 300
        try wide.check()
        #expect(wide.leewaySeconds == 300)
    }

    @Test func refusesWebSettingsWithoutAClientId() throws {
        var config = try ZitadelAuthConfig.fromEnv(env)
        config.clientId = nil
        #expect(field { try config.check() } == "clientId")
    }

    @Test func refusesAWrongSetting() throws {
        let config = try base()
        var wrong = config
        wrong.defaultReturnTo = "//evil.example"
        #expect(field { try wrong.check() } == "defaultReturnTo")
        wrong = config
        wrong.leewaySeconds = -1
        #expect(field { try wrong.check() } == "leewaySeconds")
        wrong.leewaySeconds = 301
        #expect(field { try wrong.check() } == "leewaySeconds")
        #expect(field { _ = try ZitadelIssuer("http://id.example.com") } == "issuer")
        #expect(field { _ = try ZitadelClientId("") } == "clientId")
    }
}

@Suite private struct ValidateWebLogin {
    @Test func acceptsCompleteWebSettings() throws {
        try ZitadelAuthConfig.fromEnv(env).check()
    }

    @Test func refusesAWrongWebLoginSetting() throws {
        let good = try ZitadelAuthConfig.fromEnv(env)
        let changes: [(String, (inout ZitadelAuthConfig) throws -> Void)] = [
            ("redirectUrl", { $0.redirectURL = "http://app.example/cb" }),
            ("redirectUrl", { $0.redirectURL = "https://app.example/cb#part" }),
            ("redirectUrl", { $0.redirectURL = "https://app.example/cb#" }),
            ("secrets", { $0.secrets = [try ZitadelSecret("short")] }),
            ("lifetime.max", { $0.lifetime = ZitadelLifetime(idleSeconds: 10, maxSeconds: 5) }),
        ]
        for (name, change) in changes {
            var config = good
            try change(&config)
            #expect(field { try config.check() } == name, "\(name)")
        }
    }

    @Test func refusesAMissingWebLoginSetting() throws {
        let good = try ZitadelAuthConfig.fromEnv(env)
        let changes: [(String, (inout ZitadelAuthConfig) throws -> Void)] = [
            ("redirectUrl", { $0.redirectURL = nil }),
            ("secrets", { $0.secrets = nil }),
            ("lifetime", { $0.lifetime = nil }),
            ("clientId", { $0.clientId = nil }),
        ]
        for (name, change) in changes {
            var config = good
            try change(&config)
            #expect(field { try config.check() } == name, "\(name)")
        }
    }

    @Test func refusesAnIdleTimeOf0() throws {
        var config = try ZitadelAuthConfig.fromEnv(env)
        config.lifetime = ZitadelLifetime(idleSeconds: 0, maxSeconds: 5)
        #expect(field { try config.check() } == "lifetime.idle")
    }
}

@Suite private struct HostedSettingsFromEnv {
    @Test func readsTheThreeVariables() throws {
        let config = try ZitadelAuthConfig.fromEnv(hostedEnv)
        #expect(config.isHosted && config.issuer.value == "https://id.example.com" && config.projectId?.value == "abc")
        #expect(config.projectSecret?.reveal() == "s")
    }

    @Test func namesTheMissingVariable() {
        for name in ["ZITADEL_URL", "ZITADEL_PROJECT_SECRET"] {
            var changed = hostedEnv
            changed[name] = nil
            #expect(field { _ = try ZitadelAuthConfig.fromEnv(changed) } == name)
        }
    }
}

@Test private func AnAPINeedsNoClientID() throws {
    try ZitadelAuthConfig(issuer: try ZitadelIssuer("https://a.example")).check()
}

@Test private func StaysInTheOIDCModeWithAProjectId() throws {
    let config = try ZitadelAuthConfig.fromEnv(env.merging(["ZITADEL_PROJECT_ID": "abc"]) { $1 })
    #expect(!config.isHosted && config.issuer.value == "https://a.example" && config.clientId?.value == "c")
}

@Suite private struct HostedDefaults {
    @Test func fillsTheLoginPageAndTheTimeLimit() throws {
        let config = try ZitadelAuthConfig.fromEnv(hostedEnv)
        #expect(config.loginPath == "/login" && config.proxyTimeout == 5 && !config.trustForwardedHeaders)
    }

    @Test func refusesAWrongHostedSetting() throws {
        let config = try ZitadelAuthConfig.fromEnv(hostedEnv)
        var wrong = config
        wrong.projectSecret = nil
        #expect(field { try wrong.check() } == "projectSecret")
        wrong = config
        wrong.proxyTimeout = -1
        #expect(field { try wrong.check() } == "proxyTimeout")
        wrong = config
        wrong.signIn = ZitadelSignInOptions(flowPurpose: "other")
        #expect(field { try wrong.check() } == "flowPurpose")
    }

    @Test func needsNoWebSecretWithARedirectAddress() throws {
        let config = try ZitadelAuthConfig.fromEnv(hostedEnv)
        var redirect = config
        redirect.redirectURL = "https://app.example/auth/callback"
        try redirect.check()
    }
}
