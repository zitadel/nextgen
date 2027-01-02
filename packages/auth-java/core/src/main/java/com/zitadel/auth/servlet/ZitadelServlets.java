package com.zitadel.auth.servlet;

import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.net.URI;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** Turns servlet requests and responses into those of the library. */
public final class ZitadelServlets {
    private ZitadelServlets() {
    }

    /**
     * The request with at most {@code limit + 1} bytes of its body, so that a body over the limit is still seen as
     * too large. A negative limit leaves the body unread. Throws {@link IllegalArgumentException} for an address
     * that is not a URI.
     */
    public static ZitadelHttpRequest request(HttpServletRequest request, int limit) throws IOException {
        String query = request.getQueryString();
        URI url = URI.create(request.getRequestURL() + (query == null ? "" : "?" + query));
        Map<String, List<String>> headers = new LinkedHashMap<>();
        for (String name : Collections.list(request.getHeaderNames())) {
            headers.put(name, new ArrayList<>(Collections.list(request.getHeaders(name))));
        }
        byte[] body = limit < 0 ? null : request.getInputStream().readNBytes(limit + 1);
        return new ZitadelHttpRequest(request.getMethod(), url, headers, body, request.getRemoteAddr());
    }

    /** Writes the whole response. */
    public static void write(ZitadelHttpResponse from, HttpServletResponse to) throws IOException {
        to.setStatus(from.status());
        from.headers().forEach((name, values) -> values.forEach(value -> to.addHeader(name, value)));
        if (from.body().length > 0) {
            to.setContentLength(from.body().length);
            to.getOutputStream().write(from.body());
        }
    }
}
