package com.zitadel.auth.policy;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.authzen.ZitadelAuthZenDecider;
import com.zitadel.auth.authzen.ZitadelCelSubset;
import com.zitadel.auth.authzen.ZitadelCoazEvaluator;
import com.zitadel.auth.authzen.ZitadelEvaluation;
import com.zitadel.auth.authzen.ZitadelExpressionEvaluator;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.dialect.ZitadelExpectation;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.dialect.ZitadelTokenVerifier;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelChallenge;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.guard.ZitadelRefuse;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.internal.Warnings;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.proof.ZitadelDPoPChecker;
import com.zitadel.auth.proof.ZitadelProofChecker;
import com.zitadel.auth.resource.ZitadelBinding;
import com.zitadel.auth.resource.ZitadelResourceDocument;
import com.zitadel.auth.resource.ZitadelSentToken;
import com.zitadel.auth.telemetry.ZitadelAttributes;
import java.io.ByteArrayOutputStream;
import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HexFormat;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicLong;
import java.util.function.Function;
import java.util.function.Predicate;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Collectors;
import java.util.stream.Stream;

/**
 * Protects an MCP server over HTTP. It verifies the token, applies the rules of each tool, prompt and resource,
 * and filters the lists. Requests and answers are buffered.
 */
public final class ZitadelMcpEndpoint {
    /** The MCP server behind the endpoint. {@code principal} is null for an anonymous caller. */
    @FunctionalInterface
    public interface Handler {
        ZitadelHttpResponse handle(ZitadelHttpRequest request, ZitadelPrincipal principal);
    }

    /** An answer, and for a {@code GET} that opens one the event stream to put between server and client. */
    public record Opened(ZitadelHttpResponse response, Events events) {
    }

    /**
     * The event stream of a {@code GET}. Everything the server writes into it goes through {@link #filter}.
     * A stream that was opened without a token ends when its session gets an owner.
     */
    public final class Events implements AutoCloseable {
        private final ListFilter filter;
        private final ZitadelPrincipal principal;
        private final String key;
        private final ByteArrayOutputStream event = new ByteArrayOutputStream();
        private final Object endLock = new Object();
        private int lineStart;
        private boolean returned;
        private volatile boolean ended;
        private Runnable ending;

        private Events(ListFilter filter, ZitadelPrincipal principal, String key) {
            this.filter = filter;
            this.principal = principal;
            this.key = key;
        }

        /** What to send for what the server wrote: the events that are complete, filtered. */
        public synchronized byte[] filter(byte[] bytes) {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            for (byte one : bytes) {
                if (ended) {
                    break;
                }
                // A line ends with CR, LF or both.
                boolean second = returned && one == '\n';
                returned = one == '\r';
                if (second) {
                    continue;
                }
                if (one != '\r' && one != '\n') {
                    event.write(one);
                } else if (event.size() > lineStart) {
                    event.write('\n');
                    lineStart = event.size();
                } else if (event.size() > 0) {
                    out.writeBytes(filtered());
                }
            }
            return out.toByteArray();
        }

        /** What is left when the server ends the stream. */
        public synchronized byte[] rest() {
            return ended || event.size() == 0 ? new byte[0] : filtered();
        }

        private byte[] filtered() {
            String text = ListFilter.withoutMark(event.toString(StandardCharsets.UTF_8));
            event.reset();
            lineStart = 0;
            return Bytes.utf8(filter.event(text.replaceFirst("\n$", ""), null, principal, null) + "\n\n");
        }

        /** True once nothing more may be sent. */
        public boolean ended() {
            return ended;
        }

        /** {@code action} closes the stream of the server. It runs at once if the stream has ended already. */
        public void onEnd(Runnable action) {
            synchronized (endLock) {
                ending = action;
                if (!ended) {
                    return;
                }
            }
            action.run();
        }

        private void end() {
            Runnable action;
            synchronized (endLock) {
                ended = true;
                action = ending;
            }
            close();
            if (action != null) {
                action.run();
            }
        }

        /** Call it when the stream is closed. */
        @Override
        public void close() {
            if (key != null) {
                streams.computeIfPresent(key, (k, open) -> {
                    open.remove(this);
                    return open.isEmpty() ? null : open;
                });
            }
        }
    }

    /** The state of a URL question: answered, or the result to give back to the client. */
    public record Asked(boolean answered, Map<String, Object> result) {
    }

    private static final String EXPOSED = "Mcp-Session-Id, WWW-Authenticate, DPoP-Nonce";
    private static final String ALLOWED = "Authorization, Content-Type, Accept, DPoP, Last-Event-ID, Mcp-Session-Id, "
            + "Mcp-Protocol-Version, Mcp-Method, Mcp-Name";
    private static final Pattern PARAMETER_HEADER = Pattern.compile("(?i)^mcp-param-[!#$%&'*+.^_`|~0-9a-z-]+$");
    private static final long SESSION_SECONDS = 24 * 60 * 60;
    private static final int MAX_ANONYMOUS = 1000;
    private static final long IDLE_SECONDS = 30 * 60;
    private static final int MAX_SESSION_RULES = 100;
    private static final String MODERN = "2026-07-28";

    /** The options of an endpoint. */
    public static final class Options {
        private ZitadelResourceUrl resourceUrl;
        private String metadataUrl;
        private ZitadelTokenVerifier verifier;
        private List<ZitadelAudience> audiences;
        private List<ZitadelScope> scopes;
        private List<ZitadelPrincipalKind> callers;
        private Integer bodyLimit;
        private List<String> hosts;
        private List<String> origins;
        private List<String> consentOrigins = List.of();
        private Boolean anonymousListing;
        private boolean visibleToEveryone;
        private boolean rulesPerRequest;
        private List<String> mfaAcrValues;
        private List<ZitadelProofChecker> proofs;
        private ZitadelCoazEvaluator decider;
        private String authzen;
        private ZitadelExpressionEvaluator expressionEvaluator;
        private final List<Function<String, Predicate<String>>> resourceTemplates = new ArrayList<>();

        private Options() {
        }

        public Options metadataUrl(String v) { metadataUrl = v; return this; }
        public Options verifier(ZitadelTokenVerifier v) { verifier = v; return this; }
        public Options audiences(List<ZitadelAudience> v) { audiences = v; return this; }
        public Options scopes(List<ZitadelScope> v) { scopes = v; return this; }
        public Options callers(ZitadelPrincipalKind... v) { callers = List.of(v); return this; }
        public Options bodyLimit(int v) { bodyLimit = v; return this; }
        public Options hosts(String... v) { hosts = List.of(v); return this; }
        public Options origins(String... v) { origins = List.of(v); return this; }
        /** Other https origins that a consent link may point to, besides the login server's. */
        public Options consentOrigins(String... v) { consentOrigins = List.of(v); return this; }
        public Options anonymousListing(boolean v) { anonymousListing = v; return this; }
        public Options visibleToEveryone(boolean v) { visibleToEveryone = v; return this; }
        public Options rulesPerRequest(boolean v) { rulesPerRequest = v; return this; }
        public Options mfaAcrValues(List<String> v) { mfaAcrValues = v; return this; }
        public Options proofs(ZitadelProofChecker... v) { proofs = List.of(v); return this; }
        public Options decider(ZitadelCoazEvaluator v) { decider = v; return this; }
        public Options authzen(String v) { authzen = v; return this; }
        public Options expressionEvaluator(ZitadelExpressionEvaluator v) { expressionEvaluator = v; return this; }

