package com.zitadel.auth.permission;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import java.util.ArrayList;
import java.util.Collections;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;

/** Sends each question to the first decider that answers its kind. */
public final class ZitadelPermissions implements ZitadelDecider {
    private final List<ZitadelDecider> deciders;

    public ZitadelPermissions() {
        this(List.of(new ZitadelRoleDecider(), new ZitadelScopeDecider()));
    }

    public ZitadelPermissions(List<ZitadelDecider> deciders) {
        this.deciders = List.copyOf(deciders);
    }

    public boolean canAnswer(String kind) {
        return find(kind) != null;
    }

    /** False if the decider of this kind ignores the team of a question. */
    public boolean readsTeam(String kind) {
        return !(find(kind) instanceof ZitadelScopeDecider);
    }

    @Override
    public Set<String> answers() {
        return Set.of("role", "scope", "action");
    }

    @Override
    public List<ZitadelAnswer> decide(List<ZitadelQuestion> questions) {
        Map<ZitadelDecider, List<Integer>> groups = new IdentityHashMap<>();
        for (int i = 0; i < questions.size(); i++) {
            ZitadelQuestion q = questions.get(i);
            ZitadelDecider decider = find(q.subject().kind());
            if (decider == null || (q.object() != null && !q.subject().kind().equals("action"))) {
                throw ZitadelAuthException.config("decider");
            }
            groups.computeIfAbsent(decider, d -> new ArrayList<>()).add(i);
        }
        List<ZitadelAnswer> answers = new ArrayList<>(
                Collections.nCopies(questions.size(), ZitadelAnswer.deny("no answer")));
        groups.forEach((decider, indexes) -> {
            List<ZitadelAnswer> found = decider.decide(indexes.stream().map(questions::get).toList());
            if (found.size() != indexes.size()) {
                throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
            }
            for (int at = 0; at < indexes.size(); at++) {
                ZitadelAnswer answer = found.get(at);
                if (answer != null) {
                    answers.set(indexes.get(at), answer.allowed() || answer.reason() != null ? answer
                            : ZitadelAnswer.deny("no answer"));
                }
            }
        });
        return answers;
    }

    private ZitadelDecider find(String kind) {
        return deciders.stream().filter(d -> d.answers().contains(kind)).findFirst().orElse(null);
    }
}
