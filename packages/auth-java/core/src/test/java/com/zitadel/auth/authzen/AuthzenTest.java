package com.zitadel.auth.authzen;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.TestKeys;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.permission.ZitadelAction;
import com.zitadel.auth.permission.ZitadelAnswer;
import com.zitadel.auth.permission.ZitadelObjectRef;
import com.zitadel.auth.permission.ZitadelQuestion;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.proof.ZitadelDPoPSender;
import com.zitadel.auth.proof.ZitadelProofSender;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import com.zitadel.auth.token.ZitadelTokenSource;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.function.Function;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;

class AuthzenTest {
    private static final String ISSUER = "https://a.example";
    private static final String ENDPOINT = "https://pdp.example/v1/one";

    private static final ZitadelEvaluation QUESTION = new ZitadelEvaluation(new ZitadelEntity("identity", "u:1"),
            "read", new ZitadelEntity("doc", "1"), Map.of());
    private static final List<ZitadelEvaluation> ONE = List.of(QUESTION);
    private static final List<ZitadelEvaluation> TWO = List.of(QUESTION, QUESTION);

    private final List<ZitadelHttpRequest> requests = new ArrayList<>();
    private Function<ZitadelHttpRequest, ZitadelHttpResponse> answer;

    private static ZitadelHttpResponse json(String body) {
        return ZitadelHttpResponse.json(200, body);
    }

    private static String decision(boolean... decisions) {
        List<Object> all = new ArrayList<>();
        for (boolean one : decisions) {
            all.add(Map.of("decision", one));
        }
        return Json.write(Map.of("evaluations", all));
    }

    private final ZitadelHttpClient http = (request, timeout) -> {
        requests.add(request);
        return answer.apply(request);
    };

    private ZitadelAuthZenDecider decider(String issuer, String endpoint, ZitadelIdEncoding encoding, Integer max,
            ZitadelTokenSource token) {
        return new ZitadelAuthZenDecider(new ZitadelAuthZenDecider.Source(issuer, http, Duration.ofSeconds(1), null),
                new ZitadelAuthZenDecider.Options(endpoint, token, max, encoding, null));
    }

    // A decider with a configured decision point that always answers with the body.
    private ZitadelAuthZenDecider answering(String body) {
        answer = request -> json(body);
        return decider(ISSUER, "https://pdp.example", null, null, null);
    }

    private String url(int call) {
        return requests.get(call).url().toString();
    }

    private Object sent(String member) {
        return Json.object(requests.get(0).text()).get(member);
    }

    private static List<Boolean> allowed(List<ZitadelAnswer> answers) {
        return answers.stream().map(ZitadelAnswer::allowed).toList();
    }

    private static ZitadelErrorCode refused(Runnable run) {
        return assertThrows(ZitadelAuthException.class, run::run).code();
    }

    private final ZitadelPrincipal principal = ZitadelFakeUser.session(new ZitadelFixedClock(1_800_000_000L)).build()
            .principal(new ZitadelV4Dialect());
    private final ZitadelQuestion asked = new ZitadelQuestion(principal, ZitadelAction.of("read"),
            new ZitadelObjectRef("doc", "1"), null);

    @Nested
    class Evaluate {
        @Test
        void asksOneQuestionAndReadsTheDecision() {
            assertEquals(List.of(true), allowed(answering("{\"decision\":true}").evaluate(ONE)));
            assertEquals("https://pdp.example/access/v1/evaluation", url(0));
        }

        @Test
        void asksSeveralQuestionsInOneCall() {
            assertEquals(List.of(true, false), allowed(answering(decision(true, false)).evaluate(TWO)));
            assertEquals("https://pdp.example/access/v1/evaluations", url(0));
        }

        @ParameterizedTest
        @CsvSource({"u:1,u%3A1", "a b\u00a0\ufeff\u001c:,a%20b%C2%A0%EF%BB%BF\u001c%3A"})
        void encodesIdsForOpenFGA(String id, String encoded) {
            answer = request -> json("{\"decision\":false}");
            decider(ISSUER, "https://pdp.example", ZitadelIdEncoding.OPENFGA, null, null).evaluate(List.of(
                    new ZitadelEvaluation(new ZitadelEntity("identity", id), "read", QUESTION.resource(), Map.of())));
            assertEquals(encoded, Json.map(sent("subject")).get("id"));
        }

