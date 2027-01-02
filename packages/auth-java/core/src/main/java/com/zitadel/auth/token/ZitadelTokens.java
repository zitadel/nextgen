package com.zitadel.auth.token;

import com.zitadel.auth.credential.ZitadelCredential;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelAssertionGrant;
import com.zitadel.auth.grant.ZitadelServiceGrant;
import com.zitadel.auth.grant.ZitadelTokenClient;
import com.zitadel.auth.grant.ZitadelTokenRenewer;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelSigner;
import com.zitadel.auth.jose.ZitadelThumbprint;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.proof.ZitadelDPoPSender;
import com.zitadel.auth.proof.ZitadelProofSender;
import com.zitadel.auth.session.ZitadelUserSession;
import java.net.URI;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Function;

/** Service, assertion and resource tokens. */
public final class ZitadelTokens {
    /** What the parts of the application give. All but the first three may be null. */
    public record Settings(ZitadelTokenClient client, ZitadelServices services, String clientId, ZitadelSealer sealer,
            ZitadelTokenRenewer renewer, boolean replacesAccessToken, String issuer, ZitadelProofSender proof,
            Function<ZitadelResourceUrl, URI> loginUrl,
            Function<List<ZitadelProjectId>, List<ZitadelScope>> projectScopes) {
    }

    private final Settings parts;
    private final ZitadelTokenRenewer renewer;
    private static final int MAX_SOURCES = 256;
    private final Map<String, ZitadelServiceTokenSource> sources = Collections.synchronizedMap(
            new LinkedHashMap<String, ZitadelServiceTokenSource>(16, 0.75f, true) {
                @Override
                protected boolean removeEldestEntry(Map.Entry<String, ZitadelServiceTokenSource> eldest) {
                    return size() > MAX_SOURCES;
                }
            });

    private final ZitadelRevocations revocations = new ZitadelRevocations();

    public ZitadelTokens(Settings parts) {
        this.parts = parts;
        byte[] random = parts.services().random().bytes(32);
        this.renewer = parts.renewer() != null ? parts.renewer() : new ZitadelTokenRenewer(parts.client(),
                parts.sealer() != null ? parts.sealer()
                        : new ZitadelSealer(List.of(ZitadelSecret.of(Bytes.base64Url(random)))), parts.services());
    }

    private record Wanted(List<ZitadelScope> scopes, List<ZitadelResourceUrl> resources) {
        String key() {
            return join(scopes) + "|" + join(resources);
        }
    }

    private static String join(List<?> values) {
        return String.join(" ", values.stream().map(Object::toString).toList());
    }

    private Wanted wanted(List<ZitadelScope> scopes, ZitadelResourceUrl resource, List<ZitadelProjectId> projects) {
        List<ZitadelScope> all = new ArrayList<>(scopes == null ? List.of() : scopes);
        if (projects != null && !projects.isEmpty() && parts.projectScopes() != null) {
            all.addAll(parts.projectScopes().apply(projects));
        }
        return new Wanted(all, resource == null ? List.of() : List.of(resource));
    }

    private String proofKey() {
        return parts.proof() instanceof ZitadelDPoPSender dpop ? "\0dpop:" + dpop.thumbprint() : "";
    }

    public ZitadelTokenSource service() {
        return service(null, null, null, null);
    }

    /** Every argument may be null. Another credential is not cached across servers. */
    public ZitadelTokenSource service(List<ZitadelScope> scopes, ZitadelResourceUrl resource,
            List<ZitadelProjectId> projects, ZitadelCredential credential) {
        Wanted want = wanted(scopes, resource, projects);
        ZitadelServiceGrant grant = new ZitadelServiceGrant(want.scopes(), want.resources());
        if (credential != null) {
            return sharing(new ZitadelServiceTokenSource(parts.client().withCredential(credential), parts.services(),
                    null, grant, () -> "", parts.proof()));
        }
        return sources.computeIfAbsent(want.key(), k -> sharing(new ZitadelServiceTokenSource(parts.client(),
                parts.services(), parts.sealer(), grant,
                () -> String.join("\0", String.valueOf(parts.issuer()) + "\n" + parts.clientId() + proofKey(),
                        join(want.resources()), join(want.scopes())),
                parts.proof())));
    }

