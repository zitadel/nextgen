import Foundation

private let defaultSeconds = 600
private let maximumSeconds = 3600

public struct ZitadelUrlQuestion: Sendable {
    public var path: String
    public var message: String
    public var ttlSeconds: Int?
    public init(path: String, message: String, ttlSeconds: Int? = nil) {
        self.path = path
        self.message = message
        self.ttlSeconds = ttlSeconds
    }
}

public enum ZitadelUrlQuestionState: Sendable {
    case answered
    /// The result that the tool returns, so that the client asks the user.
    case unanswered(result: ZitadelJSON)
}

public struct ZitadelUrlAnswer: Sendable {
    let done: @Sendable () async throws -> Void
    public func complete() async throws { try await done() }
}

/// The call of a tool that the request made.
public struct ZitadelToolCall: Sendable, Equatable {
    public var name: ZitadelJSON
    public var arguments: ZitadelJSON
    public init(name: ZitadelJSON, arguments: ZitadelJSON) {
        self.name = name
        self.arguments = arguments
    }
}

/// What the tool knows of its request.
public struct ZitadelToolContext: Sendable {
    public var requestId: ZitadelJSON
    public var authInfo: ZitadelMcpAuthInfo?
    /// The `_meta` of the request, with the capabilities of the client.
    public var envelope: ZitadelJSON?

    public init(requestId: ZitadelJSON, authInfo: ZitadelMcpAuthInfo?, envelope: ZitadelJSON? = nil) {
        self.requestId = requestId
        self.authInfo = authInfo
        self.envelope = envelope
    }
}

// JSON with sorted keys, so that the same call always gives the same text.
private func stable(_ value: ZitadelJSON) -> String {
    switch value {
    case .array(let list): "[\(list.map(stable).joined(separator: ","))]"
    case .object(let object):
        "{"
            + object.keys.sorted { $0.utf16.lexicographicallyPrecedes($1.utf16) }.map {
                "\(ZitadelJSON.string($0).text()):\(stable(object[$0] ?? .null))"
            }.joined(separator: ",") + "}"
    default: value.text()
    }
}

/// Asks the signed-in user on a page of the application before a tool goes on.
public struct ZitadelUrlQuestions: Sendable {
    private let auth: ZitadelAuth
    private let origin: String

    public init(_ auth: ZitadelAuth, resourceURL: String) throws {
        guard let url = ZitadelURL(resourceURL) else { throw ZitadelAuthError.config("resourceUrl") }
        self.auth = auth
        origin = url.origin
    }

    private func sealer() throws -> ZitadelSealer {
        guard let secrets = auth.config.secrets else { throw ZitadelAuthError.config("secrets") }
        return try ZitadelSealer(secrets)
    }

    public func ask(_ context: ZitadelToolContext, _ question: ZitadelUrlQuestion) async throws
        -> ZitadelUrlQuestionState
    {
        guard let principal = context.authInfo?.principal,
            let call = context.authInfo?.calls[context.requestId.text()]
        else { throw ZitadelAuthError(.loginRequired) }
        let ttl = question.ttlSeconds ?? defaultSeconds
        let path = question.path
        guard !question.message.isEmpty, ttl > 0, ttl <= maximumSeconds, parseLocalPath(path) != nil || path == "/",
            path.hasPrefix("/"), !path.hasPrefix("//"), !path.unicodeScalars.contains("\\"),
            let page = ZitadelURL(origin + path), page.origin == origin
        else { throw ZitadelAuthError.config("question") }
        let sealer = try sealer()
        let bound = stable(
            .array([.string(auth.issuer.value), .string(principal.id.value), call.name, call.arguments, .string(path)]))
        let id = sha256(Data(bound.utf8)).map { String(format: "%02x", $0) }.joined()
        let key = "zitadel:mcp:question:\(id)"
        let cache = auth.services.cache
        // Only one of two retries at the same time uses the answer.
        if let answer = try await cache.get("\(key):answered"),
            try await cache.addIfAbsent("\(key):used:\(answer)", lifeSeconds: maximumSeconds)
        {
            return .answered
        }
        let expires = Int((auth.services.clock.now().timeIntervalSince1970 + Double(ttl)).rounded(.down))
        let value: ZitadelJSON = [
            "key": .string(key), "user": .string(principal.id.value), "expires": ZitadelJSON(expires),
        ]
        let sealed = try sealer.seal("mcp-question", value.text())
        let href = page.addingQuery([("question", sealed)]).description
        let short = String(id.prefix(32))
        let opensLinks = context.envelope?["io.modelcontextprotocol/clientCapabilities"]?["elicitation"]?["url"] != nil
        if !opensLinks {
            let text = "\(question.message)\n\(href)\nThen try again."
            return .unanswered(
                result: ["content": [["type": "text", "text": .string(text)]], "isError": true])
        }
        return .unanswered(result: [
            "resultType": "input_required",
            "inputRequests": [
                "url": [
                    "method": "elicitation/create",
                    "params": [
                        "mode": "url", "message": .string(question.message), "url": .string(href),
                        "elicitationId": .string(short),
                    ],
                ]
            ],
            "requestState": .string(short),
        ])
    }

