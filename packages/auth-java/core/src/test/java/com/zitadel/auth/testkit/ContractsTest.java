package com.zitadel.auth.testkit;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertThrows;

import com.zitadel.auth.internal.Json;
import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.authorize.ZitadelAssuranceStep;
import com.zitadel.auth.authorize.ZitadelIssuerStep;
import com.zitadel.auth.authorize.ZitadelPkceStep;
import com.zitadel.auth.authorize.ZitadelResourceStep;
import com.zitadel.auth.authorize.ZitadelStateStep;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.config.ZitadelLifetime;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelPublicCredential;
import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.credential.ZitadelSecretCredential;
import com.zitadel.auth.dialect.ZitadelExpectation;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.dialect.ZitadelV5Dialect;
import com.zitadel.auth.grant.ZitadelAssertionGrant;
import com.zitadel.auth.grant.ZitadelCodeGrant;
import com.zitadel.auth.grant.ZitadelRefreshGrant;
import com.zitadel.auth.grant.ZitadelServiceGrant;
import com.zitadel.auth.client.ZitadelFixedRegistration;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.identifier.ZitadelIssuer;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.jose.ZitadelPemDecrypter;
import com.zitadel.auth.jose.ZitadelPemSigner;
import com.zitadel.auth.permission.ZitadelObjectRef;
import com.zitadel.auth.permission.ZitadelQuestion;
import com.zitadel.auth.permission.ZitadelRoleDecider;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.port.ZitadelMemoryLocker;
import com.zitadel.auth.proof.ZitadelHttpSignatureChecker;
import com.zitadel.auth.proof.ZitadelHttpSignatureSender;
import com.zitadel.auth.session.ZitadelCookieSession;
import com.zitadel.auth.session.ZitadelMemoryStore;
import com.zitadel.auth.session.ZitadelStoredSession;
import java.util.List;
import java.util.Map;
import java.util.stream.Stream;
import org.junit.jupiter.api.Named;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.function.Executable;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.MethodSource;

class ContractsTest {
    private static final ZitadelFixedClock CLOCK = new ZitadelFixedClock(1_800_000_000L);
    private static final ZitadelFakeIssuer ISSUER = new ZitadelFakeIssuer("https://issuer.example.com", CLOCK);
    private static final ZitadelAuth AUTH = new ZitadelAuth(config(),
            ZitadelAuthOptions.builder().http(ISSUER).clock(CLOCK).build());
    private static final ZitadelSecret SECRET = ZitadelSecret.of("s".repeat(32));
    private static final ZitadelPemSigner SIGNER = com.zitadel.auth.TestKeys.signer();

    private static ZitadelAuthConfig config() {
        return ZitadelAuthConfig.builder().issuer("https://issuer.example.com").clientId("app")
                .redirectUrl("https://app.example.com/auth/callback").secrets(ZitadelFakeUser.TEST_SECRET)
                .lifetime(3600, 86_400).build();
    }

    private static Named<Executable> of(String name, Executable run) {
        return Named.of(name, run);
    }

    static Stream<Named<Executable>> applicationContracts() {
        var user = new ZitadelExpectation(AUTH.config().issuer(),
                List.of(com.zitadel.auth.identifier.ZitadelAudience.of("app")), null);
        return Stream.of(
                of("tokenSource", () -> ZitadelTokenSourceContract.verify(AUTH.tokens().service())),
                of("loginHook", () -> ZitadelLoginHookContract.verify(session -> session,
                        ZitadelFakeUser.session(CLOCK).build())),
                of("logoutReceiver", () -> ZitadelLogoutReceiverContract.verify(new ZitadelAuth(config(),
                        ZitadelAuthOptions.builder().http(ISSUER)
                                .sessionSource(new ZitadelStoredSession(new ZitadelMemoryStore(),
                                        new ZitadelSealer(List.of(SECRET)), new ZitadelLifetime(3600, 86_400),
                                        CLOCK, true))
                                .build()).logout().backChannel())),
                of("tokenVerifier", () -> ZitadelTokenVerifierContract.verify(AUTH.tokenVerifier(),
                        ZitadelAccessToken.of(ISSUER.sign(Map.of("aud", "app"))), user)),
                of("guard", () -> ZitadelGuardContract.verify(AUTH.guards().login())),
                of("dialectV4", () -> ZitadelDialectContract.verify(new ZitadelV4Dialect())),
                of("dialectV5", () -> ZitadelDialectContract.verify(new ZitadelV5Dialect())),
                of("registration", () -> ZitadelRegistrationContract.verify(
                        new ZitadelFixedRegistration(ZitadelIssuer.of("https://issuer.example.com"),
                                ZitadelClientId.of("c")),
                        ZitadelServerMetadata.parse(Map.of("issuer", "https://issuer.example.com",
                                "token_endpoint", "https://issuer.example.com/token"),
                                "https://issuer.example.com"))));
    }

    @ParameterizedTest
    @MethodSource
    void applicationContracts(Executable contract) {
        assertDoesNotThrow(contract);
    }

    static Stream<Named<Executable>> credentialAndGrantContracts() {
        var client = ZitadelClientId.of("c");
        return Stream.of(
                of("publicCredential",
                        () -> ZitadelCredentialContract.verify(new ZitadelPublicCredential(client))),
                of("secretCredential",
                        () -> ZitadelCredentialContract.verify(new ZitadelSecretCredential(client, SECRET))),
                of("serviceGrant", () -> ZitadelGrantContract.verify(new ZitadelServiceGrant())),
                of("codeGrant", () -> ZitadelGrantContract
                        .verify(new ZitadelCodeGrant("c", "v", "https://app.example.com/cb", List.of()))),
                of("refreshGrant", () -> ZitadelGrantContract
                        .verify(new ZitadelRefreshGrant(ZitadelRefreshToken.of("r")))),
                of("assertionGrant", () -> ZitadelGrantContract
                        .verify(new ZitadelAssertionGrant(SIGNER, "u", "https://id.example.com", List.of(),
                                CLOCK))));
    }

