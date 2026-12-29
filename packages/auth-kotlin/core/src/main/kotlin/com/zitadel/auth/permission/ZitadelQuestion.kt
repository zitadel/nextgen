package com.zitadel.auth.permission

import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.identifier.ZitadelTeamId

/**
 * One question for the deciders: may this principal do this subject, on this object, in this team.
 * The [object] and the [team] may be null. A null team means the principal's own team.
 */
data class ZitadelQuestion(
    val principal: ZitadelPrincipal,
    val subject: ZitadelSubject,
    val `object`: ZitadelObjectRef?,
    val team: ZitadelTeamId?,
)
