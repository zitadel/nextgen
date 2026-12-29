package com.zitadel.auth.policy;

import static com.zitadel.auth.policy.McpFixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.authzen.ZitadelCelSubset;
import com.zitadel.auth.authzen.ZitadelEvaluation;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import org.junit.jupiter.params.provider.ValueSource;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.stream.IntStream;
import java.util.stream.Stream;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.MethodSource;

class CoazTest {
    private static final String COAZ_TOKEN =
            "{\"sub\":\"ada\",\"aud\":[\"x\"]}";

    private static final String COAZ_PARAMS =
            "{\"name\":\"refund\",\"arguments\":{\"invoiceId\":\"7\",\"amount\":2}}";

    private static final String COAZ_EXPRESSIONS =
            "[{\"expression\":\"token.sub\",\"value\":\"ada\"},{\"expression\":\"params.arguments.invoiceId\",\"v" +
            "alue\":\"7\"},{\"expression\":\"params.arguments.amount\",\"value\":2},{\"expression\":\"params.name" +
            "\",\"value\":\"refund\"},{\"expression\":\"'text'\",\"value\":\"text\"},{\"expression\":\"12\",\"val" +
            "ue\":12},{\"expression\":\"true\",\"value\":true},{\"expression\":\"token.?client_id\",\"absent\":tr" +
            "ue}]";

    private static final String COAZ_REFUSED =
            "[\"token.client_id\",\"size(token.sub)\",\"token.sub + 'a'\",\"other.x\",\"token\",\"params.argument" +
            "s.invoiceId.more\"]";

    private static final String COAZ_MAPPING =
            "{\"net.openid.authzen/coaz-mcp\":{\"evaluation\":{\"subject\":{\"type\":\"identity\",\"id\":\"$token" +
            ".sub\"},\"action\":{\"name\":\"can_refund\"},\"resource\":{\"type\":\"invoice\",\"id\":\"$params.arg" +
            "uments.invoiceId\"},\"context\":{\"agent\":\"$token.?nothing\",\"amount\":\"$params.arguments.amount" +
            "\",\"literal\":\"$$5\"}}}}";

    private static final String COAZ_EVALUATION =
            "{\"subject\":{\"type\":\"identity\",\"id\":\"ada\"},\"action\":{\"name\":\"can_refund\"},\"resource" +
            "\":{\"type\":\"invoice\",\"id\":\"7\"},\"context\":{\"amount\":2,\"literal\":\"$5\"}}";

    private static final Map<String, Object> CLAIMS = Map.of();

    private static Map<String, Object> refund() {
        Map<String, Object> context = Map.of("by", Map.of("agent", "$token.?missing", "sub", "$token.sub"));
        var resource = new ZitadelCoazResource("invoice", "$params.arguments.team_id");
        return ZitadelPolicy.builder().coaz(new ZitadelCoazEvaluation("refund", resource, context),
                new ZitadelCoazEvaluation("audit", resource, context)).meta();
    }

    private static Server todos() {
        return new Server().tool("plain", null).tool("refund", refund())
                .tool("policy", Map.of(ZitadelPolicy.COAZ_KEY, Map.of()));
    }

    /** The tools and resources that try to get around the decision point. */
    static Server hard() {
        var mapped = mapping("refund", "invoice", "1");
        Map<String, Object> pubmapped = new LinkedHashMap<>(ZitadelPolicy.builder().isPublic(true).meta());
        pubmapped.putAll(mapped);
        var admin = ZitadelPolicy.ofRoles("admin");
        var open = ZitadelPolicy.builder().isPublic(true).meta();
        return new Server().tool("plain", null).tool("pub", open).tool("mapped", mapped)
                .tool("pubmapped", pubmapped).tool("admin", admin)
                .tool("owner_team", ZitadelPolicy.builder().team(new ZitadelTeamRule(true, null)).meta())
                .tool("scoped", ZitadelPolicy.ofScopes("todos:delete"))
                .tool("machine", ZitadelPolicy.builder()
                        .callers(com.zitadel.auth.dialect.ZitadelPrincipalKind.SERVICE).meta())
                .template("note://{id}", admin).template("note://{+rest}", open)
                .template("https://files.example/{+path}", null)
                .template("todo://{id}", Map.of(ZitadelPolicy.COAZ_KEY, Map.of("evaluation",
                        Map.of("action", Map.of("name", "watch"), "resource",
                                Map.of("type", "todo", "id", "$params.uri")))))
                .resource("note://hidden", open).prompt("ask", admin);
    }

