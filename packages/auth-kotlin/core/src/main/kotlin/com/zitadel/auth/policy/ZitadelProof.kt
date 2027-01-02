package com.zitadel.auth.policy

/**
 * The proof that a rule requires of the caller. [DPOP] means that the token must be bound to a DPoP
 * key, and the bearer form of the token is refused.
 */
enum class ZitadelProof {
    DPOP,
}
