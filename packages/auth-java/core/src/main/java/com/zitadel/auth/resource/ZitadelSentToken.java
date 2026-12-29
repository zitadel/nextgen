package com.zitadel.auth.resource;

import com.zitadel.auth.port.ZitadelHttpRequest;
import java.util.Locale;

/** The token of a request. {@code scheme} is "", "bearer" or "dpop"; {@code token} may be null. */
public record ZitadelSentToken(String scheme, String token, boolean invalid) {
    public static ZitadelSentToken read(ZitadelHttpRequest request) {
        String query = request.url().getRawQuery();
        if (query != null && com.zitadel.auth.internal.Params.parse(query).get("access_token") != null) {
            return new ZitadelSentToken("bearer", null, true);
        }
        String header = request.header("authorization");
        if (header == null) {
            return new ZitadelSentToken("", null, false);
        }
        int space = header.indexOf(' ');
        String scheme = (space < 0 ? header : header.substring(0, space)).toLowerCase(Locale.ROOT);
        String rest = space < 0 ? "" : header.substring(space + 1).strip();
        if (scheme.equals("bearer") || scheme.equals("dpop")) {
            boolean bad = rest.isEmpty() || rest.matches("(?s).*[\\s,].*");
            return new ZitadelSentToken(scheme, bad ? null : rest, bad);
        }
        boolean second = header.matches("(?is).*,\\s*(bearer|dpop)(\\s.*|$)");
        return new ZitadelSentToken(second ? "bearer" : "", null, second);
    }

    /** Whether a Bearer or DPoP scheme is named in any Authorization value, even when its token is missing or bad. */
    public static boolean carries(ZitadelHttpRequest request) {
        return request.headerValues("authorization").stream().anyMatch(value -> {
            String scheme = value.strip().split("\\s+", 2)[0];
            return scheme.equalsIgnoreCase("bearer") || scheme.equalsIgnoreCase("dpop");
        });
    }

    @Override
    public String toString() {
        return "ZitadelSentToken[" + scheme + "]";
    }
}
