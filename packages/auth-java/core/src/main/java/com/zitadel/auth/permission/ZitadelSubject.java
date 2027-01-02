package com.zitadel.auth.permission;

/** What a question is about: a role, a scope or an action. */
public interface ZitadelSubject {
    String kind();

    String value();
}
