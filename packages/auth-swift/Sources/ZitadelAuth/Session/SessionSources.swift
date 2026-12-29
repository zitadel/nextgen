import Foundation

private let sessionName = "zitadel-session"
private let chunkSize = 4000
private let maxChunks = 9

func readCookies(_ request: ZitadelHttpRequest) -> [String: String] {
    var found: [String: String] = [:]
    for header in request.headers.values("cookie") {
        for part in header.split(separator: ";") {
            guard let at = part.firstIndex(of: "="), at != part.startIndex else { continue }
            let name = part[..<at].trimmingCharacters(in: .whitespaces)
            if found[name] == nil {
                found[name] = part[part.index(after: at)...].trimmingCharacters(in: .whitespaces)
            }
        }
    }
    return found
}

func cookieName(_ name: String, secure: Bool) -> String { secure ? "__Host-\(name)" : name }

func setCookie(_ name: String, _ value: String, maxAge: Int?, secure: Bool) -> String {
    let age = maxAge.map { "; Max-Age=\($0)" } ?? ""
    return "\(name)=\(value); Path=/\(age); HttpOnly; SameSite=Lax\(secure ? "; Secure" : "")"
}

extension ZitadelHttpResponse {
    /// The response with more `Set-Cookie` fields.
    public func adding(cookies: [String]) -> ZitadelHttpResponse {
        var out = self
        for cookie in cookies { out.headers.add("set-cookie", cookie) }
        return out
    }
}

private func ended(_ session: ZitadelUserSession, _ lifetime: ZitadelLifetime, _ now: Date) -> Bool {
    now >= session.createdAt.addingTimeInterval(Double(lifetime.maxSeconds))
        || now >= session.lastUsed.addingTimeInterval(Double(lifetime.idleSeconds))
}

private func remaining(_ session: ZitadelUserSession, _ lifetime: ZitadelLifetime, _ now: Date) -> Int {
    max(1, Int(session.createdAt.timeIntervalSince(now).rounded(.down)) + lifetime.maxSeconds)
}

/// A source that can clear the cookies of a session its idle or maximum lifetime has ended.
protocol ZitadelEndedSessionSource: ZitadelUserSessionSource {
    func endedCookies(_ request: ZitadelHttpRequest) async throws -> [String]
}

/// Keeps the whole session, sealed, in the cookie of the browser.
public struct ZitadelCookieSession: ZitadelEndedSessionSource {
    private let sealer: ZitadelSealer
    private let lifetime: ZitadelLifetime
    private let clock: any ZitadelClock
    private let secure: Bool

    public init(
        sealer: ZitadelSealer, lifetime: ZitadelLifetime, clock: any ZitadelClock = ZitadelSystemClock(),
        secure: Bool = true
    ) {
        self.sealer = sealer
        self.lifetime = lifetime
        self.clock = clock
        self.secure = secure
    }

    public func load(_ request: ZitadelHttpRequest) async throws -> ZitadelUserSession? {
        try Task.checkCancellation()
        guard let session = read(request), !ended(session, lifetime, clock.now()) else { return nil }
        return session
    }

    /// The cookies that clear a session its lifetime has ended; none for any other request.
    func endedCookies(_ request: ZitadelHttpRequest) async throws -> [String] {
        try Task.checkCancellation()
        guard let session = read(request), ended(session, lifetime, clock.now()) else { return [] }
        return try await end(session)
    }

    private func read(_ request: ZitadelHttpRequest) -> ZitadelUserSession? {
        let cookies = readCookies(request)
        let name = cookieName(sessionName, secure: secure)
        var value = cookies[name] ?? ""
        var chunks = 0
        if value.isEmpty {
            for index in 1...maxChunks {
                guard let part = cookies["\(name).\(index)"] else { break }
                value += part
                chunks = index
            }
        }
        guard !value.isEmpty, let plain = sealer.open("session", value),
            let session = ZitadelUserSession.decode(plain, clock: clock)
        else { return nil }
        session.storage.chunks = chunks
        session.storage.stored = true
        return session
    }

