package com.zitadel.auth.dialect

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelIdpId
import com.zitadel.auth.identifier.ZitadelIssuer
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.TestKeys
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.jose.ZitadelJwt
import com.zitadel.auth.resource.ZitadelLocalVerifier
import java.time.Instant
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertTrue

private val ROLES_CASES =
    "[{\"name\":\"v4 user\",\"dialect\":\"v4\",\"claims\":{\"sub\":\"1\",\"client_id\":\"2@shop\",\"amr\"" +
        ":[\"pwd\"],\"urn:zitadel:iam:user:resourceowner:id\":\"acme\",\"urn:zitadel:iam:org:project:roles\":" +
        "{\"admin\":{\"acme\":\"acme.example.com\"},\"reader\":{\"other\":\"other.example.com\"}}},\"kind\":" +
        "\"user\",\"team\":\"acme\",\"roles\":{\"admin\":[\"acme\"],\"reader\":[\"other\"]}},{\"name\":\"v4 t" +
        "oken without login claims\",\"dialect\":\"v4\",\"claims\":{\"sub\":\"1\",\"client_id\":\"2@shop\"}," +
        "\"kind\":\"service\",\"team\":\"\",\"roles\":{}},{\"name\":\"v4 introspected machine\",\"dialect\":" +
        "\"v4\",\"claims\":{\"sub\":\"3\",\"client_id\":\"job\",\"username\":\"job\",\"amr\":[\"pwd\"],\"auth" +
        "_time\":1700000000},\"kind\":\"service\",\"team\":\"\",\"roles\":{}},{\"name\":\"client credentials" +
        "\",\"dialect\":\"v4\",\"claims\":{\"sub\":\"job\",\"client_id\":\"job\",\"amr\":[\"pwd\"]},\"kind\":" +
        "\"service\",\"team\":\"\",\"roles\":{}},{\"name\":\"v4 signed token of a person\",\"dialect\":\"v4\"" +
        ",\"claims\":{\"sub\":\"1\",\"client_id\":\"2\",\"aud\":[\"9\",\"2\",\"7\"]},\"kind\":\"user\",\"team" +
        "\":\"\",\"roles\":{}},{\"name\":\"v4 signed token of a machine\",\"dialect\":\"v4\",\"claims\":{\"su" +
        "b\":\"3\",\"client_id\":\"job\",\"aud\":[\"7\"]},\"kind\":\"service\",\"team\":\"\",\"roles\":{}},{" +
        "\"name\":\"v4 personal access token\",\"dialect\":\"v4\",\"claims\":{\"sub\":\"405716508086960131\"," +
        "\"aud\":[\"405716530299404291\",\"405716530249072643\"]},\"kind\":\"service\",\"team\":\"\",\"roles" +
        "\":{}},{\"name\":\"v4 jwt-bearer machine\",\"dialect\":\"v4\",\"claims\":{\"sub\":\"4057165080869601" +
        "31\",\"client_id\":\"api-user\",\"username\":\"api-user\",\"aud\":[\"405716530249072643\"],\"auth_ti" +
        "me\":1798321896},\"kind\":\"service\",\"team\":\"\",\"roles\":{}},{\"name\":\"v5 user with roles\"," +
        "\"dialect\":\"v5\",\"claims\":{\"sub\":\"u1\",\"client_id\":\"app\",\"sid\":\"z1\",\"team_id\":\"acm" +
        "e\",\"roles\":[\"admin\",\"reader\"]},\"kind\":\"user\",\"team\":\"acme\",\"roles\":{\"admin\":[\"ac" +
        "me\"],\"reader\":[\"acme\"]}},{\"name\":\"v5 service\",\"dialect\":\"v5\",\"claims\":{\"sub\":\"svc" +
        "\",\"client_id\":\"svc\",\"team_id\":\"acme\",\"roles\":[\"writer\"]},\"kind\":\"service\",\"team\":" +
        "\"acme\",\"roles\":{\"writer\":[\"acme\"]}},{\"name\":\"v5 service with its client in the audience\"" +
        ",\"dialect\":\"v5\",\"claims\":{\"sub\":\"svc-id\",\"client_id\":\"job\",\"aud\":[\"job\"]},\"kind\"" +
        ":\"service\",\"team\":\"\",\"roles\":{}}]"

