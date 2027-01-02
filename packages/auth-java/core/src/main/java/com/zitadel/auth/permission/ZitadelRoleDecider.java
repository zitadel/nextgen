package com.zitadel.auth.permission;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelRole;
import java.util.List;
import java.util.Set;

public final class ZitadelRoleDecider implements ZitadelDecider {
    @Override
    public Set<String> answers() {
        return Set.of("role");
    }

    @Override
    public List<ZitadelAnswer> decide(List<ZitadelQuestion> questions) {
        return questions.stream().map(q -> {
            if (!(q.subject() instanceof ZitadelRole role)) {
                throw ZitadelAuthException.config("decider");
            }
            return q.principal().holds(role, q.team() != null ? q.team() : q.principal().team())
                    ? ZitadelAnswer.allow() : ZitadelAnswer.deny("role missing");
        }).toList();
    }
}
