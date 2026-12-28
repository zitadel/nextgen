package com.zitadel.auth.guard;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelChallenge;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.proof.ZitadelProofChecker;
import com.zitadel.auth.resource.ZitadelBinding;
import com.zitadel.auth.resource.ZitadelSentToken;
import com.zitadel.auth.session.ZitadelUserSession;
import java.util.List;
import java.util.Map;
import java.util.Objects;

/** Refuses with a status instead of a redirect; accepts a token or the session. */
public final class ZitadelRejectGuard implements ZitadelGuard {
    private final ZitadelGuardParts parts;
    private final ZitadelRejectOptions options;
    private final List<ZitadelPrincipalKind> callers;

    public ZitadelRejectGuard(ZitadelGuardParts parts, ZitadelRejectOptions options) {
        this.parts = parts;
        this.options = options == null ? ZitadelRejectOptions.none() : options;
        this.callers = this.options.callers() == null ? List.of(ZitadelPrincipalKind.USER) : this.options.callers();
        if (callers.isEmpty()) {
            throw ZitadelAuthException.config("callers");
        }
        if (this.options.expectation() == null && callers.contains(ZitadelPrincipalKind.SERVICE)) {
            throw ZitadelAuthException.config("expectation");
        }
        List<ZitadelProofChecker> proofs = this.options.proofs();
        if (proofs != null && (this.options.proofAddress() == null
                || !Urls.isSecure(this.options.proofAddress().value()) || this.options.expectation() == null
                || proofs.isEmpty() || proofs.stream().anyMatch(Objects::isNull))) {
            throw ZitadelAuthException.config("proofs");
        }
    }

    private List<ZitadelProofChecker> checkers() {
        return options.proofs() == null ? List.of() : options.proofs();
    }

    private List<ZitadelChallenge> challenges(String scheme, String error) {
        return ZitadelBinding.challenges(ZitadelChallenge.builder().error(error).build(), scheme, checkers());
    }

    ZitadelGuardParts parts() {
        return parts;
    }

    @Override
    public ZitadelGuardResult decide(ZitadelHttpRequest request, ZitadelGuardContext context) {
        return context.recorded(parts.telemetry(), this, () -> evaluate(request, context));
    }

    private ZitadelGuardResult evaluate(ZitadelHttpRequest request, ZitadelGuardContext context) {
        if (options.expectation() != null) {
            ZitadelSentToken sent = ZitadelSentToken.read(request);
            if (sent.invalid()) {
                return invalid(sent);
            }
            if (!sent.scheme().isEmpty()) {
                return token(request, sent);
            }
        }
        try {
            ZitadelUserSession session = parts.sessions() == null ? null
                    : context.open(parts.sessions(), request).session();
            if (session != null) {
                session.accessToken();
            }
            if (session == null) {
                return loginRequired();
            }
            ZitadelPrincipal principal = session.principal(parts.dialect());
            ZitadelRefuse refused = ZitadelGuards.crossSite(request, parts.sessions(), options.problemDetails());
            return refused != null ? refused : pass(new ZitadelProceed(principal, session));
        } catch (ZitadelAuthException e) {
            if (e.code() == ZitadelErrorCode.RENEWAL_REFUSED || e.code() == ZitadelErrorCode.LOGIN_REQUIRED) {
                return loginRequired();
            }
            return ZitadelRefuse.from(e, options.problemDetails());
        }
    }

    boolean repeats(ZitadelUserSession session) {
        return options.proofs() == null && (parts.sessions() != null || session == null);
    }

    ZitadelGuardResult again(ZitadelHttpRequest request, ZitadelPrincipal principal, ZitadelUserSession session) {
        if (options.expectation() != null) {
            ZitadelSentToken sent = ZitadelSentToken.read(request);
            if (sent.invalid()) {
                return invalid(sent);
            }
            if (!sent.scheme().isEmpty()) {
                Object verified = verify(sent);
                if (verified instanceof ZitadelRefuse refuse) {
                    return refuse;
                }
            }
        }
        return pass(new ZitadelProceed(principal, session));
    }

    private ZitadelRefuse invalid(ZitadelSentToken sent) {
        return ZitadelRefuse.of(400, ZitadelErrorCode.TOKEN_INVALID, challenges(sent.scheme(), "invalid_request"),
                Map.of(), options.problemDetails(), null);
    }

    private Object verify(ZitadelSentToken sent) {
        try {
            if (sent.token() == null) {
                return loginRequired();
            }
            return parts.verifier().verify(ZitadelAccessToken.of(sent.token()), options.expectation());
        } catch (ZitadelAuthException e) {
            ZitadelRefuse refused = ZitadelRefuse.from(e, options.problemDetails());
            return refused.status() != 401 ? refused : ZitadelRefuse.of(401, refused.code(),
                    challenges(sent.scheme(), "invalid_token"), Map.of(), options.problemDetails(), e);
        }
    }

    private ZitadelGuardResult token(ZitadelHttpRequest request, ZitadelSentToken sent) {
        Object verified = verify(sent);
        if (verified instanceof ZitadelRefuse refused) {
            return refused;
        }
        ZitadelPrincipal principal = (ZitadelPrincipal) verified;
        ZitadelBinding.Result result = ZitadelBinding.check(request,
                options.proofAddress() == null ? null : options.proofAddress().value(), sent.scheme(),
                principal.claims(), checkers());
        ZitadelBinding.Refused refused = result.refused();
        if (refused != null) {
            return refused.status() == 503 ? ZitadelRefuse.from(refused.cause(), options.problemDetails())
                    : ZitadelRefuse.of(401, refused.code(), challenges(sent.scheme(), refused.name()),
                            result.headers(), options.problemDetails(), refused.cause());
        }
        return pass(new ZitadelProceed(principal, null, result.headers()));
    }

    private ZitadelRefuse loginRequired() {
        return ZitadelRefuse.of(401, ZitadelErrorCode.LOGIN_REQUIRED, challenges("", null), Map.of(),
                options.problemDetails(), null);
    }

    private ZitadelGuardResult pass(ZitadelProceed result) {
        return callers.contains(result.principal().kind()) ? result
                : ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING, List.of(), Map.of(),
                        options.problemDetails(), null);
    }
}
