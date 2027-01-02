package com.zitadel.auth.proxy

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.session.ZitadelHostedSession
import com.zitadel.auth.session.ZitadelMe
import com.zitadel.auth.session.ZitadelUserSession
import java.io.IOException
import java.net.URI
import java.net.http.HttpTimeoutException
import java.time.Duration
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue
import org.junit.jupiter.api.Nested

private const val PROXY_PATHS_FORWARDED =
    "[\"/__nextgen/api/v1/projects/abc/sessions/me\",\"/__nextgen/idp/google/callback\",\"/__nextgen/oaut" +
        "h/abc\",\"/__nextgen/oauth/abc/token\",\"/__nextgen/oauth/abc/.well-known/openid-configuration\",\"/" +
        "__nextgen/.well-known/oauth-authorization-server/oauth/abc\",\"/__nextgen/.well-known/openid-configu" +
        "ration/oauth/abc\",\"/.well-known/oauth-authorization-server/__nextgen/oauth/abc\"]"

private const val PROXY_PATHS_REFUSED =
    "[\"/__nextgen/oauth\",\"/__nextgen/oauth/abcd\",\"/__nextgen/oauth/abcd/token\",\"/__nextgen/oauth/a" +
        "b\",\"/__nextgen/.well-known/oauth-authorization-server/oauth/abcd\",\"/__nextgen/.well-known/openid" +
        "-configuration/oauth/abcd\",\"/__nextgen/.well-known/oauth-authorization-server/oauth\",\"/.well-kno" +
        "wn/oauth-authorization-server/__nextgen/oauth/abcd\",\"/.well-known/oauth-authorization-server/__nex" +
        "tgen/oauth/abc/x\",\"/.well-known/oauth-authorization-server/__nextgen/oauth\",\"/__nextgen/%6Fauth/" +
        "abc/token\",\"/__nextgen/oauth/abc/../abcd/token\",\"/__nextgen/oauth/abc%2F..%2Fabcd\",\"/__nextgen" +
        "/admin\"]"

private const val FORWARDED_FOR =
    "[{\"name\":\"not trusted\",\"trust\":false,\"peer\":\"192.0.2.1\",\"sent\":\"203.0.113.9\",\"forward" +
        "ed\":\"192.0.2.1\"},{\"name\":\"trusted\",\"trust\":true,\"peer\":\"192.0.2.1\",\"sent\":\"203.0.113" +
        ".9\",\"forwarded\":\"203.0.113.9, 192.0.2.1\"},{\"name\":\"trusted without a chain\",\"trust\":true," +
        "\"peer\":\"192.0.2.1\",\"sent\":\"\",\"forwarded\":\"192.0.2.1\"}]"

private const val ME_READS =
    "{\"profile\":\"/api/v1/projects/abc/users/me\",\"userSchema\":\"/api/v1/projects/abc/users/me/schema" +
        "\",\"sessionDetails\":\"/api/v1/projects/abc/sessions/me\",\"sessions\":\"/api/v1/projects/abc/users" +
        "/me/sessions\",\"passkeys\":\"/api/v1/projects/abc/users/me/passkeys\",\"identityLinks\":\"/api/v1/p" +
        "rojects/abc/users/me/identity_links\",\"consents\":\"/api/v1/projects/abc/users/me/consents\",\"pass" +
        "wordState\":\"/api/v1/projects/abc/users/me/password\",\"accessTokens\":\"/api/v1/platform/users/me/" +
        "personal_access_tokens\",\"teams\":\"/api/v1/projects/abc/users/me/teams\"}"

private const val COOKIE_NAME_CASES =
    "[{\"project\":\"abc\",\"secure\":true,\"name\":\"__Host-zitadel_session_abc\",\"shared\":\"__Host-zi" +
        "tadel_session\"},{\"project\":\"abc\",\"secure\":false,\"name\":\"zitadel_session_abc\",\"shared\":" +
        "\"zitadel_session\"},{\"project\":\"a b;c\",\"secure\":true,\"name\":\"__Host-zitadel_session_a%20b%" +
        "3Bc\",\"shared\":\"__Host-zitadel_session\"}]"

private const val PROBE_CASES =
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
        "ndecided\"},{\"name\":\"rate limit\",\"status\":429,\"body\":{},\"verdict\":\"undecided\"}]"

