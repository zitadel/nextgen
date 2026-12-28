package com.zitadel.auth.guard;

import com.zitadel.auth.telemetry.ZitadelTelemetry;
import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.config.ZitadelSignInOptions;
import com.zitadel.auth.dialect.ZitadelDialect;
import com.zitadel.auth.dialect.ZitadelTokenVerifier;
import com.zitadel.auth.permission.ZitadelPermissions;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelSessions;
import java.util.List;

/** What the guards use. {@code sessions}, {@code login}, {@code loginPath} and {@code signIn} may be null. */
public record ZitadelGuardParts(ZitadelSessions sessions, ZitadelDialect dialect, Login login,
        ZitadelTokenVerifier verifier, ZitadelPermissions permissions, ZitadelClock clock, long leewaySeconds,
        List<String> mfaAcrValues, String loginPath, ZitadelSignInOptions signIn, ZitadelTelemetry telemetry) {
    public ZitadelGuardParts {
        telemetry = telemetry == null ? ZitadelTelemetry.NONE : telemetry;
    }

    /** Starts a login; {@code assurance} may be null. */
    @FunctionalInterface
    public interface Login {
        ZitadelRedirect start(ZitadelHttpRequest request, String returnTo, ZitadelAssurance assurance);
    }

    ZitadelGuardParts withSignIn(ZitadelSignInOptions options) {
        return new ZitadelGuardParts(sessions, dialect, login, verifier, permissions, clock, leewaySeconds,
                mfaAcrValues, loginPath, options,
                telemetry);
    }
}
