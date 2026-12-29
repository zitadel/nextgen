package com.zitadel.auth.login;

import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.authorize.ZitadelAssuranceStep;
import com.zitadel.auth.authorize.ZitadelAuthorizeAnswer;
import com.zitadel.auth.authorize.ZitadelAuthorizeRequest;
import com.zitadel.auth.authorize.ZitadelAuthorizeStep;
import com.zitadel.auth.authorize.ZitadelIssuerStep;
import com.zitadel.auth.authorize.ZitadelPkceStep;
import com.zitadel.auth.authorize.ZitadelResourceStep;
import com.zitadel.auth.authorize.ZitadelStateStep;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.dialect.ZitadelDialect;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelCodeGrant;
import com.zitadel.auth.grant.ZitadelTokenClient;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.jose.ZitadelJwtExpectation;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.session.ZitadelSessions;
import com.zitadel.auth.session.ZitadelUserSession;
import com.zitadel.auth.telemetry.ZitadelAttributes;
import java.net.URI;
import java.time.Instant;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.function.Function;
import java.util.function.Supplier;

/** The OpenID Connect login with PKCE. */
public final class ZitadelLogin {
    /** What the login uses. {@code sessions}, {@code attempts}, {@code jwt}, the lists may be null. */
    public record Parts(ZitadelAuthConfig config, ZitadelServices services, ZitadelDialect dialect,
            ZitadelTokenClient tokenClient, ZitadelSessions sessions, ZitadelAttemptCookie attempts,
            Supplier<ZitadelServerMetadata> metadata, Supplier<Function<String, List<ZitadelPublicKey>>> keys,
            ZitadelJwt jwt, List<ZitadelAuthorizeStep> steps, List<ZitadelLoginHook> hooks,
            List<String> mfaAcrValues) {
    }

    /** The address to send the browser to and the attempt to remember. */
    public record Prepared(URI location, ZitadelLoginAttempt attempt) {
    }

    /** The result of an accepted answer. */
    public record Accepted(ZitadelTokenSet set, ZitadelUserSession session) {
    }

    /** A redirect to the server. */
    public record Started(String location, List<String> cookies) {
    }

    private static final List<String> RESERVED = List.of("state", "nonce", "code_challenge", "code_challenge_method",
            "client_id", "redirect_uri", "response_type", "scope", "request");

    private final Parts parts;

    public ZitadelLogin(Parts parts) {
        this.parts = parts;
    }

    public Started start(ZitadelHttpRequest request, ZitadelLoginStartOptions options) {
        ZitadelLoginStartOptions start = options == null ? ZitadelLoginStartOptions.none() : options;
        String redirectUrl = redirectUrl();
        web();
        Prepared prepared = parts.services().telemetry().observe(ZitadelAttributes.SPAN_LOGIN_START, Map.of(),
                attributes -> prepare(start, redirectUrl));
        List<ZitadelLoginAttempt> attempts = new ArrayList<>(
                request == null ? List.of() : parts.attempts().read(request));
        attempts.add(prepared.attempt());
        return new Started(prepared.location().toString(), List.of(parts.attempts().write(attempts)));
    }

    public Prepared prepare(ZitadelLoginStartOptions start, String redirectUrl) {
        ZitadelAuthConfig config = parts.config();
        ZitadelServerMetadata metadata = parts.metadata().get();
        if (metadata.authorizationEndpoint() == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
        }
        List<ZitadelResourceUrl> resources = start.resources() == null ? List.of() : start.resources();
        Map<ZitadelResourceUrl, ZitadelProjectId> projects = start.projects() == null ? Map.of() : start.projects();
        if (!resources.containsAll(projects.keySet())) {
            throw ZitadelAuthException.config("projects");
        }
        LinkedHashSet<String> scopes = new LinkedHashSet<>();
        scopes.add("openid");
        if (config.scopes() == null || config.scopes().isEmpty()) {
            scopes.add("offline_access");
        } else {
            config.scopes().forEach(s -> scopes.add(s.value()));
        }
        if (start.scopes() != null) {
            start.scopes().forEach(s -> scopes.add(s.value()));
        }
        parts.dialect().scopes(start.team(), start.idpHint(),
                resources.stream().map(projects::get).filter(java.util.Objects::nonNull).toList())
                .forEach(s -> scopes.add(s.value()));
        Params params = new Params();
        params.add("response_type", "code");
        params.add("client_id", config.requireClientId().value());
        params.add("redirect_uri", redirectUrl);
        params.add("scope", String.join(" ", scopes));
        if (start.loginHint() != null && !start.loginHint().isEmpty()) {
            params.set("login_hint", start.loginHint());
        }
        if (start.uiLocales() != null && !start.uiLocales().isEmpty()) {
            params.set("ui_locales", String.join(" ", start.uiLocales()));
        }
        if (start.prompt() != null) {
            params.set("prompt", start.prompt().wire());
        }
        ZitadelAuthorizeRequest request = new ZitadelAuthorizeRequest(params, null, null, null);
        for (ZitadelAuthorizeStep step : steps(start)) {
            request = step.prepare(request);
        }
        Params held = request.params();
        List<List<String>> kept = RESERVED.stream().map(held::all).toList();
        for (ZitadelAuthorizeStep step : extra()) {
            request = step.prepare(request);
        }
        Params sent = request.params();
        if (!RESERVED.stream().map(sent::all).toList().equals(kept)) {
            throw ZitadelAuthException.config("authorizeSteps");
        }
        String base = metadata.authorizationEndpoint();
        URI location = URI.create(base + (base.contains("?") ? "&" : "?") + sent);
        ZitadelLoginAttempt attempt = new ZitadelLoginAttempt(request.state(), request.nonce(), request.verifier(),
                ZitadelReturnTo.resolve(start.returnTo(), redirectUrl, fallback()),
                Math.floorDiv(parts.services().clock().now().toEpochMilli(), 1000),
                start.team() == null ? null : start.team().value(), start.assurance(),
                start.resources() == null ? null : resources.stream().map(ZitadelResourceUrl::value).toList(),
                List.of(String.valueOf(sent.get("scope")).split(" ")),
                start.projects() == null ? null : wire(projects));
        return new Prepared(location, attempt);
    }

