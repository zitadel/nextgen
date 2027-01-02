package com.zitadel.auth.dialect;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.identifier.ZitadelIdpId;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.jose.ZitadelClaims;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** ZITADEL Nextgen, the default dialect. */
public final class ZitadelV5Dialect implements ZitadelDialect {
    @Override
    public List<ZitadelScope> scopes(ZitadelTeamId team, ZitadelIdpId idpHint, List<ZitadelProjectId> projects) {
        List<ZitadelScope> out = new ArrayList<>();
        if (team != null) {
            out.add(ZitadelScope.of("team:" + team));
        }
        if (idpHint != null) {
            out.add(ZitadelScope.of("idp:" + idpHint));
        }
        return out;
    }

    @Override
    public ZitadelPrincipal principal(ZitadelClaims claims, ZitadelAccessToken token) {
        String team = claims.text("team_id");
        List<ZitadelTeamId> teams = team == null ? List.of() : List.of(ZitadelTeamId.of(team));
        Map<String, List<ZitadelTeamId>> roles = new LinkedHashMap<>();
        claims.texts("roles").stream().filter(role -> !role.isEmpty()).forEach(role -> roles.put(role, teams));
        String delegation = claims.text("delegation_id");
        boolean delegated = delegation != null && !delegation.isEmpty();
        return Principals.of(claims, token, team, roles, true, delegated);
    }
}
