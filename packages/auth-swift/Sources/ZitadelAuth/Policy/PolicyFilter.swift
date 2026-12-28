import Foundation

// The most pages of one list that the endpoint reads.
let maxPages = 100

struct McpEntry: Sendable {
    var match: @Sendable (String) -> Bool
    var meta: ZitadelJSON
    // The address of a single resource.
    var address: String?
    // The arguments that a tool or a prompt declares.
    var names: [String]
}

struct McpRules: Sendable {
    var tools: [McpEntry]
    var prompts: [McpEntry]
    var resources: [McpEntry]

    subscript(_ kind: ZitadelListKind) -> [McpEntry] {
        switch kind {
        case .tools: tools
        case .prompts: prompts
        case .resources: resources
        }
    }
}

// The session of a request whose caller owns it.
struct McpContext: Sendable {
    var session: String
    var version: String?
}

// What an answer is read for.
struct Asked: Sendable {
    var listing: Listing?
    var principal: ZitadelPrincipal?
    var listAs: ZitadelMcpAuthInfo?
    var context: McpContext?
    var id: ZitadelJSON?
}

protocol ListSource: Sendable {
    func warn(_ error: any Error)
    var evaluator: (any ZitadelCoazEvaluator)? { get }
    var visibleToEveryone: Bool { get }
    func changed() async
    func load(_ listAs: ZitadelMcpAuthInfo?, _ context: McpContext?) async throws -> McpRules
    func call(_ method: String, _ params: ZitadelJSONObject, _ listAs: ZitadelMcpAuthInfo?, _ context: McpContext?)
        async throws -> ZitadelJSONObject
    func mayCall(_ meta: ZitadelJSON, _ principal: ZitadelPrincipal?, _ list: ZitadelListKind) -> Bool
    func questions(_ principal: ZitadelPrincipal, _ message: ZitadelJSON, _ mappings: [ZitadelJSON]) throws
        -> [ZitadelEvaluation]?
}

struct ListFilter {
    let endpoint: any ListSource

    func filtered(_ response: ZitadelHttpResponse, _ asked: Asked) async -> ZitadelHttpResponse {
        guard response.ok, !response.body.isEmpty else { return response }
        let type = response.headers["content-type"]?.split(separator: ";").first?
            .trimmingCharacters(in: .whitespaces).lowercased()
        var out = response
        out.headers.remove("content-length")
        if type == "text/event-stream" {
            out.body = Data(await events(response.text, asked).utf8)
            return out
        }
        if type != "application/json" {
            return asked.listing == nil ? response : coazError(asked.id, -32603)
        }
        let text = response.text
        out.body = Data((await message(text, asked, unreadable: text) ?? text).utf8)
        return out
    }

    private func events(_ stream: String, _ asked: Asked) async -> String {
        // A line end is one or two characters.
        let text = stream.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n")
        var parts = text.components(separatedBy: "\n\n")
        let rest = parts.removeLast()
        var out = ""
        for part in parts { out += await event(part, asked) + "\n\n" }
        if !rest.isEmpty { out += await event(rest, asked) }
        return out
    }

    private func event(_ text: String, _ asked: Asked) async -> String {
        let lines = text.components(separatedBy: "\n")
        func isData(_ line: String) -> Bool { line == "data" || line.hasPrefix("data:") }
        let data = lines.filter(isData).map { line in
            var value = line.dropFirst(5)
            if value.first == " " { value = value.dropFirst() }
            return String(value)
        }.joined(separator: "\n")
        if data.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty { return text }
        let found = await message(data, asked, unreadable: nil)
        if found == data { return text }
        let kept = lines.filter { !isData($0) }
        return (kept + (found.map { ["data: \($0)"] } ?? [])).joined(separator: "\n")
    }

