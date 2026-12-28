package com.zitadel.auth.example;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.jaxrs.ZitadelJaxRsFilter;
import jakarta.enterprise.context.ApplicationScoped;
import jakarta.ws.rs.core.Application;
import java.util.Set;

/** A Helidon MP application with login and a protected API. */
@ApplicationScoped
public class HelidonApp extends Application {
    public static void main(String[] args) {
        io.helidon.microprofile.cdi.Main.main(args);
    }

    @Override
    public Set<Class<?>> getClasses() {
        return Set.of(Shop.class);
    }

    @Override
    public Set<Object> getSingletons() {
        ZitadelAuth auth = Zitadel.auth();
        return Set.of(new ZitadelJaxRsFilter(auth), Shop.guards(auth));
    }
}
