package com.zitadel.auth.policy;

import com.zitadel.auth.authzen.ZitadelEntity;
import com.zitadel.auth.authzen.ZitadelEvaluation;
import com.zitadel.auth.authzen.ZitadelExpressionEvaluator;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.regex.Pattern;

/** The COAZ mapping of MCP calls to AuthZEN questions. */
final class Coaz {
    private static final Pattern EXPRESSION = Pattern.compile(
            "(?s)^(\\$\\$.*+|\\$(token|params)((\\.\\??[A-Za-z_][A-Za-z0-9_]*+)++)|[^$].*+|)$");

    private Coaz() {
    }

    static ZitadelAuthException invalid() {
        return ZitadelAuthException.config("coaz");
    }

    static Map<String, Object> object(Object value) {
        return value instanceof Map<?, ?> ? Json.map(value) : Map.of();
    }

    static boolean needsDecision(Object method) {
        return method instanceof String m && !List.of("initialize", "ping", "server/discover").contains(m)
                && !m.startsWith("notifications/");
    }

    private static void checkValues(Object value) {
        if (value instanceof String s) {
            if (!EXPRESSION.matcher(s).matches()) {
                throw invalid();
            }
        } else if (value instanceof Map<?, ?> map) {
            map.values().forEach(Coaz::checkValues);
        } else if (value instanceof List<?> list) {
            list.forEach(Coaz::checkValues);
        }
    }

    static void check(Map<String, Object> evaluation) {
        Map<String, Object> resource = object(evaluation.get("resource"));
        Object subject = evaluation.get("subject");
        if (!(object(evaluation.get("action")).get("name") instanceof String)
                || !(resource.get("type") instanceof String) || !(resource.get("id") instanceof String)
                || !Set.of("subject", "action", "resource", "context").containsAll(evaluation.keySet())
                || (subject != null && !"$token.sub".equals(object(subject).get("id")))) {
            throw invalid();
        }
        checkValues(evaluation);
    }

    static List<Map<String, Object>> questions(Object mapping) {
        Map<String, Object> top = object(mapping);
        Map<String, Object> shared = new LinkedHashMap<>(top);
        Object one = shared.remove("evaluation");
        Object many = shared.remove("evaluations");
        List<Map<String, Object>> list = new ArrayList<>();
        if (one != null && top.size() == 1) {
            list.add(object(one));
        } else if (one == null && many instanceof List<?> items && !items.isEmpty()
                && items.stream().noneMatch(i -> object(i).containsKey("subject"))) {
            for (Object item : items) {
                Map<String, Object> merged = new LinkedHashMap<>(shared);
                merged.putAll(object(item));
                list.add(merged);
            }
        } else {
            throw invalid();
        }
        list.forEach(Coaz::check);
        return list;
    }

    /** A whole number up to 2^53-1 is the same ID for every reader of the message. */
    private static boolean whole(double number) {
        return number == Math.rint(number) && Math.abs(number) <= 0x1p53 - 1;
    }

    private static String text(String expression, Map<String, Object> token, Object params,
            ZitadelExpressionEvaluator evaluator) {
        ZitadelExpressionEvaluator.Found found = evaluator.evaluate(expression, token, params);
        Object value = found.value();
        boolean exact = value instanceof String s ? !s.isEmpty()
                : value instanceof Number n && whole(n.doubleValue());
        if (!found.present() || !exact) {
            throw invalid();
        }
        return value instanceof Number n ? String.valueOf(n.longValue()) : String.valueOf(value);
    }

