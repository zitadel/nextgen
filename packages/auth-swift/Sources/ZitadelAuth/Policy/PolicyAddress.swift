import Foundation

private func schemeEnd(_ address: String) -> String.Index? {
    guard let colon = address.firstIndex(of: ":"), let first = address.first, first.isASCII, first.isLetter,
        address[..<colon].allSatisfy({ $0.isASCII && ($0.isLetter || $0.isNumber || "+.-".contains($0)) })
    else { return nil }
    return colon
}

private func withoutDots(_ path: Substring) -> String {
    guard path.hasPrefix("/") else { return String(path) }
    var out: [Substring] = []
    let segments = path.split(separator: "/", omittingEmptySubsequences: false).dropFirst()
    for (index, segment) in segments.enumerated() {
        let read = segment.lowercased().replacingOccurrences(of: "%2e", with: ".")
        if read == "." || read == ".." {
            if read == "..", !out.isEmpty { out.removeLast() }
            if index == segments.count - 1 { out.append("") }
        } else {
            out.append(segment)
        }
    }
    return "/" + out.joined(separator: "/")
}

/// The address as a URL parser writes it, which is how a server reads it. `nil` for a
/// text that is not an absolute URL.
func normalizedHref(_ address: String) -> String? {
    let text = address.trimmingCharacters(in: CharacterSet(charactersIn: "\u{0}"..."\u{20}"))
        .filter { $0 != "\t" && $0 != "\n" && $0 != "\r" }
    guard let colon = schemeEnd(text) else { return nil }
    let scheme = text[..<colon].lowercased()
    var rest = String(text[text.index(after: colon)...])
    let special = ["http", "https", "ws", "wss", "ftp", "file"].contains(scheme)
    let cut = rest.firstIndex { $0 == "?" || $0 == "#" } ?? rest.endIndex
    var tail = String(rest[cut...])
    rest = String(rest[..<cut])
    if special { rest = rest.replacingOccurrences(of: "\\", with: "/") }
    func encode(_ part: String) -> String {
        part.utf8.map {
            $0 <= 0x20 || $0 >= 0x7f || "\"<>`{}".utf8.contains($0)
                ? ZitadelForm.percent($0) : String(Unicode.Scalar($0))
        }.joined()
    }
    tail = encode(tail)
    var authority: String?
    if special {
        while rest.hasPrefix("/") { rest.removeFirst() }
        if scheme == "file" {
            let slashes = text[text.index(after: colon)...].prefix { $0 == "/" || $0 == "\\" }.count
            if slashes == 2 {
                authority = String(rest.prefix { $0 != "/" })
                rest = String(rest.dropFirst(authority!.count))
            } else {
                authority = ""
                rest = "/" + rest
            }
        } else {
            authority = String(rest.prefix { $0 != "/" })
            rest = String(rest.dropFirst(authority!.count))
            if authority!.isEmpty { return nil }
        }
    } else if rest.hasPrefix("//") {
        authority = String(rest.dropFirst(2).prefix { $0 != "/" })
        rest = String(rest.dropFirst(2 + authority!.count))
    }
    if var found = authority, special {
        var user = ""
        if let at = found.lastIndex(of: "@") {
            user = String(found[...at])
            found = String(found[found.index(after: at)...])
        }
        found = (found.removingPercentEncoding ?? found).lowercased()
        let standard = ["http": ":80", "https": ":443", "ws": ":80", "wss": ":443", "ftp": ":21"][scheme]
        // The port is a number, so leading zeros do not count.
        if let at = found.lastIndex(of: ":") {
            let digits = found[found.index(after: at)...]
            if digits.allSatisfy({ ("0"..."9").contains($0) }), let port = Int(digits) {
                found = "\(found[..<at]):\(port)"
            }
        }
        if let standard, found.hasSuffix(standard) { found.removeLast(standard.count) }
        if found.hasSuffix(":") { found.removeLast() }
        authority = user + found
        if rest.isEmpty { rest = "/" }
    }
    let path = withoutDots(rest[...])
    return "\(scheme):\(authority.map { "//\($0)" } ?? "")\(encode(path))\(tail)"
}

