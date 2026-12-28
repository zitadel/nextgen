package com.zitadel.auth.auth;

import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.config.ZitadelSignInOptions;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.dialect.ZitadelDialect;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelTokenVerifier;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelTokenClient;
import com.zitadel.auth.grant.ZitadelTokenRenewer;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.guard.ZitadelGuardParts;
import com.zitadel.auth.guard.ZitadelGuards;
import com.zitadel.auth.guard.ZitadelLoginGuard;
import com.zitadel.auth.guard.ZitadelRedirect;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelTeamId;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.internal.KeyHandover;
import com.zitadel.auth.jose.ZitadelKeySet;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.login.ZitadelAttemptCookie;
import com.zitadel.auth.login.ZitadelLogin;
import com.zitadel.auth.login.ZitadelLoginStartOptions;
import com.zitadel.auth.logout.ZitadelLogout;
import com.zitadel.auth.logout.ZitadelLogoutReceiver;
import com.zitadel.auth.metadata.ZitadelDiscovery;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import com.zitadel.auth.middleware.ZitadelRouteHandler;
import com.zitadel.auth.middleware.ZitadelSessionMiddleware;
import com.zitadel.auth.permission.ZitadelAction;
import com.zitadel.auth.permission.ZitadelAnswer;
import com.zitadel.auth.permission.ZitadelDecider;
import com.zitadel.auth.permission.ZitadelObjectRef;
import com.zitadel.auth.permission.ZitadelPermissions;
import com.zitadel.auth.permission.ZitadelQuestion;
import com.zitadel.auth.permission.ZitadelRoleDecider;
import com.zitadel.auth.permission.ZitadelScopeDecider;
import com.zitadel.auth.permission.ZitadelSubject;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.proof.ZitadelDPoPSender;
import com.zitadel.auth.proof.ZitadelProofSender;
import com.zitadel.auth.proxy.ZitadelHostedProxy;
import com.zitadel.auth.resource.ZitadelLocalVerifier;
import com.zitadel.auth.resource.ZitadelProtectedResource;
import com.zitadel.auth.resource.ZitadelRemoteVerifier;
import com.zitadel.auth.resource.ZitadelTokenFormVerifier;
import com.zitadel.auth.session.ZitadelCookieSession;
import com.zitadel.auth.session.ZitadelHostedSession;
import com.zitadel.auth.session.ZitadelMe;
import com.zitadel.auth.session.ZitadelSessions;
import com.zitadel.auth.session.ZitadelStoredSession;
import com.zitadel.auth.session.ZitadelUserSession;
import com.zitadel.auth.session.ZitadelUserSessionSource;
import com.zitadel.auth.token.ZitadelTokenSource;
import com.zitadel.auth.token.ZitadelTokens;
import java.net.URI;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.function.Function;
import java.util.function.Supplier;

/** The whole library for one application. Making it does no network call. */
public final class ZitadelAuth {
    private final ZitadelAuthConfig config;
    private final ZitadelAuthOptions options;
    private final ZitadelServices services;
    private final ZitadelDialect dialect;
    private final ZitadelDiscovery discovery;
    private final ZitadelTokenClient tokenClient;
    private final ZitadelTokens tokens;
    private final ZitadelTokenVerifier tokenVerifier;
    private final ZitadelPermissions permissions;
    private final ZitadelGuards guards;
    private ZitadelSessions sessions;
    private ZitadelLogin login;
    private ZitadelLogout logout;
    private ZitadelUserSessionSource source;
    private ZitadelKeySet keySet;
    private String keySetUrl;

    public ZitadelAuth(ZitadelAuthConfig config) {
        this(config, ZitadelAuthOptions.none());
    }

