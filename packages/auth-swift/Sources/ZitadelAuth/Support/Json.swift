import Foundation

/// A strict JSON value. Objects keep the order of their members.
///
/// The parser refuses repeated keys, invalid UTF-8, a byte order mark, numbers that are
/// not finite, and nesting deeper than 64 levels.
public indirect enum ZitadelJSON: Sendable, Equatable {
    case null
    case bool(Bool)
    case number(Double)
    case string(String)
    case array([ZitadelJSON])
    case object(ZitadelJSONObject)

    public static func parse(_ data: Data) throws -> ZitadelJSON {
        var parser = JSONParser(bytes: Array(data))
        let value = try parser.value(depth: 0)
        parser.space()
        guard parser.at == parser.bytes.count else { throw JSONError.invalid }
        return value
    }

    public static func parse(_ text: String) throws -> ZitadelJSON { try parse(Data(text.utf8)) }

    public var string: String? {
        if case .string(let v) = self { return v }
        return nil
    }
    public var bool: Bool? {
        if case .bool(let v) = self { return v }
        return nil
    }
    public var number: Double? {
        if case .number(let v) = self { return v }
        return nil
    }
    public var int: Int? {
        guard let n = number, abs(n) < 1e15, n == n.rounded() else { return nil }
        return Int(n)
    }
    public var array: [ZitadelJSON]? {
        if case .array(let v) = self { return v }
        return nil
    }
    public var object: ZitadelJSONObject? {
        if case .object(let v) = self { return v }
        return nil
    }
    public var isNull: Bool { self == .null }
    public var strings: [String]? { array?.compactMap(\.string) }

    public subscript(_ key: String) -> ZitadelJSON? { object?[key] }
    public subscript(_ index: Int) -> ZitadelJSON? {
        guard let array, index >= 0, index < array.count else { return nil }
        return array[index]
    }

    public func data() -> Data { Data(text().utf8) }

    public func text() -> String {
        var out = ""
        write(&out)
        return out
    }

    private func write(_ out: inout String) {
        switch self {
        case .null: out += "null"
        case .bool(let v): out += v ? "true" : "false"
        case .number(let v):
            if v == v.rounded(), abs(v) < 9e15 { out += String(Int64(v)) } else { out += String(v) }
        case .string(let v): Self.quote(v, &out)
        case .array(let v):
            out += "["
            for (i, item) in v.enumerated() {
                if i > 0 { out += "," }
                item.write(&out)
            }
            out += "]"
        case .object(let v):
            out += "{"
            for (i, key) in v.keys.enumerated() {
                if i > 0 { out += "," }
                Self.quote(key, &out)
                out += ":"
                v[key]!.write(&out)
            }
            out += "}"
        }
    }

    private static func quote(_ value: String, _ out: inout String) {
        out += "\""
        for scalar in value.unicodeScalars {
            switch scalar {
            case "\"": out += "\\\""
            case "\\": out += "\\\\"
            case "\u{8}": out += "\\b"
            case "\u{C}": out += "\\f"
            case "\n": out += "\\n"
            case "\r": out += "\\r"
            case "\t": out += "\\t"
            default:
                if scalar.value < 0x20 {
                    let hex = String(scalar.value, radix: 16)
                    out += "\\u" + String(repeating: "0", count: 4 - hex.count) + hex
                } else {
                    out.unicodeScalars.append(scalar)
                }
            }
        }
        out += "\""
    }
}

extension ZitadelJSON: ExpressibleByStringLiteral, ExpressibleByIntegerLiteral, ExpressibleByBooleanLiteral,
    ExpressibleByFloatLiteral, ExpressibleByArrayLiteral, ExpressibleByDictionaryLiteral, ExpressibleByNilLiteral
{
    public init(stringLiteral value: String) { self = .string(value) }
    public init(integerLiteral value: Int) { self = .number(Double(value)) }
    public init(booleanLiteral value: Bool) { self = .bool(value) }
    public init(floatLiteral value: Double) { self = .number(value) }
    public init(arrayLiteral elements: ZitadelJSON...) { self = .array(elements) }
    public init(dictionaryLiteral elements: (String, ZitadelJSON)...) { self = .object(ZitadelJSONObject(elements)) }
    public init(nilLiteral: ()) { self = .null }
    public init(_ value: String) { self = .string(value) }
    public init(_ value: Int) { self = .number(Double(value)) }
    public init(_ value: [String]) { self = .array(value.map { .string($0) }) }
}

/// The members of a JSON object, in the order they were added.
public struct ZitadelJSONObject: Sendable, Equatable, Sequence {
    public private(set) var keys: [String] = []
    private var values: [String: ZitadelJSON] = [:]

    public init() {}
    public init(_ pairs: [(String, ZitadelJSON)]) { for (k, v) in pairs { self[k] = v } }

    public var count: Int { keys.count }
    public var isEmpty: Bool { keys.isEmpty }

    public subscript(_ key: String) -> ZitadelJSON? {
        get { values[key] }
        set {
            if let newValue {
                if values.updateValue(newValue, forKey: key) == nil { keys.append(key) }
            } else if values.removeValue(forKey: key) != nil {
                keys.removeAll { $0 == key }
            }
        }
    }

