package com.zitadel.auth.port

/**
 * Who a key counts against, and how many unexpired keys that owner can hold. It holds no secret.
 */
data class ZitadelQuota(
    /** The owner that the keys count against. */
    val owner: String,
    /** The most unexpired keys that the owner can hold. */
    val limit: Int,
)
