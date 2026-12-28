package com.zitadel.auth.client;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.Vectors;
import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.port.ZitadelHttp;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.util.List;
import java.util.Map;
import com.zitadel.auth.internal.Json;
import org.junit.jupiter.api.Test;

class ClientTest {
    private static ZitadelMcpClient client(List<String> privateHosts, String server, String... listed) {
        String issuer = "https://zitadel.example.com";
        ZitadelHttp http = (request, timeout) -> {
            String url = request.url().toString();
            if (url.startsWith(issuer + "/")) {
                return ZitadelHttpResponse.json(200, Json.write(Map.of("issuer", issuer, "authorization_endpoint",
                        issuer + "/authorize", "token_endpoint", issuer + "/token", "jwks_uri", issuer + "/keys",
                        "code_challenge_methods_supported", List.of("S256"))));
            }
            if (url.contains("/.well-known/oauth-protected-resource")) {
                return ZitadelHttpResponse.json(200, Json.write(Map.of("resource", server,
                        "authorization_servers", List.of(issuer))));
            }
            return ZitadelHttpResponse.of(401);
        };
        ZitadelAuth auth = new ZitadelAuth(
                ZitadelAuthConfig.builder().issuer(issuer).clientId("app").clientSecret("test-only")
                        .redirectUrl("https://app.example.com/auth/callback")
                        .secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86400).build(),
                ZitadelAuthOptions.builder().http(http).allowedPrivateHosts(privateHosts).build());
        return new ZitadelMcpClient(auth, new ZitadelMcpClient.Options().appClientServers(listed));
    }

    @Test
    void usesTheApplicationClientOnlyForListedServers() {
        for (var one : Vectors.cases("app_client", "cases")) {
            var c = one.map();
            String server = Vectors.text(c.get("server"));
            var found = client(List.of("zitadel.example.com", "localhost", "mcp.example.com", "other.example.com",
                    "mcp.example.com.other.test"), server, Json.texts(c.get("listed")).toArray(String[]::new));
            var thrown = assertThrows(ZitadelAuthException.class,
                    () -> found.connect(ZitadelResourceUrl.of(server), "ada"), one.id());
            assertEquals(Boolean.TRUE.equals(c.get("used")) ? "login_required" : "server_refused",
                    thrown.code().wire(), one.id());
            one.passed();
        }
        for (var one : Vectors.cases("app_client", "refused")) {
            var options = new ZitadelMcpClient.Options();
            var thrown = assertThrows(ZitadelAuthException.class, () -> options.appClientServers(one.text()),
                    one.id());
            assertEquals("config_invalid", thrown.code().wire(), one.id());
            one.passed();
        }
    }

    @Test
    void refusesTheSharedPrivateAddresses() {
        var file = Vectors.file("addresses");
        for (var one : com.zitadel.auth.Vectors.cases("addresses", "private")) {
            String address = one.text();
            assertTrue(PrivateAddresses.isPrivate(address), address);
            one.passed();
        }
        for (var one : com.zitadel.auth.Vectors.cases("addresses", "public")) {
            String address = one.text();
            assertFalse(PrivateAddresses.isPrivate(address), address);
            one.passed();
        }
    }

    @Test
    void aStoreOfTheCallerNeedsSecrets() {
        ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer("https://zitadel.example.com")
                .clientId("app").build(), ZitadelAuthOptions.builder().build());
        ZitadelTokenStore shared = (ZitadelTokenStore) java.lang.reflect.Proxy.newProxyInstance(
                ZitadelTokenStore.class.getClassLoader(), new Class<?>[] {ZitadelTokenStore.class},
                (proxy, method, arguments) -> null);
        var error = assertThrows(ZitadelAuthException.class,
                () -> new ZitadelMcpClient(auth, new ZitadelMcpClient.Options().redirectUrl("https://app.example.com/callback")
                        .store(shared)));
        assertEquals("secrets", error.field());
        assertDoesNotThrow(() -> new ZitadelMcpClient(auth,
                new ZitadelMcpClient.Options()
                .redirectUrl("https://app.example.com/callback")
                .store(new ZitadelMemoryTokenStore(auth.services().clock()))));
    }

    @Test
    void warnsAboutAStoreThatOnlyThisProcessHas() {
        var seen = new java.util.ArrayList<String>();
        var logger = java.util.logging.Logger.getLogger("zitadel.auth");
        var handler = new java.util.logging.Handler() {
            @Override
            public void publish(java.util.logging.LogRecord record) {
                seen.add(record.getMessage());
            }

            @Override
            public void flush() {
            }

            @Override
            public void close() {
            }
        };
        logger.addHandler(handler);
        try {
            client(List.of(), "https://mcp.example.com");
        } finally {
            logger.removeHandler(handler);
        }
        assertEquals(List.of("config_invalid (store)"), seen);
    }
}
