package com.zitadel.auth.authzen;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.permission.ZitadelAnswer;
import com.zitadel.auth.permission.ZitadelDecider;
import com.zitadel.auth.permission.ZitadelQuestion;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.token.ZitadelAuthorizedClient;
import com.zitadel.auth.token.ZitadelTokenSource;
import java.io.IOException;
import java.net.URI;
import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.function.Supplier;

/** Asks an AuthZEN 1.0 policy decision point. It fails closed. */
public final class ZitadelAuthZenDecider implements ZitadelDecider, ZitadelCoazEvaluator {
    /** Where the decision point is and how to reach it. {@code serviceTokenSource} may be null. */
    public record Source(String issuer, ZitadelHttpClient http, Duration timeout,
            Supplier<ZitadelTokenSource> serviceTokenSource) {
    }

    /** All members may be null. */
    public record Options(String endpoint, ZitadelTokenSource tokenSource, Integer maxEvaluations,
            ZitadelIdEncoding idEncoding, Duration timeout) {
        public static Options defaults() {
            return new Options(null, null, null, null, null);
        }
    }

    private record Endpoints(String one, String all) {
    }

    private final Source source;
    private final Options options;
    private volatile Endpoints endpoints;

    public ZitadelAuthZenDecider(Source source, Options options) {
        if (options.endpoint() != null && !endpoint(options.endpoint())) {
            throw ZitadelAuthException.config("endpoint");
        }
        if (options.maxEvaluations() != null && options.maxEvaluations() < 1) {
            throw ZitadelAuthException.config("maxEvaluations");
        }
        this.source = source;
        this.options = options;
    }

    private static boolean endpoint(Object value) {
        return value instanceof String s && Urls.isSecure(s) && Urls.parse(s).getRawUserInfo() == null;
    }