        /**
         * Adds the matcher the server routes a resource template with. An address that it, or the built-in
         * matcher, takes is under the rules of the template.
         */
        public Options resourceTemplates(Function<String, Predicate<String>> v) {
            resourceTemplates.add(v);
            return this;
        }
    }

    public static Options options(ZitadelResourceUrl resourceUrl) {
        Options options = new Options();
        options.resourceUrl = resourceUrl;
        return options;
    }

    private static final class Anonymous {
        final String session;
        final long order;
        volatile long seen;

        Anonymous(String session, long order, long seen) {
            this.session = session;
            this.order = order;
            this.seen = seen;
        }
    }

    private final ZitadelAuth auth;
    private final Handler handler;
    private final Options options;
    private final URI resource;
    private final String metadataUrl;
    private final int bodyLimit;
    private final Set<String> hosts;
    private final Set<String> origins;
    private final List<ZitadelPrincipalKind> callers;
    private final List<ZitadelProofChecker> proofs;
    private final ZitadelCoazEvaluator decider;
    private final UrlQuestions questions;
    private final Map<String, Anonymous> anonymous = new ConcurrentHashMap<>();
    private final AtomicLong anonymousOrder = new AtomicLong();
    private final Map<String, ListFilter.Rules> sessionRules = new LinkedHashMap<>();
    // The streams that were opened without a token, by session.
    private final Map<String, Set<Events>> streams = new ConcurrentHashMap<>();
    private volatile ListFilter.Rules cachedRules;
    // The attributes of the span of the request that this thread answers.
    private final ThreadLocal<Map<String, Object>> span = new ThreadLocal<>();
    private long relisted = Long.MIN_VALUE / 2;

    public ZitadelMcpEndpoint(ZitadelAuth auth, Handler handler, Options options) {
        URI url = Urls.parse(options.resourceUrl.value());
        boolean local = url != null && Urls.isLoopback(url.getHost());
        if (url == null || (!"https".equals(url.getScheme()) && !local)) {
            throw ZitadelAuthException.config("resourceUrl");
        }
        String metadata = options.metadataUrl != null ? options.metadataUrl
                : new ZitadelResourceDocument(options.resourceUrl, List.of(), null, null).url();
        URI parsedMetadata = Urls.parse(metadata);
        if (parsedMetadata == null || parsedMetadata.getHost() == null
                || !Urls.origin(parsedMetadata).equals(Urls.origin(url))) {
            throw ZitadelAuthException.config("metadataUrl");
        }
        int limit = options.bodyLimit == null ? 1 << 20 : options.bodyLimit;
        if (limit < 64 << 10 || limit > 16 << 20) {
            throw ZitadelAuthException.config("bodyLimit");
        }
        if (options.callers != null && options.callers.isEmpty()) {
            throw ZitadelAuthException.config("callers");
        }
        this.proofs = options.proofs == null ? List.of() : options.proofs;
        ZitadelDPoPChecker dpop = ZitadelBinding.dpop(proofs);
        if (dpop != null && !dpop.allowBearer() && !Boolean.FALSE.equals(options.anonymousListing)) {
            throw ZitadelAuthException.config("anonymousListing");
        }
        Set<String> allowed = new LinkedHashSet<>(List.of(Urls.origin(url)));
        for (String one : options.origins == null ? List.<String>of() : options.origins) {
            URI origin = Urls.parse(one);
            if (origin == null || origin.getHost() == null) {
                throw ZitadelAuthException.config("origins");
            }
            allowed.add(Urls.origin(origin));
        }
        Set<String> consent = new LinkedHashSet<>();
        for (String one : options.consentOrigins) {
            String canonical = UrlQuestions.settingOrigin(one);
            if (canonical == null) {
                throw ZitadelAuthException.config("consentOrigins");
            }
            consent.add(canonical);
        }
        if (options.audiences != null && options.audiences.stream()
                .anyMatch(a -> !a.value().equals(options.resourceUrl.value()))) {
            // Every token for a shared audience works at each server that accepts it.
            Warnings.warn(ZitadelAuthException.config("audiences"));
        }
        ZitadelCoazEvaluator coaz = options.decider;
        if (options.authzen != null) {
            if (options.decider != null) {
                throw ZitadelAuthException.config("decider");
            }
            if (options.authzen.isEmpty()) {
                throw ZitadelAuthException.config("authzen");
            }
            coaz = new ZitadelAuthZenDecider(new ZitadelAuthZenDecider.Source(auth.config().issuer().value(),
                    auth.services().http(), auth.services().timeout(), auth.serviceTokenSource()),
                    new ZitadelAuthZenDecider.Options(options.authzen, null, null, null, null));
        }
        this.auth = auth;
        this.handler = handler;
        this.options = options;
        this.resource = url;
        this.metadataUrl = metadata;
        this.bodyLimit = limit;
        this.origins = allowed;
        this.decider = coaz;
        this.hosts = (options.hosts != null ? options.hosts : List.of(Urls.host(url))).stream().map(this::hostOf)
                .collect(Collectors.toSet());
        this.callers = options.callers != null ? options.callers : List.of(ZitadelPrincipalKind.USER);
        this.questions = new UrlQuestions(auth, options.resourceUrl.value(), consent);
    }

    public Function<ZitadelHttpRequest, ZitadelHttpResponse> serverCard(ZitadelServerCard card) {
        return card.serve(options.resourceUrl.value());
    }

    /** {@code cards} may be null: the card of this server. */
    public Function<ZitadelHttpRequest, ZitadelHttpResponse> aiCatalog(List<URI> cards) {
        return ZitadelServerCard.catalog(cards != null ? cards
                : List.of(URI.create(options.resourceUrl.value().replaceFirst("/$", "") + "/server-card")));
    }

    /** Sends the user to a page of this server. Call it from a tool. */
    public Asked askUrl(ZitadelPrincipal principal, String tool, Map<String, Object> arguments, boolean opensLinks,
            ZitadelUrlQuestion question) {
        return questions.ask(principal, tool, arguments, opensLinks, question);
    }

    /** Offers the consent link of a {@code consent_required} refusal. The library never fetches the link. */
    public Asked askConsent(ZitadelPrincipal principal, String tool, Map<String, Object> arguments, boolean opensLinks,
            ZitadelAuthException error) {
        return questions.askConsent(principal, tool, arguments, opensLinks, error);
    }

    /** Call it on the page of a question. */
    public ZitadelUrlAnswer urlAnswer(ZitadelHttpRequest request) {
        return questions.answer(request);
    }

