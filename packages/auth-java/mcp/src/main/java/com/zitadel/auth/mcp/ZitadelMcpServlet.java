package com.zitadel.auth.mcp;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.policy.ZitadelMcpEndpoint;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.servlet.ZitadelServlets;
import io.modelcontextprotocol.common.McpTransportContext;
import io.modelcontextprotocol.server.McpTransportContextExtractor;
import jakarta.servlet.ServletConfig;
import jakarta.servlet.ServletException;
import jakarta.servlet.http.HttpServlet;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.util.Map;
import java.util.Optional;

/**
 * Puts a {@link ZitadelMcpEndpoint} in front of a servlet transport of the MCP Java SDK, stateless or
 * streamable. Map it to the MCP path and to the metadata path. Answers are buffered, so that lists can be
 * filtered; only the standalone event stream of a {@code GET} goes straight through.
 */
public final class ZitadelMcpServlet extends HttpServlet {
    private static final String PRINCIPAL = "com.zitadel.auth.principal";
    private static final String STREAM = "x-zitadel-stream";
    private static final int MAX_BODY = 16 << 20;

    private final transient HttpServlet transport;
    private final transient ZitadelMcpEndpoint endpoint;
    /** The request that the endpoint answers on this thread; it asks the server for its lists with it. */
    private final transient ThreadLocal<HttpServletRequest> current = new ThreadLocal<>();

    public ZitadelMcpServlet(ZitadelAuth auth, HttpServlet transport, ZitadelMcpEndpoint.Options options) {
        this.transport = transport;
        this.endpoint = new ZitadelMcpEndpoint(auth, this::forward, options);
    }

    /** Give it to the transport builder, so that tools see the caller. */
    public static McpTransportContextExtractor<HttpServletRequest> contextExtractor() {
        return request -> {
            Object principal = request.getAttribute(PRINCIPAL);
            return principal == null ? McpTransportContext.EMPTY
                    : McpTransportContext.create(Map.of(PRINCIPAL, principal));
        };
    }

    /** The caller of a tool call, or nothing for an anonymous one. */
    public static Optional<ZitadelPrincipal> principal(McpTransportContext context) {
        return Optional.ofNullable((ZitadelPrincipal) context.get(PRINCIPAL));
    }

    /** For the server card, the URL questions and the metadata. */
    public ZitadelMcpEndpoint endpoint() {
        return endpoint;
    }

    @Override
    public void init(ServletConfig config) throws ServletException {
        super.init(config);
        transport.init(config);
    }

    @Override
    public void destroy() {
        transport.destroy();
    }

    @Override
    protected void service(HttpServletRequest request, HttpServletResponse response)
            throws ServletException, IOException {
        ZitadelHttpRequest found;
        try {
            found = ZitadelServlets.request(request, MAX_BODY);
        } catch (IllegalArgumentException e) {
            response.setStatus(400);
            return;
        }
        current.set(request);
        ZitadelHttpResponse answer;
        try {
            answer = endpoint.handle(found);
        } finally {
            current.remove();
        }
        if (answer.header(STREAM) == null) {
            ZitadelServlets.write(answer, response);
            return;
        }
        answer.withHeader(STREAM, null).headers()
                .forEach((name, values) -> values.forEach(value -> response.addHeader(name, value)));
        request.setAttribute(PRINCIPAL, null);
        transport.service(request, response);
    }

    private ZitadelHttpResponse forward(ZitadelHttpRequest request, ZitadelPrincipal principal) {
        HttpServletRequest original = current.get();
        if (original == null) {
            return ZitadelHttpResponse.of(500);
        }
        if (request.method().equals("GET")) {
            return ZitadelHttpResponse.of(200).withHeader(STREAM, "1");
        }
        BufferedResponse response = new BufferedResponse();
        try {
            transport.service(new ForwardedRequest(original, request, principal, response), response.servlet());
            return response.await();
        } catch (ServletException | IOException e) {
            return ZitadelHttpResponse.of(500);
        }
    }
}