    private static ZitadelAnswer answerOf(Object value) {
        if (!(Json.map(value).get("decision") instanceof Boolean decision)) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE);
        }
        return new ZitadelAnswer(decision, null);
    }

    @Override
    public List<ZitadelAnswer> decide(List<ZitadelQuestion> questions) {
        return evaluateAll(questions.stream().map(q -> {
            if (!q.subject().kind().equals("action") || q.object() == null) {
                throw ZitadelAuthException.config("decider");
            }
            return new ZitadelEvaluation(new ZitadelEntity("identity", q.principal().id().value()),
                    q.subject().value(), new ZitadelEntity(q.object().type(), q.object().id()),
                    q.team() == null ? Map.of() : Map.of("team", q.team().value()));
        }).toList());
    }

    /** Stops at the first denial. */
    @Override
    public List<ZitadelAnswer> evaluate(List<ZitadelEvaluation> questions) {
        return ask("deny_on_first_deny", questions);
    }

    public List<ZitadelAnswer> evaluateAll(List<ZitadelEvaluation> questions) {
        return ask("execute_all", questions);
    }

    private Map<String, Object> entity(ZitadelEntity entity) {
        return Json.of("type", encode(entity.type()), "id", encode(entity.id()));
    }

    /** The white space of {@code \s} in JavaScript, so that every language writes the same ID. */
    private static boolean isSpace(int c) {
        return (c >= 0x09 && c <= 0x0d) || c == 0x20 || c == 0xa0 || c == 0x1680 || (c >= 0x2000 && c <= 0x200a)
                || c == 0x2028 || c == 0x2029 || c == 0x202f || c == 0x205f || c == 0x3000 || c == 0xfeff;
    }

    private String encode(String value) {
        if (options.idEncoding() != ZitadelIdEncoding.OPENFGA) {
            return value;
        }
        StringBuilder out = new StringBuilder();
        value.codePoints().forEach(c -> {
            if (":#@%".indexOf(c) >= 0 || isSpace(c)) {
                for (byte b : new String(Character.toChars(c)).getBytes(java.nio.charset.StandardCharsets.UTF_8)) {
                    out.append(String.format("%%%02X", b & 0xff));
                }
            } else {
                out.appendCodePoint(c);
            }
        });
        return out.toString();
    }

    private List<ZitadelAnswer> ask(String semantic, List<ZitadelEvaluation> questions) {
        if (questions.isEmpty()) {
            return List.of();
        }
        if (questions.size() > (options.maxEvaluations() == null ? 20 : options.maxEvaluations())) {
            throw ZitadelAuthException.config("maxEvaluations");
        }
        List<Map<String, Object>> evaluations = questions.stream()
                .map(q -> Json.of("subject", entity(q.subject()), "action", Map.of("name", q.action()), "resource",
                        entity(q.resource()), "context", q.context() == null ? Map.of() : q.context()))
                .toList();
        Endpoints found = find();
        if (evaluations.size() > 1 && found.all() != null) {
            Map<String, Object> body = call(found.all(), Json.of("evaluations", evaluations, "options",
                    Map.of("evaluations_semantic", semantic)), true);
            if (body != null) {
                List<ZitadelAnswer> answers = Json.list(body.get("evaluations")).stream()
                        .map(ZitadelAuthZenDecider::answerOf).toList();
                boolean stopped = semantic.equals("deny_on_first_deny") && !answers.isEmpty()
                        && !answers.get(answers.size() - 1).allowed();
                if (answers.size() > questions.size() || (answers.size() < questions.size() && !stopped)) {
                    throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE);
                }
                List<ZitadelAnswer> out = new ArrayList<>(answers);
                while (out.size() < questions.size()) {
                    out.add(new ZitadelAnswer(false, null));
                }
                return out;
            }
        }
        return evaluations.stream().map(one -> answerOf(call(found.one(), one, false))).toList();
    }

    private Endpoints find() {
        if (options.endpoint() != null) {
            String given = options.endpoint().replaceFirst("/$", "");
            return new Endpoints(given + "/access/v1/evaluation", given + "/access/v1/evaluations");
        }
        if (endpoints != null) {
            return endpoints;
        }
        String issuer = source.issuer();
        URI url = URI.create(issuer);
        Map<String, Object> document = call(Urls.origin(url) + "/.well-known/authzen-configuration"
                + Urls.path(url).replaceFirst("/$", ""), null, false);
        if (!(document.get("policy_decision_point") instanceof String point)
                || !point.replaceFirst("/$", "").equals(issuer.replaceFirst("/$", ""))) {
            throw ZitadelAuthException.config("policy_decision_point");
        }
        Object one = document.get("access_evaluation_endpoint");
        Object all = document.get("access_evaluations_endpoint");
        if (!endpoint(one) || !(all == null || endpoint(all))) {
            throw ZitadelAuthException.config("authzen configuration");
        }
        endpoints = new Endpoints((String) one, (String) all);
        return endpoints;
    }

    /** A GET without a body. Null for a 404 on an optional endpoint. */
    private Map<String, Object> call(String url, Object body, boolean optional) {
        ZitadelTokenSource token = options.tokenSource() != null ? options.tokenSource()
                : source.serviceTokenSource() == null ? null : source.serviceTokenSource().get();
        ZitadelHttpRequest request = ZitadelHttpRequest.of(body == null ? "GET" : "POST", url)
                .withHeader("accept", "application/json");
        ZitadelHttpClient http = source.http();
        if (body != null) {
            request = request.withHeader("content-type", "application/json").withBody(Json.write(body));
            if (token != null && token.proof() != null) {
                http = new ZitadelAuthorizedClient(token, http, url);
            } else if (token != null) {
                request = request.withHeader("authorization", "Bearer " + token.token().reveal());
            }
        }
        ZitadelHttpResponse response;
        Object value = null;
        try {
            response = http.send(request, options.timeout() == null ? source.timeout() : options.timeout());
            if (response.status() == 200) {
                if (response.body().length > ZitadelHttpClient.MAX_ANSWER) {
                    throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE);
                }
                value = Json.parse(response.text());
            }
        } catch (IOException | IllegalArgumentException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e);
        }
        if (optional && response.status() == 404) {
            return null;
        }
        if (!(value instanceof Map<?, ?>)) {
            // A redirect is not followed, and says nothing about the question.
            boolean moved = List.of(301, 302, 303, 307, 308).contains(response.status());
            throw new ZitadelAuthException(response.status() >= 500 || moved ? ZitadelErrorCode.SERVER_UNAVAILABLE
                    : ZitadelErrorCode.SERVER_REFUSED);
        }
        return Json.map(value);
    }
}