private const val APP = "https://app.example.com"
private const val EXCHANGE = "/__nextgen/api/v1/projects/abc/sessions/exchange"
private const val PROBE = "/__nextgen/api/v1/projects/abc/sessions/me"
private const val OWN = "__Host-zitadel_session_abc"
private const val SHARED = "__Host-zitadel_session"
private const val ANSWER =
    "{\"session_id\":\"s\",\"project_id\":\"abc\",\"user_id\":\"ada\"," +
        "\"expires_at\":\"2100-01-01T00:00:00Z\"}"

private fun strings(text: String): List<String> =
    Json.list(Json.parse(text)).mapNotNull { it as? String }

private fun objects(text: String): List<Map<String, Any?>> =
    Json.list(Json.parse(text)).map { Json.map(it) }

private class FixedClock(epochSecond: Long) : ZitadelClock {
    private val instant: Instant = Instant.ofEpochSecond(epochSecond)

    override fun now(): Instant = instant
}

private class ScriptedTransport : ZitadelHttp {
    private val answers = ArrayDeque<ZitadelHttpResponse>()
    private val sent = ArrayList<ZitadelHttpRequest>()

    fun answer(response: ZitadelHttpResponse): ScriptedTransport {
        answers.addLast(response)
        return this
    }

    fun requests(): List<ZitadelHttpRequest> = sent.toList()

    override fun send(request: ZitadelHttpRequest, timeout: Duration): ZitadelHttpResponse {
        sent.add(request)
        return answers.removeFirstOrNull() ?: throw IOException("No answer is queued.")
    }
}

private class World {
    var app: String? = "$APP/auth/callback"
    var loginPath: String? = null
    var trust = false
    var timeout: Duration = Duration.ofSeconds(5)
    var peer: String? = null
    var project = "abc"
    var reply: ZitadelHttp = ZitadelHttp { _, _ -> ZitadelHttpResponse.of(200, "ok") }
    val got = ArrayList<ZitadelHttpRequest>()
    val limits = ArrayList<Duration>()

    fun call(
        method: String,
        path: String,
        headers: Map<String, String>,
        body: String? = null,
    ): ZitadelHttpResponse {
        got.clear()
        val transport = ZitadelHttp { request, limit ->
            got.add(request)
            limits.add(limit)
            reply.send(request, limit)
        }
        val hosted =
            ZitadelHostedSession(
                    ZitadelProjectId.of(project),
                    ZitadelSecret.of("project-secret"),
                    transport,
                    FixedClock(1_800_000_000L),
                )
                .forServer("https://zitadel.example.com", false, app == null, trust, timeout)
        val proxy =
            ZitadelHostedProxy(
                hosted,
                "https://zitadel.example.com",
                app,
                loginPath,
                clientAddress = { peer },
            )
        var request = ZitadelHttpRequest.of(method, "http://app.internal$path")
        for ((name, value) in headers) {
            request = request.withHeader(name, value)
        }
        if (method != "GET") {
            request = request.withBody(body ?: "{}")
        }
        return proxy.handle(request)
    }

    fun get(path: String): ZitadelHttpResponse = call("GET", path, emptyMap())

    fun sent(name: String): String? = got[0].header(name)
}

class ProxyTest {
    private val http = ScriptedTransport()

    private fun hosted(project: String): ZitadelHostedSession =
        ZitadelHostedSession(
            ZitadelProjectId.of(project),
            ZitadelSecret.of("project-secret"),
            http,
            FixedClock(1_800_000_000L),
        )

    private fun proxy(trust: Boolean, peer: String?): ZitadelHostedProxy {
        val hosted =
            hosted("abc")
                .forServer(
                    "https://zitadel.example.com",
                    false,
                    false,
                    trust,
                    Duration.ofSeconds(5),
                )
        return ZitadelHostedProxy(
            hosted,
            "https://zitadel.example.com",
            APP,
            "/login",
            clientAddress = { peer },
        )
    }

    private fun readsOf(me: ZitadelMe): Map<String, () -> Any?> =
        mapOf(
            "profile" to { me.profile(emptyMap()) },
            "userSchema" to { me.userSchema(emptyMap()) },
            "sessionDetails" to { me.sessionDetails(emptyMap()) },
            "sessions" to { me.sessions(emptyMap()) },
            "passkeys" to { me.passkeys(emptyMap()) },
            "identityLinks" to { me.identityLinks(emptyMap()) },
            "consents" to { me.consents(emptyMap()) },
            "passwordState" to { me.passwordState(emptyMap()) },
            "accessTokens" to { me.accessTokens(emptyMap()) },
            "teams" to { me.teams(emptyMap()) },
        )

