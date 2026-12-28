package com.zitadel.auth.authorize;

import java.util.List;

public record ZitadelAssuranceStep(ZitadelAssurance assurance, List<String> mfaAcrValues)
        implements ZitadelAuthorizeStep {
    public ZitadelAssuranceStep {
        assurance.check();
        mfaAcrValues = mfaAcrValues == null ? List.of("mfa") : List.copyOf(mfaAcrValues);
    }

    @Override
    public ZitadelAuthorizeRequest prepare(ZitadelAuthorizeRequest request) {
        List<String> values = !assurance.acr().isEmpty() ? assurance.acr()
                : assurance.mfa() ? mfaAcrValues : List.of();
        ZitadelAuthorizeRequest next = request;
        if (assurance.maxAgeSeconds() != null) {
            next = next.with("max_age", assurance.maxAgeSeconds().toString());
        }
        return values.isEmpty() ? next : next.with("acr_values", String.join(" ", values));
    }
}
