package com.zitadel.auth.jose;

import java.util.List;

/** What {@link ZitadelJwt#verify} requires of a token. A null member is not checked. */
public record ZitadelJwtExpectation(String issuer, List<String> audiences, List<String> types, boolean requireExpiry) {
    public static ZitadelJwtExpectation any() {
        return new ZitadelJwtExpectation(null, null, null, true);
    }

    public static ZitadelJwtExpectation of(String issuer, String... audiences) {
        return new ZitadelJwtExpectation(issuer, audiences.length == 0 ? null : List.of(audiences), null, true);
    }

    public ZitadelJwtExpectation withTypes(String... value) {
        return new ZitadelJwtExpectation(issuer, audiences, List.of(value), requireExpiry);
    }

    public ZitadelJwtExpectation expiryOptional() {
        return new ZitadelJwtExpectation(issuer, audiences, types, false);
    }
}