    public ZitadelAuth(ZitadelAuthConfig settings, ZitadelAuthOptions given) {
        this.config = settings.check();
        this.options = given == null ? ZitadelAuthOptions.none() : given;
        checkMetadata(options.serverMetadata());
        ZitadelRouteHandler.checkReceivers(options.logoutReceivers() == null ? Map.of() : options.logoutReceivers());
        ZitadelParts parts = ZitadelParts.create(config, options);
        this.services = parts.services();
        this.dialect = parts.dialect();
        this.discovery = new ZitadelDiscovery(services);
        ZitadelProofSender proof = proofSender();
        ZitadelTokenClient client = new ZitadelTokenClient(this::metadata, parts.credential(), services,
                config.clientId() != null ? config.clientId()
                        : config.projectId() == null ? null
                        : com.zitadel.auth.identifier.ZitadelClientId.of(config.projectId().value()));
        this.tokenClient = proof instanceof ZitadelDPoPSender dpop ? client.withDpop(dpop) : client;
        ZitadelSealer sealer = config.secrets() == null ? null : new ZitadelSealer(config.secrets());
        ZitadelTokenRenewer renewer = sealer == null ? null : new ZitadelTokenRenewer(tokenClient, sealer, services);
        this.tokens = new ZitadelTokens(new ZitadelTokens.Settings(tokenClient, services,
                config.clientId() == null ? "" : config.clientId().value(), sealer, renewer,
                dialect instanceof ZitadelV4Dialect, config.issuer().value(), proof,
                this::resourceLoginUrl, projects -> dialect.scopes(null, null, projects)));
        ZitadelJwt jwt = new ZitadelJwt(options.algorithms(), services.clock(), config.leeway());
        this.tokenVerifier = options.tokenVerifier() != null ? options.tokenVerifier()
                : new ZitadelTokenFormVerifier(
                        new ZitadelLocalVerifier(this::keys, dialect, jwt, services.telemetry()),
                        new ZitadelRemoteVerifier(tokenClient, 0, dialect));
        List<ZitadelDecider> deciders = new ArrayList<>();
        if (options.decider() != null) {
            deciders.add(options.decider());
        }
        deciders.add(new ZitadelRoleDecider());
        deciders.add(new ZitadelScopeDecider());
        this.permissions = new ZitadelPermissions(deciders);
        ZitadelHostedSession hosted = hostedSource();
        if (hosted != null) {
            buildHosted(hosted, jwt);
        } else if (sealer != null) {
            buildWeb(sealer, renewer, jwt);
        }
        ZitadelGuardParts.Login start = login == null ? null : (request, returnTo, assurance) -> {
            ZitadelLogin.Started found = login.start(request,
                    ZitadelLoginStartOptions.builder().returnTo(returnTo).assurance(assurance).build());
            return new ZitadelRedirect(found.location(), found.cookies());
        };
        this.guards = new ZitadelGuards(new ZitadelGuardParts(sessions, dialect, start, tokenVerifier, permissions,
                services.clock(), config.leeway(), mfaValues(), hosted == null ? null : config.loginPath(),
                hosted == null ? null : config.signIn(), services.telemetry()));
    }

    private List<String> mfaValues() {
        return options.mfaAcrValues() == null ? List.of("mfa") : options.mfaAcrValues();
    }

    private ZitadelProofSender proofSender() {
        if (options.dpop() == null) {
            return options.proofSender();
        }
        if (options.proofSender() != null) {
            throw ZitadelAuthException.config("proofSender");
        }
        return new ZitadelDPoPSender(options.dpop(), services.clock());
    }

    private Function<String, List<ZitadelPublicKey>> keys() {
        if (options.signingKeys() != null) {
            return kid -> options.signingKeys();
        }
        String url;
        try {
            url = metadata().keysUrl();
        } catch (RuntimeException e) {
            // Without metadata the keys that there are stay in use.
            ZitadelKeySet current = currentKeys();
            if (current == null || e instanceof ZitadelAuthException refused
                    && refused.code() != ZitadelErrorCode.SERVER_UNAVAILABLE) {
                throw e;
            }
            return current::keys;
        }
        if (url == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
        }
        return keysAt(url)::keys;
    }

    private synchronized ZitadelKeySet currentKeys() {
        return keySet;
    }

    private synchronized ZitadelKeySet keysAt(String url) {
        if (keySet == null || !url.equals(keySetUrl)) {
            ZitadelKeySet made = new ZitadelKeySet(url, services);
            if (keySet != null) {
                KeyHandover.takeOver(keySet, made);
            }
            keySet = made;
            keySetUrl = url;
        }
        return keySet;
    }