    /** The protected resource metadata. */
    public ZitadelHttpResponse metadata() {
        return new ZitadelResourceDocument(options.resourceUrl, List.of(auth.config().issuer().value()),
                scopes().stream().map(ZitadelScope::of).toList(), proofs).toResponse();
    }

    private List<String> scopes() {
        Set<String> scopes = new LinkedHashSet<>();
        if (options.scopes != null) {
            options.scopes.forEach(s -> scopes.add(s.value()));
        }
        try {
            ListFilter.Rules rules = load(null, null);
            Stream.of(rules.tools(), rules.prompts(), rules.resources()).flatMap(List::stream).forEach(entry -> scopes
                    .addAll(Json.texts(Json.map(Json.map(entry.meta()).get(ZitadelPolicy.ACCESS_KEY)).get("scopes"))));
        } catch (RuntimeException e) {
            // The metadata is served also when the server cannot be listed.
        }
        return new ArrayList<>(scopes);
    }

    private ZitadelHttpResponse withScopes(ZitadelHttpResponse response) {
        String challenge = response.header("www-authenticate");
        if (response.status() != 401 || challenge == null || challenge.contains("scope=\"")) {
            return response;
        }
        List<String> scopes = scopes();
        if (scopes.isEmpty()) {
            return response;
        }
        Map<String, List<String>> headers = new LinkedHashMap<>(response.headers());
        headers.replaceAll((name, values) -> !name.equalsIgnoreCase("www-authenticate") ? values
                : values.stream().map(v -> v.replace("resource_metadata=",
                        "scope=\"" + String.join(" ", scopes) + "\", resource_metadata=")).toList());
        return new ZitadelHttpResponse(response.status(), headers, response.body());
    }

    /** Answers one request of the MCP server. */
    public ZitadelHttpResponse handle(ZitadelHttpRequest request) {
        Opened opened = open(request);
        if (opened.events() != null) {
            opened.events().close();
        }
        return opened.response();
    }

    /** Like {@link #handle}, for a server that answers a {@code GET} with a stream that stays open. */
    public Opened open(ZitadelHttpRequest request) {
        Events[] events = new Events[1];
        return new Opened(answer(request, events), events[0]);
    }

    private ZitadelHttpResponse answer(ZitadelHttpRequest request, Events[] events) {
        ZitadelHttpResponse response = withScopes(observed(request, events));
        String origin = request.header("origin");
        if (origin == null || !allowsOrigin(origin)
                || Urls.path(request.url()).equals(Urls.path(URI.create(metadataUrl)))) {
            return response;
        }
        return response.withHeader("access-control-allow-origin", origin)
                .withHeader("access-control-expose-headers", EXPOSED).addHeader("vary", "Origin");
    }

    private ZitadelHttpResponse observed(ZitadelHttpRequest request, Events[] events) {
        return auth.services().telemetry().observe(ZitadelAttributes.SPAN_MCP_CALL, new LinkedHashMap<>(),
                attributes -> {
                    span.set(attributes);
                    try {
                        ZitadelHttpResponse response = serve(request, events);
                        if (response.status() >= 400) {
                            attributes.putIfAbsent(ZitadelAttributes.ERROR_CODE,
                                    (response.status() >= 500 ? ZitadelErrorCode.SERVER_UNAVAILABLE
                                            : ZitadelErrorCode.TOKEN_INVALID).wire());
                        }
                        return response;
                    } finally {
                        span.remove();
                    }
                });
    }

    private boolean allowsOrigin(String header) {
        if (!header.matches("(?i)^[a-z][a-z0-9+.-]*://[^/?#@\\\\]+$")) {
            return false;
        }
        URI origin = Urls.parse(header);
        return origin != null && origin.getHost() != null && origins.contains(Urls.origin(origin));
    }

    private String hostOf(String host) {
        String port = "https".equals(resource.getScheme()) ? ":443" : ":80";
        String lower = host.toLowerCase(Locale.ROOT);
        return lower.endsWith(port) ? lower.substring(0, lower.length() - port.length()) : lower;
    }

    private ZitadelHttpResponse serve(ZitadelHttpRequest request, Events[] events) {
        if (request.method().equals("GET")
                && Urls.path(request.url()).equals(Urls.path(URI.create(metadataUrl)))) {
            return metadata();
        }
        String host = request.header("host") != null ? request.header("host") : Urls.host(request.url());
        if (!hosts.contains(hostOf(host))) {
            return ZitadelHttpResponse.of(421);
        }
        String origin = request.header("origin");
        if (origin != null && !allowsOrigin(origin)) {
            return ZitadelHttpResponse.of(403);
        }
        if (origin != null && request.method().equals("OPTIONS")
                && request.header("access-control-request-method") != null) {
            return preflight(request);
        }
        Object parsed = null;
        if (request.method().equals("POST")) {
            if (request.body().length > bodyLimit) {
                return ZitadelHttpResponse.of(413);
            }
            try {
                parsed = Message.parseStrict(Bytes.strictUtf8(request.body()));
            } catch (IllegalArgumentException e) {
                return ZitadelHttpResponse.of(400);
            }
        }
        Map<String, String> added = new LinkedHashMap<>();
        ZitadelHttpResponse response = admit(request, parsed, added, events);
        for (var header : added.entrySet()) {
            response = response.addHeader(header.getKey(), header.getValue());
        }
        return response;
    }

    private static ZitadelHttpResponse preflight(ZitadelHttpRequest request) {
        String asked = request.header("access-control-request-headers");
        StringBuilder headers = new StringBuilder(ALLOWED);
        for (String name : (asked == null ? "" : asked).split(",")) {
            if (PARAMETER_HEADER.matcher(name.strip()).matches()) {
                headers.append(", ").append(name.strip());
            }
        }
        return ZitadelHttpResponse.of(204).withHeader("access-control-allow-methods", "GET, POST, DELETE")
                .withHeader("access-control-allow-headers", headers.toString())
                .withHeader("access-control-max-age", "600");
    }

