package com.zitadel.auth.spec;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.guard.ZitadelGuardContext;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.servlet.ZitadelGuardFilter;
import com.zitadel.auth.servlet.ZitadelServlets;
import jakarta.servlet.http.HttpServlet;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.net.ServerSocket;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.file.Files;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Function;
import org.apache.catalina.Context;
import org.apache.catalina.startup.Tomcat;

/** An application on Tomcat with the servlet adapter, and a browser with a cookie jar. */
final class App {
    interface Page {
        ZitadelHttpResponse answer(ZitadelHttpRequest request, ZitadelGuardContext context);
    }

    record Route(ZitadelGuard guard, Page page, HttpServlet servlet) {
    }

    record Answer(int status, Map<String, java.util.List<String>> headers, String body, URI url) {
        String header(String name) {
            var found = headers.get(name.toLowerCase(java.util.Locale.ROOT));
            return found == null ? "" : found.get(0);
        }
    }

    final String url;
    final ZitadelAuth auth;
    final Map<String, String> jar = new ConcurrentHashMap<>();
    private final Map<String, Route> routes = new ConcurrentHashMap<>();
    private final HttpClient client = HttpClient.newHttpClient();

    App(Function<String, ZitadelAuth> make) {
        try {
            int port;
            try (ServerSocket socket = new ServerSocket(0)) {
                port = socket.getLocalPort();
            }
            url = "http://localhost:" + port;
            auth = make.apply(url);
            Tomcat tomcat = new Tomcat();
            tomcat.setPort(port);
            tomcat.setBaseDir(Files.createTempDirectory("spec").toString());
            tomcat.getConnector();
            Context context = tomcat.addContext("", null);
            Tomcat.addServlet(context, "app", new HttpServlet() {
                @Override
                protected void service(HttpServletRequest request, HttpServletResponse response)
                        throws jakarta.servlet.ServletException, IOException {
                    serve(request, response);
                }
            }).setAsyncSupported(true);
            context.addServletMappingDecoded("/", "app");
            tomcat.start();
        } catch (Exception e) {
            throw new IllegalStateException("the application did not start", e);
        }
    }

    private void serve(HttpServletRequest request, HttpServletResponse response)
            throws jakarta.servlet.ServletException, IOException {
        String path = request.getRequestURI();
        Route route = routes.get(path);
        if (route == null) {
            if (auth.routes().handles(path)) {
                ZitadelServlets.write(auth.routes().handle(ZitadelServlets.request(request, 1 << 20)), response);
            } else {
                response.setStatus(404);
            }
        } else if (route.servlet() != null) {
            route.servlet().service(request, response);
        } else if (route.guard() == null) {
            ZitadelServlets.write(route.page().answer(ZitadelServlets.request(request, 1 << 20),
                    new ZitadelGuardContext()), response);
        } else {
            // The guard filter of the adapter decides; the page runs behind it.
            new ZitadelGuardFilter(route.guard()).doFilter(request, response, (in, out) -> ZitadelServlets.write(
                    route.page().answer(ZitadelServlets.request((HttpServletRequest) in, 1 << 20),
                            new ZitadelGuardContext()),
                    (HttpServletResponse) out));
        }
    }

    App on(String path, Page page) {
        routes.put(path, new Route(null, page, null));
        return this;
    }

    App on(String path, ZitadelGuard guard, Page page) {
        routes.put(path, new Route(guard, page, null));
        return this;
    }

    App mount(String path, HttpServlet servlet) {
        routes.put(path, new Route(null, null, servlet));
        return this;
    }

    /** One call, without following a redirect. {@code cookies} may be null for none. */
    Answer send(String method, String address, Map<String, String> cookies, String body, String... headers) {
        try {
            URI to = URI.create(url).resolve(address);
            HttpRequest.Builder request = HttpRequest.newBuilder(to).method(method, body == null
                    ? HttpRequest.BodyPublishers.noBody() : HttpRequest.BodyPublishers.ofString(body));
            boolean own = to.toString().startsWith(url);
            if (own && cookies != null && !cookies.isEmpty()) {
                request.header("cookie", String.join("; ",
                        cookies.entrySet().stream().map(c -> c.getKey() + "=" + c.getValue()).toList()));
            }
            if (body != null) {
                request.header("content-type", "application/x-www-form-urlencoded");
            }
            boolean accepts = false;
            for (int i = 0; i < headers.length; i += 2) {
                request.header(headers[i], headers[i + 1]);
                accepts |= headers[i].equalsIgnoreCase("accept");
            }
            if (!accepts && (method.equals("GET") || method.equals("HEAD"))) {
                request.header("accept", "text/html");
            }
            HttpResponse<String> got = client.send(request.build(), HttpResponse.BodyHandlers.ofString());
            return new Answer(got.statusCode(), new LinkedHashMap<>(got.headers().map()), got.body(), to);
        } catch (IOException e) {
            throw new IllegalStateException(e);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException(e);
        }
    }

    private Answer keep(Answer answer) {
        if (answer.url().toString().startsWith(url)) {
            for (String cookie : answer.headers().getOrDefault("set-cookie", java.util.List.of())) {
                String[] pair = cookie.split(";", 2)[0].split("=", 2);
                if (pair[1].isEmpty() || cookie.matches("(?i).*max-age=0(;.*)?")) {
                    jar.remove(pair[0]);
                } else {
                    jar.put(pair[0], pair[1]);
                }
            }
        }
        return answer;
    }

    /** One step of the browser: sends and keeps the cookies, follows nothing. */
    Answer step(String method, String address, String body) {
        return keep(send(method, address, jar, body));
    }

    /** Like a browser: keeps cookies and follows redirects. */
    Answer get(String address) {
        Answer answer = step("GET", address, null);
        for (int i = 0; i < 10 && answer.status() >= 300 && answer.status() < 400; i++) {
            answer = step("GET", answer.url().resolve(answer.header("location")).toString(), null);
        }
        return answer;
    }

    /** Follows a login up to the address that leads back to the application. */
    URI callback(String path) {
        Answer start = step("GET", path, null);
        Answer atServer = step("GET", start.header("location"), null);
        URI to = URI.create(atServer.header("location"));
        if (!"/auth/callback".equals(to.getPath())) {
            throw new AssertionError("no callback: " + to);
        }
        return to;
    }

    static String pathOf(URI uri) {
        return uri.getRawPath() + "?" + uri.getRawQuery();
    }
}
