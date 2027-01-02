package com.zitadel.auth.mcp;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.policy.ZitadelMcpEndpoint;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.servlet.ZitadelServlets;
import io.modelcontextprotocol.common.McpTransportContext;
import io.modelcontextprotocol.server.McpTransportContextExtractor;
import io.modelcontextprotocol.util.DefaultMcpUriTemplateManager;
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
 * filtered; the standalone event stream of a {@code GET} stays open and is filtered event by event.
 */
public final class ZitadelMcpServlet extends HttpServlet {
    private static final String PRINCIPAL = "com.zitadel.auth.principal";
    private static final int MAX_BODY = 1 << 20;

    private final transient HttpServlet transport;
    private final transient ZitadelMcpEndpoint endpoint;
    /** The request that the endpoint answers on this thread; it asks the server for its lists with it. */
    private final transient ThreadLocal<HttpServletRequest> current = new ThreadLocal<>();

    public ZitadelMcpServlet(ZitadelAuth auth, HttpServlet transport, ZitadelMcpEndpoint.Options options) {
        this.transport = transport;
        // The server of the SDK routes a resource template with this matcher.
        options.resourceTemplates(template -> {
            DefaultMcpUriTemplateManager matcher = new DefaultMcpUriTemplateManager(template);
            return matcher::matches;
        });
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
        if (found.body() != null && found.body().length > MAX_BODY) {
            response.setStatus(413);
            return;
        }
        current.set(request);
        ZitadelMcpEndpoint.Opened opened;
        try {
            opened = endpoint.open(found);
        } finally {
            current.remove();
        }
        ZitadelHttpResponse answer = opened.response();
        if (opened.events() == null) {
            ZitadelServlets.write(answer, response);
            return;
        }
        answer.headers().forEach((name, values) -> values.forEach(value -> response.addHeader(name, value)));
        request.setAttribute(PRINCIPAL, null);
        stream(request, response, opened.events());
    }

    private void stream(HttpServletRequest request, HttpServletResponse response, ZitadelMcpEndpoint.Events events)
            throws ServletException, IOException {
        // A filtered list asks the server for its pages, with the request of this stream.
        EventResponse filtered = new EventResponse(response, events, work -> {
            HttpServletRequest previous = current.get();
            current.set(request);
            try {
                return work.get();
            } finally {
                if (previous == null) {
                    current.remove();
                } else {
                    current.set(previous);
                }
            }
        });
        boolean open = false;
        try {
            transport.service(filtered.request(request), filtered);
            open = request.isAsyncStarted();
            if (open) {
                filtered.opened();
            } else {
                filtered.finish();
            }
        } finally {
            if (!open) {
                events.close();
            }
        }
    }

    private ZitadelHttpResponse forward(ZitadelHttpRequest request, ZitadelPrincipal principal) {
        HttpServletRequest original = current.get();
        if (original == null) {
            return ZitadelHttpResponse.of(500);
        }
        // The stream of a GET is opened by service, once the endpoint has admitted it.
        if (request.method().equals("GET")) {
            return ZitadelHttpResponse.of(200);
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