    private ZitadelHttpResponse admit(ZitadelHttpRequest request, Object parsed, Map<String, String> added,
            Events[] events) {
        ZitadelSentToken sent = ZitadelSentToken.read(request);
        String scheme = sent.scheme();
        String token = sent.token();
        if (sent.invalid()) {
            return refuse(400, ZitadelErrorCode.TOKEN_INVALID, "invalid_request", null, scheme, false);
        }
        ZitadelPrincipal principal = null;
        if (token != null) {
            try {
                principal = verify(token);
            } catch (ZitadelAuthException e) {
                return e.temporary() ? unavailable(e.code())
                        : refuse(401, e.code(), "invalid_token", null, scheme, false);
            }
            ZitadelHttpResponse refused = checkProofs(request, scheme, principal, added);
            if (refused != null) {
                return refused;
            }
        } else if (request.header("authorization") != null && !request.header("authorization").isEmpty()) {
            return refuse(401, ZitadelErrorCode.LOGIN_REQUIRED);
        }
        String session = request.header("mcp-session-id");
        String version = request.header("mcp-protocol-version");
        Map<String, String> context = null;
        ZitadelHttpRequest forwarded = request;
        boolean listingAnonymously = !Boolean.FALSE.equals(options.anonymousListing);
        if (request.method().equals("POST")) {
            if (parsed instanceof List<?>) {
                return ZitadelHttpResponse.of(400);
            }
            Map<String, Object> message = Coaz.object(parsed);
            Map<String, Object> params = Coaz.object(message.get("params"));
            if (message.get("method") instanceof String method) {
                span.get().put(ZitadelAttributes.MCP_METHOD, method);
            }
            if (Message.LISTINGS.containsKey(String.valueOf(message.get("method"))) && params.containsKey("cursor")) {
                Map<String, Object> rest = new LinkedHashMap<>(params);
                rest.remove("cursor");
                Map<String, Object> copy = new LinkedHashMap<>(message);
                copy.put("params", rest);
                message = copy;
                parsed = copy;
                forwarded = forwarded.withBody(Json.write(copy));
            }
            ZitadelHttpResponse stranger = session == null ? null : checkSession(session, principal);
            if (session != null && stranger == null) {
                context = context(session, version);
            }
            List<Map<String, Object>> targets = subscribed(message);
            if (targets == null) {
                return ZitadelHttpResponse.of(400);
            }
            record Decision(Map<String, Object> message, List<Object> mappings) {
            }
            List<Decision> decisions = new ArrayList<>();
            for (Map<String, Object> target : targets) {
                List<Object> mappings = new ArrayList<>();
                ZitadelHttpResponse refused = check(target, principal, token, mappings, context, scheme);
                if (refused != null) {
                    return refused.status() == 503 && stranger != null ? stranger : refused;
                }
                asServed(target).forEach(served -> decisions.add(new Decision(served, mappings)));
            }
            if (stranger != null) {
                return stranger;
            }
            for (Decision decision : decisions) {
                ZitadelHttpResponse refused = principal == null ? null
                        : decide(principal, decision.message(), decision.mappings());
                if (refused != null) {
                    return refused;
                }
            }
        } else if (principal == null && !(listingAnonymously
                && (request.method().equals("GET") || request.method().equals("DELETE")))) {
            return refuse(401, ZitadelErrorCode.LOGIN_REQUIRED);
        } else {
            ZitadelHttpResponse refused = principal == null ? null : checkCaller(principal, scheme, false);
            if (refused != null) {
                return refused;
            }
            refused = session == null ? null : checkSession(session, principal);
            if (refused != null) {
                return refused;
            }
            context = session == null ? null : context(session, version);
        }
        if (scheme.equals("dpop")) {
            forwarded = forwarded.withHeader("authorization", "Bearer " + token);
        }
        ZitadelHttpResponse answer = handler.handle(forwarded, principal);
        if (request.method().equals("DELETE") && session != null && answer.ok()) {
            anonymous.remove(sessionKey(session));
        }
        String made = answer.header("mcp-session-id");
        if (made != null && !made.equals(session)) {
            ZitadelHttpResponse refused = bindSession(made, principal);
            if (refused != null) {
                return refused;
            }
        }
        if (request.method().equals("GET") && answer.ok()) {
            events[0] = events(token, context, principal, session);
        }
        Map<String, Object> message = Coaz.object(parsed);
        Message.Listing listing = Message.LISTINGS.get(String.valueOf(message.get("method")));
        return filter(token, context).filtered(answer, listing, principal, message.get("id"));
    }

    private Events events(String token, Map<String, String> context, ZitadelPrincipal principal, String session) {
        String key = principal == null && session != null ? sessionKey(session) : null;
        Events events = new Events(filter(token, context), principal, key);
        if (key != null) {
            streams.compute(key, (k, open) -> {
                Set<Events> all = open != null ? open : ConcurrentHashMap.newKeySet();
                all.add(events);
                return all;
            });
            // A claim may have come between the check of the session and here.
            try {
                if (!"anonymous".equals(auth.services().cache().get(key))) {
                    events.end();
                }
            } catch (RuntimeException e) {
                Warnings.warn(e);
                events.end();
            }
        }
        return events;
    }

    private void endStreams(String key) {
        List.copyOf(streams.getOrDefault(key, Set.of())).forEach(Events::end);
    }

    private static Map<String, String> context(String session, String version) {
        Map<String, String> out = new LinkedHashMap<>();
        out.put("mcp-session-id", session);
        if (version != null) {
            out.put("mcp-protocol-version", version);
        }
        return out;
    }

    private ListFilter filter(String token, Map<String, String> context) {
        return new ListFilter(new ListFilter.Source() {
            @Override
            public ZitadelCoazEvaluator coaz() {
                return decider;
            }

            @Override
            public boolean visibleToEveryone() {
                return options.visibleToEveryone;
            }

            @Override
            public void changed() {
                cachedRules = null;
                synchronized (sessionRules) {
                    sessionRules.clear();
                }
            }

            @Override
            public ListFilter.Rules load() {
                return ZitadelMcpEndpoint.this.load(token, context);
            }

            @Override
            public Map<String, Object> call(String method, Map<String, Object> params) {
                return ZitadelMcpEndpoint.this.call(method, params, token, context);
            }

            @Override
            public boolean mayCall(Object meta, ZitadelPrincipal principal, String list) {
                return ZitadelMcpEndpoint.this.mayCall(meta, principal, list);
            }

            @Override
            public List<ZitadelEvaluation> questions(ZitadelPrincipal principal, Map<String, Object> message,
                    List<Object> mappings) {
                return questionsOf(principal, message, mappings);
            }
        });
    }

    private static String sessionKey(String session) {
        return "zitadel:mcp:session:" + HexFormat.of().formatHex(Bytes.sha256(Bytes.utf8(session)));
    }

    private static String ownerOf(ZitadelPrincipal principal) {
        if (principal == null) {
            return "anonymous";
        }
        var claims = principal.claims();
        String client = claims.text("client_id") == null ? claims.text("azp") : claims.text("client_id");
        return Json.write(java.util.Arrays.asList(principal.kind().wire(), claims.text("iss"), client,
                principal.id().value()));
    }

    private ZitadelHttpResponse checkSession(String session, ZitadelPrincipal principal) {
        String mine = ownerOf(principal);
        try {
            String key = sessionKey(session);
            var cache = auth.services().cache();
            String owner = cache.get(key);
            if (principal != null && mine.equals(owner)) {
                anonymous.remove(key);
                return bindSession(session, principal);
            }
            if (!"anonymous".equals(owner)) {
                return ZitadelHttpResponse.of(404);
            }
            return auth.services().locker().withLock(key, 10, 5, () -> {
                String now = cache.get(key);
                if (!"anonymous".equals(now) && !mine.equals(now)) {
                    return ZitadelHttpResponse.of(404);
                }
                if (principal == null || checkCaller(principal, "", false) == null) {
                    cache.put(key, mine, SESSION_SECONDS);
                    if (principal != null) {
                        anonymous.remove(key);
                        endStreams(key);
                    } else {
                        Anonymous known = anonymous.get(key);
                        if (known != null) {
                            known.seen = auth.services().clock().now().toEpochMilli();
                        }
                    }
                }
                return null;
            });
        } catch (RuntimeException e) {
            Warnings.warn(e);
            return unavailable(ZitadelErrorCode.SERVER_UNAVAILABLE);
        }
    }

