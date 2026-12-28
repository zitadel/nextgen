package com.zitadel.auth.guard;

import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelUserSession;
import java.net.URI;
import java.util.List;

/** For pages such as the sign-in page: a signed-in user is sent away. */
public final class ZitadelSignedOutGuard implements ZitadelGuard {
    private final ZitadelGuardParts parts;
    private final String redirectTo;

    public ZitadelSignedOutGuard(ZitadelGuardParts parts, String redirectTo) {
        if (!ZitadelAuthConfig.localPath(redirectTo)) {
            throw ZitadelAuthException.config("redirectTo");
        }
        if (parts.sessions() == null) {
            throw ZitadelAuthException.config("sessionSource");
        }
        this.parts = parts;
        this.redirectTo = redirectTo;
    }

    private static boolean pending(URI url) {
        Params query = Params.parse(url.getRawQuery() == null ? "" : url.getRawQuery());
        String purpose = query.get("flow_purpose");
        return List.of("profiling", "reauth", "link_account").contains(purpose == null ? "" : purpose)
                || query.get("auth_request") != null || query.get("flow") != null;
    }

    @Override
    public ZitadelGuardResult decide(ZitadelHttpRequest request, ZitadelGuardContext context) {
        return context.recorded(parts.telemetry(), this, () -> evaluate(request, context));
    }

    private ZitadelGuardResult evaluate(ZitadelHttpRequest request, ZitadelGuardContext context) {
        try {
            ZitadelUserSession session = context.open(parts.sessions(), request).session();
            if (session == null) {
                return ZitadelProceed.anonymous();
            }
            session.accessToken();
            if (pending(request.url())) {
                return new ZitadelProceed(session.principal(parts.dialect()), session);
            }
            if (ZitadelGuards.samePath(URI.create(redirectTo).getPath(), request.url().getPath())) {
                return ZitadelGuards.loop("redirectTo");
            }
            return new ZitadelRedirect(redirectTo, List.of());
        } catch (ZitadelAuthException e) {
            boolean gone = e.code() == ZitadelErrorCode.LOGIN_REQUIRED || e.code() == ZitadelErrorCode.RENEWAL_REFUSED
                    || (parts.sessions().hosted() != null && e.code() == ZitadelErrorCode.SERVER_UNAVAILABLE);
            return gone ? ZitadelProceed.anonymous() : ZitadelRefuse.from(e, false);
        }
    }
}
