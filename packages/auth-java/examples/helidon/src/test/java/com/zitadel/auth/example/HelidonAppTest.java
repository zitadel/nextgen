package com.zitadel.auth.example;

import io.helidon.microprofile.server.Server;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class HelidonAppTest {
    // The key with which Helidon MP moves an application to another path.
    private static final String PATH = HelidonApp.class.getName() + ".routing-path.path";

    @ParameterizedTest
    @ValueSource(strings = {"", "/api"})
    void servesLoginAndProtectsResources(String path) throws Exception {
        Scenario scenario = new Scenario(path);
        Zitadel.use(scenario.auth);
        Server server = start(path);
        try {
            scenario.run(server.port());
        } finally {
            server.stop();
        }
    }

    @ParameterizedTest
    @ValueSource(strings = "")
    void servesTheHostedProxyAtTheRoot(String path) throws Exception {
        Zitadel.use(Scenario.hosted());
        Server server = start(path);
        try {
            Scenario.runHosted(server.port());
        } finally {
            server.stop();
        }
    }

    private static Server start(String path) {
        System.setProperty(PATH, path.isEmpty() ? "/" : path);
        return Server.builder().port(0).build().start();
    }
}