    private ZitadelHttpResponse bindSession(String session, ZitadelPrincipal principal) {
        try {
            String key = sessionKey(session);
            auth.services().cache().put(key, ownerOf(principal), SESSION_SECONDS);
            if (principal == null) {
                Map.Entry<String, Anonymous> evicted = makeRoom(key);
                anonymous.put(key, new Anonymous(session, anonymousOrder.incrementAndGet(),
                        auth.services().clock().now().toEpochMilli()));
                if (evicted != null) {
                    close(evicted.getKey(), evicted.getValue().session);
                }
            }
            return null;
        } catch (RuntimeException e) {
            Warnings.warn(e);
            return unavailable(ZitadelErrorCode.SERVER_UNAVAILABLE);
        }
    }

    private synchronized Map.Entry<String, Anonymous> makeRoom(String next) {
        long idle = auth.services().clock().now().toEpochMilli() - IDLE_SECONDS * 1000;
        anonymous.values().removeIf(a -> a.seen < idle);
        if (anonymous.containsKey(next) || anonymous.size() < MAX_ANONYMOUS) {
            return null;
        }
        var oldest = anonymous.entrySet().stream()
                .min(Comparator.<Map.Entry<String, Anonymous>>comparingLong(e -> e.getValue().seen)
                        .thenComparingLong(e -> e.getValue().order))
                .orElse(null);
        if (oldest != null) {
            oldest = Map.entry(oldest.getKey(), oldest.getValue());
            anonymous.remove(oldest.getKey());
        }
        return oldest;
    }

    private void close(String key, String session) {
        try {
            var cache = auth.services().cache();
            boolean closed = auth.services().locker().withLock(key, 10, 5, () -> {
                if (!"anonymous".equals(cache.get(key))) {
                    return false;
                }
                cache.put(key, "closed", SESSION_SECONDS);
                return true;
            });
            if (closed) {
                endStreams(key);
                handler.handle(ZitadelHttpRequest.of("DELETE", options.resourceUrl.value())
                        .withHeader("mcp-session-id", session), null);
            }
        } catch (RuntimeException e) {
            // The session expires by itself.
            Warnings.warn(e);
        }
    }

    private List<ZitadelEvaluation> questionsOf(ZitadelPrincipal principal, Map<String, Object> message,
            List<Object> mappings) {
        List<String> audiences = new ArrayList<>(List.of(options.resourceUrl.value()));
        if (options.audiences != null) {
            options.audiences.forEach(a -> audiences.add(a.value()));
        }
        return Coaz.of(principal, message, mappings, audiences, options.expressionEvaluator != null
                ? options.expressionEvaluator : new ZitadelCelSubset());
    }

    private boolean mayCall(Object meta, ZitadelPrincipal principal, String list) {
        Map<String, Object> map = Json.map(meta);
        boolean mapped = map.containsKey(ZitadelPolicy.COAZ_KEY);
        if (mapped && decider == null) {
            // An entry with a mapping and no decider stays hidden, and the log says why.
            Warnings.warn(ZitadelAuthException.config("decider"));
        }
        if (mapped && (decider == null || principal == null)) {
            return false;
        }
        ZitadelPolicy access;
        try {
            access = map.containsKey(ZitadelPolicy.ACCESS_KEY)
                    ? ZitadelPolicy.parse(map.get(ZitadelPolicy.ACCESS_KEY)) : ZitadelPolicy.builder().build();
        } catch (ZitadelAuthException e) {
            return false;
        }
        if (Boolean.TRUE.equals(access.isPublic())) {
            return true;
        }
        if (principal == null
                || (access.team() != null && access.team().argument() != null && list.equals("resources"))) {
            return false;
        }
        boolean needsTeam = access.team() != null
                && (Boolean.TRUE.equals(access.team().required()) || access.team().argument() != null);
        return isCaller(access, principal) && hasRole(access, principal)
                && !(needsTeam && principal.team() == null)
                && !(principal.kind() == ZitadelPrincipalKind.SERVICE
                        && checkLogin(access, principal, List.of(), "") != null);
    }

    private boolean isCaller(ZitadelPolicy access, ZitadelPrincipal principal) {
        return callers.contains(principal.kind())
                && (access.callers() == null || access.callers().contains(principal.kind()));
    }

    private static boolean hasRole(ZitadelPolicy access, ZitadelPrincipal principal) {
        return access.roles() == null || access.roles().isEmpty()
                || access.roles().stream().allMatch(r -> principal.holds(ZitadelRole.of(r), principal.team()));
    }

    private ZitadelPrincipal verify(String token) {
        List<ZitadelAudience> audiences = options.audiences == null || options.audiences.isEmpty()
                ? List.of(ZitadelAudience.of(options.resourceUrl.value()))
                : options.audiences;
        return (options.verifier != null ? options.verifier : auth.tokenVerifier()).verify(
                ZitadelAccessToken.of(token),
                new ZitadelExpectation(auth.config().issuer(), audiences, null));
    }

    private static ZitadelHttpResponse unavailable(ZitadelErrorCode code) {
        return retryLater(503, code);
    }

    private ZitadelHttpResponse proofRetryLater(int status, ZitadelErrorCode code) {
        if (span.get() != null) {
            span.get().put(ZitadelAttributes.ERROR_CODE, code.wire());
        }
        return retryLater(status, code);
    }

    private static ZitadelHttpResponse retryLater(int status, ZitadelErrorCode code) {
        return ZitadelRefuse.of(status, code, List.of(), Map.of("retry-after", "5"), false, null).toResponse();
    }

    private ZitadelHttpResponse checkProofs(ZitadelHttpRequest request, String scheme, ZitadelPrincipal principal,
            Map<String, String> added) {
        ZitadelHttpRequest seen = request;
        if (ZitadelBinding.dpop(proofs) != null) {
            String query = request.url().getRawQuery();
            seen = request.withUrl(URI.create(Urls.origin(request.url()) + Urls.path(resource)
                    + (query == null ? "" : "?" + query)));
        }
        ZitadelBinding.Result result = ZitadelBinding.check(seen, options.resourceUrl.value(), scheme,
                principal.claims(), proofs);
        added.putAll(result.headers());
        ZitadelBinding.Refused refused = result.refused();
        if (refused == null) {
            return null;
        }
        return refused.status() != 401 ? proofRetryLater(refused.status(), refused.code())
                : refuse(401, refused.code(), refused.name(), null, scheme, false);
    }

    private ZitadelHttpResponse refuse(int status, ZitadelErrorCode code) {
        return refuse(status, code, null, null, "", false);
    }

    private ZitadelHttpResponse refuse(int status, ZitadelErrorCode code, String error, List<String> scope,
            String scheme, boolean bound) {
        return refuse(status, code, ZitadelChallenge.builder().error(error).scope(scope), error != null || scope != null,
                scheme, bound);
    }