    @ParameterizedTest
    @MethodSource
    void credentialAndGrantContracts(Executable contract) {
        assertDoesNotThrow(contract);
    }

    @Test
    void deciderContract() {
        var principal = AUTH.dialect().principal(new ZitadelClaims(Map.of("sub", "a")));
        var question = new ZitadelQuestion(principal, com.zitadel.auth.identifier.ZitadelRole.of("r"),
                (ZitadelObjectRef) null, null);
        ZitadelDeciderContract.verify(new ZitadelRoleDecider(), List.of(question));
    }

    static Stream<Named<Executable>> keyContracts() {
        var rsa = com.zitadel.auth.TestKeys.rsa(2048);
        String token = com.zitadel.auth.TestKeys.Jwe.of("RSA-OAEP-256", "A256GCM", rsa.getPublic(),
                "{\"alg\":\"RSA-OAEP-256\",\"enc\":\"A256GCM\"}").seal();
        return Stream.of(
                of("signer", () -> ZitadelSignerContract.verify(SIGNER)),
                of("decrypter", () -> ZitadelDecrypterContract.verify(
                        new ZitadelPemDecrypter(com.zitadel.auth.TestKeys.pem(rsa)), token, "hello")));
    }

    @ParameterizedTest
    @MethodSource
    void keyContracts(Executable contract) {
        assertDoesNotThrow(contract);
    }

    static Stream<Named<Executable>> portContracts() {
        return Stream.of(
                of("cache", () -> ZitadelCacheContract.verify(new ZitadelMemoryCache())),
                of("locker", () -> ZitadelLockerContract.verify(new ZitadelMemoryLocker())),
                of("clock", () -> ZitadelClockContract.verify(com.zitadel.auth.port.ZitadelClock.SYSTEM))));
    }

    @ParameterizedTest
    @MethodSource
    void portContracts(Executable contract) {
        assertDoesNotThrow(contract);
    }

    @Test
    void failsForAnImplementationThatBreaksARule() {
        com.zitadel.auth.port.ZitadelCache broken = new com.zitadel.auth.port.ZitadelCache() {
            private final com.zitadel.auth.port.ZitadelCache inner = new ZitadelMemoryCache();

            @Override
            public String get(String key) {
                return inner.get(key);
            }

            @Override
            public void put(String key, String value, long lifeSeconds) {
                inner.put(key, value, lifeSeconds);
            }

            @Override
            public boolean addIfAbsent(String key, long lifeSeconds) {
                return true;
            }

            @Override
            public com.zitadel.auth.port.ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds,
                    com.zitadel.auth.port.ZitadelQuota quota) {
                return inner.addWithinLimit(key, lifeSeconds, quota);
            }
        };
        assertThrows(AssertionError.class, () -> ZitadelCacheContract.verify(broken));
        assertThrows(AssertionError.class, () -> ZitadelGuardContract.verify((request, context) -> com.zitadel.auth.guard.ZitadelProceed
                .anonymous()));
    }

    static Stream<Named<Executable>> proofAndStepContracts() {
        var sender = new ZitadelHttpSignatureSender(SIGNER);
        var request = ZitadelHttpRequest.of("POST", "https://api.example.com/").withBody("{}");
        return Stream.of(
                of("proofSender", () -> ZitadelProofSenderContract.verify(sender)),
                of("proofChecker", () -> ZitadelProofCheckerContract.verify(
                        new ZitadelHttpSignatureChecker(List.of(SIGNER.publicKey())),
                        new ZitadelClaims(Map.of()), () -> sender.prove(request, null, null))),
                of("stateStep", () -> ZitadelAuthorizeStepContract
                        .verify(new ZitadelStateStep(com.zitadel.auth.port.ZitadelRandom.secure()))),
                of("pkceStep", () -> ZitadelAuthorizeStepContract
                        .verify(new ZitadelPkceStep(com.zitadel.auth.port.ZitadelRandom.secure()))),
                of("issuerStep", () -> ZitadelAuthorizeStepContract.verify(new ZitadelIssuerStep())),
                of("resourceStep", () -> ZitadelAuthorizeStepContract.verify(new ZitadelResourceStep(
                        List.of(com.zitadel.auth.identifier.ZitadelResourceUrl.of("https://api.example.com"))))),
                of("assuranceStep", () -> ZitadelAuthorizeStepContract.verify(new ZitadelAssuranceStep(
                        new ZitadelAssurance(false, null, null), List.of("mfa")))));
    }

    @ParameterizedTest
    @MethodSource
    void proofAndStepContracts(Executable contract) {
        assertDoesNotThrow(contract);
    }

    static Stream<Named<Executable>> sessionContracts() {
        return Stream.of(
                of("cookieSession", () -> ZitadelUserSessionSourceContract.verify(new ZitadelCookieSession(
                        new ZitadelSealer(List.of(SECRET)), new ZitadelLifetime(3600, 86_400), CLOCK, true))),
                of("sessionStore", () -> ZitadelUserSessionStoreContract.verify(new ZitadelMemoryStore())),
                of("sessionIndex", () -> ZitadelSessionIndexContract.verify(new ZitadelMemoryStore())),
                of("tokenStore", () -> ZitadelTokenStoreContract
                        .verify(new com.zitadel.auth.client.ZitadelMemoryTokenStore())));
    }

    @ParameterizedTest
    @MethodSource
    void sessionContracts(Executable contract) {
        assertDoesNotThrow(contract);
    }
}
