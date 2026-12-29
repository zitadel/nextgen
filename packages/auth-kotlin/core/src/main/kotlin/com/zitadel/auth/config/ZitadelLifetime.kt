package com.zitadel.auth.config

/**
 * The two session lengths in seconds: the idle timeout, after which a session ends without
 * activity, and the absolute maximum, after which it ends whatever the activity. The configuration
 * checks that both are positive and that the maximum is not shorter than the idle timeout.
 */
data class ZitadelLifetime(val idleSeconds: Long, val maxSeconds: Long)
