package com.zitadel.auth.login;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.config.ZitadelSignInOptions;
import com.zitadel.auth.guard.ZitadelLoginGuard;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import java.net.URI;

class RedirectTest {
    @Test
    void keepsTheSharedReturnAddresses() {
        var file = Vectors.file("return_to");
        String origin = Vectors.text(file.get("origin"));
        for (var one : com.zitadel.auth.Vectors.cases("return_to", "safe")) {
            Map<String, Object> c = one.map();
            String got = ZitadelReturnTo.resolve(Vectors.text(c.get("value")), origin, "/fallback");
            assertEquals(c.get("path"), got.split("[?#]")[0], Vectors.text(c.get("value")));
            one.passed();
        }
        for (var one : com.zitadel.auth.Vectors.cases("return_to", "refused")) {
            String value = one.text();
            assertEquals("/fallback", ZitadelReturnTo.resolve(value, origin, "/fallback"), value);
            one.passed();
        }
    }

    @Test
    void buildsTheSharedLoginRedirects() {
        for (var one : com.zitadel.auth.Vectors.cases("hosted", "loginRedirects")) {
            Map<String, Object> c = one.map();
            var options = Vectors.map(c.get("options"));
            var signIn = new ZitadelSignInOptions(Vectors.text(options.get("accountName")),
                    Vectors.text(options.get("flowPurpose")), Vectors.text(options.get("teamId")));
            URI location = URI.create(ZitadelLoginGuard.loginPageUrl(Vectors.text(c.get("loginPath")),
                    URI.create("https://app.example.com" + c.get("request")), signIn));
            assertEquals(c.get("path"), location.getPath(), Vectors.text(c.get("name")));
            Params query = Params.parse(location.getRawQuery());
            var want = Vectors.map(c.get("query"));
            assertEquals(want.size(), query.names().size(), Vectors.text(c.get("name")));
            want.forEach((key, value) -> assertEquals(value, query.get(key), Vectors.text(c.get("name"))));
            one.passed();
        }
    }
}
