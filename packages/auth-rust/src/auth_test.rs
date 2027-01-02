use std::sync::{Arc, Mutex};

use axum::body::Body;
use axum::routing::get;
use axum::{Extension, Router};
use http::{Method, StatusCode, header};
use tower_service::Service as _;
use url::Url;

use super::*;
use crate::authorize::ZitadelAssurance;
use crate::config::{ZitadelLifetime, ZitadelWebLogin};
use crate::credential::ZitadelAccessToken;
use crate::failure::ZitadelErrorCode;
use crate::guard::ZitadelGuardExt as _;
use crate::identifier::{ZitadelResourceUrl, ZitadelRole};
use crate::permission::ZitadelDecider;
use crate::session::ZitadelMemoryStore;
use crate::session::ZitadelUserSession;
use crate::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock};

/// An application on its own routes, and a browser that keeps its cookies.
struct App {
    auth: ZitadelAuth,
    issuer: ZitadelFakeIssuer,
    jar: std::collections::BTreeMap<String, String>,
}

struct Allow;

#[async_trait::async_trait]
impl ZitadelDecider for Allow {
    async fn decide(&self, questions: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
        Ok(questions
            .iter()
            .map(|_| ZitadelAnswer::new(true, "test"))
            .collect())
    }
}

fn web_config() -> ZitadelAuthConfig {
    let lifetime = ZitadelLifetime::idle(Duration::from_secs(3600));
    let secrets = [crate::credential::ZitadelSecret::new("s".repeat(32))];
    ZitadelAuthConfig::new(
        ZitadelFakeIssuer::ISSUER.parse().unwrap(),
        "client".parse().unwrap(),
    )
    .web_login(ZitadelWebLogin::new("https://app.test/auth/callback", secrets, lifetime).unwrap())
}

fn api_config() -> ZitadelAuthConfig {
    ZitadelAuthConfig::new(
        "https://id.example.com".parse().unwrap(),
        "app".parse().unwrap(),
    )
}

fn app(settings: impl FnOnce(ZitadelAuthBuilder) -> ZitadelAuthBuilder) -> App {
    let clock = ZitadelFixedClock::at(1_000_000);
    let issuer = ZitadelFakeIssuer::new(clock.clone());
    issuer.sign_in(ZitadelFakeUser::new("ada"));
    let builder = ZitadelAuth::builder(web_config())
        .http_client(issuer.clone())
        .clock(clock);
    App {
        auth: settings(builder).build().unwrap(),
        issuer,
        jar: std::collections::BTreeMap::new(),
    }
}

impl App {
    async fn call(
        &mut self,
        method: Method,
        uri: &str,
        headers: &[(&str, &str)],
    ) -> http::Response<Body> {
        async fn orders(Extension(session): Extension<ZitadelUserSession>) -> String {
            format!("orders of {}", session.user_id)
        }
        let guard = self.auth.guards().login().unwrap();
        let routes = self.auth.routes().unwrap();
        let mut application: Router = Router::new()
            .route("/orders", get(orders).route_layer(guard.into_layer()))
            .route_service("/auth/{*rest}", routes);
        let cookies: Vec<_> = self.jar.iter().map(|(k, v)| format!("{k}={v}")).collect();
        let mut request = http::Request::builder()
            .method(method)
            .uri(uri)
            .header(header::ACCEPT, "text/html")
            .header(header::COOKIE, cookies.join("; "));
        for (name, value) in headers {
            request = request.header(*name, *value);
        }
        let response = application
            .call(request.body(Body::empty()).unwrap())
            .await
            .unwrap();
        for cookie in response.headers().get_all(header::SET_COOKIE) {
            let pair = cookie.to_str().unwrap().split(';').next().unwrap();
            let (name, value) = pair.split_once('=').unwrap();
            if value.is_empty() {
                self.jar.remove(name);
            } else {
                self.jar.insert(name.to_owned(), value.to_owned());
            }
        }
        response
    }

    async fn get(&mut self, uri: &str) -> http::Response<Body> {
        self.call(Method::GET, uri, &[]).await
    }
}

