package com.zitadel.auth.testkit;

import com.zitadel.auth.config.ZitadelLifetime;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelCookieSession;
import com.zitadel.auth.session.ZitadelUserSession;
import java.net.URI;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** A user of {@link ZitadelFakeIssuer}. A service has no session. */
public record ZitadelFakeUser(String id, String team, List<String> roles, List<String> scopes, boolean mfa,
        boolean service) {
    /** The secret that seals the session cookie of {@link #request}. */
    public static final String TEST_SECRET = "0123456789abcdef0123456789abcdef";

    public ZitadelFakeUser(String id, String team, List<String> roles, List<String> scopes, boolean mfa) {
        this(id, team, roles, scopes, mfa, false);
    }

    public static ZitadelFakeUser named(String id) {
        return new ZitadelFakeUser(id, "team-1", List.of(), List.of(), false, false);
    }

    /** A logged-in user without a server, for tests of handlers. */
    public static ZitadelUserSession.Builder session(ZitadelClock clock) {
        return ZitadelUserSession.builder().id("session-1").userId("user-1")
                .tokens(new ZitadelTokenSet(ZitadelAccessToken.of("fake-access-token"),
                        clock.now().plusSeconds(3600), null, null, List.of()))
                .createdAt(clock.now()).lastUsed(clock.now()).clock(clock);
    }

    public ZitadelFakeUser withRole(String role) {
        return new ZitadelFakeUser(id, team, with(roles, role), scopes, mfa, service);
    }

    public ZitadelFakeUser withScope(String scope) {
        return new ZitadelFakeUser(id, team, roles, with(scopes, scope), mfa, service);
    }

    public ZitadelFakeUser inTeam(String next) {
        return new ZitadelFakeUser(id, next, roles, scopes, mfa, service);
    }

    public ZitadelFakeUser withMfa() {
        return new ZitadelFakeUser(id, team, roles, scopes, true, service);
    }

    public ZitadelFakeUser asService() {
        return new ZitadelFakeUser(id, team, roles, scopes, mfa, true);
    }

    private static List<String> with(List<String> list, String value) {
        List<String> out = new ArrayList<>(list);
        out.add(value);
        return List.copyOf(out);
    }

    /**
     * The claims of a token of this user, in the form of Nextgen and of ZITADEL v4. A role belongs to the team of the
     * user.
     */
    public Map<String, Object> claims() {
        Map<String, Object> claims = new LinkedHashMap<>();
        claims.put("sub", id);
        if (service) {
            claims.put("client_id", id);
        } else {
            claims.put("auth_time", 1_767_225_600L);
            claims.put("sid", "session-of-" + id);
        }
        if (mfa) {
            claims.put("amr", List.of("mfa"));
        }
        if (!scopes.isEmpty()) {
            claims.put("scope", String.join(" ", scopes));
        }
        claims.put("urn:zitadel:iam:user:resourceowner:id", team);
        claims.put("team_id", team);
        Map<String, Object> granted = new LinkedHashMap<>();
        roles.forEach(role -> granted.put(role, Map.of(team, "example.com")));
        if (!granted.isEmpty()) {
            claims.put("urn:zitadel:iam:org:project:roles", granted);
            claims.put("roles", List.copyOf(roles));
        }
        return claims;
    }

    /**
     * A request to {@code https://app.example.com} that carries the session of this user, sealed with
     * {@link #TEST_SECRET}.
     */
    public ZitadelHttpRequest request(String method, String path, ZitadelClock clock) {
        var source = new ZitadelCookieSession(new ZitadelSealer(List.of(ZitadelSecret.of(TEST_SECRET))),
                new ZitadelLifetime(3600, 86_400), clock, true);
        List<String> cookies = source.save(session(clock).userId(id).team(ZitadelTeamId.of(team)).claims(claims())
                .build());
        String cookie = String.join("; ", cookies.stream().map(one -> one.split(";", 2)[0]).toList());
        ZitadelHttpRequest request = ZitadelHttpRequest.of(method,
                URI.create("https://app.example.com").resolve(path).toString());
        return request.withHeader("cookie", cookie);
    }
}
