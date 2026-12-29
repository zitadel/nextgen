package com.zitadel.auth.client;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelParts;
import com.zitadel.auth.authorize.ZitadelAuthorizeAnswer;
import com.zitadel.auth.authorize.ZitadelAuthorizeRequest;
import com.zitadel.auth.authorize.ZitadelIssuerStep;
import com.zitadel.auth.authorize.ZitadelPkceStep;
import com.zitadel.auth.authorize.ZitadelStateStep;
import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelChallenge;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelCodeGrant;
import com.zitadel.auth.grant.ZitadelRefreshGrant;
import com.zitadel.auth.grant.ZitadelServiceGrant;
import com.zitadel.auth.grant.ZitadelTokenClient;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.identifier.ZitadelIssuer;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.internal.Warnings;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelServices;
import java.io.IOException;
import java.io.InputStream;
import java.net.URI;
import java.time.Duration;
import java.time.Instant;
import java.util.ArrayList;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.function.BiConsumer;
import java.util.function.Supplier;

/** Connects to protected MCP servers that are not known in advance. */
public final class ZitadelMcpClient {
    private static final long ATTEMPT_SECONDS = 600;
    private static final long RECORD_SECONDS = 30 * 86_400;
    // The scopes with a meaning of ZITADEL: the urn scopes of v4, the team and provider scopes of v5.
    private static final List<String> RESERVED = List.of("urn:zitadel:", "team:", "idp:");

    /** The options. All have a default. */
    public static final class Options {
        private List<ZitadelRegistration> registrations;
        private ZitadelTokenStore store;
        private String redirectUrl;
        private List<ZitadelScope> scopes = List.of();
        private List<ZitadelScope> serverScopes;
        private List<ZitadelIssuer> allowedIssuers;
        private int maxStepUps = 2;
        private Set<String> appClientServers = Set.of();

        /**
         * Tried in this order. Default: the client ID of the application at its own issuer, for the servers of
         * {@code appClientServers} only.
         */
        public Options registrations(ZitadelRegistration... value) { registrations = List.of(value); return this; }
        public Options store(ZitadelTokenStore value) { store = value; return this; }
        public Options redirectUrl(String value) { redirectUrl = value; return this; }
        /** Extra scopes of every login. */
        public Options scopes(List<ZitadelScope> value) { scopes = value; return this; }
        /** The only scopes accepted from a server. Default: every scope but the reserved ones. */
        public Options serverScopes(List<ZitadelScope> value) { serverScopes = value; return this; }
        /** Default: every https issuer with a public address. */
        public Options allowedIssuers(List<ZitadelIssuer> value) { allowedIssuers = value; return this; }
        /**
         * The origins of the MCP servers, such as {@code https://mcp.example.com}, that get the client ID and
         * credential of the application. {@code http} is accepted on the own machine only. Default: none. It does
         * not apply to {@code registrations}.
         */
        public Options appClientServers(String... value) {
            appClientServers = java.util.Arrays.stream(value).map(ZitadelMcpClient::serverOrigin)
                    .collect(java.util.stream.Collectors.toUnmodifiableSet());
            return this;
        }
        /** New logins after {@code insufficient_scope}. */
        public Options maxStepUps(int value) { maxStepUps = value; return this; }
    }

    /** What is stored for one owner and server, and for one login attempt. All libraries share this form. */
    private record Stored(String owner, String server, String issuer, String clientId, List<String> scopes,
            String verifier, String access, String refresh, Long expires, Long stepUps) {
        Map<String, Object> wire() {
            return Json.of("owner", owner, "server", server, "issuer", issuer, "clientId", clientId, "scopes", scopes,
                    "verifier", verifier, "access", access, "refresh", refresh, "expires", expires, "stepUps",
                    stepUps);
        }

        static Stored of(Map<String, Object> w) {
            return new Stored(Json.text(w.get("owner")), Json.text(w.get("server")), Json.text(w.get("issuer")),
                    Json.text(w.get("clientId")), Json.texts(w.get("scopes")), Json.text(w.get("verifier")),
                    Json.text(w.get("access")), Json.text(w.get("refresh")),
                    w.get("expires") instanceof Number n ? n.longValue() : null,
                    w.get("stepUps") instanceof Number s ? s.longValue() : null);
        }

        Stored with(List<String> nextScopes, String nextVerifier, Long nextStepUps) {
            return new Stored(owner, server, issuer, clientId, nextScopes, nextVerifier, access, refresh, expires,
                    nextStepUps);
        }
    }

