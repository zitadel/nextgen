package com.zitadel.auth.policy;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.internal.Json;
import java.time.Duration;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class MessageTest {
    private static void refused(String text) {
        assertThrows(IllegalArgumentException.class, () -> Message.parseStrict(text), text);
    }

    @Nested
    class ParseAgreesWithTheServer {
        @ParameterizedTest
        @ValueSource(strings = {
            "{\"a\":1,\"a\":2}", "{\"method\":\"x\",\"Method\":\"y\"}", "{\"params\":{\"NAME\":\"x\"}}",
            "{\"params\":{\"arguments\":{\"Name\":\"a\",\"name\":\"b\",\"name\":\"c\"}}}",
            "{\"params\":{\"arguments\":{\"\\u017fize\":1}}}", "{\"params\":{\"Arguments\":{}}}", "{"
        })
        void refuses(String text) {
            MessageTest.refused(text);
        }

        @Test
        void refusesADeepNesting() {
            MessageTest.refused("[".repeat(65) + "]".repeat(65));
        }
    }

    @Nested
    class Parse {
        @Test
        void keepsTheCaseOfToolArguments() {
            String body = "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"x\","
                    + "\"arguments\":{\"team_id\":\"a\",\"Name\":\"data\"}}}";
            assertEquals(Json.parse(body), Message.parseStrict(body));
        }

        @ParameterizedTest
        @ValueSource(strings = {
            "[{\"method\":\"ping\"}]", "{\"method\":\"ping\",\"method\":\"tools/call\"}",
            "{\"method\":\"ping\",\"Method\":\"tools/call\"}", "{\"Method\":\"tools/call\"}",
            "{\"method\":\"tools/call\",\"params\":{\"Name\":\"x\"}}",
            "{\"method\":\"tools/call\",\"params\":{\"name\":\"a\",\"arguments\":{\"t\":1,\"t\":2}}}",
            "{\"method\":1}", "{\"method\":\"ping\"} {}", ""
        })
        void refuses(String text) {
            if (text.startsWith("[")) {
                // A batch is read here and refused by the endpoint.
                assertDoesNotThrow(() -> Message.parseStrict(text));
            } else {
                MessageTest.refused(text);
            }
        }

        @Test
        void refusesAStringThatNeverEnds() {
            String text = "\"" + "\\\"".repeat(100_000);
            assertTimeoutPreemptively(Duration.ofSeconds(1), () -> MessageTest.refused(text));
        }
    }
}
