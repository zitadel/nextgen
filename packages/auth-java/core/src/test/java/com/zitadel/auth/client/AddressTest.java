package com.zitadel.auth.client;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.SocketTimeoutException;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class AddressTest {
    @Nested
    class IsPrivateAddress {
        @ParameterizedTest
        @ValueSource(strings = {
            "0.0.0.0", "0.1.2.3", "10.0.0.1", "100.64.0.1", "100.100.100.200", "127.0.0.1", "169.254.169.254",
            "172.16.0.1", "192.0.0.192", "192.0.2.1", "192.88.99.1", "192.168.1.1", "198.18.0.1", "198.19.255.1",
            "198.51.100.1", "203.0.113.1", "224.0.0.1", "240.0.0.1", "255.255.255.255", "::", "::1",
            "::127.0.0.1", "::ffff:127.0.0.1", "64:ff9b::a9fe:a9fe", "64:ff9b:1::a00:1", "100::1", "2001::1",
            "2001:db8::1", "2002:7f00:1::", "3fff::1", "fc00::1", "fd00::1", "fe80::1", "fec0::1", "ff02::1"
        })
        void refusesTheSharedAddress(String address) {
            assertTrue(Address.isPrivate(address));
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "1.1.1.1", "8.8.8.8", "100.128.0.1", "193.0.0.1", "2001:4860:4860::8888", "2606:4700:4700::1111"
        })
        void allowsTheSharedAddress(String address) {
            assertFalse(Address.isPrivate(address));
        }

        @ParameterizedTest
        @ValueSource(strings = {"127.0.0.1", "10.1.2.3", "169.254.169.254", "::1", "fd00::1", "::ffff:7f00:1"})
        void refuses(String address) {
            assertTrue(Address.isPrivate(address));
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "::7f00:1", "0:0:0:0:0:ffff:127.0.0.1", "64:ff9b::7f00:1", "64:ff9b:1::a00:1", "2002:7f00:1::",
            "2001:0:4136:e378::1", "2001:db8::1", "3fff::1", "fec0::1", "ff02::1", "100::1", "192.0.0.192",
            "192.0.2.1", "192.88.99.1", "198.18.0.1", "198.19.255.255", "198.51.100.1", "203.0.113.1", "224.0.0.1",
            "240.0.0.1", "255.255.255.255", "not an address", "fe80::1%en0"
        })
        void refusesTheSpecialAddress(String address) {
            assertTrue(Address.isPrivate(address));
        }

        @ParameterizedTest
        @ValueSource(strings = {"93.184.216.34", "172.32.0.1", "2606:4700::1111"})
        void takes(String address) {
            assertFalse(Address.isPrivate(address));
        }
    }

    @Test
    void refusesThePrivateAddressAtConnectTimeAndSendsNothing() throws IOException {
        try (var server = new ServerSocket(0, 50, InetAddress.getLoopbackAddress())) {
            server.setSoTimeout(200);
            var request = ZitadelHttpRequest.of("GET", "https://localhost:" + server.getLocalPort() + "/token")
                    .withHeader("authorization", "Bearer secret");
            var error = assertThrows(ZitadelAuthException.class,
                    () -> new Address().send(request, Duration.ofSeconds(2)));
            assertEquals(ZitadelErrorCode.SERVER_REFUSED, error.code());
            assertThrows(SocketTimeoutException.class, server::accept);
        }
    }

    @Test
    void joinsTheChunksOfAStreamedBody() throws IOException {
        var sent = "4\r\ndata\r\n5\r\n: one\r\n0\r\n\r\n".getBytes(StandardCharsets.UTF_8);
        var body = Address.body(new ByteArrayInputStream(sent),
                Map.of("transfer-encoding", List.of("chunked")), () -> {
                });
        assertEquals("data: one", new String(body.readAllBytes(), StandardCharsets.UTF_8));
    }
}