    private ZitadelHttpResponse refuse(int status, ZitadelErrorCode code, ZitadelChallenge.Builder fields,
            boolean withValues, String scheme, boolean bound) {
        if (span.get() != null) {
            span.get().put(ZitadelAttributes.ERROR_CODE, code.wire());
        }
        List<ZitadelChallenge> challenges = List.of();
        if (status == 401 || withValues) {
            ZitadelChallenge base = fields.resourceMetadata(metadataUrl).build();
            challenges = ZitadelBinding.challenges(base, bound ? "dpop" : scheme, proofs);
            if (bound) {
                challenges = challenges.stream().filter(c -> "DPoP".equals(c.scheme())).limit(1).toList();
            }
        }
        return ZitadelRefuse.of(status, code, challenges, Map.of(), status == 500, null).toResponse();
    }

    private ZitadelHttpResponse checkCaller(ZitadelPrincipal principal, String scheme, boolean bound) {
        if (!callers.contains(principal.kind())) {
            return refuse(403, ZitadelErrorCode.PERMISSION_MISSING);
        }
        List<ZitadelScope> scopes = options.scopes == null ? List.of() : options.scopes;
        if (!scopes.stream().allMatch(principal::hasScope)) {
            return refuse(403, ZitadelErrorCode.PERMISSION_MISSING, "insufficient_scope",
                    scopes.stream().map(ZitadelScope::value).toList(), scheme, bound);
        }
        return null;
    }

    private ZitadelHttpResponse denied(ZitadelPrincipal principal) {
        return principal == null ? refuse(401, ZitadelErrorCode.LOGIN_REQUIRED)
                : refuse(403, ZitadelErrorCode.PERMISSION_MISSING);
    }

    private static String[] entryOf(Object method, Map<String, Object> params) {
        Map<String, Object> ref = Coaz.object(params.get("ref"));
        return switch (String.valueOf(method)) {
            case "tools/call" -> new String[] {"tools", "name"};
            case "prompts/get" -> new String[] {"prompts", "name"};
            case "resources/read", "resources/subscribe", "resources/unsubscribe" ->
                    new String[] {"resources", "uri"};
            case "completion/complete" -> "ref/prompt".equals(ref.get("type"))
                    ? new String[] {"prompts", "ref.name"} : new String[] {"resources", "ref.uri"};
            default -> null;
        };
    }

    private ZitadelHttpResponse check(Map<String, Object> message, ZitadelPrincipal principal, String token,
            List<Object> mappings, Map<String, String> context, String scheme) {
        String method = message.get("method") instanceof String m ? m : null;
        Map<String, Object> params = Coaz.object(message.get("params"));
        String[] named = method == null ? null : entryOf(method, params);
        boolean listingAnonymously = !Boolean.FALSE.equals(options.anonymousListing);
        if (named == null) {
            boolean unknown = method != null && !Message.OPEN.contains(method) && !method.startsWith("notifications/");
            if (unknown && Stream.of("name", "uri", "ref").anyMatch(k -> params.get(k) != null)) {
                return denied(principal);
            }
            if (principal != null) {
                return checkCaller(principal, scheme, false);
            }
            boolean open = method != null && listingAnonymously
                    && (Message.OPEN.contains(method) || method.startsWith("notifications/"));
            boolean decided = decider != null && Coaz.needsDecision(method)
                    && !Message.LISTINGS.containsKey(String.valueOf(method));
            return open && !decided ? null : refuse(401, ZitadelErrorCode.LOGIN_REQUIRED);
        }
        String list = named[0];
        Object name = named[1].startsWith("ref.")
                ? Coaz.object(params.get("ref")).get(named[1].substring(4)) : params.get(named[1]);
        List<ZitadelPolicy> entries = new ArrayList<>();
        List<String> names = new ArrayList<>();
        boolean completion = "completion/complete".equals(method);
        try {
            ListFilter.Rules rules = load(principal == null ? null : token, context);
            List<String> forms = new ArrayList<>();
            if (name instanceof String s) {
                forms.add(s);
            }
            String normal = null;
            if (list.equals("resources") && !forms.isEmpty()) {
                normal = Urls.href(forms.get(0));
                if (normal != null) {
                    forms.add(normal);
                }
            }
            List<ListFilter.Entry> matches = find(rules, list, forms);
            long now = auth.services().clock().now().toEpochMilli();
            if (matches.isEmpty() && !options.rulesPerRequest && now - relisted >= 1000) {
                relisted = now;
                cachedRules = null;
                rules = load(principal == null ? null : token, context);
                matches = find(rules, list, forms);
            }
            String served = completion ? null : normal;
            String written = list.equals("resources") && !completion && !forms.isEmpty() ? forms.get(0) : null;
            List<String> single = rules.resources().stream().map(ListFilter.Entry::address)
                    .filter(java.util.Objects::nonNull).toList();
            boolean disguised = written != null && !single.contains(written) && (!Address.readAsWritten(written)
                    || single.stream().anyMatch(o -> Address.bare(o).equals(Address.bare(written))));
            if (matches.isEmpty() || disguised
                    || (served != null && matches.stream().noneMatch(e -> e.match().test(served)))) {
                return denied(principal);
            }
            for (ListFilter.Entry entry : matches) {
                Map<String, Object> meta = Json.map(entry.meta());
                Object mapping = meta.get(ZitadelPolicy.COAZ_KEY);
                if (meta.containsKey(ZitadelPolicy.COAZ_KEY)) {
                    if (decider == null) {
                        throw ZitadelAuthException.config("decider");
                    }
                    Coaz.questions(mapping);
                    mappings.add(mapping);
                }
                ZitadelPolicy access = meta.containsKey(ZitadelPolicy.ACCESS_KEY)
                        ? ZitadelPolicy.parse(meta.get(ZitadelPolicy.ACCESS_KEY)) : ZitadelPolicy.builder().build();
                names.addAll(entry.names());
                if (access.team() != null && access.team().argument() != null) {
                    names.add(access.team().argument());
                }
                if (mapping != null) {
                    names.addAll(mapped(mapping));
                }
                entries.add(access);
            }
        } catch (ZitadelAuthException e) {
            Warnings.warn(e);
            return e.code() == ZitadelErrorCode.CONFIG_INVALID ? refuse(500, ZitadelErrorCode.CONFIG_INVALID)
                    : unavailable(ZitadelErrorCode.SERVER_UNAVAILABLE);
        } catch (RuntimeException e) {
            Warnings.warn(e);
            return unavailable(ZitadelErrorCode.SERVER_UNAVAILABLE);
        }
        ZitadelDPoPChecker dpop = ZitadelBinding.dpop(proofs);
        boolean bearer = dpop == null || dpop.allowBearer();
        boolean unprovable = entries.stream().anyMatch(a -> (a.proof() == ZitadelProof.DPOP && dpop == null)
                || (Boolean.TRUE.equals(a.isPublic()) && !bearer));
        if (principal == null && (!mappings.isEmpty() || unprovable)) {
            boolean bound = entries.stream().anyMatch(a -> a.proof() == ZitadelProof.DPOP);
            return refuse(401, ZitadelErrorCode.LOGIN_REQUIRED, null, null, scheme, bound);
        }
        if (unprovable) {
            Warnings.warn(ZitadelAuthException.config("access"));
            return refuse(500, ZitadelErrorCode.CONFIG_INVALID);
        }
        Map<String, Object> arguments = Coaz.object(params.get("arguments"));
        for (ZitadelPolicy access : entries) {
            ZitadelHttpResponse refused = apply(access, principal, arguments, list, scheme);
            if (refused != null) {
                return refused;
            }
        }
        boolean takes = "tools/call".equals(method) || "prompts/get".equals(method);
        return takes && misspelled(params.get("arguments"), names) ? ZitadelHttpResponse.of(400) : null;
    }

