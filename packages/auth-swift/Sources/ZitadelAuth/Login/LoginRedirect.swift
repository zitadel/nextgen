import Foundation

public enum ZitadelPrompt: String, Sendable {
    case none, login, consent, create
    case selectAccount = "select_account"
}

public struct ZitadelLoginStartOptions: Sendable {
    public var returnTo: String?
    public var scopes: [ZitadelScope]
    public var team: ZitadelTeamId?
    public var loginHint: String?
    public var idpHint: ZitadelIdpId?
    public var uiLocales: [String]
    public var prompt: ZitadelPrompt?
    public var assurance: ZitadelAssurance?
    public var resources: [ZitadelResourceUrl]
    public var projects: [ZitadelResourceUrl: ZitadelProjectId]

    public init(
        returnTo: String? = nil, scopes: [ZitadelScope] = [], team: ZitadelTeamId? = nil, loginHint: String? = nil,
        idpHint: ZitadelIdpId? = nil, uiLocales: [String] = [], prompt: ZitadelPrompt? = nil,
        assurance: ZitadelAssurance? = nil, resources: [ZitadelResourceUrl] = [],
        projects: [ZitadelResourceUrl: ZitadelProjectId] = [:]
    ) {
        self.returnTo = returnTo
        self.scopes = scopes
        self.team = team
        self.loginHint = loginHint
        self.idpHint = idpHint
        self.uiLocales = uiLocales
        self.prompt = prompt
        self.assurance = assurance
        self.resources = resources
        self.projects = projects
    }
}

/// Where to send the browser, with the cookies of the answer.
public struct ZitadelRedirect: Sendable {
    public var location: String
    public var cookies: [String]

    public init(location: String, cookies: [String] = []) {
        self.location = location
        self.cookies = cookies
    }

    public var response: ZitadelHttpResponse { ZitadelHttpResponse.redirect(location).adding(cookies: cookies) }
}

public struct ZitadelLoginResult: Sendable {
    public var session: ZitadelUserSession
    public var cookies: [String]
    public var returnTo: String

    public var response: ZitadelHttpResponse { ZitadelHttpResponse.redirect(returnTo).adding(cookies: cookies) }
}

/// Removes `.` and `..` segments, also in their percent encoded form.
private func normalizedPath(_ path: String) -> String {
    var out: [Substring] = []
    let segments = path.split(separator: "/", omittingEmptySubsequences: false).dropFirst()
    for (index, segment) in segments.enumerated() {
        let read = segment.lowercased().replacingOccurrences(of: "%2e", with: ".")
        if read == "." || read == ".." {
            if read == "..", !out.isEmpty { out.removeLast() }
            if index == segments.count - 1 { out.append("") }
        } else {
            out.append(segment)
        }
    }
    return "/" + out.joined(separator: "/")
}

private func percentEncodeNonASCII(_ value: String) -> String {
    value.utf8.map {
        $0 > 0x20 && $0 < 0x7f && !"\"<>`{}".utf8.contains($0)
            ? String(Unicode.Scalar($0)) : ZitadelForm.percent($0)
    }.joined()
}

/// Turns a wanted return address into a path on this site, or the fallback.
public enum ZitadelReturnTo {
    public static func resolve(_ value: String?, redirectURL: String, fallback: String) -> String {
        guard let value, !value.isEmpty, value == value.trimmingCharacters(in: .whitespacesAndNewlines),
            !value.unicodeScalars.contains(where: { $0.value < 0x20 || $0.value == 0x7f || $0 == "\\" }),
            let base = ZitadelURL(redirectURL)
        else { return fallback }
        var local: String
        if value.hasPrefix("/") {
            if value.hasPrefix("//") {
                guard let url = ZitadelURL("\(base.scheme):" + percentEncodeNonASCII(value)),
                    url.origin == base.origin, url.userInfo == nil
                else { return fallback }
                local = url.pathAndQuery + (url.fragment.map { "#\($0)" } ?? "")
            } else {
                local = percentEncodeNonASCII(value)
            }
        } else {
            guard value.lowercased().hasPrefix("http://") || value.lowercased().hasPrefix("https://"),
                let url = ZitadelURL(percentEncodeNonASCII(value)), url.origin == base.origin, url.userInfo == nil
            else { return fallback }
            local = url.pathAndQuery + (url.fragment.map { "#\($0)" } ?? "")
        }
        let end = local.firstIndex { $0 == "?" || $0 == "#" } ?? local.endIndex
        let path = normalizedPath(String(local[..<end]))
        guard let decoded = path.removingPercentEncoding, !decoded.hasPrefix("//"), !decoded.hasPrefix("/\\") else {
            return fallback
        }
        return path + local[end...]
    }
}

struct LoginAttempt: Sendable {
    var state: String
    var nonce: String
    var verifier: String
    var returnTo: String
    var createdAt: Int
    var team: String?
    var assurance: ZitadelAssurance?
    var resources: [String]?
    var scopes: [String]?
    var projects: [String: String]?

