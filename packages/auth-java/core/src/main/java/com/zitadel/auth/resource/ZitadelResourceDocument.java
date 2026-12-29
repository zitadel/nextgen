package com.zitadel.auth.resource;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.proof.ZitadelBinding;
import com.zitadel.auth.proof.ZitadelDPoPChecker;
import com.zitadel.auth.proof.ZitadelProofChecker;
import java.net.URI;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
/** The protected resource metadata of RFC 9728. */
public final class ZitadelResourceDocument {
    private final Map<String, Object> fields = new LinkedHashMap<>();
    private final String url;
    /** {@code scopes} and {@code proofs} may be null. */
    public ZitadelResourceDocument(ZitadelResourceUrl resource, List<String> issuers, List<ZitadelScope> scopes,
            List<ZitadelProofChecker> proofs) {
        URI address = URI.create(resource.value());
        String path = Urls.path(address);
        url = Urls.origin(address) + "/.well-known/oauth-protected-resource" + (path.equals("/") ? "" : path);
        ZitadelDPoPChecker dpop = ZitadelBinding.dpop(proofs == null ? List.of() : proofs);
        fields.put("resource", resource.value());
        fields.put("authorization_servers", issuers);
        if (scopes != null && !scopes.isEmpty()) {
            fields.put("scopes_supported", scopes.stream().map(ZitadelScope::value).toList());
        }
        fields.put("bearer_methods_supported", List.of("header"));
        if (dpop != null) {
            fields.put("dpop_signing_alg_values_supported", dpop.algorithms());
            if (!dpop.allowBearer()) {
                fields.put("dpop_bound_access_tokens_required", true);
            }
        }
    }
    public String url() {
        return url;
    }
    public Map<String, Object> toMap() {
        return Collections.unmodifiableMap(fields);
    }
    public ZitadelHttpResponse toResponse() {
        return ZitadelHttpResponse.json(200, Json.write(fields)).withHeader("access-control-allow-origin", "*");
    }
}
