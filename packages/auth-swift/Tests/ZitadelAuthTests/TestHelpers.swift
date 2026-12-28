import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

/// One case of a table, for `@Test(arguments:)`. Its values are written in the test that uses it.
struct Vector: Sendable, CustomTestStringConvertible {
    let id: String
    let value: ZitadelJSON

    var testDescription: String { id }
    subscript(_ key: String) -> ZitadelJSON? { value[key] }
}

func canonical(_ value: ZitadelJSON?) -> String {
    switch value {
    case .object(let object):
        return "{"
            + object.keys.sorted().map { "\($0.debugDescription):\(canonical(object[$0]))" }.joined(separator: ",")
            + "}"
    case .array(let array): return "[" + array.map { canonical($0) }.joined(separator: ",") + "]"
    case .some(let other): return other.text()
    case .none: return "absent"
    }
}

func headers(_ value: ZitadelJSON?) -> ZitadelHeaders {
    var out = ZitadelHeaders()
    for (name, one) in value?.object ?? ZitadelJSONObject() { out.add(name, one.string ?? "") }
    return out
}

func errorCode(_ work: () async throws -> Void) async -> String? {
    do {
        try await work()
        return nil
    } catch let error as ZitadelAuthError {
        return error.code.rawValue
    } catch {
        return "other: \(error)"
    }
}

func clockAt(_ seconds: ZitadelJSON?) -> ZitadelFixedClock {
    ZitadelFixedClock(Date(timeIntervalSince1970: seconds?.number ?? 0))
}

func publicKeys(_ jwks: ZitadelJSON?) -> [ZitadelPublicKey] {
    ZitadelKeySet.publicKeys(jwks?.text() ?? "")
}

/// Answers every request with one JSON value.
func always(_ status: Int = 200, _ body: ZitadelJSON?) -> ZitadelClosureHttpClient {
    let text = body?.text() ?? ""
    return ZitadelClosureHttpClient { _ in
        var head = ZitadelHeaders()
        head.set("content-type", "application/json")
        return ZitadelHttpResponse(status: status, headers: head, body: Data(text.utf8))
    }
}
