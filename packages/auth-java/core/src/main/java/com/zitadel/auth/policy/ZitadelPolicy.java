package com.zitadel.auth.policy;

import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Predicate;

/** Who may use a tool, prompt or resource, written into its {@code _meta}. Members may be null. */
public record ZitadelPolicy(Boolean isPublic, List<String> scopes, List<String> roles,
        List<ZitadelPrincipalKind> callers, ZitadelTeamRule team, ZitadelLoginRule login, ZitadelProof proof,
        Boolean visibleToEveryone, List<ZitadelCoazEvaluation> coaz) {
    public static final String ACCESS_KEY = "com.zitadel/access";
    public static final String COAZ_KEY = "net.openid.authzen/coaz-mcp";

    private static final Predicate<Object> BOOL = v -> v instanceof Boolean;
    private static final Predicate<Object> NAMES = v -> v instanceof List<?> list
            && list.stream().allMatch(o -> o instanceof String s && !s.isEmpty());

    public static Builder builder() {
        return new Builder();
    }

    /** The builder of a rule. */
    public static final class Builder {
        private Boolean isPublic;
        private List<String> scopes;
        private List<String> roles;
        private List<ZitadelPrincipalKind> callers;
        private ZitadelTeamRule team;
        private ZitadelLoginRule login;
        private ZitadelProof proof;
        private Boolean visibleToEveryone;
        private List<ZitadelCoazEvaluation> coaz;

        public Builder isPublic(boolean v) { isPublic = v; return this; }
        public Builder scopes(String... v) { scopes = List.of(v); return this; }
        public Builder roles(String... v) { roles = List.of(v); return this; }
        public Builder callers(ZitadelPrincipalKind... v) { callers = List.of(v); return this; }
        public Builder team(ZitadelTeamRule v) { team = v; return this; }
        public Builder login(ZitadelLoginRule v) { login = v; return this; }
        public Builder proof(ZitadelProof v) { proof = v; return this; }
        public Builder visibleToEveryone(boolean v) { visibleToEveryone = v; return this; }
        public Builder coaz(ZitadelCoazEvaluation... v) { coaz = List.of(v); return this; }

        public ZitadelPolicy build() {
            return new ZitadelPolicy(isPublic, scopes, roles, callers, team, login, proof, visibleToEveryone, coaz);
        }

        /** The {@code _meta} of the rule. */
        public Map<String, Object> meta() {
            return build().toMeta();
        }
    }

    public static Map<String, Object> ofRoles(String... names) {
        return builder().roles(names).meta();
    }

    public static Map<String, Object> ofScopes(String... names) {
        return builder().scopes(names).meta();
    }

    /** The expression that reads an argument of the call. */
    public static String arg(String name) {
        return "$params.arguments." + name;
    }

    public static Map<String, Object> coazOf(String action, String resourceType, String id) {
        return builder().coaz(new ZitadelCoazEvaluation(action, new ZitadelCoazResource(resourceType, id), null))
                .meta();
    }

    /** What goes into {@code _meta}. A wrong rule is {@code config_invalid}. */
    public Map<String, Object> toMeta() {
        Map<String, Object> access = Json.of("public", isPublic, "scopes", scopes, "roles", roles, "callers",
                callers == null ? null : callers.stream().map(ZitadelPrincipalKind::wire).toList(), "team",
                team == null ? null : Json.of("required", team.required(), "argument", team.argument()), "login",
                login == null ? null
                        : Json.of("mfa", login.mfa(), "maxAgeSeconds", login.maxAgeSeconds(), "acr", login.acr()),
                "visibleToEveryone", visibleToEveryone, "proof", proof == null ? null : "dpop");
        Map<String, Object> meta = new LinkedHashMap<>();
        if (!access.isEmpty()) {
            parse(access);
            meta.put(ACCESS_KEY, access);
        }
        if (coaz != null && !coaz.isEmpty()) {
            Map<String, Object> caller = Map.of("type", "identity", "id", "$token.sub");
            List<Map<String, Object>> questions = new ArrayList<>();
            for (ZitadelCoazEvaluation one : coaz) {
                Map<String, Object> question = one.toMap();
                Coaz.check(question);
                questions.add(question);
            }
            if (questions.size() == 1) {
                Map<String, Object> one = new LinkedHashMap<>(questions.get(0));
                one.put("subject", caller);
                meta.put(COAZ_KEY, Map.of("evaluation", one));
            } else {
                meta.put(COAZ_KEY, Map.of("subject", caller, "evaluations", questions));
            }
        }
        return meta;
    }

    private static boolean shape(Object value, Map<String, Predicate<Object>> fields) {
        return value instanceof Map<?, ?> map && map.entrySet().stream()
                .allMatch(e -> fields.containsKey(e.getKey()) && fields.get(e.getKey()).test(e.getValue()));
    }

    private static final Map<String, Predicate<Object>> LOGIN = Map.of("mfa", BOOL, "maxAgeSeconds",
            v -> v instanceof Number n && n.doubleValue() == Math.rint(n.doubleValue()) && n.longValue() > 0, "acr",
            NAMES);
    private static final Map<String, Predicate<Object>> TEAM = Map.of("required", BOOL, "argument",
            v -> v instanceof String s && !s.isEmpty());
    private static final Map<String, Predicate<Object>> ACCESS = Map.of("public", BOOL, "scopes", NAMES, "roles",
            NAMES, "callers",
            v -> v instanceof List<?> l && !l.isEmpty()
                    && l.stream().allMatch(o -> "user".equals(o) || "service".equals(o)),
            "team", v -> shape(v, TEAM), "login", v -> shape(v, LOGIN), "visibleToEveryone", BOOL, "proof",
            "dpop"::equals);

    /** Reads an access rule of {@code _meta}; anything else is {@code config_invalid}. */
    public static ZitadelPolicy parse(Object value) {
        if (!shape(value, ACCESS) || (Boolean.TRUE.equals(((Map<?, ?>) value).get("public"))
                && ((Map<?, ?>) value).size() != 1)) {
            throw ZitadelAuthException.config("access");
        }
        Map<String, Object> map = Json.map(value);
        Map<String, Object> team = map.get("team") == null ? null : Json.map(map.get("team"));
        Map<String, Object> login = map.get("login") == null ? null : Json.map(map.get("login"));
        return new ZitadelPolicy((Boolean) map.get("public"),
                map.get("scopes") == null ? null : Json.texts(map.get("scopes")),
                map.get("roles") == null ? null : Json.texts(map.get("roles")),
                map.get("callers") == null ? null
                        : Json.texts(map.get("callers")).stream()
                                .map(c -> c.equals("user") ? ZitadelPrincipalKind.USER : ZitadelPrincipalKind.SERVICE)
                                .toList(),
                team == null ? null : new ZitadelTeamRule((Boolean) team.get("required"), (String) team.get("argument")),
                login == null ? null : new ZitadelLoginRule((Boolean) login.get("mfa"),
                        login.get("maxAgeSeconds") instanceof Number n ? n.longValue() : null,
                        login.get("acr") == null ? null : Json.texts(login.get("acr"))),
                map.get("proof") == null ? null : ZitadelProof.DPOP, (Boolean) map.get("visibleToEveryone"), null);
    }
}