    private static Map<String, String> wire(Map<ZitadelResourceUrl, ZitadelProjectId> projects) {
        Map<String, String> out = new LinkedHashMap<>();
        projects.forEach((k, v) -> out.put(k.value(), v.value()));
        return out;
    }

    public ZitadelLoginResult finish(ZitadelHttpRequest request) {
        return parts.services().telemetry().observe(ZitadelAttributes.SPAN_LOGIN_CALLBACK, Map.of(), attributes -> {
            String redirectUrl = redirectUrl();
            web();
            String raw = request.url().getRawQuery();
            Params params = Params.parse(raw == null ? "" : raw);
            List<ZitadelLoginAttempt> list = parts.attempts().read(request);
            ZitadelLoginAttempt attempt = list.stream()
                    .filter(a -> a.state() != null && a.state().equals(params.get("state"))).findFirst()
                    .orElseThrow(() -> new ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID));
            ZitadelUserSession session = accept(params, attempt, redirectUrl).session();
            List<String> cookies = new ArrayList<>(parts.sessions().save(session));
            cookies.add(parts.attempts().write(list.stream().filter(a -> a != attempt).toList()));
            return new ZitadelLoginResult(session, cookies,
                    ZitadelReturnTo.resolve(attempt.returnTo(), redirectUrl, fallback()));
        });
    }

    public Accepted accept(Params params, ZitadelLoginAttempt attempt, String redirectUrl) {
        ZitadelServerMetadata metadata = parts.metadata().get();
        ZitadelAuthorizeAnswer answer = new ZitadelAuthorizeAnswer(params, attempt.state(), attempt.nonce(),
                attempt.verifier(), metadata.issuer(), metadata.authorizationResponseIssParameterSupported());
        for (ZitadelAuthorizeStep step : steps(ZitadelLoginStartOptions.none())) {
            answer = step.accept(answer);
        }
        for (ZitadelAuthorizeStep step : extra()) {
            answer = step.accept(answer);
        }
        String refused = params.get("error");
        if (refused != null) {
            throw new ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED, null, null, null, refused,
                    params.get("error_description"), null);
        }
        String code = params.get("code");
        if (code == null || code.isEmpty()) {
            throw new ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID);
        }
        String once = "zitadel:attempt:" + Bytes.sha256Url(attempt.state());
        if (!parts.services().cache().addIfAbsent(once, ZitadelAttemptCookie.SECONDS)) {
            throw new ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID);
        }
        ZitadelTokenSet set;
        try {
            set = parts.tokenClient().request(new ZitadelCodeGrant(code, attempt.verifier(), redirectUrl,
                    attempt.resources() == null ? List.of()
                            : attempt.resources().stream().map(ZitadelResourceUrl::of).toList()));
        } catch (RuntimeException e) {
            try {
                parts.services().cache().put(once, "", 1);
            } catch (RuntimeException ignored) {
                // The attempt expires by itself.
            }
            throw e;
        }
        if (set.scopes().isEmpty() && attempt.scopes() != null) {
            set = new ZitadelTokenSet(set.accessToken(), set.expiresAt(), set.refreshToken(), set.idToken(),
                    attempt.scopes().stream().filter(s -> !s.isEmpty()).map(ZitadelScope::of).toList());
        }
        ZitadelUserSession session = session(set, attempt.nonce(), metadata);
        checkAsked(session, attempt);
        if (attempt.resources() != null && !attempt.resources().isEmpty()) {
            Map<ZitadelResourceUrl, ZitadelProjectId> requested = new LinkedHashMap<>();
            for (String one : attempt.resources()) {
                String project = attempt.projects() == null ? null : attempt.projects().get(one);
                requested.put(ZitadelResourceUrl.of(one), project == null ? null : ZitadelProjectId.of(project));
            }
            session = session.toBuilder().requestedResources(requested).build();
        }
        for (ZitadelLoginHook hook : parts.hooks() == null ? List.<ZitadelLoginHook>of() : parts.hooks()) {
            session = run(hook, session);
        }
        return new Accepted(set, session);
    }

    private static ZitadelUserSession run(ZitadelLoginHook hook, ZitadelUserSession session) {
        ZitadelUserSession next;
        try {
            next = hook.afterLogin(session);
        } catch (ZitadelAuthException e) {
            if (e.code() == ZitadelErrorCode.LOGIN_REFUSED) {
                throw e;
            }
            throw new ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED, e);
        } catch (RuntimeException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED, e);
        }
        if (next == null || !java.util.Objects.equals(next.userId(), session.userId())
                || !java.util.Objects.equals(next.serverSessionId(), session.serverSessionId())
                || next.tokens() != session.tokens()) {
            throw ZitadelAuthException.config("loginHooks");
        }
        return next;
    }

    private ZitadelUserSession session(ZitadelTokenSet set, String nonce, ZitadelServerMetadata metadata) {
        if (set.idToken() == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID);
        }
        ZitadelJwt jwt = parts.jwt() != null ? parts.jwt()
                : new ZitadelJwt(null, parts.services().clock(), parts.config().leeway());
        ZitadelClaims claims = jwt.verify(set.idToken().reveal(), parts.keys().get(),
                ZitadelJwtExpectation.of(metadata.issuer(), parts.config().requireClientId().value()));
        if (nonce == null || !nonce.equals(claims.values().get("nonce"))) {
            throw new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID);
        }
        Object azp = claims.values().get("azp");
        if (claims.values().containsKey("azp") && !parts.config().requireClientId().value().equals(azp)) {
            throw new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID);
        }
        ZitadelPrincipal principal = parts.dialect().principal(claims);
        Map<String, Object> kept = new LinkedHashMap<>(claims.values());
        List.of("nonce", "at_hash", "c_hash", "exp", "iat").forEach(kept::remove);
        Instant now = parts.services().clock().now();
        return ZitadelUserSession.builder()
                .id(ZitadelAuthorizeRequest.random(parts.services().random())).userId(principal.id().value())
                .serverSessionId(claims.values().get("sid") instanceof String sid ? sid : null)
                .team(principal.team()).authTime(principal.authTime()).acr(principal.acr()).amr(principal.amr())
                .actor(principal.actor()).claims(kept).tokens(set).createdAt(now).lastUsed(now)
                .clock(parts.services().clock()).build();
    }

    private List<String> mfaValues() {
        return parts.mfaAcrValues() == null ? List.of("mfa") : parts.mfaAcrValues();
    }

    private void checkAsked(ZitadelUserSession session, ZitadelLoginAttempt attempt) {
        if (attempt.team() != null
                && (session.team() == null || !session.team().value().equals(attempt.team()))) {
            throw new ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED);
        }
        ZitadelAssurance assurance = attempt.assurance();
        if (assurance != null && !assurance.met(session.acr(), session.amr(), session.authTime(),
                parts.services().clock().now(), parts.config().leeway(), mfaValues())) {
            throw new ZitadelAuthException(ZitadelErrorCode.ASSURANCE_REQUIRED);
        }
    }

    private List<ZitadelAuthorizeStep> steps(ZitadelLoginStartOptions start) {
        List<ZitadelAuthorizeStep> out = new ArrayList<>(List.of(new ZitadelStateStep(parts.services().random()),
                new ZitadelPkceStep(parts.services().random()), new ZitadelIssuerStep()));
        if (start.resources() != null && !start.resources().isEmpty()) {
            out.add(new ZitadelResourceStep(start.resources()));
        }
        if (start.assurance() != null) {
            out.add(new ZitadelAssuranceStep(start.assurance(), mfaValues()));
        }
        return out;
    }

    private List<ZitadelAuthorizeStep> extra() {
        return parts.steps() == null ? List.of() : parts.steps();
    }

    private String fallback() {
        return parts.config().defaultReturnTo() == null ? "/" : parts.config().defaultReturnTo();
    }

    private void web() {
        if (parts.sessions() == null || parts.attempts() == null) {
            throw ZitadelAuthException.config("secrets");
        }
    }

    private String redirectUrl() {
        if (parts.config().redirectUrl() == null) {
            throw ZitadelAuthException.config("redirectUrl");
        }
        return parts.config().redirectUrl();
    }
}
