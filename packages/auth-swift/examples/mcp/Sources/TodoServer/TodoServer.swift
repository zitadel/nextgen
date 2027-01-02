import Foundation
import HTTPTypes
import Hummingbird
import MCP
import NIOCore
import ZitadelAuth
import ZitadelAuthMCP

private let resource = "http://localhost:3002/mcp"

private struct ToolFailure: Error, CustomStringConvertible { let description: String }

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

    func delete(_ list: String, _ todo: String) throws -> String {
        guard let at = lists[list]?.firstIndex(where: { $0.id == todo }) else {
            throw ToolFailure(description: "to-do \(todo) is not in list \(list)")
        }
        lists[list]?.remove(at: at)
        return "deleted \(todo) from \(list)"
    }
}

private let todos = Todos()

private func schema(_ fields: [String: String]) -> Value {
    .object([
        "type": "object",
        "properties": .object(fields.mapValues { ["type": "string", "description": .string($0)] }),
        "required": .array(fields.keys.sorted().map { .string($0) }),
    ])
}

private func makeServer(_ authInfo: ZitadelMcpAuthInfo?) async throws -> Server {
    let server = Server(name: "todo-demo", version: "1", capabilities: .init(tools: .init()))
    let tools = [
        Tool(name: "whoami", description: "Says who you are.", inputSchema: schema([:])),
        Tool(
            name: "list_todos", description: "Lists the to-dos of all lists.", inputSchema: schema([:]),
            meta: try zitadelMetadata(ZitadelPolicyMeta.scopes("todos:read"))),
        Tool(
            name: "add_todo", description: "Adds a to-do.",
            inputSchema: schema(["listId": "the ID of the list", "title": "what there is to do"]),
            meta: try zitadelMetadata(ZitadelPolicyMeta.scopes("todos:write"))),
        Tool(
            name: "delete_todo", description: "Deletes a to-do.",
            inputSchema: schema(["listId": "the ID of the list", "todoId": "the ID of the to-do in that list"]),
            meta: try zitadelMetadata(ZitadelPolicyMeta.scopes("todos:delete"))),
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
    let auth = try ZitadelAuth(
        ZitadelAuthConfig.fromEnv(), options: ZitadelAuthOptions(dialect: ZitadelV4Dialect()))
    return try ZitadelMcpEndpoint(
        auth, ZitadelMcpSDKHandler(makeServer),
        ZitadelMcpEndpointOptions(
            resourceURL: try ZitadelResourceUrl(resource), visibleToEveryone: true))
}

private struct Responder: HTTPResponder {
    let mcp: ZitadelMcpEndpoint

    func respond(to request: Request, context: BasicRequestContext) async throws -> Response {
        let path = request.uri.path
        guard path == "/mcp" || path.hasPrefix("/.well-known/") else { return Response(status: .notFound) }
        var headers = ZitadelHeaders()
        for field in request.headers { headers.add(field.name.rawName, field.value) }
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