    private static int code(String body) {
        return ((Number) Json.map(Json.object(body).get("error")).get("code")).intValue();
    }

    @Nested
    class Coaz {
        private final McpFixture mcp = new McpFixture();
        private final Decisions policy = Decisions.all(true);
        private final ZitadelMcpEndpoint endpoint = mcp.endpoint(todos(), options().decider(policy));

        @Test
        void asksTheDeclaredMappingOfAToolFilledFromTheCall() {
            var response = endpoint.handle(mcp.request("tools/call",
                    Map.of("name", "refund", "arguments", Map.of("team_id", "i1")), CLAIMS));
            assertEquals(200, response.status());
            assertEquals(List.of("refund i1", "audit i1"),
                    policy.asked.stream().map(q -> q.action() + " " + q.resource().id()).toList());
            assertEquals(Map.of("by", Map.of("sub", policy.asked.get(0).subject().id())),
                    policy.asked.get(0).context());
        }

        @ParameterizedTest
        @CsvSource({"tools/call,plain,tool,plain", "tools/list,,mcp_server,https://mcp.example.com/mcp"})
        void asksTheDefaultQuestionOf(String method, String name, String type, String id) {
            endpoint.handle(mcp.request(method, name == null ? Map.of() : Map.of("name", name), CLAIMS));
            var question = policy.asked.get(0);
            assertEquals(method, question.action());
            assertEquals(type, question.resource().type());
            assertEquals(id, question.resource().id());
        }

        @Test
        void refusesAPromptThatDoesNotExistBeforeItAsks() {
            endpoint.handle(mcp.request("prompts/get", Map.of("name", "$token.sub"), CLAIMS));
            assertEquals(List.of(), policy.asked);
        }

        @ParameterizedTest
        @CsvSource({"false,-32001", "true,-32603"})
        void answers(boolean down, int expected) {
            var gate = mcp.endpoint(todos(), options().decider(questions -> {
                if (down) {
                    throw new IllegalStateException("down");
                }
                return Decisions.all(false).evaluate(questions);
            }));
            var response = gate.handle(mcp.request("tools/call", Map.of("name", "plain"), CLAIMS));
            assertEquals(expected, code(response.text()));
            assertTrue(response.text().contains("permission_missing"), response.text());
        }

        @Test
        void answersAMappingThatCannotBeFilledWithInvalidParams() {
            var response = endpoint.handle(
                    mcp.request("tools/call", Map.of("name", "refund", "arguments", Map.of()), CLAIMS));
            assertEquals(-32602, code(response.text()));
            assertEquals(List.of(), policy.asked);
        }

        @Test
        void refusesAMethodThatTheBindingDoesNotNameAndSkipsPings() {
            var unknown = endpoint.handle(mcp.request("other/thing", Map.of(), CLAIMS));
            assertEquals(-32001, code(unknown.text()));
            endpoint.handle(mcp.request("ping", Map.of(), CLAIMS));
            endpoint.handle(mcp.request("tools/list", Map.of(), null));
            assertEquals(List.of(), policy.asked);
        }

        @Test
        void refusesAMalformedMapping() {
            var response = endpoint.handle(mcp.request("tools/call", Map.of("name", "policy"), CLAIMS));
            assertEquals(500, response.status());
        }

        @Test
        void asksAboutTheUriThatTheServerServes() {
            var gate = mcp.endpoint(hard(), options().decider(policy));
            gate.handle(mcp.request("resources/read", Map.of("uri", "https://files.example/a b"), CLAIMS));
            assertEquals(List.of("https://files.example/a%20b"),
                    policy.asked.stream().map(q -> q.resource().id()).toList());
        }

        @Test
        void asksAboutBothFormsOfASubscribedUri() {
            var gate = mcp.endpoint(hard(), options().decider(policy));
            gate.handle(mcp.request("resources/subscribe", Map.of("uri", "https://files.example/a b"), CLAIMS));
            assertEquals(List.of("https://files.example/a b", "https://files.example/a%20b"),
                    policy.asked.stream().map(q -> q.resource().id()).toList());
        }

