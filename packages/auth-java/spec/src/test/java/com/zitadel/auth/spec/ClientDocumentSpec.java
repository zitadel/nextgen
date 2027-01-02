package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;
import com.zitadel.auth.client.ZitadelClientDocument;
import com.zitadel.auth.client.ZitadelClientInfo;
import java.net.URI;

class ClientDocumentSpec {
    private static final ZitadelClientInfo INFO =
            new ZitadelClientInfo("Orders", URI.create("https://app.example.com/callback"));

    @Test
    void isServedAtItsOwnAddress() {
        String address = "https://app.example.com/oauth/client.json";
        var handler = new ZitadelClientDocument(URI.create(address), INFO).handler();
        App a = app("zitadel").on("/oauth/client.json", (request, context) -> handler.handle(request));
        var found = a.get("/oauth/client.json");
        assertEquals(200, found.status());
        assertTrue(found.body().contains("\"client_id\":\"" + address + "\""), found.body());
    }

    @ParameterizedTest
    @ValueSource(strings = {"http://app.example.com/client.json", "https://app.example.com"})
    void cannotUseAsClientId(String address) {
        var error = assertThrows(ZitadelAuthException.class,
                () -> new ZitadelClientDocument(URI.create(address), INFO), address);
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
    }

    @Test
    void servesTheDocumentOnlyForReading() {
        String address = "https://app.example.com/oauth/client.json";
        var handler = new ZitadelClientDocument(URI.create(address), INFO).handler();
        App a = app("zitadel").on("/oauth/client.json", (request, context) -> handler.handle(request));
        assertTrue(a.send("POST", "/oauth/client.json", null, null).status() >= 400);
    }
}
