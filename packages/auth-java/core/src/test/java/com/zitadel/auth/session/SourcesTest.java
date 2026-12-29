package com.zitadel.auth.session;

import static com.zitadel.auth.session.Fixtures.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelServerSessionId;
import com.zitadel.auth.identifier.ZitadelSessionId;
import com.zitadel.auth.identifier.ZitadelUserId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

class SourcesTest {
    private static final String PROBE_CASES =
            "[{\"name\":\"live\",\"status\":200,\"body\":{\"session_id\":\"s\",\"project_id\":\"abc\",\"user_id\"" +
            ":\"ada\",\"user\":{\"identifier\":\"ada@example.com\",\"identifier_property\":\"email\",\"display\":" +
            "\"Ada\"}},\"verdict\":\"live\"},{\"name\":\"unauthorized\",\"status\":401,\"body\":{\"code\":\"auth." +
            "unauthorized\"},\"verdict\":\"refused\"},{\"name\":\"session not found\",\"status\":404,\"body\":{\"" +
            "code\":\"sess.not_found\"},\"verdict\":\"refused\"},{\"name\":\"route not found\",\"status\":404,\"b" +
            "ody\":{\"code\":\"req.not_found\"},\"verdict\":\"undecided\"},{\"name\":\"bare not found\",\"status" +
            "\":404,\"body\":{},\"verdict\":\"undecided\"},{\"name\":\"another project\",\"status\":403,\"body\":" +
            "{\"code\":\"sess.project_mismatch\"},\"verdict\":\"anonymous\"},{\"name\":\"forbidden\",\"status\":4" +
            "03,\"body\":{\"code\":\"auth.forbidden\"},\"verdict\":\"undecided\"},{\"name\":\"answer of another p" +
            "roject\",\"status\":200,\"body\":{\"session_id\":\"s\",\"project_id\":\"abcd\",\"user_id\":\"ada\"}," +
            "\"verdict\":\"anonymous\"},{\"name\":\"no user\",\"status\":200,\"body\":{\"session_id\":\"s\",\"pro" +
            "ject_id\":\"abc\"},\"verdict\":\"anonymous\"},{\"name\":\"not JSON\",\"status\":200,\"body\":\"<html" +
            ">\",\"verdict\":\"undecided\"},{\"name\":\"server error\",\"status\":500,\"body\":{},\"verdict\":\"u" +
            "ndecided\"},{\"name\":\"rate limit\",\"status\":429,\"body\":{},\"verdict\":\"undecided\"}]";

    private static final String COOKIE_NAME_CASES =
            "[{\"project\":\"abc\",\"secure\":true,\"name\":\"__Host-zitadel_session_abc\",\"shared\":\"__Host-zi" +
            "tadel_session\"},{\"project\":\"abc\",\"secure\":false,\"name\":\"zitadel_session_abc\",\"shared\":" +
            "\"zitadel_session\"},{\"project\":\"a b;c\",\"secure\":true,\"name\":\"__Host-zitadel_session_a%20b%" +
            "3Bc\",\"shared\":\"__Host-zitadel_session\"}]";

