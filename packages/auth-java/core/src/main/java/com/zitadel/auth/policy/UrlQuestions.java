package com.zitadel.auth.policy;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.authorize.ZitadelAuthorizeRequest;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelUserSession;
import java.net.URI;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

/** The URL elicitation of MCP. */
final class UrlQuestions {
    private final ZitadelAuth auth;
    private final String origin;

    UrlQuestions(ZitadelAuth auth, String resourceUrl) {
        this.auth = auth;
        this.origin = Urls.origin(URI.create(resourceUrl));
    }

    private ZitadelSealer sealer() {
        if (auth.config().secrets() == null) {
            throw ZitadelAuthException.config("secrets");
        }
        return new ZitadelSealer(auth.config().secrets());
    }

    private static Object sorted(Object value) {
        if (value instanceof Map<?, ?> map) {
            Map<String, Object> out = new TreeMap<>();
            map.forEach((k, v) -> out.put(String.valueOf(k), sorted(v)));
            return out;
        }
        if (value instanceof List<?> list) {
            List<Object> out = new ArrayList<>();
            list.forEach(v -> out.add(sorted(v)));
            return out;
        }
        return value;
    }

    ZitadelMcpEndpoint.Asked ask(ZitadelPrincipal principal, Object tool, Object arguments, boolean opensLinks,
            ZitadelUrlQuestion question) {
        if (principal == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.LOGIN_REQUIRED);
        }
        long ttl = question.ttlSeconds() == null ? 600 : question.ttlSeconds();
        String path = question.path();
        URI page = path == null ? null : Urls.parse(origin + path);
        if (question.message() == null || question.message().isEmpty() || ttl <= 0 || ttl > 3600 || page == null
                || !path.matches("(?s)^/(?![/\\\\]).*") || path.contains("\\")
                || !Urls.origin(page).equals(origin)) {
            throw ZitadelAuthException.config("question");
        }
        ZitadelSealer sealer = sealer();
        List<Object> bound = new ArrayList<>();
        bound.add(auth.config().issuer().value());
        bound.add(principal.id().value());
        bound.add(tool);
        bound.add(sorted(arguments));
        bound.add(path);
        String id = HexFormat.of().formatHex(Bytes.sha256(Bytes.utf8(Json.write(bound))));
        String key = "zitadel:mcp:question:" + id;
        var cache = auth.services().cache();
        String answer = cache.get(key + ":answered");
        if (answer != null && cache.addIfAbsent(key + ":used:" + answer, 3600)) {
            return new ZitadelMcpEndpoint.Asked(true, null);
        }
        long expires = auth.services().clock().now().getEpochSecond() + ttl;
        String sealed = sealer.seal("mcp-question",
                Json.write(Json.of("key", key, "user", principal.id().value(), "expires", expires)));
        String href = origin + page.getRawPath() + "?"
                + (page.getRawQuery() == null ? "" : page.getRawQuery() + "&") + "question=" + Params.encode(sealed);
        String brief = id.substring(0, 32);
        Map<String, Object> result = new LinkedHashMap<>();
        if (!opensLinks) {
            result.put("content", List.of(Json.of("type", "text", "text",
                    question.message() + "\n" + href + "\nThen try again.")));
            result.put("isError", true);
        } else {
            result.put("resultType", "input_required");
            result.put("inputRequests", Map.of("url", Json.of("method", "elicitation/create", "params",
                    Json.of("mode", "url", "message", question.message(), "url", href, "elicitationId", brief))));
            result.put("requestState", brief);
        }
        return new ZitadelMcpEndpoint.Asked(false, result);
    }

    ZitadelUrlAnswer answer(ZitadelHttpRequest request) {
        String raw = request.url().getRawQuery();
        String sealed = Params.parse(raw == null ? "" : raw).get("question");
        String plain = sealed == null || sealed.isEmpty() ? null : sealer().open("mcp-question", sealed);
        if (plain == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID);
        }
        Map<String, Object> question = Json.object(plain);
        long expires = ((Number) question.get("expires")).longValue();
        if (left(expires) <= 0) {
            throw new ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID);
        }
        ZitadelUserSession session = auth.sessions().load(request);
        if (session == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.LOGIN_REQUIRED);
        }
        if (!session.userId().value().equals(question.get("user"))) {
            throw new ZitadelAuthException(ZitadelErrorCode.PERMISSION_MISSING);
        }
        return () -> {
            if (left(expires) <= 0) {
                throw new ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID);
            }
            auth.services().cache().put(question.get("key") + ":answered",
                    ZitadelAuthorizeRequest.random(auth.services().random()), left(expires));
        };
    }

    private long left(long expires) {
        return (long) Math.ceil(expires - auth.services().clock().now().toEpochMilli() / 1000.0);
    }
}