    public func save(_ session: ZitadelUserSession) async throws -> [String] {
        try Task.checkCancellation()
        let value = try sealer.seal("session", session.encoded())
        guard value.utf8.count <= chunkSize * maxChunks else { throw ZitadelAuthError(.sessionTooLarge) }
        let name = cookieName(sessionName, secure: secure)
        let age = remaining(session, lifetime, clock.now())
        let old = session.storage.chunks
        var out: [String] = []
        var used = 0
        if value.utf8.count <= chunkSize {
            out.append(setCookie(name, value, maxAge: age, secure: secure))
        } else {
            var rest = Substring(value)
            while !rest.isEmpty {
                used += 1
                out.append(setCookie("\(name).\(used)", String(rest.prefix(chunkSize)), maxAge: age, secure: secure))
                rest = rest.dropFirst(chunkSize)
            }
            out.append(setCookie(name, "", maxAge: 0, secure: secure))
        }
        // A new login cannot know what an earlier one left in the browser, so it clears all.
        let last = session.storage.stored ? old : maxChunks
        if used < last {
            for index in (used + 1)...last {
                out.append(setCookie("\(name).\(index)", "", maxAge: 0, secure: secure))
            }
        }
        session.storage.chunks = used
        return out
    }

    public func end(_ session: ZitadelUserSession) async throws -> [String] {
        try Task.checkCancellation()
        let name = cookieName(sessionName, secure: secure)
        // Every part, so that a part of an earlier login cannot come back.
        return [setCookie(name, "", maxAge: 0, secure: secure)]
            + (1...maxChunks).map { setCookie("\(name).\($0)", "", maxAge: 0, secure: secure) }
    }
}

public struct ZitadelUserSessionRecord: Sendable {
    public var id: ZitadelSessionId
    public var userId: ZitadelUserId
    public var serverSessionId: ZitadelServerSessionId?
    /// The sealed session.
    public var data: String
    public var expiresAt: Date

    public init(
        id: ZitadelSessionId, userId: ZitadelUserId, serverSessionId: ZitadelServerSessionId? = nil, data: String,
        expiresAt: Date
    ) {
        self.id = id
        self.userId = userId
        self.serverSessionId = serverSessionId
        self.data = data
        self.expiresAt = expiresAt
    }
}

/// The database of the application, for sessions that the server keeps.
public protocol ZitadelUserSessionStore: Sendable {
    func create(_ record: ZitadelUserSessionRecord) async throws
    func read(_ id: ZitadelSessionId) async throws -> ZitadelUserSessionRecord?
    func updateIfPresent(_ record: ZitadelUserSessionRecord) async throws -> Bool
    func delete(_ id: ZitadelSessionId) async throws
}

/// Finds sessions for back-channel logout.
public protocol ZitadelSessionIndex: Sendable {
    func deleteByUser(_ id: ZitadelUserId) async throws
    func deleteByServerSession(_ id: ZitadelServerSessionId) async throws
}

/// Sessions in the memory of one process.
///
/// Sessions in the memory of one process.
///
/// It keeps at most 100 records per user and 100000 in total. A create that reaches a limit drops the oldest record.
public actor ZitadelMemoryStore: ZitadelUserSessionStore, ZitadelSessionIndex {
    private static let maxRecords = 100_000
    private static let maxRecordsPerUser = 100

    private struct Entry {
        let record: ZitadelUserSessionRecord
        let sequence: Int
    }

    private var records: [ZitadelSessionId: Entry] = [:]
    private var idsByUser: [ZitadelUserId: Set<ZitadelSessionId>] = [:]
    private var sequence = 0

    public init() {}

    public func create(_ record: ZitadelUserSessionRecord) throws {
        remove(record.id)
        let owned = idsByUser[record.userId, default: []]
        if owned.count >= Self.maxRecordsPerUser, let victim = oldestId(in: owned) { remove(victim) }
        if records.count >= Self.maxRecords, let victim = oldestId(in: records.keys) { remove(victim) }
        sequence += 1
        insert(record, sequence: sequence)
    }

    public func read(_ id: ZitadelSessionId) -> ZitadelUserSessionRecord? { records[id]?.record }

    public func updateIfPresent(_ record: ZitadelUserSessionRecord) -> Bool {
        guard let entry = records[record.id] else { return false }
        remove(record.id)
        insert(record, sequence: entry.sequence)
        return true
    }

    public func delete(_ id: ZitadelSessionId) { remove(id) }

    public func deleteByUser(_ id: ZitadelUserId) {
        for sessionId in idsByUser[id, default: []] { remove(sessionId) }
    }

    public func deleteByServerSession(_ id: ZitadelServerSessionId) {
        let matching = records.values.filter { $0.record.serverSessionId == id }.map { $0.record.id }
        for sessionId in matching { remove(sessionId) }
    }

    private func insert(_ record: ZitadelUserSessionRecord, sequence: Int) {
        records[record.id] = Entry(record: record, sequence: sequence)
        idsByUser[record.userId, default: []].insert(record.id)
    }

    private func remove(_ id: ZitadelSessionId) {
        guard let entry = records.removeValue(forKey: id) else { return }
        idsByUser[entry.record.userId]?.remove(id)
        if idsByUser[entry.record.userId]?.isEmpty == true { idsByUser[entry.record.userId] = nil }
    }

    private func oldestId<Ids: Sequence>(in ids: Ids) -> ZitadelSessionId? where Ids.Element == ZitadelSessionId {
        ids.min { (records[$0]?.sequence ?? 0) < (records[$1]?.sequence ?? 0) }
    }
}