    private record Discovered(ZitadelServerMetadata metadata, List<String> scopesSupported) {
    }

    private record Resource(String issuer, List<String> scopes) {
    }

    private record Client(String clientId, ZitadelTokenClient tokens) {
    }

    private final ZitadelAuth auth;
    private final Options options;
    private final ZitadelTokenStore store;
    private final String redirectUrl;
    private final List<ZitadelRegistration> registrations;
    private final ZitadelSealer sealer;
    private final ZitadelServices services;

    public ZitadelMcpClient(ZitadelAuth auth) {
        this(auth, new Options());
    }

    public ZitadelMcpClient(ZitadelAuth auth, Options options) {
        String redirect = options.redirectUrl != null ? options.redirectUrl : auth.config().redirectUrl();
        URI url = Urls.parse(redirect);
        if (url == null || url.getRawFragment() != null
                || (!"https".equals(url.getScheme()) && !Urls.isLoopback(url.getHost()))) {
            throw ZitadelAuthException.config("redirectUrl");
        }
        if (options.registrations != null && options.registrations.isEmpty()) {
            throw ZitadelAuthException.config("registrations");
        }
        if (options.store == null) {
            Warnings.warn(ZitadelAuthException.config("store"));
        }
        this.auth = auth;
        this.options = options;
        this.redirectUrl = redirect;
        // A store of the caller can outlive the process, and then its values could not be read again.
        if (options.store != null && !(options.store instanceof ZitadelMemoryTokenStore)
                && auth.config().secrets() == null) {
            throw ZitadelAuthException.config("secrets");
        }
        this.store = options.store != null ? options.store : new ZitadelMemoryTokenStore(auth.services().clock());
        if (options.registrations != null) {
            this.registrations = options.registrations;
        } else {
            if (auth.config().clientId() == null) {
                throw ZitadelAuthException.config("registrations");
            }
            this.registrations = List.of(new ZitadelFixedRegistration(auth.config().issuer(),
                    auth.config().clientId(), ZitadelParts.create(auth.config(), auth.options()).credential()));
        }
        // Without secrets the stored values are sealed with a key of this process.
        this.sealer = new ZitadelSealer(auth.config().secrets() != null ? auth.config().secrets()
                : List.of(ZitadelSecret.of(Bytes.base64Url(auth.services().random().bytes(32)))));
        ZitadelServices own = auth.services();
        this.services = new ZitadelServices(guarded(), own.clock(), own.random(), own.cache(), own.locker(),
                own.timeout(), own.telemetry());
    }

    /** The transport for addresses that a remote document named. */
    private ZitadelHttpClient guarded() {
        ZitadelHttpClient checked = new CheckedHttp();
        return new ZitadelHttpClient() {
            @Override
            public ZitadelHttpResponse send(ZitadelHttpRequest request, Duration timeout) throws IOException {
                Route route = route(request, checked);
                return route.http().send(route.request(), timeout);
            }

            @Override
            public ZitadelHttpResponse stream(ZitadelHttpRequest request, Duration timeout,
                    BiConsumer<ZitadelHttpResponse, InputStream> reader) throws IOException {
                Route route = route(request, checked);
                return route.http().stream(route.request(), timeout, reader);
            }
        };
    }

    private record Route(ZitadelHttpClient http, ZitadelHttpRequest request) {
    }