    private static ZitadelExpressionEvaluator.Found fill(Object value, Map<String, Object> token, Object params,
            ZitadelExpressionEvaluator evaluator) {
        if (value instanceof String s) {
            return s.startsWith("$") ? evaluator.evaluate(s, token, params)
                    : new ZitadelExpressionEvaluator.Found(true, s);
        }
        if (value instanceof Map<?, ?> map) {
            Map<String, Object> out = new LinkedHashMap<>();
            map.forEach((k, v) -> {
                var found = fill(v, token, params, evaluator);
                if (found.present()) {
                    out.put(String.valueOf(k), found.value());
                }
            });
            return new ZitadelExpressionEvaluator.Found(true, out);
        }
        if (value instanceof List<?> list) {
            return new ZitadelExpressionEvaluator.Found(true, list.stream()
                    .map(v -> fill(v, token, params, evaluator)).filter(f -> f.present())
                    .map(f -> f.value()).toList());
        }
        return new ZitadelExpressionEvaluator.Found(true, value);
    }

    static ZitadelEvaluation fill(Map<String, Object> evaluation, Map<String, Object> token, Object params,
            ZitadelExpressionEvaluator evaluator) {
        check(evaluation);
        Map<String, Object> resource = object(evaluation.get("resource"));
        Object type = object(evaluation.get("subject")).get("type");
        Object context = fill(evaluation.getOrDefault("context", Map.of()), token, params, evaluator).value();
        return new ZitadelEvaluation(
                new ZitadelEntity(type == null ? "identity" : String.valueOf(type),
                        text("$token.sub", token, params, evaluator)),
                text((String) object(evaluation.get("action")).get("name"), token, params, evaluator),
                new ZitadelEntity(text((String) resource.get("type"), token, params, evaluator),
                        text((String) resource.get("id"), token, params, evaluator)),
                object(context));
    }

    /** The questions of a message, or null for a method that nothing maps. */
    static List<ZitadelEvaluation> of(ZitadelPrincipal principal, Map<String, Object> message, List<Object> mappings,
            List<String> audiences, ZitadelExpressionEvaluator evaluator) {
        Map<String, Object> params = object(message.get("params"));
        Map<String, Object> claims = principal.claims().values();
        if (!mappings.isEmpty()) {
            return mappings.stream().flatMap(m -> questions(m).stream())
                    .map(q -> fill(q, claims, params, evaluator)).toList();
        }
        Object aud = claims.get("aud");
        String server = aud instanceof String s ? s
                : audiences.stream().filter(a -> aud instanceof List<?> l && l.contains(a)).findFirst()
                        .orElse(audiences.get(0));
        String method = String.valueOf(message.get("method"));
        Map<String, Object> ref = object(params.get("ref"));
        return switch (method) {
            case "tools/list", "resources/list", "resources/templates/list", "prompts/list", "tasks/list" ->
                    one(principal, method, "mcp_server", server, Map.of());
            case "logging/setLevel" -> one(principal, method, "mcp_server", server,
                    Json.of("level", params.get("level")));
            case "tools/call" -> one(principal, method, "tool", params.get("name"), Map.of());
            case "prompts/get" -> one(principal, method, "prompt", params.get("name"), Map.of());
            case "resources/read", "resources/subscribe", "resources/unsubscribe" ->
                    one(principal, method, "resource", params.get("uri"), Map.of());
            case "completion/complete" -> "ref/prompt".equals(ref.get("type"))
                    ? one(principal, method, "prompt", ref.get("name"), Map.of())
                    : one(principal, method, "resource", ref.get("uri"), Map.of());
            case "tasks/get", "tasks/result", "tasks/cancel" ->
                    one(principal, method, "task", params.get("taskId"), Map.of());
            case "subscriptions/listen" -> one(principal, method, "mcp_server", server,
                    Json.of("notifications", params.get("notifications")));
            default -> null;
        };
    }

    private static List<ZitadelEvaluation> one(ZitadelPrincipal principal, String action, String type, Object id,
            Map<String, Object> extra) {
        Map<String, Object> context = new LinkedHashMap<>();
        if (principal.clientId() != null) {
            context.put("agent", principal.clientId().value());
        }
        context.putAll(extra);
        return List.of(new ZitadelEvaluation(new ZitadelEntity("identity", principal.id().value()), action,
                new ZitadelEntity(type, id == null ? "" : String.valueOf(id)), context));
    }
}
