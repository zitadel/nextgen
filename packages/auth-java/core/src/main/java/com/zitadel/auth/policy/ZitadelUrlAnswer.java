package com.zitadel.auth.policy;

/** The page of a question was opened by its user; {@link #complete} records the answer. */
@FunctionalInterface
public interface ZitadelUrlAnswer {
    void complete();
}