    private static final String COOKIE_FILE =
            "{\"cases\":[{\"plaintext\":\"{\\\"sub\\\":\\\"ada\\\"}\",\"purpose\":\"session\",\"sealed\":\"AUxfJC" +
            "7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66\"},{\"plaintext\":\"\",\"purpose\":\"attempt\",\"" +
            "sealed\":\"AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo\"}],\"secret\":\"0123456789abcdef0123456789abcdef" +
            "\",\"names\":{\"session\":\"__Host-zitadel-session\",\"chunk\":\"__Host-zitadel-session.{1..9}\",\"a" +
            "ttempt\":\"__Host-zitadel-attempt\",\"logout\":\"__Host-zitadel-logout\"},\"chunkSize\":4000,\"maxCh" +
            "unks\":9,\"loopbackDropsPrefix\":true,\"purposes\":[\"session\",\"session-id\",\"attempt\",\"logout" +
            "\",\"renewal\",\"service-token\",\"mcp-question\",\"mcp-client\",\"dpop-nonce\"],\"payloads\":[{\"na" +
            "me\":\"session\",\"purpose\":\"session\",\"now\":1700000000,\"sealed\":\"AYnhwmiAynDDpC3TNcsLVpq0Rgt" +
            "qWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdiz" +
            "XScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5" +
            "D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWX" +
            "tDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1" +
            "e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3u" +
            "NloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV\",\"js" +
            "on\":{\"id\":\"s1\",\"user_id\":\"ada\",\"server_session_id\":\"z1\",\"team\":\"acme\",\"auth_time\"" +
            ":1700000000,\"acr\":\"mfa\",\"amr\":[\"pwd\",\"mfa\"],\"claims\":{\"sub\":\"ada\"},\"tokens\":{\"acc" +
            "ess_token\":\"access-1\",\"expires_at\":1700003600,\"refresh_token\":\"refresh-1\",\"id_token\":\"id" +
            "-1\"},\"resources\":{\"https://api.example.com\":{\"access_token\":\"access-1\",\"expires_at\":17000" +
            "03600,\"refresh_token\":\"refresh-1\",\"id_token\":\"id-1\"}},\"created_at\":1700000000,\"last_used" +
            "\":1700000000}},{\"name\":\"login attempts\",\"purpose\":\"attempt\",\"now\":1700000000,\"sealed\":" +
            "\"ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xl" +
            "u6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sx" +
            "DUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrF" +
            "r1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX\",\"json\":[{\"state\":\"state-1\",\"nonce\":\"nonce-1\",\"ve" +
            "rifier\":\"verifier-1\",\"return_to\":\"/home\",\"scopes\":[\"openid\",\"offline_access\"],\"created" +
            "_at\":1700000000,\"team\":\"acme\",\"assurance\":{\"mfa\":true,\"maxAgeSeconds\":300,\"acrValues\":[" +
            "\"mfa\"]}}]}]}";

    private static final String RESOURCES_FILE =
            "{\"audience\":[{\"accepted\":true,\"aud\":[\"287456\"],\"dialect\":\"v4\",\"name\":\"v4 with a proje" +
            "ct\",\"project\":\"287456\",\"resource\":\"https://payroll.example.com\"},{\"accepted\":false,\"aud" +
            "\":[\"https://payroll.example.com\"],\"dialect\":\"v4\",\"name\":\"v4 with a project, only the resou" +
            "rce\",\"project\":\"287456\",\"resource\":\"https://payroll.example.com\"},{\"accepted\":true,\"aud" +
            "\":[\"https://payroll.example.com\"],\"dialect\":\"v4\",\"name\":\"v4 without a project\",\"resource" +
            "\":\"https://payroll.example.com\"},{\"accepted\":false,\"aud\":[\"287456\"],\"dialect\":\"v4\",\"na" +
            "me\":\"v4 without a project, another audience\",\"resource\":\"https://payroll.example.com\"},{\"acc" +
            "epted\":false,\"aud\":[\"287456\"],\"dialect\":\"v5\",\"name\":\"v5 ignores the project\",\"project" +
            "\":\"287456\",\"resource\":\"https://payroll.example.com\"},{\"accepted\":false,\"aud\":[\"https://p" +
            "ayroll.example.com/\"],\"dialect\":\"v5\",\"name\":\"a slash is another address\",\"resource\":\"htt" +
            "ps://payroll.example.com\"}],\"payloads\":[{\"json\":{\"id\":\"s1\",\"user_id\":\"ada\",\"tokens\":{" +
            "\"access_token\":\"access-1\",\"expires_at\":1700003600,\"refresh_token\":\"refresh-1\"},\"resources" +
            "\":{\"https://api.example.com\":{\"access_token\":\"access-2\",\"expires_at\":1700003600},\"https://" +
            "calendar.example.com\":{},\"https://payroll.example.com\":{\"project\":\"287456\"}},\"created_at\":1" +
            "700000000,\"last_used\":1700000000},\"name\":\"session\",\"now\":1700000000,\"purpose\":\"session\"," +
            "\"sealed\":\"AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMy" +
            "kfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9" +
            "svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900" +
            "L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNF" +
            "qs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIj" +
            "DcwOZ\"},{\"json\":[{\"state\":\"state-1\",\"nonce\":\"nonce-1\",\"verifier\":\"verifier-1\",\"retur" +
            "n_to\":\"/home\",\"created_at\":1700000000,\"resources\":[\"https://calendar.example.com\",\"https:/" +
            "/payroll.example.com\"],\"projects\":{\"https://payroll.example.com\":\"287456\"}}],\"name\":\"login" +
            " attempts\",\"now\":1700000000,\"purpose\":\"attempt\",\"sealed\":\"AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg" +
            "0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDG" +
            "DHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf" +
            "4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokg" +
            "qnsIRYfrhs2nkAqK39o\"}],\"secret\":\"0123456789abcdef0123456789abcdef\"}";

