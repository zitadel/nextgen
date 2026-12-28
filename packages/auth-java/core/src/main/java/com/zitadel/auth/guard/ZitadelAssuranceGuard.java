package com.zitadel.auth.guard;

import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelChallenge;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.util.List;
import java.util.Map;

public final class ZitadelAssuranceGuard extends ZitadelChained {
    private final ZitadelGuardParts parts;
    private final ZitadelAssurance assurance;

    public ZitadelAssuranceGuard(ZitadelGuard first, ZitadelGuardParts parts, ZitadelAssurance assurance) {
        super(first);
        assurance.check();
        this.parts = parts;
        this.assurance = assurance;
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
        ZitadelPrincipal principal = proceed.principal();
        if (principal != null && assurance.met(principal.acr(), principal.amr(), principal.authTime(),
                parts.clock().now(), parts.leewaySeconds(), parts.mfaAcrValues())) {
            return result;
        }
        if (parts.login() != null && ZitadelGuards.pageLoad(request) && proceed.session() != null
                && request.header("authorization") == null) {
            try {
                return parts.login().start(request, ZitadelGuards.target(request), assurance);
            } catch (ZitadelAuthException e) {
                return ZitadelRefuse.from(e, false);
            }
        }
        List<String> values = !assurance.acr().isEmpty() ? assurance.acr()
                : assurance.mfa() ? parts.mfaAcrValues() : null;
        return ZitadelRefuse.of(401, ZitadelErrorCode.ASSURANCE_REQUIRED,
                List.of(ZitadelChallenge.builder().error("insufficient_user_authentication").acrValues(values)
                        .maxAgeSeconds(assurance.maxAgeSeconds()).build()),
                Map.of(), false, null);
    }
}