        @Test
        void asksOneByOneWhereTheServerHasNoPluralAddress() {
            var decider = answering("");
            answer = request -> request.url().getPath().endsWith("evaluations") ? ZitadelHttpResponse.of(404)
                    : json("{\"decision\":true}");
            assertEquals(List.of(true, true), allowed(decider.evaluate(TWO)));
            assertEquals(3, requests.size());
        }

        // OpenFGA answers only the questions up to the first no.
        @Test
        void readsAYesAndThenANoAsARefusalOfTheRest() {
            var decider = answering(decision(true, false));
            assertEquals(List.of(true, false, false),
                    allowed(decider.evaluate(List.of(QUESTION, QUESTION, QUESTION))));
        }
    }

    @Nested
    class EvaluateFailsClosed {
        @Test
        void failsOnAnythingButABooleanDecision() {
            var decider = answering("{\"evaluations\":[{\"decision\":\"true\"},{\"decision\":true}]}");
            assertThrows(ZitadelAuthException.class, () -> decider.evaluate(TWO));
        }

        @ParameterizedTest
        @ValueSource(strings = {"{\"evaluations\":[]}", "\"x\""})
        void failsOnTheAnswer(String body) {
            var decider = answering(body);
            assertThrows(ZitadelAuthException.class, () -> decider.evaluate(TWO));
        }

        @Test
        void limitsTheNumberOfQuestionsAndRequiresHttps() {
            var limited = decider(ISSUER, "https://pdp.example", null, 1, null);
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, refused(() -> limited.evaluate(TWO)));
            assertEquals(ZitadelErrorCode.CONFIG_INVALID,
                    refused(() -> decider(ISSUER, "http://pdp.example", null, null, null)));
        }

