package com.zitadel.auth.guard

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.permission.ZitadelObjectRef
import com.zitadel.auth.permission.ZitadelPermissions
import com.zitadel.auth.permission.ZitadelQuestion
import com.zitadel.auth.permission.ZitadelSubject
import com.zitadel.auth.port.ZitadelHttpRequest
import kotlin.coroutines.cancellation.CancellationException

/**
 * Asks the permissions of the instance whether the caller of the chain may do the subject, on the
 * object when one is named, in the team when one is named. A caller that no decider answers, or a
 * decider that is down, is refused. A decider that is down with a temporary error is refused with
 * its own status, and any other failure is a 403. It refuses a subject that no decider answers, an
 * object on a subject that is not an action, and a team that the decider of the subject does not
 * read, all when the guard is built.
 */
class ZitadelPermissionGuard(
    first: ZitadelGuard,
    private val permissions: ZitadelPermissions,
    private val subject: ZitadelSubject,
    private val `object`: ZitadelObjectRef?,
    private val team: ZitadelTeamId?,
) : ZitadelChained(first) {
    init {
        if (!permissions.canAnswer(subject.kind())) {
            throw ZitadelAuthException.config("decider")
        }
        if (`object` != null && subject.kind() != "action") {
            throw ZitadelAuthException.config("object")
        }
        if (team != null && !permissions.readsTeam(subject.kind())) {
            throw ZitadelAuthException.config("team")
        }
    }

    override fun decide(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult = context.recorded(telemetry(), this) { evaluate(request, context) }

    private fun evaluate(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult {
        val result = current(request, context)
        if (result !is ZitadelProceed) {
            return result
        }
        val principal =
            result.principal ?: return ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING)
        try {
            val answers =
                permissions.decide(listOf(ZitadelQuestion(principal, subject, `object`, team)))
            return if (answers.isNotEmpty() && answers[0].allowed) {
                result
            } else {
                ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING)
            }
        } catch (e: ZitadelAuthException) {
            return if (e.temporary()) {
                ZitadelRefuse.from(e, false)
            } else {
                ZitadelRefuse.of(
                    403,
                    ZitadelErrorCode.PERMISSION_MISSING,
                    emptyList(),
                    emptyMap(),
                    false,
                    e,
                )
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: RuntimeException) {
            return ZitadelRefuse.of(
                403,
                ZitadelErrorCode.PERMISSION_MISSING,
                emptyList(),
                emptyMap(),
                false,
                e,
            )
        }
    }
}
