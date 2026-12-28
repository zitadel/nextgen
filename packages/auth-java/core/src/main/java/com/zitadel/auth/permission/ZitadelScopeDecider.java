package com.zitadel.auth.permission;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelScope;
import java.util.List;
import java.util.Set;

public final class ZitadelScopeDecider implements ZitadelDecider {
    @Override
    public Set<String> answers() {
        return Set.of("scope");
    }

    @Override
    public List<ZitadelAnswer> decide(List<ZitadelQuestion> questions) {
        return questions.stream().map(q -> {
            if (!(q.subject() instanceof ZitadelScope scope)) {
                throw ZitadelAuthException.config("decider");
            }
            return q.principal().hasScope(scope) ? ZitadelAnswer.allow() : ZitadelAnswer.deny("scope missing");
        }).toList();
    }
}
