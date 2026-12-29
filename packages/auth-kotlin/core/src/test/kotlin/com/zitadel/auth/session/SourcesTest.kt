package com.zitadel.auth.session

import com.zitadel.auth.config.ZitadelLifetime
import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelRefreshToken
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelServerSessionId
import com.zitadel.auth.identifier.ZitadelSessionId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import java.io.IOException
import java.time.Duration
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertNull
import kotlin.test.assertTrue

class SourcesTest {
    private val clock = FixedClock(10_000)
    private val calls = mutableListOf<String>()

    private class FixedClock(epochSecond: Long) : ZitadelClock {
        private var current: Instant = Instant.ofEpochSecond(epochSecond)

        override fun now(): Instant = current

        fun advance(by: Duration) {
            current = current.plus(by)
        }
    }

    private data class Case(
        val host: String,
        val proto: String?,
        val trust: Boolean,
        val want: String,
    )

    private data class Retire(
        val name: String,
        val status: Int,
        val body: String,
        val shared: String,
        val want: Int,
    )

    private fun sealer(): ZitadelSealer = ZitadelSealer(listOf(ZitadelSecret.of("s".repeat(32))))

    private fun sourceOf(fixed: ZitadelClock): ZitadelCookieSession =
        ZitadelCookieSession(sealer(), LIFETIME, fixed, true)

    private fun login(fixed: FixedClock, refresh: String?): ZitadelUserSession =
        ZitadelUserSession.builder()
            .id("s1")
            .userId("ada")
            .serverSessionId("z1")
            .claims(mapOf("auth_time" to fixed.now().epochSecond))
            .tokens(
                ZitadelTokenSet(
                    ZitadelAccessToken.of("access-old"),
                    fixed.now().plusSeconds(600),
                    refresh?.let { ZitadelRefreshToken.of(it) },
                    null,
                    emptyList(),
                ),
            )
            .createdAt(fixed.now())
            .lastUsed(fixed.now())
            .clock(fixed)
            .build()

    private fun request(cookies: List<String>): ZitadelHttpRequest {
        val jar = mutableListOf<String>()
        for (cookie in cookies) {
            val pair = cookie.split(";", limit = 2)[0]
            if (!cookie.contains("Max-Age=0")) {
                jar.add(pair)
            }
        }
        val request = ZitadelHttpRequest.get("https://app.example.com/")
        return if (jar.isEmpty()) request else request.withHeader("cookie", jar.joinToString("; "))
    }

    private fun holding(vararg pairs: String): ZitadelHttpRequest =
        ZitadelHttpRequest.get("https://app.example.com/")
            .withHeader("cookie", pairs.joinToString("; "))

    private fun code(run: () -> Unit): ZitadelErrorCode =
        assertFailsWith<ZitadelAuthException> { run() }.code()

    private fun hosted(status: Int, body: String): ZitadelHostedSession {
        val http = ZitadelHttp { request, _ ->
            calls.add(request.method + " " + request.url.rawPath)
            when {
                request.url.path.endsWith("/csrf") ->
                    ZitadelHttpResponse.json(200, "{\"csrf_token\":\"c\"}")
                request.method == "DELETE" ->
                    ZitadelHttpResponse.of(
                        if ("c" == request.header("x-zitadel-csrf")) 204 else 403,
                    )
                else -> ZitadelHttpResponse.json(status, body)
            }
        }
        return ZitadelHostedSession(ZitadelProjectId.of("abc"), ZitadelSecret.of("x"), http, clock)
            .forServer("https://id.example.com", false, false, false, Duration.ofSeconds(5))
    }

    private fun live(): ZitadelHostedSession = hosted(200, LIVE)

    private fun payload(file: Map<String, Any?>): Map<String, Any?> =
        Json.list(file["payloads"]).map { Json.map(it) }.first { it["purpose"] == "session" }

    private fun epochOf(value: Any?): Long = requireNotNull(value as? Number).toLong()

    private fun intOf(value: Any?): Int = requireNotNull(value as? Number).toInt()

