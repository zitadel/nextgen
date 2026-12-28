import Foundation

let openMethods: Set<String> = [
    "initialize", "ping", "server/discover", "tools/list", "prompts/list", "resources/list",
    "resources/templates/list",
]
private let protocolKeys = [
    "jsonrpc", "id", "method", "params", "name", "uri", "arguments", "ref", "type", "result", "error",
]
private let maxDepth = 64

enum ZitadelListKind: Sendable, Hashable { case tools, prompts, resources }

struct Listing: Sendable {
    var field: String
    var list: ZitadelListKind
    var key: String
    var call: String?
}

// The list methods: the field of their entries, their rules, the key that names one,
// and the method that calls one.
let listings: [String: Listing] = [
    "tools/list": Listing(field: "tools", list: .tools, key: "name", call: "tools/call"),
    "prompts/list": Listing(field: "prompts", list: .prompts, key: "name", call: "prompts/get"),
    "resources/list": Listing(field: "resources", list: .resources, key: "uri", call: "resources/read"),
    // A template names no entity, so only its rule is checked.
    "resources/templates/list": Listing(field: "resourceTemplates", list: .resources, key: "uriTemplate", call: nil),
]

func foldKey(_ key: String) -> String { key.uppercased().lowercased() }

private struct Invalid: Error {}

/// Reads a message as strictly as every reader of it must: no repeated key, no key of
/// the protocol in another case and no number of the arguments that loses digits.
public func zitadelParseStrict(_ text: String) throws -> ZitadelJSON {
    // Parsing comes first, so only valid JSON is scanned.
    let value = try ZitadelJSON.parse(text)
    let bytes = Array(text.utf8)
    var stack: [(keys: Set<String>?, key: String)] = []
    var at = 0
    while at < bytes.count {
        let byte = bytes[at]
        switch byte {
        case UInt8(ascii: "{"), UInt8(ascii: "["):
            stack.append((byte == UInt8(ascii: "{") ? [] : nil, ""))
            if stack.count > maxDepth { throw Invalid() }
            at += 1
        case UInt8(ascii: "}"), UInt8(ascii: "]"):
            _ = stack.popLast()
            at += 1
        case UInt8(ascii: "\""):
            var end = at + 1
            while end < bytes.count, bytes[end] != UInt8(ascii: "\"") {
                end += bytes[end] == UInt8(ascii: "\\") ? 2 : 1
            }
            var next = end + 1
            while next < bytes.count, [32, 9, 10, 13].contains(bytes[next]) { next += 1 }
            if next < bytes.count, bytes[next] == UInt8(ascii: ":"), !stack.isEmpty {
                let literal = String(decoding: bytes[at...min(end, bytes.count - 1)], as: UTF8.self)
                guard let key = try ZitadelJSON.parse("[\(literal)]")[0]?.string else { throw Invalid() }
                let folded = foldKey(key)
                // The letters outside ASCII that a reader without case takes for ASCII ones.
                guard var keys = stack[stack.count - 1].keys, !keys.contains(folded),
                    !key.unicodeScalars.contains(where: { $0.value == 0x17f || $0.value == 0x212a })
                else { throw Invalid() }
                keys.insert(folded)
                stack[stack.count - 1] = (keys, key)
                // The keys of tool arguments are data of the tool.
                let isProtocol = stack.dropLast().allSatisfy { $0.key != "arguments" }
                if isProtocol, protocolKeys.contains(where: { $0 != key && $0 == folded }) { throw Invalid() }
            }
            at = end + 1
        case UInt8(ascii: "-"), UInt8(ascii: "0")...UInt8(ascii: "9"):
            var end = at + 1
            while end < bytes.count,
                (48...57).contains(bytes[end]) || "+-.eE".utf8.contains(bytes[end])
            {
                end += 1
            }
            let number = String(decoding: bytes[at..<end], as: UTF8.self)
            if stack.contains(where: { $0.key == "arguments" }), losesDigits(number) { throw Invalid() }
            at = end
        default:
            at += 1
        }
    }
    try checkTypes(value)
    return value
}

/// True for a number that a reader of 64-bit floating point numbers takes for another one.
private func losesDigits(_ number: String) -> Bool {
    if !number.contains(where: { ".eE".contains($0) }) {
        guard let whole = Int64(number) else { return true }
        return whole.magnitude > 1 << 53
    }
    guard let value = Double(number), value.isFinite else { return true }
    return value == value.rounded() && decimal(number) != decimal(String(value))
}

/// The value of a number as its significant digits and power of ten.
private func decimal(_ number: String) -> String {
    let parts = number.lowercased().drop { $0 == "-" }.split(separator: "e", maxSplits: 1)
    let mantissa = (parts.first ?? "").split(separator: ".", maxSplits: 1, omittingEmptySubsequences: false)
    let fraction = mantissa.count > 1 ? mantissa[1] : ""
    let digits = ((mantissa.first ?? "") + fraction).drop { $0 == "0" }
    let trailing = digits.reversed().prefix { $0 == "0" }.count
    let significant = digits.dropLast(trailing)
    if significant.isEmpty { return "0" }
    let power = parts.count > 1 ? Int(parts[1]) ?? 0 : 0
    return "\(significant)e\(power &- fraction.count &+ trailing)"
}

private func members(_ value: ZitadelJSON?, _ strings: [String]) throws -> ZitadelJSONObject {
    guard let value, value != .null else { return ZitadelJSONObject() }
    guard let object = value.object else { throw Invalid() }
    for key in strings {
        if let found = object[key], found != .null, found.string == nil { throw Invalid() }
    }
    return object
}

private func checkTypes(_ message: ZitadelJSON) throws {
    if message == .null { throw Invalid() }
    // A batch hides its messages from a reader that expects one.
    if message.array != nil { throw Invalid() }
    let top = try members(message, ["method"])
    let read = try members(top["params"], ["name", "uri"])
    _ = try members(read["arguments"], [])
    let named =
        top["method"]?.string == "completion/complete" ? try members(read["ref"], ["type", "name", "uri"]) : read
    // A broken escape is replaced differently by different readers.
    let texts = (named["name"]?.string ?? "") + (named["uri"]?.string ?? "")
    if texts.unicodeScalars.contains("\u{fffd}") { throw Invalid() }
}
