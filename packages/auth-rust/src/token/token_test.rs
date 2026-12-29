#![allow(clippy::unreadable_literal)]
use super::*;
use crate::auth::ZitadelAuth;
use crate::credential::ZitadelSealer;
use crate::credential::{ZitadelRefreshToken, ZitadelSecret};
use crate::dialect::{ZitadelV4Dialect, ZitadelV5Dialect};
use crate::grant::tests::client;
use crate::grant::{
    ZitadelAssertionGrant, ZitadelRevocation, ZitadelServiceGrant, ZitadelTokenRenewer,
    ZitadelTokenSet,
};
use crate::identifier::{ZitadelResourceUrl, ZitadelUserId};
use crate::port::ZitadelHttpClient;
use crate::proof::ZitadelDPoPSender;
use crate::session::tests::web_config;
use crate::testkit::{
    ZitadelFakeIssuer, ZitadelFixedClock, ZitadelScriptedTransport, ec_signer, services,
};
use bytes::Bytes;
use serde_json::{Value, json};

const API: &str = "https://api.example.com";
const PAYROLL: &str = "https://payroll.example.com";
const NOW: u64 = 1_700_000_000;

fn resource(address: &str) -> ZitadelResourceUrl {
    address.parse().unwrap()
}

/// An application of a fake login server.
struct App {
    auth: ZitadelAuth,
    issuer: ZitadelFakeIssuer,
    clock: ZitadelFixedClock,
    services: ZitadelServices,
}

impl App {
    fn new() -> Self {
        let clock = ZitadelFixedClock::at(NOW);
        let issuer = ZitadelFakeIssuer::new(clock.clone());
        let auth = ZitadelAuth::builder(web_config())
            .http_client(issuer.clone())
            .clock(clock.clone())
            .build()
            .unwrap();
        let services = services(issuer.clone(), clock.clone());
        Self {
            auth,
            issuer,
            clock,
            services,
        }
    }

    fn tokens(&self) -> ZitadelTokens {
        let (client, _) = client(&self.services);
        ZitadelTokens::new(
            ZitadelTokenRenewer::new(client, None, self.services.clone()),
            self.services.clone(),
            &ZitadelV4Dialect,
        )
    }

    fn token_calls(&self) -> usize {
        let calls = self.issuer.calls();
        calls.iter().filter(|path| *path == "/token").count()
    }
}

/// A login of `ada` that asked for [`PAYROLL`].
fn session(refresh_token: Option<&str>) -> ZitadelUserSession {
    let mut login = ZitadelTokenSet::new(ZitadelAccessToken::new("main"), NOW + 3600);
    login.refresh_token = refresh_token.map(ZitadelRefreshToken::new);
    let mut session =
        ZitadelUserSession::new("s".parse().unwrap(), "ada".parse().unwrap(), login, NOW);
    let held = ZitadelTokenSet::new(ZitadelAccessToken::new(""), 0);
    session.resources.insert(resource(PAYROLL), held);
    session
}

/// The tokens of a server whose token endpoint gives one answer.
fn answering(status: u16, answer: &Value, dialect: &dyn ZitadelDialect) -> ZitadelTokens {
    let transport = ZitadelScriptedTransport::default();
    let services = services(transport.clone(), ZitadelFixedClock::at(NOW));
    transport.answer(
        200,
        &json!({"issuer": "https://issuer.test", "token_endpoint": "https://issuer.test/token",
                "jwks_uri": "https://issuer.test/keys"}),
    );
    transport.answer(status, answer);
    let (client, _) = client(&services);
    ZitadelTokens::new(
        ZitadelTokenRenewer::new(client, None, services.clone()),
        services,
        dialect,
    )
    .login_url("https://app.test/auth/login".parse().unwrap())
}

/// The result of asking for [`PAYROLL`] when the server gives this token.
async fn renewed(
    access: &str,
    project: Option<&str>,
    dialect: &dyn ZitadelDialect,
    api: &ZitadelResourceUrl,
) -> std::result::Result<ZitadelUserSession, ZitadelResourceTokenError> {
    let answer = json!({"access_token": access, "token_type": "Bearer", "expires_in": 3600,
        "refresh_token": "rotated"});
    let mut session = session(Some("r"));
    let mut held = session.resources.remove(&resource(PAYROLL)).unwrap();
    held.project = project.map(|p| p.parse().unwrap());
    session.resources.insert(api.clone(), held);
    answering(200, &answer, dialect)
        .access_token_for(&session, api)
        .await
}

