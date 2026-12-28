package com.zitadel.auth.authzen;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.testkit.ZitadelScriptedTransport;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

class AuthZenDeciderTest {
    private static final List<ZitadelEvaluation> QUESTION = List.of(new ZitadelEvaluation(
            new ZitadelEntity("identity", "a b\u00a0\ufeff\u001c:"), "read", new ZitadelEntity("thing", "1"), Map.of()));

    private static ZitadelAuthZenDecider decider(ZitadelScriptedTransport http, ZitadelIdEncoding encoding) {
        return new ZitadelAuthZenDecider(
                new ZitadelAuthZenDecider.Source("https://zitadel.example.com", http, Duration.ofSeconds(1), null),
                new ZitadelAuthZenDecider.Options("https://pdp.example.com", null, null, encoding, null));
    }

    @Test
    void aRedirectIsNoAnswer() {
        for (int status : new int[] {301, 302, 303, 307, 308}) {
            var http = new ZitadelScriptedTransport().answer(ZitadelHttpResponse.of(status));
            var thrown = assertThrows(ZitadelAuthException.class, () -> decider(http, null).evaluate(QUESTION));
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, thrown.code(), String.valueOf(status));
        }
    }

    @Test
    void encodesTheSpaceOfTheSharedSet() {
        var http = new ZitadelScriptedTransport().answer(ZitadelHttpResponse.json(200, "{\"decision\":true}"));
        decider(http, ZitadelIdEncoding.OPENFGA).evaluate(QUESTION);
        var sent = Json.map(Json.object(http.requests().get(0).text()).get("subject"));
        assertEquals("a%20b%C2%A0%EF%BB%BF\u001c%3A", sent.get("id"));
    }
}
