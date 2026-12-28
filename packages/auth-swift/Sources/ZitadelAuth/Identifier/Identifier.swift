import Foundation

/// A text that names one kind of thing, so that two kinds cannot be mixed up.
public protocol ZitadelIdentifier: Sendable, Hashable, CustomStringConvertible, Codable {
    var value: String { get }
    init(_ value: String) throws
}

extension ZitadelIdentifier {
    public static func from(_ value: String) throws -> Self { try Self(value) }
    public var description: String { value }

    public init(from decoder: any Decoder) throws {
        try self.init(try decoder.singleValueContainer().decode(String.self))
    }

    public func encode(to encoder: any Encoder) throws {
        var container = encoder.singleValueContainer()
        try container.encode(value)
    }
}

func nonEmpty(_ value: String, _ field: String) throws -> String {
    guard !value.isEmpty else { throw ZitadelAuthError.config(field) }
    return value
}

func secureAddress(_ value: String, _ field: String) throws -> ZitadelURL {
    guard let url = ZitadelURL(value), url.isSecure, url.userInfo == nil,
        !value.contains("#"), !value.contains("?")
    else {
        throw ZitadelAuthError.config(field)
    }
    return url
}

/// Removes `:443` from an https address and `:80` from an http address.
func withoutDefaultPort(_ address: String) -> String {
    for (prefix, suffix) in [("https://", ":443"), ("http://", ":80")] {
        guard address.lowercased().hasPrefix(prefix) else { continue }
        let start = address.index(address.startIndex, offsetBy: prefix.count)
        let end = address[start...].firstIndex(where: { "/?#".contains($0) }) ?? address.endIndex
        if address[start..<end].hasSuffix(suffix) {
            return String(address[..<address.index(end, offsetBy: -suffix.count)]) + String(address[end...])
        }
    }
    return address
}

/// The audience of a token.
public struct ZitadelAudience: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws { self.value = try nonEmpty(value, "audience") }
}

/// The client ID of an application.
public struct ZitadelClientId: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws { self.value = try nonEmpty(value, "clientId") }
}

/// The ID of an identity provider.
public struct ZitadelIdpId: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws { self.value = try nonEmpty(value, "idpId") }
}

/// The ID of a signing key.
public struct ZitadelKeyId: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws { self.value = try nonEmpty(value, "keyId") }
}

/// The ID of a project.
public struct ZitadelProjectId: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws { self.value = try nonEmpty(value, "projectId") }
}

/// A role of a user.
public struct ZitadelRole: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws { self.value = try nonEmpty(value, "role") }
}

/// The session ID that the server gave.
public struct ZitadelServerSessionId: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws { self.value = try nonEmpty(value, "serverSessionId") }
}

/// The ID of a session of the application.
public struct ZitadelSessionId: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws { self.value = try nonEmpty(value, "sessionId") }
}

/// The ID of a team.
public struct ZitadelTeamId: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws { self.value = try nonEmpty(value, "teamId") }
}

/// The ID of a user.
public struct ZitadelUserId: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws { self.value = try nonEmpty(value, "userId") }
}

/// The issuer of ZITADEL: https, or http on a loopback address.
public struct ZitadelIssuer: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws {
        _ = try secureAddress(value, "issuer")
        self.value = value
    }
}

/// The public address of an API or an MCP server.
public struct ZitadelResourceUrl: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws {
        _ = try secureAddress(value, "resourceUrl")
        self.value = withoutDefaultPort(value)
    }
}

/// A scope. It holds no white space.
public struct ZitadelScope: ZitadelIdentifier {
    public let value: String
    public init(_ value: String) throws {
        guard !value.isEmpty, !value.unicodeScalars.contains(where: { $0.properties.isWhitespace }) else {
            throw ZitadelAuthError.config("scope")
        }
        self.value = value
    }
}
