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
    void stringsAndFromRoundTrip() {
        var scopes = Stream.of("a", "b").map(ZitadelScope::of).toList();
        assertEquals(List.of("a", "b"), scopes.stream().map(ZitadelScope::value).toList());
    }
}
