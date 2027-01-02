package com.zitadel.auth;

import com.zitadel.auth.authorize.ZitadelAuthorizeStep;
import com.zitadel.auth.credential.ZitadelCredential;
import com.zitadel.auth.dialect.ZitadelDialect;
import com.zitadel.auth.dialect.ZitadelTokenVerifier;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.jose.ZitadelAlgorithm;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.jose.ZitadelSigner;
import com.zitadel.auth.login.ZitadelLoginHook;
import com.zitadel.auth.logout.ZitadelLogoutReceiver;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import com.zitadel.auth.permission.ZitadelDecider;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelLocker;
import com.zitadel.auth.port.ZitadelRandom;
import com.zitadel.auth.proof.ZitadelProofSender;
import com.zitadel.auth.session.ZitadelUserSessionSource;
import com.zitadel.auth.telemetry.ZitadelTelemetry;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.function.Function;

/** The parts of the application. Every member may be null. */
public record ZitadelAuthOptions(ZitadelHttpClient http, Duration timeout, ZitadelClock clock, ZitadelRandom random,
        ZitadelTelemetry telemetry, Function<ZitadelHttpRequest, String> clientAddress, ZitadelCache cache,
        ZitadelLocker locker, ZitadelUserSessionSource sessionSource, ZitadelCredential credential,
        List<ZitadelAlgorithm> algorithms, List<ZitadelAuthorizeStep> authorizeSteps, ZitadelProofSender proofSender,
        ZitadelSigner dpop, List<ZitadelLoginHook> loginHooks, Map<String, ZitadelLogoutReceiver> logoutReceivers,
        ZitadelTokenVerifier tokenVerifier, ZitadelDecider decider, ZitadelGuard defaultGuard, ZitadelDialect dialect,
        List<String> mfaAcrValues, ZitadelServerMetadata serverMetadata, List<ZitadelPublicKey> signingKeys,
        List<String> allowedPrivateHosts) {
    public static ZitadelAuthOptions none() {
        return builder().build();
    }

    public static Builder builder() {
        return new Builder();
    }

    /** The builder of the options. */
    public static final class Builder {
        private ZitadelHttpClient http;
        private Duration timeout;
        private ZitadelClock clock;
        private ZitadelRandom random;
        private ZitadelTelemetry telemetry;
        private Function<ZitadelHttpRequest, String> clientAddress;
        private ZitadelCache cache;
        private ZitadelLocker locker;
        private ZitadelUserSessionSource sessionSource;
        private ZitadelCredential credential;
        private List<ZitadelAlgorithm> algorithms;
        private List<ZitadelAuthorizeStep> authorizeSteps;
        private ZitadelProofSender proofSender;
        private ZitadelSigner dpop;
        private List<ZitadelLoginHook> loginHooks;
        private Map<String, ZitadelLogoutReceiver> logoutReceivers;
        private ZitadelTokenVerifier tokenVerifier;
        private ZitadelDecider decider;
        private ZitadelGuard defaultGuard;
        private ZitadelDialect dialect;
        private List<String> mfaAcrValues;
        private ZitadelServerMetadata serverMetadata;
        private List<ZitadelPublicKey> signingKeys;
        private List<String> allowedPrivateHosts;

        /**
         * The MCP client gives your transport the address that it checked in
         * {@link ZitadelHttpRequest#pinnedAddress()}. Connect to it and follow no redirect.
         */
        public Builder http(ZitadelHttpClient v) { http = v; return this; }
        public Builder timeout(Duration v) { timeout = v; return this; }
        public Builder clock(ZitadelClock v) { clock = v; return this; }
        public Builder random(ZitadelRandom v) { random = v; return this; }
        public Builder telemetry(ZitadelTelemetry v) { telemetry = v; return this; }
        public Builder clientAddress(Function<ZitadelHttpRequest, String> v) { clientAddress = v; return this; }
        public Builder cache(ZitadelCache v) { cache = v; return this; }
        public Builder locker(ZitadelLocker v) { locker = v; return this; }
        public Builder sessionSource(ZitadelUserSessionSource v) { sessionSource = v; return this; }
        public Builder credential(ZitadelCredential v) { credential = v; return this; }
        public Builder algorithms(List<ZitadelAlgorithm> v) { algorithms = v; return this; }
        public Builder authorizeSteps(List<ZitadelAuthorizeStep> v) { authorizeSteps = v; return this; }
        public Builder proofSender(ZitadelProofSender v) { proofSender = v; return this; }
        /**
         * Binds the tokens of the application to this ES256 or EdDSA key, with DPoP (RFC 9449). Token,
         * introspection and revocation requests then carry a proof. It cannot go with {@code proofSender}.
         */
        public Builder dpop(ZitadelSigner v) { dpop = v; return this; }
        public Builder loginHooks(List<ZitadelLoginHook> v) { loginHooks = v; return this; }
        public Builder logoutReceivers(Map<String, ZitadelLogoutReceiver> v) { logoutReceivers = v; return this; }
        public Builder tokenVerifier(ZitadelTokenVerifier v) { tokenVerifier = v; return this; }
        public Builder decider(ZitadelDecider v) { decider = v; return this; }
        public Builder defaultGuard(ZitadelGuard v) { defaultGuard = v; return this; }
        public Builder dialect(ZitadelDialect v) { dialect = v; return this; }
        public Builder mfaAcrValues(List<String> v) { mfaAcrValues = v; return this; }
        public Builder serverMetadata(ZitadelServerMetadata v) { serverMetadata = v; return this; }
        public Builder signingKeys(List<ZitadelPublicKey> v) { signingKeys = v; return this; }
        public Builder allowedPrivateHosts(List<String> v) { allowedPrivateHosts = v; return this; }

        public ZitadelAuthOptions build() {
            return new ZitadelAuthOptions(http, timeout, clock, random, telemetry, clientAddress, cache, locker,
                    sessionSource, credential, algorithms, authorizeSteps, proofSender, dpop, loginHooks,
                    logoutReceivers, tokenVerifier, decider, defaultGuard, dialect, mfaAcrValues, serverMetadata,
                    signingKeys, allowedPrivateHosts);
        }
    }
}