    private static List<ListFilter.Entry> find(ListFilter.Rules rules, String list, List<String> forms) {
        return rules.of(list).stream().filter(e -> forms.stream().anyMatch(e.match())).toList();
    }

    private static boolean misspelled(Object value, List<String> names) {
        if (value instanceof List<?> list) {
            return list.stream().anyMatch(v -> misspelled(v, names));
        }
        return value instanceof Map<?, ?> map && map.entrySet().stream().anyMatch(e -> {
            String key = String.valueOf(e.getKey());
            return (!names.contains(key)
                    && names.stream().anyMatch(n -> Message.fold(n).equals(Message.fold(key))))
                    || misspelled(e.getValue(), names);
        });
    }

    private static List<String> properties(Object schema) {
        List<String> out = new ArrayList<>();
        if (schema instanceof Map<?, ?> map) {
            out.addAll(Json.map(Json.map(schema).get("properties")).keySet());
            map.values().forEach(v -> out.addAll(properties(v)));
        } else if (schema instanceof List<?> list) {
            list.forEach(v -> out.addAll(properties(v)));
        }
        return out;
    }

    private static List<String> mapped(Object mapping) {
        List<String> out = new ArrayList<>();
        Matcher paths = Pattern.compile(
                "arguments((?:\\??\\.\\??[A-Za-z_]\\w*|\\[\\s*\\\\?[\"'][^\"'\\\\]*\\\\?[\"']\\s*\\])+)")
                .matcher(Json.write(mapping));
        while (paths.find()) {
            Matcher names = Pattern.compile("[A-Za-z_]\\w*").matcher(paths.group(1));
            while (names.find()) {
                out.add(names.group());
            }
        }
        return out;
    }

    private ZitadelHttpResponse decide(ZitadelPrincipal principal, Map<String, Object> message,
            List<Object> mappings) {
        if (decider == null || !Coaz.needsDecision(message.get("method"))) {
            return null;
        }
        Object id = message.get("id");
        try {
            List<ZitadelEvaluation> asked = questionsOf(principal, message, mappings);
            if (asked == null) {
                return ListFilter.error(id, -32001);
            }
            if (asked.stream().anyMatch(q -> q.resource().id().isEmpty())) {
                return ListFilter.error(id, -32602);
            }
            var answers = decider.evaluate(asked);
            if (answers.size() != asked.size()) {
                return ListFilter.error(id, -32603);
            }
            return answers.stream().allMatch(a -> a.allowed()) ? null : ListFilter.error(id, -32001);
        } catch (ZitadelAuthException e) {
            Warnings.warn(e);
            return ListFilter.error(id, e.code() == ZitadelErrorCode.CONFIG_INVALID ? -32602 : -32603);
        } catch (RuntimeException e) {
            Warnings.warn(e);
            return ListFilter.error(id, -32603);
        }
    }

    private ZitadelHttpResponse apply(ZitadelPolicy access, ZitadelPrincipal principal, Map<String, Object> arguments,
            String list, String scheme) {
        if (Boolean.TRUE.equals(access.isPublic())) {
            return principal == null ? null : checkCaller(principal, scheme, false);
        }
        boolean bound = access.proof() == ZitadelProof.DPOP;
        Set<String> all = new LinkedHashSet<>();
        if (options.scopes != null) {
            options.scopes.forEach(s -> all.add(s.value()));
        }
        if (access.scopes() != null) {
            all.addAll(access.scopes());
        }
        List<String> scopes = List.copyOf(all);
        if (principal == null) {
            return refuse(401, ZitadelErrorCode.LOGIN_REQUIRED, null, scopes.isEmpty() ? null : scopes, scheme, bound);
        }
        if (bound && !scheme.equals("dpop")) {
            return refuse(401, ZitadelErrorCode.PROOF_INVALID, "invalid_token", scopes.isEmpty() ? null : scopes,
                    scheme, true);
        }
        if (!isCaller(access, principal) || !hasRole(access, principal)) {
            return refuse(403, ZitadelErrorCode.PERMISSION_MISSING);
        }
        ZitadelTeamRule team = access.team();
        if (team != null && team.argument() != null && list.equals("resources")) {
            return refuse(500, ZitadelErrorCode.CONFIG_INVALID);
        }
        if (team != null && ((Boolean.TRUE.equals(team.required()) && principal.team() == null)
                || (team.argument() != null && (principal.team() == null
                        || !principal.team().value().equals(arguments.get(team.argument())))))) {
            return refuse(403, ZitadelErrorCode.PERMISSION_MISSING);
        }
        if (!scopes.stream().allMatch(s -> principal.hasScope(ZitadelScope.of(s)))) {
            return refuse(403, ZitadelErrorCode.PERMISSION_MISSING, "insufficient_scope", scopes, scheme, bound);
        }
        return checkLogin(access, principal, scopes, scheme);
    }

    private ZitadelHttpResponse checkLogin(ZitadelPolicy access, ZitadelPrincipal principal, List<String> scopes,
            String scheme) {
        ZitadelLoginRule login = access.login();
        boolean mfa = login != null && Boolean.TRUE.equals(login.mfa());
        if (login == null || (!mfa && login.maxAgeSeconds() == null && (login.acr() == null || login.acr().isEmpty()))) {
            return null;
        }
        if (principal.kind() == ZitadelPrincipalKind.SERVICE) {
            return refuse(403, ZitadelErrorCode.PERMISSION_MISSING);
        }
        List<String> mfaValues = options.mfaAcrValues != null ? options.mfaAcrValues
                : auth.options().mfaAcrValues() != null ? auth.options().mfaAcrValues() : List.of("mfa");
        ZitadelAssurance assurance = new ZitadelAssurance(mfa, login.maxAgeSeconds(), login.acr());
        Instant now = auth.services().clock().now();
        if (assurance.met(principal.acr(), principal.amr(), principal.authTime(), now, auth.config().leeway(),
                mfaValues)) {
            return null;
        }
        List<String> acr = !assurance.acr().isEmpty() ? assurance.acr() : mfa ? mfaValues : null;
        return refuse(401, ZitadelErrorCode.ASSURANCE_REQUIRED,
                ZitadelChallenge.builder().error("insufficient_user_authentication")
                        .scope(scopes.isEmpty() ? null : scopes).acrValues(acr).maxAgeSeconds(login.maxAgeSeconds()),
                true, scheme, access.proof() == ZitadelProof.DPOP);
    }

