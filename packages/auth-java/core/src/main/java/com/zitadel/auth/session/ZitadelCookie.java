package com.zitadel.auth.session;

import com.zitadel.auth.port.ZitadelHttpResponse;
import java.util.List;

/** The cookies of the library. */
public final class ZitadelCookie {
    private ZitadelCookie() {
    }

    public static String name(String name, boolean secure) {
        return secure ? "__Host-" + name : name;
    }

    /** A {@code Set-Cookie} value. {@code maxAgeSeconds} may be null. */
    public static String set(String name, String value, Long maxAgeSeconds, boolean secure) {
        return name + "=" + value + "; Path=/" + (maxAgeSeconds == null ? "" : "; Max-Age=" + maxAgeSeconds)
                + "; HttpOnly; SameSite=Lax" + (secure ? "; Secure" : "");
    }

    public static ZitadelHttpResponse apply(ZitadelHttpResponse response, List<String> cookies) {
        ZitadelHttpResponse out = response;
        for (String cookie : cookies) {
            out = out.addHeader("set-cookie", cookie);
        }
        return out;
    }
}
