package com.zitadel.auth.proof;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.port.ZitadelCache;

public final class ZitadelReplayGuard {
    private final ZitadelCache cache;

    public ZitadelReplayGuard(ZitadelCache cache) {
        this.cache = cache;
    }

    /** True the first time the value is seen. A failing cache is {@code store_unavailable}. */
    public boolean first(String kind, String value, long lifeSeconds) {
        String key = "zitadel:replay:" + kind + ":" + Bytes.sha256Url(value);
        try {
            return cache.addIfAbsent(key, Math.max(lifeSeconds, 1));
        } catch (ZitadelAuthException e) {
            throw e;
        } catch (RuntimeException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE, e);
        }
    }
}
