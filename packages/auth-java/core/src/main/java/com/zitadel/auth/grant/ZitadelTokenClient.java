package com.zitadel.auth.grant;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelCredential;
import com.zitadel.auth.credential.ZitadelIdToken;
import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.credential.ZitadelTokenRequest;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.proof.ZitadelDPoPSender;
import com.zitadel.auth.telemetry.ZitadelAttributes;
import java.io.IOException;
import java.net.URI;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Supplier;

/** The token, introspection and revocation endpoints. */
public final class ZitadelTokenClient {
    private static final double MAX_LIFETIME_SECONDS = 1e12;
    private final Supplier<ZitadelServerMetadata> metadata;
    private final ZitadelCredential credential;
    private final ZitadelServices services;
    private final ZitadelClientId clientId;
    private final ZitadelDPoPSender dpop;
    private final Map<String, String> nonces;

    public ZitadelTokenClient(Supplier<ZitadelServerMetadata> metadata, ZitadelCredential credential,
            ZitadelServices services, ZitadelClientId clientId) {
        this(metadata, credential, services, clientId, null, new ConcurrentHashMap<>());
    }

    private ZitadelTokenClient(Supplier<ZitadelServerMetadata> metadata, ZitadelCredential credential,
            ZitadelServices services, ZitadelClientId clientId, ZitadelDPoPSender dpop, Map<String, String> nonces) {
        this.metadata = metadata;
        this.credential = credential;
        this.services = services;
        this.clientId = clientId;
        this.dpop = dpop;
        this.nonces = nonces;
    }

    public ZitadelServices services() {
        return services;
    }

    public ZitadelTokenClient withCredential(ZitadelCredential next) {
        return new ZitadelTokenClient(metadata, next, services, clientId, dpop, nonces);
    }

    public ZitadelTokenClient withDpop(ZitadelDPoPSender sender) {
        return new ZitadelTokenClient(metadata, credential, services, clientId, sender, new ConcurrentHashMap<>());
    }

    public ZitadelTokenSet request(ZitadelGrant grant) {
        return services.telemetry().observe(ZitadelAttributes.SPAN_TOKEN_REQUEST, new LinkedHashMap<>(), attributes -> {
            try {
                return exchange(grant, attributes);
            } catch (ZitadelAuthException e) {
                if (e.serverError() != null) {
                    attributes.put(ZitadelAttributes.SERVER_ERROR, e.serverError());
                }
                throw e;
            }
        });
    }

