package com.zitadel.auth.logout;

import com.zitadel.auth.authorize.ZitadelAuthorizeRequest;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelTokenClient;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.login.ZitadelReturnTo;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.session.ZitadelCookie;
import com.zitadel.auth.session.ZitadelHostedSession;
import com.zitadel.auth.session.ZitadelSessionIndex;
import com.zitadel.auth.session.ZitadelSessions;
import com.zitadel.auth.session.ZitadelUserSession;
import java.net.URI;
import java.security.MessageDigest;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Consumer;
import java.util.function.Function;
import java.util.function.Supplier;

/** Ends the session: locally, at the server, and when the server says so. */
public final class ZitadelLogout {
    /** What logout uses. {@code sealer}, {@code index}, {@code jwt} and {@code warn} may be null. */
    public record Parts(ZitadelAuthConfig config, ZitadelServices services, Supplier<ZitadelServerMetadata> metadata,
            Supplier<Function<String, List<ZitadelPublicKey>>> keys, ZitadelJwt jwt, ZitadelSessions sessions,
            ZitadelSealer sealer, ZitadelTokenClient tokenClient, ZitadelSessionIndex index,
            Consumer<Throwable> warn) {
    }

    /** A redirect and the cookies to set. */
    public record Result(String location, List<String> cookies) {
    }

    private static final String STATE = "zitadel-logout";
    private final Parts parts;

    public ZitadelLogout(Parts parts) {
        this.parts = parts;
    }

    private String fallback() {
        return parts.config().defaultReturnTo() == null ? "/" : parts.config().defaultReturnTo();
    }

    private String local(String value, String redirectUrl) {
        String path = ZitadelReturnTo.resolve(value, redirectUrl, fallback());
        return path.startsWith("/") && !path.startsWith("//") && !path.startsWith("/\\") ? path : fallback();
    }

    private void warn(Throwable error) {
        if (parts.warn() != null) {
            parts.warn().accept(error);
        }
    }

    public Result start(ZitadelHttpRequest request, ZitadelLogoutStartOptions options) {
        String returnTo = options.returnTo();
        ZitadelAuthConfig config = parts.config();
        ZitadelHostedSession hosted = parts.sessions().hosted();
        if (hosted != null) {
            String origin = config.redirectUrl() != null ? config.redirectUrl() : hosted.origin(request) + "/";
            return new Result(local(returnTo, origin), hosted.signOut(request));
        }
        String redirectUrl = redirectUrl();
        String back = local(returnTo, redirectUrl);
        ZitadelUserSession session = null;
        try {
            session = parts.sessions().load(request);
        } catch (ZitadelAuthException e) {
            if (e.code() != ZitadelErrorCode.RENEWAL_REFUSED) {
                throw e;
            }
        }
        if (session == null) {
            return new Result(back, List.of());
        }
        if (options.revokeTokens()) {
            List<ZitadelTokenSet> sets = new ArrayList<>(List.of(session.tokens()));
            sets.addAll(session.resourceTokens().values());
            for (ZitadelTokenSet set : sets) {
                if (set.refreshToken() != null) {
                    revoke(ZitadelSecret.of(set.refreshToken().reveal()));
                }
                if (set.accessToken() != null) {
                    revoke(ZitadelSecret.of(set.accessToken().reveal()));
                }
            }
        }
        List<String> cookies = new ArrayList<>(parts.sessions().end(session));
        ZitadelServerMetadata metadata = null;
        try {
            metadata = parts.metadata().get();
        } catch (RuntimeException e) {
            warn(e);
        }
        String endpoint = metadata == null ? null : metadata.endSessionEndpoint();
        if (endpoint == null || session.tokens().idToken() == null) {
            return new Result(back, cookies);
        }
        boolean secure = redirectUrl.startsWith("https:");
        String state = ZitadelAuthorizeRequest.random(parts.services().random());
        cookies.add(ZitadelCookie.set(ZitadelCookie.name(STATE, secure),
                sealer().seal("logout", state + "\n" + back), 600L, secure));
        Params params = new Params();
        params.add("client_id", config.requireClientId().value());
        params.add("id_token_hint", session.tokens().idToken().reveal());
        params.add("post_logout_redirect_uri", URI.create(redirectUrl).resolve("logout/callback").toString());
        params.add("state", state);
        return new Result(endpoint + (endpoint.contains("?") ? "&" : "?") + params, cookies);
    }

    private void revoke(ZitadelSecret token) {
        try {
            parts.tokenClient().revoke(token);
        } catch (RuntimeException e) {
            warn(e);
        }
    }

    /** The return from the server. */
    public Result finish(ZitadelHttpRequest request) {
        String redirectUrl = redirectUrl();
        boolean secure = redirectUrl.startsWith("https:");
        String name = ZitadelCookie.name(STATE, secure);
        String stored = request.cookie(name);
        String plain = stored == null ? null : sealer().open("logout", stored);
        String[] found = plain == null ? new String[] {""} : plain.split("\n", -1);
        String raw = request.url().getRawQuery();
        String state = Params.parse(raw == null ? "" : raw).get("state");
        if (found[0].isEmpty() || state == null
                || !MessageDigest.isEqual(Bytes.utf8(found[0]), Bytes.utf8(state))) {
            throw new ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID);
        }
        return new Result(local(found.length > 1 ? found[1] : "", redirectUrl),
                List.of(ZitadelCookie.set(name, "", 0L, secure)));
    }

    public ZitadelLogoutReceiver backChannel() {
        if (parts.index() == null) {
            throw ZitadelAuthException.config("sessionSource");
        }
        return new ZitadelBackChannelReceiver(parts);
    }

    private ZitadelSealer sealer() {
        if (parts.sealer() == null) {
            throw ZitadelAuthException.config("secrets");
        }
        return parts.sealer();
    }

    private String redirectUrl() {
        if (parts.config().redirectUrl() == null) {
            throw ZitadelAuthException.config("redirectUrl");
        }
        return parts.config().redirectUrl();
    }
}