async fn signed(claims: Value) -> String {
    let issuer = ZitadelFakeIssuer::new(ZitadelFixedClock::at(NOW));
    issuer.sign("at+jwt", &claims).await
}

mod service_tokens_are_cached_until_they_expire {
    use super::*;

    #[tokio::test]
    async fn sources_share_one_token() {
        let app = App::new();
        let source = app.auth.service_tokens(Vec::new(), vec![resource(API)]);
        let first = source.token().await.unwrap();
        let other = app.auth.service_tokens(Vec::new(), vec![resource(API)]);

        for again in [&source, &other] {
            assert_eq!(again.token().await.unwrap().reveal(), first.reveal());
        }

        assert_eq!(app.token_calls(), 1);
    }

    #[tokio::test]
    async fn rejects_the_cancelled_wait_and_keeps_the_fetch_for_the_other_callers() {
        let app = App::new();
        let source = Arc::new(app.auth.service_tokens(Vec::new(), vec![resource(API)]));
        let cancelled = tokio::spawn({
            let source = Arc::clone(&source);
            async move { source.token().await }
        });
        let other = tokio::spawn({
            let source = Arc::clone(&source);
            async move { source.token().await }
        });

        cancelled.abort();

        assert!(matches!(cancelled.await, Err(error) if error.is_cancelled()));
        let token = other.await.unwrap().unwrap();
        assert_ne!(token.reveal(), "");
        assert_eq!(app.token_calls(), 1);
    }

    #[tokio::test]
    async fn an_expired_token_is_replaced() {
        let app = App::new();
        let source = app.auth.service_tokens(Vec::new(), vec![resource(API)]);
        let first = source.token().await.unwrap();

        app.clock.advance(Duration::from_hours(2));

        assert_ne!(source.token().await.unwrap().reveal(), first.reveal());
        assert_eq!(app.token_calls(), 2);
    }

    /// A source at the time 1000 whose server gives `a`, then `b`.
    struct Scripted {
        source: ZitadelServiceTokenSource,
        clock: ZitadelFixedClock,
        services: ZitadelServices,
    }

    fn scripted(expires_in: Option<u64>) -> Scripted {
        let transport = ZitadelScriptedTransport::default();
        let clock = ZitadelFixedClock::at(1000);
        let services = services(transport.clone(), clock.clone());
        transport.answer(
            200,
            &json!({"issuer": "https://issuer.test",
                "token_endpoint": "https://issuer.test/token",
                "jwks_uri": "https://issuer.test/keys"}),
        );
        for token in ["a", "b"] {
            let mut answer = json!({"access_token": token, "token_type": "Bearer"});
            if let Some(life) = expires_in {
                answer["expires_in"] = json!(life);
            }
            transport.answer(200, &answer);
        }
        let (client, _) = client(&services);
        let source = ZitadelServiceTokenSource::new(
            client,
            ZitadelServiceGrant::default(),
            Some(sealer()),
            services.clone(),
            "",
        );
        Scripted {
            source,
            clock,
            services,
        }
    }

    fn sealer() -> ZitadelSealer {
        ZitadelSealer::new(&[ZitadelSecret::new("s".repeat(32))]).unwrap()
    }

    async fn cached(services: &ZitadelServices) -> Option<Value> {
        let key = format!(
            "zitadel:token:{}",
            crate::jose::encode(&crate::jose::sha256(b""))
        );
        let value = services.cache.get(&key).await.unwrap()?;
        let plain = sealer()
            .open(
                ZitadelServiceTokenSource::PURPOSE,
                std::str::from_utf8(&value).unwrap(),
            )
            .unwrap();
        serde_json::from_slice(&plain).ok()
    }

    /// Other libraries read this value from a shared cache.
    #[tokio::test]
    async fn has_the_form_and_the_key_that_all_libraries_share() {
        let world = scripted(Some(120));
        world.source.token().await.unwrap();

        let value = cached(&world.services).await.unwrap();

        assert_eq!(
            value,
            json!({"Token": "a", "Expires": "1970-01-01T00:18:40Z"})
        );
    }

