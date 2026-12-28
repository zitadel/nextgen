package com.zitadel.auth.config;

import com.zitadel.auth.failure.ZitadelAuthException;
import java.util.List;

/** Extra values for the login page of the hosted mode. Each may be null. */
public record ZitadelSignInOptions(String accountName, String flowPurpose, String teamId) {
    private static final List<String> PURPOSES =
            List.of("login", "register", "recovery", "profiling", "reauth", "link_account");

    public static ZitadelSignInOptions none() {
        return new ZitadelSignInOptions(null, null, null);
    }

    public ZitadelSignInOptions withTeam(String team) {
        return new ZitadelSignInOptions(accountName, flowPurpose, team);
    }

    public void check() {
        if (flowPurpose != null && !flowPurpose.isEmpty() && !PURPOSES.contains(flowPurpose)) {
            throw ZitadelAuthException.config("flowPurpose");
        }
        if (!plain(accountName, 254)) {
            throw ZitadelAuthException.config("accountName");
        }
        if (!plain(teamId, 128)) {
            throw ZitadelAuthException.config("teamId");
        }
    }

    private static boolean plain(String value, int limit) {
        return value == null || (value.codePointCount(0, value.length()) <= limit
                && value.codePoints().noneMatch(c -> Character.isISOControl(c) || c == 0x061C || c == 0x200E
                        || c == 0x200F || (c >= 0x202A && c <= 0x202E) || (c >= 0x2066 && c <= 0x2069)));
    }
}
