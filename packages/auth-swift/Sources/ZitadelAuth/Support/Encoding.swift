import Crypto
import Foundation

enum Base64URL {
    static func encode(_ data: some DataProtocol) -> String {
        Data(data).base64EncodedString()
            .replacingOccurrences(of: "+", with: "-")
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "=", with: "")
    }

    static func encode(_ text: String) -> String { encode(Data(text.utf8)) }

    /// Only the canonical form without padding is read.
    static func decode(_ text: String) -> Data? {
        guard text.utf8.allSatisfy({ isAlphabet($0) }), text.utf8.count % 4 != 1 else { return nil }
        var value = text.replacingOccurrences(of: "-", with: "+").replacingOccurrences(of: "_", with: "/")
        while value.utf8.count % 4 != 0 { value += "=" }
        guard let data = Data(base64Encoded: value), encode(data) == text else { return nil }
        return data
    }

    static func isAlphabet(_ c: UInt8) -> Bool {
        (c >= 48 && c <= 57) || (c >= 65 && c <= 90) || (c >= 97 && c <= 122) || c == 45 || c == 95
    }
}

func sha256(_ data: some DataProtocol) -> Data { Data(SHA256.hash(data: data)) }
func sha256URL(_ text: String) -> String { Base64URL.encode(sha256(Data(text.utf8))) }

/// Compares in a time that does not depend on where the values differ.
func constantTimeEqual(_ a: some DataProtocol, _ b: some DataProtocol) -> Bool {
    let left = Array(a)
    let right = Array(b)
    var difference = left.count ^ right.count
    for i in 0..<min(left.count, right.count) { difference |= Int(left[i] ^ right[i]) }
    return difference == 0
}

/// Compares code units. `==` of `String` also equates texts that are only canonically equivalent.
func sameText(_ a: String?, _ b: String?) -> Bool {
    guard let a, let b else { return a == nil && b == nil }
    return a.utf8.elementsEqual(b.utf8)
}

func constantTimeEqual(_ a: String, _ b: String) -> Bool { constantTimeEqual(Array(a.utf8), Array(b.utf8)) }

/// Form encoding as of the URL standard (application/x-www-form-urlencoded).
public enum ZitadelForm {
    public static func encodeComponent(_ value: String) -> String {
        var out = ""
        for byte in value.utf8 {
            switch byte {
            case 48...57, 65...90, 97...122, UInt8(ascii: "*"), UInt8(ascii: "-"), UInt8(ascii: "."), UInt8(ascii: "_"):
                out.unicodeScalars.append(Unicode.Scalar(byte))
            case 32: out += "+"
            default: out += percent(byte)
            }
        }
        return out
    }

    static func percent(_ byte: UInt8) -> String {
        let hex = String(byte, radix: 16, uppercase: true)
        return "%" + (hex.count == 1 ? "0" : "") + hex
    }

    public static func decodeComponent(_ value: String, plusIsSpace: Bool = true) -> String {
        var out: [UInt8] = []
        let bytes = Array(value.utf8)
        var i = 0
        while i < bytes.count {
            if bytes[i] == UInt8(ascii: "%"), i + 2 < bytes.count,
                let a = hexDigit(bytes[i + 1]), let b = hexDigit(bytes[i + 2])
            {
                out.append(a << 4 | b)
                i += 3
                continue
            }
            out.append(plusIsSpace && bytes[i] == UInt8(ascii: "+") ? 32 : bytes[i])
            i += 1
        }
        return String(decoding: out, as: UTF8.self)
    }

    private static func hexDigit(_ c: UInt8) -> UInt8? {
        switch c {
        case 48...57: c - 48
        case 65...70: c - 55
        case 97...102: c - 87
        default: nil
        }
    }

    public static func encode(_ pairs: [(String, String)]) -> String {
        pairs.map { "\(encodeComponent($0.0))=\(encodeComponent($0.1))" }.joined(separator: "&")
    }

    public static func decode(_ text: String) -> [(String, String)] {
        text.split(separator: "&", omittingEmptySubsequences: true).map { part in
            let pieces = part.split(separator: "=", maxSplits: 1, omittingEmptySubsequences: false)
            return (
                decodeComponent(String(pieces[0])),
                pieces.count > 1 ? decodeComponent(String(pieces[1])) : ""
            )
        }
    }
}
