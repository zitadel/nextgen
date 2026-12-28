package com.zitadel.auth.policy;

import static com.zitadel.auth.policy.McpFixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.Vectors;
import com.zitadel.auth.authzen.ZitadelCelSubset;
import com.zitadel.auth.authzen.ZitadelEvaluation;
import com.zitadel.auth.internal.Json;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.stream.IntStream;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;

class CoazTest {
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
    class CoazVectors {
        private final Map<String, Object> file = Vectors.file("coaz");

        private com.zitadel.auth.authzen.ZitadelExpressionEvaluator.Found run(String expression) {
            return new ZitadelCelSubset().evaluate("$" + expression, Vectors.map(file.get("token")),
                    file.get("params"));
        }

        @Test
        void readTheSharedExpressions() {
            for (var one : Vectors.cases("coaz", "expressions")) {
                var c = one.map();
                var found = run(Vectors.text(c.get("expression")));
                boolean absent = Boolean.TRUE.equals(c.get("absent"));
                assertEquals(!absent, found.present(), c.toString());
                if (!absent) {
                    assertEquals(Json.parse(Json.write(c.get("value"))), Json.parse(Json.write(found.value())),
                            c.toString());
                }
                one.passed();
            }
        }

        @Test
        void refuseTheSharedExpressions() {
            for (var one : Vectors.cases("coaz", "refused")) {
                assertThrows(RuntimeException.class, () -> run(one.text()), one.text());
                one.passed();
            }
        }
    }

    @Nested
    class CoazMappingVectors {
        @Test
        void asksTheDecisionPointAsTheSharedMappingSays() {
            var file = Vectors.file("coaz");
            var mcp = new McpFixture();
            var policy = Decisions.all(true);
            var server = new Server().tool("refund", Vectors.map(file.get("mapping")));
            var response = mcp.endpoint(server, options().decider(policy)).handle(mcp.request("tools/call",
                    Map.of("name", "refund", "arguments", Map.of("invoiceId", "7", "amount", 2)),
                    Map.of("sub", "ada")));
            assertEquals(200, response.status());
            Map<String, Object> want = Vectors.map(file.get("evaluation"));
            List<String> found = new ArrayList<>();
            for (var one : policy.asked) {
                found.add(one.action());
                assertEquals(Vectors.map(want.get("subject")).get("id"), one.subject().id());
                assertEquals(Vectors.map(want.get("resource")).get("id"), one.resource().id());
                assertEquals(Json.parse(Json.write(want.get("context"))), Json.parse(Json.write(one.context())));
            }
            assertEquals(List.of(Vectors.map(want.get("action")).get("name")), found);
        }
    }
}
