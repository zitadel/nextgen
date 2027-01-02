import Foundation

public struct ZitadelAction: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws {
        guard !value.isEmpty else { throw ZitadelAuthError.config("action") }
        self.value = value
    }
}

public struct ZitadelObjectRef: Sendable, Hashable {
    public let type: String
    public let id: String
    public init(_ type: String, _ id: String) throws {
        guard !type.isEmpty, !id.isEmpty else { throw ZitadelAuthError.config("object") }
        self.type = type
        self.id = id
    }
}

/// What a question is about.
public enum ZitadelSubject: Sendable, Hashable {
    case role(ZitadelRole)
    case scope(ZitadelScope)
    case action(ZitadelAction)

    public enum Kind: Sendable, Hashable { case role, scope, action }

    public var kind: Kind {
        switch self {
        case .role: .role
        case .scope: .scope
        case .action: .action
        }
    }

    public var value: String {
        switch self {
        case .role(let role): role.value
        case .scope(let scope): scope.value
        case .action(let action): action.value
        }
    }
}

public struct ZitadelQuestion: Sendable {
    public var principal: ZitadelPrincipal
    public var subject: ZitadelSubject
    public var object: ZitadelObjectRef?
    public var team: ZitadelTeamId?

    public init(
        principal: ZitadelPrincipal, subject: ZitadelSubject, object: ZitadelObjectRef? = nil,
        team: ZitadelTeamId? = nil
    ) {
        self.principal = principal
        self.subject = subject
        self.object = object
        self.team = team
    }
}

public struct ZitadelAnswer: Sendable, Equatable {
    public var allowed: Bool
    public var reason: String?
    public init(allowed: Bool, reason: String? = nil) {
        self.allowed = allowed
        self.reason = reason
    }
}

public protocol ZitadelDecider: Sendable {
    /// The kinds of subjects that it answers.
    var answers: Set<ZitadelSubject.Kind> { get }
    func decide(_ questions: [ZitadelQuestion]) async throws -> [ZitadelAnswer]
}

extension ZitadelDecider {
    public var answers: Set<ZitadelSubject.Kind> { [.action] }
}

public struct ZitadelRoleDecider: ZitadelDecider {
    public let answers: Set<ZitadelSubject.Kind> = [.role]
    public init() {}

    public func decide(_ questions: [ZitadelQuestion]) async throws -> [ZitadelAnswer] {
        try questions.map { question in
            guard case .role(let role) = question.subject else { throw ZitadelAuthError.config("decider") }
            return question.principal.holds(role, team: question.team)
                ? ZitadelAnswer(allowed: true) : ZitadelAnswer(allowed: false, reason: "role missing")
        }
    }
}

public struct ZitadelScopeDecider: ZitadelDecider {
    public let answers: Set<ZitadelSubject.Kind> = [.scope]
    public init() {}

    public func decide(_ questions: [ZitadelQuestion]) async throws -> [ZitadelAnswer] {
        try questions.map { question in
            guard case .scope(let scope) = question.subject else { throw ZitadelAuthError.config("decider") }
            return question.principal.hasScope(scope)
                ? ZitadelAnswer(allowed: true) : ZitadelAnswer(allowed: false, reason: "scope missing")
        }
    }
}

/// Sends each question to the decider that answers its kind.
public struct ZitadelPermissions: ZitadelDecider {
    private let deciders: [any ZitadelDecider]

    public init(_ deciders: [any ZitadelDecider] = [ZitadelRoleDecider(), ZitadelScopeDecider()]) {
        self.deciders = deciders
    }

    public var answers: Set<ZitadelSubject.Kind> { deciders.reduce(into: []) { $0.formUnion($1.answers) } }

    public func canAnswer(_ kind: ZitadelSubject.Kind) -> Bool { answers.contains(kind) }

    /// True when a decider of the application, and not a built-in one, answers this kind.
    func answersCustom(_ kind: ZitadelSubject.Kind) -> Bool {
        guard let decider = deciders.first(where: { $0.answers.contains(kind) }) else { return false }
        return !(decider is ZitadelRoleDecider || decider is ZitadelScopeDecider)
    }

    /// False if the decider of this kind ignores the team of a question.
    func readsTeam(_ kind: ZitadelSubject.Kind) -> Bool {
        !(deciders.first { $0.answers.contains(kind) } is ZitadelScopeDecider)
    }

    public func decide(_ questions: [ZitadelQuestion]) async throws -> [ZitadelAnswer] {
        var groups: [Int: [Int]] = [:]
        for (index, question) in questions.enumerated() {
            let kind = question.subject.kind
            guard let decider = deciders.firstIndex(where: { $0.answers.contains(kind) }),
                question.object == nil || kind == .action
            else { throw ZitadelAuthError.config("decider") }
            groups[decider, default: []].append(index)
        }
        var answers = questions.map { _ in ZitadelAnswer(allowed: false, reason: "no answer") }
        for (decider, indexes) in groups.sorted(by: { $0.key < $1.key }) {
            let found = try await deciders[decider].decide(indexes.map { questions[$0] })
            guard found.count == indexes.count else { throw ZitadelAuthError(.serverRefused) }
            for (position, index) in indexes.enumerated() { answers[index] = found[position] }
        }
        return answers
    }
}
