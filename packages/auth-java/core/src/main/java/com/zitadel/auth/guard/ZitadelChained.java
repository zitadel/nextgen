package com.zitadel.auth.guard;

import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.ZitadelOwned;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.telemetry.ZitadelTelemetry;
import java.util.Arrays;
import java.util.List;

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
            return instance(login.parts());
        }
        if (found instanceof ZitadelRejectGuard reject) {
            return instance(reject.parts());
        }
        return found instanceof ZitadelOwned owned ? owned.owner() : null;
    }

    /** The permissions are one per instance, also for a login guard with its own sign-in options. */
    private static Object instance(ZitadelGuardParts parts) {
        return parts.permissions() != null ? parts.permissions() : parts;
    }

    /** Whether every check of one caller gives the same answer for the other. */
    static boolean sameCaller(ZitadelPrincipal one, ZitadelPrincipal other) {
        return one == other || described(one).equals(described(other));
    }

    private static List<Object> described(ZitadelPrincipal caller) {
        return Arrays.asList(caller.kind(), caller.id(), caller.team(), caller.clientId(), caller.acr(),
                caller.amr(), caller.authTime(), caller.actor(), caller.claims(), caller.scopes(),
                caller.roles(caller.team()));
    }

    /** A guard that found another caller than the chain returns refuses the chain. */
    static ZitadelGuardResult onCaller(ZitadelPrincipal principal, ZitadelGuardResult result) {
        boolean other = principal != null && result instanceof ZitadelProceed proceed && proceed.principal() != null
                && !sameCaller(principal, proceed.principal());
        return other ? ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING) : result;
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
        return onCaller(context.checked ? context.principal : null, find(request, context));
    }

    private ZitadelGuardResult find(ZitadelHttpRequest request, ZitadelGuardContext context) {
        ZitadelProceed passed = context.passed.get(first);
        if (passed != null) {
            return passed;
        }
        if (context.checked && context.owner != null && context.owner == ownerOf(first)) {
            if (first instanceof ZitadelLoginGuard && (context.principal == null
                    || context.principal.kind() == ZitadelPrincipalKind.USER)) {
                return new ZitadelProceed(context.principal, context.session);
            }
            if (first instanceof ZitadelRejectGuard reject && reject.repeats(context.session)) {
                return reject.again(request, context.principal, context.session);
            }
        }
        return first.decide(request, context);
    }
}
