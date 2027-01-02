package com.zitadel.auth.resource;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.dialect.ZitadelExpectation;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.dialect.ZitadelTokenVerifier;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelChallenge;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.internal.ZitadelOwned;
import com.zitadel.auth.guard.ZitadelGuardResult;
import com.zitadel.auth.guard.ZitadelProceed;
import com.zitadel.auth.guard.ZitadelRefuse;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelIssuer;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.permission.ZitadelAnswer;
import com.zitadel.auth.permission.ZitadelPermissions;
import com.zitadel.auth.permission.ZitadelQuestion;
import com.zitadel.auth.permission.ZitadelSubject;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.proof.ZitadelBinding;
import com.zitadel.auth.proof.ZitadelProofChecker;
import java.util.List;
import java.util.Map;
import java.util.function.Function;
/** An API that accepts tokens of the issuer. */
public final class ZitadelProtectedResource {
    /** All members but {@code problemDetails} may be null. */
    public record Options(List<ZitadelAudience> audiences, String tokenType, List<ZitadelScope> scopes,
            List<ZitadelRole> roles, List<ZitadelPrincipalKind> callers, ZitadelTokenVerifier verifier,
            List<ZitadelProofChecker> proofs, boolean problemDetails) {
        public static Options none() {
            return new Options(null, null, null, null, null, null, null, false);
        }
        public static Options scopes(String... values) {
            return new Options(null, null, java.util.Arrays.stream(values).map(ZitadelScope::of).toList(), null, null,
                    null, null, false);
        }
    }
    private final ZitadelExpectation expectation;
    private final ZitadelResourceDocument document;
    private final Options options;
    private final ZitadelTokenVerifier verifier;
    private final String address;
    private final ZitadelGuard guard;
    private final ZitadelPermissions permissions;
    public ZitadelProtectedResource(ZitadelResourceUrl address, ZitadelIssuer issuer, ZitadelTokenVerifier verifier,
            Options options) {
        this(address, issuer, verifier, options, null);
    }
    /**
     * {@code owner} is what the guards of the instance have in common, so that they share the caller, or null. An
     * owner that is a {@link ZitadelPermissions} answers the roles and scopes; any other owner gets the built-in
     * deciders.
     */
    public ZitadelProtectedResource(ZitadelResourceUrl address, ZitadelIssuer issuer, ZitadelTokenVerifier verifier,
            Options options, Object owner) {
        List<ZitadelAudience> audiences = options.audiences() == null || options.audiences().isEmpty()
                ? List.of(ZitadelAudience.of(address.value()))
                : options.audiences();
        this.expectation = new ZitadelExpectation(issuer, audiences, options.tokenType());
        if (options.callers() != null && options.callers().isEmpty()) {
            throw ZitadelAuthException.config("callers");
        }
        this.document = new ZitadelResourceDocument(address, List.of(issuer.value()), options.scopes(),
                options.proofs());
        this.options = options;
        this.verifier = options.verifier() != null ? options.verifier() : verifier;
        this.address = address.value();
        this.guard = new Guard(owner);
        this.permissions = owner instanceof ZitadelPermissions found ? found : new ZitadelPermissions();
    }
    public ZitadelExpectation expectation() {
        return expectation;
    }
    public ZitadelResourceDocument document() {
        return document;
    }
    public ZitadelGuard guard() {
        return guard;
    }
    private final class Guard implements ZitadelGuard, ZitadelOwned {
        private final Object owner;
        Guard(Object owner) {
            this.owner = owner;
        }
        @Override
        public Object owner() {
            return owner;
        }
        @Override
        public ZitadelGuardResult decide(ZitadelHttpRequest request,
                com.zitadel.auth.guard.ZitadelGuardContext context) {
            return context.ofOneCaller(check(request));
        }
        @Override
        public String name() {
            return "resource";
        }
    }
    private ZitadelGuardResult check(ZitadelHttpRequest request) {
        List<ZitadelScope> scopes = options.scopes() == null ? List.of() : options.scopes();
        List<ZitadelRole> roles = options.roles() == null ? List.of() : options.roles();
        List<ZitadelPrincipalKind> callers = options.callers() == null ? List.of(ZitadelPrincipalKind.USER)
                : options.callers();
        boolean details = options.problemDetails();
        ZitadelSentToken sent = ZitadelSentToken.read(request);
        List<String> needed = scopes.isEmpty() ? null : scopes.stream().map(ZitadelScope::value).toList();
        if (sent.invalid()) {
            return ZitadelRefuse.of(400, ZitadelErrorCode.TOKEN_INVALID, challenges(sent, "invalid_request", null),
                    Map.of(), details, null);
        }
        if (sent.token() == null) {
            return ZitadelRefuse.of(401, ZitadelErrorCode.LOGIN_REQUIRED, challenges(sent, null, needed), Map.of(),
                    details, null);
        }
        ZitadelPrincipal principal;
        try {
            principal = verifier.verify(ZitadelAccessToken.of(sent.token()), expectation);
        } catch (ZitadelAuthException e) {
            ZitadelRefuse result = ZitadelRefuse.from(e, details);
            return result.status() != 401 ? result : ZitadelRefuse.of(401, result.code(),
                    challenges(sent, "invalid_token", needed), Map.of(), details, e);
        }
        ZitadelBinding.Result binding = ZitadelBinding.check(request, address, sent.scheme(), principal.claims(),
                options.proofs() == null ? List.of() : options.proofs());
        ZitadelBinding.Refused refused = binding.refused();
        if (refused != null) {
            return refused.status() != 401 ? ZitadelRefuse.from(refused.cause(), details)
                    : ZitadelRefuse.of(401, refused.code(), challenges(sent, refused.name(), needed),
                            binding.headers(), details, refused.cause());
        }
        if (!callers.contains(principal.kind())) {
            return ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING, List.of(), binding.headers(), details,
                    null);
        }
        if (!scopes.isEmpty()) {
            ZitadelGuardResult denial = grant(principal, scopes.stream().<ZitadelSubject>map(s -> s).toList(),
                    details, cause -> ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING,
                            challenges(sent, "insufficient_scope", needed), binding.headers(), details, cause));
            if (denial != null) {
                return denial;
            }
        }
        if (!roles.isEmpty()) {
            ZitadelGuardResult denial = grant(principal, roles.stream().<ZitadelSubject>map(r -> r).toList(),
                    details, cause -> ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING, List.of(),
                            binding.headers(), details, cause));
            if (denial != null) {
                return denial;
            }
        }
        return new ZitadelProceed(principal, null, binding.headers());
    }

    /**
     * Null if the deciders grant every subject, otherwise the refusal. A temporary decider error refuses as the
     * guards do; any other error denies.
     */
    private ZitadelGuardResult grant(ZitadelPrincipal principal, List<ZitadelSubject> subjects, boolean details,
            Function<Throwable, ZitadelGuardResult> denied) {
        boolean granted;
        Throwable failure = null;
        try {
            granted = permissions.decide(subjects.stream().map(s -> new ZitadelQuestion(principal, s, null, null))
                    .toList()).stream().allMatch(ZitadelAnswer::allowed);
        } catch (ZitadelAuthException e) {
            if (e.temporary()) {
                return ZitadelRefuse.from(e, details);
            }
            granted = false;
        } catch (RuntimeException e) {
            failure = e;
            granted = false;
        }
        return granted ? null : denied.apply(failure);
    }
    private List<ZitadelChallenge> challenges(ZitadelSentToken sent, String error, List<String> scope) {
        return ZitadelBinding.challenges(ZitadelChallenge.builder().error(error).scope(scope)
                .resourceMetadata(document.url()).build(), sent.scheme(),
                options.proofs() == null ? List.of() : options.proofs());
    }
}
