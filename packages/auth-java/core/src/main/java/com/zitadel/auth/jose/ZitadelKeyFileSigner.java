package com.zitadel.auth.jose;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelKeyId;
import com.zitadel.auth.internal.Json;
import java.util.Map;

/** A signer from the JSON key file of a ZITADEL service account or application. */
public final class ZitadelKeyFileSigner extends ZitadelPemSigner {
    private final String subject;

    private ZitadelKeyFileSigner(String pem, String keyId, String subject) {
        super(pem, "RS256", ZitadelKeyId.of(keyId));
        this.subject = subject;
    }

    public static ZitadelKeyFileSigner of(String content) {
        Map<String, Object> file;
        try {
            file = Json.object(content);
        } catch (IllegalArgumentException e) {
            file = Map.of();
        }
        Object subject = file.get("userId") != null ? file.get("userId") : file.get("clientId");
        if (!(file.get("key") instanceof String pem) || !(file.get("keyId") instanceof String keyId)
                || !(subject instanceof String who)) {
            throw ZitadelAuthException.config("keyFile");
        }
        return new ZitadelKeyFileSigner(pem, keyId, who);
    }

    /** The {@code userId} of a service account, or the {@code clientId} of an application. */
    public String subject() {
        return subject;
    }
}
