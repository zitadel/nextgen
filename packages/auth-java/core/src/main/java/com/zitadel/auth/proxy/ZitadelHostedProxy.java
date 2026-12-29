package com.zitadel.auth.proxy;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.session.ZitadelHostedSession;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.Map;
import java.util.function.Function;

/** Serves {@code /__nextgen} on the site of the application, so that the login is first party. */
public final class ZitadelHostedProxy {
    public static final String PATH = "/__nextgen";
    public static final String WELL_KNOWN = "/.well-known/oauth-authorization-server" + PATH + "/oauth/";
    private static final int MAX_BODY = 1 << 20;

    private final ZitadelHostedSession hosted;
    private final URI server;
    private final URI app;
    private final String loginPath;
    private final Function<ZitadelHttpRequest, String> clientAddress;

    /** {@code app}, {@code loginPath} and {@code clientAddress} may be null. */
    public ZitadelHostedProxy(ZitadelHostedSession hosted, String server, String app, String loginPath,
            Function<ZitadelHttpRequest, String> clientAddress) {
        URI parsed = Urls.parse(server);
        if (parsed == null || parsed.getScheme() == null || !parsed.getScheme().matches("https?")) {
            throw ZitadelAuthException.config("issuer");
        }
        URI own = app == null ? null : Urls.parse(app);
        if (app != null && (own == null || own.getHost() == null)) {
            throw ZitadelAuthException.config("redirectUrl");
        }
        this.hosted = hosted;
        this.server = parsed;
        this.app = own;
        this.loginPath = loginPath == null ? "/login" : loginPath;
        this.clientAddress = clientAddress == null ? r -> null : clientAddress;
    }

    private static int hex(char c) {
        if (c >= '0' && c <= '9') {
            return c - '0';
        }
        if (c >= 'a' && c <= 'f') {
            return c - 'a' + 10;
        }
        if (c >= 'A' && c <= 'F') {
            return c - 'A' + 10;
        }
        return -1;
    }

    /** The path with its escapes undone, or null when an escape is malformed or the bytes are not UTF-8. */
    private static String decoded(String path) {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        int at = 0;
        while (at < path.length()) {
            if (path.charAt(at) == '%') {
                if (at + 2 >= path.length() || hex(path.charAt(at + 1)) < 0 || hex(path.charAt(at + 2)) < 0) {
                    return null;
                }
                out.write(hex(path.charAt(at + 1)) * 16 + hex(path.charAt(at + 2)));
                at += 3;
            } else {
                int end = path.indexOf('%', at);
                byte[] plain = path.substring(at, end < 0 ? path.length() : end).getBytes(StandardCharsets.UTF_8);
                out.write(plain, 0, plain.length);
                at = end < 0 ? path.length() : end;
            }
        }
        try {
            return Bytes.strictUtf8(out.toByteArray());
        } catch (IllegalArgumentException e) {
            return null;
        }
    }

    private static ZitadelHttpResponse foreignIssuer() {
        return ZitadelHttpResponse.json(404,
                "{\"error\":\"invalid_request\",\"error_description\":\"no authorization server at this issuer\"}")
                .withHeader("cache-control", "no-store");
    }

    private boolean isSession(String path, String operation) {
        return path.replaceFirst("^/api/v1", "").equals("/projects/" + hosted.projectId().value() + operation);
    }

    private boolean needsSecret(ZitadelHttpRequest request, String path, URI site) {
        if (!request.method().equals("POST") || !isSession(path, "/sessions/exchange")) {
            return false;
        }
        String fetch = request.header("sec-fetch-site");
        if (fetch != null) {
            return fetch.equals("same-origin");
        }
        String origin = request.header("origin");
        URI from = origin == null ? null : Urls.parse(origin);
        return origin == null || (from != null && from.getHost() != null
                && Urls.host(from).equalsIgnoreCase(Urls.host(site)));
    }