    private ZitadelTokenSet exchange(ZitadelGrant grant, Map<String, Object> attributes) {
        ZitadelServerMetadata server = metadata.get();
        long started = services.clock().now().toEpochMilli();
        Params parameters = grant.parameters();
        attributes.put(ZitadelAttributes.GRANT_TYPE, parameters.get("grant_type"));
        Map<String, Object> body = token(server, grant, parameters);
        Object access = body.get("access_token");
        String wanted = dpop == null ? "bearer" : "dpop";
        if (Json.text(access) == null || !String.valueOf(body.get("token_type")).equalsIgnoreCase(wanted)) {
            if (dpop != null) {
                throw ZitadelAuthException.standard(ZitadelErrorCode.PROOF_INVALID, "RFC 9449", null);
            }
            throw new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID);
        }
        Double seconds = body.get("expires_in") instanceof Number n ? Double.valueOf(n.doubleValue()) : null;
        if (body.get("expires_in") instanceof String s && s.matches("\\d{1,12}")) {
            seconds = Double.valueOf(s);
        }
        // A lifetime that no clock can hold is as good as none.
        if (seconds != null && !(Math.abs(seconds) <= MAX_LIFETIME_SECONDS)) {
            seconds = null;
        }
        String refresh = Json.text(body.get("refresh_token"));
        String id = Json.text(body.get("id_token"));
        String scope = Json.text(body.get("scope"));
        return new ZitadelTokenSet(ZitadelAccessToken.of((String) access),
                seconds == null ? null : java.time.Instant.ofEpochMilli(started + (long) (seconds * 1000)),
                refresh == null ? null : ZitadelRefreshToken.of(refresh),
                id == null ? null : ZitadelIdToken.of(id),
                scope == null ? List.of() : Arrays.stream(scope.split(" ")).filter(s -> !s.isEmpty())
                        .map(ZitadelScope::of).toList());
    }

    private Map<String, Object> token(ZitadelServerMetadata server, ZitadelGrant grant, Params parameters) {
        if (dpop != null && (server.dpopSigningAlgValuesSupported() == null
                || !server.dpopSigningAlgValuesSupported().contains(dpop.algorithm()))) {
            throw ZitadelAuthException.standard(ZitadelErrorCode.SERVER_REFUSED, "RFC 9449", null);
        }
        return send(server.tokenEndpoint(), parameters, false, grant::parameters);
    }

    public Map<String, Object> introspect(ZitadelAccessToken token) {
        String url = metadata.get().introspectionEndpoint();
        if (url == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
        }
        Params parameters = Params.of("token", token.reveal());
        return send(url, parameters, false, () -> parameters);
    }

    public void revoke(ZitadelSecret token) {
        String url = metadata.get().revocationEndpoint();
        if (url == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
        }
        String hint = token instanceof ZitadelRefreshToken ? "refresh_token" : "access_token";
        Params parameters = Params.of("token", token.reveal(), "token_type_hint", hint);
        send(url, parameters, true, () -> parameters);
    }

    private Map<String, Object> send(String url, Params body, boolean empty, Supplier<Params> again) {
        String before = nonces.get(url);
        try {
            return attempt(url, body, empty);
        } catch (ZitadelAuthException e) {
            boolean asked = "use_dpop_nonce".equals(e.serverError())
                    && !java.util.Objects.equals(nonces.get(url), before);
            if (!asked) {
                throw e;
            }
            return attempt(url, again.get(), empty);
        }
    }

    private Map<String, Object> attempt(String url, Params body, boolean empty) {
        Map<String, String> headers = new LinkedHashMap<>();
        headers.put("accept", "application/json");
        headers.put("content-type", "application/x-www-form-urlencoded");
        if (credential == null) {
            throw ZitadelAuthException.config("clientId");
        }
        ZitadelTokenRequest request = credential.authenticate(
                new ZitadelTokenRequest(url, headers, body, metadata.get().issuer(), clientId));
        Map<String, List<String>> all = new LinkedHashMap<>();
        request.headers().forEach((name, value) -> all.put(name, List.of(value)));
        ZitadelHttpRequest out = new ZitadelHttpRequest("POST", URI.create(request.url()), all, null)
                .withBody(request.body().toString());
        if (dpop != null) {
            ZitadelHttpRequest proven = dpop.prove(ZitadelHttpRequest.of("POST", request.url()), null,
                    nonces.get(url));
            out = out.withHeader("dpop", proven.header("dpop"));
        }
        ZitadelHttpResponse response;
        try {
            response = services.http().send(out, services.timeout());
        } catch (IOException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e);
        }
        String nonce = dpop == null ? null : response.header("dpop-nonce");
        if (nonce != null && !nonce.isEmpty()) {
            nonces.put(url, nonce);
        }
        Map<String, Object> parsed;
        try {
            parsed = Json.object(response.text());
        } catch (IllegalArgumentException e) {
            parsed = null;
        }
        if (response.ok() && (parsed != null || empty)) {
            return parsed == null ? Map.of() : parsed;
        }
        if (parsed != null && "consent_required".equals(parsed.get("error"))) {
            throw ZitadelAuthException.consentRequired(parsed.get("consent_url") instanceof String u ? u : null,
                    parsed.get("cause") instanceof String c ? c : null, null);
        }
        boolean down = response.status() >= 500 || response.status() == 429 || response.ok();
        throw new ZitadelAuthException(
                down ? ZitadelErrorCode.SERVER_UNAVAILABLE : ZitadelErrorCode.SERVER_REFUSED, null, null, null,
                parsed != null && parsed.get("error") instanceof String s ? s : null,
                parsed != null && parsed.get("error_description") instanceof String d ? d : null, null);
    }
}
