package com.zitadel.auth.client;

import java.net.URI;
import java.util.List;

/**
 * What a platform says about itself to a login server. Only {@code name} and {@code redirectUrls} are
 * required; the other members may be null.
 */
public record ZitadelClientInfo(String name, List<URI> redirectUrls, String applicationType, URI clientUrl,
        URI logoUrl, List<String> grantTypes, List<String> responseTypes) {
    public ZitadelClientInfo(String name, URI... redirectUrls) {
        this(name, List.of(redirectUrls), null, null, null, null, null);
    }
}
