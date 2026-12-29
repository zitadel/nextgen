package com.zitadel.auth.policy;

import static com.zitadel.auth.policy.McpFixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.atomic.AtomicInteger;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class FilterTest {
    private static final String CALLERS =
            "{\"ada\":{\"team\":\"acme\",\"roles\":[],\"scopes\":[]},\"boss\":{\"team\":\"acme\",\"roles\":[\"adm" +
            "in\"],\"scopes\":[\"todos:delete\"]}}";

    private static final String VISIBILITY_ENTRIES =
            "{\"open\":{\"public\":true},\"plain\":null,\"admin\":{\"roles\":[\"admin\"]},\"admin_shown\":{\"role" +
            "s\":[\"admin\"],\"visibleToEveryone\":true},\"admin_hidden\":{\"roles\":[\"admin\"],\"visibleToEvery" +
            "one\":false},\"team_shown\":{\"team\":{\"required\":true},\"visibleToEveryone\":true},\"scoped\":{\"" +
            "scopes\":[\"todos:delete\"]},\"plain_shown\":{\"visibleToEveryone\":true}}";

    private static final String VISIBILITY_LISTS =
            "[{\"visibleToEveryone\":false,\"caller\":null,\"names\":[\"admin_shown\",\"open\",\"plain\",\"plain_" +
            "shown\",\"team_shown\"]},{\"visibleToEveryone\":false,\"caller\":\"ada\",\"names\":[\"admin_shown\"," +
            "\"open\",\"plain\",\"plain_shown\",\"scoped\",\"team_shown\"]},{\"visibleToEveryone\":false,\"caller" +
            "\":\"boss\",\"names\":[\"admin\",\"admin_hidden\",\"admin_shown\",\"open\",\"plain\",\"plain_shown\"" +
            ",\"scoped\",\"team_shown\"]},{\"visibleToEveryone\":true,\"caller\":null,\"names\":[\"admin\",\"admi" +
            "n_shown\",\"open\",\"plain\",\"plain_shown\",\"scoped\",\"team_shown\"]},{\"visibleToEveryone\":true" +
            ",\"caller\":\"ada\",\"names\":[\"admin\",\"admin_shown\",\"open\",\"plain\",\"plain_shown\",\"scoped" +
            "\",\"team_shown\"]},{\"visibleToEveryone\":true,\"caller\":\"boss\",\"names\":[\"admin\",\"admin_hid" +
            "den\",\"admin_shown\",\"open\",\"plain\",\"plain_shown\",\"scoped\",\"team_shown\"]}]";

    private static final String VISIBILITY_CALLS =
            "[{\"caller\":null,\"tool\":\"admin_shown\",\"status\":401},{\"caller\":null,\"tool\":\"plain_shown\"" +
            ",\"status\":401},{\"caller\":\"ada\",\"tool\":\"admin_shown\",\"status\":403},{\"caller\":\"ada\",\"" +
            "tool\":\"admin\",\"status\":403},{\"caller\":\"ada\",\"tool\":\"plain_shown\",\"status\":200},{\"cal" +
            "ler\":\"boss\",\"tool\":\"admin_shown\",\"status\":200}]";

    private static final String VISIBILITY_MALFORMED =
            "[{\"visibleToEveryone\":\"yes\"},{\"visibleToEveryone\":null},{\"public\":true,\"visibleToEveryone\"" +
            ":true}]";

    private static final String POLICY_ENTRIES =
            "{\"open\":{\"rule\":{\"public\":true}},\"plain\":{},\"mapped\":{\"mapped\":true},\"public_mapped\":{" +
            "\"rule\":{\"public\":true},\"mapped\":true},\"mapped_shown\":{\"rule\":{\"visibleToEveryone\":true}," +
            "\"mapped\":true},\"admin\":{\"rule\":{\"roles\":[\"admin\"]}},\"admin_shown\":{\"rule\":{\"roles\":[" +
            "\"admin\"],\"visibleToEveryone\":true}},\"plain_hidden\":{\"rule\":{\"visibleToEveryone\":false}}}";

    private static final String POLICY_ANONYMOUS_LISTS =
            "[{\"visibleToEveryone\":false,\"names\":[\"admin_shown\",\"mapped_shown\",\"open\",\"plain\"]},{\"vi" +
            "sibleToEveryone\":true,\"names\":[\"admin\",\"admin_shown\",\"mapped\",\"mapped_shown\",\"open\",\"p" +
            "lain\",\"public_mapped\"]}]";

    private static final String POLICY_ANONYMOUS_CALLS =
            "[{\"name\":\"plain\",\"status\":401},{\"name\":\"mapped\",\"status\":401},{\"name\":\"public_mapped" +
            "\",\"status\":401},{\"name\":\"mapped_shown\",\"status\":401},{\"name\":\"open\",\"status\":200}]";

    private static final Map<String, Object> CLAIMS = Map.of();
    private static final Map<String, Object> MAPPING = mapping("can_use", "thing", "one");

    private static Map<String, Object> admin() {
        Map<String, Object> claims = new LinkedHashMap<>(TEAM);
        claims.putAll(ADMIN);
        return claims;
    }

    private static List<String> split(String names) {
        return names.isEmpty() ? List.of() : List.of(names.split(" "));
    }

    private static List<String> sorted(Object names) {
        var out = new ArrayList<>(Json.texts(names));
        Collections.sort(out);
        return out;
    }

    /** The shared MCP gate fixtures, inlined as JSON. */
    private static final class Shared {
        final Map<String, Object> callers = Json.map(Json.parse(CALLERS));
        final McpFixture mcp = new McpFixture();

        static Map<String, Object> meta(Object value) {
            return value == null ? null : Map.of(ZitadelPolicy.ACCESS_KEY, value);
        }

        Server entries(Map<String, Object> entries) {
            var server = new Server();
            entries.forEach((name, value) -> {
                var entry = Json.map(value);
                Map<String, Object> meta = new LinkedHashMap<>();
                var rule = entry.containsKey("rule") || entry.containsKey("mapped") ? entry.get("rule") : value;
                if (rule != null && !(rule instanceof Map<?, ?> map && map.isEmpty())) {
                    meta.put(ZitadelPolicy.ACCESS_KEY, rule);
                }
                if (Boolean.TRUE.equals(entry.get("mapped"))) {
                    meta.putAll(MAPPING);
                }
                server.tool(name, meta);
            });
            return server;
        }

        ZitadelHttpResponse send(ZitadelMcpEndpoint endpoint, Object caller, String method, Object params) {
            var request = post(message(method, params));
            if (caller != null) {
                var fields = Json.map(callers.get((String) caller));
                var user = new ZitadelFakeUser((String) caller, (String) fields.get("team"),
                        Json.texts(fields.get("roles")), Json.texts(fields.get("scopes")), false);
                request = request.withHeader("authorization", "Bearer " + mcp.issuer.token(user, URL));
            }
            return endpoint.handle(request);
        }
    }

    @Nested
    class SharedVisibilityCases {
        private final Shared shared = new Shared();
        private final Map<String, Object> entries = Json.map(Json.parse(VISIBILITY_ENTRIES));

        @Test
        void listsWithTheGateToTheCaller() {
            for (var one : Json.list(Json.parse(VISIBILITY_LISTS))) {
                Map<String, Object> c = Json.map(one);
                var endpoint = shared.mcp.endpoint(shared.entries(entries),
                        options().visibleToEveryone(Boolean.TRUE.equals(c.get("visibleToEveryone"))));
                var response = shared.send(endpoint, c.get("caller"), "tools/list", Map.of());
                assertEquals(sorted(c.get("names")), names(response, "name"), c.toString());
            }
        }

        @Test
        void answersACallOfToolByCallerWithStatus() {
            var endpoint = shared.mcp.endpoint(shared.entries(entries), options().visibleToEveryone(true));
            for (var one : Json.list(Json.parse(VISIBILITY_CALLS))) {
                Map<String, Object> c = Json.map(one);
                var response = shared.send(endpoint, c.get("caller"), "tools/call", Map.of("name", c.get("tool")));
                assertEquals(((Number) c.get("status")).longValue(), response.status(), c.toString());
            }
        }
    }

    @Nested
    class SharedMalformedVisibilityIsRefused {
        @Test
        void answersTheBrokenRuleWith500() {
            var shared = new Shared();
            for (var one : Json.list(Json.parse(VISIBILITY_MALFORMED))) {
                var endpoint = shared.mcp.endpoint(new Server().tool("broken", Shared.meta(one)), options());
                var response = shared.send(endpoint, "ada", "tools/call", Map.of("name", "broken"));
                assertEquals(500, response.status(), Json.write(one));
            }
        }
    }

    @Nested
    class ListsShowWhatTheCallerCanCall {
        private final McpFixture mcp = new McpFixture();

        private ZitadelHttpResponse send(ZitadelMcpEndpoint endpoint, String method, Object params,
                Map<String, Object> claims) {
            return endpoint.handle(mcp.request(method, params, claims));
        }

        private ZitadelMcpEndpoint hard(ZitadelMcpEndpoint.Options options) {
            return mcp.endpoint(CoazTest.hard(), options);
        }

        private static Server visible() {
            var server = new Server();
            for (String name : List.of("shown", "hidden", "unset")) {
                var builder = ZitadelPolicy.builder().roles("admin");
                if (!name.equals("unset")) {
                    builder.visibleToEveryone(name.equals("shown"));
                }
                var meta = builder.meta();
                server.tool(name, meta).prompt(name, meta).resource("note://" + name, meta)
                        .template(name + "://{id}", meta);
            }
            return server;
        }

        @Test
        void leavesAnEntryWithABrokenRuleOutOfItsList() {
            var server = CoazTest.hard().tool("broken",
                    Collections.singletonMap(ZitadelPolicy.ACCESS_KEY, null));
            var response = send(mcp.endpoint(server, options()), "tools/list", Map.of(), CLAIMS);
            assertEquals(List.of("plain", "pub", "scoped"), names(response, "name"));
        }

        @ParameterizedTest
        @ValueSource(booleans = {false, true})
        void listsEveryToolByTheGate(boolean loggedIn) {
            var endpoint = hard(options().visibleToEveryone(true));
            var claims = loggedIn ? CLAIMS : null;
            assertEquals(List.of("admin", "machine", "owner_team", "plain", "pub", "scoped"),
                    names(send(endpoint, "tools/list", Map.of(), claims), "name"));
            assertEquals(loggedIn ? 403 : 401,
                    send(endpoint, "tools/call", Map.of("name", "admin"), claims).status());
        }

        @Test
        void listsNothingWithoutATokenWhenAnonymousListingIsOff() {
            var endpoint = hard(options().anonymousListing(false).visibleToEveryone(true));
            assertEquals(401, send(endpoint, "tools/list", Map.of(), null).status());
        }

        @ParameterizedTest
        @CsvSource({
            "tools/list,name,shown", "prompts/list,name,shown", "resources/list,uri,note://shown",
            "resources/templates/list,uriTemplate,shown://{id}"
        })
        void letsOneEntryOfEachMethodBeVisibleToEveryone(String method, String key, String shown) {
            var endpoint = mcp.endpoint(visible(), options());
            assertEquals(List.of(shown), names(send(endpoint, method, Map.of(), null), key));
            assertEquals(List.of(shown), names(send(endpoint, method, Map.of(), CLAIMS), key));
        }

        @ParameterizedTest
        @CsvSource({
            "tools/list,name,hidden", "prompts/list,name,hidden", "resources/list,uri,note://hidden",
            "resources/templates/list,uriTemplate,hidden://{id}"
        })
        void letsOneEntryOfEachMethodStayHiddenFromTheRest(String method, String key, String hidden) {
            var endpoint = mcp.endpoint(visible(), options().visibleToEveryone(true));
            var listed = names(send(endpoint, method, Map.of(), null), key);
            assertEquals(2, listed.size(), listed.toString());
            assertFalse(listed.contains(hidden), listed.toString());
        }

        @ParameterizedTest
        @CsvSource({
            "false,true,true,note://one", "false,true,false,''", "false,true,,''", "false,,true,''",
            "false,,,''", "true,,false,''", "true,false,,''", "true,,,note://one"
        })
        void listsAResourceWithTheGateItsRuleAndItsTemplate(boolean gate, Boolean own, Boolean template, String expected) {
            var server = new Server().resource("note://one", overlap(own))
                    .template("note://{id}", overlap(template));
            var endpoint = mcp.endpoint(server, options().visibleToEveryone(gate));
            var response = send(endpoint, "resources/list", Map.of(), CLAIMS);
            assertEquals(split(expected), names(response, "uri"));
        }

        private static Map<String, Object> overlap(Boolean everyone) {
            var builder = ZitadelPolicy.builder().roles("admin");
            if (everyone != null) {
                builder.visibleToEveryone(everyone);
            }
            return builder.meta();
        }

        @Test
        void hidesAnEntryWithAMappingThatNoDecisionPointCanCheck() {
            var response = send(hard(options().visibleToEveryone(true)), "tools/list", Map.of(), null);
            var listed = names(response, "name");
            assertFalse(listed.contains("mapped") || listed.contains("pubmapped"), listed.toString());
        }

        @ParameterizedTest
        @CsvSource({"tools/call,name,shown", "prompts/get,name,shown", "resources/read,uri,note://shown"})
        void neverLetsAnyMethodRunBecauseTheEntryIsVisible(String method, String key, String value) {
            var endpoint = mcp.endpoint(visible(), options().visibleToEveryone(true));
            assertEquals(401, send(endpoint, method, Map.of(key, value), null).status());
            assertEquals(403, send(endpoint, method, Map.of(key, value), CLAIMS).status());
        }

        @Test
        void listsToACallerOnlyTheToolsThatItCanCall() {
            var endpoint = hard(options());
            assertEquals(List.of("plain", "pub"), names(send(endpoint, "tools/list", Map.of(), null), "name"));
            assertEquals(List.of("plain", "pub", "scoped"),
                    names(send(endpoint, "tools/list", Map.of(), CLAIMS), "name"));
            assertEquals(List.of("admin", "owner_team", "plain", "pub", "scoped"),
                    names(send(endpoint, "tools/list", Map.of(), admin()), "name"));
        }

        @ParameterizedTest
        @CsvSource({
            "prompts/list,name,'',ask", "resources/list,uri,'',note://hidden",
            "resources/templates/list,uriTemplate,https://files.example/{+path} note://{+rest},"
                    + "https://files.example/{+path} note://{+rest} note://{id}"
        })
        void filters(String method, String key, String plain, String admins) {
            var endpoint = hard(options());
            assertEquals(split(plain), names(send(endpoint, method, Map.of(), CLAIMS), key));
            assertEquals(split(admins), names(send(endpoint, method, Map.of(), admin()), key));
        }

        private static Server todos() {
            return new Server().tool("plain", null).tool("secret", ZitadelPolicy.ofRoles("admin"));
        }

        private static String listEvent(Server server) {
            var list = server.handle(post(message("tools/list", Map.of())), null);
            return "event: message\r\ndata: " + list.text() + "\r\n\r\n";
        }

        @Test
        void filtersAListThatAStatefulTransportReplays() {
            var opened = mcp.endpoint(todos(), options()).open(get(mcp));
            String sent = new String(opened.events().filter(listEvent(todos()).getBytes()));
            assertTrue(sent.contains("\"plain\""), sent);
            assertFalse(sent.contains("\"secret\""), sent);
        }

        @Test
        void passesANotificationOnAStreamThatStaysOpen() {
            var opened = mcp.endpoint(todos(), options()).open(get(mcp));
            String note = "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/tools/list_changed\"}\n\n";
            String sent = new String(opened.events().filter(note.getBytes()));
            assertTrue(sent.contains("list_changed"), sent);
        }

        private static ZitadelHttpRequest get(McpFixture mcp) {
            return ZitadelHttpRequest.get(URL).withHeader("host", "mcp.example.com")
                    .withHeader("authorization", "Bearer " + mcp.token(Map.of()));
        }

        @ParameterizedTest
        @ValueSource(booleans = {false, true})
        void filtersAListThatAnswersAnotherMethod(boolean json) {
            String result = "{\"tools\":[{\"name\":\"plain\"},{\"name\":\"secret\",\"_meta\":"
                    + Json.write(ZitadelPolicy.ofRoles("admin")) + "}],\"nextCursor\":\"secret\"}";
            String whole = "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":" + result + "}";
            var todos = todos();
            ZitadelMcpEndpoint.Handler misrouted = (request, principal) -> !request.text().contains("\"ping\"")
                    ? todos.handle(request, principal)
                    : json ? ZitadelHttpResponse.json(200, whole)
                            : ZitadelHttpResponse.of(200, "data: " + whole + "\n\n")
                                    .withHeader("content-type", "text/event-stream");
            var response = send(mcp.endpoint(misrouted, options()), "ping", Map.of(), CLAIMS);
            assertFalse(response.text().contains("secret"), response.text());
        }

        @ParameterizedTest
        @CsvSource(delimiter = '|', value = {
            "application/json|secret",
            "application/json|{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"x\":\"secret\"}}",
            "application/json|{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"tools\":\"secret\"}}",
            "text/plain|secret"
        })
        void neverPassesAsAList(String type, String body) {
            var todos = todos();
            // The gate reads the rules with its own ids; the client uses 1.
            ZitadelMcpEndpoint.Handler answering = (request, principal) -> request.text().contains("tools/list")
                    && request.text().contains("\"id\":1,") ? ZitadelHttpResponse.of(200, body)
                            .withHeader("content-type", type) : todos.handle(request, principal);
            var response = send(mcp.endpoint(answering, options()), "tools/list", Map.of(), CLAIMS);
            assertFalse(response.text().contains("secret"), response.text());
            assertTrue(response.text().contains("-32603"), response.text());
        }
    }

    @Nested
    class ThePolicyFiltersLists {
        @Test
        void listsOnlyWhatTheDecisionPointAllowsAndAsksNothingAboutArguments() {
            var mcp = new McpFixture();
            var policy = new Decisions(question -> !question.resource().id().equals("plain"));
            var endpoint = mcp.endpoint(CoazTest.hard(), options().decider(policy));
            var response = endpoint.handle(mcp.request("tools/list", Map.of(), CLAIMS));
            assertEquals(List.of("mapped", "pub", "pubmapped", "scoped"), names(response, "name"));
        }
    }

    @Nested
    class AListWithoutAPolicyAnswerFails {
        @Test
        void answersAListWithAnErrorWhenTheDecisionPointIsDown() {
            var mcp = new McpFixture();
            var calls = new AtomicInteger();
            var endpoint = mcp.endpoint(CoazTest.hard(), options().decider(questions -> {
                if (calls.getAndIncrement() > 0) {
                    throw new IllegalStateException("down");
                }
                return Decisions.all(true).evaluate(questions);
            }));
            var response = endpoint.handle(mcp.request("tools/list", Map.of(), CLAIMS));
            assertTrue(response.text().contains("-32603"), response.text());
        }
    }

    /** Answers every tool list page with the next cursor, up to {@code count} pages. */
    private static ZitadelMcpEndpoint.Handler pages(int count, List<Object> seen) {
        var fields = Map.of("tools/list", "tools", "prompts/list", "prompts", "resources/list", "resources",
                "resources/templates/list", "resourceTemplates");
        return (request, principal) -> {
            var message = Json.map(Json.parse(request.text()));
            String field = fields.get(String.valueOf(message.get("method")));
            Object cursor = Json.map(message.get("params")).get("cursor");
            int at = cursor == null ? 0 : Integer.parseInt((String) cursor);
            Map<String, Object> result = new LinkedHashMap<>();
            if (field == null) {
                result.put("tools", List.of(Map.of("name", "t0")));
                result.put("nextCursor", "1");
            } else {
                if (seen != null && Integer.valueOf(1).equals(asNumber(message.get("id")))) {
                    seen.add(cursor);
                }
                result.put(field, field.equals("tools") ? List.of(Map.of("name", "t" + at)) : List.of());
                if (field.equals("tools") && at + 1 < count) {
                    result.put("nextCursor", String.valueOf(at + 1));
                }
            }
            return ZitadelHttpResponse.json(200,
                    Json.write(Json.of("jsonrpc", "2.0", "id", message.get("id"), "result", result)));
        };
    }

    private static Integer asNumber(Object value) {
        return value instanceof Number number ? number.intValue() : null;
    }

    @Nested
    class AFilteredListIsOnePageWithoutACursor {
        private final McpFixture mcp = new McpFixture();

        @Test
        void returnsEveryPageOfAListAsOneWithoutACursor() {
            var endpoint = mcp.endpoint(pages(2, null), options());
            var response = endpoint.handle(mcp.request("tools/list", Map.of(), CLAIMS));
            assertFalse(response.text().contains("nextCursor"), response.text());
            assertEquals(List.of("t0", "t1"), names(response, "name"));
        }

        @Test
        void doesNotPassTheCursorOfAClientToTheServer() {
            List<Object> seen = new ArrayList<>();
            var endpoint = mcp.endpoint(pages(2, seen), options());
            endpoint.handle(mcp.request("tools/list", Map.of("cursor", "1"), CLAIMS));
            assertNull(seen.get(0));
        }
    }

    @Nested
    class TheFirstRequestsAreFilteredToo {
        @Test
        void filtersListsThatAreAskedForAtOnceOnAFreshStatefulGate() {
            var mcp = new McpFixture();
            var server = new Server().tool("plain", null).tool("secret", ZitadelPolicy.ofRoles("admin"));
            var endpoint = mcp.endpoint(server, options());
            var request = mcp.request("tools/list", Map.of(), CLAIMS);
            var answers = List.of(CompletableFuture.supplyAsync(() -> endpoint.handle(request)),
                    CompletableFuture.supplyAsync(() -> endpoint.handle(request)));
            for (var answer : answers) {
                assertEquals(List.of("plain"), names(answer.join(), "name"));
            }
        }
    }

    @Nested
    class AtMost100PagesAreRead {
        private final McpFixture mcp = new McpFixture();

        @ParameterizedTest
        @CsvSource({"101,503", "100,200"})
        void hasNoRulesWhenTheServerHasMorePagesThanTheGateReads(int count, int status) {
            var endpoint = mcp.endpoint(pages(count, null), options());
            var call = mcp.request("tools/call", Map.of("name", "t0"), CLAIMS);
            assertEquals(status, endpoint.handle(call).status());
        }

        @Test
        void readsAllPagesOfAListThatAnswersAnotherMethod() {
            var endpoint = mcp.endpoint(pages(2, null), options());
            var response = endpoint.handle(mcp.request("ping", Map.of(), CLAIMS));
            assertEquals(List.of("t0", "t1"), names(response, "name"));
        }
    }

    @Nested
    class SharedPolicyVisibilityCases {
        private final Shared shared = new Shared();
        private final Map<String, Object> entries = Json.map(Json.parse(POLICY_ENTRIES));

        @Test
        void listsWithTheGateToACallerWithoutAToken() {
            for (var one : Json.list(Json.parse(POLICY_ANONYMOUS_LISTS))) {
                Map<String, Object> c = Json.map(one);
                var policy = Decisions.all(true);
                var endpoint = shared.mcp.endpoint(shared.entries(entries),
                        options().decider(policy).visibleToEveryone(Boolean.TRUE.equals(c.get("visibleToEveryone"))));
                var response = shared.send(endpoint, null, "tools/list", Map.of());
                assertEquals(sorted(c.get("names")), names(response, "name"), c.toString());
            }
        }

        @Test
        void answerCallsWithoutAToken() {
            var policy = Decisions.all(true);
            var endpoint = shared.mcp.endpoint(shared.entries(entries), options().decider(policy));
            for (var one : Json.list(Json.parse(POLICY_ANONYMOUS_CALLS))) {
                Map<String, Object> c = Json.map(one);
                var response = shared.send(endpoint, null, "tools/call", Map.of("name", c.get("name")));
                assertEquals(((Number) c.get("status")).longValue(), response.status(), c.toString());
            }
            assertEquals(List.of(), policy.asked);
        }
    }

    @Nested
    class ADenialDoesNotHideTheEntriesAfterIt {
        @Test
        void listsTheEntriesAfterADeniedOne() {
            var mcp = new McpFixture();
            var server = new Server();
            List.of("a", "b", "c", "d", "e").forEach(name -> server.tool(name, null));
            var denied = List.of("b", "d");
            var endpoint = mcp.endpoint(server, options().decider(questions -> {
                // A decision point that stops at its first no.
                var out = new ArrayList<com.zitadel.auth.permission.ZitadelAnswer>();
                boolean stopped = false;
                for (var question : questions) {
                    stopped |= denied.contains(question.resource().id());
                    out.add(stopped ? com.zitadel.auth.permission.ZitadelAnswer.deny("no")
                            : com.zitadel.auth.permission.ZitadelAnswer.allow());
                }
                return out;
            }));
            var response = endpoint.handle(mcp.request("tools/list", Map.of(), CLAIMS));
            assertEquals(List.of("a", "c", "e"), names(response, "name"));
        }
    }
}
