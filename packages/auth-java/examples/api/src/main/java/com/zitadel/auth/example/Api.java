package com.zitadel.auth.example;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.resource.ZitadelProtectedResource;
import com.zitadel.auth.servlet.ZitadelGuardFilter;
import com.zitadel.auth.servlet.ZitadelServlets;
import jakarta.servlet.Filter;
import jakarta.servlet.http.HttpServlet;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.nio.file.Files;
import java.util.List;
import java.util.function.Function;
import org.apache.catalina.Context;
import org.apache.catalina.startup.Tomcat;
import org.apache.tomcat.util.descriptor.web.FilterDef;
import org.apache.tomcat.util.descriptor.web.FilterMap;

/** An API that accepts access tokens with the role admin. */
public final class Api {
    private Api() {
    }

    private static void route(Context context, String path, HttpServlet servlet, Filter... filters) {
        String name = "servlet" + path;
        Tomcat.addServlet(context, name, servlet);
        context.addServletMappingDecoded(path, name);
        for (int i = 0; i < filters.length; i++) {
            filter(context, name + i, filters[i], path);
        }
    }

    private static void filter(Context context, String name, Filter filter, String pattern) {
        FilterDef definition = new FilterDef();
        definition.setFilterName(name);
        definition.setFilter(filter);
        context.addFilterDef(definition);
        FilterMap map = new FilterMap();
        map.setFilterName(name);
        map.addURLPatternDecoded(pattern);
        context.addFilterMap(map);
    }

    private static HttpServlet page(String type, Function<HttpServletRequest, String> body) {
        return new HttpServlet() {
            @Override
            protected void doGet(HttpServletRequest request, HttpServletResponse response) throws IOException {
                response.setContentType(type + "; charset=utf-8");
                response.setHeader("cache-control", "no-store");
                response.getWriter().write(body.apply(request));
            }
        };
    }

    public static void main(String[] args) throws Exception {
        ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()));
        String audience = System.getenv("API_AUDIENCE");
        List<ZitadelAudience> audiences = audience == null || audience.isEmpty() ? null
                : List.of(ZitadelAudience.of(audience));
        ZitadelResourceUrl address = ZitadelResourceUrl.of("http://localhost:3001");
        ZitadelProtectedResource api = auth.resource(address, new ZitadelProtectedResource.Options(audiences, null,
                null, List.of(ZitadelRole.of("admin")), null, null, null, false));
        Tomcat tomcat = new Tomcat();
        tomcat.setPort(3001);
        tomcat.setBaseDir(Files.createTempDirectory("example").toString());
        tomcat.getConnector().setProperty("address", "127.0.0.1");
        Context context = tomcat.addContext("", null);
        route(context, "/.well-known/oauth-protected-resource", new HttpServlet() {
            @Override
            protected void doGet(HttpServletRequest request, HttpServletResponse response) throws IOException {
                ZitadelServlets.write(api.document().toResponse(), response);
            }
        });
        route(context, "/orders", page("text/plain", request -> "Orders of "
                + ZitadelGuardFilter.principal(request).map(p -> p.id().value()).orElse("") + "\n"),
                new ZitadelGuardFilter(api.guard()));
        tomcat.start();
        tomcat.getServer().await();
    }
}
