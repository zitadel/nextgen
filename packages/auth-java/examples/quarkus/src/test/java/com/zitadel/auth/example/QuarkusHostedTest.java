package com.zitadel.auth.example;

import io.quarkus.test.common.http.TestHTTPResource;
import io.quarkus.test.junit.QuarkusTest;
import io.quarkus.test.junit.QuarkusTestProfile;
import io.quarkus.test.junit.TestProfile;
import java.net.URL;
import java.util.Map;
import org.junit.jupiter.api.Test;

@QuarkusTest
@TestProfile(QuarkusHostedTest.Hosted.class)
class QuarkusHostedTest {
    public static class Hosted implements QuarkusTestProfile {
        @Override
        public Map<String, String> getConfigOverrides() {
            // The proxy stays at the root of the site.
            return Map.of("quarkus.rest.path", "/api", "test.hosted", "true");
        }
    }

    @TestHTTPResource("/")
    URL url;

    @Test
    void servesTheHostedProxyAtTheRoot() throws Exception {
        Scenario.runHosted(url.getPort());
    }
}
