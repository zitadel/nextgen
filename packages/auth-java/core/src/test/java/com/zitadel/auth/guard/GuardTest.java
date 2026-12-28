package com.zitadel.auth.guard;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelChallenge;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class GuardTest {
    private static final String URL = "https://app.example.com/";

    private static ZitadelHttpRequest authorized(String header, String url) {
        return ZitadelHttpRequest.get(url).withHeader("authorization", header);
    }

    private static ZitadelRefuse refuse(int status) {
        return ZitadelRefuse.of(status, ZitadelErrorCode.PERMISSION_MISSING);
    }

    @ParameterizedTest
    @CsvSource({"403,false,403", "200,false,500", "503,true,503"})
    void results(int status, boolean problemDetails, int written) {
        var result = ZitadelRefuse.of(status, ZitadelErrorCode.TRY_AGAIN, List.of(), Map.of("x-a", "b"),
                problemDetails, null);
        var response = result.toResponse();
        assertEquals(written, response.status());
        assertEquals("b", response.header("x-a"));
        assertEquals(problemDetails, response.body().length > 0);
    }

    @Test
    void bearerToken() {
        assertEquals("abc", ZitadelGuards.bearerToken(authorized("bearer abc", URL)).reveal());
        assertNull(ZitadelGuards.bearerToken(authorized("Basic abc", URL)));
        for (var bad : List.of(authorized("Bearer", URL), authorized("Bearer a b", URL),
                authorized("Bearer a,b", URL), authorized("Bearer abc", URL + "?access_token=x"))) {
            var refused = assertThrows(ZitadelAuthException.class, () -> ZitadelGuards.bearerToken(bad));
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, refused.code());
        }
    }

    private static ZitadelGuardParts nothing() {
        return new ZitadelGuardParts(null, null, null, null, null, null, 0, null, null, null, null);
    }

    @Test
    void rejectConfiguration() {
        var parts = nothing();
        var issuer = com.zitadel.auth.identifier.ZitadelIssuer.of("https://i.example");
        var empty = new ZitadelRejectOptions(List.of(), null, null, null, false);
        assertThrows(ZitadelAuthException.class, () -> new ZitadelRejectGuard(parts, empty));
        var services = new ZitadelRejectOptions(List.of(com.zitadel.auth.dialect.ZitadelPrincipalKind.SERVICE),
                null, null, null, false);
        assertThrows(ZitadelAuthException.class, () -> new ZitadelRejectGuard(parts, services));
        assertThrows(ZitadelAuthException.class,
                () -> new com.zitadel.auth.dialect.ZitadelExpectation(issuer, List.<ZitadelAudience>of(), null));
        var refused = (ZitadelRefuse) new ZitadelRejectGuard(parts, null).decide(ZitadelHttpRequest.get(URL));
        assertEquals(401, refused.status());
        assertTrue(refused.toResponse().header("www-authenticate").startsWith("Bearer"));
    }

    @Test
    void aRefusalHasNoBodyWithoutProblemDetails() {
        var response = refuse(403).toResponse();
        assertEquals(403, response.status());
        assertEquals("", response.text());
    }

    @Test
    void aBearerTokenIsNotADPoPToken() {
        assertNull(ZitadelGuards.bearerToken(authorized("DPoP at", URL)));
    }

    @Test
    void aResultThatPassesCanAddHeaders() {
        ZitadelGuard adding = (request, context) -> new ZitadelProceed(null, null, Map.of("dpop-nonce", "n"));
        var result = (ZitadelProceed) new ZitadelAllGuards(adding).decide(ZitadelHttpRequest.get(URL));
        assertEquals("n", result.headers().get("dpop-nonce"));
        var refused = ZitadelRefuse.of(401, ZitadelErrorCode.LOGIN_REQUIRED,
                List.of(ZitadelChallenge.builder().build(), ZitadelChallenge.builder().scheme("DPoP").build()),
                Map.of(), false, null);
        assertEquals("Bearer, DPoP", refused.toResponse().header("www-authenticate"));
    }

    @ParameterizedTest
    @CsvSource({
        "app.example.com,true", "localhost.evil.example,true", "10.0.0.2:8080,true", "localhost:3000,false",
        "127.0.0.1,false", "[::1]:8080,false", "app.localhost,true", "127.0.0.2,true"
    })
    void cookiesAreSecureExceptOnTheOwnMachine(String host, boolean secure) {
        var request = ZitadelHttpRequest.get("http://" + host + "/");
        assertEquals(List.of(secure ? "a=1; Path=/; Secure" : "a=1; Path=/"),
                ZitadelGuardContext.secured(request, List.of("a=1; Path=/")));
        assertEquals(List.of("a=1; secure"),
                ZitadelGuardContext.secured(ZitadelHttpRequest.get(URL), List.of("a=1; secure")));
    }
}
