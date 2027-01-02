package com.zitadel.auth.resource;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.dialect.ZitadelDialect;
import com.zitadel.auth.dialect.ZitadelExpectation;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelTokenVerifier;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.jose.ZitadelJwtExpectation;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.telemetry.ZitadelAttributes;
import com.zitadel.auth.telemetry.ZitadelTelemetry;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.function.Function;
import java.util.function.Supplier;

/** Verifies an access token that is a JWT with the keys of the issuer. */
public final class ZitadelLocalVerifier implements ZitadelTokenVerifier {
    private final Supplier<Function<String, List<ZitadelPublicKey>>> keys;
    private final ZitadelDialect dialect;
    private final ZitadelJwt jwt;
    private final ZitadelTelemetry telemetry;

    /** {@code jwt} and {@code telemetry} may be null. */
    public ZitadelLocalVerifier(Supplier<Function<String, List<ZitadelPublicKey>>> keys, ZitadelDialect dialect,
            ZitadelJwt jwt, ZitadelTelemetry telemetry) {
        this.keys = keys;
        this.dialect = dialect;
        this.jwt = jwt == null ? new ZitadelJwt() : jwt;
        this.telemetry = telemetry == null ? ZitadelTelemetry.NONE : telemetry;
    }

    static void requireAccessToken(String token, String want) {
        if (token.split("\\.", -1).length != 3) {
            throw new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID);
        }
        ZitadelClaims claims = ZitadelJwt.peek(token);
        Map<String, Object> header;
        try {
            header = Json.object(Bytes.strictUtf8(Bytes.fromBase64Url(token.split("\\.", -1)[0])));
        } catch (IllegalArgumentException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID);
        }
        String type = name(header.get("typ"));
        boolean access = want != null ? type.equals(name(want))
                : type.equals("at+jwt") || ((type.equals("jwt") || type.isEmpty())
                        && List.of("nonce", "at_hash", "sid", "azp", "events").stream()
                                .noneMatch(claims.values()::containsKey)
                        && claims.values().get("jti") instanceof String);
        if (!access) {
            throw new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID);
        }
    }

    private static String name(Object value) {
        return value == null ? "" : value.toString().toLowerCase(Locale.ROOT).replaceFirst("^application/", "");
    }

    @Override
    public ZitadelPrincipal verify(ZitadelAccessToken token, ZitadelExpectation want) {
        Function<String, List<ZitadelPublicKey>> found = keys.get();
        requireAccessToken(token.reveal(), want.tokenType());
        return telemetry.observe(ZitadelAttributes.SPAN_TOKEN_VERIFY, Map.of(), attributes -> {
            ZitadelClaims claims = jwt.verify(token.reveal(), found, ZitadelJwtExpectation.of(want.issuer().value(),
                    want.audiences().stream().map(a -> a.value()).toArray(String[]::new)));
            return dialect.principal(claims, token);
        });
    }
}