fn location(response: &http::Response<Body>) -> String {
    response.headers()[header::LOCATION]
        .to_str()
        .unwrap()
        .to_owned()
}

async fn text(response: http::Response<Body>) -> String {
    let bytes = axum::body::to_bytes(response.into_body(), 4096)
        .await
        .unwrap();
    String::from_utf8(bytes.to_vec()).unwrap()
}

/// Logs in and answers with the status and the text of the page.
async fn log_in(app: &mut App) -> (StatusCode, String) {
    let start = app.get("/orders").await;
    let query = app.issuer.authorize(&location(&start));
    let back = app.get(&format!("/auth/callback?{query}")).await;
    let page = app.get(&location(&back)).await;
    (page.status(), text(page).await)
}

/// Logs in and out, and answers with the address of the logout at the server.
async fn log_out(app: &mut App) -> Url {
    log_in(app).await;
    let out = app.call(Method::POST, "/auth/logout", &[]).await;
    Url::parse(&location(&out)).unwrap()
}

async fn come_back(app: &mut App) -> StatusCode {
    let end = log_out(app).await;
    let state = end
        .query_pairs()
        .find(|(name, _)| name == "state")
        .unwrap()
        .1
        .into_owned();
    let state: String = url::form_urlencoded::byte_serialize(state.as_bytes()).collect();
    app.get(&format!("/auth/logout/callback?state={state}"))
        .await
        .status()
}

const INVALID: Option<ZitadelErrorCode> = Some(ZitadelErrorCode::ConfigInvalid);

fn code<T>(result: Result<T>) -> Option<ZitadelErrorCode> {
    result.err().map(|e| e.code())
}

mod login_and_logout_through_the_routes {
    use super::*;

    #[tokio::test]
    async fn a_route_starts_a_login() {
        let start = app(|b| b).get("/orders").await;
        assert_eq!(start.status(), StatusCode::FOUND);
    }

    #[tokio::test]
    async fn a_login_opens_the_route() {
        let got = log_in(&mut app(|b| b)).await;
        assert_eq!(got, (StatusCode::OK, "orders of ada".to_owned()));
    }

    #[tokio::test]
    async fn logout_goes_to_the_server() {
        let end = log_out(&mut app(|b| b)).await;
        assert_eq!(end.path(), "/logout");
    }

    #[tokio::test]
    async fn logout_revokes_the_tokens() {
        let mut app = app(|b| b);
        log_out(&mut app).await;
        assert_ne!(app.issuer.revoked().len(), 0);
    }

    #[tokio::test]
    async fn the_way_back_redirects() {
        assert_eq!(come_back(&mut app(|b| b)).await, StatusCode::SEE_OTHER);
    }

    #[tokio::test]
    async fn a_logged_out_browser_must_log_in_again() {
        let mut app = app(|b| b);
        come_back(&mut app).await;
        assert_eq!(app.get("/orders").await.status(), StatusCode::FOUND);
    }
}

#[tokio::test]
async fn can_answers_a_boolean() {
    let app = app(|b| b);
    let ada = protected_api::caller(&app).await;
    let admin = ZitadelRole::new("admin");
    let owner = ZitadelRole::new("owner");

    assert!(app.auth.can(&ada, admin).await.unwrap());
    assert!(!app.auth.can(&ada, owner.clone()).await.unwrap());
    assert!(!app.auth.decide(&ada, owner).await.unwrap().allowed);
}

/// Allows the object with the ID 1 only.
struct OnlyTheFirst;

#[async_trait::async_trait]
impl ZitadelDecider for OnlyTheFirst {
    async fn decide(&self, questions: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
        let first = Some(ZitadelObjectRef::new("d", "1"));
        Ok(questions
            .iter()
            .map(|q| ZitadelAnswer::new(q.object == first, "test"))
            .collect())
    }
}