    /** The path at the server, {@code "foreign"} for another issuer, or null. */
    private String allowed(URI url) {
        String raw = Urls.path(url);
        String path = decoded(raw);
        if (path == null) {
            return null;
        }
        boolean clean = !raw.matches("(?i).*%2f.*") && !path.matches("(?s).*((^|/)\\.{1,2}(/|$)|//|\\\\).*");
        String own = "/oauth/" + hosted.projectId().value();
        if (path.startsWith(WELL_KNOWN)) {
            return clean && path.substring(WELL_KNOWN.length()).equals(hosted.projectId().value())
                    ? "/.well-known/oauth-authorization-server" + own : "foreign";
        }
        if (!path.startsWith(PATH + "/")) {
            return null;
        }
        String rest = path.substring(PATH.length());
        String head = raw.length() > PATH.length() ? raw.substring(PATH.length() + 1).split("/", 2)[0] : "";
        String read = decoded(head);
        if (read != null && !read.equals(head) && (read.equalsIgnoreCase("oauth")
                || read.equalsIgnoreCase(".well-known"))) {
            return "foreign";
        }
        String issuer = rest.replaceFirst("^/\\.well-known/(oauth-authorization-server|openid-configuration)", "");
        if (issuer.equals("/oauth") || issuer.startsWith("/oauth/")) {
            return clean && (issuer.equals(own) || issuer.startsWith(own + "/")) ? rest : "foreign";
        }
        return clean && (rest.startsWith("/api/v1/") || rest.startsWith("/idp/")) ? rest : null;
    }

    private static String encodePath(String path) {
        StringBuilder out = new StringBuilder();
        for (byte b : path.getBytes(StandardCharsets.UTF_8)) {
            char c = (char) (b & 0xff);
            if (c < 128 && (Character.isLetterOrDigit(c) || "-_.!~*'();/:@&=+$,".indexOf(c) >= 0)) {
                out.append(c);
            } else {
                out.append(String.format("%%%02X", b & 0xff));
            }
        }
        return out.toString();
    }

    private String peer(ZitadelHttpRequest request) {
        String given = clientAddress.apply(request);
        // A dual-stack listener names an IPv4 peer in its IPv6 form.
        return given != null || request.peer() == null ? given
                : request.peer().replaceFirst("(?i)^::ffff:(?=\\d+\\.)", "");
    }

    public ZitadelHttpResponse handle(ZitadelHttpRequest request) {
        String found = allowed(request.url());
        if ("foreign".equals(found)) {
            return foreignIssuer();
        }
        if (found == null) {
            return ZitadelHttpResponse.of(404);
        }
        String own = hosted.cookieName(request);
        String shared = hosted.sharedCookieName(request);
        Map<String, String> jar = request.cookies();
        String theirs = jar.get(shared);
        boolean probes = request.method().equals("GET") && !jar.containsKey(own) && isSession(found, "/sessions/me");
        URI site = app != null ? app : hosted.origin(request);
        ZitadelProxyHeaders headers = new ZitadelProxyHeaders(own, site, loginPath, peer(request),
                hosted.trustsForwardedHeaders(), probes ? theirs : null);
        Map<String, java.util.List<String>> sent = headers.request(request.headers());
        if (!sent.containsKey("authorization") && needsSecret(request, found, site)) {
            sent.put("authorization", java.util.List.of("Bearer " + hosted.projectSecret().reveal()));
        }
        if (request.body().length > MAX_BODY) {
            return ZitadelHttpResponse.of(413);
        }
        String query = request.url().getRawQuery();
        URI target = URI.create(server.toString().replaceFirst("/$", "") + encodePath(found)
                + (query == null ? "" : "?" + query));
        ZitadelHttpResponse response;
        try {
            response = hosted.http().send(new ZitadelHttpRequest(request.method(), target, sent, request.body()),
                    hosted.timeout());
        } catch (IOException | RuntimeException e) {
            return ZitadelHttpResponse.of(502, "{\"title\":\"ZITADEL is not reachable\",\"status\":502}")
                    .withHeader("content-type", "application/problem+json");
        }
        if (probes && response.body().length > MAX_BODY) {
            return ZitadelHttpResponse.of(502);
        }
        boolean signedIn = response.headerValues("set-cookie").stream().anyMatch(
                c -> ZitadelProxyHeaders.bare(c.split("=", 2)[0].strip()).equals(ZitadelProxyHeaders.SERVER_COOKIE));
        ZitadelHttpResponse out = headers.response(response, request);
        if (theirs == null || theirs.isEmpty()) {
            return out;
        }
        boolean signsOut = request.method().equals("DELETE") && isSession(found, "/sessions/me");
        boolean signsIn = request.method().equals("POST") && isSession(found, "/sessions/exchange")
                && response.status() < 300 && signedIn;
        String added = null;
        if (signsOut || signsIn) {
            if (hosted.retire(theirs, signsOut)) {
                added = hosted.cookie(request, shared, "", 0L);
            }
        } else if (probes && response.status() == 200 && !signedIn) {
            added = hosted.copy(request, theirs, response.status(), response.text());
        }
        return added == null ? out : out.addHeader("set-cookie", added).withHeader("cache-control", "private, no-store");
    }
}
