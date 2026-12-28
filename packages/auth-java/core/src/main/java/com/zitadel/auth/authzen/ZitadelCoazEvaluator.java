package com.zitadel.auth.authzen;

import com.zitadel.auth.permission.ZitadelAnswer;
import java.util.List;

public interface ZitadelCoazEvaluator {
    List<ZitadelAnswer> evaluate(List<ZitadelEvaluation> questions);
}
