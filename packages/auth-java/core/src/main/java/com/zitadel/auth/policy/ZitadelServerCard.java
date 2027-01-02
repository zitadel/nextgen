package com.zitadel.auth.policy;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.net.URI;
import java.util.List;
import java.util.Map;
import java.util.function.Function;

/** The server card of an MCP server. {@code title} and the members after it may be null. */
public record ZitadelServerCard(String name, String version, String description, String title, URI websiteUrl,
        Map<String, String> repository, List<Map<String, String>> icons) {
    public static final List<String> PROTOCOL_VERSIONS = List.of("2026-07-28", "2025-11-25", "2025-06-18");

    public ZitadelServerCard(String name, String version, String description) {
        this(name, version, description, null, null, null, null);
    }

    private static Function<ZitadelHttpRequest, ZitadelHttpResponse> document(Object value, String type) {
        String body = Json.write(value);
        return request -> {
            if (!request.method().equals("GET") && !request.method().equals("HEAD")) {
                return ZitadelHttpResponse.of(405).withHeader("allow", "GET, HEAD");
            }
            ZitadelHttpResponse response = request.method().equals("HEAD") ? ZitadelHttpResponse.of(200)
                    : ZitadelHttpResponse.of(200, body);
            return response.withHeader("content-type", type).withHeader("access-control-allow-origin", "*")
                    .withHeader("cache-control", "public, max-age=3600");
        };
    }

    Function<ZitadelHttpRequest, ZitadelHttpResponse> serve(String url) {
        if (name == null || name.isEmpty() || version == null || version.isEmpty() || description == null
                || description.isEmpty()) {
            throw ZitadelAuthException.config("serverCard");
        }
        return document(Json.of("name", name, "version", version, "description", description, "title", title,
                "websiteUrl", websiteUrl == null ? null : websiteUrl.toString(), "repository", repository, "icons",
                icons, "remotes", List.of(Json.of("type", "streamable-http", "url", url, "supportedProtocolVersions",
                        PROTOCOL_VERSIONS))), "application/json");
    }

    static Function<ZitadelHttpRequest, ZitadelHttpResponse> catalog(List<URI> cards) {
        return document(Json.of("specVersion", "1.0", "entries", cards.stream()
                .map(c -> Json.of("identifier", c.toString(), "mediaType", "application/mcp-server-card+json", "url",
                        c.toString()))
                .toList()), "application/ai-catalog+json");
    }
}
