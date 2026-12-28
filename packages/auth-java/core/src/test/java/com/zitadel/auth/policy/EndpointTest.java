package com.zitadel.auth.policy;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

class EndpointTest {
    private static final String URL = "https://mcp.example.com/mcp";
    private final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://zitadel.example.com", clock);
    private final ZitadelAuth auth = new ZitadelAuth(
            ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app").build(),
            ZitadelAuthOptions.builder().http(issuer).clock(clock).build());

    /** A server that lists the given entries and answers every other request. */
    private static ZitadelMcpEndpoint.Handler server(Map<String, Object> tools, Map<String, Object> prompts,
            Map<String, Object> resources, Map<String, Object> templates) {
        return (request, principal) -> {
            if (!request.method().equals("POST")) {
                return ZitadelHttpResponse.of(request.method().equals("DELETE") ? 204 : 200);
            }
            var message = Json.map(Json.parse(request.text()));
            Object result = switch (String.valueOf(message.get("method"))) {
                case "tools/list" -> Map.of("tools", list("name", tools));
                case "prompts/list" -> Map.of("prompts", list("name", prompts));
                case "resources/list" -> Map.of("resources", list("uri", resources));
                case "resources/templates/list" -> Map.of("resourceTemplates", list("uriTemplate", templates));
                default -> Map.of("names", tools.keySet().stream().toList());
            };
            return ZitadelHttpResponse.json(200,
                    Json.write(Json.of("jsonrpc", "2.0", "id", message.get("id"), "result", result)));
        };
    }

    private static List<Object> list(String key, Map<String, Object> entries) {
        List<Object> out = new ArrayList<>();
        entries.forEach((name, rule) -> {
            Map<String, Object> item = new LinkedHashMap<>(Map.of(key, name));
            item.put("inputSchema", Map.of("type", "object"));
            if (rule != null) {
                item.put("_meta", Map.of(ZitadelPolicy.ACCESS_KEY, rule));
            }
            out.add(item);
        });
        return out;
    }

    private ZitadelHttpRequest post(String body) {
        return ZitadelHttpRequest.of("POST", URL).withHeader("host", "mcp.example.com")
                .withHeader("content-type", "application/json").withBody(body);
    }

    private ZitadelHttpRequest signed(ZitadelHttpRequest request, Map<String, Object> file, Object caller) {
        if (caller == null) {
            return request;
        }
        var fields = Vectors.map(Vectors.map(file.get("callers")).get(Vectors.text(caller)));
        var user = new ZitadelFakeUser(Vectors.text(caller), Vectors.text(fields.get("team")),
                Json.texts(fields.get("roles")), Json.texts(fields.get("scopes")),
                Boolean.TRUE.equals(fields.get("mfa")));
        return request.withHeader("authorization", "Bearer " + issuer.token(user, URL));
    }

    @Test
    void answersAsTheSharedVectors() {
        var file = Vectors.file("mcp");
        var endpoint = new ZitadelMcpEndpoint(auth,
                server(Vectors.map(file.get("rules")), Vectors.map(file.get("prompts")),
                        Vectors.map(file.get("resources")), Vectors.map(file.get("resourceTemplates"))),
                ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(URL)).bodyLimit(65_536));
        List<String> failures = new ArrayList<>();
        for (var one : com.zitadel.auth.Vectors.cases("mcp", "cases")) {
            Map<String, Object> c = one.map();
            ZitadelHttpRequest request = post("");
            if (c.get("requestBase64") != null) {
                request = request.withBody(Base64.getDecoder().decode(Vectors.text(c.get("requestBase64"))));
            } else {
                request = request.withBody(c.get("request") != null ? Vectors.text(c.get("request"))
                        : Json.write(c.get("body")));
            }
            var response = endpoint.handle(signed(request, file, c.get("caller")));
            String seen = response.header("www-authenticate") + response.text();
            if (response.status() != Vectors.number(c.get("status"))
                    || (c.get("contains") != null && !seen.contains(Vectors.text(c.get("contains"))))) {
                failures.add(c.get("name") + " as " + c.get("caller") + ": " + response.status() + " " + seen);
            }
            if (response.status() == Vectors.number(c.get("status"))
                    && (c.get("contains") == null || seen.contains(Vectors.text(c.get("contains"))))) {
                one.passed();
            }
        }
        assertEquals(List.of(), failures);
    }
}