        @Test
        void declaresAMappingWithTheCallerAsTheSubject() {
            var written = Json.map(mapping("read", "doc", "1").get(ZitadelPolicy.COAZ_KEY));
            var subject = Json.map(Json.map(written.get("evaluation")).get("subject"));
            assertEquals("$token.sub", subject.get("id"));
        }

        @Test
        void refusesAMappingThatHasNoResource() {
            var broken = new ZitadelCoazEvaluation("read", new ZitadelCoazResource(null, null), null);
            assertThrows(RuntimeException.class, () -> ZitadelPolicy.builder().coaz(broken).meta());
        }
    }

    @Nested
    class AnonymousCallersDoNotSkipThePolicy {
        private final McpFixture mcp = new McpFixture();
        private final Decisions policy = Decisions.all(false);

        private ZitadelMcpEndpoint gate(ZitadelMcpEndpoint.Options options) {
            return mcp.endpoint(hard(), options.decider(policy));
        }

        @Test
        void needsATokenForAMappedToolWhenADecisionPointDecides() {
            var call = mcp.request("tools/call", Map.of("name", "pubmapped"), null);
            assertEquals(401, gate(options()).handle(call).status());
        }

        @ParameterizedTest
        @CsvSource({
            "tools/list,name,plain pub", "prompts/list,name,''", "resources/list,uri,''",
            "resources/templates/list,uriTemplate,https://files.example/{+path} note://{+rest}"
        })
        void answersWithoutATokenNextToADecisionPoint(String method, String key, String expected) {
            var response = gate(options()).handle(mcp.request(method, Map.of(), null));
            assertEquals(expected.isEmpty() ? List.of() : List.of(expected.split(" ")), names(response, key));
            assertEquals(List.of(), policy.asked);
        }

        @Test
        void listsToACallerWithoutATokenAlsoWhatIsVisibleToEveryone() {
            var response = gate(options().visibleToEveryone(true))
                    .handle(mcp.request("tools/list", Map.of(), null));
            assertEquals(List.of("admin", "machine", "mapped", "owner_team", "plain", "pub", "pubmapped", "scoped"),
                    names(response, "name"));
        }

        @Test
        void needsATokenForAListWhenAnonymousListingIsOffNextToADecisionPoint() {
            var list = mcp.request("tools/list", Map.of(), null);
            assertEquals(401, gate(options().anonymousListing(false)).handle(list).status());
        }

        @Test
        void letsAPublicToolWithoutAMappingStayOpenNextToADecisionPoint() {
            var response = gate(options()).handle(mcp.request("tools/call", Map.of("name", "pub"), null));
            assertTrue(response.text().contains("nobody"), response.text());
        }
    }

    @Nested
    class SubscriptionsFollowTheMappings {
        private final McpFixture mcp = new McpFixture();
        private final Decisions policy = Decisions.all(true);
        private final ZitadelMcpEndpoint endpoint = mcp.endpoint(hard(), options().decider(policy));

        private static Map<String, Object> listen(int count) {
            return Map.of("notifications", Map.of("resourceSubscriptions",
                    IntStream.range(0, count).mapToObj(at -> "todo://" + at).toList()));
        }

        @Test
        void takes19SubscriptionsWithTheNotificationsAndTheMappingInTheQuestions() {
            endpoint.handle(mcp.request("subscriptions/listen", listen(19), CLAIMS));
            assertEquals("subscriptions/listen", policy.asked.get(0).action());
            assertEquals(listen(19).get("notifications"), policy.asked.get(0).context().get("notifications"));
            assertEquals(20, policy.asked.size());
            for (ZitadelEvaluation one : policy.asked.subList(1, 20)) {
                assertEquals("watch", one.action());
                assertNull(one.context().get("notifications"));
            }
        }

        @Test
        void refuses20SubscriptionsOfOneCallAndAsksNothing() {
            var response = endpoint.handle(mcp.request("subscriptions/listen", listen(20), CLAIMS));
            assertEquals(400, response.status());
            assertEquals(List.of(), policy.asked);
        }
    }

    @Nested
    class ANumericIdIsAuthorizedOnlyAsTheHandlerReadsIt {
        private final McpFixture mcp = new McpFixture();
        private final Decisions policy = Decisions.all(true);
        private final ZitadelMcpEndpoint endpoint = mcp.endpoint(todos(), options().decider(policy));

