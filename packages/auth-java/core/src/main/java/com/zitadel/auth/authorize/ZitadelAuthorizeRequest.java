package com.zitadel.auth.authorize;

import com.zitadel.auth.internal.Params;

/** The authorization request being built. The values that are set by a step may be null. */
public record ZitadelAuthorizeRequest(Params params, String state, String nonce, String verifier) {
    public ZitadelAuthorizeRequest with(String... pairs) {
        Params next = new Params(params);
        for (int i = 0; i < pairs.length; i += 2) {
            next.set(pairs[i], pairs[i + 1]);
        }
        return new ZitadelAuthorizeRequest(next, state, nonce, verifier);
    }

    public static String random(com.zitadel.auth.port.ZitadelRandom random) {
        return com.zitadel.auth.internal.Bytes.base64Url(random.bytes(32));
    }
}
