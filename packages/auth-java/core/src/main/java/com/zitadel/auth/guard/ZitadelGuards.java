package com.zitadel.auth.guard;

import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.config.ZitadelSignInOptions;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.identifier.ZitadelUserId;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.permission.ZitadelAction;
import com.zitadel.auth.permission.ZitadelObjectRef;
import com.zitadel.auth.permission.ZitadelSubject;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelSessions;
import java.net.URI;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Makes the guards, and holds what they share. */
public final class ZitadelGuards {
    private static final Pattern BEARER = Pattern.compile("(?i)^Bearer +([A-Za-z0-9._~+/=-]+)$");
    private final ZitadelGuardParts parts;

    public ZitadelGuards(ZitadelGuardParts parts) {
        this.parts = parts;
    }

    public ZitadelGuard login() {
        return new ZitadelLoginGuard(parts);
    }

    public ZitadelGuard login(ZitadelSignInOptions signIn) {
        return new ZitadelLoginGuard(parts, signIn);
    }

    public ZitadelGuard signedOut() {
        return signedOut("/");
    }

    public ZitadelGuard signedOut(String redirectTo) {
        return new ZitadelSignedOutGuard(parts, redirectTo);
    }

    public ZitadelGuard reject() {
        return reject(null);
    }

    public ZitadelGuard reject(ZitadelRejectOptions options) {
        return new ZitadelRejectGuard(parts, options);
    }

    public ZitadelGuard role(ZitadelRole role) {
        return permission(role, null, null, null);
    }

    public ZitadelGuard role(ZitadelRole role, ZitadelRejectOptions options, ZitadelTeamId team) {
        return permission(role, options, null, team);
    }

    public ZitadelGuard scope(ZitadelScope scope) {
        return permission(scope, null, null, null);
    }

    public ZitadelGuard scope(ZitadelScope scope, ZitadelRejectOptions options) {
        return permission(scope, options, null, null);
    }

    public ZitadelGuard permission(ZitadelAction action) {
        return permission(action, null, null, null);
    }

    public ZitadelGuard permission(ZitadelAction action, ZitadelObjectRef object) {
        return permission(action, null, object, null);
    }

    public ZitadelGuard stepUp(ZitadelAssurance assurance) {
        return stepUp(assurance, login());
    }

    public ZitadelGuard stepUp(ZitadelAssurance assurance, ZitadelGuard first) {
        return new ZitadelAssuranceGuard(first, parts, assurance);
    }

    public ZitadelGuard actor(List<ZitadelUserId> allowed) {
        return new ZitadelActorGuard(login(), allowed);
    }

    private ZitadelGuard permission(ZitadelSubject subject, ZitadelRejectOptions options, ZitadelObjectRef object,
            ZitadelTeamId team) {
        boolean api = options != null && options.api();
        // A login guard sends no problem details and checks no proof address.
        if (!api && options != null && options.problemDetails()) {
            throw com.zitadel.auth.failure.ZitadelAuthException.config("problemDetails");
        }
        if (!api && options != null && options.proofAddress() != null) {
            throw com.zitadel.auth.failure.ZitadelAuthException.config("proofAddress");
        }
        ZitadelGuard first = api ? reject(options) : login();
        return new ZitadelPermissionGuard(first, parts.permissions(), subject, object, team);
    }

    /** A page load of a browser: a GET or HEAD without an Authorization header that accepts text/html. */
    static boolean browserPage(ZitadelHttpRequest request) {
        if (!request.method().equals("GET") && !request.method().equals("HEAD")) {
            return false;
        }
        if (!request.headerValues("authorization").isEmpty()) {
            return false;
        }
        return request.headerValues("accept").stream().flatMap(value -> Arrays.stream(value.split(",")))
                .map(part -> part.split(";", 2)[0].trim()).anyMatch(type -> type.equalsIgnoreCase("text/html"));
    }

    static String target(ZitadelHttpRequest request) {
        URI url = request.url();
        return Urls.path(url) + (url.getRawQuery() == null ? "" : "?" + url.getRawQuery());
    }

    static boolean samePath(String one, String other) {
        return String.valueOf(one).replaceAll("/+$", "").equals(String.valueOf(other).replaceAll("/+$", ""));
    }

    static ZitadelRefuse loop(String field) {
        return ZitadelRefuse.of(500, ZitadelErrorCode.CONFIG_INVALID, List.of(), Map.of(), false,
                ZitadelAuthException.config(field));
    }

    /** Refuses a changing request that another site sent with the cookie. Null when it may go on. */
    public static ZitadelRefuse crossSite(ZitadelHttpRequest request, ZitadelSessions sessions,
            boolean problemDetails) {
        if (List.of("GET", "HEAD", "OPTIONS").contains(request.method())) {
            return null;
        }
        String site = request.header("sec-fetch-site");
        String origin = request.header("origin");
        String host = Urls.host(sessions.hosted() != null ? sessions.hosted().origin(request) : request.url());
        URI from = origin == null ? null : Urls.parse(origin);
        boolean own = site != null ? site.equals("same-origin") || site.equals("none")
                : origin == null || (from != null && from.getHost() != null && Urls.host(from).equals(host));
        return own ? null : ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING, List.of(), Map.of(),
                problemDetails, null);
    }

    /** The bearer token of the request, or null. */
    public static ZitadelAccessToken bearerToken(ZitadelHttpRequest request) {
        String header = request.header("authorization");
        boolean bearer = header != null && header.matches("(?is)^Bearer( .*)?$");
        Matcher found = bearer ? BEARER.matcher(header) : null;
        boolean matched = found != null && found.matches();
        String query = request.url().getRawQuery();
        if ((query != null && com.zitadel.auth.internal.Params.parse(query).get("access_token") != null)
                || (bearer && !matched)) {
            throw new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID, null, null, null, "invalid_request", null,
                    null);
        }
        return matched ? ZitadelAccessToken.of(found.group(1)) : null;
    }
}