private func stored<T: Sendable>(_ work: () async throws -> T) async throws -> T {
    do {
        return try await work()
    } catch let error as ZitadelAuthError {
        throw error
    } catch {
        throw ZitadelAuthError(.storeUnavailable, cause: error)
    }
}

/// Keeps the session in a store of the application. The cookie holds only the sealed ID.
public struct ZitadelStoredSession: ZitadelEndedSessionSource {
    private let store: any ZitadelUserSessionStore
    private let sealer: ZitadelSealer
    private let lifetime: ZitadelLifetime
    private let clock: any ZitadelClock
    private let secure: Bool

    public init(
        store: any ZitadelUserSessionStore, sealer: ZitadelSealer, lifetime: ZitadelLifetime,
        clock: any ZitadelClock = ZitadelSystemClock(), secure: Bool = true
    ) {
        self.store = store
        self.sealer = sealer
        self.lifetime = lifetime
        self.clock = clock
        self.secure = secure
    }

    public var index: (any ZitadelSessionIndex)? { store as? any ZitadelSessionIndex }

    public func load(_ request: ZitadelHttpRequest) async throws -> ZitadelUserSession? {
        guard let value = readCookies(request)[cookieName(sessionName, secure: secure)],
            let id = sealer.open("session-id", value), let sessionId = try? ZitadelSessionId(id)
        else { return nil }
        return try await read(sessionId)
    }

    public func read(_ id: ZitadelSessionId) async throws -> ZitadelUserSession? {
        guard let session = try await recorded(id), !ended(session, lifetime, clock.now()) else { return nil }
        session.storage.stored = true
        return session
    }

    /// The cookies that clear a session its lifetime has ended; none for any other request.
    func endedCookies(_ request: ZitadelHttpRequest) async throws -> [String] {
        guard let value = readCookies(request)[cookieName(sessionName, secure: secure)],
            let id = sealer.open("session-id", value), let sessionId = try? ZitadelSessionId(id),
            let session = try await recorded(sessionId), ended(session, lifetime, clock.now())
        else { return [] }
        return try await end(session)
    }

    private func recorded(_ id: ZitadelSessionId) async throws -> ZitadelUserSession? {
        let record = try await stored { try await store.read(id) }
        // The record must belong to the ID, so that a store mix-up ends the session.
        guard let record, let plain = sealer.open("session", record.data),
            let session = ZitadelUserSession.decode(plain, clock: clock), session.id == id
        else { return nil }
        return session
    }

    public func save(_ session: ZitadelUserSession) async throws -> [String] {
        let record = ZitadelUserSessionRecord(
            id: session.id, userId: session.userId, serverSessionId: session.serverSessionId,
            data: try sealer.seal("session", session.encoded()),
            expiresAt: session.createdAt.addingTimeInterval(Double(lifetime.maxSeconds)))
        if session.storage.stored {
            guard try await stored({ try await store.updateIfPresent(record) }) else {
                throw ZitadelAuthError(.loginRequired)
            }
        } else {
            try await stored { try await store.create(record) }
            session.storage.stored = true
        }
        let id = try sealer.seal("session-id", session.id.value)
        return [
            setCookie(
                cookieName(sessionName, secure: secure), id, maxAge: remaining(session, lifetime, clock.now()),
                secure: secure)
        ]
    }

