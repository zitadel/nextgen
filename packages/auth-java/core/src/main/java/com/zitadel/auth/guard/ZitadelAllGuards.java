package com.zitadel.auth.guard;

import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelUserSession;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** All guards must let the request through, all of them for one caller. */
public final class ZitadelAllGuards implements ZitadelGuard {
    private final List<ZitadelGuard> guards;

    public ZitadelAllGuards(ZitadelGuard... guards) {
        if (guards.length == 0) {
            throw ZitadelAuthException.config("guards");
        }
        this.guards = List.of(guards);
    }

    ZitadelGuard head() {
        return guards.get(0);
    }

    @Override
    public ZitadelGuardResult decide(ZitadelHttpRequest request, ZitadelGuardContext context) {
        ZitadelPrincipal principal = null;
        ZitadelUserSession session = null;
        Object owner = null;
        Map<String, String> headers = new LinkedHashMap<>();
        for (ZitadelGuard guard : guards) {
            ZitadelGuardResult result = ZitadelChained.onCaller(principal != null ? principal
                    : context.checked ? context.principal : null, guard.decide(request, context));
            if (!(result instanceof ZitadelProceed proceed)) {
                return result;
            }
            if (principal == null && proceed.principal() != null) {
                owner = ZitadelChained.ownerOf(guard);
            }
            principal = principal != null ? principal : proceed.principal();
            session = session != null ? session : proceed.session();
            if (proceed.principal() != null) {
                context.passed.put(ZitadelChained.authenticating(guard),
                        new ZitadelProceed(proceed.principal(), proceed.session()));
            }
            if (principal != null) {
                context.principal = principal;
                context.session = session;
                context.owner = owner;
                context.checked = true;
            }
            headers.putAll(proceed.headers());
        }
        return new ZitadelProceed(principal, session, headers);
    }
}
