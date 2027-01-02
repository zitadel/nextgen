package com.zitadel.auth.port

/**
 * What [ZitadelCache.addWithinLimit] did: the key was [ADDED], was already [PRESENT], or was
 * refused because its owner is [OVER_LIMIT].
 */
enum class ZitadelAddOutcome {
    ADDED,
    PRESENT,
    OVER_LIMIT,
}