#[tokio::test]
async fn can_all_is_true_only_when_every_object_is_allowed() {
    let app = app(|b| b.decider(OnlyTheFirst));
    let ada = protected_api::caller(&app).await;
    let view = ZitadelAction::new("view");
    let one = ZitadelObjectRef::new("d", "1");
    let both = [one.clone(), ZitadelObjectRef::new("d", "2")];

    let can_all = |objects: Vec<_>| app.auth.can_all(&ada, view.clone(), objects);
    assert!(can_all(vec![]).await.unwrap());
    assert!(can_all(vec![one]).await.unwrap());
    assert!(!can_all(both.to_vec()).await.unwrap());
    let answers = app.auth.decide_all(&ada, view.clone(), both).await.unwrap();
    assert_eq!(
        answers.iter().map(|a| a.allowed).collect::<Vec<_>>(),
        [true, false]
    );
}

#[tokio::test]
async fn cross_site_logout_is_refused() {
    let mut app = app(|builder| builder);

    let response = app
        .call(
            Method::POST,
            "/auth/logout",
            &[("sec-fetch-site", "cross-site")],
        )
        .await;

    assert_eq!(response.status(), StatusCode::FORBIDDEN);
}

mod protected_api {
    use super::*;

    pub(super) async fn caller(app: &App) -> crate::dialect::ZitadelPrincipal {
        let address: ZitadelResourceUrl = "https://orders.example.com".parse().unwrap();
        let api = app.auth.resource(address.clone());
        let user = ZitadelFakeUser::new("ada")
            .team("acme")
            .role("admin", "acme");
        let token = app.issuer.access_token(&user, address.as_str(), 3600).await;
        api.verify(&ZitadelAccessToken::new(token)).await.unwrap()
    }

    #[tokio::test]
    async fn a_role_of_the_token_passes() {
        let app = app(|b| b);
        let principal = caller(&app).await;
        let answer = app.auth.can(&principal, ZitadelRole::new("admin")).await;
        assert!(answer.unwrap());
    }

    #[tokio::test]
    async fn an_action_needs_a_decider() {
        let app = app(|b| b);
        let principal = caller(&app).await;
        let objects = [ZitadelObjectRef::new("d", "1")];
        let answer = app
            .auth
            .can_all(&principal, ZitadelAction::new("view"), objects)
            .await;
        assert_eq!(code(answer), INVALID);
    }

    #[tokio::test]
    async fn a_step_up_guard_is_made() {
        let app = app(|b| b);
        let guard = app.auth.guards().step_up(ZitadelAssurance::new().mfa());
        assert!(guard.is_ok());
    }

    #[tokio::test]
    async fn it_is_ready_and_closes() {
        let app = app(|b| b);
        app.auth.ready().await.unwrap();
        app.auth.close().await;
    }
}

mod configuration {
    use super::*;

    #[tokio::test]
    async fn needs_an_issuer() {
        let variables = [("ZITADEL_CLIENT_ID".into(), "app".into())];
        assert_eq!(code(ZitadelAuthConfig::from_env(variables)), INVALID);
    }

    #[tokio::test]
    async fn exposes_the_cache_and_clock_that_it_uses() {
        let auth = ZitadelAuth::builder(api_config()).build().unwrap();

        assert!(Arc::ptr_eq(&auth.cache(), &auth.services().cache));
        assert!(Arc::ptr_eq(&auth.clock(), &auth.services().clock));
    }

    #[tokio::test]
    async fn refuses_two_credentials() {
        let mut config = api_config();
        config.client_secret = Some(crate::credential::ZitadelSecret::new("x"));
        let two = ZitadelAuth::builder(config)
            .credential(ZitadelPublicCredential)
            .build();
        assert_eq!(code(two), INVALID);
    }

    #[tokio::test]
    async fn refuses_an_empty_client_secret() {
        let config = ZitadelAuthConfig {
            client_secret: Some(crate::credential::ZitadelSecret::new("")),
            ..api_config()
        };
        assert_eq!(code(ZitadelAuth::builder(config).build()), INVALID);
    }

    #[tokio::test]
    async fn refuses_a_plain_http_redirect_address() {
        let lifetime = ZitadelLifetime::idle(Duration::from_secs(1));
        let secrets = [crate::credential::ZitadelSecret::new("s".repeat(32))];
        let web = ZitadelWebLogin::new("http://app.example.com/cb", secrets, lifetime);
        assert_eq!(code(web), INVALID);
    }

