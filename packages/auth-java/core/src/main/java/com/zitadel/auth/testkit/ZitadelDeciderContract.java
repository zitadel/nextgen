package com.zitadel.auth.testkit;

import com.zitadel.auth.permission.ZitadelDecider;
import com.zitadel.auth.permission.ZitadelQuestion;
import java.util.List;
import static com.zitadel.auth.testkit.Checks.check;

/** A decider gives one answer for each question, in order. */
public final class ZitadelDeciderContract {
    private ZitadelDeciderContract() {
    }

    public static void verify(ZitadelDecider decider, List<ZitadelQuestion> questions) {
        check(decider.decide(List.of()).isEmpty(), "answers without questions");
        check(decider.decide(questions).size() == questions.size(), "not one answer for each question");
        check(!decider.answers().isEmpty(), "it answers nothing");
    }
}
