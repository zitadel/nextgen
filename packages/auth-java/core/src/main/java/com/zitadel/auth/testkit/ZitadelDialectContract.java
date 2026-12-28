package com.zitadel.auth.testkit;

import com.zitadel.auth.dialect.ZitadelDialect;
import com.zitadel.auth.jose.ZitadelClaims;
import java.util.Map;
import static com.zitadel.auth.testkit.Checks.check;

/** A dialect reads the subject of the claims. */
public final class ZitadelDialectContract {
    private ZitadelDialectContract() {
    }

    public static void verify(ZitadelDialect dialect) {
        var principal = dialect.principal(new ZitadelClaims(Map.of("sub", "user-1", "client_id", "app")));
        check("user-1".equals(principal.id().value()), "the subject");
        check(dialect.scopes(null, null, java.util.List.of()) != null, "the scopes");
    }
}
