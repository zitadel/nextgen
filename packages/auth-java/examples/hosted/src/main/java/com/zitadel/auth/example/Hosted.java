package com.zitadel.auth.example;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.servlet.ZitadelServletFilter;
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

/** The login component in the application, with the proxy of the library. */
public final class Hosted {
    private Hosted() {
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

    public static void main(String[] args) throws Exception {
        ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()));
        String project = auth.config().projectId().value().replace("&", "&amp;").replace("\"", "&quot;");
        Tomcat tomcat = new Tomcat();
        tomcat.setPort(3000);
        tomcat.setBaseDir(Files.createTempDirectory("example").toString());
        tomcat.getConnector().setProperty("address", "127.0.0.1");
        Context context = tomcat.addContext("", null);
        filter(context, "zitadel", new ZitadelServletFilter(auth), "/*");
        // The filter answers the routes of the library; Tomcat runs filters only where a servlet is.
        Tomcat.addServlet(context, "missing", new HttpServlet() {
        });
        context.addServletMappingDecoded("/", "missing");
        route(context, "/login", page("text/html", request -> "<!doctype html><meta charset=\"utf-8\">"
                + "<title>Sign in</title><script type=\"module\" "
                + "src=\"https://cdn.jsdelivr.net/npm/@zitadel/components\"></script>"
                + "<zitadel-login variant=\"page\" proxy-path=\"/__nextgen\" project-id=\"" + project
                + "\"></zitadel-login>"));
        route(context, "/", page("text/plain", request -> "Hello " + ZitadelServletFilter.session(request)
                .map(s -> s.userId().value()).orElse("") + "\n"));
        tomcat.start();
        tomcat.getServer().await();
    }
}
