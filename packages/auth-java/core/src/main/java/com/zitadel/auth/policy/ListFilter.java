package com.zitadel.auth.policy;

import com.zitadel.auth.authzen.ZitadelCoazEvaluator;
import com.zitadel.auth.authzen.ZitadelEvaluation;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Warnings;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.function.Predicate;

/** Takes out of the lists what the caller may not see. It fails closed. */
final class ListFilter {
    static final int MAX_PAGES = 100;

    record Entry(Predicate<String> match, Object meta, String address, List<String> names) {
    }

    record Rules(List<Entry> tools, List<Entry> prompts, List<Entry> resources) {
        List<Entry> of(String list) {
            return switch (list) {
                case "tools" -> tools;
                case "prompts" -> prompts;
                default -> resources;
            };
        }
    }

    interface Source {
        ZitadelCoazEvaluator coaz();

        boolean visibleToEveryone();

        void changed();

        Rules load();

        Map<String, Object> call(String method, Map<String, Object> params);

        boolean mayCall(Object meta, ZitadelPrincipal principal, String list);

        List<ZitadelEvaluation> questions(ZitadelPrincipal principal, Map<String, Object> message,
                List<Object> mappings);
    }

    static ZitadelHttpResponse error(Object id, int code) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("jsonrpc", "2.0");
        out.put("id", id);
        out.put("error", Map.of("code", code, "message",
                code == -32602 ? "config_invalid" : "permission_missing"));
        return ZitadelHttpResponse.json(200, Json.write(out));
    }

    private final Source source;

    ListFilter(Source source) {
        this.source = source;
    }

    ZitadelHttpResponse filtered(ZitadelHttpResponse response, Message.Listing listing, ZitadelPrincipal principal,
            Object id) {
        if (!response.ok() || response.body().length == 0) {
            return response;
        }
        String type = response.header("content-type");
        type = type == null ? "" : type.split(";", 2)[0].strip().toLowerCase(Locale.ROOT);
        String text = withoutMark(response.text());
        if (type.equals("text/event-stream")) {
            StringBuilder out = new StringBuilder();
            for (String event : text.replaceAll("\r\n?", "\n").split("\n\n")) {
                if (!event.isEmpty()) {
                    out.append(event(event, listing, principal, id)).append("\n\n");
                }
            }
            return response.withBody(Bytes.utf8(out.toString()));
        }
        if (!type.equals("application/json")) {
            return listing == null ? response : error(id, -32603);
        }
        String out = message(text, listing, principal, id, text);
        return response.withBody(Bytes.utf8(out == null ? text : out));
    }

    /** The text without a byte order mark, which a client drops before it reads. */
    static String withoutMark(String text) {
        return text.startsWith("\ufeff") ? text.substring(1) : text;
    }

    private static boolean isData(String line) {
        return line.equals("data") || line.startsWith("data:");
    }

    String event(String event, Message.Listing listing, ZitadelPrincipal principal, Object id) {
        List<String> lines = List.of(event.split("\n", -1));
        String data = String.join("\n", lines.stream().filter(ListFilter::isData)
                .map(l -> l.length() <= 5 ? "" : l.substring(5).replaceFirst("^ ", "")).toList());
        if (data.isBlank()) {
            return event;
        }
        String out = message(data, listing, principal, id, null);
        if (data.equals(out)) {
            return event;
        }
        List<String> kept = new ArrayList<>(lines.stream().filter(l -> !isData(l)).toList());
        if (out != null) {
            kept.add("data: " + out);
        }
        return String.join("\n", kept);
    }

    private static ZitadelAuthException unavailable() {
        return new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE);
    }

    private String message(String json, Message.Listing listing, ZitadelPrincipal principal, Object id,
            String unreadable) {
        Object current = id;
        try {
            Object parsed;
            try {
                parsed = Json.parseAnswer(json);
            } catch (IllegalArgumentException e) {
                if (listing == null) {
                    return unreadable;
                }
                throw e;
            }
            if (parsed instanceof List<?>) {
                throw unavailable();
            }
            Map<String, Object> message = Json.map(parsed);
            if (String.valueOf(message.get("method"))
                    .matches("notifications/(tools|prompts|resources)/list_changed")) {
                source.changed();
            }
            if (message.get("result") == null
                    && (message.get("method") instanceof String || message.get("error") != null)) {
                return json;
            }
            current = message.get("id") != null ? message.get("id") : current;
            Map<String, Object> result = Json.map(message.get("result"));
            if (listing != null && !(result.get(listing.field()) instanceof List<?>)) {
                throw unavailable();
            }
            var found = Message.LISTINGS.entrySet().stream()
                    .filter(e -> result.get(e.getValue().field()) instanceof List<?>).toList();
            if (found.isEmpty()) {
                return json;
            }
            Map<String, Object> out = new LinkedHashMap<>(result);
            out.remove("nextCursor");
            if (result.get("cacheScope") != null) {
                out.put("cacheScope", "private");
            }
            for (var one : found) {
                Message.Listing list = one.getValue();
                Rules rules = list.field().equals("resources") ? source.load() : null;
                List<Object> items = new ArrayList<>(Json.list(result.get(list.field())));
                if (found.size() == 1) {
                    items.addAll(rest(one.getKey(), list.field(), result.get("nextCursor")));
                }
                List<Object> kept = new ArrayList<>();
                for (Object item : items) {
                    Map<String, Object> fields = Json.map(item);
                    String name = String.valueOf(fields.get(list.key()));
                    List<Object> metas = new ArrayList<>();
                    if (rules == null) {
                        metas.add(fields.get("_meta"));
                    } else {
                        rules.of(list.list()).stream().filter(e -> e.match().test(name))
                                .forEach(e -> metas.add(e.meta()));
                    }
                    if (forEveryone(metas) || (!metas.isEmpty()
                            && metas.stream().allMatch(
                                    m -> source.mayCall(m, principal, list.list()) || unguarded(m, principal))
                            && (principal == null || list.method().isEmpty()
                                    || allows(principal, list.method(), name, metas)))) {
                        kept.add(item);
                    }
                }
                out.put(list.field(), kept);
            }
            Map<String, Object> answer = new LinkedHashMap<>(message);
            answer.put("result", out);
            return Json.write(answer);
        } catch (RuntimeException e) {
            Warnings.warn(e);
            return error(current, -32603).text();
        }
    }

    private List<Object> rest(String method, String field, Object first) {
        List<Object> items = new ArrayList<>();
        Object cursor = first;
        for (int page = 0; cursor != null; page++) {
            if (page == MAX_PAGES) {
                throw unavailable();
            }
            Map<String, Object> result = source.call(method, Map.of("cursor", cursor));
            if (!(result.get(field) instanceof List<?>)) {
                throw unavailable();
            }
            items.addAll(Json.list(result.get(field)));
            cursor = result.get("nextCursor");
        }
        return items;
    }

    private boolean allows(ZitadelPrincipal principal, String method, String name, List<Object> metas) {
        ZitadelCoazEvaluator coaz = source.coaz();
        List<Object> mappings = metas.stream().map(m -> Json.map(m).get(ZitadelPolicy.COAZ_KEY))
                .filter(java.util.Objects::nonNull).toList();
        if (coaz == null || Json.write(mappings).contains("params.arguments")) {
            return true;
        }
        List<ZitadelEvaluation> questions;
        try {
            Map<String, Object> params = Map.of(method.equals("resources/read") ? "uri" : "name", name);
            questions = source.questions(principal, Map.of("method", method, "params", params), mappings);
        } catch (ZitadelAuthException e) {
            if (e.code() != ZitadelErrorCode.CONFIG_INVALID) {
                throw e;
            }
            return false;
        }
        if (questions == null) {
            return false;
        }
        var answers = coaz.evaluate(questions);
        return answers.size() == questions.size() && answers.stream().allMatch(a -> a.allowed());
    }

    private boolean forEveryone(List<Object> metas) {
        boolean everyone = source.visibleToEveryone();
        if (source.coaz() == null && metas.stream().anyMatch(m -> Json.map(m).get(ZitadelPolicy.COAZ_KEY) != null)) {
            return false;
        }
        try {
            List<ZitadelPolicy> rules = metas.stream().map(Json::map)
                    .filter(m -> m.containsKey(ZitadelPolicy.ACCESS_KEY))
                    .map(m -> ZitadelPolicy.parse(m.get(ZitadelPolicy.ACCESS_KEY))).toList();
            return rules.isEmpty() ? everyone
                    : rules.stream().allMatch(r -> r.visibleToEveryone() != null ? r.visibleToEveryone() : everyone);
        } catch (ZitadelAuthException e) {
            return false;
        }
    }

    private static boolean unguarded(Object meta, ZitadelPrincipal principal) {
        Map<String, Object> map = Json.map(meta);
        return principal == null && !map.containsKey(ZitadelPolicy.COAZ_KEY)
                && !map.containsKey(ZitadelPolicy.ACCESS_KEY);
    }
}
