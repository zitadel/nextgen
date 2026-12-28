package com.zitadel.auth.guard;

import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.telemetry.ZitadelAttributes;
import com.zitadel.auth.telemetry.ZitadelTelemetry;
import java.util.LinkedHashMap;
import java.util.function.Supplier;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelOpenedSession;
import com.zitadel.auth.session.ZitadelSessions;
import com.zitadel.auth.session.ZitadelUserSession;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;

/**
 * The state of one request: its session, which is opened once, and what earlier guards proved.
 * Make one for each request and use it for every guard of that request.
 */
public final class ZitadelGuardContext {
    private ZitadelOpenedSession opened;
    private ZitadelAuthException undecided;
    ZitadelPrincipal principal;
    ZitadelUserSession session;
    final Map<ZitadelGuard, ZitadelProceed> passed = new IdentityHashMap<>();
    boolean checked;
    private boolean recording;

    /** Runs the decision of a guard in a span. Only the outermost guard of a chain records it. */
    ZitadelGuardResult recorded(ZitadelTelemetry telemetry, ZitadelGuard guard,
            Supplier<ZitadelGuardResult> decision) {
        if (recording) {
            return decision.get();
        }
        recording = true;
        try {
            return telemetry.observe(ZitadelAttributes.SPAN_GUARD_DECIDE, new LinkedHashMap<>(), attributes -> {
                ZitadelGuardResult result = decision.get();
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

    public ZitadelPrincipal principal() {
        return principal;
    }

    public ZitadelUserSession session() {
        return session;
    }

    public ZitadelOpenedSession open(ZitadelSessions sessions, ZitadelHttpRequest request) {
        if (opened == null) {
            if (undecided != null) {
                throw undecided;
            }
            try {
                opened = sessions.open(request);
            } catch (ZitadelAuthException e) {
                if (sessions.hosted() != null && e.code() == ZitadelErrorCode.SERVER_UNAVAILABLE) {
                    undecided = e;
                }
                throw e;
            }
        }
        return opened;
    }

    /** The cookies of the opened session, {@code Secure} except on loopback. */
    public List<String> cookies(ZitadelHttpRequest request) {
        return secured(request, opened == null ? List.of() : opened.cookies());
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
