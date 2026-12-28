package com.zitadel.auth.dialect;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelIssuer;
import java.util.List;

/** What a verified token must name. {@code tokenType} may be null. */
public record ZitadelExpectation(ZitadelIssuer issuer, List<ZitadelAudience> audiences, String tokenType) {
    public ZitadelExpectation {
        if (issuer == null || audiences == null || audiences.isEmpty() || audiences.stream().anyMatch(java.util.Objects::isNull)) {
            throw ZitadelAuthException.config("expectation");
        }
        audiences = List.copyOf(audiences);
    }

    public ZitadelExpectation(ZitadelIssuer issuer, ZitadelAudience... audiences) {
        this(issuer, java.util.Arrays.asList(audiences), null);
    }
}