    public func makeIterator() -> AnyIterator<(String, ZitadelJSON)> {
        var index = 0
        return AnyIterator {
            guard index < keys.count else { return nil }
            let key = keys[index]
            index += 1
            return (key, values[key]!)
        }
    }

    public static func == (lhs: ZitadelJSONObject, rhs: ZitadelJSONObject) -> Bool { lhs.values == rhs.values }
}

enum JSONError: Error { case invalid, duplicateKey }

private struct JSONParser {
    let bytes: [UInt8]
    var at = 0

    mutating func space() {
        while at < bytes.count, bytes[at] == 32 || bytes[at] == 9 || bytes[at] == 10 || bytes[at] == 13 { at += 1 }
    }

    mutating func value(depth: Int) throws -> ZitadelJSON {
        guard depth < 64 else { throw JSONError.invalid }
        space()
        guard at < bytes.count else { throw JSONError.invalid }
        switch bytes[at] {
        case UInt8(ascii: "{"):
            at += 1
            var object = ZitadelJSONObject()
            space()
            if take("}") { return .object(object) }
            while true {
                space()
                let key = try string()
                // Compare the scalars, so that two keys that only differ in normalization stay apart.
                guard object[key] == nil else { throw JSONError.duplicateKey }
                space()
                guard take(":") else { throw JSONError.invalid }
                object[key] = try value(depth: depth + 1)
                space()
                if take(",") { continue }
                guard take("}") else { throw JSONError.invalid }
                return .object(object)
            }
        case UInt8(ascii: "["):
            at += 1
            var array: [ZitadelJSON] = []
            space()
            if take("]") { return .array(array) }
            while true {
                array.append(try value(depth: depth + 1))
                space()
                if take(",") { continue }
                guard take("]") else { throw JSONError.invalid }
                return .array(array)
            }
        case UInt8(ascii: "\""): return .string(try string())
        case UInt8(ascii: "t"):
            try word("true")
            return .bool(true)
        case UInt8(ascii: "f"):
            try word("false")
            return .bool(false)
        case UInt8(ascii: "n"):
            try word("null")
            return .null
        default: return .number(try number())
        }
    }

    mutating func take(_ c: Character) -> Bool {
        guard at < bytes.count, bytes[at] == c.asciiValue else { return false }
        at += 1
        return true
    }

    mutating func word(_ w: String) throws {
        for c in w.utf8 {
            guard at < bytes.count, bytes[at] == c else { throw JSONError.invalid }
            at += 1
        }
    }

    mutating func number() throws -> Double {
        let start = at
        func digits() throws {
            let first = at
            while at < bytes.count, bytes[at] >= 48, bytes[at] <= 57 { at += 1 }
            guard at > first else { throw JSONError.invalid }
        }
        _ = take("-")
        if !take("0") { try digits() }
        if take(".") { try digits() }
        if take("e") || take("E") {
            if !take("+") { _ = take("-") }
            try digits()
        }
        guard let v = Double(String(decoding: bytes[start..<at], as: UTF8.self)), v.isFinite else {
            throw JSONError.invalid
        }
        return v
    }

    mutating func string() throws -> String {
        guard take("\"") else { throw JSONError.invalid }
        var out: [UInt8] = []
        func hex4() throws -> UInt32 {
            guard at + 4 <= bytes.count, bytes[at..<(at + 4)].allSatisfy({ Character(Unicode.Scalar($0)).isHexDigit }),
                let v = UInt32(String(decoding: bytes[at..<(at + 4)], as: UTF8.self), radix: 16)
            else { throw JSONError.invalid }
            at += 4
            return v
        }
        while true {
            guard at < bytes.count else { throw JSONError.invalid }
            let b = bytes[at]
            at += 1
            if b == UInt8(ascii: "\"") { break }
            guard b >= 0x20 else { throw JSONError.invalid }
            guard b == UInt8(ascii: "\\") else {
                out.append(b)
                continue
            }
            guard at < bytes.count else { throw JSONError.invalid }
            let e = bytes[at]
            at += 1
            switch e {
            case UInt8(ascii: "\""), UInt8(ascii: "\\"), UInt8(ascii: "/"): out.append(e)
            case UInt8(ascii: "b"): out.append(8)
            case UInt8(ascii: "f"): out.append(12)
            case UInt8(ascii: "n"): out.append(10)
            case UInt8(ascii: "r"): out.append(13)
            case UInt8(ascii: "t"): out.append(9)
            case UInt8(ascii: "u"):
                var code = try hex4()
                if code >= 0xD800, code < 0xDC00, at + 6 <= bytes.count, bytes[at] == UInt8(ascii: "\\"),
                    bytes[at + 1] == UInt8(ascii: "u")
                {
                    let back = at
                    at += 2
                    let low = try hex4()
                    if low >= 0xDC00, low < 0xE000 {
                        code = 0x10000 + ((code - 0xD800) << 10) + (low - 0xDC00)
                    } else {
                        at = back
                    }
                }
                // A lone surrogate is no character.
                guard let scalar = Unicode.Scalar(code) else { throw JSONError.invalid }
                out.append(contentsOf: Array(String(Character(scalar)).utf8))
            default: throw JSONError.invalid
            }
        }
        // Decoding repairs invalid bytes, so a repaired text is refused.
        let text = String(decoding: out, as: UTF8.self)
        guard text.utf8.elementsEqual(out) else { throw JSONError.invalid }
        return text
    }
}
