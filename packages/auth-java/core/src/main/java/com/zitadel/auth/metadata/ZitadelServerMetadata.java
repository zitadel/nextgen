package com.zitadel.auth.metadata;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Urls;
import java.util.List;
import java.util.Map;

/** The metadata of the authorization server. Every endpoint but the token endpoint may be null. */
public record ZitadelServerMetadata(String issuer, String authorizationEndpoint, String tokenEndpoint, String keysUrl,
        String introspectionEndpoint, String revocationEndpoint, String endSessionEndpoint, String userinfoEndpoint,
        boolean authorizationResponseIssParameterSupported, boolean clientIdMetadataDocumentSupported,
        List<String> dpopSigningAlgValuesSupported) {

    /** Reads a metadata document and checks its issuer, character for character. */
    public static ZitadelServerMetadata parse(Object document, String issuer) {
        if (!(document instanceof Map<?, ?>)) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
        }
        Map<String, Object> source = Json.map(document);
        Object published = source.get("issuer");
        if (!issuer.equals(published)) {
            if (published instanceof String text && (issuer.equals(text + "/") || text.equals(issuer + "/"))) {
                throw ZitadelAuthException.config("issuer");
            }
            throw new ZitadelAuthException(ZitadelErrorCode.ISSUER_MISMATCH);
        }
        String token = secure(source, "token_endpoint");
        if (token == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
        }
        Object algorithms = source.get("dpop_signing_alg_values_supported");
        return new ZitadelServerMetadata(issuer, secure(source, "authorization_endpoint"), token,
                secure(source, "jwks_uri"), secure(source, "introspection_endpoint"),
                secure(source, "revocation_endpoint"), secure(source, "end_session_endpoint"),
                secure(source, "userinfo_endpoint"),
                Boolean.TRUE.equals(source.get("authorization_response_iss_parameter_supported")),
                Boolean.TRUE.equals(source.get("client_id_metadata_document_supported")),
                algorithms instanceof List<?> l ? l.stream().filter(String.class::isInstance).map(String.class::cast)
                        .toList() : null);
    }

    private static String secure(Map<String, Object> source, String name) {
        return source.get(name) instanceof String value && Urls.isSecure(value) ? value : null;
    }
}
