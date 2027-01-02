package com.zitadel.auth.session;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.io.IOException;
import java.net.URI;
import java.time.Duration;
import java.time.Instant;
import java.time.OffsetDateTime;
import java.time.format.DateTimeParseException;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/** The session cookie of the ZITADEL server, in the hosted mode. */
public final class ZitadelHostedSession implements ZitadelUserSessionSource {
    private static final String SERVER_COOKIE = "zitadel_session";

    private final ZitadelProjectId projectId;
    private final ZitadelSecret projectSecret;
    private final ZitadelHttpClient http;
    private final ZitadelClock clock;
    private final boolean perRequestOrigin;
    private final boolean trustForwardedHeaders;
    private final Duration timeout;
    private final String server;
    private final boolean insecure;
    // Tokens of other projects, so that they are asked about once in five minutes.
    private final Map<String, Instant> foreign;

    public ZitadelHostedSession(ZitadelProjectId projectId, ZitadelSecret projectSecret, ZitadelHttpClient http,
            ZitadelClock clock) {
        this(projectId, projectSecret, http, clock, false, false, Duration.ofSeconds(5), null, false,
                new LinkedHashMap<>());
    }

    private ZitadelHostedSession(ZitadelProjectId projectId, ZitadelSecret projectSecret, ZitadelHttpClient http,
            ZitadelClock clock, boolean perRequestOrigin, boolean trustForwardedHeaders, Duration timeout,
            String server, boolean insecure, Map<String, Instant> foreign) {
        if (projectId == null) {
            throw ZitadelAuthException.config("projectId");
        }
        if (projectSecret == null) {
            throw ZitadelAuthException.config("projectSecret");
        }
        if (http == null) {
            throw ZitadelAuthException.config("fetch");
        }
        this.projectId = projectId;
        this.projectSecret = projectSecret;
        this.http = http;
        this.clock = clock == null ? ZitadelClock.SYSTEM : clock;
        this.perRequestOrigin = perRequestOrigin;
        this.trustForwardedHeaders = trustForwardedHeaders;
        this.timeout = timeout;
        this.server = server;
        this.insecure = insecure;
        this.foreign = foreign;
    }

    /** A copy that knows its server. */
    public ZitadelHostedSession forServer(String address, boolean insecureCookies, boolean perRequest,
            boolean trustForwarded, Duration limit) {
        return new ZitadelHostedSession(projectId, projectSecret, http, clock, perRequest, trustForwarded, limit,
                address, insecureCookies, foreign);
    }

    public ZitadelProjectId projectId() { return projectId; }
    public ZitadelSecret projectSecret() { return projectSecret; }
    public ZitadelHttpClient http() { return http; }
    public Duration timeout() { return timeout; }
    public boolean trustsForwardedHeaders() { return trustForwardedHeaders; }

    private static String first(ZitadelHttpRequest request, String name) {
        String value = request.header(name);
        return value == null ? "" : value.split(",", -1)[0].strip();
    }

    /** The public origin of the request. */
    public URI origin(ZitadelHttpRequest request) {
        URI url = request.url();
        String protocol = url.getScheme();
        String host = Urls.host(url);
        if (trustForwardedHeaders) {
            String proto = first(request, "x-forwarded-proto").toLowerCase(Locale.ROOT);
            String forwarded = first(request, "x-forwarded-host");
            protocol = proto.isEmpty() ? protocol : proto;
            host = forwarded.isEmpty() ? host : forwarded;
        }
        // Such a host would move the path or the user of the address.
        if (host.matches(".*[/?#\\\\@].*")) {
            host = Urls.host(url);
        }
        URI found = Urls.parse((protocol.equals("http") ? "http" : "https") + "://" + host);
        return URI.create(Urls.origin(found == null || found.getRawUserInfo() != null ? url : found));
    }

    private boolean secure(ZitadelHttpRequest request) {
        if (!perRequestOrigin || request == null) {
            return !insecure;
        }
        URI origin = origin(request);
        String name = origin.getHost();
        return !origin.getScheme().equals("http")
                || !(name.equals("localhost") || name.equals("[::1]") || name.matches("127(\\.\\d+){3}"));
    }

    private static String escape(String value) {
        StringBuilder out = new StringBuilder();
        for (byte b : Bytes.utf8(value)) {
            char c = (char) (b & 0xff);
            out.append(String.valueOf(c).matches("[A-Za-z0-9_-]") ? String.valueOf(c)
                    : String.format("%%%02X", b & 0xff));
        }
        return out.toString();
    }

    /** The name of the cookie of this application. {@code request} may be null. */
    public String cookieName(ZitadelHttpRequest request) {
        return sharedCookieName(request) + "_" + escape(projectId.value());
    }