    #[tokio::test]
    async fn fetches_once_and_again_shortly_before_expiry() {
        let world = scripted(Some(120));
        world.source.token().await.unwrap();

        world.clock.advance(Duration::from_secs(89));
        assert_eq!(world.source.token().await.unwrap().reveal(), "a");
        world.clock.advance(Duration::from_secs(1));

        assert_eq!(world.source.token().await.unwrap().reveal(), "b");
    }

    /// A cache that keeps nothing, and cannot store a token.
    struct Broken;

    #[async_trait::async_trait]
    impl crate::port::ZitadelCache for Broken {
        async fn get(&self, _: &str) -> crate::failure::Result<Option<bytes::Bytes>> {
            Ok(None)
        }
        async fn put(&self, key: &str, _: bytes::Bytes, _: Duration) -> crate::failure::Result<()> {
            if key.starts_with("zitadel:token:") {
                return Err(ZitadelAuthError::TryAgain);
            }
            Ok(())
        }
        async fn add_if_absent(&self, _: &str, _: Duration) -> crate::failure::Result<bool> {
            Ok(true)
        }
        async fn add_within_limit(
            &self,
            _: &str,
            _: Duration,
            _: &crate::port::ZitadelQuota,
        ) -> crate::failure::Result<crate::port::ZitadelAddOutcome> {
            Ok(crate::port::ZitadelAddOutcome::Added)
        }
    }

    #[tokio::test]
    async fn a_failing_cache_does_not_lose_the_token() {
        let app = App::new();
        let mut services = app.services.clone();
        services.cache = std::sync::Arc::new(Broken);
        let (client, _) = client(&services);
        let source = ZitadelServiceTokenSource::new(
            client,
            ZitadelServiceGrant::default(),
            Some(sealer()),
            services,
            "",
        );

        let first = source.token().await.unwrap();

        assert_eq!(source.token().await.unwrap().reveal(), first.reveal());
        assert_eq!(app.token_calls(), 1);
    }

    #[tokio::test]
    async fn a_token_about_to_end_is_not_cached() {
        let world = scripted(Some(30));

        world.source.token().await.unwrap();

        assert_eq!(cached(&world.services).await, None);
    }

    #[tokio::test]
    async fn a_token_without_a_lifetime_lives_60_seconds_and_is_not_shared() {
        let world = scripted(None);
        world.source.token().await.unwrap();
        assert_eq!(cached(&world.services).await, None);

        world.clock.advance(Duration::from_secs(29));
        assert_eq!(world.source.token().await.unwrap().reveal(), "a");
        world.clock.advance(Duration::from_secs(1));

        assert_eq!(world.source.token().await.unwrap().reveal(), "b");
    }

    #[tokio::test]
    async fn a_token_that_has_already_expired_is_not_reused() {
        let world = scripted(Some(0));
        world.source.token().await.unwrap();

        assert_eq!(world.source.token().await.unwrap().reveal(), "b");
        assert_eq!(cached(&world.services).await, None);
    }
}

mod assertion_and_revoke {
    use super::*;

    #[tokio::test]
    async fn an_assertion_gets_a_token() {
        let app = App::new();
        let robot: ZitadelUserId = "robot".parse().unwrap();
        let source = app
            .auth
            .assertion_tokens(&robot, ec_signer(), Vec::new(), Vec::new());

        assert_ne!(source.token().await.unwrap().reveal(), "");
    }

    #[tokio::test]
    async fn an_assertion_token_belongs_to_its_signer_and_scopes() {
        let app = App::new();
        let robot: ZitadelUserId = "robot".parse().unwrap();
        let first = app
            .auth
            .assertion_tokens(&robot, ec_signer(), Vec::new(), Vec::new());
        let other = app
            .auth
            .assertion_tokens(&robot, ec_signer(), Vec::new(), Vec::new());
        let scoped = app.auth.assertion_tokens(
            &robot,
            ec_signer(),
            vec!["openid".parse().unwrap()],
            Vec::new(),
        );

        let token = first.token().await.unwrap();

        assert_ne!(other.token().await.unwrap().reveal(), token.reveal());
        assert_ne!(scoped.token().await.unwrap().reveal(), token.reveal());
    }

