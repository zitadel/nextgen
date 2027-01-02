package com.zitadel.auth.permission

/**
 * The answer to one permission question: whether it is allowed, and why not when it is denied. The
 * [reason] is null for an allowed answer, and it is a text that the application may show, never a
 * secret.
 */
data class ZitadelAnswer(val allowed: Boolean, val reason: String?) {
    companion object {
        /** An answer that allows the question, with no reason. */
        fun allow(): ZitadelAnswer = ZitadelAnswer(true, null)

        /** An answer that denies the question, with the given reason. */
        fun deny(reason: String): ZitadelAnswer = ZitadelAnswer(false, reason)
    }
}
