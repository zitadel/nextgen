use super::*;
use crate::auth::ZitadelAuth;
use crate::authorize::{
    ZitadelAssurance, ZitadelAssuranceStep, ZitadelIssuerStep, ZitadelPkceStep,
    ZitadelResourceStep, ZitadelStateStep,
};
use crate::credential::{
    ZitadelPublicCredential, ZitadelSealer, ZitadelSecret, ZitadelSecretCredential,
};
use crate::dialect::{ZitadelPrincipal, ZitadelV4Dialect, ZitadelV5Dialect};
use crate::failure::Result;
use crate::grant::{
    ZitadelAssertionGrant, ZitadelCodeGrant, ZitadelRefreshGrant, ZitadelServiceGrant,
};
use crate::jose::ZitadelPemDecrypter;
use crate::permission::ZitadelRoleDecider;
use crate::port::ZitadelServices;
use crate::port::{
    ZitadelMemoryCache, ZitadelMemoryLocker, ZitadelSystemClock, ZitadelTokioRuntime,
};
use crate::proof::{ZitadelHttpSignatureChecker, ZitadelHttpSignatureSender};
use crate::session::tests::web_config;
use crate::session::{ZitadelCookieSession, ZitadelMemoryStore, ZitadelStoredSession};
use crate::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock, ec_signer, services};
use async_trait::async_trait;
use url::Url;

const API: &str = "https://api.example.com";

mod port_contracts {
    use super::*;

    #[tokio::test]
    async fn memory_cache() {
        test_cache(Arc::new(ZitadelMemoryCache::default())).await;
    }

    #[tokio::test]
    async fn memory_locker() {
        let locker =
            ZitadelMemoryLocker::new(Arc::new(ZitadelTokioRuntime), Arc::new(ZitadelSystemClock));
        test_locker(Arc::new(locker)).await;
    }

    #[tokio::test]
    async fn system_clock() {
        test_clock(&ZitadelSystemClock).await;
    }

    #[tokio::test]
    async fn fixed_clock() {
        test_clock(&ZitadelFixedClock::at(1000)).await;
    }
}

/// A compact JWE with `RSA-OAEP-256` and `A256GCM` for this key.
mod key_contracts {
    use super::*;
    use crate::testkit::keys;

    #[tokio::test]
    async fn signer() {
        let signer = ec_signer();
        let algorithm = ZitadelStandardAlgorithms::all()
            .into_iter()
            .find(|a| a.name() == signer.public_key().algorithm())
            .unwrap();
        test_signer(&signer, algorithm.as_ref()).await;
    }

    #[tokio::test]
    async fn decrypter() {
        let decrypter = ZitadelPemDecrypter::from_pem(&keys::pem("rsa")).unwrap();
        let header = r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#;
        let token = keys::jwe("rsa", header, b"hello", keys::Jwe::default());
        test_decrypter(&decrypter, token.as_bytes(), b"hello").await;
    }
}

fn issuer_address() -> crate::identifier::ZitadelIssuer {
    ZitadelFakeIssuer::ISSUER.parse().unwrap()
}

mod credential_and_grant_contracts {
    use super::*;

    #[tokio::test]
    async fn public_credential() {
        test_credential(&ZitadelPublicCredential).await;
    }

    #[tokio::test]
    async fn secret_in_the_header() {
        let secret = ZitadelSecretCredential::new(ZitadelSecret::new("s".repeat(32)));
        test_credential(&secret).await;
    }

    #[tokio::test]
    async fn secret_in_the_body() {
        let secret = ZitadelSecretCredential::new(ZitadelSecret::new("s".repeat(32)));
        test_credential(&secret.in_body()).await;
    }

    #[tokio::test]
    async fn code_grant() {
        let redirect = Url::parse("https://app.example.com/cb").unwrap();
        test_grant(&ZitadelCodeGrant::new("c", "v", &redirect)).await;
    }

    #[tokio::test]
    async fn refresh_grant() {
        let token = ZitadelRefreshToken::new("r");
        test_grant(&ZitadelRefreshGrant::new(token)).await;
    }

    #[tokio::test]
    async fn service_grant() {
        test_grant(&ZitadelServiceGrant::default()).await;
    }

