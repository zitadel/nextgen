package com.zitadel.auth.dialect;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.identifier.ZitadelUserId;
import com.zitadel.auth.jose.ZitadelClaims;
import java.time.Instant;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

/** The caller of a request. {@code team}, {@code clientId}, {@code acr}, {@code authTime} and {@code actor} may be null. */
public final class ZitadelPrincipal {
    private final ZitadelPrincipalKind kind;
    private final ZitadelUserId id;
    private final ZitadelTeamId team;
    private final ZitadelClientId clientId;
    private final Map<String, List<ZitadelTeamId>> roles;
    private final List<ZitadelScope> scopes;
    private final String acr;
    private final List<String> amr;
    private final Instant authTime;
    private final ZitadelUserId actor;
    private final ZitadelClaims claims;
    private final ZitadelAccessToken token;

    public ZitadelPrincipal(ZitadelPrincipalKind kind, ZitadelUserId id, ZitadelTeamId team, ZitadelClientId clientId,
            Map<String, List<ZitadelTeamId>> roles, List<ZitadelScope> scopes, String acr, List<String> amr,
            Instant authTime, ZitadelUserId actor, ZitadelClaims claims, ZitadelAccessToken token) {
        this.kind = kind;
        this.id = id;
        this.team = team;
        this.clientId = clientId;
        this.roles = roles == null ? Map.of() : new TreeMap<>(roles);
        this.scopes = scopes == null ? List.of() : List.copyOf(scopes);
        this.acr = acr;
        this.amr = amr == null ? List.of() : List.copyOf(amr);
        this.authTime = authTime;
        this.actor = actor;
        this.claims = claims == null ? new ZitadelClaims(Map.of()) : claims;
        this.token = token;
    }

    public ZitadelPrincipalKind kind() { return kind; }
    public ZitadelUserId id() { return id; }
    public ZitadelTeamId team() { return team; }
    public ZitadelClientId clientId() { return clientId; }
    public List<ZitadelScope> scopes() { return scopes; }
    public String acr() { return acr; }
    public List<String> amr() { return amr; }
    public Instant authTime() { return authTime; }
    public ZitadelUserId actor() { return actor; }
    public ZitadelClaims claims() { return claims; }
    /** The access token of the request, or null. */
    public ZitadelAccessToken token() { return token; }

    public List<ZitadelRole> roles() {
        return roles(null);
    }

    public List<ZitadelRole> roles(ZitadelTeamId in) {
        return roles.entrySet().stream().filter(e -> in == null || e.getValue().contains(in))
                .map(e -> ZitadelRole.of(e.getKey())).toList();
    }

    public boolean hasRole(ZitadelRole role) {
        return roles().contains(role);
    }

    /** True if the role is granted in the team. */
    public boolean holds(ZitadelRole role, ZitadelTeamId in) {
        List<ZitadelTeamId> teams = roles.get(role.value());
        return teams != null && in != null && teams.contains(in);
    }

    public ZitadelPrincipal withTeam(ZitadelTeamId next) {
        return new ZitadelPrincipal(kind, id, next, clientId, roles, scopes, acr, amr, authTime, actor, claims, token);
    }

    public boolean hasScope(ZitadelScope scope) {
        return scopes.contains(scope);
    }

    @Override
    public String toString() {
        return "ZitadelPrincipal[" + kind.wire() + " " + id + "]";
    }
}
