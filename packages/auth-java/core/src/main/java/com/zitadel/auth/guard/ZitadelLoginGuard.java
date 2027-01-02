package com.zitadel.auth.guard;

import com.zitadel.auth.config.ZitadelSignInOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelChallenge;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.proof.ZitadelBinding;
import com.zitadel.auth.session.ZitadelUserSession;
import java.net.URI;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

/** Lets signed-in users through and sends others to the login. */
public final class ZitadelLoginGuard implements ZitadelGuard {
    private final ZitadelGuardParts parts;

    public ZitadelLoginGuard(ZitadelGuardParts parts) {
        this.parts = parts;
    }

    public ZitadelLoginGuard(ZitadelGuardParts parts, ZitadelSignInOptions signIn) {
        this(signIn == null ? parts : parts.withSignIn(signIn));
        // Only the login page of the hosted mode reads the sign-in options.
        if (signIn != null && parts.loginPath() == null) {
            throw com.zitadel.auth.failure.ZitadelAuthException.config("signIn");
        }
    }

    ZitadelGuardParts parts() {
        return parts;
    }

    @Override
    public ZitadelGuardResult decide(ZitadelHttpRequest request, ZitadelGuardContext context) {
        return context.recorded(parts.telemetry(), this, () -> evaluate(request, context));
    }

    private ZitadelGuardResult evaluate(ZitadelHttpRequest request, ZitadelGuardContext context) {
        try {
            ZitadelUserSession session = parts.sessions() == null ? null
                    : context.open(parts.sessions(), request).session();
            if (session == null) {
                return login(request);
            }
            session.accessToken();
            ZitadelRefuse refused = ZitadelGuards.crossSite(request, parts.sessions(), false);
            return refused != null ? refused : new ZitadelProceed(session.principal(parts.dialect()), session);
        } catch (ZitadelAuthException e) {
            if (e.code() == ZitadelErrorCode.LOGIN_REQUIRED || e.code() == ZitadelErrorCode.RENEWAL_REFUSED) {
                return login(request);
            }
            return ZitadelRefuse.from(e, false);
        }
    }

    private ZitadelGuardResult login(ZitadelHttpRequest request) {
        if (parts.loginPath() != null) {
            return page(request);
        }
        if (parts.login() == null || !ZitadelGuards.browserPage(request)) {
            return loginRequired();
        }
        try {
            return parts.login().start(request, ZitadelGuards.target(request), null);
        } catch (ZitadelAuthException e) {
            return ZitadelRefuse.from(e, false);
        }
    }

    private ZitadelGuardResult page(ZitadelHttpRequest request) {
        if (!ZitadelGuards.browserPage(request)) {
            return loginRequired();
        }
        ZitadelSignInOptions signIn = parts.signIn() == null ? ZitadelSignInOptions.none() : parts.signIn();
        try {
            signIn.check();
        } catch (ZitadelAuthException e) {
            return ZitadelRefuse.of(500, ZitadelErrorCode.CONFIG_INVALID, List.of(), java.util.Map.of(), false, e);
        }
        String location = loginPageUrl(parts.loginPath(), request.url(), signIn);
        if (ZitadelGuards.samePath(URI.create(location).getPath(), request.url().getPath())) {
            return ZitadelGuards.loop("loginPath");
        }
        return new ZitadelRedirect(location, List.of());
    }

    /** Only a browser page load is sent to the login page; any other caller gets 401 with a challenge. */
    private static ZitadelRefuse loginRequired() {
        return ZitadelRefuse.of(401, ZitadelErrorCode.LOGIN_REQUIRED,
                ZitadelBinding.challenges(ZitadelChallenge.builder().build(), "", List.of()), Map.of(), false, null);
    }

    /** The address of the login page, relative to the site. */
    public static String loginPageUrl(String loginPath, URI requestUrl, ZitadelSignInOptions signIn) {
        Params next = Params.parse(requestUrl.getRawQuery() == null ? "" : requestUrl.getRawQuery());
        Params kept = new Params();
        next.grouped().forEach((name, values) -> {
            if (!name.equals("next")) {
                values.forEach(v -> kept.add(name, v));
            }
        });
        TreeMap<String, String> values = new TreeMap<>();
        // The slashes are collapsed, so that next is never read as another host.
        values.put("next", Urls.path(requestUrl).replaceFirst("^/+", "/") + (kept.isEmpty() ? "" : "?" + kept));
        put(values, "account_name", signIn == null ? null : signIn.accountName());
        put(values, "flow_purpose", signIn == null ? null : signIn.flowPurpose());
        put(values, "team_id", signIn == null ? null : signIn.teamId());
        URI page = URI.create("http://site.invalid").resolve(loginPath);
        Params all = Params.parse(page.getRawQuery() == null ? "" : page.getRawQuery());
        values.forEach(all::set);
        return Urls.path(page) + "?" + all + (page.getRawFragment() == null ? "" : "#" + page.getRawFragment());
    }

    private static void put(TreeMap<String, String> map, String name, String value) {
        if (value != null && !value.isEmpty()) {
            map.put(name, value);
        }
    }
}
