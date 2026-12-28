package com.zitadel.auth.policy;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.net.URI;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class CardTest {
    @Nested
    class ServerCardAndCatalog {
        private final ZitadelServerCard card = new ZitadelServerCard("com.example/todos", "1", "Todos.");
        private final ZitadelMcpEndpoint endpoint =
                new McpFixture().endpoint(new McpFixture.Server(), McpFixture.options());

        @Test
        void describesTheEndpointAndNothingAboutItsTools() {
            var response = endpoint.serverCard(card).apply(ZitadelHttpRequest.get(McpFixture.URL + "/server-card"));
            assertEquals("*", response.header("access-control-allow-origin"));
            var expected = Map.of("name", "com.example/todos", "version", "1", "description", "Todos.", "remotes",
                    List.of(Map.of("type", "streamable-http", "url", McpFixture.URL, "supportedProtocolVersions",
                            ZitadelServerCard.PROTOCOL_VERSIONS)));
            assertEquals(Json.parse(Json.write(expected)), Json.parse(response.text()));
        }

        @Test
        void namesVersionsThatTheSdkServes() {
            assertEquals(List.of("2026-07-28", "2025-11-25", "2025-06-18"), ZitadelServerCard.PROTOCOL_VERSIONS);
        }

        @Test
        void takesOnlyGetAndHead() {
            var response = endpoint.serverCard(card).apply(ZitadelHttpRequest.of("POST", McpFixture.URL));
            assertEquals(405, response.status());
        }

        @ParameterizedTest
        @ValueSource(strings = {"name", "version", "description"})
        void needsA(String field) {
            var broken = new ZitadelServerCard(field.equals("name") ? "" : "n", field.equals("version") ? "" : "1",
                    field.equals("description") ? "" : "d");
            var error = assertThrows(ZitadelAuthException.class, () -> endpoint.serverCard(broken));
            assertEquals("serverCard", error.field());
        }

        @Test
        void listsTheCards() {
            var response = endpoint.aiCatalog(List.of(URI.create(McpFixture.URL + "/server-card")))
                    .apply(ZitadelHttpRequest.get(McpFixture.URL));
            var entries = Json.list(Json.object(response.text()).get("entries"));
            assertEquals(McpFixture.URL + "/server-card", Json.map(entries.get(0)).get("url"));
        }
    }
}
