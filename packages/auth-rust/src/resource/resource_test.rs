use super::*;
use crate::auth::ZitadelAuth;
use crate::config::ZitadelAuthConfig;
use crate::credential::{ZitadelSealer, ZitadelSecret};
use crate::guard::ZitadelGuardExt as _;
use crate::jose::{ZitadelClaims, ZitadelPublicKey, ZitadelSigner as _};
use crate::port::ZitadelClock as _;
use crate::port::ZitadelMemoryCache;
use crate::proof::{
    ZitadelDPoPChecker, ZitadelDPoPSender, ZitadelHttpSignatureChecker, ZitadelHttpSignatureSender,
    ZitadelProofSender as _, ZitadelReplayGuard,
};
use crate::testkit::{
    ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock, ZitadelScriptedTransport, ec_signer,
};
use http_body_util::BodyExt as _;
use serde_json::{Value, json};
use std::time::Duration;
use tower_layer::Layer as _;
use tower_service::Service;

const API: &str = "https://orders.example.com";
const NOW: u64 = 1_700_000_000;

struct App {
    auth: ZitadelAuth,
    issuer: ZitadelFakeIssuer,
    clock: ZitadelFixedClock,
}

fn app() -> App {
    let clock = ZitadelFixedClock::at(NOW);
    let issuer = ZitadelFakeIssuer::new(clock.clone());
    let variables = [
        ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
        ("ZITADEL_CLIENT_ID", "client"),
        (
            "ZITADEL_CLIENT_SECRET",
            "test-secret-test-secret-test-secret",
        ),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
        .http_client(issuer.clone())
        .clock(clock.clone())
        .build()
        .unwrap();
    App {
        auth,
        issuer,
        clock,
    }
}

impl App {
    fn resource(&self) -> ZitadelProtectedResource {
        self.auth.resource(API.parse().unwrap())
    }

    /// Claims of an access token of `ada`, changed by the entries of `change`. A null removes one.
    async fn token(&self, typ: &str, change: Value) -> String {
        let now = crate::port::unix_seconds(self.clock.now());
        let mut claims = json!({"iss": ZitadelFakeIssuer::ISSUER, "aud": API, "sub": "ada",
            "auth_time": now, "jti": "1", "exp": now + 60});
        for (name, value) in change.as_object().unwrap() {
            claims[name] = value.clone();
            if value.is_null() {
                claims.as_object_mut().unwrap().remove(name);
            }
        }
        self.issuer.sign(typ, &claims).await
    }
}

#[derive(Clone)]
struct Ok200;

impl Service<http::Request<ZitadelBody>> for Ok200 {
    type Response = http::Response<ZitadelBody>;
    type Error = Infallible;
    type Future = std::future::Ready<std::result::Result<Self::Response, Infallible>>;
    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }
    fn call(&mut self, request: http::Request<ZitadelBody>) -> Self::Future {
        let id = request
            .extensions()
            .get::<ZitadelPrincipal>()
            .map_or_else(String::new, |p| p.id.to_string());
        let body = ZitadelBody::from(Bytes::from(id));
        std::future::ready(Ok(http::Response::new(body)))
    }
}

struct Answer {
    status: u16,
    challenge: String,
    kind: String,
    body: Bytes,
}

async fn call(resource: &ZitadelProtectedResource, target: &str, headers: &[String]) -> Answer {
    let mut request = http::Request::get(target);
    for value in headers {
        request = request.header(header::AUTHORIZATION, value);
    }
    let request = request.body(ZitadelBody::empty()).unwrap();
    let mut service = resource.guard().into_layer().layer(Ok200);
    let response = service.call(request).await.unwrap();
    let text = |name| {
        response
            .headers()
            .get(name)
            .map_or_else(String::new, |v: &HeaderValue| {
                v.to_str().unwrap().to_owned()
            })
    };
    Answer {
        status: response.status().as_u16(),
        challenge: text(header::WWW_AUTHENTICATE),
        kind: text(header::CONTENT_TYPE),
        body: response.into_body().collect().await.unwrap().to_bytes(),
    }
}

fn bearer(token: &str) -> Vec<String> {
    vec![format!("Bearer {token}")]
}

#[derive(Clone, Copy)]
enum ServerError {
    Refused,
    Unreachable,
}

/// A verifier whose server fails.
struct Failing(ServerError);

#[async_trait]
impl ZitadelTokenVerifier for Failing {
    async fn verify(
        &self,
        _: &ZitadelAccessToken,
        _: &ZitadelExpectation,
    ) -> Result<ZitadelPrincipal> {
        Err(match self.0 {
            ServerError::Refused => {
                ZitadelAuthError::server_refused(Some("invalid_request".into()), None)
            }
            ServerError::Unreachable => ZitadelAuthError::unavailable(),
        })
    }
}

async fn ada(app: &App, audience: &str) -> Vec<String> {
    let user = ZitadelFakeUser::new("ada")
        .team("acme")
        .role("reader", "acme")
        .scope("orders:read");
    bearer(&app.issuer.access_token(&user, audience, 3600).await)
}

/// A token of a service.
async fn job(app: &App) -> Vec<String> {
    let claims = json!({"sub": "job", "client_id": "job", "auth_time": null});
    bearer(&app.token("at+jwt", claims).await)
}

fn scoped(app: &App, scope: &str) -> ZitadelProtectedResource {
    app.resource().scopes([scope.parse().unwrap()])
}

fn needs_role(app: &App, role: &str) -> ZitadelProtectedResource {
    app.resource().roles([role.parse().unwrap()])
}

