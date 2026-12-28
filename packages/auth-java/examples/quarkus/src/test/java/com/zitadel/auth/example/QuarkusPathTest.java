package com.zitadel.auth.example;

import io.quarkus.test.common.http.TestHTTPResource;
import io.quarkus.test.junit.QuarkusTest;
import io.quarkus.test.junit.QuarkusTestProfile;
import io.quarkus.test.junit.TestProfile;
import jakarta.inject.Inject;
import java.net.URL;
import java.util.Map;
import org.junit.jupiter.api.Test;

@QuarkusTest
@TestProfile(QuarkusPathTest.BelowApi.class)
class QuarkusPathTest {
    public static class BelowApi implements QuarkusTestProfile {
        @Override
        public Map<String, String> getConfigOverrides() {
            return Map.of("quarkus.rest.path", "/api");
        }
    }

    @Inject
    TestAuth auth;

    @TestHTTPResource("/")
    URL url;

    @Test
    void servesLoginAndProtectsResources() throws Exception {
        auth.scenario().run(url.getPort());
    }
}
