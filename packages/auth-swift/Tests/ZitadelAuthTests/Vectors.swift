import Foundation
import Testing
import ZitadelAuthTestKit

@testable import ZitadelAuth

/// The shared vectors of all libraries, read in place.
let vectorFolder = URL(fileURLWithPath: #filePath)
    .deletingLastPathComponent().appendingPathComponent("../../../auth-testdata/vectors").standardized

func vectors(_ name: String) throws -> ZitadelJSON {
    try ZitadelJSON.parse(Data(contentsOf: vectorFolder.appendingPathComponent("\(name).json")))
}

private let record = URL(fileURLWithPath: #filePath)
    .deletingLastPathComponent().appendingPathComponent("../../test-output/vectors.txt").standardized

private final class Recorder: @unchecked Sendable {
    private let lock = NSLock()
    private var started = false

    func add(_ line: String) throws {
        lock.lock()
        defer { lock.unlock() }
        let files = FileManager.default
        try files.createDirectory(at: record.deletingLastPathComponent(), withIntermediateDirectories: true)
        if !started {
            // Lines of an earlier run would hide a case that no longer runs.
            try? files.removeItem(at: record)
            _ = files.createFile(atPath: record.path, contents: nil)
            started = true
        }
        let out = try FileHandle(forWritingTo: record)
        defer { try? out.close() }
        _ = try out.seekToEnd()
        try out.write(contentsOf: Data("\(line)\n".utf8))
    }
}

private let recorder = Recorder()

/// Runs every case of the list at `section`, and records each one that ran to its end.
func each(_ file: String, _ section: String, _ body: (ZitadelJSON) async throws -> Void) async throws {
    var value: ZitadelJSON? = try vectors(file)
    for key in section.split(separator: ".") { value = value?[String(key)] }
    for (index, one) in try list(value).enumerated() {
        try await body(one)
        try recorder.add("\(file).json#\(section)/\(one["name"]?.string ?? String(index))")
    }
}

/// One case of a list, for `@Test(arguments:)`. Call `ran()` as the last statement of the
/// test, so that only a case that passed to its end is recorded.
struct Vector: Sendable, CustomTestStringConvertible {
    let id: String
    let value: ZitadelJSON

    var testDescription: String { id }
    subscript(_ key: String) -> ZitadelJSON? { value[key] }
    func ran() throws { try recorder.add(id) }
}

/// The cases of the list at `section`.
func cases(_ file: String, _ section: String) -> [Vector] {
    var value = try? vectors(file)
    for key in section.split(separator: ".") { value = value?[String(key)] }
    let found = value?.array ?? []
    precondition(!found.isEmpty, "no cases at \(file)#\(section)")
    return found.enumerated().map { index, one in
        Vector(id: "\(file).json#\(section)/\(one["name"]?.string ?? String(index))", value: one)
    }
}

func list(_ value: ZitadelJSON?) throws -> [ZitadelJSON] {
    let found = try #require(value?.array)
    #expect(!found.isEmpty)
    return found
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