    private Route route(ZitadelHttpRequest request, ZitadelHttpClient checked) {
        URI url = request.url();
        String host = url.getHost() == null ? "" : url.getHost();
        if (allowedPrivate(host)) {
            return new Route(auth.services().http(), request);
        }
        String bare = host.replaceAll("^\\[|]$", "").toLowerCase(Locale.ROOT);
        boolean literal = bare.matches("[\\d.]+") || bare.contains(":");
        if (!"https".equalsIgnoreCase(url.getScheme()) || bare.isEmpty() || bare.equals("localhost")
                || (literal && PrivateAddresses.isPrivate(bare))) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
        }
        if (auth.options().http() == null) {
            return new Route(checked, request);
        }
        // A transport of the application connects on its own, so it gets the checked address.
        String address = CheckedHttp.publicAddress(bare).getHostAddress();
        return new Route(auth.services().http(), request.withPinnedAddress(address));
    }

    private boolean allowedPrivate(String host) {
        List<String> allowed = auth.options().allowedPrivateHosts();
        return allowed != null && allowed.contains(host);
    }

    /**
     * A transport that carries the token of the owner.
     *
     * @throws ZitadelAuthException {@code login_required} with the login address if the owner has to log in first
     */
    public ZitadelHttpClient connect(ZitadelResourceUrl server, String owner) {
        if (owner == null || owner.isEmpty()) {
            throw ZitadelAuthException.config("owner");
        }
        address(server.value());
        if (grant(server.value(), owner) == null) {
            login(server.value(), owner, probe(server.value()), null, null);
        }
        return carrying((http, request, timeout) -> call(http, server, owner, request, timeout));
    }

    /** A transport with a token without a user, from the client credentials grant. */
    public ZitadelHttpClient connectService(ZitadelResourceUrl server) {
        URI address = address(server.value());
        // The server and its login server are read now, so that a wrong address fails here.
        resource(server.value(), probe(server.value()));
        String[] held = new String[1];
        long[] until = new long[1];
        java.util.function.Function<String, String> token = rejected -> {
            synchronized (held) {
                long soon = services.clock().now().getEpochSecond() + 30;
                if (held[0] != null && !held[0].equals(rejected) && until[0] > soon) {
                    return held[0];
                }
                Resource found = resource(server.value(), null);
                List<ZitadelScope> scopes = new ArrayList<>(
                        fromServer(found.scopes()).stream().map(ZitadelScope::of).toList());
                scopes.addAll(options.scopes);
                ZitadelTokenSet set = tokenClient(found.issuer(), server.value()).tokens()
                        .request(new ZitadelServiceGrant(scopes, List.of(server)));
                held[0] = set.accessToken().reveal();
                until[0] = set.expiresAt() == null ? 0 : set.expiresAt().getEpochSecond();
                return held[0];
            }
        };
        return carrying((http, request, timeout) -> {
            covered(address, request.url());
            String first = token.apply(null);
            ZitadelHttpResponse response = send(http, request, first, timeout);
            ZitadelChallenge challenge = challenge(response);
            String error = challenge == null ? null : challenge.error();
            if (response.status() == 401 && "invalid_token".equals(error)) {
                return send(http, request, token.apply(first), timeout);
            }
            if ("insufficient_scope".equals(error) || "insufficient_user_authentication".equals(error)) {
                throw new ZitadelAuthException(ZitadelErrorCode.PERMISSION_MISSING);
            }
            return response;
        });
    }

    /** One call with the token, over a transport that reads the answer in full or as it comes. */
    private interface Exchange {
        ZitadelHttpResponse run(ZitadelHttpClient http, ZitadelHttpRequest request, Duration timeout) throws IOException;
    }

    private ZitadelHttpClient carrying(Exchange exchange) {
        return new ZitadelHttpClient() {
            @Override
            public ZitadelHttpResponse send(ZitadelHttpRequest request, Duration timeout) throws IOException {
                return exchange.run(services.http(), request, timeout);
            }

            @Override
            public ZitadelHttpResponse stream(ZitadelHttpRequest request, Duration timeout,
                    BiConsumer<ZitadelHttpResponse, InputStream> reader) throws IOException {
                ZitadelHttpClient streamed = (sent, limit) -> services.http().stream(sent, limit, reader);
                return exchange.run(streamed, request, timeout);
            }
        };
    }

    private ZitadelHttpResponse send(ZitadelHttpClient http, ZitadelHttpRequest request, String token, Duration timeout)
            throws IOException {
        return http.send(request.withHeader("authorization", "Bearer " + token), timeout);
    }

    private static ZitadelChallenge challenge(ZitadelHttpResponse response) {
        String header = response.header("www-authenticate");
        return header == null ? null : ZitadelChallenge.parse(header);
    }

    // The origin of an entry of appClientServers, which names nothing but a server.
    private static String serverOrigin(String entry) {
        URI url = Urls.parse(entry);
        boolean local = url != null && url.getHost() != null
                && Urls.isLoopback(url.getHost());
        if (url == null || url.getHost() == null
                || !("https".equalsIgnoreCase(url.getScheme()) || ("http".equalsIgnoreCase(url.getScheme()) && local))
                || !(url.getRawPath() == null || url.getRawPath().isEmpty() || url.getRawPath().equals("/"))
                || url.getRawUserInfo() != null || entry.matches("(?s).*[?#*].*")) {
            throw ZitadelAuthException.config("appClientServers");
        }
        return Urls.origin(url).toLowerCase(Locale.ROOT);
    }

    private URI address(String server) {
        URI address = Urls.parse(server);
        if (address == null || address.getRawFragment() != null
                || (!"https".equals(address.getScheme()) && !allowedPrivate(address.getHost()))) {
            throw ZitadelAuthException.config("server");
        }
        return address;
    }

    /** The token goes only to the server that it is for, and only under its address. */
    private static void covered(URI base, URI url) {
        URI target = Urls.parse(url.toString());
        String path = target == null ? "" : Urls.path(target.normalize());
        String under = Urls.path(base);
        if (target == null || !Urls.origin(target).equals(Urls.origin(base))
                || !path.equals(Urls.path(target)) || path.matches("(?i).*(%2f|%5c|%2e).*")
                || !(path.equals(under) || path.startsWith(under.replaceFirst("/$", "") + "/"))) {
            throw ZitadelAuthException.config("url");
        }
    }

    /** Completes a login from the request at the redirect address. */
    public ZitadelResourceUrl finish(ZitadelHttpRequest request, String owner) {
        Params params = Params.parse(request.url().getRawQuery() == null ? "" : request.url().getRawQuery());
        String state = params.get("state");
        Stored attempt = state == null || state.isEmpty() ? null : open(store.take(key("attempt", state)));
        // The owner check stops a login that an attacker started for a victim.
        if (attempt == null || attempt.verifier() == null || !attempt.owner().equals(owner)) {
            throw new ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID);
        }
        Discovered found = discover(attempt.issuer());
        ZitadelAuthorizeAnswer answer = new ZitadelAuthorizeAnswer(params, state, "", attempt.verifier(),
                attempt.issuer(), found.metadata().authorizationResponseIssParameterSupported());
        new ZitadelStateStep(services.random()).accept(answer);
        new ZitadelIssuerStep().accept(answer);
        String code = params.get("code");
        if (params.get("error") != null) {
            throw new ZitadelAuthException(ZitadelErrorCode.LOGIN_REFUSED);
        }
        if (code == null || code.isEmpty()) {
            throw new ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID);
        }
        ZitadelResourceUrl server = ZitadelResourceUrl.of(attempt.server());
        Client client = tokenClient(attempt.issuer(), attempt.server());
        // A code goes only to the client that asked for it.
        if (!client.clientId().equals(attempt.clientId())) {
            throw new ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID);
        }
        ZitadelTokenSet set = client.tokens()
                .request(new ZitadelCodeGrant(code, attempt.verifier(), redirectUrl, List.of(server)));
        // A renewal that runs now must not replace the new login.
        locked(attempt.server(), owner, () -> save(attempt.with(attempt.scopes(), null, attempt.stepUps()), set));
        return server;
    }

    private Map<String, Object> json(String url) {
        ZitadelHttpResponse response;
        try {
            response = services.http().send(ZitadelHttpRequest.get(url).withHeader("accept", "application/json"),
                    services.timeout());
        } catch (IOException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e);
        }
        if (!response.ok()) {
            return null;
        }
        if (response.body().length > ZitadelHttpClient.MAX_ANSWER) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
        }
        try {
            return Json.object(response.text());
        } catch (IllegalArgumentException e) {
            return null;
        }
    }

    private static URI named(String url) {
        URI uri = Urls.parse(url);
        if (uri == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
        }
        return uri;
    }

    private Discovered discover(String issuer) {
        URI uri = named(issuer);
        String origin = Urls.origin(uri);
        String path = Urls.path(uri).replaceFirst("/$", "");
        List<String> urls = new ArrayList<>(List.of(origin + "/.well-known/oauth-authorization-server" + path,
                origin + "/.well-known/openid-configuration" + path));
        if (!path.isEmpty()) {
            urls.add(origin + path + "/.well-known/openid-configuration");
        }
        for (String url : urls) {
            Map<String, Object> document = json(url);
            if (document != null) {
                if (!Json.texts(document.get("code_challenge_methods_supported")).contains("S256")) {
                    break;
                }
                return new Discovered(ZitadelServerMetadata.parse(document, issuer),
                        Json.texts(document.get("scopes_supported")));
            }
        }
        throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
    }

    private ZitadelRegisteredClient client(Discovered found, String server) {
        // The own client is only for a server that the developer listed.
        boolean applies = options.registrations != null || options.appClientServers
                .contains(Urls.origin(URI.create(server)).toLowerCase(Locale.ROOT));
        for (ZitadelRegistration registration : applies ? registrations : List.<ZitadelRegistration>of()) {
            ZitadelRegisteredClient client = registration.client(found.metadata());
            if (client != null) {
                return client;
            }
        }
        throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
    }

    private Client tokenClient(String issuer, String server) {
        Discovered found = discover(issuer);
        ZitadelRegisteredClient client = client(found, server);
        return new Client(client.clientId().value(), new ZitadelTokenClient(found::metadata, client.credential(),
                services, client.clientId()));
    }

    /** The challenge of a request without a token, or null. */
    private ZitadelChallenge probe(String server) {
        try {
            return challenge(services.http().send(ZitadelHttpRequest.get(server), services.timeout()));
        } catch (IOException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e);
        }
    }

    private static String withoutDefaultPort(String address) {
        return address.replaceFirst("^(https://[^/?#]*?):443(?=$|[/?#])", "$1")
                .replaceFirst("^(http://[^/?#]*?):80(?=$|[/?#])", "$1");
    }

    /** The login server and the scopes of the protected resource, RFC 9728. */
    private Resource resource(String server, ZitadelChallenge challenge) {
        URI uri = named(server);
        String origin = Urls.origin(uri);
        String path = Urls.path(uri);
        String known = origin + "/.well-known/oauth-protected-resource";
        List<String[]> lookups = challenge != null && challenge.resourceMetadata() != null
                ? List.<String[]>of(new String[] {challenge.resourceMetadata(), server})
                : List.of(new String[] {known + (path.equals("/") ? "" : path), server},
                        new String[] {known, origin});
        for (String[] lookup : lookups) {
            named(lookup[0]);
            Map<String, Object> document = json(lookup[0]);
            if (document == null) {
                continue;
            }
            if (!(document.get("resource") instanceof String resource)
                    || !withoutDefaultPort(resource).equals(withoutDefaultPort(lookup[1]))) {
                break;
            }
            String issuer = Json.texts(document.get("authorization_servers")).stream()
                    .filter(one -> options.allowedIssuers == null
                            || options.allowedIssuers.stream().anyMatch(a -> a.value().equals(one)))
                    .findFirst().orElseThrow(
                            () -> new ZitadelAuthException(ZitadelErrorCode.ISSUER_NOT_ALLOWED));
            return new Resource(issuer, Json.texts(document.get("scopes_supported")));
        }
        throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
    }

    /** The scopes that a remote server named, without the ones that it must not get. */
    private List<String> fromServer(List<String> scopes) {
        List<String> accepted = options.serverScopes == null ? null
                : options.serverScopes.stream().map(ZitadelScope::value).toList();
        return scopes.stream().flatMap(s -> java.util.Arrays.stream(s.split("\\s+"))).filter(scope -> !scope.isEmpty()
                && (accepted != null ? accepted.contains(scope)
                        : RESERVED.stream().noneMatch(start -> scope.toLowerCase(Locale.ROOT).startsWith(start))))
                .toList();
    }

    /** Records an attempt and throws {@code login_required} with the address of the login page. */
    private void login(String server, String owner, ZitadelChallenge challenge, List<String> earlier, Long stepUps) {
        Resource resource = resource(server, challenge);
        Discovered found = discover(resource.issuer());
        if (found.metadata().authorizationEndpoint() == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED);
        }
        String clientId = client(found, server).clientId().value();
        List<String> asked = challenge != null && challenge.scope() != null ? challenge.scope() : resource.scopes();
        Set<String> scopes = new LinkedHashSet<>();
        // Stored scopes are filtered too: an older grant can hold any.
        scopes.addAll(fromServer(earlier == null ? List.of() : earlier));
        scopes.addAll(fromServer(asked));
        options.scopes.forEach(s -> scopes.add(s.value()));
        if (found.scopesSupported().contains("offline_access")) {
            scopes.add("offline_access");
        }
        ZitadelAuthorizeRequest request = new ZitadelStateStep(services.random())
                .prepare(new ZitadelAuthorizeRequest(new Params(), null, null, null));
        request = new ZitadelPkceStep(services.random()).prepare(request);
        keep(owner, key("attempt", request.state()), new Stored(owner, server, resource.issuer(), clientId,
                List.copyOf(scopes), request.verifier(), null, null, null, stepUps), ATTEMPT_SECONDS);
        Map<String, String> values = new LinkedHashMap<>();
        values.put("state", request.state());
        values.put("code_challenge", request.params().get("code_challenge"));
        values.put("code_challenge_method", "S256");
        values.put("response_type", "code");
        values.put("client_id", clientId);
        values.put("redirect_uri", redirectUrl);
        values.put("resource", server);
        if (!scopes.isEmpty()) {
            values.put("scope", String.join(" ", scopes));
        }
        if (challenge != null && challenge.acrValues() != null && !challenge.acrValues().isEmpty()) {
            values.put("acr_values", String.join(" ", challenge.acrValues()));
        }
        if (challenge != null && challenge.maxAgeSeconds() != null) {
            values.put("max_age", String.valueOf(challenge.maxAgeSeconds()));
        }
        String endpoint = found.metadata().authorizationEndpoint();
        int mark = endpoint.indexOf('?');
        Params query = Params.parse(mark < 0 ? "" : endpoint.substring(mark + 1));
        values.forEach(query::set);
        throw ZitadelAuthException
                .loginRequired(URI.create((mark < 0 ? endpoint : endpoint.substring(0, mark)) + "?" + query), null);
    }

    private ZitadelHttpResponse call(ZitadelHttpClient http, ZitadelResourceUrl server, String owner,
            ZitadelHttpRequest request, Duration timeout) throws IOException {
        covered(named(server.value()), request.url());
        Stored grant = grant(server.value(), owner);
        if (grant == null) {
            login(server.value(), owner, null, null, null);
        }
        if (grant.expires() != null && grant.expires() <= services.clock().now().getEpochSecond() + 30) {
            grant = renew(server, owner, grant);
        }
        ZitadelHttpResponse response = send(http, request, grant.access(), timeout);
        ZitadelChallenge challenge = challenge(response);
        String error = challenge == null ? null : challenge.error();
        if (response.status() == 401 && "invalid_token".equals(error)) {
            return send(http, request, renew(server, owner, grant).access(), timeout);
        }
        if (response.status() == 403 && "insufficient_scope".equals(error)) {
            long stepUps = (grant.stepUps() == null ? 0 : grant.stepUps()) + 1;
            if (stepUps > options.maxStepUps) {
                throw new ZitadelAuthException(ZitadelErrorCode.PERMISSION_MISSING);
            }
            // Counted also when the user never finishes the new login.
            count(server.value(), owner, stepUps);
            login(server.value(), owner, challenge, grant.scopes(), stepUps);
        } else if (response.status() == 401 && "insufficient_user_authentication".equals(error)) {
            login(server.value(), owner, challenge, grant.scopes(), grant.stepUps());
        } else if (response.ok() && grant.stepUps() != null) {
            count(server.value(), owner, null);
        }
        return response;
    }

    /** One change at a time of the stored token of an owner and server. */
    private <T> T locked(String server, String owner, Supplier<T> work) {
        long seconds = Math.max(1, (services.timeout().toMillis() + 999) / 1000) * 2;
        return services.locker().withLock(key("token", owner, canonical(server)), seconds, seconds, work);
    }

    private void count(String server, String owner, Long stepUps) {
        locked(server, owner, () -> {
            Stored current = grant(server, owner);
            if (current != null) {
                put(current.with(current.scopes(), current.verifier(), stepUps));
            }
            return null;
        });
    }

    /** One renewal at a time for each owner and server. */
    private Stored renew(ZitadelResourceUrl server, String owner, Stored old) {
        Stored renewed = locked(server.value(), owner, () -> {
            Stored current = grant(server.value(), owner);
            if (current == null || !current.access().equals(old.access())) {
                return current;
            }
            if (current.refresh() == null) {
                return null;
            }
            try {
                Client client = tokenClient(current.issuer(), server.value());
                // A refresh token goes only to the client that got it.
                if (!client.clientId().equals(current.clientId())) {
                    return null;
                }
                return save(current, client.tokens().request(new ZitadelRefreshGrant(
                        ZitadelRefreshToken.of(current.refresh()), List.of(), List.of(server))));
            } catch (ZitadelAuthException e) {
                if (e.code() == ZitadelErrorCode.SERVER_REFUSED && e.serverError() != null) {
                    return null;
                }
                throw e;
            }
        });
        if (renewed == null) {
            login(server.value(), owner, null, old.scopes(), null);
        }
        return renewed;
    }

    /** The form of a server address in the keys of the store. */
    private static String canonical(String server) {
        URI url = named(server);
        return Urls.origin(url) + Urls.path(url).replaceFirst("/$", "")
                + (url.getRawQuery() == null ? "" : "?" + url.getRawQuery());
    }

    private static String key(String... parts) {
        return "zitadel:mcp:" + HexFormat.of().formatHex(Bytes.sha256(Bytes.utf8(String.join("\0", parts))));
    }

    private String seal(Stored value) {
        return sealer.seal("mcp-client", Json.write(value.wire()));
    }

    private Stored open(String sealed) {
        String plain = sealed == null ? null : sealer.open("mcp-client", sealed);
        return plain == null ? null : Stored.of(Json.object(plain));
    }

    private Stored grant(String server, String owner) {
        Stored found = open(store.get(key("token", owner, canonical(server))));
        return found == null || found.access() == null ? null : found;
    }

    private void put(Stored grant) {
        keep(grant.owner(), key("token", grant.owner(), canonical(grant.server())), grant, RECORD_SECONDS);
    }

    private void keep(String owner, String key, Stored record, long lifeSeconds) {
        if (store instanceof ZitadelMemoryTokenStore memory) {
            memory.put(owner, key, seal(record), lifeSeconds);
            return;
        }
        store.put(key, seal(record), lifeSeconds);
    }

    private Stored save(Stored record, ZitadelTokenSet tokens) {
        Instant expires = tokens.expiresAt() != null ? tokens.expiresAt() : services.clock().now().plusSeconds(3600);
        Stored grant = new Stored(record.owner(), record.server(), record.issuer(), record.clientId(), record.scopes(),
                record.verifier(), tokens.accessToken().reveal(),
                tokens.refreshToken() != null ? tokens.refreshToken().reveal() : record.refresh(),
                expires.getEpochSecond(), record.stepUps());
        put(grant);
        return grant;
    }
}
