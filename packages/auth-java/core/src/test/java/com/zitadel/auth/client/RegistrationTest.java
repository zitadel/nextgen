package com.zitadel.auth.client;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.TestKeys;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.net.URI;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class RegistrationTest {
    private static final URI URL = URI.create("https://agent.example.com/client.json");
    private static final ZitadelClientInfo INFO = new ZitadelClientInfo("a", URI.create("https://a.example/cb"));

    @Nested
    class ClientDocument {
        @Test
        void servesItselfWithALifetime() {
            var handler = new ZitadelClientDocument(URL, INFO, null, 600).handler();
            var response = handler.handle(ZitadelHttpRequest.get(URL.toString()));
            assertEquals("public, max-age=600", response.header("cache-control"));
            var document = com.zitadel.auth.internal.Json.object(response.text());
            assertEquals(URL.toString(), document.get("client_id"));
            assertEquals("web", document.get("application_type"));
            assertEquals("none", document.get("token_endpoint_auth_method"));
            assertEquals(405, handler.handle(ZitadelHttpRequest.of("POST", URL.toString())).status());
            assertEquals(404,
                    handler.handle(ZitadelHttpRequest.get(URL.resolve("/other").toString())).status());
        }

        @Test
        void saysNativeForLocalRedirectAddressesOnly() {
            var local = new ZitadelClientInfo("a", URI.create("http://127.0.0.1/cb"));
            assertEquals("native", new ZitadelClientDocument(URL, local).toMap().get("application_type"));
        }

        @Test
        void listsThePublicKeyOfASigner() {
            var signer = TestKeys.signer();
            var document = new ZitadelClientDocument(URL, INFO, signer, 3600).toMap();
            assertEquals("private_key_jwt", document.get("token_endpoint_auth_method"));
            var keys = (List<?>) ((Map<?, ?>) document.get("jwks")).get("keys");
            var key = (Map<?, ?>) keys.get(0);
            assertEquals("sig", key.get("use"));
            assertEquals(signer.publicKey().algorithm(), key.get("alg"));
        }

        @Test
        void appliesWhereTheServerReadsDocuments() {
            var document = new ZitadelClientDocument(URL, INFO);
            Map<String, Object> fields = new java.util.LinkedHashMap<>(Map.of("issuer", "https://a.example",
                    "authorization_endpoint", "https://a.example/a", "token_endpoint", "https://a.example/t"));
            assertNull(document.client(ZitadelServerMetadata.parse(fields, "https://a.example")));
            fields.put("client_id_metadata_document_supported", true);
            var found = document.client(ZitadelServerMetadata.parse(fields, "https://a.example"));
            assertEquals(URL.toString(), found.clientId().value());
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "https://agent.example.com", "http://agent.example.com/c.json", "https://u@agent.example.com/c.json",
            "https://agent.example.com/c.json#x"
        })
        void refuses(String address) {
            var error = assertThrows(ZitadelAuthException.class,
                    () -> new ZitadelClientDocument(URI.create(address), INFO));
            assertEquals("clientDocument", error.field());
        }
    }
}
