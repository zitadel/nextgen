package com.zitadel.auth.example;

import io.dropwizard.core.Configuration;
import io.dropwizard.testing.ConfigOverride;
import io.dropwizard.testing.DropwizardTestSupport;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class DropwizardAppTest {
    @ParameterizedTest
    @ValueSource(strings = {"", "/api"})
    void servesLoginAndProtectsResources(String path) throws Exception {
        Scenario scenario = new Scenario(path);
        Zitadel.use(scenario.auth);
        var support = start(path);
        try {
            scenario.run(support.getLocalPort());
        } finally {
            support.after();
        }
    }

    @ParameterizedTest
    @ValueSource(strings = {"", "/api"})
    void servesTheHostedProxyAtTheRoot(String path) throws Exception {
        Zitadel.use(Scenario.hosted());
        var support = start(path);
        try {
            Scenario.runHosted(support.getLocalPort());
        } finally {
            support.after();
        }
    }

    private static DropwizardTestSupport<Configuration> start(String path) throws Exception {
        var support = new DropwizardTestSupport<Configuration>(DropwizardApp.class, (String) null,
                ConfigOverride.randomPorts(), ConfigOverride.config("server.rootPath", path.isEmpty() ? "/" : path));
        support.before();
        return support;
    }
}