    private static final String NAME = "__Host-zitadel-session";
    private static final String OWN = "__Host-zitadel_session_abc";
    private static final String SHARED = "__Host-zitadel_session";
    private static final String LIVE = "{\"session_id\":\"s\",\"project_id\":\"abc\",\"user_id\":\"ada\","
            + "\"expires_at\":\"2100-01-01T00:00:00Z\",\"user\":{\"identifier\":\"ada@example.com\","
            + "\"identifier_property\":\"email\",\"display\":\"Ada\"}}";

    private final ZitadelFixedClock clock = new ZitadelFixedClock(10_000);
    private final List<String> calls = new ArrayList<>();

    private ZitadelCookieSession cookies() {
        return new ZitadelCookieSession(sealer(), LIFETIME, clock, true);
    }

    private static ZitadelErrorCode code(org.junit.jupiter.api.function.Executable run) {
        return assertThrows(ZitadelAuthException.class, run).code();
    }

    /** The session server: {@code body} answers GET sessions/me. */
    private ZitadelHostedSession hosted(int status, String body) {
        ZitadelHttpClient http = (request, timeout) -> {
            calls.add(request.method() + " " + request.url().getRawPath());
            if (request.url().getPath().endsWith("/csrf")) {
                return ZitadelHttpResponse.json(200, "{\"csrf_token\":\"c\"}");
            }
            if (request.method().equals("DELETE")) {
                return ZitadelHttpResponse.of("c".equals(request.header("x-zitadel-csrf")) ? 204 : 403);
            }
            return ZitadelHttpResponse.json(status, body);
        };
        return new ZitadelHostedSession(ZitadelProjectId.of("abc"), ZitadelSecret.of("x"), http, clock)
                .forServer("https://id.example.com", false, false, false, Duration.ofSeconds(5));
    }

    private ZitadelHostedSession live() {
        return hosted(200, LIVE);
    }

    @Test
    void cookieRoundTrip() {
        var source = cookies();
        var resource = ZitadelResourceUrl.of("https://api");
        var stored = login(clock, "r").toBuilder()
                .requestedResources(Map.of(resource, ZitadelProjectId.of("287456")))
                .resourceTokens(Map.of(resource, login(clock, "r").tokens())).build();
        var cookies = source.save(stored);
        var first = cookies.get(0);
        assertTrue(first.startsWith(NAME + "=") && first.contains("Secure") && first.contains("HttpOnly")
                && first.contains("Path=/") && !first.contains("access-old"), first);
        var loaded = source.load(request(cookies));
        assertEquals("ada", loaded.userId().value());
        assertEquals("287456", loaded.requestedResources().get(resource).value());
        assertEquals("access-old", loaded.accessTokenFor(resource).reveal());
        assertEquals(ZitadelErrorCode.LOGIN_REQUIRED,
                code(() -> loaded.accessTokenFor(ZitadelResourceUrl.of("https://other"))));
        assertFalse(loaded.toString().contains("access-old"));
    }

