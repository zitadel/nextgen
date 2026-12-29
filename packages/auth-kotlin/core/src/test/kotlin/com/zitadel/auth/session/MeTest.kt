package com.zitadel.auth.session

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpResponse
import java.time.Duration
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNotNull
import kotlin.test.assertNull

class MeTest {
    private val requests = mutableListOf<String>()
    private var status = 200

    private class FixedClock(epochSecond: Long) : ZitadelClock {
        private val current: Instant = Instant.ofEpochSecond(epochSecond)

        override fun now(): Instant = current
    }

    private fun hosted(): ZitadelHostedSession {
        val http = ZitadelHttp { request, _ ->
            val query = request.url.rawQuery
            val suffix = if (query == null) "" else "?$query"
            requests.add(request.method + " " + request.url.rawPath + suffix)
            ZitadelHttpResponse.json(status, "{}")
        }
        return ZitadelHostedSession(
                ZitadelProjectId.of("abc"),
                ZitadelSecret.of("x"),
                http,
                FixedClock(10_000),
            )
            .forServer("https://id.example.com", false, false, false, Duration.ofSeconds(5))
    }

    private fun login(): ZitadelUserSession {
        val clock = FixedClock(10_000)
        return ZitadelUserSession.builder()
            .id("s1")
            .userId("ada")
            .serverSessionId("z1")
            .claims(mapOf("auth_time" to clock.now().epochSecond))
            .tokens(
                ZitadelTokenSet(
                    ZitadelAccessToken.of("access-old"),
                    clock.now().plusSeconds(600),
                    null,
                    null,
                    emptyList(),
                ),
            )
            .createdAt(clock.now())
            .lastUsed(clock.now())
            .clock(clock)
            .build()
    }

    private fun reader(): ZitadelMe = assertNotNull(hosted().me(login()))

    @Test
    fun meReadCases() {
        val reads = Json.map(Json.parse(ME_READS))
        assertEquals(10, reads.size)
        val reader = reader()
        val methods: Map<String, (ZitadelMe) -> Any?> =
            mapOf(
                "profile" to { me: ZitadelMe -> me.profile(emptyMap()) },
                "userSchema" to { me: ZitadelMe -> me.userSchema(emptyMap()) },
                "sessionDetails" to { me: ZitadelMe -> me.sessionDetails(emptyMap()) },
                "sessions" to { me: ZitadelMe -> me.sessions(emptyMap()) },
                "passkeys" to { me: ZitadelMe -> me.passkeys(emptyMap()) },
                "identityLinks" to { me: ZitadelMe -> me.identityLinks(emptyMap()) },
                "consents" to { me: ZitadelMe -> me.consents(emptyMap()) },
                "passwordState" to { me: ZitadelMe -> me.passwordState(emptyMap()) },
                "accessTokens" to { me: ZitadelMe -> me.accessTokens(emptyMap()) },
                "teams" to { me: ZitadelMe -> me.teams(emptyMap()) },
            )
        for ((name, path) in reads) {
            requests.clear()
            val read = assertNotNull(methods[name])
            assertNotNull(read(reader))
            assertEquals(listOf("GET $path"), requests, name)
        }
    }

    @Test
    fun meSendsTheQueryAndTheNamedProject() {
        reader().sessions(mapOf("limit" to "2", "project_id" to "other"))
        assertEquals(listOf("GET /api/v1/projects/other/users/me/sessions?limit=2"), requests)
    }

    @Test
    fun meFailsWhenTheServerRefuses() {
        val reader = reader()
        val refusals =
            mapOf(
                401 to ZitadelErrorCode.SERVER_REFUSED,
                502 to ZitadelErrorCode.SERVER_UNAVAILABLE,
            )
        for ((answer, want) in refusals) {
            status = answer
            val error = assertFailsWith<ZitadelAuthException> { reader.profile(emptyMap()) }
            assertEquals(want, error.code())
        }
    }

    @Test
    fun meNeedsASession() {
        assertNull(hosted().me(null))
    }

    private companion object {
        private const val ME_READS =
            """{"profile":"/api/v1/projects/abc/users/me","userSchema":"/api/v1/projects/abc/users/me/schema","sessionDetails":"/api/v1/projects/abc/sessions/me","sessions":"/api/v1/projects/abc/users/me/sessions","passkeys":"/api/v1/projects/abc/users/me/passkeys","identityLinks":"/api/v1/projects/abc/users/me/identity_links","consents":"/api/v1/projects/abc/users/me/consents","passwordState":"/api/v1/projects/abc/users/me/password","accessTokens":"/api/v1/platform/users/me/personal_access_tokens","teams":"/api/v1/projects/abc/users/me/teams"}"""
    }
}
