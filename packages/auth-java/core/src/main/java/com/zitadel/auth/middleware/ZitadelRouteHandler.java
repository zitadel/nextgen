package com.zitadel.auth.middleware;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.login.ZitadelLogin;
import com.zitadel.auth.login.ZitadelLoginResult;
import com.zitadel.auth.login.ZitadelLoginStartOptions;
import com.zitadel.auth.logout.ZitadelLogout;
import com.zitadel.auth.logout.ZitadelLogoutReceiver;
import com.zitadel.auth.logout.ZitadelLogoutStartOptions;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.proxy.ZitadelHostedProxy;
import java.net.URI;
import java.util.List;
import java.util.Map;
import java.util.function.Function;

/** The login and logout routes, and the hosted proxy. */
public final class ZitadelRouteHandler {
    /** All members but {@code logout} may be null. */
    public record Parts(String redirectUrl, Function<ZitadelHttpRequest, String> host, ZitadelLogin login,
            ZitadelLogout logout, Map<String, ZitadelLogoutReceiver> receivers, ZitadelHostedProxy proxy) {
    }

    private final Parts parts;
    private final Map<String, ZitadelLogoutReceiver> receivers;

    public ZitadelRouteHandler(Parts parts) {
        this.parts = parts;
        this.receivers = parts.receivers() == null ? Map.of() : parts.receivers();
        checkReceivers(receivers);
    }

    public static void checkReceivers(Map<String, ZitadelLogoutReceiver> receivers) {
        receivers.forEach((name, receiver) -> {
            if (receiver == null || !name.matches("[^/{}?#][^{}?#]*")) {
                throw ZitadelAuthException.config("logoutReceivers");
            }
        });
    }

    private String base() {
        if (parts.proxy() != null) {
            return "/auth/";
        }
        String callback = URI.create(parts.redirectUrl()).getRawPath();
        int slash = callback == null ? -1 : callback.lastIndexOf('/');
        return slash < 0 ? "/" : callback.substring(0, slash + 1);
    }

    /** True if the hosted proxy answers the routes, which are then at the root of the site. */
    public boolean hosted() {
        return parts.proxy() != null;
    }

    /** True if {@link #handle} answers this path; otherwise the application does. */
    public boolean handles(String path) {
        if (parts.proxy() != null && (path.startsWith(ZitadelHostedProxy.PATH + "/")
                || path.startsWith(ZitadelHostedProxy.WELL_KNOWN))) {
            return true;
        }
        String base = base();
        if (parts.proxy() == null && path.equals(URI.create(parts.redirectUrl()).getRawPath())) {
            return true;
        }
        return path.equals(base + "logout") || (parts.login() != null && path.equals(base + "login"))
                || (parts.proxy() == null && path.equals(base + "logout/callback"))
                || (path.startsWith(base) && receivers.containsKey(path.substring(base.length())));
    }

    private static ZitadelHttpResponse redirect(String location, List<String> cookies, int status) {
        ZitadelHttpResponse response = ZitadelHttpResponse.of(status).withHeader("location", location)
                .withHeader("cache-control", "no-store");
        for (String cookie : cookies) {
            response = response.addHeader("set-cookie", cookie);
        }
        return cookies.isEmpty() ? response : response.withHeader("cache-control", "private, no-store");
    }

    private boolean crossSite(ZitadelHttpRequest request) {
        String site = request.header("sec-fetch-site");
        String origin = request.header("origin");
        if (site != null && !site.equals("same-origin") && !site.equals("none")) {
            return true;
        }
        if (origin == null) {
            return false;
        }
        if (parts.redirectUrl() != null) {
            return !origin.equals(Urls.origin(URI.create(parts.redirectUrl())));
        }
        URI from = Urls.parse(origin);
        String host = parts.host() == null ? Urls.host(request.url()) : parts.host().apply(request);
        return site == null && (from == null || from.getHost() == null || !Urls.host(from).equals(host));
    }

    private static Params form(ZitadelHttpRequest request) {
        String type = request.header("content-type");
        if (type == null || !type.startsWith("application/x-www-form-urlencoded")
                || request.body().length > 16 * 1024) {
            return new Params();
        }
        return Params.parse(request.text());
    }

    private static Params query(ZitadelHttpRequest request) {
        String raw = request.url().getRawQuery();
        return Params.parse(raw == null ? "" : raw);
    }

    public ZitadelHttpResponse handle(ZitadelHttpRequest request) {
        boolean hosted = parts.proxy() != null;
        String path = Urls.path(request.url());
        String base = base();
        if (hosted && (path.startsWith(ZitadelHostedProxy.PATH + "/")
                || path.startsWith(ZitadelHostedProxy.WELL_KNOWN))) {
            return parts.proxy().handle(request);
        }
        String method = request.method();
        ZitadelLogin login = parts.login();
        try {
            if (!hosted && login != null && method.equals("GET") && path.equals(URI.create(parts.redirectUrl())
                    .getRawPath()) && !path.equals(base + "logout/callback")) {
                ZitadelLoginResult result = login.finish(request);
                return redirect(result.returnTo(), result.cookies(), 303);
            }
            Params query = query(request);
            if (login != null && method.equals("GET") && path.equals(base + "login")) {
                ZitadelLoginStartOptions.Builder start = ZitadelLoginStartOptions.builder()
                        .returnTo(query.get("return_to")).loginHint(query.get("login_hint"));
                if (query.get("team") != null && !query.get("team").isEmpty()) {
                    start.team(ZitadelTeamId.of(query.get("team")));
                }
                if (query.get("resource") != null) {
                    try {
                        start.resources(List.of(ZitadelResourceUrl.of(query.get("resource"))));
                    } catch (RuntimeException e) {
                        return ZitadelHttpResponse.of(400, "config_invalid").withHeader("cache-control", "no-store");
                    }
                }
                ZitadelLogin.Started found = login.start(request, start.build());
                return redirect(found.location(), found.cookies(), 302);
            }
            if (method.equals("POST") && path.equals(base + "logout")) {
                if (crossSite(request)) {
                    return ZitadelHttpResponse.of(403);
                }
                String returnTo = form(request).get("return_to");
                ZitadelLogout.Result found = parts.logout().start(request,
                        new ZitadelLogoutStartOptions(returnTo != null ? returnTo : query.get("return_to"), true));
                return redirect(found.location(), found.cookies(), 303);
            }
            if (!hosted && method.equals("GET") && path.equals(base + "logout/callback")) {
                ZitadelLogout.Result found = parts.logout().finish(request);
                return redirect(found.location(), found.cookies(), 303);
            }
            for (var entry : receivers.entrySet()) {
                if (path.equals(base + entry.getKey())) {
                    return entry.getValue().receive(request);
                }
            }
            return ZitadelHttpResponse.of(404);
        } catch (ZitadelAuthException e) {
            return ZitadelHttpResponse.of(e.httpStatus(), e.code().wire()).withHeader("cache-control", "no-store");
        }
    }
}