    @Nested
    inner class AProbeAnswerThatIsTooLargeIsNotKept {
        @Test
        fun answers502AndCopiesNothing() {
            val world = World()
            world.reply = ZitadelHttp { _, _ ->
                ZitadelHttpResponse.of(200, "x".repeat((1 shl 20) + 1))
            }
            val response = world.call("GET", PROBE, mapOf("cookie" to "$SHARED=tok"))
            assertEquals(502, response.status)
            assertEquals(emptyList(), response.headerValues("set-cookie"))
        }
    }

    @Nested
    inner class ProxyPathCases {
        @Test
        fun forwardsOnlyTheSharedPaths() {
            val proxy = proxy(false, "192.0.2.1")
            for (path in strings(PROXY_PATHS_FORWARDED)) {
                val before = http.requests().size
                http.answer(ZitadelHttpResponse.of(200))
                proxy.handle(ZitadelHttpRequest.get("$APP$path"))
                assertEquals(before + 1, http.requests().size, path)
            }
            for (path in strings(PROXY_PATHS_REFUSED)) {
                val before = http.requests().size
                proxy.handle(ZitadelHttpRequest.get("$APP$path"))
                assertEquals(before, http.requests().size, path)
            }
        }

        @Test
        fun answersWith404() {
            for (path in listOf("/other", "/__nextgen", "/__nextgen/api%2fv1/x")) {
                assertEquals(404, World().get(path).status, path)
            }
        }
    }

    @Nested
    inner class AnotherIssuerIsRefusedLikeTheServerRefusesIt {
        @Test
        fun answersAsZITADELDoes() {
            val response = World().get("/__nextgen/oauth/abcd/token")
            assertEquals("no-store", response.header("cache-control"))
            assertEquals(
                mapOf(
                    "error" to "invalid_request",
                    "error_description" to "no authorization server at this issuer",
                ),
                Json.`object`(response.text()),
            )
        }
    }

    @Nested
    inner class TheMetadataOutsideTheReservedPathIsAsked {
        @Test
        fun asksForTheMetadataOfTheProject() {
            val world = World()
            world.get("/.well-known/oauth-authorization-server/__nextgen/oauth/abc")
            assertEquals("/.well-known/oauth-authorization-server/oauth/abc", world.got[0].url.path)
        }
    }

    @Nested
    inner class TheServerIsToldHowItWasReached {
        @Test
        fun replacesWhatTheCallerSays() {
            val world = World()
            world.loginPath = "/sign-in?lang=de"
            world.call(
                "GET",
                PROBE,
                mapOf(
                    "x-zitadel-login-path" to "/evil",
                    "x-zitadel-user" to "admin",
                    "x-forwarded-host" to "evil.example",
                    "x-zitadel-csrf" to "c",
                ),
            )
            assertEquals("/sign-in", world.sent("x-zitadel-login-path"))
            assertNull(world.sent("x-zitadel-user"))
            assertEquals("c", world.sent("x-zitadel-csrf"))
            assertEquals("/__nextgen", world.sent("x-forwarded-prefix"))
            assertEquals("app.example.com", world.sent("x-forwarded-host"))
            assertEquals("https", world.sent("x-forwarded-proto"))
        }
    }

    @Nested
    inner class TheLoginPathIsSlashLoginByDefault {
        @Test
        fun tellsZITADELLogin() {
            val world = World()
            world.get(PROBE)
            assertEquals("/login", world.sent("x-zitadel-login-path"))
        }
    }

    @Nested
    inner class WithoutAFixedAddressTheRequestNamesIt {
        @Test
        fun readsTheHeadersOnlyWhenTheyAreTrusted() {
            for ((trust, host, proto) in
                listOf(
                    Triple(false, "app.internal", "http"),
                    Triple(true, "app.example.com", "https"),
                )) {
                val world = World()
                world.app = null
                world.trust = trust
                world.call(
                    "GET",
                    PROBE,
                    mapOf("x-forwarded-host" to "app.example.com", "x-forwarded-proto" to "https"),
                )
                assertEquals(host, world.sent("x-forwarded-host"))
                assertEquals(proto, world.sent("x-forwarded-proto"))
            }
        }
    }

