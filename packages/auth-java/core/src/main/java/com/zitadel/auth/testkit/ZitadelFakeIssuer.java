package com.zitadel.auth.testkit;

import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.jose.ZitadelPemSigner;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttp;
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
public final class ZitadelFakeIssuer implements ZitadelHttp {
    private final String issuer;
    private final ZitadelClock clock;
    private final ZitadelPemSigner signer;
    private final Map<String, ZitadelHttpResponse> answers = new ConcurrentHashMap<>();
    private final List<ZitadelHttpRequest> requests = new ArrayList<>();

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
        long now = clock.now().getEpochSecond();
        Map<String, Object> all = new LinkedHashMap<>(Map.of("iss", issuer, "sub", "user-1", "iat", now, "exp",
                now + 3600, "client_id", "app"));
        all.putAll(claims);
        return new ZitadelJwt(clock).sign(all, signer, Map.of("typ", "at+jwt"));
    }

    /** A signed access token of a user, for one audience. */
    public String token(ZitadelFakeUser user, String audience) {
        Map<String, Object> claims = new LinkedHashMap<>();
        claims.put("aud", audience);
        claims.put("sub", user.id());
        claims.put("auth_time", clock.now().getEpochSecond());
        claims.put("amr", user.mfa() ? List.of("pwd", "mfa") : List.of("pwd"));
        claims.put("scope", String.join(" ", user.scopes()));
        claims.put("urn:zitadel:iam:user:resourceowner:id", user.team());
        Map<String, Object> roles = new LinkedHashMap<>();
        user.roles().forEach(r -> roles.put(r, Map.of(user.team(), user.team())));
        if (!roles.isEmpty()) {
            claims.put("urn:zitadel:iam:org:project:roles", roles);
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
                    issuer + "/authorize", "token_endpoint", issuer + "/token", "jwks_uri", issuer + "/keys")));
        }
        if (path.equals("/keys")) {
            Map<String, Object> jwk = new LinkedHashMap<>(signer.publicKey().jwk());
            jwk.put("alg", signer.publicKey().algorithm());
            if (signer.publicKey().keyId() != null) {
                jwk.put("kid", signer.publicKey().keyId().value());
            }
            return ZitadelHttpResponse.json(200, Json.write(Map.of("keys", List.of(jwk))));
        }
        return ZitadelHttpResponse.of(404);
    }
}
