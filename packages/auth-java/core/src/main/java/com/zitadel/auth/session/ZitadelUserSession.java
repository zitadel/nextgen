package com.zitadel.auth.session;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.dialect.ZitadelDialect;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.identifier.ZitadelServerSessionId;
import com.zitadel.auth.identifier.ZitadelSessionId;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.identifier.ZitadelUserId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.port.ZitadelClock;
import java.time.Instant;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.stream.Collectors;

/** A signed-in user. It does not change; {@link #toBuilder} makes a changed copy. */
public final class ZitadelUserSession {
    /** Where the session was read from; shared by the copies of one session. */
    static final class Storage {
        boolean stored;
        int chunks;
        String origin;
        boolean refused;
    }

    private final Builder fields;
    final Storage storage;

    private ZitadelUserSession(Builder fields, Storage storage) {
        this.fields = fields;
        this.storage = storage;
    }

    public static Builder builder() {
        return new Builder();
    }

    /** A copy to change. Changed tokens forget an earlier renewal failure. */
    public Builder toBuilder() {
        Builder out = new Builder(fields);
        out.storage = storage;
        return out;
    }

    /** The builder of a session. */
    public static final class Builder {
        private ZitadelSessionId id;
        private ZitadelUserId userId;
        private ZitadelServerSessionId serverSessionId;
        private ZitadelTeamId team;
        private Instant authTime;
        private String acr;
        private List<String> amr = List.of();
        private ZitadelUserId actor;
        private Map<String, Object> claims = Map.of();
        private String identifier;
        private String identifierProperty;
        private String display;
        private ZitadelTokenSet tokens;
        private Map<ZitadelResourceUrl, ZitadelTokenSet> resourceTokens = Map.of();
        private Map<ZitadelResourceUrl, ZitadelProjectId> requestedResources = Map.of();
        private Instant createdAt;
        private Instant lastUsed;
        private ZitadelClock clock = ZitadelClock.SYSTEM;
        private ZitadelAuthException unavailable;
        private Storage storage;

        private Builder() {
        }

        private Builder(Builder from) {
            id = from.id;
            userId = from.userId;
            serverSessionId = from.serverSessionId;
            team = from.team;
            authTime = from.authTime;
            acr = from.acr;
            amr = from.amr;
            actor = from.actor;
            claims = from.claims;
            identifier = from.identifier;
            identifierProperty = from.identifierProperty;
            display = from.display;
            tokens = from.tokens;
            resourceTokens = from.resourceTokens;
            requestedResources = from.requestedResources;
            createdAt = from.createdAt;
            lastUsed = from.lastUsed;
            clock = from.clock;
            unavailable = from.unavailable;
        }

        public Builder id(String value) { id = ZitadelSessionId.of(value); return this; }
        public Builder userId(String value) { userId = ZitadelUserId.of(value); return this; }
        public Builder serverSessionId(String value) {
            serverSessionId = value == null || value.isEmpty() ? null : ZitadelServerSessionId.of(value);
            return this;
        }
        public Builder team(ZitadelTeamId value) { team = value; return this; }
        public Builder authTime(Instant value) { authTime = value; return this; }
        public Builder acr(String value) { acr = value; return this; }
        public Builder amr(List<String> value) { amr = value == null ? List.of() : List.copyOf(value); return this; }
        public Builder actor(ZitadelUserId value) { actor = value; return this; }
        public Builder claims(Map<String, Object> value) { claims = value == null ? Map.of() : value; return this; }
        public Builder identifier(String value) { identifier = value; return this; }
        public Builder identifierProperty(String value) { identifierProperty = value; return this; }
        public Builder display(String value) { display = value; return this; }
        public Builder tokens(ZitadelTokenSet value) { tokens = value; unavailable = null; return this; }
        public Builder resourceTokens(Map<ZitadelResourceUrl, ZitadelTokenSet> value) {
            resourceTokens = new LinkedHashMap<>(value);
            return this;
        }
        public Builder requestedResources(Map<ZitadelResourceUrl, ZitadelProjectId> value) {
            requestedResources = new LinkedHashMap<>(value);
            return this;
        }
        public Builder createdAt(Instant value) { createdAt = value; return this; }
        public Builder lastUsed(Instant value) { lastUsed = value; return this; }
        public Builder clock(ZitadelClock value) { clock = value; return this; }
        public Builder unavailable(ZitadelAuthException value) { unavailable = value; return this; }

        public ZitadelUserSession build() {
            return new ZitadelUserSession(new Builder(this), storage == null ? new Storage() : storage);
        }
    }

    public ZitadelSessionId id() { return fields.id; }
    public ZitadelUserId userId() { return fields.userId; }
    public ZitadelServerSessionId serverSessionId() { return fields.serverSessionId; }
    public ZitadelTeamId team() { return fields.team; }
    public Instant authTime() { return fields.authTime; }
    public String acr() { return fields.acr; }
    public List<String> amr() { return fields.amr; }
    public ZitadelUserId actor() { return fields.actor; }
    public ZitadelClaims claims() { return new ZitadelClaims(fields.claims); }
    public String identifier() { return fields.identifier; }
    public String identifierProperty() { return fields.identifierProperty; }
    public String display() { return fields.display; }
    public ZitadelTokenSet tokens() { return fields.tokens; }
    public Instant createdAt() { return fields.createdAt; }
    public Instant lastUsed() { return fields.lastUsed; }
    public Map<ZitadelResourceUrl, ZitadelTokenSet> resourceTokens() {
        return Collections.unmodifiableMap(fields.resourceTokens);
    }
    public Map<ZitadelResourceUrl, ZitadelProjectId> requestedResources() {
        return Collections.unmodifiableMap(fields.requestedResources);
    }

