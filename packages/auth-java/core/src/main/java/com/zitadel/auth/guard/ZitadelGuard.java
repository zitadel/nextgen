package com.zitadel.auth.guard;

import com.zitadel.auth.port.ZitadelHttpRequest;

/** Decides about one request. */
@FunctionalInterface
public interface ZitadelGuard {
    ZitadelGuardResult decide(ZitadelHttpRequest request, ZitadelGuardContext context);

    default ZitadelGuardResult decide(ZitadelHttpRequest request) {
        return decide(request, new ZitadelGuardContext());
    }

    /** The name in telemetry. */
    default String name() {
        return getClass().getSimpleName().replaceAll("^Zitadel|Guards?$", "").toLowerCase(java.util.Locale.ROOT);
    }
}
