package com.zitadel.auth.policy;

/** Something only the user can do, on a page of this server. {@code ttlSeconds} may be null. */
public record ZitadelUrlQuestion(String path, String message, Long ttlSeconds) {
}
