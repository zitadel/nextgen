package com.zitadel.auth.proof;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import java.util.Map;

/** A refused DPoP proof. {@code serverError()} is the RFC 9449 error name. */
public final class ZitadelProofRefusedException extends ZitadelAuthException {
    private final Map<String, String> headers;

    ZitadelProofRefusedException(String name, ZitadelErrorCode code, Map<String, String> headers) {
        super(code, null, null, "RFC 9449", name, null, null);
        this.headers = headers;
    }

    /** Headers for the answer, for example {@code DPoP-Nonce}. */
    public Map<String, String> headers() {
        return headers;
    }
}
