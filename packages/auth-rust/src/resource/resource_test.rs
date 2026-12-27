use super::*;
use crate::auth::ZitadelAuth;
use crate::config::ZitadelAuthConfig;
use crate::guard::ZitadelGuardExt as _;
use crate::jose::{ZitadelClaims, ZitadelPublicKey, ZitadelSigner as _};
use crate::port::ZitadelClock as _;
use crate::proof::ZitadelHttpSignatureChecker;
use crate::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock, ec_signer};
use http_body_util::BodyExt as _;
use serde_json::{Value, json};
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
mod guard {
    use super::*;

    #[tokio::test]
    async fn valid() {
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
    async fn without_a_token() {
        let app = app();
        answers(&app.resource(), "/", &[], 401, "Bearer resource_metadata").await;
    }

    #[tokio::test]
    async fn two_headers() {
        let app = app();
        let one = ada(&app, API).await;
        let two = [one[0].clone(), one[0].clone()];
        answers(&app.resource(), "/", &two, 400, "invalid_request").await;
    }

    #[tokio::test]
    async fn token_in_the_query() {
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
    async fn other_audience() {
        let app = app();
        let headers = ada(&app, "https://other").await;
        answers(&app.resource(), "/", &headers, 401, "invalid_token").await;
    }

    #[tokio::test]
    async fn missing_scope() {
        of_ada(|a| scoped(a, "orders:write"), 403, "insufficient_scope").await;
    }

    #[tokio::test]
    async fn missing_role() {
        of_ada(|a| needs_role(a, "admin"), 403, "").await;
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
    async fn the_document() {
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
    fn an_address_that_is_no_url() {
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
    async fn a_checker_without_an_answer() {
        let app = app();
        let token = app.token("at+jwt", json!({})).await;
        let answer = call(&app.resource().proof(Down), "/", &bearer(&token)).await;
        assert_eq!(answer.status, 401);
        assert!(answer.challenge.contains("error=\"invalid_token\""));
    }

    #[tokio::test]
    async fn a_checker_that_ignores_the_key() {
        refuses_the_bound_token(|a| a.resource().proof(IgnoresTheKey)).await;
    }

    #[tokio::test]
    async fn the_ignoring_checker_first() {
        refuses_the_bound_token(|a| a.resource().proof(IgnoresTheKey).proof(signature(a))).await;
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

#[tokio::test]
async fn a_role_needs_an_active_team() {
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
    async fn without_a_token() {
        names_the_scopes(&[]).await;
    }

    #[tokio::test]
    async fn with_a_bad_token() {
        names_the_scopes(&bearer("x.y.z")).await;
    }
}