    @Test
    void splitsALargeSessionAndClearsUnusedChunks() {
        var source = cookies();
        var big = login(clock, "r").toBuilder().claims(Map.of("x", "a".repeat(6000))).build();
        var loaded = source.load(request(source.save(big)));
        var small = source.save(loaded.toBuilder().claims(Map.of()).build());
        assertEquals(3, small.stream().filter(one -> one.contains("Max-Age=0")).count());
    }

    @Test
    void deletesTheRecordAtTheEnd() {
        var store = new ZitadelMemoryStore();
        var source = new ZitadelStoredSession(store, sealer(), LIFETIME, clock, true);
        var session = login(clock, "r");
        source.save(session);
        source.end(session);
        assertNull(store.read(ZitadelSessionId.of("s1")));
    }

    @Test
    void offersTheIndexOfItsStore() {
        var store = new ZitadelMemoryStore();
        assertSame(store, new ZitadelStoredSession(store, sealer(), LIFETIME, clock, true).index());
    }

    @Test
    void isACookieOfTheBrowserSessionWithoutAnEnd() {
        var endless = LIVE.replace("\"expires_at\":\"2100-01-01T00:00:00Z\",", "");
        var opened = hosted(200, endless).probe(holding(SHARED + "=tok"));
        assertEquals(List.of(OWN + "=tok; Path=/; HttpOnly; SameSite=Lax; Secure"), opened.cookies());
    }

    @Test
    void cookieChunksAndLimit() {
        var source = cookies();
        var big = login(clock, "r").toBuilder().claims(Map.of("x", "a".repeat(9000))).build();
        var cookies = source.save(big);
        assertTrue(cookies.get(0).startsWith(NAME + ".1="));
        var loaded = source.load(request(cookies));
        assertEquals(9000, loaded.claims().text("x").length());
        assertEquals(10, source.end(loaded).size());
        var huge = big.toBuilder().claims(Map.of("x", "a".repeat(40_000))).build();
        assertEquals(ZitadelErrorCode.SESSION_TOO_LARGE, code(() -> source.save(huge)));
    }

    @Test
    void endsAfterSecondsWithoutUse() {
        var cookies = cookies().save(login(clock, "r"));
        for (var after : List.of(3600, 18000)) {
            var later = new ZitadelFixedClock(10_000 + after);
            assertNull(new ZitadelCookieSession(sealer(), LIFETIME, later, true).load(request(cookies)));
        }
        var value = cookies.get(0).split(";")[0];
        int middle = value.length() / 2;
        var tampered = value.substring(0, middle) + (value.charAt(middle) == 'A' ? 'B' : 'A')
                + value.substring(middle + 1);
        assertNull(cookies().load(holding(tampered)));
    }

    @Test
    void clearsTheCookieOfAnExpiredSession() {
        var cookies = cookies().save(login(clock, "r"));
        var later = new ZitadelFixedClock(10_000 + 3600);
        var cleared = new ZitadelCookieSession(sealer(), LIFETIME, later, true).expired(request(cookies));
        assertEquals(10, cleared.size());
        assertEquals("__Host-zitadel-session=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure", cleared.get(0));
        assertEquals("__Host-zitadel-session.9=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure", cleared.get(9));
    }

    @Test
    void clearsTheCookieOfAnExpiredStoredSession() {
        var store = new ZitadelMemoryStore();
        var cookies = new ZitadelStoredSession(store, sealer(), LIFETIME, clock, true).save(login(clock, "r"));
        var later = new ZitadelFixedClock(10_000 + 3600);
        assertEquals(List.of("__Host-zitadel-session=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"),
                new ZitadelStoredSession(store, sealer(), LIFETIME, later, true).expired(request(cookies)));
    }

