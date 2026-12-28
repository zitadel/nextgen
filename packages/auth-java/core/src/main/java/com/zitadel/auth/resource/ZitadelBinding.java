package com.zitadel.auth.resource;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelChallenge;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.proof.ZitadelDPoPChecker;
import com.zitadel.auth.proof.ZitadelProofChecker;
import com.zitadel.auth.proof.ZitadelProofRefusedException;
import java.net.URI;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** Checks that a token is used the way it is bound. */
public final class ZitadelBinding {
    /** A refusal; {@code cause} is set when a store or server failed. */
    public record Refused(int status, ZitadelErrorCode code, String name, ZitadelAuthException cause) {
    }

    /** The headers for the answer, and the refusal or null. */
    public record Result(Map<String, String> headers, Refused refused) {
    }

    private ZitadelBinding() {
    }

    public static ZitadelDPoPChecker dpop(List<ZitadelProofChecker> checkers) {
        for (ZitadelProofChecker checker : checkers) {
            if (checker instanceof ZitadelDPoPChecker dpop) {
                return dpop;
            }
        }
        return null;
    }

    private static Result refused(String scheme) {
        return new Result(Map.of(), new Refused(401, ZitadelErrorCode.PROOF_INVALID, "invalid_token", null));
    }

    /** {@code address} may be null only without checkers. The Host header is never used. */
    public static Result check(ZitadelHttpRequest request, String address, String scheme, ZitadelClaims claims,
            List<ZitadelProofChecker> checkers) {
        ZitadelDPoPChecker dpop = dpop(checkers);
        Object cnf = claims.values().get("cnf");
        boolean bound = claims.values().containsKey("cnf");
        boolean isDpop = scheme.equals("dpop");
        boolean hasDpopKey = cnf instanceof Map<?, ?> map && map.get("jkt") != null;
        if (isDpop && (dpop == null || !hasDpopKey)) {
            return refused(scheme);
        }
        // A token that is bound to a key is worthless without a check of that key.
        if (!isDpop && ((bound && (dpop != null || checkers.stream().noneMatch(ZitadelProofChecker::bindsKey)))
                || (dpop != null && !dpop.allowBearer()))) {
            return refused(scheme);
        }
        ZitadelHttpRequest target = request;
        if (address != null) {
            URI url = request.url();
            target = request.withUrl(URI.create(Urls.origin(URI.create(address)) + Urls.path(url)
                    + (url.getRawQuery() == null ? "" : "?" + url.getRawQuery())));
        }
        Map<String, String> headers = new LinkedHashMap<>();
        for (ZitadelProofChecker checker : checkers) {
            if (checker instanceof ZitadelDPoPChecker && !isDpop) {
                continue;
            }
            try {
                headers.putAll(checker.check(target, claims));
            } catch (ZitadelProofRefusedException e) {
                headers.putAll(e.headers());
                return new Result(headers,
                        new Refused(401, e.code(), isDpop ? e.serverError() : "invalid_token", e));
            } catch (ZitadelAuthException e) {
                int status = e.code() == ZitadelErrorCode.PROOF_LIMIT_REACHED ? 429 : e.temporary() ? 503 : 401;
                return new Result(headers, new Refused(status, e.code(),
                        isDpop && e.serverError() != null ? e.serverError() : "invalid_token", e));
            }
        }
        return new Result(headers, null);
    }

    /** The {@code WWW-Authenticate} challenges; {@code base} may carry an error and a scope. */
    public static List<ZitadelChallenge> challenges(ZitadelChallenge base, String scheme,
            List<ZitadelProofChecker> checkers) {
        ZitadelDPoPChecker dpop = dpop(checkers);
        if (dpop == null) {
            return List.of(with(base, "Bearer", base.error(), null));
        }
        if (!dpop.allowBearer()) {
            return List.of(with(base, "DPoP", base.error(), dpop.algorithms()));
        }
        boolean used = scheme.equals("dpop");
        List<ZitadelChallenge> out = new ArrayList<>();
        out.add(used ? with(base, "DPoP", base.error(), dpop.algorithms()) : with(base, "Bearer", base.error(), null));
        out.add(used ? with(base, "Bearer", null, null) : with(base, "DPoP", null, dpop.algorithms()));
        return out;
    }

    private static ZitadelChallenge with(ZitadelChallenge base, String scheme, String error, List<String> algs) {
        ZitadelChallenge.Builder builder = ZitadelChallenge.builder().scheme(scheme).realm(base.realm()).error(error)
                .errorDescription(base.errorDescription()).scope(base.scope()).acrValues(base.acrValues())
                .maxAgeSeconds(base.maxAgeSeconds()).resourceMetadata(base.resourceMetadata());
        return (algs == null ? builder : builder.algs(algs)).build();
    }
}