    #[tokio::test]
    async fn assertion_grant() {
        let clock = ZitadelFixedClock::at(1000);
        let services = services(ZitadelFakeIssuer::new(clock.clone()), clock);
        let assertion =
            ZitadelAssertionGrant::new(ec_signer(), "u", issuer_address(), Vec::new(), services);
        test_grant(&assertion).await;
    }
}

mod proof_and_step_contracts {
    use super::*;

    #[tokio::test]
    async fn proof_sender() {
        test_proof_sender(&ZitadelHttpSignatureSender::new(ec_signer())).await;
    }

    #[tokio::test]
    async fn proof_checker() {
        let signer = ec_signer();
        let key = signer.public_key().clone();
        let sender = ZitadelHttpSignatureSender::new(signer);
        let checker = ZitadelHttpSignatureChecker::new([key], Arc::new(ZitadelSystemClock));
        let mut proven = Vec::new();
        for _ in 0..2 {
            let request = http::Request::get("https://api.example.com/orders")
                .body(Bytes::new())
                .unwrap();
            let request = sender.prove(request, None, None).await.unwrap();
            proven.push(request.into_parts());
        }
        let proven = std::sync::Mutex::new(proven);
        let claims = serde_json::from_value(serde_json::json!({})).unwrap();
        test_proof_checker(&checker, &claims, || proven.lock().unwrap().pop().unwrap()).await;
    }

    #[tokio::test]
    async fn state_step() {
        test_authorize_step(&ZitadelStateStep::new("state", "nonce")).await;
    }

    #[tokio::test]
    async fn pkce_step() {
        test_authorize_step(&ZitadelPkceStep::new("verifier")).await;
    }

    #[tokio::test]
    async fn issuer_step() {
        test_authorize_step(&ZitadelIssuerStep::new(issuer_address(), false)).await;
    }

    #[tokio::test]
    async fn resource_step() {
        test_authorize_step(&ZitadelResourceStep::new(vec![API.parse().unwrap()])).await;
    }

    #[tokio::test]
    async fn assurance_step() {
        let assurance = ZitadelAssuranceStep::new(ZitadelAssurance::new(), Vec::new());
        test_authorize_step(&assurance).await;
    }
}

mod session_contracts {
    use super::*;

    fn parts() -> (
        ZitadelServices,
        ZitadelSealer,
        crate::config::ZitadelLifetime,
        Url,
    ) {
        let clock = ZitadelFixedClock::at(
            std::time::SystemTime::now()
                .duration_since(std::time::UNIX_EPOCH)
                .unwrap()
                .as_secs(),
        );
        let services = services(ZitadelFakeIssuer::new(clock.clone()), clock);
        let sealer = ZitadelSealer::new(&[ZitadelSecret::new("s".repeat(32))]).unwrap();
        let lifetime = crate::config::ZitadelLifetime::idle(Duration::from_secs(3600));
        let url = Url::parse("https://app.example.com/auth/callback").unwrap();
        (services, sealer, lifetime, url)
    }

    #[tokio::test]
    async fn cookie_source() {
        let (services, sealer, lifetime, url) = parts();
        let source = ZitadelCookieSession::new(sealer, lifetime, &url, services);
        test_session_source(&source).await;
    }

    #[tokio::test]
    async fn stored_source() {
        let (services, sealer, lifetime, url) = parts();
        let store = ZitadelMemoryStore::default();
        let source = ZitadelStoredSession::new(store, sealer, lifetime, &url, services);
        test_session_source(&source).await;
    }

    #[tokio::test]
    async fn session_store() {
        test_session_store(&ZitadelMemoryStore::default()).await;
    }

    #[tokio::test]
    async fn session_index() {
        test_session_index(&ZitadelMemoryStore::default()).await;
    }
}

/// The check of the own resource server as a verifier.
struct Own(crate::resource::ZitadelProtectedResource);

#[async_trait]
impl ZitadelTokenVerifier for Own {
    async fn verify(
        &self,
        token: &ZitadelAccessToken,
        want: &ZitadelExpectation,
    ) -> Result<ZitadelPrincipal> {
        if want.audiences.iter().all(|a| a.as_str() != API) {
            return Err(crate::failure::ZitadelAuthError::token_invalid("aud"));
        }
        self.0.verify(token).await
    }
}