    /// A user ID is never empty, and the grant refuses an empty subject.
    #[tokio::test]
    async fn an_empty_subject_is_refused() {
        let app = App::new();
        assert!("".parse::<ZitadelUserId>().is_err());
        let (client, _) = client(&app.services);
        let grant = ZitadelAssertionGrant::new(
            ec_signer(),
            "",
            ZitadelFakeIssuer::ISSUER.parse().unwrap(),
            Vec::new(),
            app.services.clone(),
        );
        let nobody = ZitadelServiceTokenSource::new(client, grant, None, app.services.clone(), "");

        let error = nobody.token().await.unwrap_err();

        assert_eq!(error.code().as_str(), "config_invalid");
    }

    #[tokio::test]
    async fn a_token_is_revoked() {
        let app = App::new();
        let (client, _) = client(&app.services);

        ZitadelRevocation::new(client).revoke("r").await.unwrap();

        assert_eq!(app.issuer.revoked(), ["r"]);
    }
}

mod access_token_for_another_api {
    use super::*;

    async fn code(session: ZitadelUserSession) -> &'static str {
        let app = App::new();
        let error = app
            .tokens()
            .access_token_for(&session, &resource(PAYROLL))
            .await
            .unwrap_err();
        error.code().as_str()
    }

    #[tokio::test]
    async fn needs_a_refresh_token() {
        assert_eq!(code(session(None)).await, "login_required");
    }

    #[tokio::test]
    async fn with_a_refused_refresh_token() {
        assert_eq!(code(session(Some("unknown"))).await, "renewal_refused");
    }

    #[tokio::test]
    async fn a_token_that_is_still_good_is_kept() {
        let app = App::new();
        let api = resource(PAYROLL);
        let mut held = session(Some("unknown"));
        let set = ZitadelTokenSet::new(ZitadelAccessToken::new("payroll"), NOW + 3600);
        held.resources.insert(api.clone(), set);

        let next = app.tokens().access_token_for(&held, &api).await.unwrap();

        assert_eq!(next.resources[&api].access_token.reveal(), "payroll");
    }

    #[tokio::test]
    async fn a_token_without_a_lifetime_is_kept() {
        let app = App::new();
        let api = resource(PAYROLL);
        let mut held = session(Some("unknown"));
        let set = ZitadelTokenSet::new(ZitadelAccessToken::new("payroll"), 0);
        held.resources.insert(api.clone(), set);

        let next = app.tokens().access_token_for(&held, &api).await.unwrap();

        assert_eq!(next.resources[&api].access_token.reveal(), "payroll");
    }

    /// The server is asked for the granted scopes of this API.
    #[tokio::test]
    async fn a_new_token_asks_for_its_granted_scopes() {
        let transport = ZitadelScriptedTransport::default();
        let services = services(transport.clone(), ZitadelFixedClock::at(NOW));
        transport.answer(
            200,
            &json!({"issuer": "https://issuer.test",
                "token_endpoint": "https://issuer.test/token",
                "jwks_uri": "https://issuer.test/keys"}),
        );
        transport.answer(200, &json!({"access_token": "a", "token_type": "Bearer"}));
        let (client, _) = client(&services);
        let tokens = ZitadelTokens::new(
            ZitadelTokenRenewer::new(client, None, services.clone()),
            services,
            &ZitadelV4Dialect,
        );
        let mut held = session(Some("r"));
        let set = held.resources.get_mut(&resource(PAYROLL)).unwrap();
        set.scopes = vec!["orders".parse().unwrap()];

        tokens
            .access_token_for(&held, &resource(PAYROLL))
            .await
            .unwrap();

        let requests = transport.requests();
        assert!(requests.last().unwrap().2.contains("scope=orders"));
    }
}

mod access_token_for_refuses_a_resource_that_the_login_did_not_ask_for {
    use super::*;

    async fn code(address: &str) -> &'static str {
        let app = App::new();
        let error = app
            .tokens()
            .access_token_for(&session(Some("r")), &resource(address))
            .await
            .unwrap_err();
        error.code().as_str()
    }

    #[tokio::test]
    async fn another_api() {
        assert_eq!(code("https://other.example.com").await, "config_invalid");
    }

    #[tokio::test]
    async fn another_spelling_of_the_api() {
        let spelled = "https://payroll.example.com/";
        assert_eq!(code(spelled).await, "config_invalid");
    }
}

mod access_token_for_checks_the_audience_of_a_new_token {
    use super::*;