    public func end(_ session: ZitadelUserSession) async throws -> [String] {
        try await stored { try await store.delete(session.id) }
        return [setCookie(cookieName(sessionName, secure: secure), "", maxAge: 0, secure: secure)]
    }
}

// MARK: - Hosted mode

private let serverCookie = "zitadel_session"

/// The answers of another project are remembered, so that the server is asked once for them.
private actor ForeignTokens {
    private var until: [String: Date] = [:]
    private var order: [String] = []

    func knows(_ token: String, _ now: Date) -> Bool { (until[sha256URL(token)]).map { now < $0 } ?? false }

    func remember(_ token: String, _ now: Date) {
        let key = sha256URL(token)
        while let first = order.first, order.count >= 1024 || until[first].map({ now >= $0 }) ?? true {
            order.removeFirst()
            until[first] = nil
        }
        if until[key] == nil { order.append(key) }
        until[key] = now.addingTimeInterval(300)
    }
}

// Any project ID gives a cookie name: every byte outside `A-Za-z0-9_-` is percent-encoded.
private func escapeName(_ value: String) -> String {
    value.utf8.map { Base64URL.isAlphabet($0) ? String(Unicode.Scalar($0)) : ZitadelForm.percent($0) }.joined()
}

private func isLoopbackHost(_ host: String) -> Bool {
    let name = ZitadelURL("http://\(host)")?.host ?? ""
    if name == "localhost" || name == "[::1]" { return true }
    let parts = name.split(separator: ".", omittingEmptySubsequences: false)
    return parts.count == 4 && parts[0] == "127" && parts.allSatisfy { UInt8($0) != nil }
}

private func firstValue(_ headers: ZitadelHeaders, _ name: String) -> String {
    (headers[name] ?? "").split(separator: ",", omittingEmptySubsequences: false).first.map {
        $0.trimmingCharacters(in: .whitespaces)
    } ?? ""
}

private struct Answer: Sendable {
    let status: Int
    let body: String
}

private func parsed(_ body: String) -> ZitadelJSONObject? { (try? ZitadelJSON.parse(body))?.object }

private func text(_ value: ZitadelJSON?) -> String? { value?.string.flatMap { $0.isEmpty ? nil : $0 } }

private func expiry(_ me: ZitadelJSONObject) -> Date? { me["expires_at"]?.string.flatMap(parseRFC3339) }

private enum Verdict {
    case live(ZitadelJSONObject)
    case anonymous, refused, undecided
}

private func isJwt(_ token: String) -> Bool {
    let parts = token.split(separator: ".", omittingEmptySubsequences: false)
    guard parts.count >= 3, let data = Base64URL.decode(String(parts[0])),
        let header = try? ZitadelJSON.parse(data)
    else { return false }
    return text(header["alg"]) != nil
}

private func json(_ answer: Answer) throws -> ZitadelJSON {
    guard (200...299).contains(answer.status) else {
        throw ZitadelAuthError(answer.status >= 500 || answer.status == 429 ? .serverUnavailable : .serverRefused)
    }
    guard let value = try? ZitadelJSON.parse(answer.body) else { throw ZitadelAuthError(.serverRefused) }
    return value
}

/// The session of the hosted mode: ZITADEL keeps it, and the application asks who it is.
public struct ZitadelHostedSession: ZitadelUserSessionSource {
    public let projectId: ZitadelProjectId
    public let projectSecret: ZitadelSecret
    public let http: any ZitadelHttpClient
    public let timeout: Double
    public let trustsForwardedHeaders: Bool
    private let clock: any ZitadelClock
    private let perRequestOrigin: Bool
    private var foreign = ForeignTokens()
    private var server: String?
    private var insecure = false

    public init(
        projectId: ZitadelProjectId, projectSecret: ZitadelSecret,
        http: any ZitadelHttpClient = ZitadelURLSessionClient(), clock: any ZitadelClock = ZitadelSystemClock(),
        perRequestOrigin: Bool = false, trustForwardedHeaders: Bool = false, timeout: Double = 5
    ) {
        self.projectId = projectId
        self.projectSecret = projectSecret
        self.http = http
        self.clock = clock
        self.perRequestOrigin = perRequestOrigin
        trustsForwardedHeaders = trustForwardedHeaders
        self.timeout = timeout
    }