        @ParameterizedTest
        @CsvSource({"true,true,false", "true,true,true"})
        void refusesTheLongerAnswer(boolean first, boolean second, boolean third) {
            var decider = answering(decision(first, second, third));
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, refused(() -> decider.evaluate(TWO)));
        }

        @ParameterizedTest
        @CsvSource(delimiter = '|', value = {
            "500|{}", "301|", "302|", "303|", "307|", "308|", "201|{\"decision\":true}", "200|{}",
            "200|{\"decision\":\"true\"}", "200|yes"
        })
        void failsClosedFor(int status, String body) {
            var decider = answering("");
            answer = request -> ZitadelHttpResponse.json(status, body == null ? "" : body);
            assertThrows(ZitadelAuthException.class, () -> decider.evaluate(ONE));
        }
    }

    @Nested
    class DecideAsksForEveryAnswerAndFindsTheDecisionPoint {
        @Test
        void takesAShortAnswerThatEndsWithANoOnlyForMCPCalls() {
            var decider = answering(decision(false));
            assertEquals(List.of(false, false), allowed(decider.evaluate(TWO)));
            assertEquals(Map.of("evaluations_semantic", "deny_on_first_deny"), sent("options"));
        }

        @Test
        void asksForEveryAnswerOfADecision() {
            var decider = answering(decision(true, false));
            assertEquals(List.of(true, false), allowed(decider.decide(List.of(asked, asked))));
            assertEquals(Map.of("evaluations_semantic", "execute_all"), sent("options"));
        }

        @Test
        void refusesAShortAnswerToADecision() {
            var decider = answering(decision(false));
            assertThrows(ZitadelAuthException.class, () -> decider.decide(List.of(asked, asked)));
        }

        @Test
        void refusesADecisionWithoutAnObject() {
            var decider = answering("{\"decision\":true}");
            var question = new ZitadelQuestion(principal, ZitadelAction.of("read"), null, null);
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, refused(() -> decider.decide(List.of(question))));
        }

        @Test
        void failsWithoutADecisionPoint() {
            answer = request -> json("{}");
            var decider = decider(ISSUER, null, null, null, null);
            assertThrows(ZitadelAuthException.class, () -> decider.evaluate(ONE));
        }
    }

    @Nested
    class DiscoveryOfTheDecisionPoint {
        private ZitadelAuthZenDecider discovering(String issuer, Map<String, Object> document) {
            answer = request -> json(request.url().toString().contains("authzen-configuration")
                    ? Json.write(document) : "{\"decision\":true}");
            return decider(issuer, null, null, null, null);
        }

        @ParameterizedTest
        @CsvSource({
            "https://a.example,https://a.example/.well-known/authzen-configuration",
            "https://a.example/,https://a.example/.well-known/authzen-configuration",
            "https://a.example/tenant1,https://a.example/.well-known/authzen-configuration/tenant1",
            "https://a.example/tenant1/,https://a.example/.well-known/authzen-configuration/tenant1"
        })
        void findsTheEndpoints(String issuer, String address) {
            var decider = discovering(issuer,
                    Map.of("policy_decision_point", issuer, "access_evaluation_endpoint", ENDPOINT));
            assertEquals(0, requests.size());
            decider.evaluate(ONE);
            decider.evaluate(TWO);
            // The document is read once. Without a plural endpoint, each question goes alone.
            assertEquals(List.of(address, ENDPOINT, ENDPOINT, ENDPOINT),
                    requests.stream().map(one -> one.url().toString()).toList());
        }

        @ParameterizedTest
        @CsvSource({
            "https://other.example," + ENDPOINT, "https://a.example,",
            "https://a.example,http://pdp.example"
        })
        void refusesTheMetadata(String point, String one) {
            var decider = discovering(ISSUER, one == null ? Map.of("policy_decision_point", point)
                    : Map.of("policy_decision_point", point, "access_evaluation_endpoint", one));
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, refused(() -> decider.evaluate(ONE)));
            assertEquals(1, requests.size());
        }

        @ParameterizedTest
        @ValueSource(strings = {"http://localhost:x@evil.example.com", "https://a@pdp.example"})
        void refusesTheEndpoint(String address) {
            assertEquals(ZitadelErrorCode.CONFIG_INVALID,
                    refused(() -> decider(ISSUER, address, null, null, null)));
        }
    }

    @Nested
    class AnAnswerThatIsTooLongIsNoAnswer {
        @ParameterizedTest
        @ValueSource(strings = {"more after the answer", "too large", "cut off"})
        void refusesAnAnswer(String flaw) {
            String body = switch (flaw) {
                case "more after the answer" -> "{\"decision\":true}{\"decision\":false}";
                case "too large" -> "{\"decision\":true,\"context\":\"" + "a".repeat(2 << 20) + "\"}";
                default -> "{\"decision\":true}" + " ".repeat(2 << 20) + "x";
            };
            var decider = answering(body);
            assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, refused(() -> decider.evaluate(ONE)));
        }
    }

    @Nested
    class EvaluateAllAsksForEveryAnswer {
        @Test
        void asksForEveryAnswer() {
            var decider = answering(decision(true, false));
            assertEquals(List.of(true, false), allowed(decider.evaluateAll(TWO)));
            assertEquals(Map.of("evaluations_semantic", "execute_all"), sent("options"));
        }
    }

    @Nested
    class ABoundTokenGoesWithAProof {
        @Test
        void sendsTheDPoPSchemeAndAProof() {
            var proof = new ZitadelDPoPSender(TestKeys.signer());
            ZitadelTokenSource token = new ZitadelTokenSource() {
                @Override
                public ZitadelAccessToken token() {
                    return ZitadelAccessToken.of("at");
                }

                @Override
                public ZitadelProofSender proof() {
                    return proof;
                }
            };
            answer = request -> json("{\"decision\":true}");
            var decider = decider(ISSUER, "https://pdp.example", null, null, token);
            assertEquals(List.of(true), allowed(decider.decide(Collections.singletonList(asked))));
            assertEquals("DPoP at", requests.get(0).header("authorization"));
            assertNotNull(requests.get(0).header("dpop"));
        }
    }
}
