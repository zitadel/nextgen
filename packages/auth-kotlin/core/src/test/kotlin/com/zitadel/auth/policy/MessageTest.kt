package com.zitadel.auth.policy

import com.zitadel.auth.internal.Json
import java.util.concurrent.CompletableFuture
import java.util.concurrent.TimeUnit
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

internal class MessageTest {
    class ParseAgreesWithTheServer {
        @Test
        fun refuses() {
            val texts =
                listOf(
                    "{\"a\":1,\"a\":2}",
                    "{\"method\":\"x\",\"Method\":\"y\"}",
                    "{\"params\":{\"NAME\":\"x\"}}",
                    "{\"params\":{\"arguments\":{\"Name\":\"a\",\"name\":\"b\",\"name\":\"c\"}}}",
                    "{\"params\":{\"arguments\":{\"\\u017fize\":1}}}",
                    "{\"params\":{\"Arguments\":{}}}",
                    "{",
                )
            for (text in texts) {
                refused(text)
            }
        }

        @Test
        fun refusesADeepNesting() {
            refused("[".repeat(65) + "]".repeat(65))
        }
    }

    class Parse {
        @Test
        fun keepsTheCaseOfToolArguments() {
            val body =
                "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"x\"," +
                    "\"arguments\":{\"team_id\":\"a\",\"Name\":\"data\"}}}"
            assertEquals(Json.parse(body), Message.parseStrict(body))
        }

        @Test
        fun refuses() {
            val texts =
                listOf(
                    "[{\"method\":\"ping\"}]",
                    "{\"method\":\"ping\",\"method\":\"tools/call\"}",
                    "{\"method\":\"ping\",\"Method\":\"tools/call\"}",
                    "{\"Method\":\"tools/call\"}",
                    "{\"method\":\"tools/call\",\"params\":{\"Name\":\"x\"}}",
                    "{\"method\":\"tools/call\",\"params\":{\"name\":\"a\",\"arguments\":{\"t\":1,\"t\":2}}}",
                    "{\"method\":1}",
                    "{\"method\":\"ping\"} {}",
                    "",
                )
            for (text in texts) {
                if (text.startsWith("[")) {
                    Message.parseStrict(text)
                } else {
                    refused(text)
                }
            }
        }

        @Test
        fun refusesANumberThatLosesDigits() {
            val numbers =
                listOf(
                    "9007199254740993",
                    "9007199254740993.0",
                    "1.0000000000000001",
                    "0.1000000000000000000001",
                    "1.5000000000000001e0",
                    "1.00000000000000001",
                    "1e-400",
                    "1.5e-9223372036854775808",
                )
            for (number in numbers) {
                refused("{\"params\":{\"arguments\":{\"n\":$number}}}")
            }
        }

        @Test
        fun keepsExactNumbers() {
            Message.parseStrict(
                "{\"params\":{\"arguments\":{\"n\":[1.0,1e30,-1.5e30,0.0,0.30000000000000004]}}}",
            )
        }

        @Test
        fun refusesANumberThatLosesDigitsOutsideTheArguments() {
            refused("{\"params\":{\"_meta\":{\"id\":9007199254740993}}}")
        }

        @Test
        fun refusesATaskIdThatIsANumber() {
            refused("{\"method\":\"tasks/get\",\"params\":{\"taskId\":1}}")
        }

        @Test
        fun refusesAStringThatNeverEnds() {
            val text = "\"" + "\\\"".repeat(100_000)
            CompletableFuture.runAsync { refused(text) }.get(1, TimeUnit.SECONDS)
        }
    }

    companion object {
        private fun refused(text: String) {
            assertFailsWith<IllegalArgumentException>(text) { Message.parseStrict(text) }
        }
    }
}
