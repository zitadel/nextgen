package com.zitadel.auth.dialect;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.identifier.ZitadelUserId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelClaims;
import java.time.Instant;
import java.util.Arrays;
import java.util.List;
import java.util.Map;

final class Principals {
    private Principals() {
    }

    static ZitadelPrincipal of(ZitadelClaims claims, ZitadelAccessToken token, String team,
            Map<String, List<ZitadelTeamId>> roles, boolean audienceShowsLogin, boolean delegated) {
        String id = claims.text("sub");
        if (id == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID);
        }
        String clientId = claims.text("client_id");
        Object authTime = claims.get("auth_time");
        boolean machine = clientId != null && (clientId.equals(id)
                || (clientId.equals(claims.get("username")) && claims.text("sid") == null));
        boolean person = !machine && (authTime instanceof Number || claims.text("acr") != null
                || !claims.texts("amr").isEmpty() || claims.text("sid") != null || delegated
                || (audienceShowsLogin && clientId != null && claims.texts("aud").contains(clientId)));
        List<String> scopes = claims.get("scope") instanceof String s
                ? Arrays.stream(s.split(" ")).filter(p -> !p.isEmpty()).toList() : claims.texts("scope");
        String actor = Json.text(Json.map(claims.get("act")).get("sub"));
        return new ZitadelPrincipal(person ? ZitadelPrincipalKind.USER : ZitadelPrincipalKind.SERVICE,
                ZitadelUserId.of(id), team == null ? null : ZitadelTeamId.of(team),
                clientId == null ? null : ZitadelClientId.of(clientId), roles,
                scopes.stream().map(ZitadelScope::of).toList(), claims.text("acr"), claims.texts("amr"),
                authTime instanceof Number n ? Instant.ofEpochMilli((long) (n.doubleValue() * 1000)) : null,
                actor == null ? null : ZitadelUserId.of(actor), claims, token);
    }
}
