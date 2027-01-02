package com.zitadel.auth.guard

import com.zitadel.auth.port.ZitadelHttpRequest
import java.util.Locale

/**
 * Decides about one request. A guard lets the request go on with [ZitadelProceed], sends a browser
 * to a login with [ZitadelRedirect], or refuses with [ZitadelRefuse]. A guard never passes a
 * request silently: every check it runs is on the caller it is handed, and a refusal names its
 * status and code. The context holds the state of the request, so a guard that runs alone may use a
 * fresh one.
 */
fun interface ZitadelGuard {
    /**
     * Decides about the request in the state of the given context. The context is shared by every
     * guard of the same request, so that the caller of one guard is checked against the caller of
     * the guards before it.
     */
    fun decide(request: ZitadelHttpRequest, context: ZitadelGuardContext): ZitadelGuardResult

    /**
     * Decides about the request with a new context, for a guard that is not part of a chain of
     * guards.
     */
    fun decide(request: ZitadelHttpRequest): ZitadelGuardResult =
        decide(request, ZitadelGuardContext())

    /**
     * The name in telemetry: the simple name of the class in lower case, without its `Zitadel`
     * prefix and its `Guard` or `Guards` suffix.
     */
    fun name(): String =
        javaClass.simpleName.replace(Regex("^Zitadel|Guards?$"), "").lowercase(Locale.ROOT)
}