/// Whether a server reads the address as it is written.
func readAsWritten(_ address: String) -> Bool {
    if normalizedHref(address) == nil
        || address.unicodeScalars.contains(where: {
            $0.properties.generalCategory == .control || $0 == "\\" || $0 == "#"
        })
    {
        return false
    }
    guard let colon = schemeEnd(address) else { return false }
    let scheme = String(address[..<colon])
    guard scheme == scheme.lowercased() else { return false }
    var rest = String(address[address.index(after: colon)...])
    if rest.hasPrefix("//") {
        let host = String(rest.dropFirst(2).prefix { $0 != "/" && $0 != "?" })
        // In other schemes the host is an identifier, whose letter case counts.
        if ["http", "https", "ws", "wss", "file"].contains(scheme), host != host.lowercased() { return false }
        rest = String(rest.dropFirst(2 + host.count))
    }
    let bytes = Array(address.utf8)
    for at in bytes.indices where bytes[at] == UInt8(ascii: "%") {
        guard at + 2 < bytes.count,
            let code = UInt8(String(decoding: bytes[(at + 1)...(at + 2)], as: UTF8.self), radix: 16)
        else { return false }
        if code < 0x20 || code == 0x7f || "/\\%-._~".utf8.contains(code)
            || (code < 0x80 && Character(Unicode.Scalar(code)).isLetter || (48...57).contains(code))
        {
            return false
        }
    }
    let path = rest.split(separator: "?", omittingEmptySubsequences: false).first ?? ""
    let segments = path.split(separator: "/", omittingEmptySubsequences: false)
    return segments.enumerated().allSatisfy { index, segment in
        segment != "." && segment != ".." && (!segment.isEmpty || index == 0 || index == segments.count - 1)
    }
}

/// The address without what does not name another resource.
func bareAddress(_ address: String) -> String {
    var href = normalizedHref(address) ?? address
    // A user before the host names the same resource.
    if let found = href.firstMatch(of: /^([^:\/?#]+:\/\/)[^\/?#]*@/) {
        href = String(found.1) + href[found.range.upperBound...]
    }
    var path = String(href.split(separator: "?", omittingEmptySubsequences: false).first ?? "")
    path = path.removingPercentEncoding ?? path
    let colon = path.firstIndex(of: ":").map { path.index(after: $0) } ?? path.startIndex
    let after = path[colon...]
    var segments = after.split(separator: "/").map(String.init).filter { $0 != "." && $0 != ".." }
    // So does a host with a trailing dot.
    if after.hasPrefix("//"), !segments.isEmpty {
        var host = segments[0]
        var port = ""
        if let at = host.lastIndex(of: ":"), host[host.index(after: at)...].allSatisfy(\.isNumber) {
            port = String(host[at...])
            host = String(host[..<at])
        }
        while host.hasSuffix(".") { host.removeLast() }
        segments[0] = host + (port == ":" ? "" : port)
    }
    return String(path[..<colon]) + segments.joined(separator: "/")
}

/// Matches the names that a resource template of MCP gives (RFC 6570).
func uriTemplate(_ template: String) -> @Sendable (String) -> Bool {
    var pattern = ""
    var rest = template[...]
    while let open = rest.firstIndex(of: "{"), let close = rest[open...].firstIndex(of: "}") {
        pattern += NSRegularExpression.escapedPattern(for: String(rest[..<open]))
        var names = rest[rest.index(after: open)..<close]
        let op = names.first.flatMap { "+#./?&".contains($0) ? $0 : nil }
        if op != nil { names = names.dropFirst() }
        let list = names.split(separator: ",").map {
            (name: $0.replacingOccurrences(of: "*", with: ""), explode: $0.hasSuffix("*"))
        }
        let explode = list.contains { $0.explode }
        switch op {
        case "+", "#": pattern += "(.+)"
        case ".": pattern += "\\.([^/,]+?)"
        case "/": pattern += explode ? "/([^/]+(?:,[^/]+)*)" : "/([^/,]+?)"
        case "?", "&":
            for (index, one) in list.enumerated() {
                pattern += (index == 0 ? "\\\(op!)" : "&") + NSRegularExpression.escapedPattern(for: one.name)
                pattern += "=([^&]+)"
            }
        default: pattern += explode ? "([^/]+(?:,[^/]+)*)" : "([^/,]+?)"
        }
        rest = rest[rest.index(after: close)...]
    }
    pattern += NSRegularExpression.escapedPattern(for: String(rest))
    let compiled = "^\(pattern)$"
    return { name in
        if name == template { return true }
        guard name.utf8.count <= 100_000, let regex = try? NSRegularExpression(pattern: compiled) else { return false }
        return regex.firstMatch(in: name, range: NSRange(name.startIndex..., in: name)) != nil
    }
}
