package com.zitadel.auth.metadata;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.telemetry.ZitadelAttributes;
import java.io.IOException;
import java.net.URI;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** Reads and caches the server metadata of an issuer. */
public final class ZitadelDiscovery {
    private final ZitadelServices services;

    public ZitadelDiscovery(ZitadelServices services) {
        this.services = services;
    }

    public ZitadelServerMetadata discover(String issuer) {
        String key = "zitadel:metadata:" + issuer;
        String cached = services.cache().get(key);
        if (cached != null) {
            return ZitadelServerMetadata.parse(Json.parse(cached), issuer);
        }
        return services.telemetry().observe(ZitadelAttributes.SPAN_METADATA_FETCH, new LinkedHashMap<>(),
                attributes -> fetch(issuer, key, attributes));
    }

    private ZitadelServerMetadata fetch(String issuer, String key, Map<String, Object> attributes) {
        URI url = URI.create(issuer);
        String path = Urls.path(url).replaceFirst("/$", "");
        List<String> addresses = List.of(issuer.replaceFirst("/$", "") + "/.well-known/openid-configuration",
                Urls.origin(url) + "/.well-known/oauth-authorization-server" + path);
        boolean down = false;
        for (String address : addresses) {
            ZitadelHttpResponse response;
            Object document = null;
            try {
                response = services.http().send(new ZitadelHttpRequest("GET", URI.create(address),
                        Map.of("accept", List.of("application/json")), null), services.timeout());
                attributes.put(ZitadelAttributes.STATUS_CODE, response.status());
                if (response.ok()) {
                    document = Json.parse(response.text());
                }
            } catch (IOException | IllegalArgumentException e) {
                throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e);
            }
            if (document != null) {
                ZitadelServerMetadata metadata = ZitadelServerMetadata.parse(document, issuer);
                services.cache().put(key, Json.write(document), 3600);
                return metadata;
            }
            down |= response.status() >= 500;
        }
        throw new ZitadelAuthException(down ? ZitadelErrorCode.SERVER_UNAVAILABLE : ZitadelErrorCode.SERVER_REFUSED);
    }
}
