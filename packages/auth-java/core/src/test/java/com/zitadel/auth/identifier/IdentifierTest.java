package com.zitadel.auth.identifier;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Named;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.Arguments;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.MethodSource;
import org.junit.jupiter.params.provider.ValueSource;
import java.util.List;
import java.util.function.Function;
import java.util.stream.Stream;

class IdentifierTest {
    @Test
    void resourceURLAudienceKeepsText() {
        assertEquals("https://api.example.com/", ZitadelResourceUrl.of("https://api.example.com/").value());
    }

    @Test
    void keepsTheSlashAsAnAudience() {
        var address = ZitadelResourceUrl.of("https://api.example.com/");
        assertEquals("https://api.example.com/", ZitadelAudience.of(address.value()).value());
    }

    @ParameterizedTest
    @CsvSource({
            "https://a.example:443,https://a.example",
            "https://a.example:443/mcp,https://a.example/mcp",
            "HTTPS://A.example:443/Mcp,HTTPS://A.example/Mcp",
            "http://localhost:80/,http://localhost/",
            "http://[::1]:80,http://[::1]",
            "https://a.example:80,https://a.example:80",
            "https://a.example:4430,https://a.example:4430",
            "https://a.example/x:443,https://a.example/x:443",
    })
    void writesAddressAs(String value, String written) {
        assertEquals(written, ZitadelResourceUrl.of(value).value());
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "https://acme.zitadel.cloud",
            "https://acme.zitadel.cloud/",
            "http://localhost:8080",
            "http://127.0.0.1",
            "http://[::1]:1",
    })
    void keepsTheTextOfAnIssuer(String value) {
        assertEquals(value, ZitadelIssuer.of(value).value());
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "",
            "acme.zitadel.cloud",
            "http://example.com",
            " https://a.example",
            "https://a.example#f",
    })
    void refusesAnInvalidIssuer(String value) {
        var error = assertThrows(ZitadelAuthException.class, () -> ZitadelIssuer.of(value));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
        assertEquals("issuer", error.field());
    }

    @ParameterizedTest
    @ValueSource(strings = {
            "",
            "acme.zitadel.cloud",
            "http://example.com",
            " https://a.example",
            "https://a.example#f",
    })
    void refusesAnInvalidResourceUrl(String value) {
        var error = assertThrows(ZitadelAuthException.class, () -> ZitadelResourceUrl.of(value));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
        assertEquals("resourceUrl", error.field());
    }

    @ParameterizedTest
    @ValueSource(strings = {"https://user:s3cret@a.example", "https://user@a.example/x", "https://@a.example"})
    void refusesUserInfoInTheIssuer(String value) {
        var error = assertThrows(ZitadelAuthException.class, () -> ZitadelIssuer.of(value));
        assertEquals("issuer", error.field());
        assertFalse(error.getMessage().contains("s3cret"));
    }

    @ParameterizedTest
    @ValueSource(strings = {"https://user:s3cret@a.example", "https://user@a.example/x", "https://@a.example"})
    void refusesUserInfoInTheResourceUrl(String value) {
        var error = assertThrows(ZitadelAuthException.class, () -> ZitadelResourceUrl.of(value));
        assertEquals("resourceUrl", error.field());
        assertFalse(error.getMessage().contains("s3cret"));
    }

    @Test
    void keepsAnAtSignInThePathOfAnAddress() {
        assertEquals("https://a.example/@x", ZitadelIssuer.of("https://a.example/@x").value());
        assertEquals("https://a.example/@x", ZitadelResourceUrl.of("https://a.example/@x").value());
    }

    @Test
    void stringsAndFromRoundTrip() {
        var scopes = Stream.of("a", "b").map(ZitadelScope::of).toList();
        assertEquals(List.of("a", "b"), scopes.stream().map(ZitadelScope::value).toList());
    }

    @Test
    void roleAndScopeCompareByTheirText() {
        assertEquals("abc/", ZitadelRole.of("abc/").toString());
        assertEquals(ZitadelRole.of("abc/"), ZitadelRole.of("abc/"));
        assertNotEquals(ZitadelRole.of("abc/"), ZitadelRole.of("abc"));
        assertEquals("abc/", ZitadelScope.of("abc/").toString());
        assertEquals(ZitadelScope.of("abc/"), ZitadelScope.of("abc/"));
        assertNotEquals(ZitadelScope.of("abc/"), ZitadelScope.of("abc"));
    }

    @Test
    void refusesAScopeWithAWhitespace() {
        var error = assertThrows(ZitadelAuthException.class, () -> ZitadelScope.of("a b"));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
    }

    static Stream<Arguments> simpleIdentifiers() {
        return Stream.of(
                Arguments.of(Named.of("audience", (Function<String, Object>) ZitadelAudience::of), "audience"),
                Arguments.of(Named.of("clientId", (Function<String, Object>) ZitadelClientId::of), "clientId"),
                Arguments.of(Named.of("keyId", (Function<String, Object>) ZitadelKeyId::of), "keyId"),
                Arguments.of(Named.of("projectId", (Function<String, Object>) ZitadelProjectId::of), "projectId"),
                Arguments.of(Named.of("role", (Function<String, Object>) ZitadelRole::of), "role"),
                Arguments.of(Named.of("scope", (Function<String, Object>) ZitadelScope::of), "scope"),
                Arguments.of(Named.of("serverSessionId", (Function<String, Object>) ZitadelServerSessionId::of), "serverSessionId"),
                Arguments.of(Named.of("sessionId", (Function<String, Object>) ZitadelSessionId::of), "sessionId"),
                Arguments.of(Named.of("teamId", (Function<String, Object>) ZitadelTeamId::of), "teamId"),
                Arguments.of(Named.of("userId", (Function<String, Object>) ZitadelUserId::of), "userId"),
                Arguments.of(Named.of("idpId", (Function<String, Object>) ZitadelIdpId::of), "idpId")
        );
    }

    @ParameterizedTest
    @MethodSource("simpleIdentifiers")
    void keepsTheTextOfAnIdentifier(Function<String, Object> make, String field) {
        assertEquals("abc/", make.apply("abc/").toString());
    }

    @ParameterizedTest
    @MethodSource("simpleIdentifiers")
    void refusesAnEmptyIdentifier(Function<String, Object> make, String field) {
        var error = assertThrows(ZitadelAuthException.class, () -> make.apply(""));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
        assertEquals(field, error.field());
    }
}