    private URI resourceLoginUrl(ZitadelResourceUrl resource) {
        if (config.redirectUrl() == null || config.hosted()) {
            return null;
        }
        Params params = new Params();
        params.add("resource", resource.value());
        return URI.create(URI.create(config.redirectUrl()).resolve("login") + "?" + params);
    }

    private ZitadelHostedSession hostedSource() {
        ZitadelUserSessionSource found = options.sessionSource();
        if (found == null && config.hosted()) {
            found = new ZitadelHostedSession(config.projectId(), config.projectSecret(), services.http(),
                    services.clock());
        }
        if (!(found instanceof ZitadelHostedSession hosted)) {
            return null;
        }
        return hosted.forServer(config.issuer().value(),
                config.redirectUrl() != null && config.redirectUrl().startsWith("http:"),
                config.redirectUrl() == null, config.trustForwardedHeaders(), config.proxyTimeout());
    }

    private void buildHosted(ZitadelHostedSession hosted, ZitadelJwt jwt) {
        source = hosted;
        sessions = new ZitadelSessions(hosted, null, services.clock(), (team, origin) -> {
            String base = config.redirectUrl() != null ? config.redirectUrl()
                    : origin == null ? null : origin + "/";
            ZitadelSignInOptions signIn = config.signIn().withTeam(team == null ? null : team.value());
            String page = ZitadelLoginGuard.loginPageUrl(config.loginPath(), URI.create("http://app.invalid/"),
                    signIn);
            return base == null ? null : URI.create(base).resolve(page);
        }, services.locker(), services.timeout().toSeconds());
        logout = new ZitadelLogout(new ZitadelLogout.Parts(config, services, this::metadata, this::keys, jwt,
                sessions, null, tokenClient, null, null));
    }

    private void buildWeb(ZitadelSealer sealer, ZitadelTokenRenewer renewer, ZitadelJwt jwt) {
        boolean secure = config.redirectUrl().startsWith("https:");
        source = options.sessionSource() != null ? options.sessionSource()
                : new ZitadelCookieSession(sealer, config.lifetime(), services.clock(), secure);
        sessions = new ZitadelSessions(source, renewer, services.clock(), (team, origin) -> {
            String url = URI.create(config.redirectUrl()).resolve("login").toString();
            if (team != null) {
                url += "?team=" + Params.encode(team.value());
            }
            return URI.create(url);
        }, services.locker(), services.timeout().toSeconds());
        login = new ZitadelLogin(loginParts(sessions, new ZitadelAttemptCookie(sealer, services.clock(), secure), jwt));
        logout = new ZitadelLogout(new ZitadelLogout.Parts(config, services, this::metadata, this::keys, jwt,
                sessions, sealer, tokenClient,
                source instanceof ZitadelStoredSession stored ? stored.index() : null, null));
    }

    private ZitadelLogin.Parts loginParts(ZitadelSessions web, ZitadelAttemptCookie attempts, ZitadelJwt jwt) {
        return new ZitadelLogin.Parts(config, services, dialect, tokenClient, web, attempts, this::metadata,
                this::keys, jwt, options.authorizeSteps(), options.loginHooks(), mfaValues());
    }

    private void checkMetadata(ZitadelServerMetadata metadata) {
        if (metadata == null) {
            return;
        }
        if (!config.issuer().value().equals(metadata.issuer()) || metadata.tokenEndpoint() == null
                || !Urls.isSecure(metadata.tokenEndpoint())
                || (metadata.keysUrl() == null && options.signingKeys() == null)) {
            throw ZitadelAuthException.config("serverMetadata");
        }
    }

    public ZitadelAuthConfig config() { return config; }
    public ZitadelAuthOptions options() { return options; }
    public ZitadelServices services() { return services; }
    public ZitadelDialect dialect() { return dialect; }
    public ZitadelTokenClient tokenClient() { return tokenClient; }
    public ZitadelTokens tokens() { return tokens; }
    public ZitadelTokenVerifier tokenVerifier() { return tokenVerifier; }
    public ZitadelPermissions permissions() { return permissions; }
    public ZitadelGuards guards() { return guards; }

    public ZitadelServerMetadata metadata() {
        return options.serverMetadata() != null ? options.serverMetadata()
                : discovery.discover(config.issuer().value());
    }