    #[tokio::test]
    async fn an_api_has_no_sessions() {
        let auth = ZitadelAuth::builder(api_config()).build().unwrap();
        assert!(auth.sessions().is_err());
    }

    #[tokio::test]
    async fn an_api_has_no_session_middleware() {
        let auth = ZitadelAuth::builder(api_config()).build().unwrap();
        assert_eq!(code(auth.session_middleware()), INVALID);
    }

    #[tokio::test]
    async fn makes_no_call_when_it_is_built() {
        let clock = ZitadelFixedClock::at(1_000_000);
        let issuer = ZitadelFakeIssuer::new(clock.clone());
        let _auth = ZitadelAuth::builder(web_config())
            .http_client(issuer.clone())
            .clock(clock)
            .build()
            .unwrap();
        assert_eq!(issuer.calls(), Vec::<String>::new());
    }

    #[tokio::test]
    async fn reads_metadata_and_keys_when_asked() {
        let clock = ZitadelFixedClock::at(1_000_000);
        let issuer = ZitadelFakeIssuer::new(clock.clone());
        let auth = ZitadelAuth::builder(web_config())
            .http_client(issuer.clone())
            .clock(clock)
            .build()
            .unwrap();
        auth.ready().await.unwrap();
        assert_eq!(
            issuer.calls(),
            ["/.well-known/openid-configuration", "/keys"]
        );
    }

    #[tokio::test]
    async fn an_api_has_no_logout() {
        let auth = ZitadelAuth::builder(api_config()).build().unwrap();
        assert_eq!(code(auth.logout()), INVALID);
    }

    #[tokio::test]
    async fn an_api_refuses_by_default() {
        let auth = ZitadelAuth::builder(api_config()).build().unwrap();
        let layer = auth.default_guard().unwrap().into_layer();
        let guarded = get(|| async { "open" }).route_layer(layer);
        let mut router: Router = Router::new().route("/", guarded);
        let response = router
            .call(http::Request::new(Body::empty()))
            .await
            .unwrap();
        assert_eq!(response.status(), StatusCode::UNAUTHORIZED);
    }
}

mod decorator_runs_after_all_options {
    use super::*;

    fn seen() -> ZitadelParts {
        let seen: Arc<Mutex<Option<ZitadelParts>>> = Arc::default();
        let keep = Arc::clone(&seen);
        app(|builder| {
            builder
                .decorator(move |parts| {
                    *keep.lock().unwrap() = Some(parts.clone());
                    parts
                })
                // Set after the decorator, and still there for it.
                .decider(Allow)
        });
        let parts = seen.lock().unwrap().take();
        parts.unwrap()
    }

    #[tokio::test]
    async fn it_sees_the_session_source() {
        let parts = seen();
        assert!(parts.session_source.is_some());
    }

    #[tokio::test]
    async fn it_sees_an_option_set_after_it() {
        let parts = seen();
        assert!(parts.decider.is_some());
    }

    #[tokio::test]
    async fn it_sees_the_credential() {
        let parts = seen();
        assert!(parts.credential.is_public());
    }

    #[tokio::test]
    async fn it_sees_the_dialect() {
        let parts = seen();
        assert_ne!(
            parts
                .dialect
                .scopes(Some(&"t1".parse().unwrap()), None, &[])
                .len(),
            0
        );
    }
}

use crate::port::ZitadelBody;

/// An application of the hosted login with the settings of the environment.
fn hosted_app(zitadel: &crate::session::source_tests::Zitadel) -> ZitadelAuth {
    hosted_builder(zitadel).build().unwrap()
}

