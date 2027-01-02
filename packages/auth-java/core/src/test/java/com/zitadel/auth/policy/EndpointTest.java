package com.zitadel.auth.policy;

import com.zitadel.auth.port.ZitadelQuota;
import com.zitadel.auth.port.ZitadelAddOutcome;
import static com.zitadel.auth.policy.McpFixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.TestKeys;
import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.dialect.ZitadelV5Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.permission.ZitadelAnswer;
import com.zitadel.auth.permission.ZitadelDecider;
import com.zitadel.auth.permission.ZitadelQuestion;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.proof.ZitadelDPoPChecker;
import com.zitadel.auth.proof.ZitadelDPoPSender;
import com.zitadel.auth.proof.ZitadelHttpSignatureChecker;
import com.zitadel.auth.proof.ZitadelHttpSignatureSender;
import com.zitadel.auth.proof.ZitadelReplayGuard;
import com.zitadel.auth.telemetry.ZitadelAttributes;
import com.zitadel.auth.telemetry.ZitadelTelemetry;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import java.net.URI;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Set;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.function.Function;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class EndpointTest {
    private static final String MCP_RULES =
            "{\"open\":{\"public\":true},\"plain\":null,\"admin\":{\"roles\":[\"admin\",\"owner\"]},\"scoped\":{" +
            "\"scopes\":[\"todos:delete\"]},\"strong\":{\"login\":{\"mfa\":true}},\"team\":{\"team\":{\"argument" +
            "\":\"team_id\"}},\"broken\":{\"public\":\"yes\"}}";

    private static final String MCP_RESOURCES =
            "{\"doc://secret\":{\"roles\":[\"owner\"]},\"todo://secret\":{\"roles\":[\"owner\"]}}";

    private static final String MCP_RESOURCE_TEMPLATES =
            "{\"doc://{+path}\":{},\"todo://item/{id}\":{\"roles\":[\"owner\"]}}";

    private static final String MCP_PROMPTS =
            "{\"audit\":{\"roles\":[\"owner\"]}}";

    private static final String MCP_MALFORMED_RULES =
            "[{\"rols\":[\"a\"]},{\"public\":\"false\"},{\"roles\":[\"\"]},{\"login\":{\"maxAgeSeconds\":0}},{\"c" +
            "allers\":[]},{\"callers\":[\"robot\"]},{\"public\":true,\"roles\":[\"a\"]},\"public\",null]";

    private static final String MCP_CALLERS =
            "{\"ada\":{\"team\":\"acme\",\"roles\":[],\"scopes\":[],\"mfa\":false},\"boss\":{\"team\":\"acme\",\"" +
            "roles\":[\"admin\",\"owner\"],\"scopes\":[\"todos:delete\"],\"mfa\":true},\"lead\":{\"team\":" +
            "\"acme\",\"roles\":[\"owner\"],\"scopes\":[],\"mfa\":false}}";

    private static final String MCP_CASES =
            "[{\"name\":\"list without a token\",\"caller\":null,\"status\":200,\"body\":{\"jsonrpc\":\"2.0\",\"i" +
            "d\":1,\"method\":\"tools/list\"},\"contains\":\"open\"},{\"name\":\"public without a token\",\"calle" +
            "r\":null,\"status\":200,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":" +
            "{\"name\":\"open\",\"arguments\":{}}}},{\"name\":\"no token\",\"caller\":null,\"status\":401,\"body" +
            "\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"plain\",\"argument" +
            "s\":{}}},\"contains\":\"resource_metadata\"},{\"name\":\"unknown tool without a token\",\"caller\":n" +
            "ull,\"status\":401,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"na" +
            "me\":\"nope\",\"arguments\":{}}}},{\"name\":\"token\",\"caller\":\"ada\",\"status\":200,\"body\":{\"" +
            "jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"plain\",\"arguments\":{}" +
            "}}},{\"name\":\"no role\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1," +
            "\"method\":\"tools/call\",\"params\":{\"name\":\"admin\",\"arguments\":{}}}},{\"name\":\"role\",\"ca" +
            "ller\":\"boss\",\"status\":200,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"pa" +
            "rams\":{\"name\":\"admin\",\"arguments\":{}}}},{\"name\":\"one of two roles\",\"caller\":\"lead\"," +
            "\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{" +
            "\"name\":\"admin\",\"arguments\":{}}}},{\"name\":\"no scope\",\"caller\":\"ada\",\"status\":" +
            "403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"scoped\"" +
            ",\"arguments\":{}}},\"contains\":\"insufficient_scope\"},{\"name\":\"scope\",\"caller\":\"boss\",\"s" +
            "tatus\":200,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"" +
            "scoped\",\"arguments\":{}}}},{\"name\":\"weak login\",\"caller\":\"ada\",\"status\":401,\"body\":{\"" +
            "jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"strong\",\"arguments\":{" +
            "}}},\"contains\":\"insufficient_user_authentication\"},{\"name\":\"strong login\",\"caller\":\"boss" +
            "\",\"status\":200,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"nam" +
            "e\":\"strong\",\"arguments\":{}}}},{\"name\":\"own team\",\"caller\":\"ada\",\"status\":200,\"body\"" +
            ":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"team\",\"arguments\"" +
            ":{\"team_id\":\"acme\"}}}},{\"name\":\"other team\",\"caller\":\"ada\",\"status\":403,\"body\":{\"js" +
            "onrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"team\",\"arguments\":{\"te" +
            "am_id\":\"evil\"}}}},{\"name\":\"unknown tool\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrp" +
            "c\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"nope\",\"arguments\":{}}}},{\"" +
            "name\":\"unknown resource subscription\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2" +
            ".0\",\"id\":1,\"method\":\"subscriptions/listen\",\"params\":{\"notifications\":{\"resourceSubscript" +
            "ions\":[\"todo://x\"]}}}},{\"name\":\"unknown completion reference\",\"caller\":\"ada\",\"status\":4" +
            "03,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"completion/complete\",\"params\":{\"ref\":{\"" +
            "type\":\"ref/other\"}}}},{\"name\":\"subscribe to unknown resource\",\"caller\":\"ada\",\"status\":4" +
            "03,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources/subscribe\",\"params\":{\"uri\":\"t" +
            "odo://x\"}}},{\"name\":\"broken rule\",\"caller\":\"ada\",\"status\":500,\"body\":{\"jsonrpc\":\"2.0" +
            "\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"broken\",\"arguments\":{}}}},{\"name\":" +
            "\"repeated key\",\"caller\":\"boss\",\"status\":400,\"request\":\"{\\\"jsonrpc\\\":\\\"2.0\\\",\\\"i" +
            "d\\\":1,\\\"method\\\":\\\"ping\\\",\\\"method\\\":\\\"tools/call\\\"}\"},{\"name\":\"key in another" +
            " case\",\"caller\":\"boss\",\"status\":400,\"request\":\"{\\\"jsonrpc\\\":\\\"2.0\\\",\\\"id\\\":1," +
            "\\\"Method\\\":\\\"tools/call\\\"}\"},{\"name\":\"name in another case\",\"caller\":\"boss\",\"statu" +
            "s\":400,\"request\":\"{\\\"jsonrpc\\\":\\\"2.0\\\",\\\"id\\\":1,\\\"method\\\":\\\"tools/call\\\",\\" +
            "\"params\\\":{\\\"NAME\\\":\\\"admin\\\"}}\"},{\"name\":\"batch\",\"caller\":\"boss\",\"status\":400" +
            ",\"request\":\"[{\\\"jsonrpc\\\":\\\"2.0\\\",\\\"id\\\":1,\\\"method\\\":\\\"ping\\\"}]\"},{\"name\"" +
            ":\"resources/subscribe on a protected resource\",\"caller\":\"ada\",\"body\":{\"jsonrpc\":\"2.0\",\"" +
            "id\":1,\"method\":\"resources/subscribe\",\"params\":{\"uri\":\"todo://secret\"}},\"status\":403},{" +
            "\"name\":\"resources/unsubscribe on a protected resource\",\"caller\":\"ada\",\"body\":{\"jsonrpc\":" +
            "\"2.0\",\"id\":1,\"method\":\"resources/unsubscribe\",\"params\":{\"uri\":\"todo://secret\"}},\"stat" +
            "us\":403},{\"name\":\"resources/read on a protected resource\",\"caller\":\"ada\",\"body\":{\"jsonrp" +
            "c\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"todo://secret\"}},\"status" +
            "\":403},{\"name\":\"completion on a protected prompt\",\"caller\":\"ada\",\"body\":{\"jsonrpc\":\"2." +
            "0\",\"id\":1,\"method\":\"completion/complete\",\"params\":{\"ref\":{\"type\":\"ref/prompt\",\"name" +
            "\":\"audit\"},\"argument\":{\"name\":\"a\",\"value\":\"\"}}},\"status\":403},{\"name\":\"protected p" +
            "rompt\",\"caller\":\"ada\",\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"prompts/get\",\"param" +
            "s\":{\"name\":\"audit\"}},\"status\":403},{\"name\":\"protected prompt with the role\",\"caller\":\"" +
            "boss\",\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"prompts/get\",\"params\":{\"name\":\"audi" +
            "t\"}},\"status\":200},{\"name\":\"invalid UTF-8\",\"caller\":\"boss\",\"requestBase64\":\"eyJqc29ucn" +
            "BjIjoiMi4wIiwiaWQiOjEsIm1ldGhvZCI6InRvb2xzL2NhbGwiLCJwYXJhbXMiOnsibmFtZSI6ImFkbf9pbiJ9fQ==\",\"statu" +
            "s\":400},{\"name\":\"completion on a protected resource template\",\"caller\":\"ada\",\"status\":403" +
            ",\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"completion/complete\",\"params\":{\"ref\":{\"ty" +
            "pe\":\"ref/resource\",\"uri\":\"todo://item/{id}\"},\"argument\":{\"name\":\"id\",\"value\":\"1\"}}}" +
            "},{\"name\":\"read of a protected resource template\",\"caller\":\"ada\",\"status\":403,\"body\":{\"" +
            "jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"todo://item/7\"}}},{" +
            "\"name\":\"a template serves another address\",\"caller\":\"ada\",\"status\":200,\"body\":{\"jsonrpc" +
            "\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"doc://public\"}}},{\"name\":" +
            "\"the static resource with the role\",\"caller\":\"boss\",\"status\":200,\"body\":{\"jsonrpc\":\"2.0" +
            "\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"doc://secret\"}}},{\"name\":\"anothe" +
            "r spelling of a static resource: doc://secret/\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonr" +
            "pc\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"doc://secret/\"}}},{\"name" +
            "\":\"another spelling of a static resource: doc://secret?x=1\",\"caller\":\"ada\",\"status\":403,\"b" +
            "ody\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"doc://secret" +
            "?x=1\"}}},{\"name\":\"another spelling of a static resource: doc://./secret\",\"caller\":\"ada\",\"s" +
            "tatus\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"params\":{\"uri\"" +
            ":\"doc://./secret\"}}},{\"name\":\"another spelling of a static resource: doc://../secret\",\"caller" +
            "\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources/read\",\"par" +
            "ams\":{\"uri\":\"doc://../secret\"}}},{\"name\":\"another spelling of a static resource: doc:///secr" +
            "et\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"resources" +
            "/read\",\"params\":{\"uri\":\"doc:///secret\"}}},{\"name\":\"another spelling of a static resource: " +
            "doc:/secret\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"" +
            "resources/read\",\"params\":{\"uri\":\"doc:/secret\"}}},{\"name\":\"another spelling of a static res" +
            "ource: doc:secret\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id\":1,\"metho" +
            "d\":\"resources/read\",\"params\":{\"uri\":\"doc:secret\"}}},{\"name\":\"another spelling of a stati" +
            "c resource: doc://%2E/secret\",\"caller\":\"ada\",\"status\":403,\"body\":{\"jsonrpc\":\"2.0\",\"id" +
            "\":1,\"method\":\"resources/read\",\"params\":{\"uri\":\"doc://%2E/secret\"}}}]";

    private static final String MCP_GATE_CALLERS =
            "{\"ada\":{\"team\":\"acme\",\"roles\":[],\"scopes\":[]},\"boss\":{\"team\":\"acme\",\"roles\":[\"adm" +
            "in\"],\"scopes\":[\"todos:delete\"]}}";

    private static final String MCP_GATE_SESSIONS =
            "[{\"name\":\"the first token claims a session without one\",\"opener\":null,\"requests\":[{\"caller" +
            "\":null,\"method\":\"tools/list\",\"status\":200},{\"caller\":\"ada\",\"method\":\"tools/call\",\"st" +
            "atus\":200},{\"caller\":\"ada\",\"method\":\"tools/list\",\"status\":200},{\"caller\":\"boss\",\"met" +
            "hod\":\"tools/list\",\"status\":404},{\"caller\":null,\"method\":\"tools/list\",\"status\":404},{\"c" +
            "aller\":null,\"method\":\"tools/call\",\"status\":401},{\"caller\":\"ada\",\"method\":\"tools/call\"" +
            ",\"status\":200}]},{\"name\":\"a session opened with a token\",\"opener\":\"ada\",\"requests\":[{\"c" +
            "aller\":\"boss\",\"method\":\"tools/list\",\"status\":404},{\"caller\":null,\"method\":\"tools/list" +
            "\",\"status\":404},{\"caller\":null,\"method\":\"tools/call\",\"status\":401},{\"caller\":\"ada\",\"" +
            "method\":\"tools/list\",\"status\":200}]}]";

    private static final String MCP_GATE_URIS =
            "{\"resources\":{\"https://tools.example/secret\":{\"roles\":[\"admin\"]},\"note://vault/secret\":{\"" +
            "roles\":[\"admin\"]},\"file:///docs/admin\":{\"roles\":[\"admin\"]},\"http://tools.example/plain\":{" +
            "\"roles\":[\"admin\"]},\"https://[::1]/secret\":{\"roles\":[\"admin\"]},\"doc://list\":null},\"templ" +
            "ates\":[\"doc://{+path}\",\"https://{+rest}\",\"http://{+rest}\",\"note://{+rest}\",\"file://{+rest}" +
            "\"],\"cases\":[{\"caller\":\"ada\",\"uri\":\"doc://a%20b\",\"status\":200},{\"caller\":\"ada\",\"uri" +
            "\":\"doc://a%3Ab\",\"status\":200},{\"caller\":\"ada\",\"uri\":\"doc://list\",\"status\":200},{\"cal" +
            "ler\":\"ada\",\"uri\":\"doc://list?page=2\",\"status\":403},{\"caller\":\"ada\",\"uri\":\"https://to" +
            "ols.example/other\",\"status\":200},{\"caller\":\"boss\",\"uri\":\"https://tools.example/secret\",\"" +
            "status\":200},{\"caller\":\"ada\",\"uri\":\"https://tools.example/secret\",\"status\":403},{\"caller" +
            "\":\"ada\",\"uri\":\"https://tools.example./secret\",\"status\":403},{\"caller\":\"ada\",\"uri\":\"h" +
            "ttps://u@tools.example/secret\",\"status\":403},{\"caller\":\"ada\",\"uri\":\"https://tools.example:" +
            "443/secret\",\"status\":403},{\"caller\":\"ada\",\"uri\":\"https://u@tools.example.:443/secret\",\"s" +
            "tatus\":403},{\"caller\":\"ada\",\"uri\":\"https://tools.example:/secret\",\"status\":403},{\"caller" +
            "\":\"ada\",\"uri\":\"https://tools.example:0443/secret\",\"status\":403},{\"caller\":\"ada\",\"uri\"" +
            ":\"file://u@/docs/admin\",\"status\":403},{\"caller\":\"ada\",\"uri\":\"https://u:pw@tools.example/s" +
            "ecret/\",\"status\":403},{\"caller\":\"ada\",\"uri\":\"http://tools.example:80/plain\",\"status\":40" +
            "3},{\"caller\":\"ada\",\"uri\":\"https://[::1]:443/secret\",\"status\":403},{\"caller\":\"ada\",\"ur" +
            "i\":\"https://tools.example:8443/secret\",\"status\":200},{\"caller\":\"ada\",\"uri\":\"https://tool" +
            "s.example.org/secret\",\"status\":200},{\"caller\":\"ada\",\"uri\":\"note://vault./secret\",\"status" +
            "\":403},{\"caller\":\"ada\",\"uri\":\"note://u@vault/secret\",\"status\":403},{\"caller\":\"ada\",\"" +
            "uri\":\"note://vault/other\",\"status\":200}]}";

    private static final String MCP_GATE_ADDRESSES =
            "[{\"resource\":\"https://tools.example.com:443/mcp\",\"allowed\":[],\"host\":\"tools.example.com\"," +
            "\"origin\":\"https://tools.example.com\",\"status\":204},{\"resource\":\"https://tools.example.com/m" +
            "cp\",\"allowed\":[],\"host\":\"tools.example.com:443\",\"origin\":\"https://tools.example.com:443\"," +
            "\"status\":204},{\"resource\":\"http://localhost:80/mcp\",\"allowed\":[],\"host\":\"localhost\",\"or" +
            "igin\":\"http://localhost\",\"status\":204},{\"resource\":\"https://tools.example.com/mcp\",\"allowe" +
            "d\":[\"https://app.example.com:443\"],\"host\":\"tools.example.com\",\"origin\":\"https://app.exampl" +
            "e.com\",\"status\":204},{\"resource\":\"https://tools.example.com/mcp\",\"allowed\":[\"http://app.ex" +
            "ample.com\"],\"host\":\"tools.example.com\",\"origin\":\"http://app.example.com:80\",\"status\":204}" +
            ",{\"resource\":\"https://tools.example.com/mcp\",\"allowed\":[\"https://app.example.com:8443\"],\"ho" +
            "st\":\"tools.example.com\",\"origin\":\"https://app.example.com\",\"status\":403},{\"resource\":\"ht" +
            "tps://tools.example.com:443/mcp\",\"allowed\":[],\"host\":\"other.example.com\",\"origin\":\"https:/" +
            "/tools.example.com\",\"status\":421}]";

    private static final String MCP_GATE_STREAMS =
            "[{\"opener\":null,\"caller\":null,\"method\":\"GET\",\"status\":200},{\"opener\":null,\"caller\":nul" +
            "l,\"method\":\"DELETE\",\"status\":204},{\"opener\":\"ada\",\"caller\":null,\"method\":\"GET\",\"sta" +
            "tus\":404},{\"opener\":\"ada\",\"caller\":null,\"method\":\"DELETE\",\"status\":404},{\"opener\":\"a" +
            "da\",\"caller\":\"boss\",\"method\":\"DELETE\",\"status\":404}]";

    private static final String MCP_GATE_NO_ANONYMOUS_LISTING =
            "{\"method\":\"tools/list\",\"status\":401}";

    private static final Map<String, Object> CLAIMS = Map.of();
    private static final Map<String, Object> PARAMS = Map.of("protocolVersion", "2025-06-18", "capabilities",
            Map.of(), "clientInfo", Map.of("name", "c", "version", "1"));

    private static Server todos() {
        var admin = ZitadelPolicy.ofRoles("admin", "owner");
        return new Server().tool("open", ZitadelPolicy.builder().isPublic(true).meta()).tool("plain", null)
                .tool("admin", admin).tool("scoped", ZitadelPolicy.ofScopes("todos:delete"))
                .tool("own_team", ZitadelPolicy.builder().team(new ZitadelTeamRule(null, "team_id")).meta())
                .tool("strong", ZitadelPolicy.builder().login(new ZitadelLoginRule(true, null, null)).meta())
                .tool("broken", Map.of(ZitadelPolicy.ACCESS_KEY, Map.of("nonsense", true)))
                .template("todo://{id}", null).resource("todo://archive", admin);
    }

    /** Entries of an administrator next to a template that matches everything. */
    private static Server notes() {
        var admin = ZitadelPolicy.ofRoles("admin");
        var server = new Server().tool("plain", null).tool("secret", admin).tool("typed", null)
                .resource("note://vault", admin).resource("note://x/a b", admin).resource("note://x/\u00e9", admin)
                .template("note://{+path}", null);
        server.schemas.put("typed", Map.of("type", "object", "properties",
                Map.of("city", Map.of("type", "object", "properties", Map.of("zip", Map.of("type", "string"))))));
        return server;
    }

    private static Server exact() {
        var owner = ZitadelPolicy.ofRoles("owner");
        return new Server().template("{+uri}", ZitadelPolicy.builder().isPublic(true).meta())
                .resource("https://files.example/admin", owner).resource("note://files.example/admin", owner);
    }

    /** Adds a session to every answer of a request that has none. */
    private static ZitadelMcpEndpoint.Handler sessionful(ZitadelMcpEndpoint.Handler server) {
        return (request, principal) -> {
            var response = server.handle(request, principal);
            return request.header("mcp-session-id") != null ? response
                    : response.withHeader("mcp-session-id", "s1");
        };
    }

    private static Map<String, Object> call(String name) {
        return Map.of("name", name);
    }

    private static ZitadelHttpRequest bare(String method, McpFixture mcp, Map<String, Object> claims) {
        var request = ZitadelHttpRequest.of(method, URL).withHeader("host", "mcp.example.com");
        return claims == null ? request : request.withHeader("authorization", "Bearer " + mcp.token(claims));
    }

    private static String field(Runnable build) {
        return assertThrows(ZitadelAuthException.class, build::run).field();
    }

    @Nested
    class Configuration {
        private final McpFixture mcp = new McpFixture();

        @ParameterizedTest
        @ValueSource(strings = {"resourceUrl", "metadataUrl", "bodyLimit", "callers", "origins"})
        void refusesToStartWithAWrong(String name) {
            assertEquals(name, field(() -> {
                var options = name.equals("resourceUrl")
                        ? ZitadelMcpEndpoint.options(ZitadelResourceUrl.of("http://mcp.example.com")) : options();
                switch (name) {
                    case "metadataUrl" -> options.metadataUrl("https://other.example/x");
                    case "bodyLimit" -> options.bodyLimit(1);
                    case "callers" -> options.callers();
                    case "origins" -> options.origins("not an origin");
                    default -> {
                    }
                }
                mcp.endpoint(todos(), options);
            }));
        }
    }

    @Nested
    class ACustomListOfAudiencesReplacesTheAddress {
        private final McpFixture mcp = new McpFixture();

        @ParameterizedTest
        @CsvSource({"other," + URL + ",401", "other,other,200", "," + URL + ",200"})
        void acceptsOnlyTheConfiguredAudiences(String listed, String audience, int expected) {
            var audiences = listed == null ? List.<ZitadelAudience>of() : List.of(ZitadelAudience.of(listed));
            var endpoint = mcp.endpoint(todos(), options().audiences(audiences));
            var request = mcp.request("tools/call", call("plain"), Map.of("sub", "user-1", "aud", audience));
            assertEquals(expected, endpoint.handle(request).status());
        }
    }

    @Nested
    class DiscoveryDocumentsAndHosts {
        private final McpFixture mcp = new McpFixture();

        private int status(String resourceUrl, String host) {
            var options = ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(resourceUrl));
            var request = ZitadelHttpRequest.of("POST", ZitadelResourceUrl.of(resourceUrl).value())
                    .withHeader("host", host).withBody(message("tools/list", Map.of()));
            return mcp.endpoint(todos(), options).handle(request).status();
        }

        @Test
        void servesItsMetadataWithTheScopesOfTheRules() {
            var response = mcp.endpoint(todos(), options()).handle(ZitadelHttpRequest
                    .get("https://mcp.example.com/.well-known/oauth-protected-resource/mcp"));
            var document = Json.object(response.text());
            assertEquals(URL, document.get("resource"));
            assertEquals(List.of("todos:delete"), document.get("scopes_supported"));
        }

        @Test
        void refusesAnotherHostAndPassesAGetWithoutATokenToTheServer() {
            var server = todos();
            var endpoint = mcp.endpoint(server, options());
            var request = mcp.request("ping", Map.of(), null).withHeader("host", "evil.example");
            assertEquals(421, endpoint.handle(request).status());
            assertEquals(200, endpoint.handle(bare("GET", mcp, null)).status());
        }

        @ParameterizedTest
        @CsvSource({
            "https://mcp.example.com/mcp,mcp.example.com:443,200",
            "https://mcp.example.com:443/mcp,mcp.example.com,200", "http://localhost:80/mcp,localhost,200",
            "http://[::1]:80/mcp,[::1],200", "http://[::1]/mcp,[::1]:80,200",
            "https://mcp.example.com/mcp,mcp.example.com:80,421",
            "https://mcp.example.com/mcp,mcp.example.com:8443,421"
        })
        void servesAResourceToTheHost(String resourceUrl, String host, int expected) {
            assertEquals(expected, status(resourceUrl, host));
        }

        @Test
        void takesATokenForThePortlessFormOfAnAddressWithTheDefaultPort() {
            var options = ZitadelMcpEndpoint.options(ZitadelResourceUrl.of("https://mcp.example.com:443/mcp"));
            var response = mcp.endpoint(todos(), options).handle(mcp.request("ping", Map.of(), CLAIMS));
            assertEquals(200, response.status());
        }

        @Test
        void takesAConfiguredHostWithTheDefaultPort() {
            var endpoint = mcp.endpoint(todos(), options().hosts("Other.example:443"));
            var request = mcp.request("tools/list", Map.of(), null).withHeader("host", "other.example");
            assertEquals(200, endpoint.handle(request).status());
        }
    }

    @Nested
    class Gate {
        private final McpFixture mcp = new McpFixture();
        private final Server server = todos();
        private final ZitadelMcpEndpoint endpoint = mcp.endpoint(server, options());

        private ZitadelHttpResponse send(String method, Object params, Map<String, Object> claims) {
            return endpoint.handle(mcp.request(method, params, claims));
        }

        @Test
        void letsAnybodyListAndCallPublicTools() {
            assertEquals(200, send("tools/list", Map.of(), null).status());
            assertTrue(send("tools/call", call("open"), null).text().contains("nobody"));
        }

        @Test
        void givesTheToolItsCaller() {
            assertTrue(send("tools/call", call("plain"), CLAIMS).text().contains("user-1"));
        }

        @ParameterizedTest
        @CsvSource(delimiter = '|', value = {
            "plain||{}|401", "unknown||{}|401", "unknown|{}|{}|403", "admin|{}|{}|403",
            "admin|{\"urn:zitadel:iam:org:project:roles\":{\"admin\":{\"t\":\"x\"}},"
                    + "\"urn:zitadel:iam:user:resourceowner:id\":\"t\"}|{}|403",
            "admin|{\"urn:zitadel:iam:org:project:roles\":{\"admin\":{\"t\":\"x\"},\"owner\":{\"t\":\"x\"}},"
                    + "\"urn:zitadel:iam:user:resourceowner:id\":\"t\"}|{}|200",
            "scoped|{}|{}|403", "scoped|{\"scope\":\"todos:delete\"}|{}|200",
            "own_team|{\"urn:zitadel:iam:user:resourceowner:id\":\"t\"}|{\"team_id\":\"other\"}|403",
            "own_team|{\"urn:zitadel:iam:user:resourceowner:id\":\"t\"}|{\"team_id\":\"t\"}|200",
            "strong|{}|{}|401", "strong|{\"amr\":[\"mfa\"]}|{}|200", "broken|{}|{}|500",
            "plain|{\"sub\":\"s\",\"client_id\":\"s\"}|{}|403", "plain|{\"aud\":\"other\"}|{}|401"
        })
        void answers(String name, String claims, String arguments, int status) {
            var response = send("tools/call", Map.of("name", name, "arguments", Json.object(arguments)),
                    claims == null ? null : Json.object(claims));
            assertEquals(status, response.status(), response.text());
        }

        @Test
        void namesTheMissingScopeAndTheNeededLoginInTheChallenge() {
            var scoped = send("tools/call", call("scoped"), null).header("www-authenticate");
            assertTrue(scoped.contains("scope=\"todos:delete\""), scoped);
            var strong = send("tools/call", call("strong"), CLAIMS).header("www-authenticate");
            assertTrue(strong.contains("error=\"insufficient_user_authentication\""), strong);
            assertTrue(strong.contains("acr_values=\"mfa\""), strong);
            assertNull(send("tools/call", call("admin"), CLAIMS).header("www-authenticate"));
        }

        @ParameterizedTest
        @CsvSource(delimiter = '|', value = {"plain||401", "scoped|{}|403", "plain|{\"aud\":\"other\"}|401"})
        void refusesByAnEmptyBody(String name, String claims, int status) {
            var response = send("tools/call", call(name), claims == null ? null : Json.object(claims));
            assertEquals(status, response.status());
            assertEquals("", response.text());
        }

        @Test
        void appliesTheRuleOfAResource() {
            assertEquals(403, send("resources/read", Map.of("uri", "todo://archive"), CLAIMS).status());
        }

        @Test
        void refusesAnUnknownMethodThatNamesAnEntry() {
            assertEquals(403, send("tools/run", call("plain"), CLAIMS).status());
        }

        @Test
        void refusesABatch() {
            var request = McpFixture.post("[" + message("ping", Map.of()) + "]")
                    .withHeader("authorization", "Bearer " + mcp.token(CLAIMS));
            assertEquals(400, endpoint.handle(request).status());
        }

        @ParameterizedTest
        @CsvSource(delimiter = '|', value = {"{\"method\":\"ping\",\"method\":\"tools/call\"}|400", "[]|400"})
        void refusesTheBody(String body, int status) {
            assertEquals(status, endpoint.handle(McpFixture.post(body)).status());
        }

        @Test
        void refusesABodyOverTheLimit() {
            var small = mcp.endpoint(todos(), options().bodyLimit(64 * 1024));
            var body = "{\"a\":\"" + "x".repeat(70_000) + "\"}";
            assertEquals(413, small.handle(McpFixture.post(body)).status());
        }

        @Test
        void refusesATokenThatIsBoundToAKeyWithoutAChecker() {
            var request = bare("GET", mcp, Map.of("cnf", Map.of("jkt", "x")));
            assertEquals(401, endpoint.handle(request).status());
        }

        @Test
        void asksEveryChecker() {
            List<Object> seen = new ArrayList<>();
            var checked = mcp.endpoint(todos(), options().proofs((request, claims) -> {
                seen.add(claims.values().get("sub"));
                throw new ZitadelAuthException(com.zitadel.auth.failure.ZitadelErrorCode.PROOF_INVALID);
            }));
            assertEquals(401, checked.handle(bare("GET", mcp, CLAIMS)).status());
            assertEquals(List.of("user-1"), seen);
        }

        @Test
        void answersFromAServerThatRejectsTheOldProtocol() {
            var inner = todos();
            ZitadelMcpEndpoint.Handler modern = (request, principal) -> request.text().contains("protocolVersion")
                    ? inner.handle(request, principal) : ZitadelHttpResponse.of(400);
            var response = mcp.endpoint(modern, options())
                    .handle(mcp.request("tools/call", call("plain"), CLAIMS));
            assertNotEquals(503, response.status());
        }

        @ParameterizedTest
        @ValueSource(strings = {"v4", "v5"})
        void givesTheToolNoRolesWithoutATeam(String dialect) {
            var options = options();
            if (dialect.equals("v5")) {
                options.verifier((token, expected) -> new ZitadelV5Dialect().principal(
                        new ZitadelClaims(Map.of("sub", "u", "sid", "s", "roles", List.of("admin"))), token));
            }
            var server = todos();
            mcp.endpoint(server, options).handle(mcp.request("ping", Map.of(),
                    Map.of("urn:zitadel:iam:org:project:roles", Map.of("admin", Map.of("t", "x")))));
            var principal = server.principals.get(0);
            assertFalse(principal.holds(ZitadelRole.of("admin"), principal.team()));
        }

        @Test
        void refusesABoundTokenWhenNoCheckerBindsKeys() {
            var checked = mcp.endpoint(todos(),
                    options().proofs((request, claims) -> Map.of()));
            var claims = new LinkedHashMap<String, Object>();
            claims.put("cnf", null);
            assertEquals(401, checked.handle(mcp.request("tools/call", call("plain"), claims)).status());
        }

        @Test
        void returnsOnlyAPrincipalThatTheGateWrote() {
            send("tools/call", call("open"), null);
            send("tools/call", call("plain"), CLAIMS);
            assertNull(server.principals.get(server.principals.size() - 2));
            assertEquals("user-1", server.principals.get(server.principals.size() - 1).id().value());
        }
    }

    @Nested
    class AResourceAddressMustBeInNormalForm {
        private final McpFixture mcp = new McpFixture();

        @Test
        void appliesEveryRuleOfBothFormsOfAUri() {
            var response = mcp.endpoint(todos(), options())
                    .handle(mcp.request("resources/read", Map.of("uri", "todo://arch\tive"), CLAIMS));
            assertEquals(403, response.status());
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "https://files.example/public/../secret", "https://files.example/public/%2e%2e/secret"
        })
        void refusesAUriThatIsNotWrittenAsItIsServed(String uri) {
            var endpoint = mcp.endpoint(hard(), options());
            for (var method : List.of("resources/read", "resources/subscribe")) {
                assertEquals(403, endpoint.handle(mcp.request(method, Map.of("uri", uri), CLAIMS)).status());
            }
        }
    }

    @Nested
    class TheRulesAreReadOnceAndAgainAfterAChange {
        private final McpFixture mcp = new McpFixture();

        @Test
        void listsTheRulesAsTheCallerWhenTheyDifferPerCaller() {
            var server = todos();
            mcp.endpoint(server, options().rulesPerRequest(true))
                    .handle(mcp.request("tools/call", call("plain"), Map.of("client_id", "agent")));
            assertEquals(List.of("agent", "agent", "agent", "agent", "agent"),
                    server.principals.stream().map(p -> p.clientId().value()).toList());
        }

        @Test
        void readsTheRulesAgainAfterListChanged() {
            var lists = new AtomicInteger();
            var announce = new boolean[1];
            var server = new Server().tool("a", null);
            ZitadelMcpEndpoint.Handler counting = (request, principal) -> {
                if (request.text().contains("tools/list")) {
                    lists.incrementAndGet();
                }
                if (announce[0] && request.text().contains("tools/call")) {
                    return ZitadelHttpResponse
                            .of(200, "data: {\"method\":\"notifications/tools/list_changed\"}\n\n")
                            .withHeader("content-type", "text/event-stream");
                }
                return server.handle(request, principal);
            };
            var endpoint = mcp.endpoint(counting, options());
            var request = mcp.request("tools/call", call("a"), CLAIMS);
            endpoint.handle(request);
            endpoint.handle(request);
            int once = lists.get();
            announce[0] = true;
            endpoint.handle(request);
            endpoint.handle(request);
            assertEquals(once * 2, lists.get());
        }
    }

    @Nested
    class SubscriptionsAndCallersWithoutAToken {
        @ParameterizedTest
        @CsvSource(delimiter = '|', value = {"[\"todo://archive\"]|403", "[\"nothing://x\"]|403", "[1]|400"})
        void appliesTheRuleOfEachResource(String uris, int status) {
            var mcp = new McpFixture();
            var params = Map.of("notifications", Map.of("resourceSubscriptions", Json.parse(uris)));
            var response = mcp.endpoint(todos(), options())
                    .handle(mcp.request("subscriptions/listen", params, CLAIMS));
            assertEquals(status, response.status());
        }
    }

    @Nested
    class MCPCases {
        private final McpFixture mcp = new McpFixture();

        private static Map<String, Object> meta(Object rule) {
            return rule == null || (rule instanceof Map<?, ?> map && map.isEmpty()) ? null
                    : Map.of(ZitadelPolicy.ACCESS_KEY, rule);
        }

        private ZitadelMcpEndpoint endpoint() {
            var server = new Server();
            Json.map(Json.parse(MCP_RULES)).forEach((name, rule) -> server.tool(name,
                    rule == null ? null : Map.of(ZitadelPolicy.ACCESS_KEY, rule)));
            var malformed = Json.list(Json.parse(MCP_MALFORMED_RULES));
            for (int i = 0; i < malformed.size(); i++) {
                // A rule that is null is broken, and not a missing rule.
                server.tool("malformed" + i, java.util.Collections.singletonMap(ZitadelPolicy.ACCESS_KEY,
                        malformed.get(i)));
            }
            Json.map(Json.parse(MCP_RESOURCES)).forEach((uri, rule) -> server.resource(uri, meta(rule)));
            Json.map(Json.parse(MCP_RESOURCE_TEMPLATES)).forEach((uri, rule) -> server.template(uri, meta(rule)));
            Json.map(Json.parse(MCP_PROMPTS)).forEach((name, rule) -> server.prompt(name, meta(rule)));
            return mcp.endpoint(server, options().bodyLimit(65_536));
        }

        private ZitadelHttpRequest signed(ZitadelHttpRequest request, Object caller) {
            if (caller == null) {
                return request;
            }
            var fields = Json.map(Json.map(Json.parse(MCP_CALLERS)).get((String) caller));
            var user = new ZitadelFakeUser((String) caller, (String) fields.get("team"),
                    Json.texts(fields.get("roles")), Json.texts(fields.get("scopes")),
                    Boolean.TRUE.equals(fields.get("mfa")));
            return request.withHeader("authorization", "Bearer " + mcp.issuer.token(user, URL));
        }

        @Test
        void answersAsTheSharedCases() {
            var endpoint = endpoint();
            List<String> failures = new ArrayList<>();
            for (var one : Json.list(Json.parse(MCP_CASES))) {
                Map<String, Object> c = Json.map(one);
                var request = McpFixture.post("");
                if (c.get("requestBase64") != null) {
                    request = request.withBody(Base64.getDecoder().decode((String) c.get("requestBase64")));
                } else {
                    request = request.withBody(c.get("request") != null ? (String) c.get("request")
                            : Json.write(c.get("body")));
                }
                var response = endpoint.handle(signed(request, c.get("caller")));
                String seen = response.header("www-authenticate") + response.text();
                boolean matched = response.status() == ((Number) c.get("status")).longValue()
                        && (c.get("contains") == null || seen.contains((String) c.get("contains")));
                if (!matched) {
                    failures.add(c.get("name") + " as " + c.get("caller") + ": " + response.status() + " " + seen);
                }
            }
            assertEquals(List.of(), failures);
        }

        @Test
        void answersTheBrokenRulesWith500() {
            var endpoint = endpoint();
            for (int i = 0; i < Json.list(Json.parse(MCP_MALFORMED_RULES)).size(); i++) {
                var request = signed(McpFixture.post(message("tools/call", call("malformed" + i))), "boss");
                assertEquals(500, endpoint.handle(request).status(), "malformed" + i);
            }
        }
    }

    @Nested
    class ACustomDeciderAnswersTheRolesAndScopesOfACall {
        private ZitadelHttpResponse invoke(McpFixture mcp, String name) {
            var server = new Server().tool("admin", ZitadelPolicy.ofRoles("admin"))
                    .tool("scoped", ZitadelPolicy.ofScopes("todos:delete"));
            return mcp.endpoint(server, options()).handle(mcp.asAda("tools/call", Map.of("name", name)));
        }

        @Test
        void refusesARoleTheDeciderDenies() {
            assertEquals(403, invoke(new McpFixture(new Denying("role", "admin")), "admin").status());
        }

        @Test
        void refusesAScopeTheDeciderDenies() {
            assertEquals(403, invoke(new McpFixture(new Denying("scope", "todos:delete")), "scoped").status());
        }

        @Test
        void answersATemporaryErrorOfTheDeciderAsTheGuardsDo() {
            var failing = new Failing("role", new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE));
            assertEquals(503, invoke(new McpFixture(failing), "admin").status());
        }

        @Test
        void refusesWhenTheDeciderFailsWithAnErrorThatIsNotTemporary() {
            var failing = new Failing("scope", new IllegalStateException("broken"));
            assertEquals(403, invoke(new McpFixture(failing), "scoped").status());
        }
    }

    @Nested
    class SharedSessionCases {
        @Test
        void keepTheOwnerOfASession() {
            for (var one : Json.list(Json.parse(MCP_GATE_SESSIONS))) {
                Map<String, Object> c = Json.map(one);
                var shared = new Shared();
                var endpoint = shared.mcp.endpoint(sessionful(new Server().tool("plain", null)), options());
                shared.send(endpoint, c.get("opener"), "POST", message("initialize", Map.of()), null);
                for (var step : Json.list(c.get("requests")).stream().map(Json::map).toList()) {
                    String rpc = (String) step.get("method");
                    var response = shared.send(endpoint, step.get("caller"), "POST",
                            message(rpc, rpc.equals("tools/call") ? call("plain") : Map.of()), "s1");
                    assertEquals(((Number) step.get("status")).longValue(), response.status(), c.get("name") + " " + step);
                }
            }
        }
    }

    /** The callers of the shared MCP gate fixtures, inlined as JSON. */
    private static final class Shared {
        final McpFixture mcp = new McpFixture();

        ZitadelHttpResponse send(ZitadelMcpEndpoint endpoint, Object caller, String method, String body,
                String session) {
            var request = ZitadelHttpRequest.of(method, URL).withHeader("host", "mcp.example.com");
            if (body != null) {
                request = request.withBody(body);
            }
            if (session != null) {
                request = request.withHeader("mcp-session-id", session);
            }
            if (caller != null) {
                var fields = Json.map(Json.map(Json.parse(MCP_GATE_CALLERS)).get((String) caller));
                var user = new ZitadelFakeUser((String) caller, (String) fields.get("team"),
                        Json.texts(fields.get("roles")), Json.texts(fields.get("scopes")), false);
                request = request.withHeader("authorization", "Bearer " + mcp.issuer.token(user, URL));
            }
            return endpoint.handle(request);
        }
    }

    @Nested
    class SharedURICases {
        @Test
        void readResourceAddressesAsShared() {
            var shared = new Shared();
            var uris = Json.map(Json.parse(MCP_GATE_URIS));
            var server = new Server();
            Json.map(uris.get("resources")).forEach((uri, rule) -> server.resource(uri,
                    rule == null ? null : Map.of(ZitadelPolicy.ACCESS_KEY, rule)));
            Json.texts(uris.get("templates")).forEach(uri -> server.template(uri, null));
            var endpoint = shared.mcp.endpoint(server, options());
            List<String> failures = new ArrayList<>();
            for (var one : Json.list(uris.get("cases"))) {
                Map<String, Object> c = Json.map(one);
                var response = shared.send(endpoint, c.get("caller"), "POST",
                        message("resources/read", Map.of("uri", c.get("uri"))), null);
                if (response.status() != ((Number) c.get("status")).longValue()) {
                    failures.add(c + " got " + response.status());
                }
            }
            assertEquals(List.of(), failures);
        }
    }

    @Nested
    class SharedAddressCases {
        @Test
        void answerThePreflightsAsShared() {
            var mcp = new McpFixture();
            for (var one : Json.list(Json.parse(MCP_GATE_ADDRESSES))) {
                Map<String, Object> c = Json.map(one);
                String resource = (String) c.get("resource");
                var endpoint = mcp.endpoint(new Server(), ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(resource))
                        .origins(Json.texts(c.get("allowed")).toArray(String[]::new)));
                var response = endpoint.handle(ZitadelHttpRequest.of("OPTIONS", resource)
                        .withHeader("host", (String) c.get("host"))
                        .withHeader("origin", (String) c.get("origin"))
                        .withHeader("access-control-request-method", "POST"));
                assertEquals(((Number) c.get("status")).longValue(), response.status(), c.toString());
            }
        }
    }

    @Nested
    class ATemplateDoesNotBypassTheRuleOfAResource {
        private final McpFixture mcp = new McpFixture();

        private int read(ZitadelMcpEndpoint.Handler server, String method, String uri, Map<String, Object> claims) {
            return mcp.endpoint(server, options()).handle(mcp.request(method, Map.of("uri", uri), claims)).status();
        }

        @ParameterizedTest
        @ValueSource(strings = {"note://payroll?x", "note://payroll#x"})
        void appliesTheRuleOfTheTemplateThatMatches(String uri) {
            assertEquals(401, read(hard(), "resources/read", uri, null));
            assertEquals(403, read(hard(), "resources/read", uri, CLAIMS));
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "https://files.example./admin", "https://user@files.example/admin",
            "https://user:pw@files.example/admin", "https://files.example:443/admin",
            "https://u%2Fx@files.example.:443/admin", "note://files.example./admin",
            "note://user@files.example/admin", "note://user:pw@files.example./admin"
        })
        void doesNotLetAnAddressStepAroundTheRuleOfOneResource(String uri) {
            for (var method : List.of("resources/read", "resources/subscribe")) {
                assertEquals(401, read(exact(), method, uri, null), method);
                assertEquals(403, read(exact(), method, uri, CLAIMS), method);
            }
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "https://other.example./admin", "https://user@files.example/open", "note://other.example/admin"
        })
        void stillServesByTheTemplate(String uri) {
            assertEquals(200, read(exact(), "resources/read", uri, null));
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "note://vault", "note://va\nult", "note://vault?x", "note://vault/", "note://vault//", "note://vault#x",
            "note://x/../vault", "note://vault/.", "note:////vault", "note://a//b", "note://%76ault",
            "note://./vault", "note://../vault", "note://%2E/vault", "NOTE://vault"
        })
        void doesNotReadTheAdminResourceAs(String uri) {
            assertEquals(403, read(notes(), "resources/read", uri, CLAIMS));
        }

        @Test
        void readsAnotherResourceOfTheTemplate() {
            assertEquals(200, read(notes(), "resources/read", "note://shelf/1?page=2", CLAIMS));
        }

        @ParameterizedTest
        @ValueSource(strings = {"note://x/a%20b", "note://x/%C3%A9", "note://x/%c3%a9"})
        void doesNotReadAnAdminResourceByTheEncodedAddress(String uri) {
            assertEquals(403, read(notes(), "resources/read", uri, CLAIMS));
        }

        @Test
        void appliesATemplateToWhatTheServerRoutesToIt() {
            var server = new Server().template("open://{id}", null);
            var matched = mcp.request("resources/read", Map.of("uri", "open://a?b"), CLAIMS);
            assertEquals(200, mcp.endpoint(server, options()).handle(matched).status());
            var request = mcp.request("resources/read", Map.of("uri", "open://a/b"), CLAIMS);
            assertEquals(403, mcp.endpoint(server, options()).handle(request).status());
            var routed = mcp.endpoint(server,
                    options().resourceTemplates(template -> uri -> uri.startsWith("open://")));
            assertEquals(200, routed.handle(request).status());
        }
    }

    @Nested
    class TheNamedEntryIsTheOneThatIsChecked {
        private final McpFixture mcp = new McpFixture();

        @Test
        void doesNotLetParamsRefReplaceTheNamedEntry() {
            var endpoint = mcp.endpoint(hard(), options());
            var ref = Map.of("type", "ref/prompt", "name", "ask");
            var tool = mcp.request("tools/call", Map.of("name", "admin", "ref", ref), CLAIMS);
            assertEquals(403, endpoint.handle(tool).status());
            var resource = mcp.request("resources/read", Map.of("uri", "note://x", "ref", ref), CLAIMS);
            assertEquals(403, endpoint.handle(resource).status());
        }

        @ParameterizedTest
        @ValueSource(strings = {"{\"City\":{}}", "{\"city\":{\"ZIP\":\"1\"}}"})
        void refusesArgumentsInAnotherLetterCase(String arguments) {
            var request = mcp.request("tools/call",
                    Map.of("name", "typed", "arguments", Json.object(arguments)), CLAIMS);
            assertEquals(400, mcp.endpoint(notes(), options()).handle(request).status());
        }

    }

    @Nested
    class AnotherSiteIsRefused {
        private final McpFixture mcp = new McpFixture();
        private static final String OWN = "https://mcp.example.com";

        private ZitadelHttpResponse list(ZitadelMcpEndpoint.Options options, String origin) {
            return mcp.endpoint(hard(), options)
                    .handle(mcp.request("tools/list", Map.of(), null).withHeader("origin", origin));
        }

        private ZitadelHttpRequest preflight(String origin) {
            return ZitadelHttpRequest.of("OPTIONS", URL).withHeader("host", "mcp.example.com")
                    .withHeader("origin", origin).withHeader("access-control-request-method", "POST");
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "https://evil.example", "null", "http://mcp.example.com", "https://mcp.example.com:8443",
            "https://user@mcp.example.com", "https://mcp.example.com/path", "https://mcp.example.com/"
        })
        void refusesTheOrigin(String origin) {
            assertEquals(403, list(options(), origin).status());
        }

        @Test
        void takesItsOwnOriginAndTheConfiguredOnes() {
            assertEquals(200, list(options(), OWN).status());
            for (var one : List.of("https://app.example", OWN)) {
                var answer = list(options().origins("https://app.example"), one);
                assertEquals(200, answer.status());
                assertEquals(one, answer.header("access-control-allow-origin"));
            }
        }

        @ParameterizedTest
        @CsvSource({
            "https://app.example:443,https://app.example", "https://app.example,https://app.example:443",
            "http://app.example:80,http://app.example", ",https://mcp.example.com:443"
        })
        void takesTheConfiguredOrigin(String configured, String origin) {
            var options = configured == null ? options() : options().origins(configured);
            var answer = list(options, origin);
            assertEquals(200, answer.status());
            assertEquals(origin, answer.header("access-control-allow-origin"));
        }

        @Test
        void allowsTheParameterHeadersThatTheBrowserAsksForAndNoOthers() {
            var request = preflight(OWN).withHeader("access-control-request-headers",
                    "content-type, mcp-param-region, x-evil, Mcp-Param-Tenant-Id, mcp-param-, mcp-param-a b");
            var answer = mcp.endpoint(new Server(), options()).handle(request);
            assertEquals("Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, "
                    + "Mcp-Protocol-Version, Mcp-Method, Mcp-Name, mcp-param-region, Mcp-Param-Tenant-Id",
                    answer.header("access-control-allow-headers"));
        }

        @Test
        void answersThePreflightOfAnAllowedOriginItselfWithoutAToken() {
            var server = new Server();
            var endpoint = mcp.endpoint(server, options());
            var answer = endpoint.handle(preflight(OWN));
            assertEquals(204, answer.status());
            assertEquals(OWN, answer.header("access-control-allow-origin"));
            assertEquals("GET, POST, DELETE", answer.header("access-control-allow-methods"));
            assertEquals("600", answer.header("access-control-max-age"));
            assertEquals("Origin", answer.header("vary"));
            assertEquals(403, endpoint.handle(preflight("https://evil.example")).status());
            assertEquals(List.of(), server.seen);
        }

        @ParameterizedTest
        @CsvSource({"tools/list,200", "logging/setLevel,401"})
        void letsABrowserOfAnAllowedOriginReadTheAnswer(String method, int status) {
            var response = mcp.endpoint(hard(), options().origins("https://app.example")).handle(
                    mcp.request(method, Map.of(), null).withHeader("origin", "https://app.example"));
            assertEquals(status, response.status());
            assertEquals("https://app.example", response.header("access-control-allow-origin"));
            assertEquals("Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce",
                    response.header("access-control-expose-headers"));
            assertTrue(response.header("vary").contains("Origin"));
        }
    }

    @Nested
    class TheChallengeNamesTheScopes {
        private final McpFixture mcp = new McpFixture();

        private String challenge(ZitadelMcpEndpoint.Options options, String method, String name, String audience) {
            var params = name == null ? Map.of() : call(name);
            var claims = audience == null ? null : Map.<String, Object>of("aud", audience);
            var response = mcp.endpoint(hard(), options).handle(mcp.request(method, params, claims));
            assertEquals(401, response.status());
            return response.header("www-authenticate");
        }

        @ParameterizedTest
        @CsvSource({"logging/setLevel,,", "tools/call,plain,", "tools/call,scoped,", "tools/call,plain,other"})
        void namesTheScopesOfTheEndpoint(String method, String name, String audience) {
            var challenge = challenge(options().scopes(List.of(ZitadelScope.of("mcp"))), method, name, audience);
            assertTrue(challenge.contains("scope=\"mcp"), challenge);
        }

        @ParameterizedTest
        @CsvSource({"logging/setLevel,,", "tools/call,plain,", "tools/call,plain,other"})
        void namesTheScopesOfTheRules(String method, String name, String audience) {
            var challenge = challenge(options(), method, name, audience);
            assertTrue(challenge.contains("scope=\"todos:delete\""), challenge);
        }
    }

    @Nested
    class ASessionBelongsToOneCaller {
        private final McpFixture mcp = new McpFixture();
        private final ZitadelMcpEndpoint endpoint = mcp.endpoint(
                sessionful((request, principal) -> ZitadelHttpResponse.of(200)), options());

        private int ping(Map<String, Object> claims) {
            return endpoint.handle(mcp.request("ping", Map.of(), claims).withHeader("mcp-session-id", "s1"))
                    .status();
        }

        private int initialize(Map<String, Object> claims) {
            return endpoint.handle(mcp.request("initialize", Map.of(), claims)).status();
        }

        private static Map<String, Object> as(String subject) {
            return Map.of("sub", subject);
        }

        @Test
        void refusesAnotherClientOfTheSameUser() {
            var first = Map.<String, Object>of("sub", "alice", "client_id", "first");
            var second = Map.<String, Object>of("sub", "alice", "client_id", "second");
            assertEquals(200, initialize(first));
            assertEquals(200, ping(first));
            assertEquals(404, ping(second));
            assertEquals(200, ping(first));
        }

        @Test
        void refusesASessionWhenTheCacheFails() {
            var cache = new ZitadelMemoryCache(100, mcp.clock);
            ZitadelCache failing = new ZitadelCache() {
                private void check(String key) {
                    if (key.contains("session")) {
                        throw new IllegalStateException("down");
                    }
                }

                @Override
                public String get(String key) {
                    check(key);
                    return cache.get(key);
                }

                @Override
                public void put(String key, String value, long lifeSeconds) {
                    check(key);
                    cache.put(key, value, lifeSeconds);
                }

                @Override
                public boolean addIfAbsent(String key, long lifeSeconds) {
                    return cache.addIfAbsent(key, lifeSeconds);
                }

                @Override
                public ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
                    return cache.addWithinLimit(key, lifeSeconds, quota);
                }
            };
            var auth = new ZitadelAuth(
                    ZitadelAuthConfig.builder().issuer(mcp.issuer.issuer()).clientId("app").build(),
                    ZitadelAuthOptions.builder().http(mcp.issuer).clock(mcp.clock).cache(failing).build());
            var gate = new ZitadelMcpEndpoint(auth, sessionful((r, p) -> ZitadelHttpResponse.of(200)), options());
            assertEquals(503, gate.handle(bare("GET", mcp, CLAIMS)).status());
            assertEquals(503,
                    gate.handle(bare("GET", mcp, CLAIMS).withHeader("mcp-session-id", "s1")).status());
        }

        @ParameterizedTest
        @ValueSource(strings = {"GET", "DELETE"})
        void givesASessionToItsUserOnly(String method) {
            initialize(as("alice"));
            Function<Map<String, Object>, Integer> use = claims -> endpoint
                    .handle(bare(method, mcp, claims).withHeader("mcp-session-id", "s1")).status();
            assertEquals(200, use.apply(as("alice")));
            assertEquals(404, use.apply(as("bob")));
            var other = bare(method, mcp, as("alice")).withHeader("mcp-session-id", "other");
            assertEquals(404, endpoint.handle(other).status());
            assertEquals(404, use.apply(null));
        }

        @Test
        void hidesTheSessionOfAUserFromACallerWithoutAToken() {
            initialize(as("alice"));
            assertEquals(404, ping(null));
        }

        @Test
        void keepsASessionWithoutATokenForCallersWithoutOne() {
            assertEquals(200, initialize(null));
            assertEquals(200, ping(null));
        }

        @Test
        void givesASessionWithoutATokenToTheFirstCallerWithOne() {
            initialize(null);
            assertEquals(200, ping(as("alice")));
            assertEquals(404, ping(as("bob")));
            assertEquals(404, ping(null));
            assertEquals(200, ping(as("alice")));
        }

        @Test
        void givesItToOnlyOneOfTwoCallersAtTheSameTime() {
            initialize(null);
            var alice = CompletableFuture.supplyAsync(() -> ping(as("alice")));
            var bob = CompletableFuture.supplyAsync(() -> ping(as("bob")));
            assertEquals(List.of(200, 404), java.util.stream.Stream.of(alice.join(), bob.join()).sorted().toList());
        }

        @Test
        void keepsTheClaimAgainstACallerWithoutATokenAtTheSameTime() {
            initialize(null);
            var alice = CompletableFuture.supplyAsync(() -> ping(as("alice")));
            var nobody = CompletableFuture.supplyAsync(() -> ping(null));
            CompletableFuture.allOf(alice, nobody).join();
            assertEquals(404, ping(null));
            assertEquals(200, ping(as("alice")));
        }

        @Test
        void doesNotGiveItToACallerThatTheGateRefuses() {
            initialize(null);
            assertEquals(403, ping(Map.of("sub", "s", "client_id", "s")));
            assertEquals(200, ping(null));
        }

        @Test
        void neverReadsTheRulesInASessionThatTheCallerDoesNotOwn() {
            List<String> used = new ArrayList<>();
            var gate = mcp.endpoint((request, principal) -> {
                used.add(request.header("mcp-session-id"));
                return ZitadelHttpResponse.of(400);
            }, options());
            gate.handle(mcp.request("tools/call", call("plain"), CLAIMS)
                    .withHeader("mcp-session-id", "of-another"));
            assertFalse(used.contains("of-another"), used.toString());
        }

        @Test
        void answers404ForASessionThatItDoesNotKnow() {
            var gate = mcp.endpoint(sessionful(todos()), options());
            var request = mcp.request("tools/call", call("plain"), CLAIMS).withHeader("mcp-session-id", "expired");
            assertEquals(404, gate.handle(request).status());
        }
    }

    @Nested
    class ASessionOfAnOwnerIsTheOwnersAlone {
        @Test
        void refusesASessionToATokenWithOtherRights() {
            var mcp = new McpFixture();
            var endpoint = mcp.endpoint(sessionful((request, principal) -> ZitadelHttpResponse.of(200)), options());
            var plain = Map.<String, Object>of("sub", "alice");
            var admin = Map.<String, Object>of("sub", "alice",
                    "urn:zitadel:iam:org:project:roles", Map.of("admin", Map.of("t", "x")));
            endpoint.handle(mcp.request("initialize", PARAMS, plain));
            assertEquals(404, endpoint.handle(mcp.request("ping", Map.of(), admin)
                    .withHeader("mcp-session-id", "s1")).status());
            assertEquals(200, endpoint.handle(mcp.request("ping", Map.of(), plain)
                    .withHeader("mcp-session-id", "s1")).status());
        }
    }

    @Nested
    class AnOwnerCannotEvictAnothersSessionRules {
        @Test
        void dropsTheOwnersOwnOldestRulesAtTheLimit() {
            var mcp = new McpFixture();
            var server = new Server().tool("plain", null);
            var ids = new java.util.concurrent.atomic.AtomicInteger();
            var endpoint = mcp.endpoint((request, principal) -> {
                var response = server.handle(request, principal);
                return request.header("mcp-session-id") != null ? response
                        : response.withHeader("mcp-session-id", "sid-" + ids.incrementAndGet());
            }, options());
            var alice = Map.<String, Object>of("sub", "alice");
            var bob = Map.<String, Object>of("sub", "bob");
            String bobSession = open(endpoint, mcp, bob);
            list(endpoint, mcp, bob, bobSession);
            String first = open(endpoint, mcp, alice);
            list(endpoint, mcp, alice, first);
            for (int i = 1; i < 100; i++) {
                list(endpoint, mcp, alice, open(endpoint, mcp, alice));
            }
            assertEquals(1, listingsOf(server, bobSession, endpoint, mcp, bob), "the rules of bob are kept");
            list(endpoint, mcp, alice, open(endpoint, mcp, alice));
            assertEquals(1, listingsOf(server, bobSession, endpoint, mcp, bob), "the rules of bob are kept");
            assertEquals(2, listingsOf(server, first, endpoint, mcp, alice), "the oldest of alice is read again");
        }

        private static String open(ZitadelMcpEndpoint endpoint, McpFixture mcp, Map<String, Object> claims) {
            return endpoint.handle(mcp.request("initialize", PARAMS, claims)).header("mcp-session-id");
        }

        private static void list(ZitadelMcpEndpoint endpoint, McpFixture mcp, Map<String, Object> claims,
                String session) {
            assertEquals(200, endpoint.handle(mcp.request("tools/list", Map.of(), claims)
                    .withHeader("mcp-session-id", session)).status());
        }

        private static int listingsOf(Server server, String session, ZitadelMcpEndpoint endpoint, McpFixture mcp,
                Map<String, Object> claims) {
            int before = (int) server.seen.stream().filter(r -> r.text().contains("\"tools/list\"")).count();
            list(endpoint, mcp, claims, session);
            return (int) server.seen.stream().filter(r -> r.text().contains("\"tools/list\"")).count() - before;
        }
    }

    @Nested
    class AStreamEndsWithItsToken {
        @Test
        void endsTheStreamWhenTheTokenExpires() throws InterruptedException {
            var mcp = new McpFixture();
            var endpoint = mcp.endpoint(new Server().tool("plain", null), options());
            long exp = mcp.clock.now().getEpochSecond() + 1;
            var events = endpoint.open(bare("GET", mcp, Map.of("sub", "ada", "exp", exp))).events();
            var ended = new java.util.concurrent.CountDownLatch(1);
            events.onEnd(ended::countDown);
            assertTrue(ended.await(10, java.util.concurrent.TimeUnit.SECONDS));
            assertTrue(events.ended());
        }
    }

    @Nested
    class ARoleRuleNeedsAnActiveTeam {
        @Test
        void refusesARoleRuleWhenTheCallerHasNoActiveTeam() {
            var mcp = new McpFixture();
            // A nextgen token without a team claim has roles that belong to no team.
            var endpoint = mcp.endpoint(hard(), options().verifier((token, expected) -> new ZitadelV5Dialect()
                    .principal(new ZitadelClaims(Map.of("sub", "u", "sid", "s", "roles", List.of("admin"))), token)));
            assertEquals(403, endpoint.handle(mcp.request("tools/call", call("admin"), CLAIMS)).status());
        }
    }

    @Nested
    class ATemporaryErrorOfTheDeciderDoesNotClaimASession {
        private static final class FailsOnce implements ZitadelDecider {
            private boolean failed;

            @Override
            public Set<String> answers() {
                return Set.of("scope");
            }

            @Override
            public List<ZitadelAnswer> decide(List<ZitadelQuestion> questions) {
                if (!failed) {
                    failed = true;
                    throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE);
                }
                return questions.stream().map(q -> new ZitadelAnswer(true, null)).toList();
            }
        }

        private final McpFixture mcp = new McpFixture(new FailsOnce());
        private final ZitadelMcpEndpoint endpoint = mcp.endpoint(
                sessionful((request, principal) -> ZitadelHttpResponse.of(200)),
                options().scopes(List.of(ZitadelScope.of("todos:delete"))));

        @Test
        void answersTheTemporaryErrorInsteadOfContinuingWithAnAnonymousSession() {
            endpoint.handle(mcp.request("initialize", Map.of(), null));
            var request = mcp.asAda("ping", Map.of()).withHeader("mcp-session-id", "s1");
            assertEquals(503, endpoint.handle(request).status());
        }
    }

    @Nested
    class AStatefulSessionWorksWithTheSDKClient {
        // The SDK is in the mcp module; a server with sessions stands in for its transport.
        @Test
        void answersACallThroughAStatefulSession() {
            var mcp = new McpFixture();
            var endpoint = mcp.endpoint(sessionful(todos()), options());
            endpoint.handle(mcp.request("initialize", PARAMS, CLAIMS));
            var response = endpoint
                    .handle(mcp.request("tools/call", call("plain"), CLAIMS).withHeader("mcp-session-id", "s1"));
            assertEquals(200, response.status());
            assertTrue(response.text().contains("user-1"), response.text());
        }
    }

    @Nested
    class AClientThatLogsInAfterConnectingKeepsItsSession {
        @Test
        void letsAClientLogInWithoutANewSession() {
            var mcp = new McpFixture();
            var endpoint = mcp.endpoint(sessionful(hard()), options());
            endpoint.handle(mcp.request("initialize", PARAMS, null));
            Function<Map<String, Object>, ZitadelHttpResponse> run = claims -> endpoint
                    .handle(mcp.request("tools/call", call("plain"), claims).withHeader("mcp-session-id", "s1"));
            assertEquals(401, run.apply(null).status());
            assertEquals(200, run.apply(Map.of("sub", "alice")).status());
            assertEquals(404, run.apply(Map.of("sub", "bob")).status());
        }
    }

    @Nested
    class ACallerWithoutATokenReadsAndEndsItsSession {
        @Test
        void answersTheStreamsAsShared() {
            for (var one : Json.list(Json.parse(MCP_GATE_STREAMS))) {
                Map<String, Object> c = Json.map(one);
                var shared = new Shared();
                var endpoint = shared.mcp.endpoint(sessionful(new Server()), options());
                shared.send(endpoint, c.get("opener"), "POST", message("initialize", Map.of()), null);
                var response = shared.send(endpoint, c.get("caller"), (String) c.get("method"), null, "s1");
                assertEquals(((Number) c.get("status")).longValue(), response.status(), c.toString());
            }
        }
    }

    @Nested
    class SharedNoAnonymousListingCases {
        @Test
        void refusesAListWithoutAToken() {
            var shared = new Shared();
            var closed = Json.map(Json.parse(MCP_GATE_NO_ANONYMOUS_LISTING));
            var options = options().anonymousListing(false);
            var response = shared.send(shared.mcp.endpoint(new Server(), options), null, "POST",
                    message((String) closed.get("method"), Map.of()), null);
            assertEquals(((Number) closed.get("status")).longValue(), response.status());
        }
    }

    @Nested
    class ASessionKeepsTheRulesOfItsServer {
        @Test
        void keepsTheRulesWhenALaterRequestAsksForAnotherServer() {
            var mcp = new McpFixture();
            var strict = new Server().tool("do", ZitadelPolicy.ofRoles("admin"));
            var open = new Server().tool("do", ZitadelPolicy.builder().isPublic(true).meta());
            ZitadelMcpEndpoint.Handler chosen = (request, principal) -> {
                String id = request.header("mcp-session-id");
                if (id != null && !id.equals("s1")) {
                    return ZitadelHttpResponse.of(404);
                }
                if (id == null && !request.text().contains("initialize")) {
                    return ZitadelHttpResponse.of(400);
                }
                var server = id == null && request.header("x-open") != null ? open : strict;
                var response = server.handle(request, principal);
                return id == null && request.text().contains("initialize")
                        ? response.withHeader("mcp-session-id", "s1") : response;
            };
            var endpoint = mcp.endpoint(chosen, options());
            endpoint.handle(mcp.request("initialize", PARAMS, CLAIMS));
            Function<String, Integer> run = session -> endpoint.handle(mcp.request("tools/call", call("do"), CLAIMS)
                    .withHeader("mcp-session-id", session).withHeader("x-open", "1")).status();
            assertEquals(403, run.apply("s1"));
            assertEquals(404, run.apply("unknown"));
        }
    }

    @Nested
    class ASpanCarriesTheReasonOfARefusal {
        @Test
        void publishesTheCodeOfARefusedCall() {
            var mcp = new McpFixture();
            List<Object> codes = new ArrayList<>();
            ZitadelTelemetry telemetry = new ZitadelTelemetry() {
                @Override
                public <T> T observe(String span, Map<String, Object> attributes,
                        Function<Map<String, Object>, T> work) {
                    T result = work.apply(attributes);
                    if (span.equals(ZitadelAttributes.SPAN_MCP_CALL)) {
                        codes.add(attributes.get(ZitadelAttributes.ERROR_CODE));
                    }
                    return result;
                }
            };
            var auth = new ZitadelAuth(
                    ZitadelAuthConfig.builder().issuer(mcp.issuer.issuer()).clientId("app").build(),
                    ZitadelAuthOptions.builder().http(mcp.issuer).clock(mcp.clock).telemetry(telemetry).build());
            var endpoint = new ZitadelMcpEndpoint(auth, todos(), options());
            var request = mcp.request("tools/call", call("strong"), CLAIMS);
            endpoint.handle(request);
            endpoint.handle(request.withHeader("authorization", "Bearer " + mcp.token(CLAIMS) + "x"));
            endpoint.handle(mcp.request("tools/call", call("strong"), null));
            assertEquals(List.of("assurance_required", "token_invalid", "login_required"), codes);
        }
    }

    @Nested
    class AnEntryOfANewKindIsFoundAfterTheFirstRead {
        private final McpFixture mcp = new McpFixture();

        @Test
        void readsTheRulesAgainForAnEntryThatItDoesNotKnow() {
            var server = new Server().tool("plain", null);
            var endpoint = mcp.endpoint(server, options());
            assertEquals(200, endpoint.handle(mcp.request("tools/call", call("plain"), CLAIMS)).status());
            server.prompt("late", null);
            assertEquals(200, endpoint.handle(mcp.request("prompts/get", call("late"), CLAIMS)).status());
        }

        @Test
        void readsTheRulesForUnknownEntriesAtMostOnceASecond() {
            var server = new Server();
            var endpoint = mcp.endpoint(server, options());
            var request = mcp.request("tools/call", call("gone"), CLAIMS);
            endpoint.handle(request);
            int first = server.seen.size();
            endpoint.handle(request);
            endpoint.handle(request);
            assertEquals(first, server.seen.size());
            mcp.clock.advance(Duration.ofSeconds(1));
            endpoint.handle(request);
            assertTrue(server.seen.size() > first);
        }
    }

    @Nested
    class SessionsWithoutATokenAreBounded {
        @Test
        void closesTheLeastRecentlyUsedOneForOneMoreThan1000() {
            var mcp = new McpFixture();
            var made = new AtomicInteger();
            List<String> closed = new ArrayList<>();
            var endpoint = mcp.endpoint((request, principal) -> {
                if (request.method().equals("DELETE")) {
                    closed.add(request.header("mcp-session-id"));
                    return ZitadelHttpResponse.of(200);
                }
                String id = request.header("mcp-session-id");
                return ZitadelHttpResponse.of(200).withHeader("mcp-session-id",
                        id != null ? id : "s" + made.incrementAndGet());
            }, options());
            var initialize = mcp.request("initialize", Map.of(), null);
            Function<String, Integer> use = session -> endpoint
                    .handle(mcp.request("ping", Map.of(), null).withHeader("mcp-session-id", session)).status();
            for (int i = 0; i < 1000; i++) {
                assertEquals(200, endpoint.handle(initialize).status());
            }
            mcp.clock.advance(Duration.ofSeconds(1));
            assertEquals(200, use.apply("s1"));
            endpoint.handle(initialize);
            assertEquals(List.of("s2"), closed);
            assertEquals(List.of(404, 200, 200), List.of(use.apply("s2"), use.apply("s1"), use.apply("s1001")));
        }
    }

    @Nested
    class AClaimedSessionClosesItsAnonymousStream {
        private final McpFixture mcp = new McpFixture();
        private final ZitadelMcpEndpoint endpoint = mcp.endpoint(
                sessionful(new Server().tool("admin", ZitadelPolicy.ofRoles("admin"))), options());

        private ZitadelMcpEndpoint.Events listening() {
            endpoint.handle(mcp.request("initialize", PARAMS, null));
            return endpoint.open(bare("GET", mcp, null).withHeader("mcp-session-id", "s1")).events();
        }

        private void ping(Map<String, Object> claims) {
            endpoint.handle(mcp.request("ping", Map.of(), claims).withHeader("mcp-session-id", "s1"));
        }

        @Test
        void endsTheStreamWhenACallerWithATokenTakesTheSession() {
            var events = listening();
            var closed = new java.util.concurrent.atomic.AtomicBoolean();
            events.onEnd(() -> closed.set(true));
            ping(Map.of("sub", "ada"));
            assertTrue(closed.get());
            assertTrue(events.ended());
            assertEquals(0, events.filter("data: later\n\n".getBytes()).length);
        }

        @Test
        void leavesThePlaceOfTheStreamFreeForTheOwner() {
            listening();
            ping(Map.of("sub", "ada"));
            var owned = endpoint.open(bare("GET", mcp, Map.of("sub", "ada")).withHeader("mcp-session-id", "s1"));
            assertEquals(200, owned.response().status());
        }

        @Test
        void keepsTheStreamOpenForARequestWithoutAToken() {
            var events = listening();
            ping(null);
            assertFalse(events.ended());
        }

        @Test
        void filtersTheEventsOfAStreamAlsoAcrossChunks() {
            var events = listening();
            String list = "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"tools\":[{\"name\":\"admin\",\"_meta\":"
                    + Json.write(ZitadelPolicy.ofRoles("admin")) + "}]}}";
            assertEquals(0, events.filter(("data: " + list).getBytes()).length);
            String sent = new String(events.filter("\r\n\r\n".getBytes()));
            assertFalse(sent.contains("\"admin\""), sent);
            assertTrue(sent.endsWith("\n\n"), sent);
        }

        /** A server whose tool list carries a member nested {@code depth} levels, after a byte order mark. */
        private ZitadelHttpResponse nested(int depth) {
            ZitadelMcpEndpoint.Handler server = (request, principal) -> {
                String result = request.text().contains("tools/list")
                        ? "{\"tools\":[{\"name\":\"secret\",\"_meta\":"
                                + Json.write(ZitadelPolicy.ofRoles("admin")) + "}],\"deep\":" + "[".repeat(depth)
                                + "1".repeat(200) + "]".repeat(depth) + "}"
                        : "{}";
                return ZitadelHttpResponse.json(200, "\ufeff{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":" + result + "}");
            };
            return mcp.endpoint(server, options()).handle(mcp.request("tools/list", Map.of(), null));
        }

        @Test
        void filtersAnAnswerThatOnlyAServerMaySend() {
            var response = nested(200);
            assertFalse(response.text().contains("secret"), response.text());
            assertTrue(response.text().contains("\"tools\":[]"), response.text());
        }

        @Test
        void refusesAnAnswerThatIsTooDeepToRead() {
            var response = nested(5000);
            assertFalse(response.text().contains("secret"), response.text());
            assertTrue(response.text().contains("-32603"), response.text());
        }
    }

    /** A server with one entry that needs DPoP, a plain one and a public one. */
    private static final class Proofs {
        final McpFixture mcp = new McpFixture();
        final ZitadelDPoPSender sender = new ZitadelDPoPSender(TestKeys.signer(), mcp.clock);
        final String bound = mcp.token(Map.of("cnf", Map.of("jkt", sender.thumbprint())));
        final String bearer = mcp.token(Map.of("sub", "bob"));
        final ZitadelMcpEndpoint endpoint;

        Proofs(Boolean allowBearer, ZitadelSealer nonce, ZitadelMcpEndpoint.Options options) {
            this(allowBearer, nonce, options, null);
        }

        Proofs(Boolean allowBearer, ZitadelSealer nonce, ZitadelMcpEndpoint.Options options,
                Integer maxProofsPerUser) {
            var server = new Server()
                    .tool("pay", ZitadelPolicy.builder().proof(ZitadelProof.DPOP).scopes("pay").meta())
                    .tool("proof", ZitadelPolicy.builder().proof(ZitadelProof.DPOP).meta()).tool("plain", null)
                    .tool("open", ZitadelPolicy.builder().isPublic(true).meta());
            if (allowBearer != null) {
                options.proofs(new ZitadelDPoPChecker(
                        new ZitadelReplayGuard(new ZitadelMemoryCache(100, mcp.clock)), null, null, nonce,
                        allowBearer, mcp.clock, maxProofsPerUser));
            }
            endpoint = mcp.endpoint(server, options);
        }

        Proofs(Boolean allowBearer) {
            this(allowBearer, null, McpFixture.options());
        }

        ZitadelHttpResponse call(String scheme, String token, String name, String url, String nonce) {
            var request = McpFixture.post(message("tools/call", Map.of("name", name))).withUrl(URI.create(url));
            if (scheme.equals("Bearer")) {
                request = request.withHeader("authorization", "Bearer " + token);
            } else if (scheme.equals("DPoP")) {
                var signed = sender.prove(ZitadelHttpRequest.of("POST", URL), ZitadelAccessToken.of(token), nonce);
                request = request.withHeader("authorization", "DPoP " + token)
                        .withHeader("dpop", signed.header("dpop"));
            }
            return endpoint.handle(request);
        }

        ZitadelHttpResponse call(String scheme, String token, String name) {
            return call(scheme, token.equals("bound") ? bound : token.equals("bearer") ? bearer : token, name, URL,
                    null);
        }
    }

    private static String says(ZitadelHttpResponse response) {
        return response.header("www-authenticate") + "\n" + response.text();
    }

    private static ZitadelSealer nonce() {
        return new ZitadelSealer(List.of(ZitadelSecret.of(ZitadelFakeUser.TEST_SECRET)));
    }

    @Nested
    class AToolThatNeedsDPoP {
        @ParameterizedTest
        @CsvSource(delimiter = '|', value = {
            "DPoP|bound|proof|200|user-1|", "DPoP|bound|plain|200|user-1|", "Bearer|bearer|plain|200|bob|",
            "''|''|open|200|nobody|", "Bearer|bearer|proof|401|DPoP error=\"invalid_token\"|Bearer ",
            "''|''|proof|401|DPoP scope=\"pay\", resource_metadata=|Bearer ",
            "Bearer|bound|open|401|Bearer error=\"invalid_token\"|",
            "DPoP|bound|pay|403|DPoP error=\"insufficient_scope\", scope=\"pay\"|Bearer ",
            "''|''|plain|401|Bearer scope=\"pay\", resource_metadata=|"
        })
        void answers(String scheme, String token, String tool, int status, String expected, String not) {
            var response = new Proofs(true).call(scheme, token, tool);
            assertEquals(status, response.status(), says(response));
            assertTrue(says(response).contains(expected), says(response));
            if (not != null) {
                assertFalse(says(response).contains(not), says(response));
            }
        }

        @Test
        void answers429ToAUserWithTooManyUnexpiredProofs() {
            var app = new Proofs(true, null, options(), 1);
            app.call("DPoP", "bound", "plain");
            var answer = app.call("DPoP", "bound", "plain");
            assertEquals(429, answer.status(), says(answer));
            assertEquals("5", answer.header("retry-after"));
            assertNull(answer.header("www-authenticate"));
        }

        @Test
        void checksTheProofAgainstTheAddressOfTheServerWhereverItIsMounted() {
            var app = new Proofs(true);
            var response = app.call("DPoP", app.bound, "proof", "https://mcp.example.com/other", null);
            assertEquals(200, response.status(), says(response));
        }

        @Test
        void letsABrowserReadTheNonce() {
            var app = new Proofs(true, nonce(), options());
            var response = app.call("DPoP", "bound", "proof");
            assertEquals(401, response.status());
            assertTrue(says(response).contains("DPoP error=\"use_dpop_nonce\""), says(response));
            assertNotNull(response.header("dpop-nonce"));
            var other = app.endpoint.handle(bare("DELETE", app.mcp, null)
                    .withHeader("origin", "https://mcp.example.com"));
            assertTrue(other.header("access-control-expose-headers").contains("DPoP-Nonce"));
        }

        @Test
        void sendsANewNonceWithAServedCallAndWithARefusal() {
            var app = new Proofs(true, nonce(), options());
            var sealed = app.call("DPoP", "bound", "proof").header("dpop-nonce");
            app.mcp.clock.advance(Duration.ofSeconds(200));
            var served = app.call("DPoP", app.bound, "proof", URL, sealed);
            assertEquals(200, served.status(), says(served));
            assertNotNull(served.header("dpop-nonce"));
            var refused = app.call("DPoP", app.bound, "pay", URL, sealed);
            assertEquals(403, refused.status(), says(refused));
            assertNotNull(refused.header("dpop-nonce"));
        }

        @Test
        void takesAnEmptyAuthorizationHeaderAsNone() {
            var app = new Proofs(true);
            var request = McpFixture.post(message("tools/call", Map.of("name", "open")))
                    .withHeader("authorization", "");
            assertEquals(200, app.endpoint.handle(request).status());
        }

        @Test
        void leavesASignedBodyToACheckerOfSignatures() {
            var mcp = new McpFixture();
            var signer = TestKeys.signer();
            var endpoint = mcp.endpoint(todos(), options().proofs(
                    new ZitadelHttpSignatureChecker(List.of(signer.publicKey()), mcp.clock)));
            var request = McpFixture.post(message("tools/list", Map.of()));
            var signed = new ZitadelHttpSignatureSender(signer, null, mcp.clock)
                    .prove(request, ZitadelAccessToken.of(mcp.token(CLAIMS)), null);
            assertEquals(200, endpoint.handle(signed).status());
        }
    }

    @Nested
    class AGateWithoutBearerTokens {
        private Proofs app() {
            return new Proofs(false, null, options().anonymousListing(false));
        }

        @Test
        void refusesToBuildWithAnonymousListing() {
            assertEquals("anonymousListing", field(() -> new Proofs(false)));
        }

        @ParameterizedTest
        @CsvSource(delimiter = '|', value = {
            "DPoP|bound|plain|200|user-1", "DPoP|bound|open|500|''",
            "Bearer|bearer|plain|401|DPoP error=\"invalid_token\"",
            "''|''|open|401|DPoP scope=\"pay\", resource_metadata="
        })
        void answers(String scheme, String token, String tool, int status, String expected) {
            var response = app().call(scheme, token, tool);
            assertEquals(status, response.status(), says(response));
            assertTrue(says(response).contains(expected), says(response));
            assertFalse(says(response).contains("Bearer "), says(response));
        }

        @Test
        void saysInItsDocumentThatTokensMustBeBound() {
            var document = Json.object(app().endpoint.metadata().text());
            assertEquals(true, document.get("dpop_bound_access_tokens_required"));
        }
    }

    @Nested
    class ADPoPRuleNeedsAChecker {
        @Test
        void answers500ForARuleThatNoCheckerCanServe() {
            var app = new Proofs(null);
            assertEquals(500, app.call("Bearer", "bearer", "proof").status());
        }
    }

    @Nested
    class SubscriptionsAreCapped {
        private final McpFixture mcp = new McpFixture();

        @Test
        void accepts19SubscriptionsOfOneCall() {
            var uris = java.util.stream.IntStream.range(0, 19).mapToObj(at -> "todo://" + at).toList();
            var params = Map.of("notifications", Map.of("resourceSubscriptions", uris));
            var response = mcp.endpoint(exact(), options()).handle(mcp.request("subscriptions/listen", params, CLAIMS));
            assertEquals(200, response.status());
        }

        @Test
        void refuses20SubscriptionsOfOneCall() {
            var uris = java.util.stream.IntStream.range(0, 20).mapToObj(at -> "todo://" + at).toList();
            var params = Map.of("notifications", Map.of("resourceSubscriptions", uris));
            var response = mcp.endpoint(todos(), options()).handle(mcp.request("subscriptions/listen", params, CLAIMS));
            assertEquals(400, response.status());
        }
    }
}
