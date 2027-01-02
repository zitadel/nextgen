package com.zitadel.auth.authorize

/**
 * The login start step that asks for an assurance. It checks the assurance when it is built, so an
 * invalid maximum age is refused before any request is made. The ACR values sent are the ACR list
 * of the assurance, or [mfaAcrValues] when the assurance asks for MFA and names no ACR. A null
 * [mfaAcrValues] means `mfa`. The maximum age is sent as `max_age`, and the ACR values as
 * `acr_values`, joined with a space.
 */
class ZitadelAssuranceStep(
    val assurance: ZitadelAssurance,
    mfaAcrValues: List<String>?,
) : ZitadelAuthorizeStep {
    /** The ACR values that satisfy a second factor when the assurance names no ACR. Never empty. */
    val mfaAcrValues: List<String> = mfaAcrValues?.toList() ?: listOf("mfa")

    init {
        assurance.check()
    }

    /**
     * The request with `max_age` and `acr_values` added, as the assurance asks. An assurance that
     * asks for nothing returns the request unchanged.
     */
    override fun prepare(request: ZitadelAuthorizeRequest): ZitadelAuthorizeRequest {
        val values =
            when {
                assurance.acr.isNotEmpty() -> assurance.acr
                assurance.mfa -> mfaAcrValues
                else -> emptyList<String>()
            }
        val maxAge = assurance.maxAgeSeconds
        val next = if (maxAge == null) request else request.with("max_age", maxAge.toString())
        return if (values.isEmpty()) next else next.with("acr_values", values.joinToString(" "))
    }
}