    @Test
    fun cookieRoundTrip() {
        val source = sourceOf(clock)
        val resource = ZitadelResourceUrl.of("https://api")
        val stored =
            login(clock, "r")
                .toBuilder()
                .requestedResources(mapOf(resource to ZitadelProjectId.of("287456")))
                .resourceTokens(mapOf(resource to login(clock, "r").tokens()))
                .build()
        val cookies = source.save(stored)
        val first = cookies[0]
        assertTrue(
            first.startsWith("$NAME=") &&
                first.contains("Secure") &&
                first.contains("HttpOnly") &&
                first.contains("Path=/") &&
                !first.contains("access-old"),
            first,
        )
        val loaded = assertNotNull(source.load(request(cookies)))
        assertEquals("ada", loaded.userId().value)
        assertEquals("287456", loaded.requestedResources()[resource]?.value)
        assertEquals("access-old", loaded.accessTokenFor(resource).reveal())
        assertEquals(
            ZitadelErrorCode.LOGIN_REQUIRED,
            code { loaded.accessTokenFor(ZitadelResourceUrl.of("https://other")) },
        )
        assertFalse(loaded.toString().contains("access-old"))
    }

    @Test
    fun cookieChunksAndLimit() {
        val source = sourceOf(clock)
        val big = login(clock, "r").toBuilder().claims(mapOf("x" to "a".repeat(9000))).build()
        val cookies = source.save(big)
        assertTrue(cookies[0].startsWith("$NAME.1="))
        val loaded = assertNotNull(source.load(request(cookies)))
        assertEquals(9000, loaded.claims().text("x")?.length)
        assertEquals(10, source.end(loaded).size)
        val huge = big.toBuilder().claims(mapOf("x" to "a".repeat(40_000))).build()
        assertEquals(ZitadelErrorCode.SESSION_TOO_LARGE, code { source.save(huge) })
    }

    @Test
    fun cookieEnds() {
        val cookies = sourceOf(clock).save(login(clock, "r"))
        for (after in listOf(3600L, 18000L)) {
            val later = FixedClock(10_000 + after)
            assertNull(ZitadelCookieSession(sealer(), LIFETIME, later, true).load(request(cookies)))
        }
        val value = cookies[0].split(";")[0]
        val middle = value.length / 2
        val flipped = if (value[middle] == 'A') 'B' else 'A'
        val tampered = value.substring(0, middle) + flipped + value.substring(middle + 1)
        assertNull(sourceOf(clock).load(holding(tampered)))
    }

    @Test
    fun storedSession() {
        val store = ZitadelMemoryStore()
        val source = ZitadelStoredSession(store, sealer(), LIFETIME, clock, true)
        val cookies = source.save(login(clock, "r"))
        val record = assertNotNull(store.read(ZitadelSessionId.of("s1")))
        assertFalse(record.data.contains("access-old"), "the store sees the token")
        val loaded = assertNotNull(source.load(request(cookies)))
        store.deleteByServerSession(ZitadelServerSessionId.of("z1"))
        assertNull(source.load(request(cookies)))
        assertEquals(ZitadelErrorCode.LOGIN_REQUIRED, code { source.save(loaded) }, "resurrected")
    }

    @Test
    fun aHostedSessionNamesItsUser() {
        val opened = live().probe(holding("$OWN=tok"))
        assertTrue(opened.cookies.isEmpty())
        val session = assertNotNull(opened.session)
        assertEquals("ada", session.userId().value)
        assertEquals("ada@example.com", session.identifier())
        assertEquals("email", session.identifierProperty())
        assertEquals("Ada", session.display())
    }