    public func forServer(_ server: String, insecure: Bool) -> ZitadelHostedSession {
        var copy = self
        copy.server = server
        copy.insecure = insecure
        return copy
    }

    /// The address of the application as the browser sees it.
    public func origin(_ request: ZitadelHttpRequest) -> String {
        guard let url = request.address else { return "" }
        var scheme = url.scheme
        var host = url.hostWithPort
        if trustsForwardedHeaders {
            let proto = firstValue(request.headers, "x-forwarded-proto").lowercased()
            if !proto.isEmpty { scheme = proto }
            let forwarded = firstValue(request.headers, "x-forwarded-host")
            if !forwarded.isEmpty { host = forwarded }
        }
        return ZitadelURL("\(scheme == "http" ? "http" : "https")://\(host)")?.origin ?? url.origin
    }

    public func cookies(_ request: ZitadelHttpRequest? = nil) -> (own: String, shared: String) {
        let shared = cookieName(serverCookie, secure: isSecure(request))
        return ("\(shared)_\(escapeName(projectId.value))", shared)
    }

    func cookie(_ request: ZitadelHttpRequest?, _ name: String, _ value: String, maxAge: Int? = nil) -> String {
        setCookie(name, value, maxAge: maxAge, secure: isSecure(request))
    }

    // False only over plain http on a loopback address.
    private func isSecure(_ request: ZitadelHttpRequest?) -> Bool {
        guard perRequestOrigin, let request, let url = ZitadelURL(origin(request)) else { return !insecure }
        return url.scheme != "http" || !isLoopbackHost(url.hostWithPort)
    }

    public func probe(_ request: ZitadelHttpRequest) async throws -> ZitadelOpenedSession {
        let none = ZitadelOpenedSession(session: nil)
        let jar = readCookies(request)
        let (own, shared) = cookies(request)
        let name = (jar[own] ?? "").isEmpty ? shared : own
        guard let value = jar[name], !value.isEmpty else { return none }
        if await foreign.knows(value, clock.now()) { return none }
        let token = try ZitadelAccessToken(value)
        let answer = try await call("GET", "sessions/me", value)
        switch await judge(value, answer) {
        case .undecided: throw ZitadelAuthError(.serverUnavailable)
        case .refused: return ZitadelOpenedSession(session: nil, cookies: [cookie(request, name, "", maxAge: 0)])
        case .anonymous: return none
        case .live(let me):
            let now = clock.now()
            let id = me["session_id"]?.string ?? ""
            let session = ZitadelUserSession(
                id: try ZitadelSessionId(id), userId: try ZitadelUserId(me["user_id"]?.string ?? ""),
                serverSessionId: try ZitadelServerSessionId(id),
                identifier: text(me["user"]?["identifier"]),
                identifierProperty: text(me["user"]?["identifier_property"]), display: text(me["user"]?["display"]),
                tokens: ZitadelTokenSet(accessToken: token, expiresAt: expiry(me)), createdAt: now, lastUsed: now,
                clock: clock)
            session.storage.origin = origin(request)
            let copied = name == shared ? [cookie(request, own, value, maxAge: life(me))] : []
            return ZitadelOpenedSession(session: session, cookies: copied)
        }
    }

    public func load(_ request: ZitadelHttpRequest) async throws -> ZitadelUserSession? {
        try await probe(request).session
    }

    /// The cookie of the application for a token of the server, if it is a live session of this project.
    func copy(_ request: ZitadelHttpRequest, _ token: String, status: Int, body: String) async -> String? {
        guard case .live(let me) = await judge(token, Answer(status: status, body: body)) else { return nil }
        return cookie(request, cookies(request).own, token, maxAge: life(me))
    }

    /// Whether the shared cookie with this token must be cleared.
    func retire(_ token: String, signOut: Bool) async -> Bool {
        if isJwt(token) { return false }
        guard let answer = try? await call("GET", "sessions/me", token) else { return false }
        if answer.status == 401 { return true }
        if answer.status == 404 || answer.status == 403 {
            return parsed(answer.body)?["code"]?.string == "sess.not_found"
        }
        guard answer.status == 200, parsed(answer.body)?["project_id"]?.string == projectId.value else { return false }
        // The browser drops the cookie also when the server does not answer.
        if signOut { try? await revoke(token) }
        return true
    }