    /** A token for a user by a signed assertion. */
    public ZitadelTokenSource assertion(String subject, ZitadelSigner signer, List<ZitadelScope> scopes,
            ZitadelResourceUrl resource, List<ZitadelProjectId> projects) {
        if (subject == null || subject.isEmpty() || signer == null || parts.issuer() == null) {
            throw ZitadelAuthException.config("assertion");
        }
        Wanted want = wanted(scopes, resource, projects);
        ZitadelAssertionGrant grant = new ZitadelAssertionGrant(signer, subject, parts.issuer(), want.scopes(),
                parts.services().clock());
        String kid = signer.publicKey().keyId() == null ? "" : signer.publicKey().keyId().value();
        String identity = String.join("\n", "assertion:" + subject, kid, ZitadelThumbprint.of(signer.publicKey()),
                String.valueOf(parts.issuer()), String.valueOf(parts.clientId()));
        return sources.computeIfAbsent(identity + "|" + want.key(),
                k -> sharing(new ZitadelServiceTokenSource(parts.client(), parts.services(), parts.sealer(), grant,
                        () -> String.join("\0", identity + proofKey(),
                                join(want.resources()), join(want.scopes())), parts.proof())));
    }

    /** The session with an access token for a resource that its login asked for. Save the result. */
    public ZitadelUserSession accessTokenFor(ZitadelUserSession session, ZitadelResourceUrl resource) {
        ZitadelTokenSet held = session.resourceTokens().get(resource);
        if (held == null && !session.requestedResources().containsKey(resource)) {
            throw ZitadelAuthException.config("resource");
        }
        Instant soon = parts.services().clock().now().plusSeconds(30);
        if (held != null && (held.expiresAt() == null || held.expiresAt().isAfter(soon))) {
            return session;
        }
        if (session.tokens().refreshToken() == null) {
            throw ZitadelAuthException.loginRequired(null, null);
        }
        ZitadelTokenSet set;
        try {
            set = renewer.renew(session.tokens(), resource);
        } catch (ZitadelAuthException e) {
            if (!parts.replacesAccessToken() && e.code() == ZitadelErrorCode.SERVER_REFUSED
                    && "invalid_target".equals(e.serverError())) {
                throw ZitadelAuthException.loginRequired(
                        parts.loginUrl() == null ? null : parts.loginUrl().apply(resource), e);
            }
            throw e;
        }
        ZitadelTokenSet main = session.tokens();
        ZitadelTokenSet tokens = new ZitadelTokenSet(
                parts.replacesAccessToken() ? set.accessToken() : main.accessToken(),
                parts.replacesAccessToken() ? set.expiresAt() : main.expiresAt(),
                set.refreshToken() != null ? set.refreshToken() : main.refreshToken(), main.idToken(), main.scopes());
        ZitadelUserSession next = session.toBuilder().tokens(tokens).build();
        ZitadelProjectId project = session.requestedResources().get(resource);
        String audience = parts.replacesAccessToken() && project != null ? project.value() : resource.value();
        if (!names(set.accessToken().reveal(), audience)) {
            throw new ZitadelResourceTokenException(next);
        }
        Map<ZitadelResourceUrl, ZitadelTokenSet> all = new LinkedHashMap<>(session.resourceTokens());
        all.put(resource, new ZitadelTokenSet(set.accessToken(), set.expiresAt(), null, null,
                !set.scopes().isEmpty() ? set.scopes() : held == null ? List.of() : held.scopes()));
        return next.toBuilder().resourceTokens(all).build();
    }

    /** An opaque token is not checked. */
    private static boolean names(String token, String audience) {
        String[] parsed = token.split("\\.", -1);
        if (parsed.length < 3) {
            return true;
        }
        Object aud;
        try {
            aud = Json.object(new String(java.util.Base64.getUrlDecoder().decode(parsed[1]),
                    java.nio.charset.StandardCharsets.UTF_8)).get("aud");
        } catch (IllegalArgumentException e) {
            return true;
        }
        return aud instanceof List<?> list ? list.contains(audience) : audience.equals(aud);
    }

    /** The token of a signed-in user. */
    public ZitadelTokenSource session(ZitadelUserSession session) {
        return new ZitadelTokenSource() {
            @Override
            public com.zitadel.auth.credential.ZitadelAccessToken token() {
                return session.accessToken();
            }

            @Override
            public ZitadelProofSender proof() {
                return parts.proof();
            }
        };
    }

    private ZitadelServiceTokenSource sharing(ZitadelServiceTokenSource source) {
        source.revocations = revocations;
        return source;
    }

    /** Cancels a token (RFC 7009). No source gives it again, and it is removed from the cache. */
    public void revoke(ZitadelSecret token) {
        try {
            parts.client().revoke(token);
        } finally {
            revocations.revoke(token.reveal());
            if (parts.sealer() != null) {
                revocations.keys.forEach(
                        key -> ZitadelRevocations.forget(parts.services(), parts.sealer(), key, token.reveal()));
            }
        }
    }
}