    @Nested
    inner class ForwardedForCases {
        @Test
        fun setsTheSharedForwardedForChain() {
            for (case in objects(FORWARDED_FOR)) {
                val name = case["name"] as? String
                val sentFor = case["sent"] as? String ?: ""
                http.answer(ZitadelHttpResponse.of(200))
                var request = ZitadelHttpRequest.get("$APP/__nextgen/oauth/abc/token")
                if (sentFor.isNotEmpty()) {
                    request = request.withHeader("x-forwarded-for", sentFor)
                }
                proxy(case["trust"] == true, case["peer"] as? String).handle(request)
                val sent = http.requests().last()
                assertEquals(case["forwarded"], sent.header("x-forwarded-for"), name)
            }
        }

        @Test
        fun sendsThePeerTheAdapterSaw() {
            val hosted =
                hosted("abc")
                    .forServer(
                        "https://zitadel.example.com",
                        false,
                        false,
                        false,
                        Duration.ofSeconds(5),
                    )
            val proxy =
                ZitadelHostedProxy(hosted, "https://zitadel.example.com", APP, "/login", null)
            http.answer(ZitadelHttpResponse.json(200, "{}"))
            val request =
                ZitadelHttpRequest(
                    "GET",
                    URI.create("$APP/__nextgen/api/v1/x"),
                    emptyMap(),
                    null,
                    "::ffff:192.0.2.7",
                )
            proxy.handle(request)
            assertEquals("192.0.2.7", http.requests()[0].header("x-forwarded-for"))
        }
    }

    @Nested
    inner class TheExchangeGetsTheSecretOfTheProject {
        @Test
        fun addsIt() {
            for ((header, value) in
                listOf(
                    "sec-fetch-site" to "same-origin",
                    "origin" to APP,
                    "x-none" to "a",
                )) {
                val world = World()
                world.call("POST", EXCHANGE, mapOf(header to value))
                assertEquals("Bearer project-secret", world.sent("authorization"), header)
            }
        }

        @Test
        fun addsItForAProjectIDThatAPathEscapes() {
            val world = World()
            world.project = "a b"
            world.call("POST", "/__nextgen/api/v1/projects/a%20b/sessions/exchange", emptyMap())
            assertEquals("Bearer project-secret", world.sent("authorization"))
        }
    }

    @Nested
    inner class OtherCallsDoNotGetTheSecret {
        @Test
        fun givesNone() {
            val cases =
                listOf(
                    Triple("POST", EXCHANGE, "sec-fetch-site" to "cross-site"),
                    Triple("POST", EXCHANGE, "origin" to "https://evil.example"),
                    Triple("GET", EXCHANGE, "x-none" to "a"),
                    Triple("POST", PROBE, "x-none" to "a"),
                    Triple(
                        "POST",
                        "/__nextgen/api/v1/projects/abcd/sessions/exchange",
                        "sec-fetch-site" to "same-origin",
                    ),
                )
            for ((method, path, header) in cases) {
                val world = World()
                world.call(method, path, mapOf(header))
                assertEquals(1, world.got.size, path)
                assertNull(world.sent("authorization"), path)
            }
        }
    }

    @Nested
    inner class TheAuthorizationOfTheCallerPasses {
        @Test
        fun keepsIt() {
            for (path in listOf(EXCHANGE, "/__nextgen/oauth/abc/token")) {
                val world = World()
                world.call(
                    "POST",
                    path,
                    mapOf("authorization" to "Bearer mine", "proxy-authorization" to "Basic eA=="),
                )
                assertEquals("Bearer mine", world.sent("authorization"), path)
                assertNull(world.sent("proxy-authorization"), path)
            }
        }
    }

    @Nested
    inner class OnlyTheOwnSessionCookieGoesUp {
        @Test
        fun passesNoCookieOrHeaderThatMustNotReachZITADEL() {
            val world = World()
            world.call(
                "POST",
                EXCHANGE,
                mapOf(
                    "connection" to "x-foo",
                    "x-foo" to "hop",
                    "cookie" to
                        "$OWN=tok; $SHARED=planted; __Host-zitadel-session=lib; zitadel_session_x=1; " +
                            "app=1; __Host-_zsso=s",
                ),
            )
            assertNull(world.sent("x-foo"))
            assertEquals("__Host-_zsso=s; $SHARED=tok", world.sent("cookie"))
        }
    }