        private ZitadelHttpResponse call(String id) {
            return endpoint.handle(mcp.request("tools/call",
                    Map.of("name", "refund", "arguments", Json.object("{\"team_id\":" + id + "}")), CLAIMS));
        }

        @ParameterizedTest
        @ValueSource(strings = {"42", "-7", "9007199254740991"})
        void authorizesTheWholeNumber(String id) {
            call(id);
            assertEquals(id, policy.asked.get(0).resource().id());
        }

        @ParameterizedTest
        @ValueSource(strings = {"1.5", "1e-7", "9007199254740992", "1e21", "1e30"})
        void refusesTheNumber(String id) {
            call(id);
            assertEquals(List.of(), policy.asked);
        }
    }

    @Nested
    class CoazExpressions {
        private com.zitadel.auth.authzen.ZitadelExpressionEvaluator.Found run(String expression) {
            return new ZitadelCelSubset().evaluate("$" + expression, Json.object(COAZ_TOKEN),
                    Json.object(COAZ_PARAMS));
        }

        @Test
        void readTheSharedExpressions() {
            for (var one : Json.list(Json.parse(COAZ_EXPRESSIONS))) {
                var c = Json.map(one);
                var found = run(Json.text(c.get("expression")));
                boolean absent = Boolean.TRUE.equals(c.get("absent"));
                assertEquals(!absent, found.present(), c.toString());
                if (!absent) {
                    assertEquals(Json.parse(Json.write(c.get("value"))), Json.parse(Json.write(found.value())),
                            c.toString());
                }
            }
        }

        @Test
        void refuseTheSharedExpressions() {
            for (var one : Json.list(Json.parse(COAZ_REFUSED))) {
                assertThrows(RuntimeException.class, () -> run((String) one), (String) one);
            }
        }
    }

    @Nested
    class CoazMapping {
        @Test
        void asksTheDecisionPointAsTheSharedMappingSays() {
            var mcp = new McpFixture();
            var policy = Decisions.all(true);
            var server = new Server().tool("refund", Json.object(COAZ_MAPPING));
            var response = mcp.endpoint(server, options().decider(policy)).handle(mcp.request("tools/call",
                    Map.of("name", "refund", "arguments", Map.of("invoiceId", "7", "amount", 2)),
                    Map.of("sub", "ada")));
            assertEquals(200, response.status());
            Map<String, Object> want = Json.object(COAZ_EVALUATION);
            List<String> found = new ArrayList<>();
            for (var one : policy.asked) {
                found.add(one.action());
                assertEquals(Json.map(want.get("subject")).get("id"), one.subject().id());
                assertEquals(Json.map(want.get("resource")).get("id"), one.resource().id());
                assertEquals(Json.parse(Json.write(want.get("context"))), Json.parse(Json.write(one.context())));
            }
            assertEquals(List.of(Json.map(want.get("action")).get("name")), found);
        }
    }

    static Stream<Map<String, Object>> refusedChanges() {
        return Stream.of(
                Map.<String, Object>of("subject", Map.of("type", "identity", "id", "someone")),
                Map.<String, Object>of("resource", Map.of("type", "x", "id", "$a.b")),
                Map.<String, Object>of("for_each", "x"));
    }

    @ParameterizedTest
    @MethodSource("refusedChanges")
    void refusesTheMapping(Map<String, Object> change) {
        var evaluation = new LinkedHashMap<String, Object>(Map.of("action", Map.of("name", "refund"),
                "resource", Map.of("type", "invoice", "id", "$params.arguments.id"),
                "context", Map.of("agent", "$token.?client_id")));
        evaluation.putAll(change);
        var error = assertThrows(ZitadelAuthException.class, () -> com.zitadel.auth.policy.Coaz.questions(Map.of("evaluation", evaluation)));
        assertEquals("coaz", error.field());
    }

    @Test
    void refusesASubjectInsideOneOfTheEvaluations() {
        var mapping = Map.<String, Object>of("evaluations",
                List.of(Map.of("subject", Map.of("type", "group", "id", "$token.sub"))),
                "action", Map.of("name", "a"), "resource", Map.of("type", "t", "id", "1"));
        var error = assertThrows(ZitadelAuthException.class, () -> com.zitadel.auth.policy.Coaz.questions(mapping));
        assertEquals("coaz", error.field());
    }
}