/// The answer to these headers has this status and says this in its challenge.
async fn answers(
    resource: &ZitadelProtectedResource,
    target: &str,
    headers: &[String],
    status: u16,
    says: &str,
) {
    let answer = call(resource, target, headers).await;
    assert_eq!(answer.status, status, "{}", answer.challenge);
    assert!(answer.challenge.contains(says), "{}", answer.challenge);
}

/// The answer to the token of ada.
async fn of_ada(change: impl FnOnce(&App) -> ZitadelProtectedResource, status: u16, says: &str) {
    let app = app();
    let headers = ada(&app, API).await;
    answers(&change(&app), "/", &headers, status, says).await;
}
mod deciders {
    use super::*;
    use crate::permission::{ZitadelAnswer, ZitadelDecider, ZitadelQuestion};

    #[derive(Clone, Copy)]
    enum Verdict {
        Allow,
        Deny,
        Unavailable,
        Broken,
    }

    #[async_trait]
    impl ZitadelDecider for Verdict {
        async fn decide(&self, questions: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
            match self {
                Self::Allow => Ok(questions
                    .iter()
                    .map(|_| ZitadelAnswer::new(true, "test"))
                    .collect()),
                Self::Deny => Ok(questions
                    .iter()
                    .map(|_| ZitadelAnswer::new(false, "test"))
                    .collect()),
                Self::Unavailable => Err(ZitadelAuthError::unavailable()),
                Self::Broken => Err(ZitadelAuthError::config_invalid("decider")),
            }
        }

        fn answers_roles(&self) -> bool {
            true
        }

        fn answers_scopes(&self) -> bool {
            true
        }
    }

    fn deciding(verdict: Verdict) -> App {
        let clock = ZitadelFixedClock::at(NOW);
        let issuer = ZitadelFakeIssuer::new(clock.clone());
        let variables = [
            ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
            ("ZITADEL_CLIENT_ID", "client"),
            (
                "ZITADEL_CLIENT_SECRET",
                "test-secret-test-secret-test-secret",
            ),
        ]
        .map(|(k, v)| (k.into(), v.into()));
        let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
            .http_client(issuer.clone())
            .clock(clock.clone())
            .decider(verdict)
            .build()
            .unwrap();
        App {
            auth,
            issuer,
            clock,
        }
    }

    #[tokio::test]
    async fn refuses_a_scope_that_the_decider_refuses() {
        let app = deciding(Verdict::Deny);
        let headers = ada(&app, API).await;
        answers(
            &scoped(&app, "orders:read"),
            "/",
            &headers,
            403,
            "insufficient_scope",
        )
        .await;
    }

    #[tokio::test]
    async fn refuses_a_role_that_the_decider_refuses() {
        let app = deciding(Verdict::Deny);
        let headers = ada(&app, API).await;
        answers(&needs_role(&app, "reader"), "/", &headers, 403, "").await;
    }

    #[tokio::test]
    async fn allows_a_role_that_the_decider_allows_even_when_the_token_lacks_it() {
        let app = deciding(Verdict::Allow);
        let headers = ada(&app, API).await;
        answers(&needs_role(&app, "admin"), "/", &headers, 200, "").await;
    }

    #[tokio::test]
    async fn refuses_a_role_without_an_active_team_even_when_the_decider_allows() {
        let app = deciding(Verdict::Allow);
        let user = ZitadelFakeUser::new("bob");
        let headers = bearer(&app.issuer.access_token(&user, API, 3600).await);
        answers(&needs_role(&app, "reader"), "/", &headers, 403, "").await;
    }

    #[tokio::test]
    async fn answers_503_when_the_decider_is_unavailable() {
        let app = deciding(Verdict::Unavailable);
        let headers = ada(&app, API).await;
        answers(&scoped(&app, "orders:read"), "/", &headers, 503, "").await;
    }

    #[tokio::test]
    async fn refuses_when_the_decider_fails() {
        let app = deciding(Verdict::Broken);
        let headers = ada(&app, API).await;
        answers(&needs_role(&app, "reader"), "/", &headers, 403, "").await;
    }
}

mod guard {
    use super::*;

    #[tokio::test]
    async fn accepts_a_signed_token() {
        let app = app();
        let headers = ada(&app, API).await;
        let answer = call(&app.resource(), "/", &headers).await;
        assert_eq!(answer.status, 200);
        assert_eq!(answer.body, "ada");
    }

    #[tokio::test]
    async fn role_and_scope() {
        of_ada(
            |a| needs_role(a, "reader").scopes(["orders:read".parse().unwrap()]),
            200,
            "",
        )
        .await;
    }

    #[tokio::test]
    async fn introspection() {
        of_ada(
            |a| {
                let remote = a.auth.remote_verifier();
                a.resource()
                    .verifier(remote.cache_for(std::time::Duration::from_secs(60)))
            },
            200,
            "",
        )
        .await;
    }

