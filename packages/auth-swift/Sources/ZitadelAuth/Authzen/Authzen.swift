import Foundation

public struct ZitadelEntity: Sendable, Equatable {
    public var type: String
    public var id: String
    public init(type: String, id: String) {
        self.type = type
        self.id = id
    }
}

public struct ZitadelEvaluation: Sendable {
    public var subject: ZitadelEntity
    public var action: String
    public var resource: ZitadelEntity
    public var context: ZitadelJSONObject

    public init(
        subject: ZitadelEntity, action: String, resource: ZitadelEntity,
        context: ZitadelJSONObject = ZitadelJSONObject()
    ) {
        self.subject = subject
        self.action = action
        self.resource = resource
        self.context = context
    }
}

public protocol ZitadelCoazEvaluator: Sendable {
    func evaluate(_ questions: [ZitadelEvaluation]) async throws -> [ZitadelAnswer]
}

/// Whether characters that OpenFGA reserves are encoded.
public enum ZitadelIdEncoding: Sendable { case none, openfga }

public struct ZitadelAuthZenConfig: Sendable {
    public var endpoint: String?
    public var tokenSource: (any ZitadelTokenSource)?
    public var maxEvaluations: Int
    public var idEncoding: ZitadelIdEncoding
    public var timeout: Double?

    public init(
        endpoint: String? = nil, tokenSource: (any ZitadelTokenSource)? = nil, maxEvaluations: Int = 20,
        idEncoding: ZitadelIdEncoding = .none, timeout: Double? = nil
    ) {
        self.endpoint = endpoint
        self.tokenSource = tokenSource
        self.maxEvaluations = maxEvaluations
        self.idEncoding = idEncoding
        self.timeout = timeout
    }
}

public struct ZitadelAuthZenSource: Sendable {
    public var issuer: String
    public var services: ZitadelServices
    public var serviceTokenSource: (@Sendable () throws -> any ZitadelTokenSource)?

    public init(
        issuer: String, services: ZitadelServices = ZitadelServices(),
        serviceTokenSource: (@Sendable () throws -> any ZitadelTokenSource)? = nil
    ) {
        self.issuer = issuer
        self.services = services
        self.serviceTokenSource = serviceTokenSource
    }
}

// An address with a user name could send the token to another place.
private func isEndpoint(_ value: String?) -> Bool {
    guard let value, isSecureURL(value), let url = ZitadelURL(value) else { return false }
    return url.userInfo == nil
}

private func trimSlash(_ text: String) -> String { text.hasSuffix("/") ? String(text.dropLast()) : text }

private let answerLimit = 1 << 20

// The white space of the other libraries. Unicode's own list differs between platforms.
private func isOpenfgaSpace(_ scalar: Unicode.Scalar) -> Bool {
    switch scalar.value {
    case 0x09...0x0d, 0x20, 0xa0, 0x1680, 0x2000...0x200a, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff: true
    default: false
    }
}

