package com.zitadel.auth.internal;

import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.io.InterruptedIOException;
import java.net.ServerSocket;
import java.net.Socket;
import java.time.Duration;
import org.junit.jupiter.api.Test;

class DeadlineTest {
    @Test
    void closesAConnectionThatIsStillReadAtTheDeadline() throws Exception {
        try (var server = new ServerSocket(0)) {
            Thread.ofVirtual().start(() -> {
                try (var socket = server.accept()) {
                    while (true) {
                        socket.getOutputStream().write('a');
                        Thread.sleep(20);
                    }
                } catch (java.io.IOException e) {
                    // The client closed the connection.
                } catch (InterruptedException e) {
                    Thread.currentThread().interrupt();
                }
            });
            var socket = new Socket("127.0.0.1", server.getLocalPort());
            assertThrows(InterruptedIOException.class, () -> Deadline.within(Duration.ofMillis(300), socket,
                    () -> socket.getInputStream().readAllBytes()));
            assertTrue(socket.isClosed());
        }
    }
}
