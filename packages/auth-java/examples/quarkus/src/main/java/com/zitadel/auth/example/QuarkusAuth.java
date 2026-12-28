package com.zitadel.auth.example;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.jaxrs.ZitadelGuardFeature;
import jakarta.enterprise.context.ApplicationScoped;
import jakarta.enterprise.inject.Produces;
import jakarta.inject.Singleton;

/** All that a Quarkus application adds: the {@link ZitadelAuth} and its guards, as beans. */
@ApplicationScoped
public class QuarkusAuth {
    @Produces
    @Singleton
    ZitadelAuth auth() {
        return Zitadel.auth();
    }

    @Produces
    @Singleton
    ZitadelGuardFeature guards(ZitadelAuth auth) {
        return Shop.guards(auth);
    }
}
