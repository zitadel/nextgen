package com.zitadel.auth.testkit;

import java.util.List;
import java.util.Map;

/** A user of the fake issuer. */
public record ZitadelFakeUser(String id, String team, List<String> roles, List<String> scopes, boolean mfa) {
}
