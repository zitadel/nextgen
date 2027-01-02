package com.zitadel.auth.policy;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.permission.ZitadelAnswer;
import com.zitadel.auth.permission.ZitadelDecider;
import com.zitadel.auth.permission.ZitadelQuestion;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;

/** An MCP server without an SDK, an issuer and requests against an endpoint. */
final class McpFixture {
    static final String URL = "https://mcp.example.com/mcp";
    static final Map<String, Object> ADMIN = Map.of("urn:zitadel:iam:org:project:roles",
            Map.of("admin", Map.of("t", "x")));
    static final Map<String, Object> TEAM = Map.of("urn:zitadel:iam:user:resourceowner:id", "t");

    static final ZitadelFakeUser ADA = new ZitadelFakeUser("ada", "t", List.of("admin"), List.of("todos:delete"), false);

    final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://zitadel.example.com", clock);
    final ZitadelAuth auth;

    McpFixture() {
        this(null);
    }

    McpFixture(ZitadelDecider decider) {
        auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app")
                .redirectUrl("https://app.example.com/auth/callback").secrets(ZitadelFakeUser.TEST_SECRET)
                .lifetime(3600, 86_400).build(),
                ZitadelAuthOptions.builder().http(issuer).clock(clock).decider(decider)
                        .dialect(new ZitadelV4Dialect()).build());
    }

    /** Says no to every question about one value of one kind, and yes to the rest. */
    static final class Denying implements ZitadelDecider {
        private final String kind;
        private final String value;

        Denying(String kind, String value) {
            this.kind = kind;
            this.value = value;
        }

        @Override
        public Set<String> answers() {
            return Set.of(kind);
        }

        @Override
        public List<ZitadelAnswer> decide(List<ZitadelQuestion> questions) {
            return questions.stream().map(q -> q.subject().value().equals(value) ? ZitadelAnswer.deny("no")
                    : ZitadelAnswer.allow()).toList();
        }
    }

    /** Fails every question of one kind with the given error. */
    static final class Failing implements ZitadelDecider {
        private final String kind;
        private final RuntimeException error;

        Failing(String kind, RuntimeException error) {
            this.kind = kind;
            this.error = error;
        }

        @Override
        public Set<String> answers() {
            return Set.of(kind);
        }

        @Override
        public List<ZitadelAnswer> decide(List<ZitadelQuestion> questions) {
            throw error;
        }
    }

    /** Asks the token of ADA for a request that names a method and its params. */
    ZitadelHttpRequest asAda(String method, Object params) {
        return post(message(method, params)).withHeader("authorization", "Bearer " + issuer.token(ADA, URL));
    }

    /** The server: entries with their {@code _meta}; a null value has none. */
    static final class Server implements ZitadelMcpEndpoint.Handler {
        final Map<String, Map<String, Object>> tools = new LinkedHashMap<>();
        final Map<String, Map<String, Object>> prompts = new LinkedHashMap<>();
        final Map<String, Map<String, Object>> resources = new LinkedHashMap<>();
        final Map<String, Map<String, Object>> templates = new LinkedHashMap<>();
        final Map<String, Object> schemas = new LinkedHashMap<>();
        final List<ZitadelHttpRequest> seen = new ArrayList<>();
        final List<ZitadelPrincipal> principals = new ArrayList<>();

        Server tool(String name, Map<String, Object> meta) {
            tools.put(name, meta);
            return this;
        }

        Server prompt(String name, Map<String, Object> meta) {
            prompts.put(name, meta);
            return this;
        }

        Server resource(String uri, Map<String, Object> meta) {
            resources.put(uri, meta);
            return this;
        }

        Server template(String uri, Map<String, Object> meta) {
            templates.put(uri, meta);
            return this;
        }

        private List<Object> list(String key, Map<String, Map<String, Object>> entries) {
            List<Object> out = new ArrayList<>();
            entries.forEach((name, meta) -> out.add(Json.of(key, name, "inputSchema",
                    schemas.getOrDefault(name,
                            Map.of("type", "object", "properties", Map.of("team_id", Map.of("type", "string")))),
                    "_meta", meta)));
            return out;
        }

        @Override
        public ZitadelHttpResponse handle(ZitadelHttpRequest request, ZitadelPrincipal principal) {
            seen.add(request);
            principals.add(principal);
            if (!request.method().equals("POST")) {
                return ZitadelHttpResponse.of(request.method().equals("DELETE") ? 204 : 200);
            }
            var message = Json.map(Json.parse(request.text()));
            String method = String.valueOf(message.get("method"));
            Object result = switch (method) {
                case "tools/list" -> Map.of("tools", list("name", tools));
                case "prompts/list" -> Map.of("prompts", list("name", prompts));
                case "resources/list" -> Map.of("resources", list("uri", resources));
                case "resources/templates/list" -> Map.of("resourceTemplates", list("uriTemplate", templates));
                default -> Map.of("by", principal == null ? "nobody" : principal.id().value());
            };
            return ZitadelHttpResponse.json(200,
                    Json.write(Json.of("jsonrpc", "2.0", "id", message.get("id"), "result", result)));
        }
    }

    static ZitadelMcpEndpoint.Options options() {
        return ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(URL));
    }

    ZitadelMcpEndpoint endpoint(ZitadelMcpEndpoint.Handler server, ZitadelMcpEndpoint.Options options) {
        return new ZitadelMcpEndpoint(auth, server, options);
    }

    String token(Map<String, Object> claims) {
        Map<String, Object> all = new LinkedHashMap<>(Map.of("aud", URL));
        all.putAll(claims);
        all.putIfAbsent("auth_time", clock.now().getEpochSecond());
        all.putIfAbsent("amr", List.of("pwd"));
        return issuer.sign(all);
    }

    static ZitadelHttpRequest post(String body) {
        return ZitadelHttpRequest.of("POST", URL).withHeader("host", "mcp.example.com")
                .withHeader("content-type", "application/json")
                .withHeader("accept", "application/json, text/event-stream").withBody(body);
    }

    static String message(String method, Object params) {
        return Json.write(Json.of("jsonrpc", "2.0", "id", 1, "method", method, "params", params));
    }

    /** {@code claims} may be null: a caller without a token. */
    ZitadelHttpRequest request(String method, Object params, Map<String, Object> claims) {
        var request = post(message(method, params));
        return claims == null ? request : request.withHeader("authorization", "Bearer " + token(claims));
    }

    /** The sorted names of the only list in the answer. */
    static List<String> names(ZitadelHttpResponse response, String key) {
        var result = Json.map(Json.map(Json.parse(response.text())).get("result"));
        var list = result.values().stream().filter(v -> v instanceof List<?>).findFirst().orElseThrow();
        return Json.list(list).stream().map(one -> (String) Json.map(one).get(key)).sorted().toList();
    }

    /** The tools and resources that try to get around the rules of the server. */
    static Server hard() {
        Map<String, Object> open = ZitadelPolicy.builder().isPublic(true).meta();
        var admin = ZitadelPolicy.ofRoles("admin");
        return new Server().tool("plain", null).tool("pub", open).tool("admin", admin)
                .tool("owner_team", ZitadelPolicy.builder().team(new ZitadelTeamRule(true, null)).meta())
                .tool("scoped", ZitadelPolicy.ofScopes("todos:delete"))
                .tool("machine", ZitadelPolicy.builder()
                        .callers(com.zitadel.auth.dialect.ZitadelPrincipalKind.SERVICE).meta())
                .template("note://{id}", admin).template("note://{+rest}", open)
                .template("https://files.example/{+path}", null)
                .resource("note://hidden", open).prompt("ask", admin);
    }
}
