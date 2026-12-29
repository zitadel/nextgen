package com.zitadel.auth.login;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.session.ZitadelUserSessionSource;
import com.zitadel.auth.session.ZitadelUserSession;
import com.zitadel.auth.testkit.ZitadelScriptedTransport;
import com.zitadel.auth.guard.ZitadelProceed;
import com.zitadel.auth.guard.ZitadelRedirect;
import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.config.ZitadelSignInOptions;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.guard.ZitadelLoginGuard;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.net.URI;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.NullSource;
import org.junit.jupiter.params.provider.ValueSource;

class RedirectTest {
    private static final String COOKIE_SECRET =
            "\"0123456789abcdef0123456789abcdef\"";

    private static final String COOKIE_PAYLOADS =
            "[{\"name\":\"session\",\"purpose\":\"session\",\"now\":1700000000,\"sealed\":\"AYnhwmiAynDDpC3TNcsLV" +
            "pq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi" +
            "2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94B" +
            "RBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu" +
            "5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r" +
            "0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1" +
            "LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV" +
            "\",\"json\":{\"id\":\"s1\",\"user_id\":\"ada\",\"server_session_id\":\"z1\",\"team\":\"acme\",\"auth" +
            "_time\":1700000000,\"acr\":\"mfa\",\"amr\":[\"pwd\",\"mfa\"],\"claims\":{\"sub\":\"ada\"},\"tokens\"" +
            ":{\"access_token\":\"access-1\",\"expires_at\":1700003600,\"refresh_token\":\"refresh-1\",\"id_token" +
            "\":\"id-1\"},\"resources\":{\"https://api.example.com\":{\"access_token\":\"access-1\",\"expires_at" +
            "\":1700003600,\"refresh_token\":\"refresh-1\",\"id_token\":\"id-1\"}},\"created_at\":1700000000,\"la" +
            "st_used\":1700000000}},{\"name\":\"login attempts\",\"purpose\":\"attempt\",\"now\":1700000000,\"sea" +
            "led\":\"ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4Ea" +
            "iDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XG" +
            "Mwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGW" +
            "P1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX\",\"json\":[{\"state\":\"state-1\",\"nonce\":\"nonce-1" +
            "\",\"verifier\":\"verifier-1\",\"return_to\":\"/home\",\"scopes\":[\"openid\",\"offline_access\"],\"" +
            "created_at\":1700000000,\"team\":\"acme\",\"assurance\":{\"mfa\":true,\"maxAgeSeconds\":300,\"acrVal" +
            "ues\":[\"mfa\"]}}]}]";

    private static final String RESOURCES_SECRET =
            "\"0123456789abcdef0123456789abcdef\"";

    private static final String RESOURCES_PAYLOADS =
            "[{\"json\":{\"id\":\"s1\",\"user_id\":\"ada\",\"tokens\":{\"access_token\":\"access-1\",\"expires_at" +
            "\":1700003600,\"refresh_token\":\"refresh-1\"},\"resources\":{\"https://api.example.com\":{\"access_" +
            "token\":\"access-2\",\"expires_at\":1700003600},\"https://calendar.example.com\":{},\"https://payrol" +
            "l.example.com\":{\"project\":\"287456\"}},\"created_at\":1700000000,\"last_used\":1700000000},\"name" +
            "\":\"session\",\"now\":1700000000,\"purpose\":\"session\",\"sealed\":\"AYdqNb0uu-dJ2dZBHCujumz9OpuAE" +
            "Z_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-" +
            "JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xq" +
            "lhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVG" +
            "aKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Z" +
            "d7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ\"},{\"json\":[{\"state\":\"state-1\"" +
            ",\"nonce\":\"nonce-1\",\"verifier\":\"verifier-1\",\"return_to\":\"/home\",\"created_at\":1700000000" +
            ",\"resources\":[\"https://calendar.example.com\",\"https://payroll.example.com\"],\"projects\":{\"ht" +
            "tps://payroll.example.com\":\"287456\"}}],\"name\":\"login attempts\",\"now\":1700000000,\"purpose\"" +
            ":\"attempt\",\"sealed\":\"AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48l" +
            "ebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7h" +
            "bt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0" +
            "_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o\"}]";

    private static final String RETURN_TO_ORIGIN =
            "\"https://app.example.com/auth/callback\"";

    private static final String RETURN_TO_SAFE =
            "[{\"value\":\"/\",\"path\":\"/\"},{\"value\":\"/orders\",\"path\":\"/orders\"},{\"value\":\"/orders?" +
            "page=2#top\",\"path\":\"/orders\"},{\"value\":\"https://app.example.com/orders\",\"path\":\"/orders" +
            "\"}]";

