package com.zitadel.auth.middleware;

import static org.junit.jupiter.api.Assertions.assertEquals;

import com.zitadel.auth.port.ZitadelHttpResponse;
import java.util.List;
import org.junit.jupiter.api.Test;

class ZitadelSessionMiddlewareTest {
    @Test
    void aCookieOfTheHandlerWins() {
        var response = ZitadelHttpResponse.of(200).addHeader("set-cookie", "a=handler; Path=/");
        var out = ZitadelSessionMiddleware.withSessionCookies(response, List.of("a=session", "b=session"));
        assertEquals(List.of("a=handler; Path=/", "b=session"), out.headerValues("set-cookie"));
    }
}