    var json: ZitadelJSON {
        var out = ZitadelJSONObject([
            ("state", .string(state)), ("nonce", .string(nonce)), ("verifier", .string(verifier)),
            ("return_to", .string(returnTo)), ("created_at", ZitadelJSON(createdAt)),
        ])
        if let team { out["team"] = .string(team) }
        out["assurance"] = assurance?.json ?? .object(ZitadelJSONObject())
        if let resources, !resources.isEmpty { out["resources"] = ZitadelJSON(resources) }
        if let scopes { out["scopes"] = ZitadelJSON(scopes) }
        if let projects, !projects.isEmpty {
            out["projects"] = .object(
                ZitadelJSONObject(projects.sorted { $0.key < $1.key }.map { ($0.key, .string($0.value)) }))
        }
        return .object(out)
    }

    init(
        state: String, nonce: String, verifier: String, returnTo: String, createdAt: Int, team: String? = nil,
        assurance: ZitadelAssurance? = nil, resources: [String]? = nil, scopes: [String]? = nil,
        projects: [String: String]? = nil
    ) {
        self.state = state
        self.nonce = nonce
        self.verifier = verifier
        self.returnTo = returnTo
        self.createdAt = createdAt
        self.team = team
        self.assurance = assurance
        self.resources = resources
        self.scopes = scopes
        self.projects = projects
    }

    init?(json: ZitadelJSON) {
        guard let state = json["state"]?.string, let created = json["created_at"]?.int else { return nil }
        var projects: [String: String]?
        if let found = json["projects"]?.object {
            projects = [:]
            for (key, value) in found { projects![key] = value.string }
        }
        self.init(
            state: state, nonce: json["nonce"]?.string ?? "", verifier: json["verifier"]?.string ?? "",
            returnTo: json["return_to"]?.string ?? "", createdAt: created, team: json["team"]?.string,
            assurance: ZitadelAssurance(json: json["assurance"]), resources: json["resources"]?.strings,
            scopes: json["scopes"]?.strings, projects: projects)
    }
}

let attemptSeconds = 600
private let maxAttempts = 5

/// The login attempts in flight, sealed in a cookie, so that two tabs do not break each other.
public struct ZitadelAttemptCookie: Sendable {
    private let sealer: ZitadelSealer
    private let clock: any ZitadelClock
    private let secure: Bool

    public init(sealer: ZitadelSealer, clock: any ZitadelClock = ZitadelSystemClock(), secure: Bool = true) {
        self.sealer = sealer
        self.clock = clock
        self.secure = secure
    }

    func read(_ request: ZitadelHttpRequest) -> [LoginAttempt] {
        guard let value = readCookies(request)[cookieName("zitadel-attempt", secure: secure)],
            let plain = sealer.open("attempt", value), let list = (try? ZitadelJSON.parse(plain))?.array
        else { return [] }
        let now = clock.now().timeIntervalSince1970
        return list.compactMap(LoginAttempt.init(json:)).filter { now < Double($0.createdAt + attemptSeconds) }
    }

    func write(_ attempts: [LoginAttempt]) throws -> String {
        let name = cookieName("zitadel-attempt", secure: secure)
        // The oldest attempts are dropped until the cookie fits the browser limit.
        var list = Array(attempts.suffix(maxAttempts))
        while !list.isEmpty {
            let value = try sealer.seal("attempt", ZitadelJSON.array(list.map(\.json)).text())
            if value.utf8.count <= 4000 { return setCookie(name, value, maxAge: attemptSeconds, secure: secure) }
            list.removeFirst()
        }
        return setCookie(name, "", maxAge: 0, secure: secure)
    }
}

/// The login page of the hosted mode, with `next` and the sign-in options.
func loginPageURL(_ loginPath: String, _ request: ZitadelURL, _ options: ZitadelSignInOptions) -> String {
    let page = ZitadelURL("http://app.invalid" + loginPath) ?? ZitadelURL("http://app.invalid/login")!
    let kept = (request.query ?? "").split(separator: "&").filter { pair in
        !ZitadelForm.decode(String(pair)).contains { $0.0 == "next" }
    }
    // The slashes are collapsed, so that `next` is never read as another host.
    let path = "/" + String(request.path.drop(while: { $0 == "/" }))
    var params = page.queryItems.filter { $0.0 != "next" }
    params.append(("next", kept.isEmpty ? path : "\(path)?\(kept.joined(separator: "&"))"))
    for (name, value) in [
        ("account_name", options.accountName), ("flow_purpose", options.flowPurpose), ("team_id", options.teamId),
    ] {
        if let value, !value.isEmpty {
            params.removeAll { $0.0 == name }
            params.append((name, value))
        }
    }
    params = params.enumerated().sorted { ($0.element.0, $0.offset) < ($1.element.0, $1.offset) }.map(\.element)
    return page.path + "?" + ZitadelForm.encode(params) + (page.fragment.map { "#\($0)" } ?? "")
}

func pendingSignIn(_ url: ZitadelURL) -> Bool {
    ["profiling", "reauth", "link_account"].contains(url.queryValue("flow_purpose") ?? "")
        || url.queryValue("auth_request") != nil || url.queryValue("flow") != nil
}