    private static final String RETURN_TO_REFUSED =
            "[\"\",\"orders\",\"https://evil.example.com/\",\"//evil.com\",\"/\\\\evil.com\",\"\\\\\\\\evil.com\"" +
            ",\"/%5Cevil.com\",\"/\\tevil.com\",\"/\\n/evil.com\",\" /orders\",\"https://user@app.example.com/\"," +
            "\"javascript:alert(1)\",\"http://app.example.com/orders\",\"/%2F%2Fevil.com\"]";

    private static final String HOSTED_LOGIN_REDIRECTS =
            "[{\"name\":\"next holds the path and the query\",\"loginPath\":\"/login\",\"request\":\"/reports?tab" +
            "=open\",\"options\":{},\"path\":\"/login\",\"query\":{\"next\":\"/reports?tab=open\"}},{\"name\":\"s" +
            "ign-in options go beside next\",\"loginPath\":\"/login\",\"request\":\"/a\",\"options\":{\"accountNa" +
            "me\":\"ada@example.com\",\"flowPurpose\":\"reauth\",\"teamId\":\"acme\"},\"path\":\"/login\",\"query" +
            "\":{\"next\":\"/a\",\"account_name\":\"ada@example.com\",\"flow_purpose\":\"reauth\",\"team_id\":\"a" +
            "cme\"}},{\"name\":\"an earlier next is not nested\",\"loginPath\":\"/login\",\"request\":\"/a?next=%" +
            "2Fb&x=1\",\"options\":{},\"path\":\"/login\",\"query\":{\"next\":\"/a?x=1\"}},{\"name\":\"the login " +
            "path keeps its query but not its next\",\"loginPath\":\"/login?lang=de&next=%2Fz\",\"request\":\"/a" +
            "\",\"options\":{},\"path\":\"/login\",\"query\":{\"lang\":\"de\",\"next\":\"/a\"}}]";

    private static final String HOSTED_PENDING_PENDING =
            "[\"auth_request=1\",\"flow=abc\",\"flow=\",\"flow_purpose=profiling\",\"flow_purpose=reauth\",\"flow" +
            "_purpose=link_account\"]";

    private static final String HOSTED_PENDING_NONE =
            "[\"\",\"flow_purpose=login\",\"flow_purpose=register\",\"flow_purpose=recovery\",\"next=%2Fa\"]";

    private static final String CALLBACK = AuthFixture.CALLBACK;

    private final ZitadelSealer sealer = new ZitadelSealer(List.of(ZitadelSecret.of("a".repeat(32))));
    private final ZitadelFixedClock clock = new ZitadelFixedClock(10_000);
    private final ZitadelAttemptCookie attempts = new ZitadelAttemptCookie(sealer, clock, true);

    private static ZitadelLoginAttempt attempt(String state, ZitadelAssurance assurance) {
        return new ZitadelLoginAttempt(state, "n", "v", "/", 10_000, null, assurance, null, null, null);
    }

    private static ZitadelHttpRequest holding(String cookie) {
        return ZitadelHttpRequest.get(CALLBACK).withHeader("cookie", cookie.split(";")[0]);
    }

    private static String resolve(String value) {
        return ZitadelReturnTo.resolve(value, CALLBACK, "/d");
    }

