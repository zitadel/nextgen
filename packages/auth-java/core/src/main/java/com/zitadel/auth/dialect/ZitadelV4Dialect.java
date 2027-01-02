package com.zitadel.auth.dialect;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.identifier.ZitadelIdpId;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelClaims;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** ZITADEL v4, the dialect of the previous ZITADEL version. Pass it in the options to read v4. */
public final class ZitadelV4Dialect implements ZitadelDialect {
    @Override
    public List<ZitadelScope> scopes(ZitadelTeamId team, ZitadelIdpId idpHint, List<ZitadelProjectId> projects) {
        List<String> out = new ArrayList<>(
                List.of("urn:zitadel:iam:user:resourceowner", "urn:zitadel:iam:org:projects:roles"));
        if (team != null) {
            out.add("urn:zitadel:iam:org:id:" + team);
        }
        if (idpHint != null) {
            out.add("urn:zitadel:iam:org:idp:id:" + idpHint);
        }
        projects.forEach(p -> out.add("urn:zitadel:iam:org:project:id:" + p + ":aud"));
        return out.stream().map(ZitadelScope::of).toList();
    }

    @Override
    public ZitadelPrincipal principal(ZitadelClaims claims, ZitadelAccessToken token) {
        Map<String, List<ZitadelTeamId>> roles = new LinkedHashMap<>();
        Json.map(claims.get("urn:zitadel:iam:org:project:roles")).forEach((role, teams) -> {
            if (!role.isEmpty()) {
                roles.put(role, Json.map(teams).keySet().stream().filter(t -> !t.isEmpty()).map(ZitadelTeamId::of)
                        .toList());
            }
        });
        return Principals.of(claims, token, claims.text("urn:zitadel:iam:user:resourceowner:id"), roles, true,
                false);
    }
}