    private ListFilter.Rules load(String token, Map<String, String> context) {
        if (options.rulesPerRequest) {
            try {
                return list(token, null);
            } catch (RuntimeException e) {
                if (context == null) {
                    throw e;
                }
                return list(token, context);
            }
        }
        ListFilter.Rules rules = cachedRules;
        try {
            if (rules == null) {
                rules = list(null, null);
                cachedRules = rules;
            }
            return rules;
        } catch (RuntimeException e) {
            if (context == null) {
                throw e;
            }
        }
        synchronized (sessionRules) {
            String session = context.get("mcp-session-id");
            ListFilter.Rules found = sessionRules.get(session);
            if (found == null) {
                found = list(null, context);
                if (sessionRules.size() == MAX_SESSION_RULES) {
                    sessionRules.remove(sessionRules.keySet().iterator().next());
                }
                sessionRules.put(session, found);
            }
            return found;
        }
    }

    private ListFilter.Rules list(String token, Map<String, String> context) {
        List<ListFilter.Entry> resources = new ArrayList<>(entries("resources/list", "resources", "uri", token, context));
        List<ListFilter.Entry> tools = entries("tools/list", "tools", "name", token, context);
        List<ListFilter.Entry> prompts = entries("prompts/list", "prompts", "name", token, context);
        resources.addAll(entries("resources/templates/list", "resourceTemplates", "uriTemplate", token, context));
        return new ListFilter.Rules(tools, prompts, resources);
    }

    private List<ListFilter.Entry> entries(String method, String field, String key, String token,
            Map<String, String> context) {
        List<ListFilter.Entry> out = new ArrayList<>();
        Object cursor = null;
        for (int page = 0; page < ListFilter.MAX_PAGES; page++) {
            Map<String, Object> result = call(method, cursor == null ? Map.of() : Map.of("cursor", cursor), token,
                    context);
            for (Object item : Json.list(result.get(field))) {
                Map<String, Object> fields = Json.map(item);
                String name = String.valueOf(fields.get(key));
                Predicate<String> match = name::equals;
                if (key.equals("uriTemplate")) {
                    Pattern pattern = Address.template(name);
                    List<Predicate<String>> routes = options.resourceTemplates.stream()
                            .map(one -> one.apply(name)).toList();
                    match = other -> other.equals(name) || (other.length() <= 4096
                            && (pattern.matcher(other).matches() || routes.stream().anyMatch(r -> r.test(other))));
                }
                List<String> names = fields.get("arguments") instanceof List<?> declared
                        ? declared.stream().map(d -> String.valueOf(Json.map(d).get("name"))).toList()
                        : properties(fields.get("inputSchema"));
                out.add(new ListFilter.Entry(match, fields.get("_meta"), key.equals("uri") ? name : null, names));
            }
            cursor = result.get("nextCursor");
            if (cursor == null) {
                return out;
            }
        }
        throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE);
    }

    private Map<String, Object> call(String method, Map<String, Object> params, String token,
            Map<String, String> context) {
        Map<String, Object> answered = post(method, params, context == null ? Map.of() : context, token);
        if (answered == null) {
            Map<String, Object> modern = new LinkedHashMap<>(params);
            modern.put("_meta", Map.of("io.modelcontextprotocol/protocolVersion", MODERN,
                    "io.modelcontextprotocol/clientInfo", Map.of("name", "zitadel-endpoint", "version", "1"),
                    "io.modelcontextprotocol/clientCapabilities", Map.of()));
            answered = post(method, modern, Map.of("mcp-protocol-version", MODERN, "mcp-method", method), token);
        }
        if (answered == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE);
        }
        return answered;
    }

    private Map<String, Object> post(String method, Map<String, Object> params, Map<String, String> headers,
            String token) {
        ZitadelHttpRequest request = ZitadelHttpRequest.of("POST", options.resourceUrl.value())
                .withHeader("accept", "application/json, text/event-stream")
                .withHeader("content-type", "application/json").withHeader("host", Urls.host(resource));
        for (var header : headers.entrySet()) {
            request = request.withHeader(header.getKey(), header.getValue());
        }
        ZitadelPrincipal principal = null;
        if (token != null) {
            request = request.withHeader("authorization", "Bearer " + token);
            principal = verify(token);
        }
        request = request.withBody(Json.write(Map.of("jsonrpc", "2.0", "id", UUID.randomUUID().toString(), "method",
                method, "params", params)));
        ZitadelHttpResponse response = handler.handle(request, principal);
        String text = ListFilter.withoutMark(response.text());
        String type = response.header("content-type");
        List<String> data = type != null && type.startsWith("text/event-stream")
                ? text.lines().filter(l -> l.startsWith("data:")).map(l -> l.substring(5)).toList()
                : List.of(text);
        for (String one : data) {
            Map<String, Object> answer = one.isBlank() ? Map.of() : Json.map(Json.parseAnswer(one.strip()));
            if (answer.get("result") != null) {
                return Json.map(answer.get("result"));
            }
            if (Json.map(answer.get("error")).get("code") instanceof Number n && n.intValue() == -32601) {
                return Map.of();
            }
        }
        return null;
    }

    private static List<Map<String, Object>> subscribed(Map<String, Object> message) {
        if (!"subscriptions/listen".equals(message.get("method"))) {
            return List.of(message);
        }
        Object notifications = Coaz.object(message.get("params")).get("notifications");
        if (notifications != null && !(notifications instanceof Map<?, ?>)) {
            return null;
        }
        Object uris = Json.map(notifications).get("resourceSubscriptions");
        uris = uris == null ? List.of() : uris;
        if (!(uris instanceof List<?> list) || list.size() > 19 || list.stream().anyMatch(u -> !(u instanceof String))) {
            return null;
        }
        List<Map<String, Object>> out = new ArrayList<>(List.of(message));
        for (Object uri : list) {
            out.add(Json.of("id", message.get("id"), "method", "resources/subscribe", "params", Map.of("uri", uri)));
        }
        return out;
    }

    private static List<Map<String, Object>> asServed(Map<String, Object> message) {
        Map<String, Object> params = Coaz.object(message.get("params"));
        String normal = params.get("uri") instanceof String uri ? Urls.href(uri) : null;
        if (normal == null || normal.equals(params.get("uri"))) {
            return List.of(message);
        }
        Map<String, Object> copy = new LinkedHashMap<>(params);
        copy.put("uri", normal);
        Map<String, Object> served = new LinkedHashMap<>(message);
        served.put("params", copy);
        return switch (String.valueOf(message.get("method"))) {
            case "resources/read" -> List.of(served);
            case "resources/subscribe", "resources/unsubscribe" -> List.of(message, served);
            default -> List.of(message);
        };
    }
}