    /** The name of the cookie of the server. */
    public String sharedCookieName(ZitadelHttpRequest request) {
        return ZitadelCookie.name(SERVER_COOKIE, secure(request));
    }

    public String cookie(ZitadelHttpRequest request, String name, String value, Long maxAgeSeconds) {
        return ZitadelCookie.set(name, value, maxAgeSeconds, secure(request));
    }

    private boolean knowsForeign(String token) {
        synchronized (foreign) {
            Instant until = foreign.get(Bytes.sha256Url(token));
            return until != null && clock.now().isBefore(until);
        }
    }

    private void rememberForeign(String token) {
        synchronized (foreign) {
            Instant now = clock.now();
            var entries = foreign.values().iterator();
            while (entries.hasNext()) {
                Instant until = entries.next();
                if (foreign.size() < 1024 && now.isBefore(until)) {
                    break;
                }
                entries.remove();
            }
            foreign.put(Bytes.sha256Url(token), now.plusSeconds(300));
        }
    }

    private record Answer(int status, String body) {
        Map<String, Object> json() {
            try {
                return Json.object(body);
            } catch (IllegalArgumentException e) {
                return null;
            }
        }
    }

    private record Verdict(String kind, Map<String, Object> me) {
    }

    private Instant expiry(Map<String, Object> me) {
        try {
            return me.get("expires_at") instanceof String s ? OffsetDateTime.parse(s).toInstant() : null;
        } catch (DateTimeParseException e) {
            return null;
        }
    }

    private Verdict judge(String token, Answer answer) {
        Map<String, Object> body = answer.json();
        Object code = body == null ? null : body.get("code");
        if (answer.status() == 401 || (answer.status() == 404 && "sess.not_found".equals(code))) {
            return new Verdict("refused", null);
        }
        boolean other = answer.status() == 403 && "sess.project_mismatch".equals(code);
        if (!other && (answer.status() != 200 || body == null)) {
            return new Verdict("undecided", null);
        }
        if (other || !projectId.value().equals(body.get("project_id"))) {
            rememberForeign(token);
            return new Verdict("anonymous", null);
        }
        Instant end = expiry(body);
        return Json.text(body.get("user_id")) == null || (end != null && !clock.now().isBefore(end))
                ? new Verdict("anonymous", null) : new Verdict("live", body);
    }

    private Long life(Map<String, Object> me) {
        Instant end = expiry(me);
        return end == null ? null : Math.max(1, Math.floorDiv(end.toEpochMilli() - clock.now().toEpochMilli(), 1000));
    }