    async fn check(project: Option<&str>, claims: Option<Value>, refused: bool) {
        let payroll = resource(PAYROLL);
        let access = match claims {
            Some(claims) => signed(claims).await,
            None => "opaque-token".to_owned(),
        };
        let result = renewed(&access, project, &ZitadelV4Dialect, &payroll).await;
        let next = match result {
            Ok(next) => {
                assert!(!refused);
                assert_eq!(next.resources[&payroll].access_token.reveal(), access);
                next
            }
            Err(error) => {
                assert!(refused);
                assert_eq!(error.code().as_str(), "token_invalid");
                let next = *error.session.unwrap();
                assert_eq!(next.resources[&payroll].access_token.reveal(), "");
                next
            }
        };
        assert_eq!(next.tokens.access_token.reveal(), access);
        assert_eq!(next.tokens.refresh_token.unwrap().reveal(), "rotated");
    }

    #[tokio::test]
    async fn the_resource() {
        check(None, Some(json!({"aud": [PAYROLL]})), false).await;
    }

    #[tokio::test]
    async fn another_resource() {
        check(None, Some(json!({"aud": API})), true).await;
    }

    #[tokio::test]
    async fn no_audience() {
        check(None, Some(json!({"sub": "ada"})), true).await;
    }

    #[tokio::test]
    async fn the_project() {
        check(Some("287456"), Some(json!({"aud": ["287456"]})), false).await;
    }

    #[tokio::test]
    async fn another_project() {
        check(Some("287456"), Some(json!({"aud": [PAYROLL, "1"]})), true).await;
    }

    #[tokio::test]
    async fn another_resource_on_zitadel_v5() {
        let payroll = resource(PAYROLL);
        let access = signed(json!({"aud": "https://other.example", "sub": "ada"})).await;

        let result = renewed(&access, None, &ZitadelV5Dialect, &payroll).await;

        assert_eq!(result.unwrap_err().code().as_str(), "token_invalid");
    }

    #[tokio::test]
    async fn an_opaque_token() {
        check(None, None, false).await;
    }
}

#[tokio::test]
async fn only_zitadel_v4_names_the_project_and_replaces_the_access_token() {
    let payroll = resource(PAYROLL);
    let access = signed(json!({"aud": [PAYROLL]})).await;

    let next = renewed(&access, Some("287456"), &ZitadelV5Dialect, &payroll)
        .await
        .unwrap();

    assert_eq!(next.tokens.access_token.reveal(), "main");
    assert_eq!(next.resources[&payroll].access_token.reveal(), access);
}

#[tokio::test]
async fn resource_vector_audiences() {
    for case in json_resources()
        .pointer("/audience")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let dialect: &dyn ZitadelDialect = if case["dialect"] == "v5" {
            &ZitadelV5Dialect
        } else {
            &ZitadelV4Dialect
        };
        let api = resource(case["resource"].as_str().unwrap());
        let access = signed(json!({"aud": case["aud"]})).await;
        let result = renewed(&access, case["project"].as_str(), dialect, &api).await;
        assert_eq!(
            Some(result.is_ok()),
            case["accepted"].as_bool(),
            "{}",
            case["name"]
        );
    }
}

mod a_resource_without_a_grant_on_nextgen_needs_a_login {
    use super::*;

    const LOGIN: &str = "https://app.test/auth/login?resource=https%3A%2F%2Fpayroll.example.com";

    async fn refused(dialect: &dyn ZitadelDialect, held: &str, refusal: &str) -> ZitadelAuthError {
        let mut session = session(Some("r"));
        let set = ZitadelTokenSet::new(ZitadelAccessToken::new(held), 1);
        session.resources.insert(resource(PAYROLL), set);
        let answer = json!({"error": refusal, "error_description": "why"});
        let error = answering(400, &answer, dialect)
            .access_token_for(&session, &resource(PAYROLL))
            .await
            .unwrap_err();
        error.error
    }

    /// The login that is needed, with what the server said.
    fn assert_login(error: ZitadelAuthError) {
        let ZitadelAuthError::LoginRequired { login_url, server } = error else {
            panic!("{error}");
        };
        assert_eq!(login_url.unwrap().to_string(), LOGIN);
        let (refused, why) = *server.unwrap();
        assert_eq!(refused, "invalid_target");
        assert_eq!(why.as_deref(), Some("why"));
    }

