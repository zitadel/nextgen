import Foundation

#if canImport(Darwin)
    import Darwin
#elseif canImport(Glibc)
    import Glibc
#elseif canImport(Musl)
    import Musl
#endif

private func ipv4(_ text: String) -> UInt32? {
    let parts = text.split(separator: ".", omittingEmptySubsequences: false)
    guard parts.count == 4 else { return nil }
    var out: UInt32 = 0
    for part in parts {
        guard !part.isEmpty, part.count <= 3, part.count == 1 || part.first != "0",
            part.utf8.allSatisfy({ $0 >= 48 && $0 <= 57 }), let byte = UInt8(part)
        else { return nil }
        out = out << 8 | UInt32(byte)
    }
    return out
}

private let special: [(String, Int)] = [
    ("0.0.0.0", 8), ("10.0.0.0", 8), ("100.64.0.0", 10), ("127.0.0.0", 8), ("169.254.0.0", 16),
    ("172.16.0.0", 12), ("192.0.0.0", 24), ("192.0.2.0", 24), ("192.88.99.0", 24), ("192.168.0.0", 16),
    ("198.18.0.0", 15), ("198.51.100.0", 24), ("203.0.113.0", 24), ("224.0.0.0", 3),
]

// The first two groups of an IPv6 address.
private func ipv6Start(_ text: String) -> (UInt16, UInt16)? {
    var address = in6_addr()
    guard text.allSatisfy({ $0.isHexDigit || $0 == ":" || $0 == "." }), inet_pton(AF_INET6, text, &address) == 1
    else { return nil }
    let bytes = withUnsafeBytes(of: &address) { Array($0) }
    return (UInt16(bytes[0]) << 8 | UInt16(bytes[1]), UInt16(bytes[2]) << 8 | UInt16(bytes[3]))
}

/// Whether an address is not one of the public internet. Another text counts as private.
public func isPrivateAddress(_ address: String) -> Bool {
    if let four = ipv4(address) {
        return special.contains { start, length in
            let shift = 32 - length
            return four >> shift == ipv4(start)! >> shift
        }
    }
    guard let (first, second) = ipv6Start(address) else { return true }
    return first < 0x2000 || first > 0x3fff || (first == 0x2001 && (second < 0x200 || second == 0xdb8))
        || first == 0x2002 || (first == 0x3fff && second < 0x1000)
}

/// All addresses of a host name.
public func resolveHost(_ host: String) throws -> [String] {
    var hints = addrinfo()
    hints.ai_family = AF_UNSPEC
    var list: UnsafeMutablePointer<addrinfo>?
    guard getaddrinfo(host, nil, &hints, &list) == 0 else { throw ZitadelAuthError(.serverRefused) }
    defer { freeaddrinfo(list) }
    var out: [String] = []
    var next = list
    while let info = next {
        var buffer = [CChar](repeating: 0, count: 1025)
        if getnameinfo(info.pointee.ai_addr, info.pointee.ai_addrlen, &buffer, 1025, nil, 0, NI_NUMERICHOST) == 0 {
            let text = String(decoding: buffer.prefix { $0 != 0 }.map(UInt8.init(bitPattern:)), as: UTF8.self)
            if !out.contains(text) { out.append(text) }
        }
        next = info.pointee.ai_next
    }
    return out
}