    /// Ends the session of the request and a shared one of the project.
    public func signOut(_ request: ZitadelHttpRequest) async throws -> [String] {
        try Task.checkCancellation()
        let jar = readCookies(request)
        let (own, shared) = cookies(request)
        var out: [String] = []
        if let mine = jar[own], !mine.isEmpty {
            try? await revoke(mine)
            out.append(cookie(request, own, "", maxAge: 0))
        }
        if let theirs = jar[shared], !theirs.isEmpty, await retire(theirs, signOut: true) {
            out.append(cookie(request, shared, "", maxAge: 0))
        }
        return out
    }

    public func save(_ session: ZitadelUserSession) async throws -> [String] { [] }

    public func end(_ session: ZitadelUserSession) async throws -> [String] {
        try await revoke(session.tokens.accessToken.reveal())
        return [cookie(nil, cookies().own, "", maxAge: 0)]
    }

    public func me(_ session: ZitadelUserSession?) -> ZitadelMe? {
        guard let token = session?.tokens.accessToken else { return nil }
        return ZitadelMe { path, inProject, query in
            var values = query
            var base = "api/v1/platform"
            if inProject {
                var project = values.first { $0.0 == "project_id" }?.1 ?? ""
                if project.isEmpty { project = projectId.value }
                values.removeAll { $0.0 == "project_id" }
                base = "api/v1/projects/\(escapeSegment(project))"
            }
            let search = values.isEmpty ? "" : "?\(ZitadelForm.encode(values))"
            return try json(try await send("GET", "\(base)/\(path)\(search)", token.reveal()))
        }
    }

    private func life(_ me: ZitadelJSONObject) -> Int? {
        expiry(me).map { max(1, Int($0.timeIntervalSince(clock.now()).rounded(.down))) }
    }

    private func judge(_ token: String, _ answer: Answer) async -> Verdict {
        let body = parsed(answer.body)
        if answer.status == 401 || (answer.status == 404 && body?["code"]?.string == "sess.not_found") {
            return .refused
        }
        let other = answer.status == 403 && body?["code"]?.string == "sess.project_mismatch"
        guard other || (answer.status == 200 && body != nil), let me = body else { return .undecided }
        if other || me["project_id"]?.string != projectId.value {
            await foreign.remember(token, clock.now())
            return .anonymous
        }
        if text(me["user_id"]) == nil || expiry(me).map({ !(clock.now() < $0) }) == true { return .anonymous }
        return .live(me)
    }

    // Ends a session at ZITADEL. A sign-out needs the CSRF token.
    private func revoke(_ token: String) async throws {
        let csrf = try await call("GET", "sessions/me/csrf", token)
        if csrf.status == 401 { return }
        guard let proof = try json(csrf)["csrf_token"]?.string else { throw ZitadelAuthError(.serverRefused) }
        let ended = try await call("DELETE", "sessions/me", token, ["x-zitadel-csrf": proof])
        if ended.status >= 300, ended.status != 401, ended.status != 404 { throw ZitadelAuthError(.serverRefused) }
    }

    private func call(_ method: String, _ path: String, _ token: String, _ headers: ZitadelHeaders = ZitadelHeaders())
        async throws -> Answer
    {
        try await send(method, "api/v1/projects/\(escapeSegment(projectId.value))/\(path)", token, headers)
    }

    private func send(
        _ method: String, _ path: String, _ token: String, _ headers: ZitadelHeaders = ZitadelHeaders()
    ) async throws -> Answer {
        guard let server else { throw ZitadelAuthError.config("server") }
        var headers = headers
        headers.set("cookie", "__Host-\(serverCookie)=\(token)")
        let base = server.hasSuffix("/") ? String(server.dropLast()) : server
        do {
            let response = try await http.send(
                ZitadelHttpRequest(method: method, url: "\(base)/\(path)", headers: headers, timeout: timeout))
            guard response.body.count <= 1_048_576 else { throw ZitadelReason("the answer is too large") }
            return Answer(status: response.status, body: response.text)
        } catch {
            throw ZitadelAuthError(.serverUnavailable, cause: error)
        }
    }
}

private func escapeSegment(_ value: String) -> String {
    value.utf8.map {
        Base64URL.isAlphabet($0) || "!*'().~".utf8.contains($0) ? String(Unicode.Scalar($0)) : ZitadelForm.percent($0)
    }.joined()
}