    fn assert_refused(error: ZitadelAuthError, refusal: &str) {
        let ZitadelAuthError::ServerRefused { server_error, .. } = error else {
            panic!("{error}");
        };
        assert_eq!(server_error.as_deref(), Some(refusal));
    }

    #[tokio::test]
    async fn the_first_token() {
        assert_login(refused(&ZitadelV5Dialect, "", "invalid_target").await);
    }

    /// The grant can also end after the first token.
    #[tokio::test]
    async fn a_later_token() {
        assert_login(refused(&ZitadelV5Dialect, "old", "invalid_target").await);
    }

    #[tokio::test]
    async fn another_refusal_on_nextgen() {
        let error = refused(&ZitadelV5Dialect, "", "invalid_scope").await;
        assert_refused(error, "invalid_scope");
    }

    #[tokio::test]
    async fn zitadel_v4() {
        let error = refused(&ZitadelV4Dialect, "", "invalid_target").await;
        assert_refused(error, "invalid_target");
    }
}

/// A login server that gives a new token for each request, bound when it has a proof.
#[derive(Clone, Default)]
struct Issuing(Arc<std::sync::atomic::AtomicUsize>);

#[async_trait]
impl ZitadelHttpClient for Issuing {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let at = |path: &str| format!("https://issuer.test{path}");
        let body = if request.uri().path().starts_with("/.well-known/") {
            json!({"issuer": "https://issuer.test", "token_endpoint": at("/token"),
                "jwks_uri": at("/keys"), "dpop_signing_alg_values_supported": ["ES256"]})
        } else {
            let n = self.0.fetch_add(1, std::sync::atomic::Ordering::SeqCst);
            let kind = if request.headers().contains_key("dpop") {
                "DPoP"
            } else {
                "Bearer"
            };
            json!({"access_token": format!("at-{n}"), "token_type": kind, "expires_in": 600})
        };
        Ok(http::Response::new(Bytes::from(body.to_string())))
    }
}

#[tokio::test]
async fn bound_tokens_are_not_shared_between_keys() {
    let clock = ZitadelFixedClock::at(NOW);
    let services = services(Issuing::default(), clock);
    let sealer = ZitadelSealer::new(&[ZitadelSecret::new("s".repeat(32))]).unwrap();
    let with = async |sender: Option<&ZitadelDPoPSender>| {
        let (mut client, _) = client(&services);
        if let Some(sender) = sender {
            client = client.proof_sender(Arc::new(sender.clone()));
        }
        let grant = ZitadelServiceGrant::default();
        let sealer = Some(sealer.clone());
        let source =
            ZitadelServiceTokenSource::new(client, grant, sealer, services.clone(), "app\0\0");
        source.token().await.unwrap().reveal().to_owned()
    };
    let key = || ZitadelDPoPSender::new(ec_signer()).unwrap();
    let (first, second) = (key(), key());
    let bearer = with(None).await;
    let bound = with(Some(&first)).await;
    assert_ne!(bound, bearer);
    assert_ne!(with(Some(&second)).await, bound);
    assert_eq!(with(Some(&first)).await, bound);
    assert_eq!(with(None).await, bearer);
}

#[tokio::test]
async fn keeps_the_cached_token_of_each_issuer_apart() {
    let clock = ZitadelFixedClock::at(NOW);
    let services = services(Issuing::default(), clock);
    let sealer = ZitadelSealer::new(&[ZitadelSecret::new("s".repeat(32))]).unwrap();
    let token = async |head: &str| {
        let (client, _) = client(&services);
        ZitadelServiceTokenSource::bound(
            client,
            ZitadelServiceGrant::default(),
            Some(sealer.clone()),
            services.clone(),
            head,
            "\0\0",
        )
        .token()
        .await
        .unwrap()
        .reveal()
        .to_owned()
    };
    let first = token("https://a.test\napp").await;
    assert_ne!(token("https://b.test\napp").await, first);
}

