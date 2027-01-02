package com.zitadel.auth.permission;

import java.util.List;
import java.util.Set;

public interface ZitadelDecider {
    /** The kinds of subject it answers. */
    default Set<String> answers() {
        return Set.of("action");
    }

    List<ZitadelAnswer> decide(List<ZitadelQuestion> questions);
}
