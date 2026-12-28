// A to-do list as an MCP server. The login server says who calls, and the endpoint of the
// library asks OpenFGA through AuthZEN what the caller may do.
import Foundation
import HTTPTypes
import Hummingbird
import MCP
import NIOCore
import ZitadelAuth
import ZitadelAuthMCP

// The address is the same for the demo server of every language.
private let resource = "http://localhost:3002/mcp"

// The client sees this as the answer of the tool, not as a protocol error.
private struct ToolFailure: Error, CustomStringConvertible { let description: String }

// The to-dos live as long as the process, not as long as one MCP server.
private actor Todos {
    private var lists = [
        "groceries": [(id: "g1", title: "Buy milk")], "work": [(id: "w1", title: "Write the report")],
    ]
    private var added = 0

    func all() -> String {
        lists.sorted { $0.key < $1.key }
            .flatMap { name, todos in todos.map { "\(name) \($0.id) \($0.title)" } }.joined(separator: "\n")
    }

    func add(_ list: String, _ title: String) throws -> String {
        guard lists[list] != nil else { throw ToolFailure(description: "there is no list \(list)") }
        added += 1
        lists[list]?.append((id: "todo-\(added)", title: title))
        return "added todo-\(added) to \(list)"
    }

    // The endpoint only checked the list, so a to-do of another list must not be found.
    func delete(_ list: String, _ todo: String) throws -> String {
        guard let at = lists[list]?.firstIndex(where: { $0.id == todo }) else {
            throw ToolFailure(description: "to-do \(todo) is not in list \(list)")
        }
        lists[list]?.remove(at: at)
        return "deleted \(todo) from \(list)"
    }
}

private let todos = Todos()

// Asks whether the caller has the permission on the list of the call.
private func onList(_ action: String) throws -> Metadata {
    try zitadelMetadata(ZitadelPolicyMeta.coaz(action, "list", ZitadelPolicyMeta.arg("listId")))
}

private func schema(_ fields: [String: String]) -> Value {
    .object([
        "type": "object",
        "properties": .object(fields.mapValues { ["type": "string", "description": .string($0)] }),
        "required": .array(fields.keys.sorted().map { .string($0) }),
    ])
}

private func makeServer(_ authInfo: ZitadelMcpAuthInfo?) async throws -> Server {
    let server = Server(name: "todo-demo", version: "1", capabilities: .init(tools: .init()))
    let listId = "the ID of the list"
    let tools = [
        Tool(name: "whoami", description: "Says who you are.", inputSchema: schema([:])),
        Tool(
            name: "list_todos", description: "Lists the to-dos of all lists.", inputSchema: schema([:]),
            meta: try zitadelMetadata(ZitadelPolicyMeta.create(ZitadelPolicy(scopes: ["todos:read"])))),
        Tool(
            name: "add_todo", description: "Adds a to-do. Editors of the list can do this.",
            inputSchema: schema(["listId": listId, "title": "what there is to do"]), meta: try onList("can_add_todo")),
        Tool(
            name: "delete_todo", description: "Deletes a to-do. Owners of the list can do this.",
            inputSchema: schema(["listId": listId, "todoId": "the ID of the to-do in that list"]),
            meta: try onList("can_delete_todo")),
    ]
    await server.setHandler(for: ListTools.self) { _, _ in .init(tools: tools) }
    await server.setHandler(for: CallTool.self) { call, _ in
        let argument = { (name: String) in call.arguments?[name]?.stringValue ?? "" }
        do {
            let text: String
            switch call.name {
            case "whoami": text = authInfo?.principal.id.value ?? ""
            case "list_todos": text = await todos.all()
            case "add_todo": text = try await todos.add(argument("listId"), argument("title"))
            case "delete_todo": text = try await todos.delete(argument("listId"), argument("todoId"))
            default: throw MCPError.invalidParams("there is no tool \(call.name)")
            }
            return .init(content: [.text(text, annotations: nil, meta: nil)])
        } catch let failure as ToolFailure {
            return .init(content: [.text(failure.description, annotations: nil, meta: nil)], isError: true)
        }
    }
    return server
}

private func endpoint() throws -> ZitadelMcpEndpoint {
    guard let authzen = ProcessInfo.processInfo.environment["AUTHZEN_ENDPOINT"], !authzen.isEmpty else {
        throw ZitadelAuthError.config("AUTHZEN_ENDPOINT")
    }
    let auth = try ZitadelAuth(ZitadelAuthConfig.fromEnv())
    // A direct call to OpenFGA needs encoded IDs.
    let decider = try ZitadelAuthZenDecider(
        auth, ZitadelAuthZenConfig(endpoint: authzen, idEncoding: .openfga, timeout: 3))
    return try ZitadelMcpEndpoint(
        auth, ZitadelMcpSDKHandler(makeServer),
        // A client sees the tools before the login. Each call is still checked.
        ZitadelMcpEndpointOptions(
            resourceURL: try ZitadelResourceUrl(resource), visibleToEveryone: true, decider: decider))
}

private struct Responder: HTTPResponder {
    let mcp: ZitadelMcpEndpoint

    func respond(to request: Request, context: BasicRequestContext) async throws -> Response {
        let path = request.uri.path
        guard path == "/mcp" || path.hasPrefix("/.well-known/") else { return Response(status: .notFound) }
        var headers = ZitadelHeaders()
        for field in request.headers { headers.add(field.name.rawName, field.value) }
        // The endpoint checks the address that the caller asked for.
        headers.set("host", request.head.authority ?? "")
        var copy = request
        let body = try await copy.collectBody(upTo: 1024 * 1024)
        let answer = await mcp.fetch(
            ZitadelHttpRequest(
                method: request.method.rawValue, url: "http://localhost:3002\(request.head.path ?? "/")",
                headers: headers, body: Data(body.readableBytesView)))
        var fields = HTTPFields()
        for (name, value) in answer.headers {
            if let field = HTTPField.Name(name) { fields.append(HTTPField(name: field, value: value)) }
        }
        return Response(
            status: .init(code: answer.status), headers: fields,
            body: .init(byteBuffer: ByteBuffer(bytes: answer.body)))
    }
}

@main
enum TodoServer {
    static func main() async throws {
        let app = Application(
            responder: Responder(mcp: try endpoint()),
            configuration: .init(address: .hostname("localhost", port: 3002)))
        print("listening on \(resource)")
        try await app.runService()
    }
}
