package com.zitadel.auth.example;

import com.zitadel.auth.auth.ZitadelAuth;
import jakarta.annotation.Priority;
import jakarta.enterprise.context.ApplicationScoped;
import jakarta.enterprise.inject.Alternative;
import jakarta.enterprise.inject.Produces;
import jakarta.inject.Singleton;
import java.util.Optional;
import org.eclipse.microprofile.config.inject.ConfigProperty;

/** Replaces the {@link ZitadelAuth} of the application with the one of a {@link Scenario}. */
@ApplicationScoped
public class TestAuth {
    @ConfigProperty(name = "quarkus.rest.path")
    Optional<String> path;

    @ConfigProperty(name = "test.hosted", defaultValue = "false")
    boolean hosted;

    private Scenario scenario;

    public synchronized Scenario scenario() {
        if (scenario == null) {
            scenario = new Scenario(path.filter(found -> !found.equals("/")).orElse(""));
        }
        return scenario;
    }

    @Produces
    @Singleton
    @Alternative
    @Priority(1)
    ZitadelAuth auth() {
        return hosted ? Scenario.hosted() : scenario().auth;
    }
}
