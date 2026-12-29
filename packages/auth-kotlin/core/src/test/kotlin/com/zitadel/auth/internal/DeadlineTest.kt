package com.zitadel.auth.internal

import java.io.InterruptedIOException
import java.net.ServerSocket
import java.net.Socket
import java.time.Duration
import kotlin.test.Test
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

class DeadlineTest {
    @Test
    fun closesAConnectionThatIsStillReadAtTheDeadline() {
        ServerSocket(0).use { server ->
            Thread.ofVirtual().start {
                try {
                    server.accept().use { socket ->
                        while (true) {
                            socket.getOutputStream().write('a'.code)
                            Thread.sleep(20)
                        }
                    }
                } catch (ignored: java.io.IOException) {} catch (e: InterruptedException) {
                    Thread.currentThread().interrupt()
                }
            }
            val socket = Socket("127.0.0.1", server.localPort)
            assertFailsWith<InterruptedIOException> {
                Deadline.within(Duration.ofMillis(300), socket) {
                    socket.getInputStream().readAllBytes()
                }
            }
            assertTrue(socket.isClosed)
        }
    }
}
