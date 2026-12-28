package com.zitadel.auth.permission;

import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.identifier.ZitadelTeamId;

/** {@code object} and {@code team} may be null. */
public record ZitadelQuestion(ZitadelPrincipal principal, ZitadelSubject subject, ZitadelObjectRef object,
        ZitadelTeamId team) {
}
