package com.zitadel.auth.guard;

import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.telemetry.ZitadelAttributes;
import com.zitadel.auth.telemetry.ZitadelTelemetry;
import java.util.LinkedHashMap;
import java.util.function.Supplier;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelUserId;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelOpenedSession;
import com.zitadel.auth.session.ZitadelSessions;
import com.zitadel.auth.session.ZitadelUserSession;
import java.util.ArrayList;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;

/**
 * The state of one request: its sessions, each opened once, and what earlier guards proved.
 * Make one for each request and use it for every guard of that request.
 */
public final class ZitadelGuardContext {
    private final Map<ZitadelSessions, ZitadelOpenedSession> opened = new IdentityHashMap<>();
    private final Map<ZitadelSessions, ZitadelAuthException> undecided = new IdentityHashMap<>();
    ZitadelPrincipal principal;
    ZitadelUserSession session;
    Object owner;
    final Map<ZitadelGuard, ZitadelProceed> passed = new IdentityHashMap<>();
    boolean checked;
    private boolean recording;
    private ZitadelPrincipal approved;
    private ZitadelUserId user;
    private final List<Object> approvers = new ArrayList<>();

    /**
     * The result of a guard behind the others of this request. Guards that run after each other approve one
     * caller, so one that finds another caller is refused with 403.
     */
    public ZitadelGuardResult approve(ZitadelGuard guard, ZitadelGuardResult result) {
        ZitadelGuardResult checked = ZitadelChained.onCaller(approved, result);
        if (user != null && checked instanceof ZitadelProceed proceed && proceed.principal() != null
                && !proceed.principal().id().equals(user)) {
            return ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING);
        }
        if (checked instanceof ZitadelProceed proceed && proceed.principal() != null) {
            approved = proceed.principal();
            approvers.add(guard instanceof ZitadelAllGuards && owner != null ? owner : ZitadelChained.ownerOf(guard));
        }
        return checked;
    }

    /**
     * Approves the caller that a session names. It is false for another caller than the request already has. A
     * session without a principal names its caller by the user.
     */
    public boolean claim(ZitadelPrincipal found, ZitadelUserSession of) {
        if (approved == null) {
            if (user != null && of != null && !user.equals(of.userId())) {
                return false;
            }
            approved = found;
            if (found == null && of != null) {
                user = of.userId();
            }
            return true;
        }
        if (found != null) {
            return ZitadelChained.sameCaller(approved, found);
        }
        return of == null || approved.id().equals(of.userId());
    }

    /** Whether a guard or a session approved a caller of this request. */
    public boolean approved() {
        return approved != null || user != null;
    }

    /** Whether a guard of the same instance as {@code guard} approved the caller. */
    public boolean approvedBy(ZitadelGuard guard) {
        Object owner = ZitadelChained.ownerOf(guard);
        return owner != null && approvers.stream().anyMatch(found -> found == owner);
    }

    /** Runs the decision of a guard in a span. Only the outermost guard of a chain records it. */
    ZitadelGuardResult recorded(ZitadelTelemetry telemetry, ZitadelGuard guard,
            Supplier<ZitadelGuardResult> decision) {
        if (recording) {
            return decision.get();
        }
        recording = true;
        try {
            return telemetry.observe(ZitadelAttributes.SPAN_GUARD_DECIDE, new LinkedHashMap<>(), attributes -> {
                ZitadelGuardResult result = ofOneCaller(decision.get());
                attributes.put(ZitadelAttributes.GUARD_NAME, guard.name());
                attributes.put(ZitadelAttributes.GUARD_RESULT, result.kind());
                if (result instanceof ZitadelRefuse refuse) {
                    attributes.put(ZitadelAttributes.ERROR_CODE, refuse.code().wire());
                }
                return result;
            });
        } finally {
            recording = false;
        }
    }

    /**
     * The result of a guard, refused with 403 when the request already has another caller. It keeps the first one.
     */
    public ZitadelGuardResult ofOneCaller(ZitadelGuardResult result) {
        ZitadelGuardResult found = ZitadelChained.onCaller(approved, result);
        if (!(found instanceof ZitadelProceed proceed) || proceed.principal() == null) {
            return found;
        }
        if (user != null && !proceed.principal().id().equals(user)) {
            return ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING);
        }
        if (approved == null) {
            approved = proceed.principal();
        }
        return found;
    }

    public ZitadelPrincipal principal() {
        return principal;
    }

    public ZitadelUserSession session() {
        return session;
    }

    public ZitadelOpenedSession open(ZitadelSessions sessions, ZitadelHttpRequest request) {
        ZitadelOpenedSession found = opened.get(sessions);
        if (found == null) {
            ZitadelAuthException failed = undecided.get(sessions);
            if (failed != null) {
                throw failed;
            }
            try {
                found = sessions.open(request);
            } catch (ZitadelAuthException e) {
                if (sessions.hosted() != null && e.code() == ZitadelErrorCode.SERVER_UNAVAILABLE) {
                    undecided.put(sessions, e);
                }
                throw e;
            }
            opened.put(sessions, found);
        }
        return found;
    }

    /** The cookies of the opened sessions, {@code Secure} except on loopback. */
    public List<String> cookies(ZitadelHttpRequest request) {
        return secured(request, opened.values().stream().flatMap(found -> found.cookies().stream()).toList());
    }

    /** The cookies with {@code Secure}, except on the own machine. An adapter passes those of a redirect. */
    public static List<String> secured(ZitadelHttpRequest request, List<String> cookies) {
        if (Urls.isLoopback(request.url().getHost())) {
            return cookies;
        }
        return cookies.stream().map(c -> c.toLowerCase(java.util.Locale.ROOT).matches("(?s).*;\\s*secure\\s*(;.*)?")
                ? c : c + "; Secure").toList();
    }
}