struct Keeping;

#[async_trait]
impl ZitadelTokenSource for Keeping {
    async fn token(&self) -> Result<ZitadelAccessToken> {
        Ok(ZitadelAccessToken::new("t"))
    }
}

struct Hook;

#[async_trait]
impl ZitadelLoginHook for Hook {
    async fn after_login(&self, session: ZitadelUserSession) -> Result<ZitadelUserSession> {
        Ok(session)
    }
}

mod application_contracts {
    use super::*;

    fn app() -> (ZitadelAuth, ZitadelFakeIssuer, ZitadelServices) {
        let clock = ZitadelFixedClock::at(1000);
        let issuer = ZitadelFakeIssuer::new(clock.clone());
        let auth = ZitadelAuth::builder(web_config())
            .http_client(issuer.clone())
            .clock(clock.clone())
            .build()
            .unwrap();
        (auth, issuer.clone(), services(issuer, clock))
    }

    #[tokio::test]
    async fn logout_receiver() {
        let (_, _, services) = app();
        let receiver = crate::logout::ZitadelBackChannelReceiver::new(
            issuer_address(),
            "client".parse().unwrap(),
            crate::metadata::ZitadelDiscovery::new(issuer_address(), services.clone()),
            Arc::default(),
            ZitadelStandardAlgorithms::all(),
            Arc::new(ZitadelMemoryStore::default()),
            services,
            60,
        );
        test_logout_receiver(&receiver).await;
    }

    #[tokio::test]
    async fn token_verifier() {
        let (auth, issuer, _) = app();
        let api = auth.resource(API.parse().unwrap());
        let user = ZitadelFakeUser::new("ada");
        let token = ZitadelAccessToken::new(issuer.access_token(&user, API, 3600).await);
        let want = ZitadelExpectation::new(issuer_address(), [API.parse().unwrap()]).unwrap();
        test_token_verifier(&Own(api), &token, &want).await;
    }

    #[tokio::test]
    async fn resource_guard() {
        let (auth, _, _) = app();
        test_guard(&auth.resource(API.parse().unwrap()).guard()).await;
    }

    #[tokio::test]
    async fn login_guard() {
        let (auth, _, _) = app();
        test_guard(auth.guards().login().unwrap().as_ref()).await;
    }

    #[tokio::test]
    async fn reject_guard() {
        let reject = crate::guard::ZitadelRejectGuard::new(Arc::new(ZitadelV5Dialect));
        test_guard(&reject).await;
    }

    #[tokio::test]
    async fn token_source() {
        test_token_source(&Keeping).await;
    }

    #[tokio::test]
    async fn login_hook() {
        test_login_hook(&Hook).await;
    }

    #[test]
    fn v4_dialect() {
        test_dialect(&ZitadelV4Dialect);
    }

    #[test]
    fn v5_dialect() {
        test_dialect(&ZitadelV5Dialect);
    }

    #[cfg(feature = "mcp")]
    #[tokio::test]
    async fn mcp_token_store() {
        use crate::client::ZitadelMemoryTokenStore;
        let clock = Arc::new(ZitadelSystemClock);
        test_token_store(Arc::new(ZitadelMemoryTokenStore::new(clock))).await;
    }

    #[cfg(feature = "mcp")]
    #[tokio::test]
    async fn mcp_registration() {
        use crate::client::ZitadelFixedRegistration;
        let issuer: crate::identifier::ZitadelIssuer = "https://login.test".parse().unwrap();
        let server = ZitadelServerMetadata::new(
            &issuer,
            "https://login.test/token".parse().unwrap(),
            "https://login.test/keys".parse().unwrap(),
        );
        let registration = ZitadelFixedRegistration::new(issuer, "app".parse().unwrap());
        test_registration(&registration, &server).await;
    }

