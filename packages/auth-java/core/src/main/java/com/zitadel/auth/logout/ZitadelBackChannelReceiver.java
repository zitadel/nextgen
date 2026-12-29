package com.zitadel.auth.logout;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelServerSessionId;
import com.zitadel.auth.identifier.ZitadelUserId;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.jose.ZitadelJwtExpectation;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.session.ZitadelSessionIndex;
import java.util.Locale;
import java.util.Map;

/** OpenID Connect Back-Channel Logout 1.0. */
final class ZitadelBackChannelReceiver implements ZitadelLogoutReceiver {
    private static final String EVENT = "http://schemas.openid.net/event/backchannel-logout";
    private final ZitadelLogout.Parts parts;
    private final ZitadelSessionIndex index;

    ZitadelBackChannelReceiver(ZitadelLogout.Parts parts) {
        this.parts = parts;
        this.index = parts.index();
    }

    private static ZitadelHttpResponse answer(int status) {
        return ZitadelHttpResponse.of(status).withHeader("cache-control", "no-store");
    }

    @Override
    public ZitadelHttpResponse receive(ZitadelHttpRequest request) {
        if (!request.method().equals("POST")) {
            return answer(405);
        }
        try {
            read(request);
            return answer(200);
        } catch (ZitadelAuthException e) {
            return answer(e.temporary() ? 503 : 400);
        } catch (RuntimeException e) {
            return answer(503);
        }
    }

    private static ZitadelAuthException invalid() {
        return new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID);
    }

    /** The type is optional; ZITADEL v4 sends {@code JWT}, the standard says {@code logout+jwt}. */
    private static void checkType(String token) {
        Map<String, Object> header = Json.object(Bytes.strictUtf8(Bytes.fromBase64Url(token.split("\\.", 2)[0])));
        Object type = header.get("typ");
        if (header.containsKey("typ") && !(type instanceof String s
                && s.toLowerCase(Locale.ROOT).replaceFirst("^application/", "").matches("jwt|logout\\+jwt"))) {
            throw invalid();
        }
    }

    private void read(ZitadelHttpRequest request) {
        if (request.body().length > 1 << 20) {
            throw invalid();
        }
        String token = Params.parse(request.text()).get("logout_token");
        if (token == null || token.isEmpty()) {
            throw invalid();
        }
        var metadata = parts.metadata().get();
        ZitadelJwt jwt = parts.jwt() != null ? parts.jwt()
                : new ZitadelJwt(null, parts.services().clock(), parts.config().leeway());
        ZitadelClaims claims = jwt.verify(token, parts.keys().get(), ZitadelJwtExpectation
                .of(metadata.issuer(), parts.config().requireClientId().value()));
        checkType(token);
        Map<String, Object> values = claims.values();
        String sub = values.get("sub") instanceof String s ? s : null;
        String sid = values.get("sid") instanceof String s ? s : null;
        boolean events = values.get("events") instanceof Map<?, ?> map && map.get(EVENT) instanceof Map;
        if (!events || values.containsKey("nonce") || !(values.get("iat") instanceof Number)
                || !(values.get("jti") instanceof String jti) || (sub == null && sid == null)) {
            throw invalid();
        }
        String mark = "zitadel:replay:logout:" + Bytes.sha256Url(String.valueOf(metadata.issuer()) + "\n" + jti);
        double left = (values.get("exp") instanceof Number exp ? exp.doubleValue() : 0)
                - parts.services().clock().now().toEpochMilli() / 1000.0 + parts.config().leeway();
        // Marked before the delete, so that a second copy of the message ends no newer session.
        if (!parts.services().cache().addIfAbsent(mark, Math.max((long) Math.ceil(left), 1))) {
            throw new ZitadelAuthException(ZitadelErrorCode.PROOF_REPEATED);
        }
        var target = sid != null ? new ZitadelLogoutTarget(null, ZitadelServerSessionId.of(sid))
                : new ZitadelLogoutTarget(ZitadelUserId.of(sub), null);
        try {
            if (target.serverSessionId() != null) {
                index.deleteByServerSession(target.serverSessionId());
            } else {
                index.deleteByUser(target.userId());
            }
        } catch (RuntimeException e) {
            // A failed delete can be sent again.
            try {
                parts.services().cache().put(mark, "", 1);
            } catch (RuntimeException ignored) {
                // The mark expires with the token.
            }
            throw e;
        }
    }
}
