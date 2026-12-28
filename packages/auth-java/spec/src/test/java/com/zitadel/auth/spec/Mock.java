package com.zitadel.auth.spec;

import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;

/** One mock OAuth 2 server for the whole run, started with the Docker CLI. */
final class Mock {
    private static final String IMAGE = "ghcr.io/zitadel/mock-oauth2-server:8.1.0-zitadel.5";
    private static String address;

    private Mock() {
    }

    static synchronized String server() {
        if (address == null) {
            try {
                Path config = Path.of("../../auth-testdata/navikt/config.json").toAbsolutePath().normalize();
                String id = docker("run", "-d", "--rm", "-p", "127.0.0.1::8080", "-e", "JSON_CONFIG_PATH=/config.json",
                        "-v", config + ":/config.json:ro", IMAGE);
                Runtime.getRuntime().addShutdownHook(new Thread(() -> {
                    try {
                        docker("rm", "-f", id);
                    } catch (Exception ignored) {
                        // The daemon removes it with --rm when it stops.
                    }
                }));
                String found = "http://localhost:" + docker("port", id, "8080/tcp").lines().findFirst().orElseThrow()
                        .replaceAll(".*:", "");
                await(found + "/zitadel/.well-known/openid-configuration");
                address = found;
            } catch (Exception e) {
                throw new IllegalStateException("the mock server did not start", e);
            }
        }
        return address;
    }

    private static void await(String url) throws Exception {
        HttpClient client = HttpClient.newHttpClient();
        for (int i = 0; i < 120; i++) {
            try {
                if (client.send(HttpRequest.newBuilder(URI.create(url)).build(),
                        HttpResponse.BodyHandlers.discarding()).statusCode() == 200) {
                    return;
                }
            } catch (java.io.IOException e) {
                // Not listening yet.
            }
            Thread.sleep(500);
        }
        throw new IllegalStateException("no answer at " + url);
    }

    private static String docker(String... arguments) throws Exception {
        List<String> command = new ArrayList<>(List.of("docker"));
        command.addAll(List.of(arguments));
        Process process = new ProcessBuilder(command).redirectError(ProcessBuilder.Redirect.INHERIT).start();
        String out = new String(process.getInputStream().readAllBytes()).strip();
        if (process.waitFor() != 0) {
            throw new IllegalStateException("docker " + arguments[0] + " failed");
        }
        return out;
    }
}
