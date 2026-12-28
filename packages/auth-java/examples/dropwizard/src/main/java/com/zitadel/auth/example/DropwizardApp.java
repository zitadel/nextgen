package com.zitadel.auth.example;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.jaxrs.ZitadelJaxRsFilter;
import com.zitadel.auth.servlet.ZitadelServletFilter;
import io.dropwizard.core.Application;
import io.dropwizard.core.Configuration;
import io.dropwizard.core.setup.Environment;

/** A Dropwizard application with login and a protected API. */
public class DropwizardApp extends Application<Configuration> {
    public static void main(String[] args) throws Exception {
        new DropwizardApp().run(args);
    }

    @Override
    public void run(Configuration configuration, Environment environment) {
        ZitadelAuth auth = Zitadel.auth();
        if (auth.config().hosted()) {
            // The proxy of the hosted mode is at the root of the site, also below another "server.rootPath".
            environment.servlets().addFilter("zitadel", new ZitadelServletFilter(auth))
                    .addMappingForUrlPatterns(null, false, "/*");
        } else {
            environment.jersey().register(new ZitadelJaxRsFilter(auth));
        }
        environment.jersey().register(Shop.guards(auth));
        environment.jersey().register(Shop.class);
    }
}
