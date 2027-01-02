package com.zitadel.auth.guard;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.permission.ZitadelAnswer;
import com.zitadel.auth.permission.ZitadelObjectRef;
import com.zitadel.auth.permission.ZitadelPermissions;
import com.zitadel.auth.permission.ZitadelQuestion;
import com.zitadel.auth.permission.ZitadelSubject;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.util.List;
import java.util.Map;

public final class ZitadelPermissionGuard extends ZitadelChained {
    private final ZitadelPermissions permissions;
    private final ZitadelSubject subject;
    private final ZitadelObjectRef object;
    private final ZitadelTeamId team;

    /** {@code object} and {@code team} may be null. */
    public ZitadelPermissionGuard(ZitadelGuard first, ZitadelPermissions permissions, ZitadelSubject subject,
            ZitadelObjectRef object, ZitadelTeamId team) {
        super(first);
        if (!permissions.canAnswer(subject.kind())) {
            throw ZitadelAuthException.config("decider");
        }
        if (object != null && !subject.kind().equals("action")) {
            throw ZitadelAuthException.config("object");
        }
        if (team != null && !permissions.readsTeam(subject.kind())) {
            throw ZitadelAuthException.config("team");
        }
        this.permissions = permissions;
        this.subject = subject;
        this.object = object;
        this.team = team;
    }

    @Override
    public ZitadelGuardResult decide(ZitadelHttpRequest request, ZitadelGuardContext context) {
        return context.recorded(telemetry(), this, () -> evaluate(request, context));
    }

    private ZitadelGuardResult evaluate(ZitadelHttpRequest request, ZitadelGuardContext context) {
        ZitadelGuardResult result = current(request, context);
        if (!(result instanceof ZitadelProceed proceed)) {
            return result;
        }
        if (proceed.principal() == null) {
            return ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING);
        }
        try {
            List<ZitadelAnswer> answers = permissions.decide(
                    List.of(new ZitadelQuestion(proceed.principal(), subject, object, team)));
            return !answers.isEmpty() && answers.get(0).allowed() ? result
                    : ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING);
        } catch (ZitadelAuthException e) {
            return e.temporary() ? ZitadelRefuse.from(e, false)
                    : ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING, List.of(), Map.of(), false, e);
        } catch (RuntimeException e) {
            return ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING, List.of(), Map.of(), false, e);
        }
    }
}