    @Nested
    inner class TheSharedCookieGoesUpWithTheSessionProbeOnly {
        @Test
        fun handles() {
            for ((path, expected) in
                listOf(
                    PROBE to "$SHARED=console",
                    "/__nextgen/api/v1/projects/abc/users/me" to null,
                )) {
                val world = World()
                world.call("GET", path, mapOf("cookie" to "$SHARED=console"))
                assertEquals(expected, world.sent("cookie"), path)
            }
        }

        @Test
        fun readsTheSharedPaths() {
            val reads = Json.map(Json.parse(ME_READS))
            val hosted =
                hosted("abc")
                    .forServer(
                        "https://zitadel.example.com",
                        false,
                        false,
                        false,
                        Duration.ofSeconds(5),
                    )
            val now = Instant.ofEpochSecond(1_800_000_000L)
            val session =
                ZitadelUserSession.builder()
                    .id("s")
                    .userId("ada")
                    .tokens(
                        ZitadelTokenSet(
                            ZitadelAccessToken.of("opaque"),
                            null,
                            null,
                            null,
                            emptyList(),
                        ),
                    )
                    .createdAt(now)
                    .lastUsed(now)
                    .build()
            val actions = readsOf(checkNotNull(hosted.me(session)))
            for ((name, path) in reads) {
                http.answer(ZitadelHttpResponse.json(200, "{}"))
                checkNotNull(actions[name]).invoke()
                val url = http.requests().last().url
                assertEquals(path, url.path, name)
            }
        }
    }

    @Nested
    inner class TheCookieOfTheServerBecomesTheOneOfTheApplication {
        @Test
        fun renamesItAndKeepsItOutOfCaches() {
            val world = World()
            world.reply = ZitadelHttp { _, _ ->
                ZitadelHttpResponse.of(200)
                    .addHeader(
                        "set-cookie",
                        "$SHARED=new; Path=/x; Domain=id.example.com; Max-Age=60",
                    )
                    .addHeader("set-cookie", "zitadel_session_other=x")
            }
            val response = world.call("POST", EXCHANGE, emptyMap())
            assertEquals(
                listOf("$OWN=new; Path=/; Max-Age=60; HttpOnly; SameSite=Lax; Secure"),
                response.headerValues("set-cookie"),
            )
            assertEquals("private, no-store", response.header("cache-control"))
        }

        @Test
        fun namesTheCookiesAsShared() {
            for (case in objects(COOKIE_NAME_CASES)) {
                val secure = case["secure"] == true
                val hosted =
                    hosted(case["project"] as? String ?: "")
                        .forServer(
                            "https://zitadel.example.com",
                            !secure,
                            false,
                            false,
                            Duration.ofSeconds(5),
                        )
                assertEquals(case["name"], hosted.cookieName(null))
                assertEquals(case["shared"], hosted.sharedCookieName(null))
            }
        }
    }

    @Nested
    inner class AnAnswerWithoutACookieKeepsItsCacheControl {
        @Test
        fun leavesTheAnswerCacheable() {
            val world = World()
            world.reply = ZitadelHttp { _, _ ->
                ZitadelHttpResponse.of(200, "x").withHeader("cache-control", "public, max-age=60")
            }
            assertEquals(
                "public, max-age=60",
                world.get("/__nextgen/api/v1/x").header("cache-control"),
            )
        }
    }