/// Asks an AuthZEN policy decision point, such as OpenFGA.
public actor ZitadelAuthZenDecider: ZitadelDecider, ZitadelCoazEvaluator {
    public nonisolated let answers: Set<ZitadelSubject.Kind> = [.action]
    private let source: ZitadelAuthZenSource
    private let options: ZitadelAuthZenConfig
    private var endpoints: (one: String, all: String?)?
    private var clients: [String: ZitadelAuthorizedClient] = [:]

    public init(_ source: ZitadelAuthZenSource, _ options: ZitadelAuthZenConfig = ZitadelAuthZenConfig()) throws {
        if let endpoint = options.endpoint, !isEndpoint(endpoint) { throw ZitadelAuthError.config("endpoint") }
        guard options.maxEvaluations >= 1 else { throw ZitadelAuthError.config("maxEvaluations") }
        self.source = source
        self.options = options
    }

    public init(_ auth: ZitadelAuth, _ options: ZitadelAuthZenConfig = ZitadelAuthZenConfig()) throws {
        let tokens = auth.tokens
        try self.init(
            ZitadelAuthZenSource(
                issuer: auth.issuer.value, services: auth.services, serviceTokenSource: { try tokens.service() }),
            options)
    }

    public func decide(_ questions: [ZitadelQuestion]) async throws -> [ZitadelAnswer] {
        try await evaluateAll(
            questions.map { question in
                guard case .action(let action) = question.subject, let object = question.object else {
                    throw ZitadelAuthError.config("decider")
                }
                var context = ZitadelJSONObject()
                if let team = question.team { context["team"] = .string(team.value) }
                return ZitadelEvaluation(
                    subject: ZitadelEntity(type: "identity", id: question.principal.id.value), action: action.value,
                    resource: ZitadelEntity(type: object.type, id: object.id), context: context)
            })
    }

    public func evaluate(_ questions: [ZitadelEvaluation]) async throws -> [ZitadelAnswer] {
        try await ask("deny_on_first_deny", questions)
    }

    public func evaluateAll(_ questions: [ZitadelEvaluation]) async throws -> [ZitadelAnswer] {
        try await ask("execute_all", questions)
    }

    // An answer without a decision is no answer.
    private func answer(_ value: ZitadelJSON?) throws -> ZitadelAnswer {
        guard let decision = value?["decision"]?.bool else { throw ZitadelAuthError(.serverUnavailable) }
        return ZitadelAnswer(allowed: decision)
    }

    private func ask(_ semantic: String, _ questions: [ZitadelEvaluation]) async throws -> [ZitadelAnswer] {
        if questions.isEmpty { return [] }
        guard questions.count <= options.maxEvaluations else { throw ZitadelAuthError.config("maxEvaluations") }
        func entity(_ one: ZitadelEntity) -> ZitadelJSON {
            ["type": .string(encode(one.type)), "id": .string(encode(one.id))]
        }
        let evaluations: [ZitadelJSON] = questions.map { one in
            [
                "subject": entity(one.subject), "action": ["name": .string(one.action)],
                "resource": entity(one.resource), "context": .object(one.context),
            ]
        }
        let found = try await find()
        if evaluations.count > 1, let all = found.all,
            let body = try await call(
                all, ["evaluations": .array(evaluations), "options": ["evaluations_semantic": .string(semantic)]],
                optional: true)
        {
            let list = try (body["evaluations"]?.array ?? []).map { try answer($0) }
            let stopped = semantic == "deny_on_first_deny" && list.last?.allowed == false
            if list.count > questions.count || (list.count < questions.count && !stopped) {
                throw ZitadelAuthError(.serverUnavailable)
            }
            return questions.indices.map { $0 < list.count ? list[$0] : ZitadelAnswer(allowed: false) }
        }
        // A server without the plural address answers one question at a time.
        var out: [ZitadelAnswer] = []
        for one in evaluations { out.append(try answer(try await call(found.one, one))) }
        return out
    }

    private func encode(_ value: String) -> String {
        guard options.idEncoding == .openfga else { return value }
        var out = ""
        for scalar in value.unicodeScalars {
            if ":#@%".unicodeScalars.contains(scalar) || isOpenfgaSpace(scalar) {
                for byte in String(scalar).utf8 { out += ZitadelForm.percent(byte) }
            } else {
                out.unicodeScalars.append(scalar)
            }
        }
        return out
    }

    // The endpoints are read from the metadata of the decision point once.
    private func find() async throws -> (one: String, all: String?) {
        if let given = options.endpoint.map(trimSlash) {
            return ("\(given)/access/v1/evaluation", "\(given)/access/v1/evaluations")
        }
        if let endpoints { return endpoints }
        // The well-known part goes between the host and the path (AuthZEN 1.0, section 9.2).
        guard let url = ZitadelURL(source.issuer) else { throw ZitadelAuthError.config("issuer") }
        let path = url.path == "/" ? "" : trimSlash(url.path)
        let document = try await call("\(url.origin)/.well-known/authzen-configuration\(path)", nil) ?? .null
        // The document must name the identifier that it was read for.
        guard let point = document["policy_decision_point"]?.string, trimSlash(point) == trimSlash(source.issuer)
        else { throw ZitadelAuthError.config("policy_decision_point") }
        let one = document["access_evaluation_endpoint"]?.string
        let all = document["access_evaluations_endpoint"]
        guard isEndpoint(one), let one, all == nil || isEndpoint(all?.string) else {
            throw ZitadelAuthError.config("authzen configuration")
        }
        let found = (one: one, all: all?.string)
        endpoints = found
        return found
    }

    // `nil` is a 404 of an optional address.
    private func call(_ url: String, _ body: ZitadelJSON?, optional: Bool = false) async throws -> ZitadelJSON? {
        var headers = ZitadelHeaders()
        headers.set("accept", "application/json")
        let tokens = try options.tokenSource ?? source.serviceTokenSource?()
        // A DPoP-bound token goes with its proof.
        let bound = body != nil && tokens?.proof is ZitadelDPoPSender
        if body != nil, let tokens, !bound {
            headers.set("authorization", "Bearer \(try await tokens.token().reveal())")
        }
        if body != nil { headers.set("content-type", "application/json") }
        var request = ZitadelHttpRequest(
            method: body == nil ? "GET" : "POST", url: url, headers: headers,
            body: Data((body?.text() ?? "").utf8), timeout: options.timeout ?? source.services.timeout)
        if body == nil { request.body = Data() }
        let response: ZitadelHttpResponse
        do {
            if bound, let tokens, let origin = ZitadelURL(url)?.origin {
                // One client per origin of the decision point, which keeps its nonce.
                let client =
                    try clients[origin] ?? ZitadelAuthorizedClient(tokens, origin: origin, services: source.services)
                clients[origin] = client
                response = try await client.send(request)
            } else {
                response = try await source.services.http.send(request)
            }
        } catch let error as ZitadelAuthError {
            throw error
        } catch {
            throw ZitadelAuthError(.serverUnavailable, cause: error)
        }
        if optional, response.status == 404 { return nil }
        // A part of a longer answer is no answer.
        if response.body.count > answerLimit { throw ZitadelAuthError(.serverUnavailable) }
        let value = response.status == 200 ? try? ZitadelJSON.parse(response.body) : nil
        if response.status == 200, value == nil { throw ZitadelAuthError(.serverUnavailable) }
        guard let value, value.object != nil else {
            throw ZitadelAuthError(response.status >= 500 ? .serverUnavailable : .serverRefused)
        }
        return value
    }
}
