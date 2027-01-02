package com.zitadel.auth.example;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.resource.ZitadelProtectedResource;
import com.zitadel.auth.servlet.ZitadelGuardFilter;
import com.zitadel.auth.servlet.ZitadelServlets;
import java.net.URI;
import java.util.List;
import jakarta.servlet.Filter;
import jakarta.servlet.http.HttpServlet;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.nio.file.Files;
import java.util.function.Function;
import org.apache.catalina.Context;
import org.apache.catalina.startup.Tomcat;
import org.apache.tomcat.util.descriptor.web.FilterDef;
import org.apache.tomcat.util.descriptor.web.FilterMap;

/** An API that takes access tokens. */
public final class Api {
    private Api() {
    }

    private static void route(Context context, String path, HttpServlet servlet, Filter... filters) {
        String name = "servlet" + path;
        Tomcat.addServlet(context, name, servlet);
        context.addServletMappingDecoded(path.equals("/") ? "" : path, name);
        for (int i = 0; i < filters.length; i++) {
            filter(context, name + i, filters[i], path.equals("/") ? "" : path);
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

    private static ZitadelProtectedResource.Options orders(String project, List<ZitadelRole> roles) {
        return new ZitadelProtectedResource.Options(
                project == null ? null : List.of(ZitadelAudience.of(project)), null,
                List.of(ZitadelScope.of("orders:read")), roles,
                List.of(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE), null, null, true);
    }

    public static void main(String[] args) throws Exception {
        ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()),
                ZitadelAuthOptions.builder().dialect(new ZitadelV4Dialect()).build());
        // ZITADEL v4 puts the project ID into `aud`, not the address of the API.
        String project = System.getenv("ZITADEL_PROJECT_ID");
        ZitadelResourceUrl address = ZitadelResourceUrl.of(System.getenv("ZITADEL_RESOURCE_URL"));
        ZitadelProtectedResource api = auth.resource(address, orders(project, null));
        // The same API, and the caller must also have the role "admin".
        ZitadelProtectedResource admin = auth.resource(address, orders(project, List.of(ZitadelRole.of("admin"))));
        Tomcat tomcat = new Tomcat();
        tomcat.setPort(3000);
        tomcat.setBaseDir(Files.createTempDirectory("example").toString());
        tomcat.getConnector().setProperty("address", "127.0.0.1");
        Context context = tomcat.addContext("", null);
        route(context, URI.create(api.document().url()).getRawPath(), new HttpServlet() {
            @Override
            protected void doGet(HttpServletRequest request, HttpServletResponse response) throws IOException {
                ZitadelServlets.write(api.document().toResponse(), response);
            }
        });
        route(context, "/orders", page("application/json", request -> "{\"orders\":[]}"),
                new ZitadelGuardFilter(api.guard()));
        route(context, "/admin/orders", page("application/json", request -> "{\"orders\":[]}"),
                new ZitadelGuardFilter(admin.guard()));
        tomcat.start();
        tomcat.getServer().await();
    }
}
