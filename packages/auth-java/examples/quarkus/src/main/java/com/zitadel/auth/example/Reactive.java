package com.zitadel.auth.example;

import com.zitadel.auth.jaxrs.ZitadelJaxRs;
import io.smallrye.mutiny.Uni;
import jakarta.ws.rs.GET;
import jakarta.ws.rs.Path;
import jakarta.ws.rs.core.Context;
import jakarta.ws.rs.core.SecurityContext;

/** A resource that runs on the event loop. The guards of the library do not. */
@Path("reactive")
public class Reactive {
    @GET
    @Shop.Orders
    public Uni<String> orders(@Context SecurityContext security) {
        return Uni.createFrom().item(ZitadelJaxRs.principal(security).orElseThrow().id().value());
    }

    @GET
    @Path("profile")
    @Shop.SignedIn
    public Uni<String> profile() {
        return Uni.createFrom().failure(new AssertionError("A signed-out caller reached the resource"));
    }
}