    #[cfg(feature = "mcp")]
    #[tokio::test]
    async fn a_registered_credential_signs_a_token_request() {
        use crate::client::{ZitadelFixedRegistration, ZitadelRegistration as _};
        let issuer: crate::identifier::ZitadelIssuer = "https://login.test".parse().unwrap();
        let server = ZitadelServerMetadata::new(
            &issuer,
            "https://login.test/token".parse().unwrap(),
            "https://login.test/keys".parse().unwrap(),
        );
        let registration = ZitadelFixedRegistration::new(issuer, "app".parse().unwrap());
        let registered = registration.client(&server).await.unwrap().unwrap();
        test_credential(registered.credential.as_ref()).await;
    }
}

mod decider_contract {
    use super::*;

    fn questions() -> [ZitadelQuestion; 2] {
        let principal = ZitadelFakeUser::new("ada")
            .role("admin", "acme")
            .team("acme")
            .principal();
        ["admin", "owner"].map(|role| {
            let role = role.parse::<crate::identifier::ZitadelRole>().unwrap();
            ZitadelQuestion::new(
                principal.clone(),
                crate::permission::ZitadelSubject::Role(role),
            )
        })
    }

    #[tokio::test]
    async fn some_questions() {
        test_decider(&ZitadelRoleDecider, &questions()).await;
    }

    #[tokio::test]
    async fn no_question() {
        test_decider(&ZitadelRoleDecider, &[]).await;
    }
}

mod broken_contracts {
    use super::*;
    use crate::guard::ZitadelProceed;

    /// A cache that adds every key, also one that is present.
    struct AddsEveryKey(ZitadelMemoryCache);

    #[async_trait]
    impl ZitadelCache for AddsEveryKey {
        async fn get(&self, key: &str) -> Result<Option<Bytes>> {
            self.0.get(key).await
        }

        async fn put(&self, key: &str, value: Bytes, life: Duration) -> Result<()> {
            self.0.put(key, value, life).await
        }

        async fn add_if_absent(&self, _: &str, _: Duration) -> Result<bool> {
            Ok(true)
        }

        async fn add_within_limit(
            &self,
            key: &str,
            life: Duration,
            quota: &ZitadelQuota,
        ) -> Result<ZitadelAddOutcome> {
            self.0.add_within_limit(key, life, quota).await
        }
    }

    mod cache_contract {
        use super::*;

        #[tokio::test]
        #[should_panic(expected = "one of 1000 parallel adds wins")]
        async fn fails_for_an_implementation_that_breaks_a_rule() {
            test_cache(Arc::new(AddsEveryKey(ZitadelMemoryCache::default()))).await;
        }
    }

    /// A guard that lets every request through, without a caller.
    struct PassesEverything;

    #[async_trait]
    impl ZitadelGuard for PassesEverything {
        async fn decide(&self, _: ZitadelGuardRequest) -> ZitadelGuardResult {
            ZitadelGuardResult::Proceed(ZitadelProceed {
                principal: None,
                session: None,
                cookies: Vec::new(),
                headers: http::HeaderMap::new(),
            })
        }
    }

    mod guard_contract {
        use super::*;

        #[tokio::test]
        #[should_panic(expected = "passes without a caller")]
        async fn fails_for_an_implementation_that_breaks_a_rule() {
            test_guard(&PassesEverything).await;
        }
    }

    #[cfg(feature = "mcp")]
    mod token_store {
        use super::*;
        use crate::client::ZitadelMemoryTokenStore;

        /// A store that gives the value of a key on every take, and keeps it.
        struct GivesTwice(ZitadelMemoryTokenStore);

        #[async_trait]
        impl ZitadelTokenStore for GivesTwice {
            async fn get(&self, key: &str) -> Result<Option<Bytes>> {
                self.0.get(key).await
            }

            async fn put(&self, key: &str, value: Bytes, life: Option<Duration>) -> Result<()> {
                self.0.put(key, value, life).await
            }

            async fn take(&self, key: &str) -> Result<Option<Bytes>> {
                self.0.get(key).await
            }
        }

        #[tokio::test]
        #[should_panic(expected = "still there")]
        async fn a_store_that_gives_a_value_twice_is_refused() {
            let clock = Arc::new(ZitadelSystemClock);
            let store = GivesTwice(ZitadelMemoryTokenStore::new(clock));
            test_token_store(Arc::new(store)).await;
        }
    }
}
