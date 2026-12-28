package com.zitadel.auth.client;

import static org.junit.jupiter.api.Assertions.assertEquals;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

class CheckedHttpTest {
    @Test
    void joinsTheChunksOfAStreamedBody() throws IOException {
        var sent = "4\r\ndata\r\n5\r\n: one\r\n0\r\n\r\n".getBytes(StandardCharsets.UTF_8);
        var body = CheckedHttp.body(new ByteArrayInputStream(sent),
                Map.of("transfer-encoding", List.of("chunked")), () -> {
                });
        assertEquals("data: one", new String(body.readAllBytes(), StandardCharsets.UTF_8));
    }
}
