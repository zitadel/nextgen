package com.zitadel.auth.guard;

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

    ZitadelGuardResult current(ZitadelHttpRequest request, ZitadelGuardContext context) {
        if (context.checked) {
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
