package com.zitadel.auth.client;

import com.zitadel.auth.credential.ZitadelPublicCredential;
import com.zitadel.auth.credential.ZitadelSignedCredential;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.jose.ZitadelSigner;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import com.zitadel.auth.port.ZitadelClock;
import java.net.URI;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** A Client ID Metadata Document: the client ID is the address of this document, which the application serves. */
public final class ZitadelClientDocument implements ZitadelRegistration {
    private final URI url;
    private final String body;
    private final ZitadelSigner signer;
    private final long cacheForSeconds;

    public ZitadelClientDocument(URI url, ZitadelClientInfo info) {
        this(url, info, null, 3600);
    }

    /** With a signer the platform proves itself with {@code private_key_jwt}. */
    public ZitadelClientDocument(URI url, ZitadelClientInfo info, ZitadelSigner signer, long cacheForSeconds) {
        if (!"https".equals(url.getScheme()) || url.getHost() == null || url.getRawPath() == null
                || url.getRawPath().length() < 2 || url.getRawFragment() != null || url.getRawUserInfo() != null
                || info.name() == null || info.name().isEmpty() || info.redirectUrls().isEmpty()
                || cacheForSeconds < 0) {
            throw ZitadelAuthException.config("clientDocument");
        }
        this.url = url;
        this.signer = signer;
        this.cacheForSeconds = cacheForSeconds;
        boolean local = info.redirectUrls().stream().allMatch(one -> one.getScheme() == null
                || !List.of("http", "https").contains(one.getScheme()) || Urls.isLoopback(one.getHost()));
        Map<String, Object> fields = new LinkedHashMap<>(Json.of("client_id", url.toString(), "client_name",
                info.name(), "redirect_uris", info.redirectUrls().stream().map(URI::toString).toList(),
                "application_type", info.applicationType() != null ? info.applicationType() : local ? "native" : "web",
                "client_uri", info.clientUrl() == null ? null : info.clientUrl().toString(), "logo_uri",
                info.logoUrl() == null ? null : info.logoUrl().toString(), "grant_types",
                info.grantTypes() != null ? info.grantTypes() : List.of("authorization_code", "refresh_token"),
                "response_types", info.responseTypes() != null ? info.responseTypes() : List.of("code"),
                "token_endpoint_auth_method", signer == null ? "none" : "private_key_jwt"));
        if (signer != null) {
            ZitadelPublicKey key = signer.publicKey();
            Map<String, Object> jwk = new LinkedHashMap<>(key.jwk());
            jwk.put("alg", key.algorithm());
            jwk.put("use", "sig");
            if (key.keyId() != null) {
                jwk.put("kid", key.keyId().value());
            }
            fields.put("jwks", Map.of("keys", List.of(jwk)));
        }
        this.body = Json.write(fields);
    }

    /** The document. */
    public Map<String, Object> toMap() {
        return Json.object(body);
    }

    public ZitadelClientDocumentHandler handler() {
        return new ZitadelClientDocumentHandler(Urls.path(url), body, cacheForSeconds);
    }

    @Override
    public ZitadelRegisteredClient client(ZitadelServerMetadata server) {
        if (!server.clientIdMetadataDocumentSupported()) {
            return null;
        }
        ZitadelClientId clientId = ZitadelClientId.of(url.toString());
        return new ZitadelRegisteredClient(clientId, signer == null ? new ZitadelPublicCredential(clientId)
                : new ZitadelSignedCredential(signer, clientId, ZitadelClock.SYSTEM, null));
    }
}