    private func message(_ json: String, _ asked: Asked, unreadable: String?) async -> String? {
        var id = asked.id
        do {
            let parsed: ZitadelJSON
            do {
                parsed = try ZitadelJSON.parse(json)
            } catch {
                if asked.listing == nil { return unreadable }
                throw error
            }
            guard parsed.array == nil else { throw ZitadelAuthError(.serverUnavailable) }
            var message = parsed.object ?? ZitadelJSONObject()
            let method = message["method"]?.string
            if let method, method.wholeMatch(of: /notifications\/(tools|prompts|resources)\/list_changed/) != nil {
                await endpoint.changed()
            }
            if message["result"] == nil, method != nil || message["error"] != nil { return json }
            id = message["id"] ?? id
            let result = message["result"]?.object ?? ZitadelJSONObject()
            if let listing = asked.listing, result[listing.field]?.array == nil {
                throw ZitadelAuthError(.serverUnavailable)
            }
            let found = listings.sorted { $0.key < $1.key }.filter { result[$0.value.field]?.array != nil }
            if found.isEmpty { return json }
            var out = result
            // A cursor can name an entry that the caller must not learn of.
            out["nextCursor"] = nil
            // The list differs per caller, so a shared cache must not keep it.
            if result["cacheScope"] != nil { out["cacheScope"] = "private" }
            for (listMethod, listing) in found {
                // A resource is also under the rules of the templates that match it.
                let rules =
                    listing.field == "resources" ? try await endpoint.load(asked.listAs, asked.context) : nil
                var items = result[listing.field]?.array ?? []
                // One cursor cannot belong to two lists.
                if found.count == 1 {
                    items += try await rest(listMethod, asked, listing.field, result["nextCursor"])
                }
                var kept: [ZitadelJSON] = []
                for item in items {
                    let name = item[listing.key]?.string ?? ""
                    let metas =
                        rules.map { $0[listing.list].filter { $0.match(name) }.map(\.meta) }
                        ?? [item["_meta"] ?? .null]
                    if try await shows(metas, name, listing, asked) { kept.append(item) }
                }
                out[listing.field] = .array(kept)
            }
            message["result"] = .object(out)
            return ZitadelJSON.object(message).text()
        } catch {
            endpoint.warn(error)
            return coazError(id, -32603).text
        }
    }

    private func shows(_ metas: [ZitadelJSON], _ name: String, _ listing: Listing, _ asked: Asked) async throws -> Bool
    {
        if isForEveryone(metas) { return true }
        let principal = asked.principal
        guard !metas.isEmpty,
            metas.allSatisfy({
                endpoint.mayCall($0, principal, listing.list) || isUnguarded($0, principal)
            })
        else { return false }
        guard let principal, let method = listing.call else { return true }
        return try await allows(principal, method, name, metas)
    }

    private func rest(_ method: String, _ asked: Asked, _ field: String, _ first: ZitadelJSON?) async throws
        -> [ZitadelJSON]
    {
        var items: [ZitadelJSON] = []
        var cursor = first
        var page = 0
        while let next = cursor, next != .null {
            if page == maxPages { throw ZitadelAuthError(.serverUnavailable) }
            let result = try await endpoint.call(
                method, ZitadelJSONObject([("cursor", next)]), asked.listAs, asked.context)
            guard let list = result[field]?.array else { throw ZitadelAuthError(.serverUnavailable) }
            items += list
            cursor = result["nextCursor"]
            page += 1
        }
        return items
    }

    private func allows(_ principal: ZitadelPrincipal, _ method: String, _ name: String, _ metas: [ZitadelJSON])
        async throws -> Bool
    {
        let mappings = metas.compactMap { $0[zitadelCoazKey] }
        guard let evaluator = endpoint.evaluator,
            !ZitadelJSON.array(mappings).text().contains("params.arguments")
        else { return true }
        let questions: [ZitadelEvaluation]?
        do {
            let key = method == "resources/read" ? "uri" : "name"
            let message: ZitadelJSON = ["method": .string(method), "params": .object(.init([(key, .string(name))]))]
            questions = try endpoint.questions(principal, message, mappings)
        } catch let error as ZitadelAuthError where error.code == .configInvalid {
            return false
        }
        guard let questions else { return false }
        let answers = try await evaluator.evaluate(questions)
        return answers.count == questions.count && answers.allSatisfy(\.allowed)
    }

    private func isForEveryone(_ metas: [ZitadelJSON]) -> Bool {
        let everyone = endpoint.visibleToEveryone
        if endpoint.evaluator == nil, metas.contains(where: { $0[zitadelCoazKey] != nil }) { return false }
        do {
            let rules = try metas.compactMap { $0[zitadelAccessKey] }.map(parseZitadelPolicy)
            return rules.isEmpty ? everyone : rules.allSatisfy { $0.visibleToEveryone ?? everyone }
        } catch {
            return false
        }
    }

    private func isUnguarded(_ meta: ZitadelJSON, _ principal: ZitadelPrincipal?) -> Bool {
        principal == nil && meta[zitadelCoazKey] == nil && meta[zitadelAccessKey] == nil
    }
}