    @Test
    void clearsNothingForACookieThatIsNotASession() {
        assertEquals(List.of(), cookies().expired(holding("app=1")));
    }

    @Test
    void storedSession() {
        var store = new ZitadelMemoryStore();
        var source = new ZitadelStoredSession(store, sealer(), LIFETIME, clock, true);
        var cookies = source.save(login(clock, "r"));
        assertTrue(cookies.get(0).length() < 200, "the cookie holds only the ID");
        assertFalse(store.read(ZitadelSessionId.of("s1")).data().contains("access-old"), "the store sees the token");
        var loaded = source.load(request(cookies));
        assertNotNull(loaded);
        store.deleteByServerSession(ZitadelServerSessionId.of("z1"));
        assertNull(source.load(request(cookies)));
        assertEquals(ZitadelErrorCode.LOGIN_REQUIRED, code(() -> source.save(loaded)), "resurrected");
    }

    @Test
    void aHostedSessionNamesItsUser() {
        var opened = live().probe(holding(OWN + "=tok"));
        assertTrue(opened.cookies().isEmpty());
        assertEquals("ada", opened.session().userId().value());
        assertEquals("ada@example.com", opened.session().identifier());
        assertEquals("email", opened.session().identifierProperty());
        assertEquals("Ada", opened.session().display());
    }

