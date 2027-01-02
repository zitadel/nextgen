package com.zitadel.auth.token;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.proof.ZitadelDPoPSender;
import com.zitadel.auth.proof.ZitadelProofSender;
import java.io.IOException;
import java.net.URI;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.regex.Pattern;
import java.util.stream.Collectors;

/**
 * A transport that adds the token to requests for the allowed origins only. Without origins, the
 * first request names the one origin. The transport below never follows redirects.
 */
public final class ZitadelAuthorizedClient implements ZitadelHttpClient {
    private static final Pattern ASKS = Pattern.compile("(?:^|[ ,])error=(?:\"use_dpop_nonce\"|use_dpop_nonce(?![\\w-]))");
    private final ZitadelTokenSource source;
    private final ZitadelHttpClient transport;
    private final ZitadelProofSender proof;
    private final Set<String> allowed = ConcurrentHashMap.newKeySet();
    private final Map<String, String> nonces = new ConcurrentHashMap<>();

    public ZitadelAuthorizedClient(ZitadelTokenSource source, ZitadelHttpClient transport, String... origins) {
        this(source, transport, null, List.of(origins));
    }

    /** {@code proof} may be null: the proof of the source is used. */
    public ZitadelAuthorizedClient(ZitadelTokenSource source, ZitadelHttpClient transport, ZitadelProofSender proof,
            List<String> origins) {
        this.source = source;
        this.transport = transport;
        this.proof = proof;
        allowed.addAll(origins.stream().map(o -> Urls.origin(URI.create(o))).collect(Collectors.toSet()));
    }

    @Override
    public ZitadelHttpResponse send(ZitadelHttpRequest request, Duration timeout) throws IOException {
        String origin = Urls.origin(request.url());
        synchronized (allowed) {
            if (allowed.isEmpty()) {
                allowed.add(origin);
            }
        }
        if (!allowed.contains(origin)) {
            return transport.send(request, timeout);
        }
        if (!Urls.isSecure(request.url().toString())) {
            throw ZitadelAuthException.config("resource");
        }
        ZitadelAccessToken token = source.token();
        ZitadelProofSender sender = proof != null ? proof : source.proof();
        if (sender instanceof ZitadelDPoPSender) {
            ZitadelHttpResponse response = attempt(sender, request, token, origin, timeout);
            boolean asks = response.status() == 401 && response.header("dpop-nonce") != null
                    && ASKS.matcher(String.valueOf(response.header("www-authenticate"))).find();
            return asks ? attempt(sender, request, token, origin, timeout) : response;
        }
        ZitadelHttpRequest out = sender == null
                ? request.withHeader("authorization", "Bearer " + token.reveal())
                : sender.prove(request, token, null);
        return transport.send(out, timeout);
    }

    private ZitadelHttpResponse attempt(ZitadelProofSender sender, ZitadelHttpRequest request,
            ZitadelAccessToken token, String origin, Duration timeout) throws IOException {
        ZitadelHttpResponse response = transport.send(sender.prove(request, token, nonces.get(origin)), timeout);
        String nonce = response.header("dpop-nonce");
        if (nonce != null && !nonce.isEmpty()) {
            nonces.put(origin, nonce);
        }
        return response;
    }
}