    /** Asks the server about the cookie of the request. An undecided answer is {@code server_unavailable}. */
    public ZitadelOpenedSession probe(ZitadelHttpRequest request) {
        Map<String, String> jar = request.cookies();
        String own = cookieName(request);
        String shared = sharedCookieName(request);
        String name = !jar.getOrDefault(own, "").isEmpty() ? own : shared;
        String value = jar.get(name);
        if (value == null || value.isEmpty() || knowsForeign(value)) {
            return ZitadelOpenedSession.none();
        }
        Verdict verdict = judge(value, call("GET", "sessions/me", value, Map.of()));
        if (verdict.kind().equals("undecided")) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE);
        }
        if (verdict.kind().equals("refused")) {
            return new ZitadelOpenedSession(null, List.of(cookie(request, name, "", 0L)));
        }
        if (!verdict.kind().equals("live")) {
            return ZitadelOpenedSession.none();
        }
        Map<String, Object> me = verdict.me();
        Map<String, Object> user = Json.map(me.get("user"));
        Instant now = clock.now();
        String id = String.valueOf(me.getOrDefault("session_id", ""));
        ZitadelUserSession session = ZitadelUserSession.builder().id(id).userId((String) me.get("user_id"))
                .serverSessionId(id).identifier(Json.text(user.get("identifier")))
                .identifierProperty(Json.text(user.get("identifier_property")))
                .display(Json.text(user.get("display")))
                .tokens(new ZitadelTokenSet(ZitadelAccessToken.of(value), expiry(me), null, null, List.of()))
                .createdAt(now).lastUsed(now).clock(clock).build();
        session.storage.origin = origin(request).toString();
        return new ZitadelOpenedSession(session,
                name.equals(shared) ? List.of(cookie(request, own, value, life(me))) : List.of());
    }

    @Override
    public ZitadelUserSession load(ZitadelHttpRequest request) {
        return probe(request).session();
    }

    /** The cookie of the application for a shared token that the server answered about, or null. */
    public String copy(ZitadelHttpRequest request, String token, int status, String body) {
        Verdict verdict = judge(token, new Answer(status, body));
        return verdict.kind().equals("live") ? cookie(request, cookieName(request), token, life(verdict.me())) : null;
    }

    private static boolean isJwt(String token) {
        String[] parts = token.split("\\.", -1);
        if (parts.length < 3) {
            return false;
        }
        try {
            return Json.text(Json.object(new String(java.util.Base64.getUrlDecoder().decode(parts[0]),
                    java.nio.charset.StandardCharsets.UTF_8)).get("alg")) != null;
        } catch (IllegalArgumentException e) {
            return false;
        }
    }

    /** True if the shared cookie is dead or of this project; at sign-out its session ends. */
    public boolean retire(String token, boolean signOut) {
        if (isJwt(token)) {
            return false;
        }
        Answer answer;
        try {
            answer = call("GET", "sessions/me", token, Map.of());
        } catch (ZitadelAuthException e) {
            return false;
        }
        Map<String, Object> body = answer.json();
        if (answer.status() == 401) {
            return true;
        }
        if (answer.status() == 404 || answer.status() == 403) {
            return body != null && "sess.not_found".equals(body.get("code"));
        }
        if (answer.status() != 200 || body == null || !projectId.value().equals(body.get("project_id"))) {
            return false;
        }
        if (signOut) {
            try {
                revoke(token);
            } catch (ZitadelAuthException e) {
                // The cookie is cleared also when the server does not answer.
            }
        }
        return true;
    }

    public List<String> signOut(ZitadelHttpRequest request) {
        Map<String, String> jar = request.cookies();
        String own = cookieName(request);
        String shared = sharedCookieName(request);
        List<String> out = new ArrayList<>();
        String mine = jar.getOrDefault(own, "");
        if (!mine.isEmpty()) {
            try {
                revoke(mine);
            } catch (ZitadelAuthException e) {
                // The cookie is cleared also when the server does not answer.
            }
            out.add(cookie(request, own, "", 0L));
        }
        String theirs = jar.getOrDefault(shared, "");
        if (!theirs.isEmpty() && retire(theirs, true)) {
            out.add(cookie(request, shared, "", 0L));
        }
        return out;
    }

    @Override
    public List<String> save(ZitadelUserSession session) {
        return List.of();
    }

    @Override
    public List<String> end(ZitadelUserSession session) {
        revoke(session.tokens().accessToken().reveal());
        return List.of(cookie(null, cookieName(null), "", 0L));
    }

    /** The reads of the signed-in user, or null without a session. */
    public ZitadelMe me(ZitadelUserSession session) {
        if (session == null) {
            return null;
        }
        String token = session.tokens().accessToken().reveal();
        return new ZitadelMe((path, inProject, query) -> {
            Map<String, String> values = new LinkedHashMap<>(query == null ? Map.of() : query);
            String base = "api/v1/platform";
            if (inProject) {
                String project = values.remove("project_id");
                base = "api/v1/projects/" + Params.encode(
                        project == null || project.isEmpty() ? projectId.value() : project);
            }
            Params search = new Params();
            values.forEach(search::add);
            return json(send("GET", base + "/" + path + (search.isEmpty() ? "" : "?" + search), token, Map.of()));
        });
    }

    private static Object json(Answer answer) {
        if (answer.status() < 200 || answer.status() > 299) {
            throw new ZitadelAuthException(answer.status() >= 500 || answer.status() == 429
                    ? ZitadelErrorCode.SERVER_UNAVAILABLE : ZitadelErrorCode.SERVER_REFUSED);
        }
        try {
            return Json.parse(answer.body());
        } catch (IllegalArgumentException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
        }
    }

    private void revoke(String token) {
        Answer csrf = call("GET", "sessions/me/csrf", token, Map.of());
        if (csrf.status() == 401) {
            return;
        }
        String proof = String.valueOf(Json.map(json(csrf)).get("csrf_token"));
        Answer ended = call("DELETE", "sessions/me", token, Map.of("x-zitadel-csrf", proof));
        if (ended.status() >= 300 && ended.status() != 401 && ended.status() != 404) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
        }
    }

    private Answer call(String method, String path, String token, Map<String, String> headers) {
        return send(method, "api/v1/projects/" + Params.encode(projectId.value()) + "/" + path, token, headers);
    }

    private Answer send(String method, String path, String token, Map<String, String> headers) {
        if (server == null) {
            throw ZitadelAuthException.config("server");
        }
        try {
            ZitadelHttpRequest request = ZitadelHttpRequest.of(method, server.replaceFirst("/$", "") + "/" + path)
                    .withHeader("cookie", "__Host-" + SERVER_COOKIE + "=" + token);
            for (var entry : headers.entrySet()) {
                request = request.withHeader(entry.getKey(), entry.getValue());
            }
            ZitadelHttpResponse response = http.send(request, timeout);
            return new Answer(response.status(), response.text());
        } catch (IOException | IllegalArgumentException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e);
        }
    }
}
