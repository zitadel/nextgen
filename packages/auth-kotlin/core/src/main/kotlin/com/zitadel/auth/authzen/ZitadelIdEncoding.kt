package com.zitadel.auth.authzen

/**
 * How the IDs of entities are written for the decision point. [NONE] sends them as they are.
 * [OPENFGA] percent-encodes the characters that OpenFGA reserves, so that a type and an ID cannot
 * be confused with each other.
 */
enum class ZitadelIdEncoding {
    NONE,
    OPENFGA,
}
