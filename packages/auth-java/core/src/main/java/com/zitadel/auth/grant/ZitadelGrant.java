package com.zitadel.auth.grant;

import com.zitadel.auth.internal.Params;

/** The form parameters of one token request. */
public interface ZitadelGrant {
    Params parameters();

    static Params params(java.util.List<com.zitadel.auth.identifier.ZitadelScope> scopes,
            java.util.List<com.zitadel.auth.identifier.ZitadelResourceUrl> resources, String... pairs) {
        Params out = Params.of(pairs);
        if (scopes != null && !scopes.isEmpty()) {
            out.set("scope", scopes.stream().map(s -> s.value()).distinct()
                    .collect(java.util.stream.Collectors.joining(" ")));
        }
        if (resources != null) {
            resources.forEach(r -> out.add("resource", r.value()));
        }
        return out;
    }
}