private fun v4(claims: String): ZitadelPrincipal =
    ZitadelV4Dialect()
        .principal(ZitadelClaims(Json.`object`(claims)), ZitadelAccessToken.of("secret-token"))

class DialectTest {
    @Test
    fun roleCases() {
        for (one in Json.list(Json.parse(ROLES_CASES))) {
            val c = Json.map(one)
            val dialect: ZitadelDialect =
                if (c["dialect"] == "v5") ZitadelV5Dialect() else ZitadelV4Dialect()
            val principal =
                dialect.principal(
                    ZitadelClaims(Json.map(c["claims"])),
                    ZitadelAccessToken.of("token"),
                )
            val name = Json.text(c["name"])
            assertEquals(c["kind"], principal.kind.wire(), name)
            assertEquals(c["team"], principal.team?.value ?: "", name)
            val roles = Json.map(c["roles"])
            assertEquals(roles.size, principal.roles().size, name)
            roles.forEach { (role, teams) ->
                Json.texts(teams).forEach { team ->
                    assertTrue(principal.holds(ZitadelRole.of(role), ZitadelTeamId.of(team)), name)
                }
            }
        }
    }

    @Test
    fun v4Principal() {
        val p =
            v4(
                "{\"sub\":\"u\",\"client_id\":\"app\",\"auth_time\":1,\"scope\":\"a b\",\"act\":{\"sub\":\"support\"}," +
                    "\"urn:zitadel:iam:user:resourceowner:id\":\"t1\"," +
                    "\"urn:zitadel:iam:org:project:roles\":{\"admin\":{\"t1\":\"x.com\"}}," +
                    "\"urn:zitadel:iam:org:project:999:roles\":{\"owner\":{\"t1\":\"x.com\"}}}",
            )
        assertEquals("user", p.kind.wire())
        assertEquals("t1", p.team?.value)
        assertTrue(p.hasScope(ZitadelScope.of("b")))
        assertEquals("support", p.actor?.value)
        assertTrue(p.holds(ZitadelRole.of("admin"), ZitadelTeamId.of("t1")))
        assertTrue(p.hasRole(ZitadelRole.of("admin")))
        assertFalse(p.holds(ZitadelRole.of("admin"), ZitadelTeamId.of("t2")))
        assertFalse(p.hasRole(ZitadelRole.of("owner")))
        assertFalse(p.toString().contains("secret-token"))
    }

    @Test
    fun serviceIsNeverTakenForAUser() {
        for (input in
            listOf(
                "{\"sub\":\"job\",\"client_id\":\"job\",\"auth_time\":1}",
                "{\"sub\":\"123\",\"client_id\":\"job\"}",
            )) {
            assertEquals("service", v4(input).kind.wire(), input)
        }
        assertFailsWith<ZitadelAuthException> { v4("{}") }
    }

    @Test
    fun scopes() {
        val got =
            ZitadelV4Dialect()
                .scopes(
                    ZitadelTeamId.of("acme"),
                    ZitadelIdpId.of("entra"),
                    listOf(ZitadelProjectId.of("7")),
                )
                .map { it.value }
        assertTrue(
            got.containsAll(
                listOf(
                    "urn:zitadel:iam:org:id:acme",
                    "urn:zitadel:iam:org:idp:id:entra",
                    "urn:zitadel:iam:org:project:id:7:aud",
                ),
            ),
            got.toString(),
        )
        assertEquals(emptyList<ZitadelScope>(), ZitadelV5Dialect().scopes(null, null, emptyList()))
    }

    @Test
    fun v5PersonWhoseClientIsInTheAudienceHasNoLoginClaim() {
        val p =
            ZitadelV5Dialect()
                .principal(
                    ZitadelClaims(
                        Json.`object`(
                            "{\"sub\":\"u\",\"client_id\":\"app\",\"aud\":[\"app\"]}",
                        ),
                    ),
                )
        assertEquals("user", p.kind.wire())
    }

    @Test
    fun v5PersonWithADelegationHasNoLoginClaim() {
        val p =
            ZitadelV5Dialect()
                .principal(
                    ZitadelClaims(
                        Json.`object`(
                            "{\"sub\":\"u\",\"client_id\":\"app\",\"delegation_id\":\"d\"}",
                        ),
                    ),
                )
        assertEquals("user", p.kind.wire())
    }

