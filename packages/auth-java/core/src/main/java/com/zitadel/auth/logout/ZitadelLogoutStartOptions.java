package com.zitadel.auth.logout;

/**
 * What a logout does. {@code returnTo} may be null; {@code revokeTokens} cancels the tokens at the server first, RFC
 * 7009.
 */
public record ZitadelLogoutStartOptions(String returnTo, boolean revokeTokens) {
    public static ZitadelLogoutStartOptions none() {
        return new ZitadelLogoutStartOptions(null, false);
    }
}
