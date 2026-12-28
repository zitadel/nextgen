package com.zitadel.auth.guard;

import com.zitadel.auth.telemetry.ZitadelTelemetry;
import com.zitadel.auth.port.ZitadelHttpRequest;

/** A guard that checks more after a first guard. */
abstract class ZitadelChained implements ZitadelGuard {
    final ZitadelGuard first;

    ZitadelChained(ZitadelGuard first) {
        this.first = first;
    }

    static ZitadelGuard authenticating(ZitadelGuard guard) {
        if (guard instanceof ZitadelChained chained) {
            return authenticating(chained.first);
        }
        return guard instanceof ZitadelAllGuards all ? authenticating(all.head()) : guard;
    }

    // The instance whose guard finds the caller. A caller found by another instance is not reused.
    static Object ownerOf(ZitadelGuard guard) {
        ZitadelGuard found = authenticating(guard);
        if (found instanceof ZitadelLoginGuard login) {
            return login.parts();
        }
        return found instanceof ZitadelRejectGuard reject ? reject.parts() : null;
    }

    // The telemetry of the guard that finds the caller; an own guard has none.
    ZitadelTelemetry telemetry() {
        ZitadelGuard found = authenticating(first);
        if (found instanceof ZitadelLoginGuard login) {
            return login.parts().telemetry();
        }
        return found instanceof ZitadelRejectGuard reject ? reject.parts().telemetry() : ZitadelTelemetry.NONE;
    }

    ZitadelGuardResult current(ZitadelHttpRequest request, ZitadelGuardContext context) {
        if (context.checked && context.owner != null && context.owner == ownerOf(first)) {
            ZitadelProceed passed = context.passed.get(first);
            if (passed != null) {
                return passed;
            }
            if (first instanceof ZitadelLoginGuard) {
                return new ZitadelProceed(context.principal, context.session);
            }
            if (first instanceof ZitadelRejectGuard reject && reject.repeats(context.session)) {
                return reject.again(request, context.principal, context.session);
            }
        }
        return first.decide(request, context);
    }
}