    #[tokio::test]
    async fn challenges_a_request_without_a_token() {
        let app = app();
        answers(&app.resource(), "/", &[], 401, "Bearer resource_metadata").await;
        let answer = call(&app.resource(), "/", &[]).await;
        assert_eq!(
            answer.challenge,
            format!(r#"Bearer resource_metadata="{API}/.well-known/oauth-protected-resource""#)
        );
    }

    #[tokio::test]
    async fn two_headers() {
        let app = app();
        let one = ada(&app, API).await;
        let two = [one[0].clone(), one[0].clone()];
        answers(&app.resource(), "/", &two, 400, "invalid_request").await;
    }

    #[tokio::test]
    async fn answers_with_400() {
        let app = app();
        for value in ["Bearer a, Bearer b", "Bearer a b"] {
            let answer = call(&app.resource(), "/", &[value.to_owned()]).await;
            assert_eq!(answer.status, 400, "{value}");
        }
        answers(
            &app.resource(),
            "/",
            &["DPoP".to_owned()],
            400,
            "invalid_request",
        )
        .await;
    }

    #[tokio::test]
    async fn takes_another_scheme_for_no_token() {
        let app = app();
        let answer = call(&app.resource(), "/", &["Basic abc".to_owned()]).await;
        assert_eq!(answer.status, 401);
        assert!(!answer.challenge.contains("error"), "{}", answer.challenge);
    }

    #[tokio::test]
    async fn takes_a_token_for_the_portless_form_of_an_address_with_the_default_port() {
        let app = app();
        let headers = ada(&app, API).await;
        let address = "https://orders.example.com:443".parse().unwrap();
        answers(&app.auth.resource(address), "/", &headers, 200, "").await;
    }

    #[tokio::test]
    async fn asks_the_server_about_an_opaque_token() {
        let app = app();
        let headers = ada(&app, API).await;
        let resource = app.resource().verifier(app.auth.remote_verifier());
        answers(&resource, "/", &headers, 200, "").await;
        let calls = app.issuer.calls();
        assert_eq!(calls.last().map(String::as_str), Some("/introspect"));
    }

    #[tokio::test]
    async fn refuses_a_token_in_the_query() {
        let app = app();
        let headers = ada(&app, API).await;
        let target = "/?access_token=x";
        answers(&app.resource(), target, &headers, 400, "invalid_request").await;
    }

    #[tokio::test]
    async fn opaque_token() {
        let app = app();
        answers(&app.resource(), "/", &bearer("abc"), 401, "invalid_token").await;
    }

    #[tokio::test]
    async fn refuses_another_audience_with_invalid_token() {
        let app = app();
        let headers = ada(&app, "https://other").await;
        answers(&app.resource(), "/", &headers, 401, "invalid_token").await;
    }

    #[tokio::test]
    async fn asks_for_a_missing_scope() {
        of_ada(|a| scoped(a, "orders:write"), 403, "insufficient_scope").await;
        let app = app();
        let resource = scoped(&app, "orders:read");
        let without = app.token("at+jwt", json!({"scope": null})).await;
        let answer = call(&resource, "/", &bearer(&without)).await;
        assert_eq!(answer.status, 403);
        assert!(
            answer
                .challenge
                .contains(r#"error="insufficient_scope", scope="orders:read""#),
            "{}",
            answer.challenge
        );
        let granted = app.token("at+jwt", json!({"scope": "orders:read"})).await;
        answers(&resource, "/", &bearer(&granted), 200, "").await;
    }

    #[tokio::test]
    async fn needs_a_role_in_the_own_team_and_a_user() {
        of_ada(|a| needs_role(a, "admin"), 403, "").await;
        let app = app();
        answers(&needs_role(&app, "r"), "/", &job(&app).await, 403, "").await;
    }

    #[tokio::test]
    async fn one_of_two_roles() {
        of_ada(
            |a| {
                a.resource()
                    .roles(["reader".parse().unwrap(), "admin".parse().unwrap()])
            },
            403,
            "",
        )
        .await;
    }

    #[tokio::test]
    async fn needs_every_role_of_the_list_in_the_active_team() {
        let app = app();
        let user = ZitadelFakeUser::new("ada")
            .team("acme")
            .role("reader", "acme")
            .role("admin", "acme");
        let token = app.issuer.access_token(&user, API, 3600).await;
        let resource = app
            .resource()
            .roles(["reader".parse().unwrap(), "admin".parse().unwrap()]);
        answers(&resource, "/", &bearer(&token), 200, "").await;
        let one_role = ZitadelFakeUser::new("ada")
            .team("acme")
            .role("reader", "acme");
        let only_reader = app.issuer.access_token(&one_role, API, 3600).await;
        answers(&resource, "/", &bearer(&only_reader), 403, "").await;
        let split = ZitadelFakeUser::new("ada")
            .team("acme")
            .role("reader", "acme")
            .role("admin", "other");
        let split_teams = app.issuer.access_token(&split, API, 3600).await;
        answers(&resource, "/", &bearer(&split_teams), 403, "").await;
    }

    #[tokio::test]
    async fn service_token() {
        let app = app();
        let headers = job(&app).await;
        answers(&app.resource(), "/", &headers, 403, "").await;
    }

    #[tokio::test]
    async fn allowed_service_token() {
        let app = app();
        let headers = job(&app).await;
        let services = app
            .resource()
            .callers([ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service]);
        answers(&services, "/", &headers, 200, "").await;
    }

    #[tokio::test]
    async fn problem_details() {
        let app = app();
        let problem = call(&app.resource().problem_details(), "/", &[]).await;
        assert_eq!(problem.status, 401);
        assert_eq!(problem.kind, "application/problem+json");
    }

    #[tokio::test]
    async fn a_refusing_server_is_unavailable() {
        let app = app();
        let headers = bearer("abc");
        let resource = app.resource().verifier(Failing(ServerError::Refused));
        let answer = call(&resource, "/", &headers).await;
        assert_eq!(answer.status, 503);
        assert_eq!(answer.challenge, "");
    }

    #[tokio::test]
    async fn an_unreachable_server_is_unavailable() {
        let app = app();
        let resource = app.resource().verifier(Failing(ServerError::Unreachable));
        let answer = call(&resource, "/", &bearer("abc")).await;
        assert_eq!(answer.status, 503);
        assert_eq!(answer.challenge, "");
    }
}

/// The status for a token of this type, whose claims are changed by `change`.
async fn answered(typ: &str, change: Value, status: u16) {
    let app = app();
    let token = app.token(typ, change).await;
    let answer = call(&app.resource(), "/", &bearer(&token)).await;
    assert_eq!(answer.status, status);
}
mod expired_and_bound_and_forged_tokens {
    use super::*;

    #[tokio::test]
    async fn v4_type() {
        answered("JWT", json!({}), 200).await;
    }

    #[tokio::test]
    async fn id_token() {
        answered("JWT", json!({"nonce": "n"}), 401).await;
    }

    #[tokio::test]
    async fn logout_token() {
        answered("logout+jwt", json!({}), 401).await;
    }

    #[tokio::test]
    async fn expired() {
        answered("at+jwt", json!({"exp": NOW - 120}), 401).await;
    }

    #[tokio::test]
    async fn without_expiry() {
        answered("at+jwt", json!({"exp": null}), 401).await;
    }

    #[tokio::test]
    async fn bound_to_a_key() {
        answered("at+jwt", json!({"cnf": {"jkt": "x"}}), 401).await;
    }

    #[tokio::test]
    async fn other_issuer() {
        answered("at+jwt", json!({"iss": "https://evil"}), 401).await;
    }

    #[tokio::test]
    async fn unsigned() {
        let none = "eyJhbGciOiJub25lIn0.eyJzdWIiOiJhZGEifQ.";
        let answer = call(&app().resource(), "/", &bearer(none)).await;
        assert_eq!(answer.status, 401);
    }

    #[tokio::test]
    async fn broken_signature() {
        let app = app();
        let token = app.token("at+jwt", json!({})).await;
        let answer = call(&app.resource(), "/", &bearer(&format!("{token}A"))).await;
        assert_eq!(answer.status, 401);
    }

    async fn refused_as_invalid_token(typ: &str, change: Value) {
        let app = app();
        let token = app.token(typ, change).await;
        answers(&app.resource(), "/", &bearer(&token), 401, "invalid_token").await;
    }

    #[tokio::test]
    async fn refuses_an_expired_token_with_invalid_token() {
        refused_as_invalid_token("at+jwt", json!({"exp": NOW - 120})).await;
    }

    #[tokio::test]
    async fn refuses_an_id_token_with_invalid_token() {
        refused_as_invalid_token("JWT", json!({"nonce": "n"})).await;
    }

    #[tokio::test]
    async fn refuses_a_bound_token_with_invalid_token() {
        refused_as_invalid_token("at+jwt", json!({"cnf": {"jkt": "x"}})).await;
    }

    #[tokio::test]
    async fn refuses_another_issuer_with_invalid_token() {
        refused_as_invalid_token("at+jwt", json!({"iss": "https://evil"})).await;
    }

    #[tokio::test]
    async fn v4_without_sid_or_auth_time_for_a_user_and_a_service() {
        let app = app();
        let token = app.token("JWT", json!({"auth_time": null})).await;
        let resource = app
            .resource()
            .callers([ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service]);
        answers(&resource, "/", &bearer(&token), 200, "").await;
    }

    #[tokio::test]
    async fn does_not_take_a_v4_jwt_without_a_login_trace_for_a_user() {
        let app = app();
        let token = app.token("JWT", json!({"auth_time": null})).await;
        answers(&app.resource(), "/", &bearer(&token), 403, "").await;
    }

    #[tokio::test]
    async fn does_not_take_a_service_token_with_its_own_user_id_for_a_user() {
        let app = app();
        let claims = json!({"sub": "123", "client_id": "robot", "auth_time": null});
        let token = app.token("at+jwt", claims).await;
        answers(&app.resource(), "/", &bearer(&token), 403, "").await;
    }
}

fn address_of(url: &str) -> String {
    let url: ZitadelResourceUrl = url.parse().unwrap();
    let address = ZitadelResourceDocument::address(&url).unwrap();
    address.as_str().to_owned()
}

const WELL_KNOWN: &str = "https://orders.example.com/.well-known/oauth-protected-resource/v1";

fn refuses_the_address(bad: &str) {
    let parsed = bad.parse::<ZitadelResourceUrl>();
    let code = parsed.err().map(|e| e.code().as_str());
    assert_eq!(code, Some("config_invalid"));
}

fn document() -> (ZitadelResourceUrl, ZitadelResourceDocument) {
    let address: ZitadelResourceUrl = format!("{API}/v1/").parse().unwrap();
    let resource = app()
        .auth
        .resource(address.clone())
        .scopes(["orders:read".parse().unwrap()]);
    let service = resource.document();
    (address, service)
}
mod document_and_configuration {
    use super::*;

    #[test]
    fn the_address_keeps_the_path() {
        assert_eq!(address_of(&format!("{API}/v1")), WELL_KNOWN);
    }

    #[test]
    fn the_address_drops_the_last_slash() {
        assert_eq!(address_of(&format!("{API}/v1/")), WELL_KNOWN);
    }

    #[tokio::test]
    async fn publishes_its_metadata() {
        let (address, mut document) = document();
        let read = document.call(http::Request::new(())).await.unwrap();
        assert_eq!(read.headers()["content-type"], "application/json");
        let body = read.into_body().collect().await.unwrap().to_bytes();
        assert_eq!(
            serde_json::from_slice::<Value>(&body).unwrap(),
            json!({"resource": address.as_str(),
                   "authorization_servers": [ZitadelFakeIssuer::ISSUER],
                   "scopes_supported": ["orders:read"],
                   "bearer_methods_supported": ["header"]})
        );
    }

    #[tokio::test]
    async fn the_document_is_read_only() {
        let write = http::Request::post("/").body(()).unwrap();
        let refused = document().1.call(write).await.unwrap();
        assert_eq!(refused.status(), StatusCode::METHOD_NOT_ALLOWED);
    }

    #[test]
    fn an_address_without_tls() {
        refuses_the_address("http://orders.example.com");
    }

    #[test]
    fn refuses_an_address_that_is_no_resource() {
        refuses_the_address("http://orders.example.com");
        refuses_the_address("nonsense");
    }

    #[tokio::test]
    async fn an_address_with_a_query() {
        let query = app().auth.resource(format!("{API}?a=1").parse().unwrap());
        let checked = query.verify(&ZitadelAccessToken::new("t")).await;
        let code = checked.err().map(|e| e.code().as_str());
        assert_eq!(code, Some("config_invalid"));
    }
}

struct IgnoresTheKey;

#[async_trait]
impl ZitadelProofChecker for IgnoresTheKey {
    async fn check(
        &self,
        _: &http::request::Parts,
        _: &Bytes,
        _: &ZitadelClaims,
    ) -> Result<http::HeaderMap> {
        Ok(http::HeaderMap::new())
    }
}

/// A checker that binds keys and accepts the proof of the key.
struct BindsTheKey;

#[async_trait]
impl ZitadelProofChecker for BindsTheKey {
    async fn check(
        &self,
        _: &http::request::Parts,
        _: &Bytes,
        _: &ZitadelClaims,
    ) -> Result<http::HeaderMap> {
        Ok(http::HeaderMap::new())
    }

    fn binds_key(&self, _: &ZitadelClaims) -> bool {
        true
    }
}

/// A token that is bound to a key.
async fn bound_token(app: &App) -> String {
    let claims = json!({"cnf": {"jkt": "someoneElsesKey"}});
    app.token("at+jwt", claims).await
}

fn signature(app: &App) -> ZitadelHttpSignatureChecker {
    let key: ZitadelPublicKey = ec_signer().public_key().clone();
    ZitadelHttpSignatureChecker::new([key], Arc::new(app.clock.clone()))
}

/// A checker whose own server gives no answer.
struct Down;

#[async_trait]
impl ZitadelProofChecker for Down {
    async fn check(
        &self,
        _: &http::request::Parts,
        _: &Bytes,
        _: &ZitadelClaims,
    ) -> Result<http::HeaderMap> {
        Err(ZitadelAuthError::unavailable())
    }
}

async fn refuses_the_bound_token(change: impl FnOnce(&App) -> ZitadelProtectedResource) {
    let app = app();
    let token = bound_token(&app).await;
    let answer = call(&change(&app), "/", &bearer(&token)).await;
    assert_eq!(answer.status, 401);
}
mod a_bound_token_needs_a_check_of_its_key {
    use super::*;

    #[tokio::test]
    async fn answers_503_when_the_check_cannot_be_done() {
        let app = app();
        let token = app.token("at+jwt", json!({})).await;
        let answer = call(&app.resource().proof(Down), "/", &bearer(&token)).await;
        assert_eq!(answer.status, 503);
        assert_eq!(answer.challenge, "");
    }

    #[tokio::test]
    async fn answers_a_bound_token_with() {
        refuses_the_bound_token(|a| a.resource().proof(IgnoresTheKey)).await;
        let app = app();
        let token = bound_token(&app).await;
        let answer = call(&app.resource().proof(BindsTheKey), "/", &bearer(&token)).await;
        assert_eq!(answer.status, 200);
    }

    #[tokio::test]
    async fn a_checker_that_binds_keys() {
        let app = app();
        let token = bound_token(&app).await;
        let answer = call(&app.resource().proof(BindsTheKey), "/", &bearer(&token)).await;
        assert_eq!(answer.status, 200);
    }

    #[tokio::test]
    async fn needs_every_checker_that_binds_to_agree() {
        refuses_the_bound_token(|a| a.resource().proof(IgnoresTheKey).proof(signature(a))).await;
        refuses_the_bound_token(|a| a.resource().proof(signature(a)).proof(IgnoresTheKey)).await;
    }

    #[tokio::test]
    async fn the_ignoring_checker_last() {
        refuses_the_bound_token(|a| a.resource().proof(signature(a)).proof(IgnoresTheKey)).await;
    }

    #[tokio::test]
    async fn verify_only_reads_the_token() {
        let app = app();
        let token = ZitadelAccessToken::new(bound_token(&app).await);
        assert!(app.resource().verify(&token).await.is_ok());
    }

    #[tokio::test]
    async fn check_refuses() {
        let app = app();
        let token = ZitadelAccessToken::new(bound_token(&app).await);
        let checked = app.resource().check(&token).await;
        assert!(matches!(checked, Err(ZitadelAuthError::ProofInvalid)));
    }

    #[tokio::test]
    async fn check_refuses_with_an_ignoring_checker() {
        let app = app();
        let token = ZitadelAccessToken::new(bound_token(&app).await);
        let ignoring = app.resource().proof(IgnoresTheKey);
        assert!(ignoring.check(&token).await.is_err());
    }
}

struct Counting(Arc<std::sync::atomic::AtomicUsize>);

#[async_trait]
impl ZitadelProofChecker for Counting {
    async fn check(
        &self,
        _: &http::request::Parts,
        _: &Bytes,
        _: &ZitadelClaims,
    ) -> Result<http::HeaderMap> {
        self.0.fetch_add(1, std::sync::atomic::Ordering::SeqCst);
        Ok(http::HeaderMap::new())
    }
}

#[tokio::test]
async fn runs_every_proof_checker() {
    let app = app();
    let headers = ada(&app, API).await;
    let checks = Arc::new(std::sync::atomic::AtomicUsize::new(0));
    let resource = app.resource().proof(Counting(Arc::clone(&checks)));
    answers(&resource, "/", &headers, 200, "").await;
    assert_eq!(checks.load(std::sync::atomic::Ordering::SeqCst), 1);
}

#[tokio::test]
async fn refuses_a_role_of_a_caller_without_an_active_team() {
    let app = app();
    let ada = ZitadelFakeUser::new("ada").claim(
        "urn:zitadel:iam:org:project:roles",
        json!({"admin": {"acme": "acme.example.com"}}),
    );
    let token = app.issuer.access_token(&ada, API, 3600).await;
    let resource = app.resource().roles(["admin".parse().unwrap()]);
    assert_eq!(call(&resource, "/", &bearer(&token)).await.status, 403);
}

async fn names_the_scopes(headers: &[String]) {
    let resource = app().resource().scopes(["orders:read".parse().unwrap()]);
    let answer = call(&resource, "/", headers).await;
    assert_eq!(answer.status, 401);
    let says = "scope=\"orders:read\"";
    assert!(answer.challenge.contains(says), "{}", answer.challenge);
}
mod every_challenge_names_the_scopes {
    use super::*;

    #[tokio::test]
    async fn names_the_scopes_in_the_401_of_no_token() {
        names_the_scopes(&[]).await;
    }

    #[tokio::test]
    async fn names_the_scopes_in_the_401_of_a_bad_token() {
        names_the_scopes(&bearer("x.y.z")).await;
    }
}

fn dpop_sender(app: &App) -> ZitadelDPoPSender {
    ZitadelDPoPSender::new(ec_signer())
        .unwrap()
        .clock(Arc::new(app.clock.clone()))
}

fn dpop_checker(app: &App) -> ZitadelDPoPChecker {
    let clock = Arc::new(app.clock.clone());
    let cache = ZitadelMemoryCache::new(clock.clone());
    ZitadelDPoPChecker::new(ZitadelReplayGuard::new(Arc::new(cache)), clock)
}

/// A token of the fake issuer that is bound to the key of the sender.
async fn dpop_token(app: &App, sender: &ZitadelDPoPSender) -> String {
    let cnf = json!({"cnf": {"jkt": sender.thumbprint().as_str()}, "exp": NOW + 3600});
    app.token("at+jwt", cnf).await
}

/// The proof of a request to this address.
async fn proof_for(
    sender: &ZitadelDPoPSender,
    address: &str,
    token: &str,
    nonce: Option<&str>,
) -> HeaderValue {
    let request = http::Request::get(address).body(Bytes::new()).unwrap();
    let token = ZitadelAccessToken::new(token);
    let signed = sender.prove(request, Some(&token), nonce).await.unwrap();
    signed.headers()["dpop"].clone()
}

/// The answer to the request as the server sees it: a relative address and a `Host` header.
async fn received(
    resource: &ZitadelProtectedResource,
    authorization: &str,
    proof: Option<HeaderValue>,
) -> (u16, String, HeaderMap) {
    let mut request = http::Request::get("/orders").header(header::HOST, "evil.example.com");
    if !authorization.is_empty() {
        request = request.header(header::AUTHORIZATION, authorization);
    }
    if let Some(proof) = proof {
        request = request.header("dpop", proof);
    }
    let mut service = resource.guard().into_layer().layer(Ok200);
    let response = service
        .call(request.body(ZitadelBody::empty()).unwrap())
        .await
        .unwrap();
    let challenges = response.headers().get_all(header::WWW_AUTHENTICATE);
    let says: Vec<_> = challenges.iter().map(|v| v.to_str().unwrap()).collect();
    let status = response.status().as_u16();
    (status, says.join("\n"), response.headers().clone())
}

type Case<'a> = (
    &'a str,
    &'a str,
    &'a str,
    &'a str,
    &'a dyn Fn() -> ZitadelProtectedResource,
    u16,
    &'a [&'a str],
);

