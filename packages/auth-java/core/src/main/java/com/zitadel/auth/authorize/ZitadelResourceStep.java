package com.zitadel.auth.authorize;

import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.internal.Params;
import java.util.List;

public record ZitadelResourceStep(List<ZitadelResourceUrl> resources) implements ZitadelAuthorizeStep {
    @Override
    public ZitadelAuthorizeRequest prepare(ZitadelAuthorizeRequest request) {
        Params next = new Params(request.params());
        resources.forEach(r -> next.add("resource", r.value()));
        return new ZitadelAuthorizeRequest(next, request.state(), request.nonce(), request.verifier());
    }
}
