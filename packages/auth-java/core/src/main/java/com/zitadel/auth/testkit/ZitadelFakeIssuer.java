package com.zitadel.auth.testkit;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.jose.ZitadelJwtExpectation;
import java.net.URI;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicInteger;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.jose.ZitadelPemSigner;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.security.KeyPairGenerator;
import java.security.NoSuchAlgorithmException;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

/**
 * An issuer in memory, for tests. Pass it as the HTTP client: it answers discovery and the keys, and
 * any path that a test sets with {@link #answer}. Its key is made new for each instance.
 */
public final class ZitadelFakeIssuer implements ZitadelHttpClient {
    private final String issuer;
    private final ZitadelClock clock;
    private final ZitadelPemSigner signer;
    private final Map<String, ZitadelHttpResponse> answers = new ConcurrentHashMap<>();
    private final List<ZitadelHttpRequest> requests = new ArrayList<>();
    private final List<String> revoked = new ArrayList<>();
    private final Map<String, String> codes = new ConcurrentHashMap<>();
    private final AtomicInteger count = new AtomicInteger();
    private volatile Map<String, Object> claims = Map.of("sub", "user-1", "auth_time", 1_767_225_600L, "sid",
            "server-session-1");

    public ZitadelFakeIssuer(String issuer, ZitadelClock clock) {
        this.issuer = issuer;
        this.clock = clock;
        try {
            KeyPairGenerator generator = KeyPairGenerator.getInstance("RSA");
            generator.initialize(2048);
            String body = Base64.getMimeEncoder().encodeToString(generator.generateKeyPair().getPrivate().getEncoded());
            this.signer = new ZitadelPemSigner("-----BEGIN PRIVATE KEY-----\n" + body + "\n-----END PRIVATE KEY-----\n");
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }

    public String issuer() {
        return issuer;
    }

    /** A signed access token. {@code claims} replace the default claims. */
    public String sign(Map<String, Object> claims) {
        return sign(claims, Map.of("typ", "at+jwt"));
    }

    /** A signed token with the given header fields, such as another {@code typ}. */
    public String sign(Map<String, Object> claims, Map<String, Object> header) {
        long now = clock.now().getEpochSecond();
        Map<String, Object> all = new LinkedHashMap<>(Map.of("iss", issuer, "sub", "user-1", "iat", now, "exp",
                now + 3600, "client_id", "app"));
        all.putAll(claims);
        return new ZitadelJwt(clock).sign(all, signer, header);
    }

    /** The client that tokens are issued to. */
    public String clientId() {
        return "app";
    }

    /** Sets the user of the next login. */
    public void logIn(ZitadelFakeUser user) {
        claims = user.claims();
    }

    /** The tokens that were revoked. */
    public synchronized List<String> revoked() {
        return List.copyOf(revoked);
    }

    /** An access token of a service account. */
    public String serviceToken(String clientId, String audience) {
        Map<String, Object> claims = new LinkedHashMap<>();
        claims.put("sub", clientId);
        claims.put("client_id", clientId);
        claims.put("aud", audience);
        claims.put("jti", UUID.randomUUID().toString());
        return sign(claims);
    }

    /** A back-channel logout token for one user, one session, or both; the other may be null. */
    public String logoutToken(String userId, String sessionId) {
        long now = clock.now().getEpochSecond();
        Map<String, Object> claims = new LinkedHashMap<>(
                Map.of("iss", issuer, "aud", clientId(), "iat", now, "exp", now + 300));
        if (userId != null) {
            claims.put("sub", userId);
        }
        if (sessionId != null) {
            claims.put("sid", sessionId);
        }
        claims.put("jti", UUID.randomUUID().toString());
        claims.put("events", Map.of("http://schemas.openid.net/event/backchannel-logout", Map.of()));
        return new ZitadelJwt(clock).sign(claims, signer, Map.of("typ", "logout+jwt"));
    }

    /** A signed access token of a user, for one audience. */
    public String token(ZitadelFakeUser user, String audience) {
        Map<String, Object> claims = new LinkedHashMap<>();
        claims.putAll(user.claims());
        claims.put("aud", audience);
        if (!user.service()) {
            claims.put("auth_time", clock.now().getEpochSecond());
            claims.put("amr", user.mfa() ? List.of("pwd", "mfa") : List.of("pwd"));
        }
        return sign(claims);
    }

    public void answer(String path, int status, String body) {
        answers.put(path, ZitadelHttpResponse.json(status, body));
    }

    public synchronized List<ZitadelHttpRequest> requests() {
        return List.copyOf(requests);
    }

    @Override
    public ZitadelHttpResponse send(ZitadelHttpRequest request, Duration timeout) {
        synchronized (this) {
            requests.add(request);
        }
        String path = request.url().getPath();
        if (answers.containsKey(path)) {
            return answers.get(path);
        }
        if (path.endsWith("/.well-known/openid-configuration")) {
            return ZitadelHttpResponse.json(200, Json.write(Map.of("issuer", issuer, "authorization_endpoint",
                    issuer + "/authorize", "token_endpoint", issuer + "/token", "jwks_uri", issuer + "/keys",
                    "introspection_endpoint", issuer + "/introspect", "revocation_endpoint", issuer + "/revoke",
                    "end_session_endpoint", issuer + "/logout")));
        }
        if (path.equals("/keys")) {
            Map<String, Object> jwk = new LinkedHashMap<>(signer.publicKey().jwk());
            jwk.put("alg", signer.publicKey().algorithm());
            if (signer.publicKey().keyId() != null) {
                jwk.put("kid", signer.publicKey().keyId().value());
            }
            return ZitadelHttpResponse.json(200, Json.write(Map.of("keys", List.of(jwk))));
        }
        return switch (path) {
            case "/authorize" -> authorize(request);
            case "/token" -> exchange(request);
            case "/introspect" -> introspect(request);
            case "/revoke" -> {
                synchronized (this) {
                    revoked.add(form(request).get("token"));
                }
                yield ZitadelHttpResponse.of(200);
            }
            default -> ZitadelHttpResponse.of(404);
        };
    }

    private static Params form(ZitadelHttpRequest request) {
        return Params.parse(request.text());
    }

    // For a browser: it logs the user in at once and sends a code back.
    private ZitadelHttpResponse authorize(ZitadelHttpRequest request) {
        String raw = request.url().getRawQuery();
        Params query = Params.parse(raw == null ? "" : raw);
        String target = query.get("redirect_uri");
        // Only to an application on https, or on the own machine.
        URI back = target == null || !Urls.isSecure(target) ? null : Urls.parse(target);
        if (back == null || back.getRawUserInfo() != null || target.contains("#")) {
            return ZitadelHttpResponse.json(400, Json.write(Map.of("error", "invalid_request")));
        }
        String code = UUID.randomUUID().toString();
        codes.put(code, query.get("nonce") == null ? "" : query.get("nonce"));
        Params answer = Params.parse(back.getRawQuery() == null ? "" : back.getRawQuery());
        answer.set("code", code);
        answer.set("state", query.get("state") == null ? "" : query.get("state"));
        String address = target.contains("?") ? target.substring(0, target.indexOf('?')) : target;
        return ZitadelHttpResponse.redirect(address + "?" + answer);
    }

    private ZitadelHttpResponse exchange(ZitadelHttpRequest request) {
        Params form = form(request);
        String grant = String.valueOf(form.get("grant_type"));
        boolean service = grant.equals("client_credentials") || grant.endsWith(":jwt-bearer");
        String resource = form.get("resource");
        String nonce = form.get("code") == null ? null : codes.remove(form.get("code"));
        int number = count.incrementAndGet();
        String access;
        if (service) {
            access = serviceToken(clientId(), resource == null ? clientId() : resource);
        } else {
            Map<String, Object> token = new LinkedHashMap<>(claims);
            token.put("jti", String.valueOf(number));
            token.put("aud", resource == null ? clientId() : form.all("resource"));
            access = sign(token);
        }
        Map<String, Object> identity = new LinkedHashMap<>(claims);
        identity.put("aud", clientId());
        if (nonce != null) {
            identity.put("nonce", nonce);
        }
        return ZitadelHttpResponse.json(200, Json.write(Map.of("access_token", access, "id_token", sign(identity),
                "refresh_token", "refresh-" + number, "token_type", "Bearer", "expires_in", 300)));
    }

    // Only a token that this server signed, and that has not expired, is active.
    private ZitadelHttpResponse introspect(ZitadelHttpRequest request) {
        String token = form(request).get("token");
        Map<String, Object> answer = new LinkedHashMap<>();
        try {
            answer.putAll(new ZitadelJwt(clock).verify(token == null ? "" : token,
                    kid -> List.of(signer.publicKey()), ZitadelJwtExpectation.any()).values());
            answer.put("active", true);
        } catch (ZitadelAuthException e) {
            answer.put("active", false);
        }
        return ZitadelHttpResponse.json(200, Json.write(answer));
    }
}