    /// Offers the consent link of a `consent_required` error to the user. The link is never fetched.
    /// The consent page must check that its user is the one who asked, because the link is not
    /// tied to a session of the application.
    public func askConsent(_ context: ZitadelToolContext, _ error: ZitadelAuthError) throws
        -> ZitadelUrlQuestionState
    {
        guard let link = error.consentURL else { throw ZitadelAuthError.config("consentUrl") }
        guard let url = ZitadelURL(link), url.scheme == "https", url.userInfo == nil,
            consentOrigins().contains(url.origin)
        else { throw ZitadelAuthError(.serverRefused) }
        let opensLinks = context.envelope?["io.modelcontextprotocol/clientCapabilities"]?["elicitation"]?["url"] != nil
        if !opensLinks {
            let text = "The app needs your consent for this request. Give consent, then try again."
            return .unanswered(
                result: ["content": [["type": "text", "text": .string(text)]], "isError": true])
        }
        let id = sha256(Data(url.description.utf8)).map { String(format: "%02x", $0) }.joined()
        let short = String(id.prefix(32))
        return .unanswered(result: [
            "resultType": "input_required",
            "inputRequests": [
                "url": [
                    "method": "elicitation/create",
                    "params": [
                        "mode": "url", "message": "Give consent, then try again.", "url": .string(url.description),
                        "elicitationId": .string(short),
                    ],
                ]
            ],
            "requestState": .string(short),
        ])
    }

    private func consentOrigins() -> Set<String> {
        var found: Set<String> = []
        if let issuer = ZitadelURL(auth.issuer.value) { found.insert(issuer.origin) }
        for origin in auth.options.consentOrigins {
            if let allowed = ZitadelURL(origin) { found.insert(allowed.origin) }
        }
        return found
    }

    /// Reads the question on the page of the application, for the signed-in user.
    public func answer(_ request: ZitadelHttpRequest) async throws -> ZitadelUrlAnswer {
        let invalid = ZitadelAuthError(.callbackInvalid)
        guard let sealed = request.address?.queryValue("question"), !sealed.isEmpty,
            let plain = try sealer().open("mcp-question", sealed), let question = try? ZitadelJSON.parse(plain),
            let key = question["key"]?.string, let user = question["user"]?.string,
            let expires = question["expires"]?.number
        else { throw invalid }
        let services = auth.services
        let left: @Sendable () -> Int = { Int((expires - services.clock.now().timeIntervalSince1970).rounded(.up)) }
        guard left() > 0 else { throw invalid }
        guard !carriesToken(request), let session = try await auth.sessions.load(request) else {
            throw ZitadelAuthError(.loginRequired)
        }
        guard session.userId.value == user else { throw ZitadelAuthError(.permissionMissing) }
        return ZitadelUrlAnswer {
            guard left() > 0 else { throw invalid }
            try await services.cache.put("\(key):answered", randomValue(services.random), lifeSeconds: left())
        }
    }
}
