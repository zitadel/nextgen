package com.zitadel.auth.internal;

import static org.junit.jupiter.api.Assertions.*;

import org.junit.jupiter.api.Test;

class BytesTest {
    @Test
    void roundTripsAndRefusesOtherText() {
        var bytes = new byte[] {(byte) 251, (byte) 255, (byte) 254};
        assertEquals("-__-", Bytes.base64Url(bytes));
        assertArrayEquals(bytes, Bytes.fromBase64Url("-__-"));
        var error = assertThrows(IllegalArgumentException.class, () -> Bytes.fromBase64Url("a+b="));
        assertEquals("not base64url", error.getMessage());
    }
}
