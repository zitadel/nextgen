package com.zitadel.auth.guard;

/** What a guard decided: {@link ZitadelProceed}, {@link ZitadelRedirect} or {@link ZitadelRefuse}. */
public sealed interface ZitadelGuardResult permits ZitadelProceed, ZitadelRedirect, ZitadelRefuse {
    String kind();
}