    @Nested
    inner class AProbedSharedSessionIsCopied {
        @Test
        fun copiesTheSessionAndPassesTheAnswerOn() {
            val world = World()
            world.reply = ZitadelHttp { _, _ -> ZitadelHttpResponse.json(200, ANSWER) }
            val response = world.call("GET", PROBE, mapOf("cookie" to "$SHARED=tok"))
            val cookie = response.headerValues("set-cookie")[0]
            assertTrue(Regex("$OWN=tok; .*Max-Age=[1-9].*").matches(cookie), cookie)
            assertEquals("private, no-store", response.header("cache-control"))
            assertEquals(ANSWER, response.text())
        }

        @Test
        fun readsTheSharedProbeAnswers() {
            for (case in objects(PROBE_CASES)) {
                val name = case["name"] as? String ?: ""
                val status = (case["status"] as? Number)?.toInt() ?: 0
                http.answer(ZitadelHttpResponse.json(status, Json.write(case["body"])))
                val hosted =
                    hosted("abc")
                        .forServer(
                            "https://zitadel.example.com",
                            false,
                            false,
                            false,
                            Duration.ofSeconds(5),
                        )
                val request =
                    ZitadelHttpRequest.get("$APP/")
                        .withHeader(
                            "cookie",
                            "__Host-zitadel_session_abc=opaque-${name.hashCode()}",
                        )
                val got =
                    try {
                        val opened = hosted.probe(request)
                        when {
                            opened.session != null -> "live"
                            opened.cookies.isEmpty() -> "anonymous"
                            else -> "refused"
                        }
                    } catch (e: ZitadelAuthException) {
                        "undecided"
                    }
                val verdict = case["verdict"] as? String ?: ""
                assertTrue(verdict.startsWith(got) || got == verdict, "$name: $got")
            }
        }
    }

    @Nested
    inner class SigningInOrOutRetiresTheSharedSession {
        @Test
        fun handles() {
            val cases =
                listOf(
                    Triple("POST" to EXCHANGE, "abc" to true, false),
                    Triple("DELETE" to PROBE, "abc" to true, true),
                    Triple("DELETE" to PROBE, "abcd" to false, false),
                )
            for ((route, projectCase, revoked) in cases) {
                val (method, path) = route
                val (project, cleared) = projectCase
                val world = World()
                world.reply = ZitadelHttp { request, _ ->
                    when (request.method) {
                        "POST" -> ZitadelHttpResponse.of(200).addHeader("set-cookie", "$SHARED=new")
                        "DELETE" -> ZitadelHttpResponse.of(204)
                        else ->
                            ZitadelHttpResponse.json(
                                200,
                                if (request.url.path.endsWith("/csrf")) {
                                    "{\"csrf_token\":\"c\"}"
                                } else {
                                    "{\"project_id\":\"$project\",\"user_id\":\"ada\"}"
                                },
                            )
                    }
                }
                val response = world.call(method, path, mapOf("cookie" to "$SHARED=old"))
                assertEquals(
                    cleared,
                    response.headerValues("set-cookie").any {
                        it.startsWith("$SHARED=; Path=/; Max-Age=0")
                    },
                    project,
                )
                assertEquals(revoked, world.got.drop(1).any { it.method == "DELETE" }, project)
            }
        }
    }

    @Nested
    inner class ARedirectStaysOnTheApplication {
        @Test
        fun movesTheRedirect() {
            for ((location, expected) in
                listOf(
                    "https://evil.example.com//x?a=1" to "/x?a=1",
                    "next?flow=1" to "/__nextgen/idp/google/next?flow=1",
                    "javascript:alert(1)" to null,
                    "" to null,
                )) {
                val world = World()
                world.reply = ZitadelHttp { _, _ ->
                    ZitadelHttpResponse.of(200, "ok").withHeader("location", location)
                }
                assertEquals(
                    expected,
                    world.get("/__nextgen/idp/google/callback").header("location"),
                    location,
                )
            }
        }

        @Test
        fun movesARedirectOfTheHeadersAlone() {
            val headers =
                ZitadelProxyHeaders(OWN, URI.create("https://a.example"), null, null, false, null)
            val moved =
                headers.response(
                    ZitadelHttpResponse.of(200)
                        .withHeader("location", "https://evil.example/ui/login?a=1"),
                    ZitadelHttpRequest.get("https://a.example/__nextgen/api/v1/x"),
                )
            assertEquals("/ui/login?a=1", moved.header("location"))
        }
    }

    @Nested
    inner class ASlowServerIsCutOff {
        @Test
        fun answers502AfterTheTimeLimit() {
            val world = World()
            world.timeout = Duration.ofMillis(10)
            world.reply = ZitadelHttp { _, _ -> throw HttpTimeoutException("slow") }
            assertEquals(502, world.get(PROBE).status)
            assertEquals(listOf(Duration.ofMillis(10)), world.limits)
        }

        @Test
        fun answers413ForALargeBody() {
            val body = "x".repeat((1 shl 20) + 1)
            assertEquals(413, World().call("POST", "/__nextgen/api/v1/x", emptyMap(), body).status)
        }
    }
}
