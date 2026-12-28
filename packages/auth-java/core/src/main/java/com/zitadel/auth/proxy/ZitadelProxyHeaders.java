package com.zitadel.auth.proxy;

import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.net.URI;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/** What the proxy sends to the server and gives back. {@code loginPath}, {@code peer}, {@code sharedCookie}: may be null. */
public record ZitadelProxyHeaders(String appCookie, URI app, String loginPath, String peer, boolean trusted,
        String sharedCookie) {
    static final String SERVER_COOKIE = "zitadel_session";
    private static final List<String> DROPPED = List.of("proxy-authorization", "accept-encoding", "cookie",
            "forwarded", "host", "connection", "content-length", "keep-alive", "transfer-encoding", "te", "upgrade",
            "expect");

    static String bare(String name) {
        return name.replaceFirst("^__Host-", "");
    }

    public Map<String, List<String>> request(Map<String, List<String>> incoming) {
        Map<String, List<String>> out = new LinkedHashMap<>();
        incoming.forEach((name, values) -> out.put(name.toLowerCase(Locale.ROOT), values));
        List<String> hops = new ArrayList<>(DROPPED);
        for (String value : out.getOrDefault("connection", List.of())) {
            for (String one : value.split(",")) {
                hops.add(one.strip().toLowerCase(Locale.ROOT));
            }
        }
        String cookie = String.join("; ", out.getOrDefault("cookie", List.of()));
        String forwardedFor = String.join(", ", out.getOrDefault("x-forwarded-for", List.of()));
        hops.forEach(out::remove);
        out.keySet().removeIf(n -> (n.startsWith("x-zitadel-") && !n.equals("x-zitadel-csrf"))
                || n.startsWith("x-forwarded-"));
        List<String> cookies = new ArrayList<>();
        String own = sharedCookie;
        for (String part : cookie.split(";")) {
            int at = part.indexOf('=');
            if (at <= 0) {
                continue;
            }
            String name = part.substring(0, at).strip();
            String value = part.substring(at + 1).strip();
            if (name.equals(appCookie)) {
                own = value;
            } else if (bare(name).startsWith("_z")) {
                cookies.add(name + "=" + value);
            }
        }
        if (own != null && !own.isEmpty()) {
            cookies.add("__Host-" + SERVER_COOKIE + "=" + own);
        }
        if (!cookies.isEmpty()) {
            out.put("cookie", List.of(String.join("; ", cookies)));
        }
        out.put("x-forwarded-prefix", List.of(ZitadelHostedProxy.PATH));
        out.put("x-forwarded-host", List.of(Urls.host(app)));
        out.put("x-forwarded-proto", List.of(app.getScheme()));
        if (loginPath != null && !loginPath.isEmpty()) {
            out.put("x-zitadel-login-path", List.of(loginPath.split("[?#]", 2)[0]));
        }
        List<String> chain = new ArrayList<>();
        if (trusted && !forwardedFor.isEmpty()) {
            chain.add(forwardedFor);
        }
        if (peer != null && !peer.isEmpty()) {
            chain.add(peer);
        }
        if (!chain.isEmpty()) {
            out.put("x-forwarded-for", List.of(String.join(", ", chain)));
        }
        return out;
    }

    private static String location(String value, URI request) {
        if (value.isEmpty() || value.matches("(?s).*[\\\\\r\n].*")
                || value.matches("(?is)^(?!https?:)[a-z][a-z0-9+.-]*:.*")) {
            return null;
        }
        try {
            URI target = request.resolve(value);
            return "/" + Urls.path(target).replaceFirst("^/+", "")
                    + (target.getRawQuery() == null ? "" : "?" + target.getRawQuery())
                    + (target.getRawFragment() == null ? "" : "#" + target.getRawFragment());
        } catch (IllegalArgumentException e) {
            return null;
        }
    }

    public ZitadelHttpResponse response(ZitadelHttpResponse incoming, ZitadelHttpRequest request) {
        Map<String, List<String>> headers = new LinkedHashMap<>();
        List<String> cookies = new ArrayList<>();
        String moved = null;
        for (var entry : incoming.headers().entrySet()) {
            switch (entry.getKey().toLowerCase(Locale.ROOT)) {
                case "set-cookie" -> cookies.addAll(entry.getValue());
                case "location" -> moved = entry.getValue().isEmpty() ? null : entry.getValue().get(0);
                case "content-encoding", "content-length", "transfer-encoding", "connection", ":status" -> {
                }
                default -> headers.put(entry.getKey(), entry.getValue());
            }
        }
        ZitadelHttpResponse out = new ZitadelHttpResponse(incoming.status(), headers, incoming.body());
        for (String cookie : cookies) {
            String[] parts = cookie.split(";");
            String pair = parts[0].strip();
            int at = pair.indexOf('=');
            String name = at < 0 ? "" : pair.substring(0, at);
            if (bare(name).equals(SERVER_COOKIE)) {
                List<String> kept = new ArrayList<>(List.of(appCookie + "=" + pair.substring(at + 1), "Path=/"));
                for (int i = 1; i < parts.length; i++) {
                    String attribute = parts[i].strip();
                    if (!attribute.matches("(?i)^(path|domain|httponly|samesite|secure)(=.*|$)")) {
                        kept.add(attribute);
                    }
                }
                kept.add("HttpOnly");
                kept.add("SameSite=Lax");
                if (appCookie.startsWith("__Host-")) {
                    kept.add("Secure");
                }
                out = out.addHeader("set-cookie", String.join("; ", kept))
                        .withHeader("cache-control", "private, no-store");
            } else if (!bare(name).startsWith(SERVER_COOKIE + "_")) {
                out = out.addHeader("set-cookie", cookie);
            }
        }
        String kept = moved == null ? null : location(moved, request.url());
        return kept == null ? out : out.withHeader("location", kept);
    }
}
