package com.zitadel.auth.identifier;

import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Test;
import java.util.List;
import java.util.stream.Stream;

class IdentifierTest {
    @Test
    void resourceURLAudienceKeepsText() {
        assertEquals("https://api.example.com/", ZitadelResourceUrl.of("https://api.example.com/").value());
    }

    @Test
    void refusesUserInfo() {
        for (var address : List.of("https://user:s3cret@a.example", "https://user@a.example/x", "https://@a.example")) {
            var issuer = assertThrows(com.zitadel.auth.failure.ZitadelAuthException.class, () -> ZitadelIssuer.of(address));
            var resource = assertThrows(com.zitadel.auth.failure.ZitadelAuthException.class,
                    () -> ZitadelResourceUrl.of(address));
            assertFalse((issuer.getMessage() + resource.getMessage()).contains("s3cret"));
        }
        assertEquals("https://a.example/@x", ZitadelIssuer.of("https://a.example/@x").value());
        assertEquals("https://a.example/@x", ZitadelResourceUrl.of("https://a.example/@x").value());
    }

    @Test
    void stringsAndFromRoundTrip() {
        var scopes = Stream.of("a", "b").map(ZitadelScope::of).toList();
        assertEquals(List.of("a", "b"), scopes.stream().map(ZitadelScope::value).toList());
    }
}
