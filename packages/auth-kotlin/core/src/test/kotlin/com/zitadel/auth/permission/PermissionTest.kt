package com.zitadel.auth.permission

import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.dialect.ZitadelV4Dialect
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.jose.ZitadelClaims
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse

class PermissionTest {
    private fun principal(team: Boolean): ZitadelPrincipal {
        val claims =
            linkedMapOf<String, Any>(
                "sub" to "ada",
                "auth_time" to 1L,
                "scope" to "orders:read",
                "urn:zitadel:iam:org:project:roles" to mapOf("admin" to mapOf("acme" to "x")),
            )
        if (team) {
            claims["urn:zitadel:iam:user:resourceowner:id"] = "acme"
        }
        return ZitadelV4Dialect().principal(ZitadelClaims(claims))
    }

    private fun actions(count: Int): ZitadelDecider =
        object : ZitadelDecider {
            override fun answers(): Set<String> = setOf("action")

            override fun decide(questions: List<ZitadelQuestion>): List<ZitadelAnswer> =
                List(count) { ZitadelAnswer.allow() }
        }

    @Test
    fun decide() {
        val ada = principal(true)
        val reference = ZitadelObjectRef("document", "42")
        val questions =
            listOf(
                ZitadelQuestion(ada, ZitadelRole.of("admin"), null, null),
                ZitadelQuestion(ada, ZitadelRole.of("admin"), null, ZitadelTeamId.of("other")),
                ZitadelQuestion(ada, ZitadelScope.of("orders:read"), null, null),
                ZitadelQuestion(ada, ZitadelAction.of("edit"), reference, null),
            )
        val permissions =
            ZitadelPermissions(listOf(ZitadelRoleDecider(), ZitadelScopeDecider(), actions(1)))
        assertEquals(
            listOf(true, false, true, true),
            permissions.decide(questions).map { it.allowed },
        )
        val shortAnswer =
            ZitadelPermissions(listOf(ZitadelRoleDecider(), ZitadelScopeDecider(), actions(0)))
        assertFailsWith<ZitadelAuthException> { shortAnswer.decide(questions) }
        assertFailsWith<ZitadelAuthException> {
            ZitadelPermissions().decide(questions.subList(3, 4))
        }
        assertFailsWith<RuntimeException> { ZitadelScopeDecider().decide(questions.subList(0, 1)) }
    }

    @Test
    fun aRoleNeedsATeam() {
        val got =
            ZitadelRoleDecider()
                .decide(
                    listOf(ZitadelQuestion(principal(false), ZitadelRole.of("admin"), null, null)),
                )
        assertFalse(got[0].allowed)
    }
}
