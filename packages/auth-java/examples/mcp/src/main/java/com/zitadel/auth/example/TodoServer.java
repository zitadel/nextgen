package com.zitadel.auth.example;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.mcp.ZitadelMcpServlet;
import com.zitadel.auth.policy.ZitadelMcpEndpoint;
import com.zitadel.auth.policy.ZitadelPolicy;
import io.modelcontextprotocol.common.McpTransportContext;
import io.modelcontextprotocol.server.McpServer;
import io.modelcontextprotocol.server.McpStatelessServerFeatures.SyncToolSpecification;
import io.modelcontextprotocol.server.transport.HttpServletStatelessServerTransport;
import io.modelcontextprotocol.spec.McpSchema;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.BiFunction;
import org.apache.catalina.Context;
import org.apache.catalina.startup.Tomcat;

/** The to-do server of the example, the same as in every language. */
public final class TodoServer {
    // The address is the same for the example server of every language.
    private static final String RESOURCE = "http://localhost:3002/mcp";

    private static final Map<String, Map<String, String>> LISTS = new LinkedHashMap<>(Map.of());
    private static int next;

    static {
        LISTS.put("groceries", new LinkedHashMap<>(Map.of("g1", "Buy milk")));
        LISTS.put("work", new LinkedHashMap<>(Map.of("w1", "Write the report")));
    }

    private TodoServer() {
    }

    private static synchronized McpSchema.CallToolResult lines() {
        List<String> lines = new ArrayList<>();
        LISTS.forEach((list, todos) -> todos.forEach((id, title) -> lines.add(list + " " + id + " " + title)));
        return text(String.join("\n", lines), false);
    }

    private static synchronized McpSchema.CallToolResult add(String list, String title) {
        if (!LISTS.containsKey(list)) {
            return text("there is no list " + list, true);
        }
        String id = "todo-" + ++next;
        LISTS.get(list).put(id, title);
        return text("added " + id + " to " + list, false);
    }

    /** A to-do of another list must not be found. */
    private static synchronized McpSchema.CallToolResult delete(String list, String id) {
        if (!LISTS.containsKey(list) || LISTS.get(list).remove(id) == null) {
            return text("to-do " + id + " is not in list " + list, true);
        }
        return text("deleted " + id + " from " + list, false);
    }

    private static McpSchema.CallToolResult text(String text, boolean error) {
        return McpSchema.CallToolResult.builder().addTextContent(text).isError(error).build();
    }

    private static SyncToolSpecification tool(String name, String description, List<String> arguments,
            Map<String, Object> meta,
            BiFunction<McpTransportContext, Map<String, Object>, McpSchema.CallToolResult> handler) {
        Map<String, Object> properties = new LinkedHashMap<>();
        arguments.forEach(argument -> properties.put(argument, Map.of("type", "string")));
        McpSchema.Tool.Builder tool = McpSchema.Tool.builder(name,
                Map.of("type", "object", "properties", properties, "required", arguments)).description(description);
        if (meta != null) {
            tool.meta(meta);
        }
        return SyncToolSpecification.builder().tool(tool.build())
                .callHandler((context, request) -> handler.apply(context, request.arguments())).build();
    }

    public static void main(String[] args) throws Exception {
        ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()));
        HttpServletStatelessServerTransport transport = HttpServletStatelessServerTransport.builder()
                .messageEndpoint("/mcp")
                .contextExtractor(ZitadelMcpServlet.contextExtractor())
                .build();
        McpServer.sync(transport).serverInfo("todo-demo", "1")
                .capabilities(McpSchema.ServerCapabilities.builder().tools(false).build())
                .tools(
                        tool("whoami", "Says who you are.", List.of(), null,
                                (context, arguments) -> text(ZitadelMcpServlet.principal(context)
                                        .map(p -> p.id().value()).orElse("nobody"), false)),
                        tool("list_todos", "Lists the to-dos of all lists.", List.of(),
                                ZitadelPolicy.ofScopes("todos:read"), (context, arguments) -> lines()),
                        tool("add_todo", "Adds a to-do.",
                                List.of("listId", "title"), ZitadelPolicy.ofScopes("todos:write"),
                                (context, a) -> add((String) a.get("listId"), (String) a.get("title"))),
                        tool("delete_todo", "Deletes a to-do.",
                                List.of("listId", "todoId"), ZitadelPolicy.ofScopes("todos:delete"),
                                (context, a) -> delete((String) a.get("listId"), (String) a.get("todoId"))))
                .build();

        ZitadelMcpServlet servlet = new ZitadelMcpServlet(auth, transport,
                ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(RESOURCE)).visibleToEveryone(true));

        Tomcat tomcat = new Tomcat();
        tomcat.setPort(3002);
        tomcat.setBaseDir(java.nio.file.Files.createTempDirectory("todo").toString());
        tomcat.getConnector().setProperty("address", "127.0.0.1");
        Context context = tomcat.addContext("", null);
        Tomcat.addServlet(context, "mcp", servlet).setAsyncSupported(true);
        context.addServletMappingDecoded("/mcp", "mcp");
        context.addServletMappingDecoded("/.well-known/oauth-protected-resource/mcp", "mcp");
        tomcat.start();
        tomcat.getServer().await();
    }
}
