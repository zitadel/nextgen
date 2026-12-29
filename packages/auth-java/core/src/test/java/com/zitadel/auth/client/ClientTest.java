package com.zitadel.auth.client;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelIssuer;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.io.ByteArrayInputStream;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Deque;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.BiConsumer;
import java.util.function.Supplier;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class ClientTest {
    private static final String ADDRESSES_PRIVATE =
            "[\"0.0.0.0\",\"0.1.2.3\",\"10.0.0.1\",\"100.64.0.1\",\"100.100.100.200\",\"127.0.0.1\",\"169.254.169" +
            ".254\",\"172.16.0.1\",\"192.0.0.192\",\"192.0.2.1\",\"192.88.99.1\",\"192.168.1.1\",\"198.18.0.1\"," +
            "\"198.19.255.1\",\"198.51.100.1\",\"203.0.113.1\",\"224.0.0.1\",\"240.0.0.1\",\"255.255.255.255\",\"" +
            "::\",\"::1\",\"::127.0.0.1\",\"::ffff:127.0.0.1\",\"64:ff9b::a9fe:a9fe\",\"64:ff9b:1::a00:1\",\"100:" +
            ":1\",\"2001::1\",\"2001:db8::1\",\"2002:7f00:1::\",\"3fff::1\",\"fc00::1\",\"fd00::1\",\"fe80::1\"," +
            "\"fec0::1\",\"ff02::1\"]";
    private static final String ADDRESSES_PUBLIC =
            "[\"1.1.1.1\",\"8.8.8.8\",\"100.128.0.1\",\"193.0.0.1\",\"2001:4860:4860::8888\",\"2606:4700:4700::11" +
            "11\"]";
    private static final String APP_CLIENT_CASES =
            "[{\"name\":\"the listed origin\",\"listed\":[\"https://mcp.example.com\"],\"server\":\"https://mcp.e" +
            "xample.com/mcp\",\"used\":true},{\"name\":\"a trailing slash\",\"listed\":[\"https://mcp.example.com" +
            "/\"],\"server\":\"https://mcp.example.com/mcp\",\"used\":true},{\"name\":\"the default port\",\"list" +
            "ed\":[\"https://mcp.example.com:443\"],\"server\":\"https://mcp.example.com/mcp\",\"used\":true},{\"" +
            "name\":\"another letter case\",\"listed\":[\"https://MCP.example.com\"],\"server\":\"https://mcp.exa" +
            "mple.com/mcp\",\"used\":true},{\"name\":\"a local server\",\"listed\":[\"http://localhost:3000\"],\"" +
            "server\":\"http://localhost:3000/mcp\",\"used\":true},{\"name\":\"an empty list\",\"listed\":[],\"se" +
            "rver\":\"https://mcp.example.com/mcp\",\"used\":false},{\"name\":\"another host\",\"listed\":[\"http" +
            "s://mcp.example.com\"],\"server\":\"https://other.example.com/mcp\",\"used\":false},{\"name\":\"a su" +
            "bdomain\",\"listed\":[\"https://example.com\"],\"server\":\"https://mcp.example.com/mcp\",\"used\":f" +
            "alse},{\"name\":\"a longer host\",\"listed\":[\"https://mcp.example.com\"],\"server\":\"https://mcp." +
            "example.com.other.test/mcp\",\"used\":false},{\"name\":\"another port\",\"listed\":[\"https://mcp.ex" +
            "ample.com\"],\"server\":\"https://mcp.example.com:8443/mcp\",\"used\":false},{\"name\":\"another sch" +
            "eme\",\"listed\":[\"https://localhost:3000\"],\"server\":\"http://localhost:3000/mcp\",\"used\":fals" +
            "e}]";

    private static final String SERVER = "https://mcp.example.com/mcp";
    private static final String METADATA = "https://mcp.example.com/.well-known/oauth-protected-resource/mcp";

    // A protected MCP server, its login server and a client of the application.
    private static final class World {
        final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
        final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://issuer.example.com", clock);
        final Deque<Supplier<ZitadelHttpResponse>> answers = new ArrayDeque<>();
        final List<ZitadelHttpRequest> sent = new ArrayList<>();
        final List<ZitadelHttpRequest> tokens = new ArrayList<>();
        final Map<String, String> stored = new LinkedHashMap<>();
        final List<String> puts = new ArrayList<>();
        final ZitadelMemoryTokenStore store = new ZitadelMemoryTokenStore(clock);
        String published = SERVER;
        List<Object> offered = List.of("a");
        List<String> challengeMethods = List.of("S256");
        List<String> privateHosts = List.of("mcp.example.com", "issuer.example.com");
        final ZitadelMcpClient.Options options = new ZitadelMcpClient.Options()
                .appClientServers("https://mcp.example.com");
        ZitadelAuth auth;

        ZitadelMcpClient client() {
            auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app")
                    .redirectUrl("https://app.example.com/auth/callback").secrets(ZitadelFakeUser.TEST_SECRET)
                    .lifetime(3600, 86_400).build(),
                    ZitadelAuthOptions.builder().http(transport()).clock(clock).allowedPrivateHosts(privateHosts)
                            .build());
            ZitadelTokenStore recording = new ZitadelTokenStore() {
                @Override
                public String get(String key) {
                    return store.get(key);
                }

                @Override
                public void put(String key, String value, long lifeSeconds) {
                    stored.put(key, value);
                    puts.add(value);
                    store.put(key, value, lifeSeconds);
                }

                @Override
                public String take(String key) {
                    return store.take(key);
                }
            };
            return new ZitadelMcpClient(auth, options.store(recording));
        }

        private ZitadelHttpClient transport() {
            return new ZitadelHttpClient() {
                @Override
                public ZitadelHttpResponse send(ZitadelHttpRequest request, Duration timeout) throws IOException {
                    return answer(request, timeout);
                }

                @Override
                public ZitadelHttpResponse stream(ZitadelHttpRequest request, Duration timeout,
                        BiConsumer<ZitadelHttpResponse, InputStream> reader) throws IOException {
                    var found = answer(request, timeout);
                    if (found.status() == 200) {
                        reader.accept(found, new ByteArrayInputStream(found.body()));
                    }
                    return found;
                }
            };
        }

        private ZitadelHttpResponse answer(ZitadelHttpRequest request, Duration timeout) throws IOException {
            URI url = request.url();
            if (url.toString().equals(METADATA)) {
                return ZitadelHttpResponse.json(200, Json.write(Map.of("resource", published,
                        "authorization_servers", List.of(issuer.issuer()), "scopes_supported", offered)));
            }
            if (url.getHost().equals("mcp.example.com")) {
                sent.add(request);
                if (request.header("authorization") == null) {
                    return ZitadelHttpResponse.of(401)
                            .withHeader("www-authenticate", "Bearer resource_metadata=\"" + METADATA + "\"");
                }
                return answers.isEmpty() ? ZitadelHttpResponse.of(200, "ok") : answers.poll().get();
            }
            if (url.getPath().equals("/.well-known/oauth-authorization-server")) {
                return ZitadelHttpResponse.json(200, Json.write(Map.of("issuer", issuer.issuer(),
                        "authorization_endpoint", issuer.issuer() + "/authorize", "token_endpoint",
                        issuer.issuer() + "/token", "code_challenge_methods_supported", challengeMethods,
                        "scopes_supported", List.of("offline_access"))));
            }
            if (url.getPath().equals("/token")) {
                tokens.add(request);
            }
            return issuer.send(request, timeout);
        }

        List<String> grants() {
            return tokens.stream().map(one -> Params.parse(one.text()).get("grant_type")).toList();
        }

        Map<String, Object> open(String sealed) {
            var sealer = new ZitadelSealer(List.of(ZitadelSecret.of(ZitadelFakeUser.TEST_SECRET)));
            return Json.object(sealer.open("mcp-client", sealed));
        }

        ZitadelHttpClient login(ZitadelMcpClient client) {
            var url = loginUrl(() -> client.connect(ZitadelResourceUrl.of(SERVER), "ada"));
            client.finish(callback(url, "code=c"), "ada");
            return client.connect(ZitadelResourceUrl.of(SERVER), "ada");
        }
    }

    private interface Work {
        void run() throws Exception;
    }

    private static ZitadelErrorCode refused(Work work) {
        return assertThrows(ZitadelAuthException.class, work::run).code();
    }

    private static URI loginUrl(Work work) {
        var error = assertThrows(ZitadelAuthException.class, work::run);
        assertEquals(ZitadelErrorCode.LOGIN_REQUIRED, error.code());
        return error.loginUrl();
    }

    private static String query(URI url, String name) {
        return Params.parse(url.getRawQuery()).get(name);
    }

    private static ZitadelHttpRequest callback(URI loginUrl, String query) {
        return ZitadelHttpRequest.get("https://app.example.com/auth/callback?" + query + "&state="
                + query(loginUrl, "state"));
    }

    private static ZitadelHttpResponse get(ZitadelHttpClient fetch, String url) throws IOException {
        return fetch.send(ZitadelHttpRequest.get(url), Duration.ofSeconds(5));
    }

    private static Supplier<ZitadelHttpResponse> refusal(int status, String challenge) {
        return () -> ZitadelHttpResponse.of(status).withHeader("www-authenticate", challenge);
    }

    private static final String SCOPE_REFUSAL = "Bearer error=\"insufficient_scope\", scope=\"a b\"";

    @Test
    void theTransportOfTheApplicationGetsTheCheckedAddress() {
        var seen = new ArrayList<String>();
        ZitadelHttpClient http = (request, timeout) -> {
            seen.add(request.pinnedAddress());
            return ZitadelHttpResponse.of(404);
        };
        var clock = new ZitadelFixedClock(1_800_000_000L);
        var auth = new ZitadelAuth(
                ZitadelAuthConfig.builder().issuer("https://issuer.example.com").clientId("app")
                        .redirectUrl("https://app.example.com/auth/callback")
                        .secrets(ZitadelFakeUser.TEST_SECRET).lifetime(3600, 86400).build(),
                ZitadelAuthOptions.builder().http(http).clock(clock).build());
        var client = new ZitadelMcpClient(auth, new ZitadelMcpClient.Options());
        assertThrows(ZitadelAuthException.class,
                () -> client.connect(ZitadelResourceUrl.of("https://93.184.216.34/mcp"), "ada"));
        assertEquals("93.184.216.34", seen.get(0));
    }

    private static ZitadelMcpClient client(List<String> privateHosts, String server, String... listed) {
        String issuer = "https://zitadel.example.com";
        ZitadelHttpClient http = (request, timeout) -> {
            String url = request.url().toString();
            if (url.startsWith(issuer + "/")) {
                return ZitadelHttpResponse.json(200, Json.write(Map.of("issuer", issuer, "authorization_endpoint",
                        issuer + "/authorize", "token_endpoint", issuer + "/token", "jwks_uri", issuer + "/keys",
                        "code_challenge_methods_supported", List.of("S256"))));
            }
            if (url.contains("/.well-known/oauth-protected-resource")) {
                return ZitadelHttpResponse.json(200, Json.write(Map.of("resource", server,
                        "authorization_servers", List.of(issuer))));
            }
            return ZitadelHttpResponse.of(401);
        };
        ZitadelAuth auth = new ZitadelAuth(
                ZitadelAuthConfig.builder().issuer(issuer).clientId("app").clientSecret("test-only")
                        .redirectUrl("https://app.example.com/auth/callback")
                        .secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86400).build(),
                ZitadelAuthOptions.builder().http(http).allowedPrivateHosts(privateHosts).build());
        return new ZitadelMcpClient(auth, new ZitadelMcpClient.Options().appClientServers(listed));
    }

    @Nested
    class ConnectLogsInAndCallsTheServer {
        private final World world = new World();
        private final ZitadelResourceUrl server = ZitadelResourceUrl.of(SERVER);

        @Test
        void asksForALoginWithPKCEResourceAndTheScopesOfTheServer() {
            var client = world.client();
            var url = loginUrl(() -> client.connect(server, "ada"));
            assertEquals(SERVER, query(url, "resource"));
            assertEquals("S256", query(url, "code_challenge_method"));
            assertEquals("a offline_access", query(url, "scope"));
            assertEquals("app", query(url, "client_id"));
        }

        @Test
        void sendsTheTokenOfTheOwnerAfterTheLogin() throws IOException {
            var fetch = world.login(world.client());
            assertEquals("ok", get(fetch, SERVER).text());
            assertTrue(world.sent.get(world.sent.size() - 1).header("authorization").startsWith("Bearer "));
            assertEquals(SERVER, Params.parse(world.tokens.get(0).text()).get("resource"));
        }

        @Test
        void completesALoginOnceAndOnlyForItsOwner() {
            var client = world.client();
            var url = loginUrl(() -> client.connect(server, "ada"));
            assertEquals(ZitadelErrorCode.CALLBACK_INVALID,
                    refused(() -> client.finish(callback(url, "code=c"), "eve")));
            assertEquals(ZitadelErrorCode.CALLBACK_INVALID,
                    refused(() -> client.finish(callback(url, "code=c"), "ada")));
        }

        @Test
        void refusesAnAnswerOfAnotherIssuer() {
            var client = world.client();
            var url = loginUrl(() -> client.connect(server, "ada"));
            assertEquals(ZitadelErrorCode.ISSUER_MISMATCH,
                    refused(() -> client.finish(callback(url, "code=c&iss=https://evil.example"), "ada")));
        }

        @Test
        void haveTheFormAndTheKeysThatAllLibrariesShare() {
            world.login(world.client());
            world.stored.keySet().forEach(key -> assertTrue(key.matches("zitadel:mcp:[0-9a-f]{64}"), key));
            var attempt = world.open(world.puts.get(0));
            var grant = world.open(world.puts.get(1));
            for (var record : List.of(attempt, grant)) {
                assertEquals("ada", record.get("owner"));
                assertEquals(SERVER, record.get("server"));
                assertEquals(world.issuer.issuer(), record.get("issuer"));
            }
            assertNotNull(attempt.get("verifier"));
            assertEquals("app", grant.get("clientId"));
            assertNotNull(grant.get("access"));
            assertNotNull(grant.get("expires"));
            assertFalse(grant.containsKey("verifier"));
        }

        @Test
        void sendsATokenOfTheClientCredentialsGrant() throws IOException {
            var call = world.client().connectService(server);
            assertEquals(200, get(call, SERVER).status());
            assertEquals(List.of("client_credentials"), world.grants());
            assertTrue(world.sent.get(world.sent.size() - 1).header("authorization").startsWith("Bearer "));
        }

        @ParameterizedTest
        @CsvSource({"default,a b c", "listed,b team:t", "empty,''"})
        void takesTheScopesOfTheServer(String accepted, String expected) throws IOException {
            world.offered = List.of("a b", "urn:zitadel:iam:org:project:id:x:aud", "URN:Zitadel:x", "team:t",
                    "c IdP:g", 7);
            if (!accepted.equals("default")) {
                world.options.serverScopes(accepted.equals("empty") ? List.of()
                        : List.of(ZitadelScope.of("b"), ZitadelScope.of("team:t")));
            }
            var client = world.client();
            var url = loginUrl(() -> client.connect(server, "ada"));
            assertEquals((expected + " offline_access").strip(), query(url, "scope"));
            get(client.connectService(server), SERVER);
            String granted = Params.parse(world.tokens.get(0).text()).get("scope");
            assertEquals(expected, granted == null ? "" : granted);
        }
    }

    @Nested
    class TheTokenStaysBelowTheServerAddress {
        private final World world = new World();

        @ParameterizedTest
        @ValueSource(strings = {"https://evil.example/mcp", "https://mcp.example.com/mcpx"})
        void neverSendsTheTokenElsewhere(String address) {
            var fetch = world.login(world.client());
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, refused(() -> get(fetch, address)));
        }

        @ParameterizedTest
        @ValueSource(strings = {"..%2fadmin", "%2e%2e%2fadmin", "..%5Cadmin", "a%2Fb"})
        void neverSendsTheTokenToTheEncodedPath(String path) {
            var fetch = world.login(world.client());
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, refused(() -> get(fetch, SERVER + "/" + path)));
        }

        @Test
        void takesAServerThatPublishesItsAddressWithTheDefaultPort() {
            world.published = "https://mcp.example.com:443/mcp";
            var client = world.client();
            assertNotNull(loginUrl(() -> client.connect(ZitadelResourceUrl.of(SERVER), "ada")));
        }

        @ParameterizedTest
        @ValueSource(strings = {"https://mcp.example.com:8443/mcp", "not an address"})
        void refusesAServerThatPublishesTheAddress(String published) {
            world.published = published;
            var client = world.client();
            assertEquals(ZitadelErrorCode.SERVER_REFUSED,
                    refused(() -> client.connect(ZitadelResourceUrl.of(SERVER), "ada")));
        }

        @Test
        void sendsTheTokenToNoOtherAddress() {
            var call = world.client().connectService(ZitadelResourceUrl.of(SERVER));
            assertEquals(ZitadelErrorCode.CONFIG_INVALID,
                    refused(() -> get(call, "https://other.example.com/")));
        }
    }

    @Nested
    class RenewalAndStepUps {
        private final World world = new World();

        @Test
        void renewsBeforeExpiryAndAfterInvalidToken() throws IOException {
            var fetch = world.login(world.client());
            world.clock.advance(Duration.ofSeconds(280));
            get(fetch, SERVER);
            world.answers.add(refusal(401, "Bearer error=\"invalid_token\""));
            assertEquals("ok", get(fetch, SERVER).text());
            assertEquals(2, world.grants().stream().filter("refresh_token"::equals).count());
        }

        @Test
        void startsANewLoginWithTheLargerScopeAtMostTwice() {
            var fetch = world.login(world.client());
            for (int i = 0; i < 3; i++) {
                world.answers.add(refusal(403, SCOPE_REFUSAL));
            }
            assertEquals("a offline_access b", query(loginUrl(() -> get(fetch, SERVER)), "scope"));
            loginUrl(() -> get(fetch, SERVER));
            assertEquals(ZitadelErrorCode.PERMISSION_MISSING, refused(() -> get(fetch, SERVER)));
        }

        @Test
        void keepsATokenThatWasRenewedWhileACallWasRunning() throws IOException {
            var fetch = world.login(world.client());
            world.answers.add(refusal(403, SCOPE_REFUSAL));
            loginUrl(() -> get(fetch, SERVER));
            // The slow call: another one renews the token before its answer arrives.
            world.answers.add(() -> {
                world.clock.advance(Duration.ofSeconds(3600));
                try {
                    get(fetch, SERVER);
                } catch (IOException e) {
                    throw new java.io.UncheckedIOException(e);
                }
                return ZitadelHttpResponse.of(200, "ok");
            });
            get(fetch, SERVER);
            var saved = world.open(world.puts.get(world.puts.size() - 1));
            var renewals = world.tokens.stream().map(one -> Params.parse(one.text()))
                    .filter(one -> "refresh_token".equals(one.get("grant_type"))).toList();
            assertEquals(1, renewals.size());
            assertNull(saved.get("stepUps"));
            assertNotEquals(renewals.get(0).get("refresh_token"), saved.get("refresh"));
        }

        @Test
        void carriesTheTokenOnAStreamAndRenewsItAfterInvalidToken() throws IOException {
            var fetch = world.login(world.client());
            world.answers.add(refusal(401, "Bearer error=\"invalid_token\""));
            var read = new ByteArrayOutputStream();
            fetch.stream(ZitadelHttpRequest.get(SERVER), Duration.ofSeconds(5), (head, body) -> {
                try {
                    body.transferTo(read);
                } catch (IOException e) {
                    throw new UncheckedIOException(e);
                }
            });
            assertEquals("ok", read.toString(StandardCharsets.UTF_8));
            assertNotNull(world.sent.get(world.sent.size() - 1).header("authorization"));
            assertEquals(1, world.grants().stream().filter("refresh_token"::equals).count());
        }

        @Test
        void getsANewTokenOnceForInvalidToken() throws IOException {
            var call = world.client().connectService(ZitadelResourceUrl.of(SERVER));
            world.answers.add(refusal(401, "Bearer error=\"invalid_token\""));
            assertEquals(200, get(call, SERVER).status());
            assertEquals(2, world.tokens.size());
        }

        @Test
        void givesPermissionMissingBecauseAJobCannotLogInAgain() {
            var call = world.client().connectService(ZitadelResourceUrl.of(SERVER));
            world.answers.add(refusal(403, "Bearer error=\"insufficient_scope\""));
            assertEquals(ZitadelErrorCode.PERMISSION_MISSING, refused(() -> get(call, SERVER)));
        }

        @Test
        void dropsAReservedScopeOfAChallenge() {
            var fetch = world.login(world.client());
            world.answers.add(refusal(403,
                    "Bearer error=\"insufficient_scope\", scope=\"a urn:zitadel:x b\""));
            assertEquals("a offline_access b", query(loginUrl(() -> get(fetch, SERVER)), "scope"));
        }
    }

    @Nested
    class ConnectRefusesPrivateAndPlainAddresses {
        private final World world = new World();

        @ParameterizedTest
        @CsvSource({
            "no allowed issuer,issuer_not_allowed", "no PKCE,server_refused", "a loopback address,server_refused"
        })
        void failsWithTheOptionAndTheExtraByTheCode(String flaw, String code) {
            String target = SERVER;
            switch (flaw) {
                case "no allowed issuer" -> world.options.allowedIssuers(List.of());
                case "no PKCE" -> world.challengeMethods = List.of();
                default -> {
                    world.privateHosts = List.of();
                    target = flaw.startsWith("a loopback") ? "https://127.0.0.1/mcp" : "https://nowhere.invalid/mcp";
                }
            }
            var client = world.client();
            var address = ZitadelResourceUrl.of(target);
            assertEquals(code, refused(() -> client.connect(address, "ada")).wire());
        }

        @Test
        void refusesANameThatDoesNotResolve() {
            world.privateHosts = List.of();
            var client = world.client();
            var address = ZitadelResourceUrl.of("https://nowhere.invalid/mcp");
            assertEquals(ZitadelErrorCode.SERVER_REFUSED, refused(() -> client.connect(address, "ada")));
        }

        @ParameterizedTest
        @ValueSource(strings = {"registrations", "redirectUrl"})
        void refusesToStartWithTheOption(String field) {
            if (field.equals("registrations")) {
                world.options.registrations();
            } else {
                world.options.redirectUrl("http://app.example.com/cb");
            }
            var error = assertThrows(ZitadelAuthException.class, world::client);
            assertEquals(field, error.field());
        }

        @Test
        void refusesTheSharedPrivateAddresses() {
            for (var one : Json.list(Json.parse(ADDRESSES_PRIVATE))) {
                String address = (String) one;
                assertTrue(Address.isPrivate(address), address);
            }
            for (var one : Json.list(Json.parse(ADDRESSES_PUBLIC))) {
                String address = (String) one;
                assertFalse(Address.isPrivate(address), address);
            }
        }

        @Test
        void needsSecretsForAStoreOfTheApplication() {
            ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer("https://zitadel.example.com")
                    .clientId("app").build(), ZitadelAuthOptions.builder().build());
            ZitadelTokenStore shared = (ZitadelTokenStore) java.lang.reflect.Proxy.newProxyInstance(
                    ZitadelTokenStore.class.getClassLoader(), new Class<?>[] {ZitadelTokenStore.class},
                    (proxy, method, arguments) -> null);
            var error = assertThrows(ZitadelAuthException.class,
                    () -> new ZitadelMcpClient(auth, new ZitadelMcpClient.Options().redirectUrl("https://app.example.com/callback")
                            .store(shared)));
            assertEquals("secrets", error.field());
            assertDoesNotThrow(() -> new ZitadelMcpClient(auth,
                    new ZitadelMcpClient.Options()
                    .redirectUrl("https://app.example.com/callback")
                    .store(new ZitadelMemoryTokenStore(auth.services().clock()))));
        }

        @Test
        void refusesARedirectAddressWithAFragment() {
            var world = new World();
            world.options.redirectUrl("https://app.example.com/auth/callback#part");
            var error = assertThrows(ZitadelAuthException.class, world::client);
            assertEquals("redirectUrl", error.field());
        }

        @Test
        void warnsAboutAStoreThatOnlyThisProcessHas() {
            var seen = new java.util.ArrayList<String>();
            var logger = java.util.logging.Logger.getLogger("zitadel.auth");
            var handler = new java.util.logging.Handler() {
                @Override
                public void publish(java.util.logging.LogRecord record) {
                    seen.add(record.getMessage());
                }

                @Override
                public void flush() {
                }

                @Override
                public void close() {
                }
            };
            logger.addHandler(handler);
            try {
                client(List.of(), "https://mcp.example.com");
            } finally {
                logger.removeHandler(handler);
            }
            assertEquals(List.of("config_invalid (store)"), seen);
        }
    }

    // The resolver of Java cannot be replaced in a test, so that the addresses are given as literals.
    @Nested
    class OnlyPublicAddressesAreDialed {
        @ParameterizedTest
        @ValueSource(strings = {
            "127.0.0.1", "[::1]", "169.254.169.254", "10.0.0.1", "100.100.100.200", "0.0.0.0", "[::ffff:127.0.0.1]",
            "[64:ff9b::a9fe:a9fe]", "[64:ff9b:1::a00:1]", "[2002:7f00:1::]", "[::127.0.0.1]", "198.18.0.1",
            "198.19.255.1", "192.0.0.192", "240.0.0.1", "[2001::1]"
        })
        void refusesAPrivateAddress(String address) {
            var world = new World();
            world.privateHosts = List.of();
            var client = world.client();
            var server = ZitadelResourceUrl.of("https://" + address + "/mcp");
            assertEquals(ZitadelErrorCode.SERVER_REFUSED, refused(() -> client.connect(server, "ada")));
            assertEquals(0, world.sent.size());
        }
    }

    @Nested
    class AppClientServerVectors {
        @Test
        void usesTheApplicationClientOnlyForListedServers() {
            for (var one : Json.list(Json.parse(APP_CLIENT_CASES))) {
                var c = Json.map(one);
                String server = Json.text(c.get("server"));
                var found = client(List.of("zitadel.example.com", "localhost", "mcp.example.com", "other.example.com",
                        "mcp.example.com.other.test"), server, Json.texts(c.get("listed")).toArray(String[]::new));
                var thrown = assertThrows(ZitadelAuthException.class,
                        () -> found.connect(ZitadelResourceUrl.of(server), "ada"), Json.text(c.get("name")));
                assertEquals(Boolean.TRUE.equals(c.get("used")) ? "login_required" : "server_refused",
                        thrown.code().wire(), Json.text(c.get("name")));
            }
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "", "mcp.example.com", "http://mcp.example.com", "ftp://mcp.example.com", "https://mcp.example.com/mcp",
            "https://mcp.example.com?a=1", "https://mcp.example.com#a", "https://user@mcp.example.com",
            "https://*.example.com"
        })
        void refusesTheEntry(String value) {
            var options = new ZitadelMcpClient.Options();
            var thrown = assertThrows(ZitadelAuthException.class, () -> options.appClientServers(value), value);
            assertEquals("config_invalid", thrown.code().wire(), value);
        }
    }
}