    public ZitadelAccessToken accessToken() {
        return token(fields.tokens);
    }

    public ZitadelAccessToken accessTokenFor(ZitadelResourceUrl resource) {
        return token(fields.resourceTokens.get(resource));
    }

    private ZitadelAccessToken token(ZitadelTokenSet set) {
        if (set == null) {
            throw ZitadelAuthException.loginRequired(null, null);
        }
        if (set.expiresAt() != null && !set.expiresAt().isAfter(fields.clock.now())) {
            throw fields.unavailable != null ? fields.unavailable
                    : new ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN);
        }
        return set.accessToken();
    }

    public ZitadelPrincipal principal(ZitadelDialect dialect) {
        Map<String, Object> claims = new LinkedHashMap<>(fields.claims);
        claims.put("sub", userId().value());
        claims.put("sid", serverSessionId() != null ? serverSessionId().value() : id().value());
        if (claims.get("scope") == null && !tokens().scopes().isEmpty()) {
            claims.put("scope", tokens().scopes().stream().map(ZitadelScope::value).collect(Collectors.joining(" ")));
        }
        if (acr() != null) {
            claims.put("acr", acr());
        }
        if (!amr().isEmpty()) {
            claims.put("amr", amr());
        }
        if (authTime() != null) {
            claims.put("auth_time", authTime().getEpochSecond());
        }
        if (actor() != null) {
            claims.put("act", Map.of("sub", actor().value()));
        }
        ZitadelPrincipal principal = dialect.principal(new ZitadelClaims(claims), tokens().accessToken());
        return team() == null ? principal : principal.withTeam(team());
    }

    /** The record form, shared by all Zitadel auth libraries. It holds the tokens. */
    public String encode() {
        Set<ZitadelResourceUrl> names = new LinkedHashSet<>(fields.requestedResources.keySet());
        names.addAll(fields.resourceTokens.keySet());
        Map<String, Object> resources = new LinkedHashMap<>();
        for (ZitadelResourceUrl name : names) {
            ZitadelTokenSet set = fields.resourceTokens.get(name);
            Map<String, Object> one = new LinkedHashMap<>(set == null ? Map.of() : set.toWire());
            ZitadelProjectId project = fields.requestedResources.get(name);
            if (project != null) {
                one.put("project", project.value());
            }
            resources.put(name.value(), one);
        }
        return Json.write(Json.of("id", id().value(), "user_id", userId().value(), "server_session_id",
                serverSessionId() == null ? null : serverSessionId().value(), "team",
                team() == null ? null : team().value(), "auth_time",
                authTime() == null ? null : authTime().getEpochSecond(), "acr", acr(), "amr",
                amr().isEmpty() ? null : amr(), "actor", actor() == null ? null : actor().value(), "claims",
                fields.claims.isEmpty() ? null : fields.claims, "tokens", tokens().toWire(), "resources", resources.isEmpty() ? null : resources,
                "created_at", createdAt().getEpochSecond(), "last_used", lastUsed().getEpochSecond()));
    }

    /** The session of a record, or null. */
    public static ZitadelUserSession decode(String text, ZitadelClock clock) {
        try {
            Map<String, Object> wire = Json.object(text);
            Map<ZitadelResourceUrl, ZitadelTokenSet> tokens = new LinkedHashMap<>();
            Map<ZitadelResourceUrl, ZitadelProjectId> requested = new LinkedHashMap<>();
            Json.map(wire.get("resources")).forEach((name, value) -> {
                Map<String, Object> set = Json.map(value);
                ZitadelResourceUrl url = ZitadelResourceUrl.of(name);
                if (set.get("access_token") != null) {
                    tokens.put(url, ZitadelTokenSet.fromWire(set));
                }
                String project = Json.text(set.get("project"));
                requested.put(url, project == null ? null : ZitadelProjectId.of(project));
            });
            String team = Json.text(wire.get("team"));
            String actor = Json.text(wire.get("actor"));
            return builder().id((String) wire.get("id")).userId((String) wire.get("user_id"))
                    .serverSessionId(Json.text(wire.get("server_session_id")))
                    .team(team == null ? null : ZitadelTeamId.of(team))
                    .authTime(wire.get("auth_time") instanceof Number n && n.longValue() != 0
                            ? Instant.ofEpochSecond(n.longValue()) : null)
                    .acr(Json.text(wire.get("acr"))).amr(Json.texts(wire.get("amr")))
                    .actor(actor == null ? null : ZitadelUserId.of(actor)).claims(Json.map(wire.get("claims")))
                    .tokens(ZitadelTokenSet.fromWire(Json.map(wire.get("tokens")))).resourceTokens(tokens)
                    .requestedResources(requested)
                    .createdAt(Instant.ofEpochSecond(((Number) wire.get("created_at")).longValue()))
                    .lastUsed(Instant.ofEpochSecond(((Number) wire.get("last_used")).longValue())).clock(clock).build();
        } catch (RuntimeException e) {
            return null;
        }
    }

    @Override
    public String toString() {
        return "ZitadelUserSession[" + fields.userId + "]";
    }
}