    private static ZitadelAuth signedOutAuth() {
        var session = ZitadelUserSession.builder().id("s").userId("ada")
                .tokens(new com.zitadel.auth.grant.ZitadelTokenSet(
                        com.zitadel.auth.credential.ZitadelAccessToken.of("opaque"), null, null, null, List.of()))
                .createdAt(java.time.Instant.now()).lastUsed(java.time.Instant.now()).build();
        ZitadelUserSessionSource source = new ZitadelUserSessionSource() {
            @Override
            public ZitadelUserSession load(ZitadelHttpRequest request) {
                return session;
            }

            @Override
            public List<String> save(ZitadelUserSession value) {
                return List.of();
            }

            @Override
            public List<String> end(ZitadelUserSession value) {
                return List.of();
            }
        };
        return new ZitadelAuth(
                ZitadelAuthConfig.builder().issuer("https://zitadel.example.com").clientId("app")
                        .redirectUrl("https://app.example.com/auth/callback")
                        .secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86400).build(),
                ZitadelAuthOptions.builder().http(new ZitadelScriptedTransport()).sessionSource(source).build());
    }

    private final ZitadelSealer sealer = new ZitadelSealer(List.of(ZitadelSecret.of("a".repeat(32))));
    private final ZitadelFixedClock clock = new ZitadelFixedClock(10_000);
    private final ZitadelAttemptCookie attempts = new ZitadelAttemptCookie(sealer, clock, true);

    private static ZitadelLoginAttempt attempt(String state, ZitadelAssurance assurance) {
        return new ZitadelLoginAttempt(state, "n", "v", "/", 10_000, null, assurance, null, null, null);
    }

    private static ZitadelHttpRequest holding(String cookie) {
        return ZitadelHttpRequest.get(CALLBACK).withHeader("cookie", cookie.split(";")[0]);
    }

    private static List<ZitadelLoginAttempt> read(String secret, Map<String, Object> payload) {
        var sealer = new ZitadelSealer(List.of(ZitadelSecret.of(secret)));
        var clock = new ZitadelFixedClock(((Number) payload.get("now")).longValue());
        return new ZitadelAttemptCookie(sealer, clock, false).read(
                ZitadelHttpRequest.get("http://localhost/").withHeader("cookie",
                        "zitadel-attempt=" + payload.get("sealed")));
    }

    @Nested
    class ParseReturnTo {
        @ParameterizedTest
        @ValueSource(strings = {"/orders?a=1#b", "/"})
        void keeps(String value) {
            assertEquals(value, resolve(value));
        }

        @ParameterizedTest
        @NullSource
        @ValueSource(strings = {"https://evil.example", "//evil.example", "/\\evil.com", "\\\\evil.com",
            "/%5Cevil.com", "/a\tb", "/a\nb", "orders", "http://app.example.com/a", "/%2F%2Fevil",
            "javascript:alert(1)", "/a\n", " /a", "", "https://u@app.example.com/a", "https://app.example.com//evil"})
        void refuses(String value) {
            assertEquals("/d", resolve(value), String.valueOf(value));
        }

        @Test
        void keepsOnlyThePathOfAnAddressOfItsOwnOrigin() {
            assertEquals("/a", resolve("https://app.example.com/a"));
        }
    }

    @Nested
    class AttemptCookie {
        @Test
        void writesTheAssuranceInTheFormThatAllLibrariesShare() {
            var header = attempts.write(List.of(attempt("s", new ZitadelAssurance(true, 2L, List.of("x")))));
            var value = header.substring(header.indexOf('=') + 1, header.indexOf(';'));
            var wire = Json.map(Json.list(Json.parse(sealer.open("attempt", value))).get(0));
            assertEquals(Json.parse("{\"mfa\":true,\"maxAgeSeconds\":2,\"acrValues\":[\"x\"]}"),
                    wire.get("assurance"));
        }

        @Test
        void readsTheAssuranceFromAnEmptyWire() {
            var value = sealer.seal("attempt", "[{\"state\":\"s\",\"nonce\":\"n\",\"verifier\":\"v\","
                    + "\"return_to\":\"/\",\"created_at\":10000,\"assurance\":{}}]");
            assertNull(attempts.read(holding("__Host-zitadel-attempt=" + value)).get(0).assurance());
        }

        @Test
        void readsTheAssuranceFromAWireOfAnotherLibrary() {
            var value = sealer.seal("attempt", "[{\"state\":\"s\",\"nonce\":\"n\",\"verifier\":\"v\","
                    + "\"return_to\":\"/\",\"created_at\":10000,\"assurance\":{\"mfa\":true,"
                    + "\"maxAgeSeconds\":3,\"acrValues\":[\"x\"]}}]");
            assertEquals(new ZitadelAssurance(true, 3L, List.of("x")),
                    attempts.read(holding("__Host-zitadel-attempt=" + value)).get(0).assurance());
        }

        @Test
        void isAProtectedCookieWithTheHostPrefix() {
            var header = attempts.write(List.of(attempt("s", null)));
            assertTrue(header.startsWith("__Host-zitadel-attempt="), header);
            assertTrue(header.contains("Secure"), header);
            assertTrue(header.contains("HttpOnly"), header);
        }

        @Test
        void keepsTheNewestFiveAttempts() {
            var many = "abcdefg".chars().mapToObj(c -> attempt(String.valueOf((char) c), null)).toList();
            assertEquals(List.of("c", "d", "e", "f", "g"),
                    attempts.read(holding(attempts.write(many))).stream().map(ZitadelLoginAttempt::state).toList());
        }

        @Test
        void forgetsAnAttemptAfterTenMinutes() {
            var old = holding(attempts.write(List.of(attempt("s", null))));
            clock.advance(Duration.ofMinutes(11));
            assertTrue(attempts.read(old).isEmpty());
        }

        @Test
        void clearsTheCookieForAnEmptyList() {
            assertTrue(attempts.write(List.of()).contains("Max-Age=0"));
        }
    }

    @Nested
    class ReturnToVectors {
        @ParameterizedTest
        @CsvSource(delimiter = '|', value = {"/|/", "/orders|/orders", "/orders?page=2#top|/orders",
            "https://app.example.com/orders|/orders"})
        void accepts(String value, String path) {
            String got = ZitadelReturnTo.resolve(value, CALLBACK, "/fallback");
            assertEquals(path, got.split("[?#]")[0], value);
        }

        @ParameterizedTest
        @ValueSource(strings = {"", "orders", "https://evil.example.com/", "//evil.com", "/\\evil.com",
            "\\\\evil.com", "/%5Cevil.com", "/\tevil.com", "/\n/evil.com", " /orders",
            "https://user@app.example.com/", "javascript:alert(1)", "http://app.example.com/orders",
            "/%2F%2Fevil.com"})
        void refuses(String value) {
            assertEquals("/fallback", ZitadelReturnTo.resolve(value, CALLBACK, "/fallback"), value);
        }
    }

    @Nested
    class AttemptVectors {
        @Test
        void readsTheAttemptOfAnotherLibrary() {
        var payload = Json.list(Json.parse(COOKIE_PAYLOADS)).stream().map(Json::map)
                .filter(p -> "login attempts".equals(p.get("name"))).findFirst().orElseThrow();
        var list = read(Json.text(Json.parse(COOKIE_SECRET)), payload);
        assertEquals(1, list.size());
        assertEquals("state-1", list.get(0).state());
        assertEquals("verifier-1", list.get(0).verifier());
        assertEquals(new ZitadelAssurance(true, 300L, List.of("mfa")), list.get(0).assurance());
    }

    }

    @Nested
    class ResourceVectorAttempt {
        @Test
        void readsTheResourcesAndProjectsOfAnotherLibrary() {
        var list = read(Json.text(Json.parse(RESOURCES_SECRET)),
                Json.map(Json.list(Json.parse(RESOURCES_PAYLOADS)).get(1)));
        assertEquals(1, list.size());
        assertEquals(2, list.get(0).resources().size());
        assertEquals("287456", list.get(0).projects().get("https://payroll.example.com"));
    }

    }

    @Nested
    class LoginPageVectors {
        @Test
        void hasThePathAndTheQueryOfEachCase() {
        for (var one : Json.list(Json.parse(HOSTED_LOGIN_REDIRECTS))) {
            Map<String, Object> c = Json.map(one);
            var options = Json.map(c.get("options"));
            var signIn = new ZitadelSignInOptions(Json.text(options.get("accountName")),
                    Json.text(options.get("flowPurpose")), Json.text(options.get("teamId")));
            URI location = URI.create(ZitadelLoginGuard.loginPageUrl(Json.text(c.get("loginPath")),
                    URI.create("https://app.example.com" + c.get("request")), signIn));
            assertEquals(c.get("path"), location.getPath(), Json.text(c.get("name")));
            Params query = Params.parse(location.getRawQuery());
            var want = Json.map(c.get("query"));
            assertEquals(want.size(), query.names().size(), Json.text(c.get("name")));
            want.forEach((key, value) -> assertEquals(value, query.get(key), Json.text(c.get("name"))));
        }
    }


        @Test
        void neverNamesAnotherHostInNext() {
            assertEquals("/login?next=%2Fevil.example", ZitadelLoginGuard.loginPageUrl("/login",
                    URI.create("https://app.example.com//evil.example"), new ZitadelSignInOptions(null, null, null)));
        }
    }

    @Nested
    class PendingSignInVectors {
        @ParameterizedTest
        @ValueSource(strings = {"auth_request=1", "flow=abc", "flow=", "flow_purpose=profiling",
            "flow_purpose=reauth", "flow_purpose=link_account"})
        void hasWorkFor(String query) {
            var result = signedOutAuth().guards().signedOut("/home")
                    .decide(ZitadelHttpRequest.get("https://app.example.com/login?" + query));
            assertInstanceOf(ZitadelProceed.class, result, query);
        }

        @ParameterizedTest
        @ValueSource(strings = {"", "flow_purpose=login", "flow_purpose=register", "flow_purpose=recovery",
            "next=%2Fa"})
        void hasNoneFor(String query) {
            var result = signedOutAuth().guards().signedOut("/home")
                    .decide(ZitadelHttpRequest.get("https://app.example.com/login?" + query));
            assertInstanceOf(ZitadelRedirect.class, result, query);
        }
    }
}
