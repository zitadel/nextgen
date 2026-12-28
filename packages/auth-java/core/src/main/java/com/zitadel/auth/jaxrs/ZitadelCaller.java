package com.zitadel.auth.jaxrs;

import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.session.ZitadelUserSession;
import jakarta.ws.rs.core.SecurityContext;
import java.security.Principal;

/**
 * The principal of the {@link SecurityContext} of a request that the library authenticated. {@code session} is null
 * for a caller with a token. The name is the user ID, and the roles of a user are those of the principal.
 */
public record ZitadelCaller(ZitadelPrincipal principal, ZitadelUserSession session) implements Principal {
    @Override
    public String getName() {
        return principal.id().value();
    }

    SecurityContext context(boolean secure) {
        ZitadelCaller caller = this;
        return new SecurityContext() {
            @Override
            public Principal getUserPrincipal() {
                return caller;
            }

            @Override
            public boolean isUserInRole(String role) {
                return principal.holds(ZitadelRole.of(role), principal.team());
            }

            @Override
            public boolean isSecure() {
                return secure;
            }

            @Override
            public String getAuthenticationScheme() {
                return "ZITADEL";
            }
        };
    }

    /** Never prints the session: it holds tokens. */
    @Override
    public String toString() {
        return principal.toString();
    }
}