    @Test
    fun probeCases() {
        for (one in Json.list(Json.parse(PROBE_CASES))) {
            val c = Json.map(one)
            val body = (c["body"] as? String) ?: Json.write(c["body"])
            val server = hosted(intOf(c["status"]), body)
            val got: String =
                try {
                    val opened = server.probe(holding("$OWN=tok"))
                    if (opened.session != null) {
                        "live"
                    } else if (opened.cookies.isEmpty()) {
                        "anonymous"
                    } else {
                        "refused"
                    }
                } catch (e: ZitadelAuthException) {
                    assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, e.code())
                    "undecided"
                }
            assertEquals(c["verdict"], got, c["name"].toString())
        }
    }

    @Test
    fun aServerThatIsNotReachedDecidesNothing() {
        val down = ZitadelHttp { _, _ -> throw IOException("refused") }
        val server =
            ZitadelHostedSession(ZitadelProjectId.of("abc"), ZitadelSecret.of("x"), down, clock)
                .forServer("https://id.example.com", false, false, false, Duration.ofSeconds(5))
        assertEquals(
            ZitadelErrorCode.SERVER_UNAVAILABLE,
            code { server.probe(holding("$OWN=tok")) },
        )
    }

    @Test
    fun aSessionOfAnotherProjectIsAskedOnce() {
        val server = hosted(403, "{\"code\":\"sess.project_mismatch\"}")
        for (i in 0 until 3) {
            val opened = server.probe(holding("$SHARED=console"))
            assertNull(opened.session)
            assertTrue(opened.cookies.isEmpty())
        }
        assertEquals(1, calls.size)
    }

    @Test
    fun aSharedSessionIsCopiedToTheCookieOfTheApplication() {
        val opened = live().probe(holding("$SHARED=tok"))
        assertEquals(1, opened.cookies.size)
        val cookie = opened.cookies[0]
        assertTrue(
            cookie.startsWith("$OWN=tok;") &&
                cookie.contains("Max-Age=") &&
                !cookie.contains("Max-Age=0") &&
                cookie.contains("HttpOnly") &&
                cookie.contains("Secure") &&
                cookie.contains("Path=/") &&
                cookie.contains("SameSite=Lax") &&
                !cookie.contains("Domain"),
            cookie,
        )
    }

    @Test
    fun onlyARefusedSharedCookieIsCleared() {
        val opened = hosted(401, "{}").probe(holding("$SHARED=dead"))
        assertEquals(1, opened.cookies.size)
        assertTrue(
            opened.cookies[0].startsWith("$SHARED=") && opened.cookies[0].contains("Max-Age=0"),
        )
    }

    @Test
    fun cookieNameCases() {
        for (one in Json.list(Json.parse(COOKIE_NAME_CASES))) {
            val c = Json.map(one)
            val server =
                ZitadelHostedSession(
                        ZitadelProjectId.of(requireNotNull(Json.text(c["project"]))),
                        ZitadelSecret.of("x"),
                        ZitadelHttp { _, _ -> ZitadelHttpResponse.of(200) },
                        clock,
                    )
                    .forServer(
                        "https://id.example.com",
                        c["secure"] != true,
                        false,
                        false,
                        Duration.ofSeconds(5),
                    )
            assertEquals(c["name"], server.cookieName(null))
            assertEquals(c["shared"], server.sharedCookieName(null))
        }
    }

    @Test
    fun theCookieNameFollowsTheRequest() {
        val cases =
            listOf(
                Case("localhost:3000", null, false, "zitadel_session_abc"),
                Case("app.example.com", null, false, OWN),
                Case("localhost:3000", "https", false, "zitadel_session_abc"),
                Case("localhost:3000", "https", true, OWN),
            )
        for (c in cases) {
            val server =
                live()
                    .forServer(
                        "https://id.example.com",
                        false,
                        true,
                        c.trust,
                        Duration.ofSeconds(5),
                    )
            var request = ZitadelHttpRequest.get("http://${c.host}/")
            val proto = c.proto
            if (proto != null) {
                request = request.withHeader("x-forwarded-proto", proto)
            }
            assertEquals(c.want, server.cookieName(request), c.toString())
        }
    }

    @Test
    fun signOutEndsTheSessionWithItsCSRFToken() {
        val cookies = live().signOut(holding("$OWN=tok"))
        assertEquals(1, cookies.size)
        assertTrue(cookies[0].startsWith("$OWN=") && cookies[0].contains("Max-Age=0"))
        assertTrue(calls.contains("DELETE /api/v1/projects/abc/sessions/me"), calls.toString())
    }

    @Test
    fun signOutRetiresTheSharedSessionOfTheProject() {
        val cases =
            listOf(
                Retire("this project", 200, LIVE, "other", 2),
                Retire("dead", 401, "{}", "other", 2),
                Retire("another project", 403, "{\"code\":\"sess.project_mismatch\"}", "other", 1),
                Retire("no verdict", 500, "{}", "other", 1),
                Retire("a JWT", 401, "{}", "eyJhbGciOiJSUzI1NiJ9.e30.sig", 1),
            )
        for (c in cases) {
            val cookies =
                hosted(c.status, c.body).signOut(holding("$OWN=tok", "$SHARED=${c.shared}"))
            assertEquals(c.want, cookies.size, c.name)
        }
    }

    @Test
    fun aHostedSessionNeedsItsSettings() {
        assertEquals(
            ZitadelErrorCode.CONFIG_INVALID,
            code {
                ZitadelHostedSession(
                    null,
                    ZitadelSecret.of("x"),
                    ZitadelHttp { _, _ -> ZitadelHttpResponse.of(200) },
                    clock,
                )
            },
        )
    }

    @Test
    fun cookiePayloadsAndChunks() {
        for (file in listOf(COOKIE_FILE, RESOURCES_FILE)) {
            for (c in Json.list(Json.map(Json.parse(file))["payloads"]).map { Json.map(it) }) {
                if ("session" == c["purpose"]) {
                    val json = Json.write(c["json"])
                    val session =
                        assertNotNull(
                            ZitadelUserSession.decode(json, FixedClock(epochOf(c["now"]))),
                        )
                    assertEquals(Json.parse(json), Json.parse(session.encode()))
                }
            }
        }
        val file = Json.`object`(COOKIE_FILE)
        val chunk = intOf(file["chunkSize"])
        val max = intOf(file["maxChunks"])
        val big =
            login(clock, "r").toBuilder().claims(mapOf("large" to "x".repeat(2 * chunk))).build()
        val cookies = sourceOf(clock).save(big)
        assertTrue(cookies.size >= 3)
        assertTrue(cookies[0].startsWith("$NAME.1="))
        assertEquals(chunk, cookies[0].split(";")[0].length - "$NAME.1=".length)
        val huge = big.toBuilder().claims(mapOf("large" to "x".repeat(chunk * max))).build()
        assertEquals(ZitadelErrorCode.SESSION_TOO_LARGE, code { sourceOf(clock).save(huge) })
    }

    @Test
    fun cookieCases() {
        val file = Json.`object`(COOKIE_FILE)
        val opener =
            ZitadelSealer(listOf(ZitadelSecret.of(requireNotNull(Json.text(file["secret"])))))
        val payload = payload(file)
        val source =
            ZitadelCookieSession(opener, LIFETIME, FixedClock(epochOf(payload["now"])), true)
        val session = assertNotNull(source.load(holding("$NAME=${payload["sealed"]}")))
        assertEquals("ada", session.userId().value)
        assertEquals("acme", session.team()?.value)
        assertEquals("access-1", session.accessToken().reveal())
        val resource = session.resourceTokens()[ZitadelResourceUrl.of("https://api.example.com")]
        assertEquals("refresh-1", resource?.refreshToken?.reveal())
    }

    @Test
    fun resourceCaseSession() {
        val file = Json.`object`(RESOURCES_FILE)
        val sealer =
            ZitadelSealer(listOf(ZitadelSecret.of(requireNotNull(Json.text(file["secret"])))))
        val payload = payload(file)
        val source =
            ZitadelCookieSession(sealer, LIFETIME, FixedClock(epochOf(payload["now"])), true)
        val session = assertNotNull(source.load(holding("$NAME=${payload["sealed"]}")))
        assertEquals(3, session.requestedResources().size)
        val payroll =
            session.requestedResources()[ZitadelResourceUrl.of("https://payroll.example.com")]
        assertEquals("287456", payroll?.value)
        assertNull(session.resourceTokens()[ZitadelResourceUrl.of("https://calendar.example.com")])
        val saved = source.save(session)[0].split(";")[0].substring(NAME.length + 1)
        val plain = requireNotNull(sealer.open("session", saved))
        assertEquals(
            Json.parse(Json.write(Json.map(payload["json"])["resources"])),
            Json.parse(Json.write(Json.`object`(plain)["resources"])),
        )
    }

    private companion object {
        val LIFETIME = ZitadelLifetime(3600, 14400)
        const val NAME = "__Host-zitadel-session"
        const val OWN = "__Host-zitadel_session_abc"
        const val SHARED = "__Host-zitadel_session"
        private const val PROBE_CASES =
            """[{"name":"live","status":200,"body":{"session_id":"s","project_id":"abc","user_id":"ada","user":{"identifier":"ada@example.com","identifier_property":"email","display":"Ada"}},"verdict":"live"},{"name":"unauthorized","status":401,"body":{"code":"auth.unauthorized"},"verdict":"refused"},{"name":"session not found","status":404,"body":{"code":"sess.not_found"},"verdict":"refused"},{"name":"route not found","status":404,"body":{"code":"req.not_found"},"verdict":"undecided"},{"name":"bare not found","status":404,"body":{},"verdict":"undecided"},{"name":"another project","status":403,"body":{"code":"sess.project_mismatch"},"verdict":"anonymous"},{"name":"forbidden","status":403,"body":{"code":"auth.forbidden"},"verdict":"undecided"},{"name":"answer of another project","status":200,"body":{"session_id":"s","project_id":"abcd","user_id":"ada"},"verdict":"anonymous"},{"name":"no user","status":200,"body":{"session_id":"s","project_id":"abc"},"verdict":"anonymous"},{"name":"not JSON","status":200,"body":"<html>","verdict":"undecided"},{"name":"server error","status":500,"body":{},"verdict":"undecided"},{"name":"rate limit","status":429,"body":{},"verdict":"undecided"}]"""
        private const val COOKIE_NAME_CASES =
            """[{"project":"abc","secure":true,"name":"__Host-zitadel_session_abc","shared":"__Host-zitadel_session"},{"project":"abc","secure":false,"name":"zitadel_session_abc","shared":"zitadel_session"},{"project":"a b;c","secure":true,"name":"__Host-zitadel_session_a%20b%3Bc","shared":"__Host-zitadel_session"}]"""
        private const val COOKIE_FILE =
            """{"cases":[{"plaintext":"{\"sub\":\"ada\"}","purpose":"session","sealed":"AUxfJC7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66"},{"plaintext":"","purpose":"attempt","sealed":"AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo"}],"secret":"0123456789abcdef0123456789abcdef","names":{"session":"__Host-zitadel-session","chunk":"__Host-zitadel-session.{1..9}","attempt":"__Host-zitadel-attempt","logout":"__Host-zitadel-logout"},"chunkSize":4000,"maxChunks":9,"loopbackDropsPrefix":true,"purposes":["session","session-id","attempt","logout","renewal","service-token","mcp-question","mcp-client","dpop-nonce"],"payloads":[{"name":"session","purpose":"session","now":1700000000,"sealed":"AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV","json":{"id":"s1","user_id":"ada","server_session_id":"z1","team":"acme","auth_time":1700000000,"acr":"mfa","amr":["pwd","mfa"],"claims":{"sub":"ada"},"tokens":{"access_token":"access-1","expires_at":1700003600,"refresh_token":"refresh-1","id_token":"id-1"},"resources":{"https://api.example.com":{"access_token":"access-1","expires_at":1700003600,"refresh_token":"refresh-1","id_token":"id-1"}},"created_at":1700000000,"last_used":1700000000}},{"name":"login attempts","purpose":"attempt","now":1700000000,"sealed":"ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX","json":[{"state":"state-1","nonce":"nonce-1","verifier":"verifier-1","return_to":"/home","scopes":["openid","offline_access"],"created_at":1700000000,"team":"acme","assurance":{"mfa":true,"maxAgeSeconds":300,"acrValues":["mfa"]}}]}]}"""
        private const val RESOURCES_FILE =
            """{"audience":[{"accepted":true,"aud":["287456"],"dialect":"v4","name":"v4 with a project","project":"287456","resource":"https://payroll.example.com"},{"accepted":false,"aud":["https://payroll.example.com"],"dialect":"v4","name":"v4 with a project, only the resource","project":"287456","resource":"https://payroll.example.com"},{"accepted":true,"aud":["https://payroll.example.com"],"dialect":"v4","name":"v4 without a project","resource":"https://payroll.example.com"},{"accepted":false,"aud":["287456"],"dialect":"v4","name":"v4 without a project, another audience","resource":"https://payroll.example.com"},{"accepted":false,"aud":["287456"],"dialect":"v5","name":"v5 ignores the project","project":"287456","resource":"https://payroll.example.com"},{"accepted":false,"aud":["https://payroll.example.com/"],"dialect":"v5","name":"a slash is another address","resource":"https://payroll.example.com"}],"payloads":[{"json":{"id":"s1","user_id":"ada","tokens":{"access_token":"access-1","expires_at":1700003600,"refresh_token":"refresh-1"},"resources":{"https://api.example.com":{"access_token":"access-2","expires_at":1700003600},"https://calendar.example.com":{},"https://payroll.example.com":{"project":"287456"}},"created_at":1700000000,"last_used":1700000000},"name":"session","now":1700000000,"purpose":"session","sealed":"AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ"},{"json":[{"state":"state-1","nonce":"nonce-1","verifier":"verifier-1","return_to":"/home","created_at":1700000000,"resources":["https://calendar.example.com","https://payroll.example.com"],"projects":{"https://payroll.example.com":"287456"}}],"name":"login attempts","now":1700000000,"purpose":"attempt","sealed":"AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o"}],"secret":"0123456789abcdef0123456789abcdef"}"""
        private const val LIVE =
            """{"session_id":"s","project_id":"abc","user_id":"ada","expires_at":"2100-01-01T00:00:00Z","user":{"identifier":"ada@example.com","identifier_property":"email","display":"Ada"}}"""
    }
}
