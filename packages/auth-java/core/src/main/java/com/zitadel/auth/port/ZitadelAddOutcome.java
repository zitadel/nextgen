package com.zitadel.auth.port;

/** What {@link ZitadelCache#addWithinLimit} did. */
public enum ZitadelAddOutcome {
    ADDED,
    PRESENT,
    OVER_LIMIT
}
