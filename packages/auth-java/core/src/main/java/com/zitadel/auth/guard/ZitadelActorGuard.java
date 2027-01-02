package com.zitadel.auth.guard;

import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelUserId;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.util.List;

/** Refuses a caller that acts for another user, unless the actor is allowed. */
public final class ZitadelActorGuard extends ZitadelChained {
    private final List<ZitadelUserId> allowed;

    public ZitadelActorGuard(ZitadelGuard first, List<ZitadelUserId> allowed) {
        super(first);
        this.allowed = allowed == null ? List.of() : List.copyOf(allowed);
    }

    @Override
    public ZitadelGuardResult decide(ZitadelHttpRequest request, ZitadelGuardContext context) {
        return context.recorded(telemetry(), this, () -> evaluate(request, context));
    }

    private ZitadelGuardResult evaluate(ZitadelHttpRequest request, ZitadelGuardContext context) {
        ZitadelGuardResult result = current(request, context);
        if (!(result instanceof ZitadelProceed proceed)) {
            return result;
        }
        return proceed.principal() != null
                && (proceed.principal().actor() == null || allowed.contains(proceed.principal().actor()))
                ? result : ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING);
    }
}
