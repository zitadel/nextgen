package com.zitadel.auth.policy

/**
 * What the login of a user must prove: [mfa] asks for a second factor, [maxAgeSeconds] asks for a
 * login that is recent enough, and [acr] lists the accepted authentication context classes. Each
 * member may be null.
 */
data class ZitadelLoginRule(val mfa: Boolean?, val maxAgeSeconds: Long?, val acr: List<String>?)
