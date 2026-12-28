package com.zitadel.auth.client;

import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;

/** Answers {@code GET} and {@code HEAD} at the path of the client document. */
public final class ZitadelClientDocumentHandler {
    private final String path;
    private final String body;
    private final long cacheForSeconds;

    ZitadelClientDocumentHandler(String path, String body, long cacheForSeconds) {
        this.path = path;
        this.body = body;
        this.cacheForSeconds = cacheForSeconds;
    }

    public ZitadelHttpResponse handle(ZitadelHttpRequest request) {
        if (!Urls.path(request.url()).equals(path)) {
            return ZitadelHttpResponse.of(404);
        }
        boolean head = request.method().equals("HEAD");
        if (!head && !request.method().equals("GET")) {
            return ZitadelHttpResponse.of(405).withHeader("allow", "GET, HEAD");
        }
        return ZitadelHttpResponse.of(200, head ? "" : body).withHeader("content-type", "application/json")
                .withHeader("cache-control", "public, max-age=" + cacheForSeconds);
    }
}
