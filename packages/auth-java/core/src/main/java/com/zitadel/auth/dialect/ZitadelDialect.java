package com.zitadel.auth.dialect;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.identifier.ZitadelIdpId;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.jose.ZitadelClaims;
import java.util.List;

/** How one version of ZITADEL names teams, roles and scopes. */
public interface ZitadelDialect {
    /** {@code team} and {@code idpHint} may be null. */
    List<ZitadelScope> scopes(ZitadelTeamId team, ZitadelIdpId idpHint, List<ZitadelProjectId> projects);

    /** {@code token} may be null. */
    ZitadelPrincipal principal(ZitadelClaims claims, ZitadelAccessToken token);

    default ZitadelPrincipal principal(ZitadelClaims claims) {
        return principal(claims, null);
    }
}
