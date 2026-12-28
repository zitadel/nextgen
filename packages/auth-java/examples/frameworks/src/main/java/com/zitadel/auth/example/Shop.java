package com.zitadel.auth.example;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.jaxrs.ZitadelGuardFeature;
import com.zitadel.auth.jaxrs.ZitadelJaxRs;
import com.zitadel.auth.resource.ZitadelProtectedResource;
import jakarta.ws.rs.GET;
import jakarta.ws.rs.POST;
import jakarta.ws.rs.Path;
import jakarta.ws.rs.core.Context;
import jakarta.ws.rs.core.SecurityContext;
import java.lang.annotation.Retention;
import java.lang.annotation.RetentionPolicy;

/** The resources that the examples for the Jakarta REST frameworks share. */
@Path("/")
public class Shop {
    /** For pages of a signed-in user. */
    @Retention(RetentionPolicy.RUNTIME)
    public @interface SignedIn {
    }

    /** For API calls with an access token. */
    @Retention(RetentionPolicy.RUNTIME)
    public @interface Orders {
    }

    /** The address of the API, which is the audience of its tokens. */
    public static final String API = "https://orders.example.com";

    public static ZitadelGuardFeature guards(ZitadelAuth auth) {
        ZitadelProtectedResource api = auth.resource(ZitadelResourceUrl.of(API),
                ZitadelProtectedResource.Options.scopes("orders:read"));
        return new ZitadelGuardFeature().guard(SignedIn.class, auth.guards().login()).guard(Orders.class, api.guard());
    }

    @GET
    @Path("profile")
    @SignedIn
    public String profile(@Context SecurityContext security) {
        return ZitadelJaxRs.principal(security).orElseThrow().id().value();
    }

    @GET
    @Path("orders")
    @Orders
    public String orders(@Context SecurityContext security) {
        return ZitadelJaxRs.principal(security).orElseThrow().id().value();
    }

    @POST
    @Path("echo")
    public String echo(String body) {
        return body;
    }
}
