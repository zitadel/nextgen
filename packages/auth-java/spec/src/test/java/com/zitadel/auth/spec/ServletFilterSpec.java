package com.zitadel.auth.spec;

import static org.junit.jupiter.api.Assertions.assertEquals;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.servlet.ZitadelServletFilter;
import jakarta.servlet.http.HttpServlet;
import java.net.ServerSocket;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.file.Files;
import org.apache.catalina.Context;
import org.apache.catalina.startup.Tomcat;
import org.apache.tomcat.util.descriptor.web.FilterDef;
import org.apache.tomcat.util.descriptor.web.FilterMap;
import org.junit.jupiter.api.Test;

class ServletFilterSpec {
    @Test
    void refusesAnOwnRouteBodyOverTheLimitBelowAContextPath() throws Exception {
        int port;
        try (ServerSocket socket = new ServerSocket(0)) {
            port = socket.getLocalPort();
        }
        String origin = "http://localhost:" + port;
        ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer("https://issuer.example.com")
                .clientId("app").redirectUrl(origin + "/ctx/auth/callback")
                .secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86400).build(),
                ZitadelAuthOptions.builder().build());
        Tomcat tomcat = new Tomcat();
        tomcat.setPort(port);
        tomcat.setBaseDir(Files.createTempDirectory("servlet-filter-spec").toString());
        tomcat.getConnector();
        Context context = tomcat.addContext("/ctx", null);
        FilterDef filter = new FilterDef();
        filter.setFilterName("zitadel");
        filter.setFilter(new ZitadelServletFilter(auth));
        context.addFilterDef(filter);
        FilterMap mapping = new FilterMap();
        mapping.setFilterName("zitadel");
        mapping.addURLPattern("/*");
        context.addFilterMap(mapping);
        Tomcat.addServlet(context, "app", new HttpServlet() {
            @Override
            protected void service(jakarta.servlet.http.HttpServletRequest request,
                    jakarta.servlet.http.HttpServletResponse response) {
                response.setStatus(200);
            }
        });
        context.addServletMappingDecoded("/*", "app");
        tomcat.start();
        try {
            var post = HttpRequest.newBuilder(URI.create(origin + "/ctx/auth/logout"))
                    .POST(HttpRequest.BodyPublishers.ofByteArray(new byte[(1 << 20) + 1])).build();
            HttpResponse<Void> answer = HttpClient.newHttpClient().send(post, HttpResponse.BodyHandlers.discarding());
            assertEquals(413, answer.statusCode());
        } finally {
            tomcat.stop();
            tomcat.destroy();
        }
    }
}
