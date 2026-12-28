package com.zitadel.auth.example;

import io.quarkus.test.common.http.TestHTTPResource;
import io.quarkus.test.junit.QuarkusTest;
import jakarta.inject.Inject;
import java.net.URL;
import org.junit.jupiter.api.Test;

@QuarkusTest
class QuarkusAppTest {
    @Inject
    TestAuth auth;

    @TestHTTPResource("/")
    URL url;

    @Test
    void servesLoginAndProtectsResources() throws Exception {
        auth.scenario().call(url.getPort(), "/reactive");
        auth.scenario().refused(url.getPort(), "/reactive", "/reactive/profile");
        auth.scenario().run(url.getPort());
    }
}