#[tokio::test]
#[allow(clippy::too_many_lines)]
async fn answers_the_dpop_cases() {
    let app = app();
    let sender = dpop_sender(&app);
    let bound = dpop_token(&app, &sender).await;
    let unbound = app.token("at+jwt", json!({})).await;
    let url = "https://orders.example.com/orders";
    let strict = || app.resource().proof(dpop_checker(&app));
    let mixed = || app.resource().proof(dpop_checker(&app).allow_bearer());
    let plain = || app.resource();
    let scoped = || strict().scopes(["x".parse().unwrap()]);
    let cases: [Case; 14] = [
        ("a proven token", "DPoP", &bound, url, &strict, 200, &[]),
        (
            "the htu of the Host header",
            "DPoP",
            &bound,
            "https://evil.example.com/orders",
            &strict,
            401,
            &[r#"DPoP error="invalid_dpop_proof""#],
        ),
        (
            "no proof",
            "DPoP",
            &bound,
            "",
            &strict,
            401,
            &[r#"DPoP error="invalid_dpop_proof""#],
        ),
        (
            "no token",
            "",
            "",
            "",
            &strict,
            401,
            &[
                "DPoP resource_metadata=",
                r#"algs="RS256 PS256 ES256 ES384 EdDSA""#,
            ],
        ),
        (
            "a stolen token as bearer",
            "Bearer",
            &bound,
            "",
            &strict,
            401,
            &[r#"DPoP error="invalid_token""#],
        ),
        (
            "a stolen token, bearer allowed",
            "Bearer",
            &bound,
            "",
            &mixed,
            401,
            &[r#"Bearer error="invalid_token""#],
        ),
        (
            "a bound bearer token with proof",
            "Bearer",
            &bound,
            url,
            &mixed,
            401,
            &[r#"Bearer error="invalid_token""#],
        ),
        (
            "an unbound token",
            "Bearer",
            &unbound,
            "",
            &strict,
            401,
            &[r#"DPoP error="invalid_token""#],
        ),
        (
            "an unbound token, bearer allowed",
            "Bearer",
            &unbound,
            "",
            &mixed,
            200,
            &[],
        ),
        (
            "an unbound token as DPoP",
            "DPoP",
            &unbound,
            url,
            &mixed,
            401,
            &[r#"DPoP error="invalid_token""#, "Bearer resource_metadata"],
        ),
        (
            "no token, bearer allowed",
            "",
            "",
            "",
            &mixed,
            401,
            &["Bearer resource_metadata", "DPoP resource_metadata"],
        ),
        (
            "DPoP on an API without a checker",
            "DPoP",
            &bound,
            url,
            &plain,
            401,
            &[r#"Bearer error="invalid_token""#],
        ),
        (
            "an unbound DPoP token, no checker",
            "DPoP",
            &unbound,
            url,
            &plain,
            401,
            &[r#"Bearer error="invalid_token""#],
        ),
        (
            "a missing scope",
            "DPoP",
            &bound,
            url,
            &scoped,
            403,
            &[r#"DPoP error="insufficient_scope", scope="x""#],
        ),
    ];
    for (case, scheme, token, signed_for, resource, status, says) in cases {
        let authorization = if scheme.is_empty() {
            String::new()
        } else {
            format!("{scheme} {token}")
        };
        let proof = match signed_for {
            "" => None,
            address => Some(proof_for(&sender, address, token, None).await),
        };
        let (got, challenge, _) = received(&resource(), &authorization, proof).await;
        assert_eq!(got, status, "{case}: {challenge}");
        for part in says {
            assert!(challenge.contains(part), "{case}: {challenge}");
        }
    }
}

#[tokio::test]
async fn answers_429_to_a_user_with_too_many_unexpired_proofs() {
    let app = app();
    let sender = dpop_sender(&app);
    let token = dpop_token(&app, &sender).await;
    let checker = dpop_checker(&app).max_proofs_per_user(1).unwrap();
    let resource = app.resource().proof(checker);
    let authorization = format!("DPoP {token}");
    let send = async || {
        let url = "https://orders.example.com/orders";
        let proof = proof_for(&sender, url, &token, None).await;
        received(&resource, &authorization, Some(proof)).await
    };
    assert_eq!(send().await.0, 200);
    let (status, challenge, headers) = send().await;
    assert_eq!((status, challenge.as_str()), (429, ""));
    assert_eq!(headers["retry-after"], "5");
}

#[tokio::test]
async fn refuses_the_dpop_scheme_with_the_on_an_api_without_a_checker() {
    let app = app();
    let sender = dpop_sender(&app);
    let bound = dpop_token(&app, &sender).await;
    let unbound = app.token("at+jwt", json!({})).await;
    let resource = app.resource();
    for token in [bound, unbound] {
        let proof = proof_for(&sender, "https://orders.example.com/orders", &token, None).await;
        let (status, challenge, _) =
            received(&resource, &format!("DPoP {token}"), Some(proof)).await;
        assert_eq!(status, 401);
        assert!(
            challenge.starts_with(r#"Bearer error="invalid_token""#),
            "{challenge}"
        );
    }
}

#[tokio::test]
async fn accepts_a_token_without_a_client_id_and_refuses_a_login() {
    let clock = ZitadelFixedClock::at(NOW);
    let issuer = ZitadelFakeIssuer::new(clock.clone());
    let variables =
        [("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER)].map(|(k, v)| (k.into(), v.into()));
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
        .http_client(issuer.clone())
        .clock(clock.clone())
        .build()
        .unwrap();
    let app = App {
        auth,
        issuer,
        clock,
    };
    let headers = ada(&app, "client").await;
    let resource = app
        .auth
        .resource(API.parse().unwrap())
        .audiences(["client".parse().unwrap()]);
    answers(&resource, "/", &headers, 200, "").await;
    let login = app.auth.guards().login();
    assert_eq!(
        login.err().map(|e| e.code().as_str()),
        Some("config_invalid")
    );
}

#[tokio::test]
async fn names_a_missing_scope() {
    let app = app();
    let sender = dpop_sender(&app);
    let token = dpop_token(&app, &sender).await;
    let resource = app
        .resource()
        .proof(dpop_checker(&app))
        .scopes(["x".parse().unwrap()]);
    let proof = proof_for(&sender, "https://orders.example.com/orders", &token, None).await;
    let (status, challenge, _) = received(&resource, &format!("DPoP {token}"), Some(proof)).await;
    assert_eq!(status, 403);
    assert!(
        challenge.contains(r#"DPoP error="insufficient_scope", scope="x""#),
        "{challenge}"
    );
}

#[tokio::test]
async fn asks_for_a_nonce_takes_it_and_sends_the_next_one() {
    let app = app();
    let sender = dpop_sender(&app);
    let token = dpop_token(&app, &sender).await;
    let secret = ZitadelSecret::new("0123456789abcdef0123456789abcdef");
    let sealer = ZitadelSealer::new(&[secret]).unwrap();
    let resource = app.resource().proof(dpop_checker(&app).nonce(sealer));
    let authorization = format!("DPoP {token}");
    let send = async |nonce: Option<&str>| {
        let url = "https://orders.example.com/orders";
        let proof = proof_for(&sender, url, &token, nonce).await;
        received(&resource, &authorization, Some(proof)).await
    };
    let (status, challenge, headers) = send(None).await;
    let nonce = headers["dpop-nonce"].to_str().unwrap().to_owned();
    assert_eq!(status, 401);
    assert!(
        challenge.contains(r#"error="use_dpop_nonce""#),
        "{challenge}"
    );
    assert_eq!(send(Some(&nonce)).await.0, 200);
    // An old nonce passes, and the answer carries the next one.
    app.clock.advance(Duration::from_secs(180));
    let (status, _, headers) = send(Some(&nonce)).await;
    assert!(
        status == 200 && headers.contains_key("dpop-nonce"),
        "{status}"
    );
}

#[test]
fn describes() {
    let app = app();
    for (resource, algorithms, required) in [
        (app.resource(), false, false),
        (app.resource().proof(dpop_checker(&app)), true, true),
        (
            app.resource().proof(dpop_checker(&app).allow_bearer()),
            true,
            false,
        ),
    ] {
        let document = serde_json::to_value(resource.document()).unwrap();
        let listed = document.get("dpop_signing_alg_values_supported");
        let expected = algorithms.then(|| json!(["RS256", "PS256", "ES256", "ES384", "EdDSA"]));
        assert_eq!(listed, expected.as_ref());
        let bound = document.get("dpop_bound_access_tokens_required");
        assert_eq!(bound, required.then_some(&json!(true)));
    }
}

#[tokio::test]
async fn leaves_the_signed_body_to_the_handler_behind_a_public_address() {
    let app = app();
    let private = ec_signer();
    let key = private.public_key().clone();
    let clock = Arc::new(app.clock.clone());
    let sender = ZitadelHttpSignatureSender::new(private).clock(clock.clone());
    let resource = app
        .resource()
        .proof(ZitadelHttpSignatureChecker::new([key], clock));
    let token = ZitadelAccessToken::new(app.token("at+jwt", json!({})).await);
    let request = http::Request::post("https://orders.example.com/orders")
        .body(Bytes::from_static(b"order"))
        .unwrap();
    let signed = sender.prove(request, Some(&token), None).await.unwrap();
    let mut request = signed.map(ZitadelBody::from);
    *request.uri_mut() = "http://10.0.0.1:8080/orders".parse().unwrap();
    let mut service = resource.guard().into_layer().layer(Echo);
    let response = service.call(request).await.unwrap();
    assert_eq!(response.status(), 200);
    let body = response.into_body().collect().await.unwrap().to_bytes();
    assert_eq!(body, "order");
}

/// Answers with the body of the request.
#[derive(Clone)]
struct Echo;

impl Service<http::Request<ZitadelBody>> for Echo {
    type Response = http::Response<ZitadelBody>;
    type Error = Infallible;
    type Future = std::future::Ready<std::result::Result<Self::Response, Infallible>>;
    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }
    fn call(&mut self, request: http::Request<ZitadelBody>) -> Self::Future {
        std::future::ready(Ok(http::Response::new(request.into_body())))
    }
}

mod a_custom_list_of_audiences_replaces_the_address {
    use super::*;

    #[tokio::test]
    async fn refuses_a_token_for_the_address() {
        of_ada(
            |a| a.resource().audiences(["client".parse().unwrap()]),
            401,
            "invalid_token",
        )
        .await;
    }

    #[tokio::test]
    async fn takes_a_token_for_a_listed_audience() {
        let app = app();
        let headers = ada(&app, "client").await;
        let resource = app.resource().audiences(["client".parse().unwrap()]);
        answers(&resource, "/", &headers, 200, "").await;
    }

    #[tokio::test]
    async fn answers_with_the_audience() {
        of_ada(
            |a| a.resource().audiences(["client".parse().unwrap()]),
            401,
            "",
        )
        .await;
        let app = app();
        let headers = ada(&app, "client").await;
        let listed = app.resource().audiences(["client".parse().unwrap()]);
        answers(&listed, "/", &headers, 200, "").await;
        of_ada(super::App::resource, 200, "").await;
        of_ada(|a| a.resource().audiences([]), 200, "").await;
    }

    #[tokio::test]
    async fn keeps_the_address_for_an_empty_list() {
        of_ada(|a| a.resource().audiences([]), 200, "").await;
    }
}

#[tokio::test]
async fn reads_the_keys_of_that_issuer_and_asks_no_other() {
    let clock = ZitadelFixedClock::at(NOW);
    let named = ZitadelFakeIssuer::new(clock.clone());
    let transport = ZitadelScriptedTransport::over(named.clone());
    let variables = [
        ("ZITADEL_ISSUER", "https://app.example.net"),
        ("ZITADEL_CLIENT_ID", "client"),
        (
            "ZITADEL_CLIENT_SECRET",
            "test-secret-test-secret-test-secret",
        ),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
        .http_client(transport.clone())
        .clock(clock.clone())
        .build()
        .unwrap();
    let app = App {
        auth,
        issuer: named,
        clock,
    };
    let resource = app
        .auth
        .resource(API.parse().unwrap())
        .issuer(ZitadelFakeIssuer::ISSUER.parse().unwrap());
    let token = app.token("at+jwt", json!({})).await;

    let principal = resource
        .verify(&ZitadelAccessToken::new(token.clone()))
        .await
        .unwrap();

    assert_eq!(principal.id.to_string(), "ada");
    let granted = call(&resource, "/", &bearer(&token)).await;
    assert_eq!(granted.status, 200);
    let opaque = call(&resource, "/", &bearer("opaque-token")).await;
    assert_eq!(opaque.status, 401);
    let requests = transport.requests();
    assert_ne!(requests, Vec::new());
    assert!(requests.iter().all(|(_, url, _)| {
        url::Url::parse(url).unwrap().origin().ascii_serialization() == ZitadelFakeIssuer::ISSUER
    }));
}