fn json_resources() -> serde_json::Value {
    serde_json::json!({ "audience": serde_json::Value::Array(vec![serde_json::json!({ "accepted": serde_json::Value::Bool(true), "aud": serde_json::Value::Array(vec![serde_json::Value::from("287456")]), "dialect": serde_json::Value::from("v4"), "name": serde_json::Value::from("v4 with a project"), "project": serde_json::Value::from("287456"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(false), "aud": serde_json::Value::Array(vec![serde_json::Value::from("https://payroll.example.com")]), "dialect": serde_json::Value::from("v4"), "name": serde_json::Value::from("v4 with a project, only the resource"), "project": serde_json::Value::from("287456"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(true), "aud": serde_json::Value::Array(vec![serde_json::Value::from("https://payroll.example.com")]), "dialect": serde_json::Value::from("v4"), "name": serde_json::Value::from("v4 without a project"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(false), "aud": serde_json::Value::Array(vec![serde_json::Value::from("287456")]), "dialect": serde_json::Value::from("v4"), "name": serde_json::Value::from("v4 without a project, another audience"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(false), "aud": serde_json::Value::Array(vec![serde_json::Value::from("287456")]), "dialect": serde_json::Value::from("v5"), "name": serde_json::Value::from("v5 ignores the project"), "project": serde_json::Value::from("287456"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(false), "aud": serde_json::Value::Array(vec![serde_json::Value::from("https://payroll.example.com/")]), "dialect": serde_json::Value::from("v5"), "name": serde_json::Value::from("a slash is another address"), "resource": serde_json::Value::from("https://payroll.example.com") })]), "payloads": serde_json::Value::Array(vec![serde_json::json!({ "json": serde_json::json!({ "id": serde_json::Value::from("s1"), "user_id": serde_json::Value::from("ada"), "tokens": serde_json::json!({ "access_token": serde_json::Value::from("access-1"), "expires_at": serde_json::Value::from(1700003600), "refresh_token": serde_json::Value::from("refresh-1") }), "resources": serde_json::json!({ "https://api.example.com": serde_json::json!({ "access_token": serde_json::Value::from("access-2"), "expires_at": serde_json::Value::from(1700003600) }), "https://calendar.example.com": serde_json::json!({}), "https://payroll.example.com": serde_json::json!({ "project": serde_json::Value::from("287456") }) }), "created_at": serde_json::Value::from(1700000000), "last_used": serde_json::Value::from(1700000000) }), "name": serde_json::Value::from("session"), "now": serde_json::Value::from(1700000000), "purpose": serde_json::Value::from("session"), "sealed": serde_json::Value::from("AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ") }), serde_json::json!({ "json": serde_json::Value::Array(vec![serde_json::json!({ "state": serde_json::Value::from("state-1"), "nonce": serde_json::Value::from("nonce-1"), "verifier": serde_json::Value::from("verifier-1"), "return_to": serde_json::Value::from("/home"), "created_at": serde_json::Value::from(1700000000), "resources": serde_json::Value::Array(vec![serde_json::Value::from("https://calendar.example.com"), serde_json::Value::from("https://payroll.example.com")]), "projects": serde_json::json!({ "https://payroll.example.com": serde_json::Value::from("287456") }) })]), "name": serde_json::Value::from("login attempts"), "now": serde_json::Value::from(1700000000), "purpose": serde_json::Value::from("attempt"), "sealed": serde_json::Value::from("AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o") })]), "secret": serde_json::Value::from("0123456789abcdef0123456789abcdef") })
}

mod a_revoked_service_token {
    use super::*;
    use crate::grant::ZitadelTokenClient;
    use crate::port::{ZitadelAddOutcome, ZitadelCache, ZitadelQuota};
    use std::sync::atomic::{AtomicBool, Ordering};
    use std::sync::{Mutex, PoisonError};

    /// A cache that can fail, and that can revoke a token before it stores a value.
    struct Hooked {
        inner: Arc<dyn ZitadelCache>,
        broken: AtomicBool,
        revoke: Mutex<Option<ZitadelTokenClient>>,
        stored: Mutex<String>,
    }

    #[async_trait::async_trait]
    impl ZitadelCache for Hooked {
        async fn get(&self, key: &str) -> Result<Option<Bytes>> {
            if self.broken.load(Ordering::SeqCst) && key.starts_with("zitadel:token:") {
                return Err(ZitadelAuthError::TryAgain);
            }
            self.inner.get(key).await
        }
        async fn put(&self, key: &str, value: Bytes, life: Duration) -> Result<()> {
            if self.broken.load(Ordering::SeqCst) && key.starts_with("zitadel:token:") {
                return Err(ZitadelAuthError::TryAgain);
            }
            let revoke = if key.starts_with("zitadel:token:") {
                self.revoke
                    .lock()
                    .unwrap_or_else(PoisonError::into_inner)
                    .take()
            } else {
                None
            };
            if let Some(client) = revoke {
                key.clone_into(&mut self.stored.lock().unwrap_or_else(PoisonError::into_inner));
                client.revoke("a").await?;
            }
            self.inner.put(key, value, life).await
        }
        async fn add_if_absent(&self, key: &str, life: Duration) -> Result<bool> {
            self.inner.add_if_absent(key, life).await
        }
        async fn add_within_limit(
            &self,
            key: &str,
            life: Duration,
            quota: &ZitadelQuota,
        ) -> Result<ZitadelAddOutcome> {
            self.inner.add_within_limit(key, life, quota).await
        }
    }

    struct World {
        transport: ZitadelScriptedTransport,
        cache: Arc<Hooked>,
        services: ZitadelServices,
    }

    impl World {
        fn new() -> Self {
            let transport = ZitadelScriptedTransport::default();
            let mut services = services(transport.clone(), ZitadelFixedClock::at(1000));
            let cache = Arc::new(Hooked {
                inner: Arc::clone(&services.cache),
                broken: AtomicBool::new(false),
                revoke: Mutex::default(),
                stored: Mutex::default(),
            });
            services.cache = cache.clone();
            transport.answer(
                200,
                &json!({"issuer": "https://issuer.test",
                    "token_endpoint": "https://issuer.test/token",
                    "revocation_endpoint": "https://issuer.test/revoke",
                    "jwks_uri": "https://issuer.test/keys"}),
            );
            Self {
                transport,
                cache,
                services,
            }
        }

        fn answers(&self, token: &str) {
            self.transport.answer(
                200,
                &json!({"access_token": token, "token_type": "Bearer", "expires_in": 3600}),
            );
        }

        fn source(&self, client: &ZitadelTokenClient) -> ZitadelServiceTokenSource {
            let sealer = ZitadelSealer::new(&[ZitadelSecret::new("s".repeat(32))]).unwrap();
            ZitadelServiceTokenSource::new(
                client.clone(),
                ZitadelServiceGrant::default(),
                Some(sealer),
                self.services.clone(),
                "",
            )
        }
    }

    #[tokio::test]
    async fn leaves_the_source_and_the_cache() {
        let world = World::new();
        let (client, _) = client(&world.services);
        let source = world.source(&client);
        world.answers("a");
        source.token().await.unwrap();
        world.transport.answer(200, &json!({}));
        client.revoke("other").await.unwrap();
        let (second, _) = super::client(&world.services);
        assert_eq!(world.source(&second).token().await.unwrap().reveal(), "a");
        world.transport.answer(200, &json!({}));
        client.revoke("a").await.unwrap();

        world.answers("b");
        let (third, _) = super::client(&world.services);
        assert_eq!(world.source(&third).token().await.unwrap().reveal(), "b");
        assert_eq!(source.token().await.unwrap().reveal(), "b");
    }

    #[tokio::test]
    async fn is_revoked_at_the_server_though_the_cache_fails() {
        let world = World::new();
        let (client, _) = client(&world.services);
        let source = world.source(&client);
        world.answers("a");
        source.token().await.unwrap();
        world.cache.broken.store(true, Ordering::SeqCst);
        world.transport.answer(200, &json!({}));

        client.revoke("a").await.unwrap();

        world.answers("b");
        assert_eq!(source.token().await.unwrap().reveal(), "b");
    }

    #[tokio::test]
    async fn does_not_stay_in_the_cache_when_it_is_revoked_while_it_is_stored() {
        let world = World::new();
        let (client, _) = client(&world.services);
        let source = world.source(&client);
        world.answers("a");
        world.transport.answer(200, &json!({}));
        *world.cache.revoke.lock().unwrap() = Some(client.clone());

        source.token().await.unwrap();

        let key = world.cache.stored.lock().unwrap().clone();
        let value = world.cache.get(&key).await.unwrap();
        assert_eq!(value, Some(Bytes::new()));
    }
}

mod session_token {
    use super::*;

    #[tokio::test]
    async fn gives_the_token_of_a_session() {
        let app = App::new();
        let login = session(None);

        let token = app.tokens().session(&login).token().await.unwrap();

        assert_eq!(token.reveal(), "main");
    }
}
