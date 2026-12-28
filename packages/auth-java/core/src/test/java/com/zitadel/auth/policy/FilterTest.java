package com.zitadel.auth.policy;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.authzen.ZitadelCoazEvaluator;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.permission.ZitadelAnswer;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** The shared cases of {@code mcp_gate.json}. */
class FilterTest {
    private static final String URL = "https://mcp.example.com/mcp";
    private final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://zitadel.example.com", clock);
    private final Map<String, Object> file = Vectors.file("mcp_gate");

    private ZitadelAuth auth() {
        return new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app").build(),
                ZitadelAuthOptions.builder().http(issuer).clock(clock).build());
    }

    private static final Map<String, Object> MAPPING =
            Json.map(ZitadelPolicy.coazOf("can_use", "thing", "one").get(ZitadelPolicy.COAZ_KEY));

    /** An MCP server with a session for {@code initialize}, tools and resources. */
    private static ZitadelMcpEndpoint.Handler server(Map<String, Object> tools, Map<String, Object> resources,
            List<String> templates) {
        return (request, principal) -> {
            if (!request.method().equals("POST")) {
                return ZitadelHttpResponse.of(request.method().equals("DELETE") ? 204 : 200);
            }
            var message = Json.map(Json.parse(request.text()));
            String method = String.valueOf(message.get("method"));
            Object result = switch (method) {
                case "tools/list" -> Map.of("tools", list("name", tools));
                case "prompts/list" -> Map.of("prompts", List.of());
                case "resources/list" -> Map.of("resources", list("uri", resources));
                case "resources/templates/list" -> Map.of("resourceTemplates",
                        templates.stream().map(t -> Map.of("uriTemplate", t)).toList());
                default -> Map.of();
            };
            var response = ZitadelHttpResponse.json(200,
                    Json.write(Json.of("jsonrpc", "2.0", "id", message.get("id"), "result", result)));
            return method.equals("initialize") ? response.withHeader("mcp-session-id", "s-1") : response;
        };
    }

    private static List<Object> list(String key, Map<String, Object> entries) {
        List<Object> out = new ArrayList<>();
        entries.forEach((name, value) -> {
            var entry = Json.map(value);
            Map<String, Object> meta = new LinkedHashMap<>();
            var rule = entry.containsKey("rule") || entry.containsKey("mapped") ? entry.get("rule") : value;
            if (rule != null && !(rule instanceof Map<?, ?> m && m.isEmpty())) {
                meta.put(ZitadelPolicy.ACCESS_KEY, rule);
            }
            if (Boolean.TRUE.equals(entry.get("mapped"))) {
                meta.put(ZitadelPolicy.COAZ_KEY, MAPPING);
            }
            out.add(Map.of(key, name, "inputSchema", Map.of("type", "object"), "_meta", meta));
        });
        return out;
    }

    private ZitadelHttpRequest send(String method, Object caller, String rpc, Object params) {
        var request = ZitadelHttpRequest.of(method, URL).withHeader("host", "mcp.example.com")
                .withHeader("content-type", "application/json");
        if (rpc != null) {
            request = request.withBody(Json.write(Json.of("jsonrpc", "2.0", "id", 1, "method", rpc, "params", params)));
        }
        if (caller == null) {
            return request;
        }
        var fields = Vectors.map(Vectors.map(file.get("callers")).get(Vectors.text(caller)));
        var user = new ZitadelFakeUser(Vectors.text(caller), Vectors.text(fields.get("team")),
                Json.texts(fields.get("roles")), Json.texts(fields.get("scopes")), false);
        return request.withHeader("authorization", "Bearer " + issuer.token(user, URL));
    }

    private ZitadelMcpEndpoint endpoint(ZitadelMcpEndpoint.Handler handler, ZitadelMcpEndpoint.Options options) {
        return new ZitadelMcpEndpoint(auth(), handler, options);
    }

    private static ZitadelMcpEndpoint.Options options() {
        return ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(URL));
    }

    private static List<String> names(ZitadelHttpResponse response) {
        var result = Json.map(Json.map(Json.parse(response.text())).get("result"));
        return Vectors.list(result.get("tools")).stream().map(t -> (String) t.get("name")).sorted().toList();
    }

    private static List<String> sorted(Object names) {
        var out = new ArrayList<>(Json.texts(names));
        Collections.sort(out);
        return out;
    }

    @Test
    void listsAndRefusesByVisibility() {
        var visibility = Vectors.map(file.get("visibility"));
        var entries = Vectors.map(visibility.get("entries"));
        for (var one : com.zitadel.auth.Vectors.cases("mcp_gate", "visibility.lists")) {
            Map<String, Object> c = one.map();
            var endpoint = endpoint(server(entries, Map.of(), List.of()),
                    options().visibleToEveryone(Boolean.TRUE.equals(c.get("visibleToEveryone"))));
            var response = endpoint.handle(send("POST", c.get("caller"), "tools/list", Map.of()));
            assertEquals(sorted(c.get("names")), names(response), c.toString());
            one.passed();
        }
        var endpoint = endpoint(server(entries, Map.of(), List.of()), options());
        for (var one : com.zitadel.auth.Vectors.cases("mcp_gate", "visibility.calls")) {
            Map<String, Object> c = one.map();
            var response = endpoint.handle(send("POST", c.get("caller"), "tools/call", Map.of("name", c.get("tool"))));
            assertEquals(Vectors.number(c.get("status")), response.status(), c.toString());
            one.passed();
        }
        for (var one : com.zitadel.auth.Vectors.cases("mcp_gate", "visibility.malformed")) {
            Object c = one.value();
            assertThrows(RuntimeException.class, () -> ZitadelPolicy.parse(c), Json.write(c));
            one.passed();
        }
    }

    @Test
    void appliesTheSharedMappedEntries() {
        var policy = Vectors.map(file.get("policy"));
        var entries = Vectors.map(policy.get("entries"));
        ZitadelCoazEvaluator allow = questions -> questions.stream().map(q -> ZitadelAnswer.allow()).toList();
        for (var one : com.zitadel.auth.Vectors.cases("mcp_gate", "policy.anonymousLists")) {
            Map<String, Object> c = one.map();
            var endpoint = endpoint(server(entries, Map.of(), List.of()),
                    options().decider(allow).visibleToEveryone(Boolean.TRUE.equals(c.get("visibleToEveryone"))));
            assertEquals(sorted(c.get("names")),
                    names(endpoint.handle(send("POST", null, "tools/list", Map.of()))), c.toString());
            one.passed();
        }
        var endpoint = endpoint(server(entries, Map.of(), List.of()), options().decider(allow));
        for (var one : com.zitadel.auth.Vectors.cases("mcp_gate", "policy.anonymousCalls")) {
            Map<String, Object> c = one.map();
            var response = endpoint.handle(send("POST", null, "tools/call", Map.of("name", c.get("name"))));
            assertEquals(Vectors.number(c.get("status")), response.status(), c.toString());
            one.passed();
        }
    }

    @Test
    void bindsSessionsAsShared() {
        for (var one : com.zitadel.auth.Vectors.cases("mcp_gate", "sessions")) {
            Map<String, Object> c = one.map();
            var endpoint = endpoint(server(Map.of("plain", Map.of()), Map.of(), List.of()), options());
            endpoint.handle(send("POST", c.get("opener"), "initialize", Map.of()));
            for (var step : Vectors.list(c.get("requests"))) {
                String rpc = Vectors.text(step.get("method"));
                var response = endpoint.handle(send("POST", step.get("caller"), rpc,
                        rpc.equals("tools/call") ? Map.of("name", "plain") : Map.of())
                        .withHeader("mcp-session-id", "s-1"));
                assertEquals(Vectors.number(step.get("status")), response.status(), c.get("name") + " " + step);
            }
            one.passed();
        }
        for (var one : com.zitadel.auth.Vectors.cases("mcp_gate", "streams")) {
            Map<String, Object> c = one.map();
            var endpoint = endpoint(server(Map.of(), Map.of(), List.of()), options());
            endpoint.handle(send("POST", c.get("opener"), "initialize", Map.of()));
            var response = endpoint.handle(send(Vectors.text(c.get("method")), c.get("caller"), null, null)
                    .withHeader("mcp-session-id", "s-1"));
            assertEquals(Vectors.number(c.get("status")), response.status(), c.toString());
            one.passed();
        }
        var closed = Vectors.map(file.get("noAnonymousListing"));
        var endpoint = endpoint(server(Map.of(), Map.of(), List.of()), options().anonymousListing(false));
        assertEquals(Vectors.number(closed.get("status")),
                endpoint.handle(send("POST", null, Vectors.text(closed.get("method")), Map.of())).status());
    }

    @Test
    void readsResourceAddressesAsShared() {
        var uris = Vectors.map(file.get("uris"));
        var endpoint = endpoint(
                server(Map.of(), Vectors.map(uris.get("resources")), Json.texts(uris.get("templates"))), options());
        List<String> failures = new ArrayList<>();
        for (var one : com.zitadel.auth.Vectors.cases("mcp_gate", "uris.cases")) {
            Map<String, Object> c = one.map();
            var response = endpoint
                    .handle(send("POST", c.get("caller"), "resources/read", Map.of("uri", c.get("uri"))));
            if (response.status() != Vectors.number(c.get("status"))) {
                failures.add(c + " got " + response.status());
            }
            if (response.status() == Vectors.number(c.get("status"))) {
                one.passed();
            }
        }
        assertEquals(List.of(), failures);
    }

    @Test
    void answersTheSharedOrigins() {
        for (var one : com.zitadel.auth.Vectors.cases("mcp_gate", "addresses")) {
            Map<String, Object> c = one.map();
            var endpoint = endpoint(server(Map.of(), Map.of(), List.of()),
                    ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(Vectors.text(c.get("resource"))))
                            .origins(Json.texts(c.get("allowed")).toArray(String[]::new)));
            var response = endpoint.handle(ZitadelHttpRequest.of("OPTIONS", Vectors.text(c.get("resource")))
                    .withHeader("host", Vectors.text(c.get("host")))
                    .withHeader("origin", Vectors.text(c.get("origin")))
                    .withHeader("access-control-request-method", "POST"));
            assertEquals(Vectors.number(c.get("status")), response.status(), c.toString());
            one.passed();
        }
    }

    /** A server whose tool list carries a member nested {@code depth} levels, after a byte order mark. */
    private ZitadelMcpEndpoint nested(int depth) {
        return endpoint((request, principal) -> {
            var message = Json.map(Json.parse(request.text()));
            String result = "tools/list".equals(message.get("method"))
                    ? "{\"tools\":[{\"name\":\"secret\",\"_meta\":{\"" + ZitadelPolicy.ACCESS_KEY
                            + "\":{\"roles\":[\"admin\"]}}}],\"deep\":" + "[".repeat(depth) + "1".repeat(200)
                            + "]".repeat(depth) + "}"
                    : "{}";
            return ZitadelHttpResponse.json(200, "\ufeff{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":" + result + "}");
        }, options());
    }

    @Test
    void filtersAnAnswerThatOnlyAServerMaySend() {
        var response = nested(200).handle(send("POST", null, "tools/list", Map.of()));
        assertFalse(response.text().contains("secret"), response.text());
        assertTrue(response.text().contains("\"tools\":[]"), response.text());
    }

    @Test
    void refusesAnAnswerThatIsTooDeepToRead() {
        var response = nested(5000).handle(send("POST", null, "tools/list", Map.of()));
        assertFalse(response.text().contains("secret"), response.text());
        assertTrue(response.text().contains("-32603"), response.text());
    }

    @Test
    void appliesATemplateToWhatTheServerRoutesToIt() {
        ZitadelMcpEndpoint.Handler server = server(Map.of(), Map.of(), List.of("open://{id}"));
        var read = send("POST", "ada", "resources/read", Map.of("uri", "open://a?b"));
        assertEquals(403, endpoint(server, options()).handle(read).status());
        var routed = endpoint(server, options().resourceTemplates(template -> uri -> uri.startsWith("open://")));
        assertEquals(200, routed.handle(read).status());
    }

    @Test
    void filtersTheEventsOfAStreamAndEndsItOnAClaim() {
        var endpoint = endpoint(server(Map.of("admin", Map.of("roles", List.of("admin"))), Map.of(), List.of()),
                options());
        endpoint.handle(send("POST", null, "initialize", Map.of()));
        var opened = endpoint.open(send("GET", null, null, null).withHeader("mcp-session-id", "s-1"));
        var events = opened.events();
        String list = "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"tools\":[{\"name\":\"admin\","
                + "\"_meta\":{\"" + ZitadelPolicy.ACCESS_KEY + "\":{\"roles\":[\"admin\"]}}}]}}";
        assertEquals(0, events.filter(("data: " + list).getBytes()).length);
        String sent = new String(events.filter("\r\n\r\n".getBytes()));
        assertFalse(sent.contains("admin"), sent);
        assertTrue(sent.endsWith("\n\n"), sent);
        var closed = new java.util.concurrent.atomic.AtomicBoolean();
        events.onEnd(() -> closed.set(true));
        assertFalse(closed.get());
        endpoint.handle(send("POST", "ada", "ping", Map.of()).withHeader("mcp-session-id", "s-1"));
        assertTrue(closed.get());
        assertTrue(events.ended());
        assertEquals(0, events.filter("data: later\n\n".getBytes()).length);
    }
}
