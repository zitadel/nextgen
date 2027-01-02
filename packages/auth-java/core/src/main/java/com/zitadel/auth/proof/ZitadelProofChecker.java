package com.zitadel.auth.proof;

import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.util.Map;

/** Checks that the caller holds the key of the token. */
public interface ZitadelProofChecker {
    /** True when a passing check proves the key that a token is bound to. */
    default boolean bindsKey() {
        return false;
    }

    /** Returns headers for the answer, or throws. */
    Map<String, String> check(ZitadelHttpRequest request, ZitadelClaims claims);
}
