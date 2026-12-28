package com.zitadel.auth.client;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.Vectors;
import com.zitadel.auth.internal.Json;
import org.junit.jupiter.api.Test;

class ClientTest {
    @Test
    void refusesTheSharedPrivateAddresses() {
        var file = Vectors.file("addresses");
        for (String address : Json.texts(file.get("private"))) {
            assertTrue(PrivateAddresses.isPrivate(address), address);
        }
        for (String address : Json.texts(file.get("public"))) {
            assertFalse(PrivateAddresses.isPrivate(address), address);
        }
    }
}