fn hosted_builder(zitadel: &crate::session::source_tests::Zitadel) -> ZitadelAuthBuilder {
    let variables = [
        ("ZITADEL_URL", "https://zitadel.test"),
        ("ZITADEL_PROJECT_ID", "abc"),
        ("ZITADEL_PROJECT_SECRET", "x"),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
        .http_client(zitadel.clone())
}

const HOSTED_COOKIE: &str = "zitadel_session_abc=tok";

fn hosted_parts(path: &str, cookie: &str) -> http::request::Parts {
    let request = http::Request::get(path)
        .header("host", "localhost:3000")
        .header("accept", "text/html")
        .header("cookie", cookie)
        .body(())
        .unwrap();
    request.into_parts().0
}

async fn guarded(
    guard: &dyn crate::guard::ZitadelGuard,
    path: &str,
    cookie: &str,
) -> crate::guard::ZitadelGuardResult {
    let parts = hosted_parts(path, cookie);
    guard
        .decide(crate::guard::ZitadelGuardRequest::new(parts))
        .await
}

async fn routed(
    auth: &ZitadelAuth,
    method: http::Method,
    path: &str,
) -> http::Response<ZitadelBody> {
    let request = http::Request::builder()
        .method(method)
        .uri(path)
        .header("host", "localhost:3000")
        .header("cookie", HOSTED_COOKIE)
        .header("sec-fetch-site", "same-origin")
        .body(ZitadelBody::empty())
        .unwrap();
    auth.routes().unwrap().call(request).await.unwrap()
}

fn hosted_session(token: &str) -> ZitadelUserSession {
    let tokens = crate::grant::ZitadelTokenSet::new(ZitadelAccessToken::new(token), 0);
    ZitadelUserSession::new("s".parse().unwrap(), "ada".parse().unwrap(), tokens, 0)
}

#[test]
fn the_hosted_mode_reads_the_next_version() {
    let claims = serde_json::from_value(serde_json::json!({"sub": "ada", "team_id": "acme"}));
    let claims = claims.unwrap();
    let team = |auth: ZitadelAuth| auth.dialect().principal(&claims).unwrap().team;
    let zitadel = crate::session::source_tests::Zitadel::live();

    assert_eq!(team(hosted_app(&zitadel)).unwrap().as_str(), "acme");
    let chosen = hosted_builder(&zitadel).dialect(crate::dialect::ZitadelV4Dialect);
    assert_eq!(team(chosen.build().unwrap()), None);
}

#[test]
fn the_default_reads_nextgen() {
    let claims = serde_json::from_value(serde_json::json!({"sub": "ada", "team_id": "acme"}));
    let claims = claims.unwrap();
    let variables = [
        ("ZITADEL_ISSUER", "https://zitadel.test"),
        ("ZITADEL_CLIENT_ID", "app"),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    let config = ZitadelAuthConfig::from_env(variables).unwrap();
    let auth = ZitadelAuth::builder(config).build().unwrap();

    let team = auth.dialect().principal(&claims).unwrap().team;

    assert_eq!(team.unwrap().as_str(), "acme");
}

#[tokio::test]
async fn hosted_mode_from_the_environment() {
    let auth = hosted_app(&crate::session::source_tests::Zitadel::live());
    auth.ready().await.unwrap();
    assert!(!auth.has_web_login());
    let guard = auth.guards().login().unwrap();

    let anonymous = guarded(guard.as_ref(), "/orders", "").await;
    let user = guarded(guard.as_ref(), "/orders", HOSTED_COOKIE).await;

    let crate::guard::ZitadelGuardResult::Redirect(redirect) = anonymous else {
        panic!("{anonymous:?}");
    };
    assert_eq!(redirect.location.to_string(), "/login?next=%2Forders");
    assert!(matches!(user, crate::guard::ZitadelGuardResult::Proceed(_)));
}

#[tokio::test]
async fn hosted_mode_has_no_oidc_routes() {
    let auth = hosted_app(&crate::session::source_tests::Zitadel::live());
    for path in [
        "/auth/login",
        "/auth/callback",
        "/auth/logout/callback",
        "/auth/backchannel-logout",
    ] {
        let response = routed(&auth, http::Method::GET, path).await;
        assert_eq!(response.status(), 404, "{path}");
    }
}

#[tokio::test]
async fn a_hosted_logout_ends_the_session_through_the_route() {
    let zitadel = crate::session::source_tests::Zitadel::live();
    let config = ZitadelAuthConfig::hosted(
        "https://zitadel.test".parse().unwrap(),
        "abc".parse().unwrap(),
        crate::credential::ZitadelSecret::new("x"),
    )
    .default_return_to("/bye");
    let auth = ZitadelAuth::builder(config)
        .http_client(zitadel.clone())
        .build()
        .unwrap();

    let left = routed(&auth, http::Method::POST, "/auth/logout").await;

    assert_eq!(left.status(), 303);
    assert_eq!(left.headers()["location"], "/bye");
    assert_eq!(left.headers().get_all("set-cookie").iter().count(), 1);
    let deleted = "DELETE /api/v1/projects/abc/sessions/me".to_owned();
    assert!(zitadel.calls().contains(&deleted));
}

#[tokio::test]
async fn the_hosted_proxy_asks_for_the_client_address() {
    let asked = Arc::new(std::sync::atomic::AtomicBool::new(false));
    let seen = Arc::clone(&asked);
    let config = ZitadelAuthConfig::hosted(
        "https://zitadel.test".parse().unwrap(),
        "abc".parse().unwrap(),
        crate::credential::ZitadelSecret::new("x"),
    );
    let auth = ZitadelAuth::builder(config)
        .http_client(crate::session::source_tests::Zitadel::live())
        .client_address(move |_| {
            seen.store(true, std::sync::atomic::Ordering::SeqCst);
            None
        })
        .build()
        .unwrap();

    routed(
        &auth,
        http::Method::GET,
        "/__nextgen/api/v1/projects/abc/sessions/me",
    )
    .await;

    assert!(asked.load(std::sync::atomic::Ordering::SeqCst));
}

#[tokio::test]
async fn a_hosted_step_up_refuses() {
    let auth = hosted_app(&crate::session::source_tests::Zitadel::live());
    let assurance = crate::authorize::ZitadelAssurance::new().mfa();
    let guard = auth.guards().step_up(assurance).unwrap();

    let found = guarded(&guard, "/transfer", HOSTED_COOKIE).await;

    let crate::guard::ZitadelGuardResult::Refuse(refuse) = found else {
        panic!("{found:?}");
    };
    assert_eq!(refuse.status, 401);
    assert!(!refuse.headers.contains_key("location"));
}

#[tokio::test]
async fn a_hosted_team_switch_goes_to_the_login_page() {
    let auth = hosted_app(&crate::session::source_tests::Zitadel::live());
    let mut session = hosted_session("tok");
    session.team = Some("a".parse().unwrap());
    let sessions = auth.sessions().unwrap();

    let error = sessions
        .switch_team(&session, "acme".parse().unwrap())
        .await
        .unwrap_err();

    let crate::failure::ZitadelAuthError::LoginRequired { login_url, .. } = error else {
        panic!("{error}");
    };
    assert_eq!(
        login_url.unwrap().to_string(),
        "/login?next=%2F&team_id=acme"
    );
}

#[tokio::test]
async fn me_needs_the_session_of_the_request() {
    let auth = hosted_app(&crate::session::source_tests::Zitadel::live());
    let parts = hosted_parts("/", HOSTED_COOKIE);
    let session = auth
        .sessions()
        .unwrap()
        .load(&parts)
        .await
        .unwrap()
        .unwrap();

    let profile = auth.me(&session).unwrap().profile(&[]).await.unwrap();

    assert_eq!(profile["user_id"], "ada");
    let error = auth.me(&hosted_session("")).err().unwrap();
    assert_eq!(error.code().as_str(), "login_required");
}

/// The fake issuer, with other answers for the paths that a test names.
#[derive(Clone)]
struct MovedKeys {
    issuer: ZitadelFakeIssuer,
    answers: Arc<Mutex<std::collections::HashMap<String, (u16, String)>>>,
}

#[async_trait::async_trait]
impl crate::port::ZitadelHttpClient for MovedKeys {
    async fn send(
        &self,
        request: http::Request<bytes::Bytes>,
    ) -> Result<http::Response<bytes::Bytes>> {
        let moved = self
            .answers
            .lock()
            .unwrap()
            .get(request.uri().path())
            .cloned();
        let Some((status, body)) = moved else {
            return self.issuer.send(request).await;
        };
        let mut response = http::Response::new(bytes::Bytes::from(body));
        *response.status_mut() = StatusCode::from_u16(status).unwrap();
        Ok(response)
    }
}

#[tokio::test]
async fn a_changed_keys_address_is_followed() {
    let clock = ZitadelFixedClock::at(1_000_000);
    let issuer = ZitadelFakeIssuer::new(clock.clone());
    let moved = MovedKeys {
        issuer: issuer.clone(),
        answers: Arc::default(),
    };
    let auth = ZitadelAuth::builder(web_config())
        .http_client(moved.clone())
        .clock(clock.clone())
        .build()
        .unwrap();
    let address: ZitadelResourceUrl = "https://orders.example.com".parse().unwrap();
    let api = auth.resource(address.clone());
    let other = crate::testkit::ec_signer();
    let claims = || {
        let now = crate::port::unix_seconds(crate::port::ZitadelClock::now(&clock));
        serde_json::json!({"iss": ZitadelFakeIssuer::ISSUER, "sub": "ada", "client_id": "c",
            "jti": now.to_string(), "aud": [address.as_str()], "iat": now, "exp": now + 300})
    };
    let verify = async |token: String| {
        let token = ZitadelAccessToken::new(token);
        api.verify(&token).await.err().map(|e| e.code().as_str())
    };
    let current = async || issuer.sign("at+jwt", &claims()).await;
    let rotated = async || {
        let header = serde_json::json!({"typ": "at+jwt"});
        crate::jose::ZitadelJwt::sign(&other, header, &claims())
            .await
            .unwrap()
    };
    assert_eq!(verify(current().await).await, None);
    let answer = |path: &str, status: u16, body: serde_json::Value| {
        let mut answers = moved.answers.lock().unwrap();
        answers.insert(path.to_owned(), (status, body.to_string()));
    };
    let base = ZitadelFakeIssuer::ISSUER;
    answer(
        "/.well-known/openid-configuration",
        200,
        serde_json::json!({"issuer": base, "token_endpoint": format!("{base}/token"),
            "jwks_uri": format!("{base}/moved")}),
    );
    answer("/moved", 500, serde_json::json!({}));
    clock.advance(std::time::Duration::from_secs(3601));
    assert_eq!(verify(rotated().await).await, Some("server_unavailable"));
    assert_eq!(verify(current().await).await, None);

    let jwk = crate::jose::ZitadelSigner::public_key(&other).to_jwk();
    answer("/moved", 200, serde_json::json!({"keys": [jwk]}));
    clock.advance(std::time::Duration::from_secs(31));
    assert_eq!(verify(rotated().await).await, None);
    assert_eq!(verify(current().await).await, Some("token_invalid"));
}

mod the_shared_routes {
    use super::*;

    #[tokio::test]
    async fn answer_with_their_status() {
        let cases = [
            (Method::GET, "/auth/login", StatusCode::FOUND),
            (Method::GET, "/auth/callback", StatusCode::BAD_REQUEST),
            (Method::POST, "/auth/logout", StatusCode::SEE_OTHER),
            (
                Method::GET,
                "/auth/logout/callback",
                StatusCode::BAD_REQUEST,
            ),
        ];
        for (method, path, status) in cases {
            let response = app(|b| b).call(method.clone(), path, &[]).await;
            assert_eq!(response.status(), status, "{method} {path}");
        }
        // The back-channel route exists only with a session store, as in the Node library.
        let plain = app(|b| b)
            .call(Method::POST, "/auth/backchannel-logout", &[])
            .await;
        assert_eq!(plain.status(), StatusCode::NOT_FOUND);
        let stored = app(|b| b.session_store(ZitadelMemoryStore::default()))
            .call(Method::POST, "/auth/backchannel-logout", &[])
            .await;
        assert_eq!(stored.status(), StatusCode::BAD_REQUEST);
    }
}

mod short_forms {
    use super::*;
    use crate::guard::{ZitadelGuardRequest, ZitadelGuardResult, ZitadelPermissionGuard};

    fn api_app() -> App {
        let clock = ZitadelFixedClock::at(1_000_000);
        let issuer = ZitadelFakeIssuer::new(clock.clone());
        let config = ZitadelAuthConfig::new(
            ZitadelFakeIssuer::ISSUER.parse().unwrap(),
            "client".parse().unwrap(),
        );
        let auth = ZitadelAuth::builder(config)
            .http_client(issuer.clone())
            .clock(clock)
            .build()
            .unwrap();
        App {
            auth,
            issuer,
            jar: std::collections::BTreeMap::new(),
        }
    }

    async fn principal_of(app: &App, user: &ZitadelFakeUser) -> crate::dialect::ZitadelPrincipal {
        let address: ZitadelResourceUrl = "https://orders.example.com".parse().unwrap();
        let api = app.auth.resource(address.clone());
        let token = app.issuer.access_token(user, address.as_str(), 3600).await;
        api.verify(&ZitadelAccessToken::new(token)).await.unwrap()
    }

    async fn decide(
        guard: Result<ZitadelPermissionGuard>,
        principal: crate::dialect::ZitadelPrincipal,
    ) -> ZitadelGuardResult {
        let mut parts = http::Request::new(()).into_parts().0;
        parts.extensions.insert(principal);
        guard.unwrap().decide(ZitadelGuardRequest::new(parts)).await
    }

    fn refused(result: &ZitadelGuardResult) -> Option<StatusCode> {
        match result {
            ZitadelGuardResult::Refuse(refuse) => Some(refuse.status),
            _ => None,
        }
    }

    #[tokio::test]
    async fn a_role_passes_a_caller_that_holds_it() {
        let app = api_app();
        let user = ZitadelFakeUser::new("ada")
            .team("acme")
            .role("admin", "acme");
        let principal = principal_of(&app, &user).await;
        let result = decide(app.auth.guards().role("admin"), principal).await;
        assert!(matches!(result, ZitadelGuardResult::Proceed(_)));
    }

    #[tokio::test]
    async fn a_role_refuses_a_caller_without_it() {
        let app = api_app();
        let user = ZitadelFakeUser::new("ada")
            .team("acme")
            .role("reader", "acme");
        let principal = principal_of(&app, &user).await;
        let result = decide(app.auth.guards().role("admin"), principal).await;
        assert_eq!(refused(&result), Some(StatusCode::FORBIDDEN));
    }

    #[tokio::test]
    async fn a_role_is_held_in_the_team_of_the_caller() {
        let app = api_app();
        let user = ZitadelFakeUser::new("ada")
            .team("acme")
            .role("admin", "other");
        let principal = principal_of(&app, &user).await;
        let result = decide(app.auth.guards().role("admin"), principal).await;
        assert_eq!(refused(&result), Some(StatusCode::FORBIDDEN));
    }

    #[tokio::test]
    async fn a_scope_passes_a_token_that_carries_it() {
        let app = api_app();
        let user = ZitadelFakeUser::new("ada")
            .team("acme")
            .scope("orders:read");
        let principal = principal_of(&app, &user).await;
        let result = decide(app.auth.guards().scope("orders:read"), principal).await;
        assert!(matches!(result, ZitadelGuardResult::Proceed(_)));
    }

    #[tokio::test]
    async fn a_scope_refuses_a_token_without_it() {
        let app = api_app();
        let user = ZitadelFakeUser::new("ada")
            .team("acme")
            .scope("orders:write");
        let principal = principal_of(&app, &user).await;
        let result = decide(app.auth.guards().scope("orders:read"), principal).await;
        assert_eq!(refused(&result), Some(StatusCode::FORBIDDEN));
    }

    #[tokio::test]
    async fn an_empty_role_or_scope_is_refused_when_it_is_built() {
        let app = api_app();
        assert_eq!(code(app.auth.guards().role("")), INVALID);
        assert_eq!(code(app.auth.guards().scope("")), INVALID);
    }
}