    @Test
    void probeCases() {
        for (var one : Json.list(Json.parse(PROBE_CASES))) {
            var c = Json.map(one);
            var body = c.get("body") instanceof String text ? text : Json.write(c.get("body"));
            var hosted = hosted((int) ((Number) c.get("status")).longValue(), body);
            String got;
            try {
                var opened = hosted.probe(holding(OWN + "=tok"));
                got = opened.session() != null ? "live" : opened.cookies().isEmpty() ? "anonymous" : "refused";
            } catch (ZitadelAuthException e) {
                assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, e.code());
                got = "undecided";
            }
            assertEquals(c.get("verdict"), got, (String) c.get("name"));
        }
    }

    @Test
    void aServerThatIsNotReachedDecidesNothing() {
        ZitadelHttpClient down = (request, timeout) -> {
            throw new java.io.IOException("refused");
        };
        var hosted = new ZitadelHostedSession(ZitadelProjectId.of("abc"), ZitadelSecret.of("x"), down, clock)
                .forServer("https://id.example.com", false, false, false, Duration.ofSeconds(5));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, code(() -> hosted.probe(holding(OWN + "=tok"))));
    }

    @Test
    void aSessionOfAnotherProjectIsAskedOnce() {
        var hosted = hosted(403, "{\"code\":\"sess.project_mismatch\"}");
        for (int i = 0; i < 3; i++) {
            var opened = hosted.probe(holding(SHARED + "=console"));
            assertNull(opened.session());
            assertTrue(opened.cookies().isEmpty());
        }
        assertEquals(1, calls.size());
    }

    @Test
    void aSharedSessionIsCopiedToTheCookieOfTheApplication() {
        var opened = live().probe(holding(SHARED + "=tok"));
        assertEquals(1, opened.cookies().size());
        var cookie = opened.cookies().get(0);
        assertTrue(cookie.startsWith(OWN + "=tok;") && cookie.contains("Max-Age=") && !cookie.contains("Max-Age=0")
                && cookie.contains("HttpOnly") && cookie.contains("Secure") && cookie.contains("Path=/")
                && cookie.contains("SameSite=Lax") && !cookie.contains("Domain"), cookie);
    }

    @Test
    void onlyARefusedSharedCookieIsCleared() {
        var opened = hosted(401, "{}").probe(holding(SHARED + "=dead"));
        assertEquals(1, opened.cookies().size());
        assertTrue(opened.cookies().get(0).startsWith(SHARED + "=") && opened.cookies().get(0).contains("Max-Age=0"));
    }

    @Test
    void cookieNameCases() {
        for (var one : Json.list(Json.parse(COOKIE_NAME_CASES))) {
            var c = Json.map(one);
            var hosted = new ZitadelHostedSession(ZitadelProjectId.of((String) c.get("project")),
                    ZitadelSecret.of("x"), (request, timeout) -> ZitadelHttpResponse.of(200), clock).forServer(
                            "https://id.example.com", !Boolean.TRUE.equals(c.get("secure")), false, false,
                            Duration.ofSeconds(5));
            assertEquals(c.get("name"), hosted.cookieName(null));
            assertEquals(c.get("shared"), hosted.sharedCookieName(null));
        }
    }

    @Test
    void theCookieNameFollowsTheRequest() {
        record Case(String host, String proto, boolean trust, String want) {
        }
        for (var c : List.of(new Case("localhost:3000", null, false, "zitadel_session_abc"),
                new Case("app.example.com", null, false, OWN),
                new Case("localhost:3000", "https", false, "zitadel_session_abc"),
                new Case("localhost:3000", "https", true, OWN))) {
            var hosted = live().forServer("https://id.example.com", false, true, c.trust(), Duration.ofSeconds(5));
            var request = com.zitadel.auth.port.ZitadelHttpRequest.get("http://" + c.host() + "/");
            if (c.proto() != null) {
                request = request.withHeader("x-forwarded-proto", c.proto());
            }
            assertEquals(c.want(), hosted.cookieName(request), c.toString());
        }
    }

    @Test
    void signOutEndsTheSessionWithItsCSRFToken() {
        var cookies = live().signOut(holding(OWN + "=tok"));
        assertEquals(1, cookies.size());
        assertTrue(cookies.get(0).startsWith(OWN + "=") && cookies.get(0).contains("Max-Age=0"));
        assertTrue(calls.contains("DELETE /api/v1/projects/abc/sessions/me"), calls.toString());
    }

    @Test
    void signOutRetiresTheSharedSessionOfTheProject() {
        record Case(String name, int status, String body, String shared, int want) {
        }
        for (var c : List.of(new Case("this project", 200, LIVE, "other", 2), new Case("dead", 401, "{}", "other", 2),
                new Case("another project", 403, "{\"code\":\"sess.project_mismatch\"}", "other", 1),
                new Case("no verdict", 500, "{}", "other", 1),
                new Case("a JWT", 401, "{}", "eyJhbGciOiJSUzI1NiJ9.e30.sig", 1))) {
            var cookies = hosted(c.status(), c.body()).signOut(holding(OWN + "=tok", SHARED + "=" + c.shared()));
            assertEquals(c.want(), cookies.size(), c.name());
        }
    }

    @Test
    void aHostedSessionNeedsItsSettings() {
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, code(() -> new ZitadelHostedSession(null,
                ZitadelSecret.of("x"), (request, timeout) -> ZitadelHttpResponse.of(200), clock)));
    }

    @Test
    void cookiePayloadsAndChunks() {
        for (String file : List.of(COOKIE_FILE, RESOURCES_FILE)) {
            for (var c : Json.list(Json.map(Json.parse(file)).get("payloads")).stream().map(Json::map).toList()) {
                if ("session".equals(c.get("purpose"))) {
                    String json = Json.write(c.get("json"));
                    var session = ZitadelUserSession.decode(json,
                            new ZitadelFixedClock(((Number) c.get("now")).longValue()));
                    assertEquals(Json.parse(json), Json.parse(session.encode()));
                }
            }
        }
        var file = Json.object(COOKIE_FILE);
        int chunk = (int) ((Number) file.get("chunkSize")).longValue();
        int max = (int) ((Number) file.get("maxChunks")).longValue();
        var big = login(clock, "r").toBuilder().claims(Map.of("large", "x".repeat(2 * chunk))).build();
        var cookies = cookies().save(big);
        assertTrue(cookies.size() >= 3);
        assertTrue(cookies.get(0).startsWith(NAME + ".1="));
        assertEquals(chunk, cookies.get(0).split(";")[0].length() - (NAME + ".1=").length());
        var huge = big.toBuilder().claims(Map.of("large", "x".repeat(chunk * max))).build();
        assertEquals(ZitadelErrorCode.SESSION_TOO_LARGE, code(() -> cookies().save(huge)));
    }

    private static Map<String, Object> payload(Map<String, Object> file) {
        return Json.list(file.get("payloads")).stream().map(Json::map)
                .filter(p -> "session".equals(p.get("purpose"))).findFirst().orElseThrow();
    }

    @Test
    void cookieCases() {
        var file = Json.object(COOKIE_FILE);
        var opener = new ZitadelSealer(List.of(ZitadelSecret.of((String) file.get("secret"))));
        var payload = payload(file);
        var source = new ZitadelCookieSession(opener, LIFETIME,
                new ZitadelFixedClock(((Number) payload.get("now")).longValue()), true);
        var session = source.load(holding(NAME + "=" + payload.get("sealed")));
        assertEquals("ada", session.userId().value());
        assertEquals("acme", session.team().value());
        assertEquals("access-1", session.accessToken().reveal());
        assertEquals("refresh-1", session.resourceTokens().get(ZitadelResourceUrl.of("https://api.example.com"))
                .refreshToken().reveal());
    }

    @Test
    void resourceCaseSession() {
        var file = Json.object(RESOURCES_FILE);
        var sealer = new ZitadelSealer(List.of(ZitadelSecret.of((String) file.get("secret"))));
        var payload = payload(file);
        var source = new ZitadelCookieSession(sealer, LIFETIME,
                new ZitadelFixedClock(((Number) payload.get("now")).longValue()), true);
        var session = source.load(holding(NAME + "=" + payload.get("sealed")));
        assertEquals(3, session.requestedResources().size());
        assertEquals("287456",
                session.requestedResources().get(ZitadelResourceUrl.of("https://payroll.example.com")).value());
        var calendar = session.resourceTokens().get(ZitadelResourceUrl.of("https://calendar.example.com"));
        assertTrue(calendar == null || calendar.accessToken() == null);
        var saved = source.save(session).get(0).split(";")[0].substring(NAME.length() + 1);
        var plain = sealer.open("session", saved);
        assertEquals(Json.parse(Json.write(Json.map(payload.get("json")).get("resources"))),
                Json.parse(Json.write(Json.object(plain).get("resources"))));
    }

    @Nested
    class MemoryStoreLimits {
        private final ZitadelMemoryStore store = new ZitadelMemoryStore();

        private ZitadelUserSessionRecord record(String id, String user) {
            return new ZitadelUserSessionRecord(ZitadelSessionId.of(id), ZitadelUserId.of(user), null, "sealed",
                    Instant.parse("2100-01-01T00:00:00Z"));
        }

        @Test
        void dropsTheOldestRecordOfAUserWhoHoldsOneHundred() {
            for (int index = 0; index <= 100; index++) {
                store.create(record("session-" + index, "user"));
            }
            assertNull(store.read(ZitadelSessionId.of("session-0")));
            assertNotNull(store.read(ZitadelSessionId.of("session-1")));
            assertNotNull(store.read(ZitadelSessionId.of("session-100")));
        }

        @Test
        void dropsTheOldestRecordOverallWhenTheStoreIsFull() {
            for (int index = 0; index < 100_000; index++) {
                store.create(record("session-" + index, "user-" + index));
            }
            store.create(record("newest", "user-newest"));
            assertNull(store.read(ZitadelSessionId.of("session-0")));
            assertNotNull(store.read(ZitadelSessionId.of("session-1")));
            assertNotNull(store.read(ZitadelSessionId.of("newest")));
        }
    }
}
