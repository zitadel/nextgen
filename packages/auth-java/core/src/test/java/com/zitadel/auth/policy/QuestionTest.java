package com.zitadel.auth.policy;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import java.net.URI;
import java.time.Duration;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class QuestionTest {
    @Nested
    class AskURL {
        private final McpFixture mcp = new McpFixture();
        private final McpFixture.Server server = new McpFixture.Server().tool("connect", null);
        private final ZitadelMcpEndpoint endpoint = mcp.endpoint(server, McpFixture.options());

        private ZitadelPrincipal ada() {
            endpoint.handle(mcp.request("tools/call", Map.of("name", "connect"), Map.of("sub", "ada")));
            return server.principals.get(server.principals.size() - 1);
        }

        private ZitadelMcpEndpoint.Asked ask(boolean opensLinks, String path, String message, Long ttl) {
            return endpoint.askUrl(ada(), "connect", Map.of(), opensLinks,
                    new ZitadelUrlQuestion(path, message, ttl));
        }

        private String link() {
            var result = ask(true, "/connect/google", "Connect first.", null).result();
            var url = Json.map(Json.map(Json.map(result.get("inputRequests")).get("url")).get("params")).get("url");
            return (String) url;
        }

        private ZitadelUrlAnswer open(String address, String user) {
            var request = ZitadelFakeUser.named(user).request("GET", URI.create(address).getPath(), mcp.clock);
            return endpoint.urlAnswer(ZitadelHttpRequest.get(address).withHeader("cookie", request.header("cookie")));
        }

        private ZitadelErrorCode refused(String address, String user) {
            return assertThrows(ZitadelAuthException.class, () -> open(address, user)).code();
        }

        @Test
        void asksWithALinkAndTakesTheAnswerOfThatUserOnce() {
            String address = link();
            assertTrue(address.startsWith("https://mcp.example.com/connect/google?question="), address);
            assertFalse(Params.parse(URI.create(address).getRawQuery()).get("question").isEmpty());
            open(address, "ada").complete();
            assertTrue(ask(true, "/connect/google", "Connect first.", null).answered());
            assertFalse(ask(true, "/connect/google", "Connect first.", null).answered());
        }

        @Test
        void refusesAnotherUserAChangedLinkAndAnOldQuestion() {
            String address = link();
            assertEquals(ZitadelErrorCode.PERMISSION_MISSING, refused(address, "eve"));
            assertEquals(ZitadelErrorCode.CALLBACK_INVALID, refused(address + "x", "ada"));
            mcp.clock.advance(Duration.ofSeconds(601));
            assertEquals(ZitadelErrorCode.CALLBACK_INVALID, refused(address, "ada"));
        }

        @Test
        void theSameQuestionUnderTwoIssuersGetsADifferentKey() {
            var otherAuth = new com.zitadel.auth.ZitadelAuth(
                    com.zitadel.auth.config.ZitadelAuthConfig.builder().issuer("https://other.example.com")
                            .clientId("app").redirectUrl("https://app.example.com/auth/callback")
                            .secrets(ZitadelFakeUser.TEST_SECRET).lifetime(3600, 86_400).build(),
                    com.zitadel.auth.ZitadelAuthOptions.builder().http(mcp.issuer).clock(mcp.clock).build());
            var otherEndpoint = new ZitadelMcpEndpoint(otherAuth, server, McpFixture.options());
            var question = new ZitadelUrlQuestion("/connect/google", "Connect first.", null);
            var here = ask(true, "/connect/google", "Connect first.", null).result().get("requestState");
            var there = otherEndpoint.askUrl(ada(), "connect", Map.of(), true, question).result().get("requestState");
            assertNotEquals(here, there);
        }

        @Test
        void givesTheLinkAsTextToAClientThatCannotOpenOne() {
            var result = ask(false, "/connect/google", "Connect first.", null).result();
            assertEquals(true, result.get("isError"));
            assertTrue(Json.write(result.get("content")).contains("/connect/google?question="));
        }

        @ParameterizedTest
        @CsvSource({
            "https://evil.example/x,m,", "//evil.example/x,m,", "/connect,'',", "/connect,m,3601"
        })
        void refuses(String path, String message, Long ttl) {
            var error = assertThrows(ZitadelAuthException.class, () -> ask(true, path, message, ttl));
            assertEquals("question", error.field());
        }
    }

    @Nested
    class AskConsent {
        private final McpFixture mcp = new McpFixture();
        private final McpFixture.Server server = new McpFixture.Server().tool("connect", null);
        private final ZitadelMcpEndpoint endpoint = mcp.endpoint(server,
                McpFixture.options().consentOrigins("https://accounts.example.com"));

        private ZitadelPrincipal ada() {
            endpoint.handle(mcp.request("tools/call", Map.of("name", "connect"), Map.of("sub", "ada")));
            return server.principals.get(server.principals.size() - 1);
        }

        private ZitadelMcpEndpoint.Asked consent(String link, boolean opensLinks) {
            return endpoint.askConsent(ada(), "connect", Map.of(), opensLinks,
                    ZitadelAuthException.consentRequired(link, "terms", null));
        }

        private String linkOf(ZitadelMcpEndpoint.Asked asked) {
            var url = Json.map(Json.map(Json.map(asked.result().get("inputRequests")).get("url")).get("params"));
            return (String) url.get("url");
        }

        @Test
        void offersTheConsentPageOfTheLoginServerAsALink() {
            var link = "https://zitadel.example.com/consent?id=1";
            assertEquals(link, linkOf(consent(link, true)));
        }

        @Test
        void offersALinkOnAListedConsentOrigin() {
            var link = "https://accounts.example.com/consent";
            assertEquals(link, linkOf(consent(link, true)));
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "https://evil.example/consent", "http://zitadel.example.com/consent",
            "https://zitadel.example.com@evil.example/consent", "https://zitadel.example.com.evil.example/consent",
            "http://accounts.example.com/consent"
        })
        void refusesTheLink(String link) {
            var error = assertThrows(ZitadelAuthException.class, () -> consent(link, true));
            assertEquals("consentUrl", error.field());
        }

        @Test
        void givesTheTextWithoutALinkToAClientThatCannotOpenOne() {
            var result = consent("https://accounts.example.com/consent", false).result();
            assertEquals(true, result.get("isError"));
            assertFalse(Json.write(result.get("content")).contains("https://"));
        }

        @Test
        void refusesAConsentOriginThatIsNotAnHttpsOrigin() {
            var error = assertThrows(ZitadelAuthException.class, () -> mcp.endpoint(server,
                    McpFixture.options().consentOrigins("http://accounts.example.com")));
            assertEquals("config_invalid (consentOrigins)", error.getMessage());
        }
    }
}
