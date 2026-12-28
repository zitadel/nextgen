package com.zitadel.auth.proof;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.port.ZitadelAddOutcome;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelQuota;

public final class ZitadelReplayGuard {
    private final ZitadelCache cache;

    public ZitadelReplayGuard(ZitadelCache cache) {
        this.cache = cache;
    }

    /** True the first time the value is seen. A failing cache is {@code store_unavailable}. */
    public boolean first(String kind, String value, long lifeSeconds) {
        return first(kind, value, lifeSeconds, null);
    }

    /**
     * As {@link #first(String, String, long)}. A {@code quota} counts the value against an owner: a new value of an
     * owner that is at the limit is {@code proof_limit_reached}.
     */
    public boolean first(String kind, String value, long lifeSeconds, ZitadelQuota quota) {
        String key = "zitadel:replay:" + kind + ":" + Bytes.sha256Url(value);
        long life = Math.max(lifeSeconds, 1);
        ZitadelAddOutcome outcome;
        try {
            if (quota == null) {
                return cache.addIfAbsent(key, life);
            }
            outcome = cache.addWithinLimit(key, life,
                    new ZitadelQuota("zitadel:replay:owner:" + Bytes.sha256Url(quota.owner()), quota.limit()));
        } catch (ZitadelAuthException e) {
            throw e;
        } catch (RuntimeException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE, e);
        }
        if (outcome == ZitadelAddOutcome.ADDED) {
            return true;
        }
        if (outcome == ZitadelAddOutcome.PRESENT) {
            return false;
        }
        throw new ZitadelAuthException(outcome == ZitadelAddOutcome.OVER_LIMIT
                ? ZitadelErrorCode.PROOF_LIMIT_REACHED : ZitadelErrorCode.STORE_UNAVAILABLE);
    }
}
