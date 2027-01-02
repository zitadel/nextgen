import Foundation

public struct ZitadelServerCard: Sendable {
    public var name: String
    public var version: String
    public var description: String
    public var title: String?
    public var websiteURL: String?
    public var repository: [String: String]?
    public var icons: [[String: String]]?

    public init(
        name: String, version: String, description: String, title: String? = nil, websiteURL: String? = nil,
        repository: [String: String]? = nil, icons: [[String: String]]? = nil
    ) {
        self.name = name
        self.version = version
        self.description = description
        self.title = title
        self.websiteURL = websiteURL
        self.repository = repository
        self.icons = icons
    }
}

public let zitadelProtocolVersions = ["2026-07-28", "2025-11-25", "2025-06-18"]

public typealias ZitadelHandler = @Sendable (ZitadelHttpRequest) async -> ZitadelHttpResponse

private func document(_ value: ZitadelJSON, _ type: String) -> ZitadelHandler {
    let body = Data(value.text().utf8)
    return { request in
        var headers = ZitadelHeaders()
        guard request.method == "GET" || request.method == "HEAD" else {
            headers.set("allow", "GET, HEAD")
            return ZitadelHttpResponse(status: 405, headers: headers)
        }
        headers.set("content-type", type)
        headers.set("access-control-allow-origin", "*")
        headers.set("cache-control", "public, max-age=3600")
        return ZitadelHttpResponse(status: 200, headers: headers, body: request.method == "HEAD" ? Data() : body)
    }
}

private func strings(_ map: [String: String]) -> ZitadelJSON {
    .object(ZitadelJSONObject(map.sorted { $0.key < $1.key }.map { ($0.key, .string($0.value)) }))
}

/// Serves the server card of an MCP server.
public func zitadelServerCard(_ url: String, _ card: ZitadelServerCard) throws -> ZitadelHandler {
    guard !card.name.isEmpty, !card.version.isEmpty, !card.description.isEmpty else {
        throw ZitadelAuthError.config("serverCard")
    }
    var out = ZitadelJSONObject([
        ("name", .string(card.name)), ("version", .string(card.version)),
        ("description", .string(card.description)),
    ])
    if let title = card.title { out["title"] = .string(title) }
    if let website = card.websiteURL { out["websiteUrl"] = .string(website) }
    if let repository = card.repository { out["repository"] = strings(repository) }
    if let icons = card.icons { out["icons"] = .array(icons.map(strings)) }
    out["remotes"] = [
        [
            "type": "streamable-http", "url": .string(url),
            "supportedProtocolVersions": ZitadelJSON(zitadelProtocolVersions),
        ]
    ]
    return document(.object(out), "application/json")
}

public func zitadelAiCatalog(_ cards: [String]) -> ZitadelHandler {
    let entries: [ZitadelJSON] = cards.map {
        ["identifier": .string($0), "mediaType": "application/mcp-server-card+json", "url": .string($0)]
    }
    return document(["specVersion": "1.0", "entries": .array(entries)], "application/ai-catalog+json")
}