    @Test
    fun v5MachineWhoseClientIsItsSubjectIsAService() {
        val p =
            ZitadelV5Dialect()
                .principal(
                    ZitadelClaims(
                        Json.`object`(
                            "{\"sub\":\"app\",\"client_id\":\"app\",\"aud\":[\"app\"]}",
                        ),
                    ),
                )
        assertEquals("service", p.kind.wire())
    }

    @Test
    fun v5Principal() {
        val p =
            ZitadelV5Dialect()
                .principal(
                    ZitadelClaims(
                        Json.`object`(
                            "{\"sub\":\"u\",\"sid\":\"s\",\"team_id\":\"t\",\"roles\":[\"admin\"]}",
                        ),
                    ),
                )
        assertTrue(p.holds(ZitadelRole.of("admin"), ZitadelTeamId.of("t")))
        assertEquals("user", p.kind.wire())
    }

    @Test
    fun expectation() {
        val want =
            ZitadelExpectation(ZitadelIssuer.of("https://i.example"), ZitadelAudience.of("a"))
        assertEquals("https://i.example", want.issuer.value)
        assertEquals(listOf(ZitadelAudience.of("a")), want.audiences)
        assertFailsWith<ZitadelAuthException> {
            ZitadelExpectation(ZitadelIssuer.of("https://i.example"), emptyList(), null)
        }
        val signer = TestKeys.signer()
        val jwt = ZitadelJwt()
        val verifier =
            ZitadelLocalVerifier(
                { { _ -> listOf(signer.publicKey) } },
                ZitadelV4Dialect(),
                jwt,
                null,
            )
        val exp = Instant.now().epochSecond + 60
        mapOf(
                "{\"iss\":\"https://i.example\",\"aud\":\"a\"}" to true,
                "{\"iss\":\"https://i.example\",\"aud\":[\"x\",\"a\"]}" to true,
                "{\"iss\":\"https://i.example\",\"aud\":\"a/\"}" to false,
                "{\"iss\":\"https://i.example/\",\"aud\":\"a\"}" to false,
                "{\"iss\":\"https://i.example\"}" to false,
            )
            .forEach { (claims, ok) ->
                val all = LinkedHashMap<String, Any?>(Json.`object`(claims))
                all["sub"] = "u"
                all["exp"] = exp
                val token = ZitadelAccessToken.of(jwt.sign(all, signer, mapOf("typ" to "at+jwt")))
                if (ok) {
                    verifier.verify(token, want)
                } else {
                    assertFailsWith<ZitadelAuthException>(claims) { verifier.verify(token, want) }
                }
            }
    }

    @Test
    fun aSignedV4TokenIsAUserOnlyWithTheApplicationInItsAudience() {
        mapOf(
                "{\"sub\":\"1\",\"client_id\":\"2\",\"aud\":[\"9\",\"2\",\"7\"]}" to "user",
                "{\"sub\":\"3\",\"client_id\":\"job\",\"aud\":[\"7\"]}" to "service",
                "{\"sub\":\"1\",\"client_id\":\"2\"}" to "service",
                "{\"sub\":\"job\",\"client_id\":\"job\",\"aud\":[\"job\"]}" to "service",
                "{\"sub\":\"1\",\"aud\":[\"7\"]}" to "service",
            )
            .forEach { (claims, kind) -> assertEquals(kind, v4(claims).kind.wire(), claims) }
    }

    @Test
    fun anIntrospectedMachineIsNotAUser() {
        assertEquals(
            "service",
            v4(
                    "{\"sub\":\"3\",\"client_id\":\"job\",\"username\":\"job\",\"amr\":[\"pwd\"]," +
                        "\"auth_time\":1700000000}",
                )
                .kind
                .wire(),
        )
        assertEquals(
            "user",
            v4(
                    "{\"sub\":\"1\",\"client_id\":\"2@shop\",\"username\":\"ada\",\"amr\":[\"pwd\"]," +
                        "\"auth_time\":1700000000}",
                )
                .kind
                .wire(),
        )
    }

    @Test
    fun aUsernameEqualToTheClientKeepsASessionAUser() {
        assertEquals(
            "user",
            v4("{\"sub\":\"1\",\"client_id\":\"ada\",\"username\":\"ada\",\"sid\":\"s\"}")
                .kind
                .wire(),
        )
    }
}
