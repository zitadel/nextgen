package com.zitadel.auth.login;

import com.sun.net.httpserver.HttpServer;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Params;
import java.io.IOException;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.time.Duration;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;
import java.util.function.Consumer;

/** A login for a command line tool: the browser returns to a port on the loopback address. */
public final class ZitadelLoopbackLogin {
    private final ZitadelLogin login;

    public ZitadelLoopbackLogin(ZitadelLogin login) {
        this.login = login;
    }

    /** {@code open} shows the address to the user. It waits five minutes. */
    public ZitadelTokenSet login(Consumer<String> open) {
        return login(open, ZitadelLoginStartOptions.builder().build(), Duration.ofMinutes(5));
    }

    public ZitadelTokenSet login(Consumer<String> open, ZitadelLoginStartOptions request, Duration wait) {
        CompletableFuture<Params> answered = new CompletableFuture<>();
        String[] state = new String[1];
        HttpServer server;
        try {
            server = HttpServer.create(new InetSocketAddress(InetAddress.getByName("127.0.0.1"), 0), 0);
        } catch (IOException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN, e);
        }
        server.createContext("/", exchange -> {
            try (exchange) {
                String query = exchange.getRequestURI().getRawQuery();
                Params params = Params.parse(query == null ? "" : query);
                // Other requests to the port do not end the login.
                if (!exchange.getRequestURI().getPath().equals("/callback") || state[0] == null
                        || !state[0].equals(params.get("state"))) {
                    exchange.sendResponseHeaders(404, -1);
                    return;
                }
                byte[] body = Bytes.utf8("You can close this window and return to the terminal.\n");
                exchange.getResponseHeaders().set("content-type", "text/plain");
                exchange.sendResponseHeaders(200, body.length);
                exchange.getResponseBody().write(body);
                answered.complete(params);
            }
        });
        server.start();
        try {
            String redirectUrl = "http://127.0.0.1:" + server.getAddress().getPort() + "/callback";
            ZitadelLogin.Prepared prepared = login.prepare(request, redirectUrl);
            state[0] = prepared.attempt().state();
            try {
                open.accept(prepared.location().toString());
            } catch (RuntimeException e) {
                throw new ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED, e);
            }
            Params params = answered.get(wait.toMillis(), TimeUnit.MILLISECONDS);
            return login.accept(params, prepared.attempt(), redirectUrl).set();
        } catch (TimeoutException | ExecutionException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN, e);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN, e);
        } finally {
            server.stop(0);
        }
    }
}
