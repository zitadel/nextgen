import Foundation

/// Reads the expressions of a COAZ mapping.
public protocol ZitadelExpressionEvaluator: Sendable {
    /// Returns `nil` for an optional value that is missing.
    func evaluate(_ expression: String, token: ZitadelJSON, params: ZitadelJSON) throws -> ZitadelJSON?
}

private func isName(_ text: Substring) -> Bool {
    guard let first = text.utf8.first, first == 95 || (first | 32 >= 97 && first | 32 <= 122) else { return false }
    return text.utf8.allSatisfy { $0 == 95 || ($0 >= 48 && $0 <= 57) || ($0 | 32 >= 97 && $0 | 32 <= 122) }
}

// `token.a.?b`, or `nil` for another text.
func expressionPath(_ expression: Substring) -> (root: Substring, steps: [(name: Substring, optional: Bool)])? {
    let parts = expression.split(separator: ".", omittingEmptySubsequences: false)
    guard parts.count > 1, parts[0] == "token" || parts[0] == "params" else { return nil }
    var steps: [(Substring, Bool)] = []
    for part in parts.dropFirst() {
        let optional = part.hasPrefix("?")
        let name = optional ? part.dropFirst() : part
        guard isName(name) else { return nil }
        steps.append((name, optional))
    }
    return (parts[0], steps)
}

private func isNumber(_ text: Substring) -> Bool {
    text.wholeMatch(of: /-?[0-9]+(\.[0-9]+)?([eE][+-]?[0-9]+)?/) != nil
}

/// The part of CEL that the mappings need: literals and field paths.
public struct ZitadelCelSubset: ZitadelExpressionEvaluator {
    public init() {}

    public func evaluate(_ expression: String, token: ZitadelJSON, params: ZitadelJSON) throws -> ZitadelJSON? {
        guard expression.hasPrefix("$") else { return .string(expression) }
        if expression.hasPrefix("$$") { return .string(String(expression.dropFirst())) }
        let body = expression.dropFirst()
        if body == "true" { return .bool(true) }
        if body == "false" { return .bool(false) }
        if body == "null" { return .null }
        if body.count >= 2, let quote = body.first, quote == "'" || quote == "\"", body.last == quote {
            let inner = body.dropFirst().dropLast()
            if !inner.contains(quote), !inner.contains("\\") { return .string(String(inner)) }
        }
        if isNumber(body), let number = Double(body) { return .number(number) }
        let invalid = ZitadelAuthError.config("expression")
        guard let path = expressionPath(body) else { throw invalid }
        var value = path.root == "token" ? token : params
        for step in path.steps {
            guard let next = value.object?[String(step.name)] else {
                if step.optional { return nil }
                throw invalid
            }
            value = next
        }
        return value
    }
}