    /** Fetches the metadata and the keys, to fail at start and not at the first request. */
    public void ready() {
        if (!config.hosted()) {
            metadata();
            keys().apply(null);
        }
    }

    public ZitadelSessions sessions() {
        return web(sessions);
    }

    public ZitadelLogout logout() {
        return web(logout);
    }

    public ZitadelLogin login() {
        return login != null ? login : new ZitadelLogin(loginParts(null, null,
                new ZitadelJwt(options.algorithms(), services.clock(), config.leeway())));
    }

    private <T> T web(T part) {
        if (part == null) {
            throw ZitadelAuthException.config("redirectUrl");
        }
        return part;
    }

    /** The reads of the signed-in user of the hosted mode, or null. */
    public ZitadelMe me(ZitadelUserSession session) {
        return sessions == null || sessions.hosted() == null ? null : sessions.hosted().me(session);
    }

    public ZitadelGuard defaultGuard() {
        return options.defaultGuard() != null ? options.defaultGuard() : guards.login();
    }

    public Supplier<ZitadelTokenSource> serviceTokenSource() {
        return tokens::service;
    }

    /** The login and logout routes and the hosted proxy. */
    public ZitadelRouteHandler routes() {
        ZitadelSessions web = sessions();
        Map<String, ZitadelLogoutReceiver> receivers = options.logoutReceivers();
        if (receivers == null) {
            receivers = source instanceof ZitadelStoredSession stored && stored.index() != null
                    ? Map.of("backchannel-logout", logout().backChannel()) : Map.of();
        }
        ZitadelHostedSession hosted = web.hosted();
        ZitadelHostedProxy proxy = hosted == null ? null : new ZitadelHostedProxy(hosted, config.issuer().value(),
                config.redirectUrl(), config.loginPath(), options.clientAddress());
        Function<ZitadelHttpRequest, String> host = hosted == null ? null : r -> Urls.host(hosted.origin(r));
        return new ZitadelRouteHandler(new ZitadelRouteHandler.Parts(config.redirectUrl(), host, login, logout(),
                receivers, proxy));
    }

    public ZitadelSessionMiddleware middleware() {
        return new ZitadelSessionMiddleware(sessions(), dialect);
    }

    public ZitadelProtectedResource resource(ZitadelResourceUrl address) {
        return resource(address, ZitadelProtectedResource.Options.none());
    }

    public ZitadelProtectedResource resource(ZitadelResourceUrl address, ZitadelProtectedResource.Options values) {
        return new ZitadelProtectedResource(address, config.issuer(), tokenVerifier, values, permissions);
    }

    /** Whether the caller has a role or a scope, or may do an action. {@link #decide} gives the whole answer. */
    public boolean can(ZitadelPrincipal principal, ZitadelSubject subject) {
        return decide(principal, subject).allowed();
    }

    public boolean can(ZitadelPrincipal principal, ZitadelSubject subject, ZitadelObjectRef object,
            ZitadelTeamId team) {
        return decide(principal, subject, object, team).allowed();
    }

    /** Asks one question about a role, a scope or an action. */
    public ZitadelAnswer decide(ZitadelPrincipal principal, ZitadelSubject subject) {
        return decide(principal, subject, null, null);
    }

    public ZitadelAnswer decide(ZitadelPrincipal principal, ZitadelSubject subject, ZitadelObjectRef object,
            ZitadelTeamId team) {
        return permissions.decide(List.of(new ZitadelQuestion(principal, subject, object, team))).get(0);
    }

    /** Whether the answer is yes for every object; true for no object. {@link #decideAll} gives each answer. */
    public boolean canAll(ZitadelPrincipal principal, ZitadelSubject subject, List<ZitadelObjectRef> objects) {
        return decideAll(principal, subject, objects).stream().allMatch(ZitadelAnswer::allowed);
    }

    /** Asks the same question for many objects. The answers keep their order. */
    public List<ZitadelAnswer> decideAll(ZitadelPrincipal principal, ZitadelSubject subject,
            List<ZitadelObjectRef> objects) {
        return permissions.decide(objects.stream()
                .map(o -> new ZitadelQuestion(principal, subject, o, null)).toList());
    }

    public boolean canAnswer(ZitadelAction action) {
        return permissions.canAnswer(action.kind());
    }
}
