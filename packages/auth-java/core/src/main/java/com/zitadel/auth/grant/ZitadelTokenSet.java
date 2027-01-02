package com.zitadel.auth.grant;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelIdToken;
import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Json;
import java.time.Instant;
import java.util.List;
import java.util.Map;

/** The tokens of one answer. {@code expiresAt}, {@code refreshToken} and {@code idToken} may be null. */
public record ZitadelTokenSet(ZitadelAccessToken accessToken, Instant expiresAt, ZitadelRefreshToken refreshToken,
        ZitadelIdToken idToken, List<ZitadelScope> scopes) {
    public ZitadelTokenSet {
        scopes = scopes == null ? List.of() : List.copyOf(scopes);
    }

    /** The form in a session, shared by all Zitadel auth libraries. It holds the secrets. */
    public Map<String, Object> toWire() {
        return Json.of("access_token", accessToken.reveal(), "expires_at",
                expiresAt == null ? null : expiresAt.getEpochSecond(), "refresh_token",
                refreshToken == null ? null : refreshToken.reveal(), "id_token",
                idToken == null ? null : idToken.reveal(), "scopes",
                scopes.isEmpty() ? null : scopes.stream().map(ZitadelScope::value).toList());
    }

    public static ZitadelTokenSet fromWire(Map<String, Object> wire) {
        String refresh = Json.text(wire.get("refresh_token"));
        String id = Json.text(wire.get("id_token"));
        long expires = wire.get("expires_at") instanceof Number n ? n.longValue() : 0;
        return new ZitadelTokenSet(ZitadelAccessToken.of(Json.text(wire.get("access_token"))),
                expires == 0 ? null : Instant.ofEpochSecond(expires),
                refresh == null ? null : ZitadelRefreshToken.of(refresh),
                id == null ? null : ZitadelIdToken.of(id),
                Json.texts(wire.get("scopes")).stream().map(ZitadelScope::of).toList());
    }
}
