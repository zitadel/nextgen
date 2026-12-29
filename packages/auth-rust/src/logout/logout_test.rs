#![allow(clippy::unreadable_literal)]
use super::*;
use crate::auth::ZitadelAuth;
use crate::config::ZitadelLifetime;
use crate::credential::{ZitadelAccessToken, ZitadelIdToken, ZitadelSecret};
use crate::grant::{ZitadelTokenRenewer, ZitadelTokenSet};
use crate::session::tests::web_config;
use crate::session::{
    ZitadelMemoryStore, ZitadelStoredSession, ZitadelUserSessionSource, ZitadelUserSessionStore,
};
use crate::testkit::keys;
use crate::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock, services};
use tower_service::Service as _;

const NOW: u64 = 1_700_000_000;

fn sealer() -> ZitadelSealer {
    ZitadelSealer::new(&[ZitadelSecret::new("s".repeat(32))]).unwrap()
}

struct App {
    issuer: ZitadelFakeIssuer,
    store: ZitadelMemoryStore,
    sessions: ZitadelStoredSession,
    services: ZitadelServices,
    logout: ZitadelLogout,
}

fn app() -> App {
    let clock = ZitadelFixedClock::at(NOW);
    let issuer = ZitadelFakeIssuer::new(clock.clone());
    let services = services(issuer.clone(), clock);
    let (client, discovery) = crate::grant::tests::client(&services);
    let store = ZitadelMemoryStore::default();
    let url = Url::parse("http://127.0.0.1:8080/auth/callback").unwrap();
    let lifetime = ZitadelLifetime::idle(Duration::from_secs(3600));
    let sessions =
        ZitadelStoredSession::new(store.clone(), sealer(), lifetime, &url, services.clone());
    let logout = ZitadelLogout::new(LogoutParts {
        client_id: "app".parse().unwrap(),
        redirect_url: url.clone(),
        default_return_to: "/".into(),
        discovery,
        client: client.clone(),
        sessions: ZitadelSessions::new(
            Arc::new(sessions.clone()),
            ZitadelTokenRenewer::new(client, None, services.clone()),
            services.clone(),
            url,
        ),
        sealer: sealer(),
    });
    App {
        issuer,
        store,
        sessions,
        services,
        logout,
    }
}

fn session() -> ZitadelUserSession {
    let mut tokens = ZitadelTokenSet::new(ZitadelAccessToken::new(""), NOW + 3600);
    tokens.id_token = Some(ZitadelIdToken::new("id"));
    tokens.refresh_token = Some(ZitadelRefreshToken::new("refresh"));
    let mut session = ZitadelUserSession::new(
        "session-ada".parse().unwrap(),
        "ada".parse().unwrap(),
        tokens,
        NOW,
    );
    session.server_session_id = Some("sid-ada".parse().unwrap());
    session
}

fn request(target: &str, cookies: &[http::HeaderValue]) -> Parts {
    let pairs: Vec<_> = cookies
        .iter()
        .map(|c| c.to_str().unwrap().split(';').next().unwrap())
        .filter(|c| !c.ends_with('='))
        .collect();
    http::Request::get(format!("http://127.0.0.1:8080{target}"))
        .header(http::header::COOKIE, pairs.join("; "))
        .body(())
        .unwrap()
        .into_parts()
        .0
}

impl App {
    async fn log_in(&self) -> Vec<http::HeaderValue> {
        self.sessions.save(&session()).await.unwrap()
    }

    async fn stored(&self) -> bool {
        let id = "session-ada".parse().unwrap();
        self.store.read(&id).await.unwrap().is_some()
    }
}

mod start_and_finish {
    use super::*;

    /// A logged-in user who logs out with revocation.
    async fn started() -> (App, ZitadelRedirect) {
        let app = app();
        let cookies = app.log_in().await;
        let options = ZitadelLogoutStartOptions::new()
            .return_to("/goodbye")
            .revoke_tokens();
        let redirect = app.logout.start(&request("/", &cookies), options).await;
        (app, redirect.unwrap())
    }

    fn query(redirect: &ZitadelRedirect) -> HashMap<String, String> {
        let url = Url::parse(&redirect.location.to_string()).unwrap();
        url.query_pairs().into_owned().collect()
    }

    #[tokio::test]
    async fn the_server_gets_the_id_token() {
        let (_, redirect) = started().await;

        let url = Url::parse(&redirect.location.to_string()).unwrap();
        assert_eq!(url.path(), "/logout");
        assert_eq!(query(&redirect)["id_token_hint"], "id");
    }

    #[tokio::test]
    async fn the_session_ends_and_its_token_is_revoked() {
        let (app, _) = started().await;

        assert!(!app.stored().await);
        assert_eq!(app.issuer.revoked(), ["refresh"]);
    }

    #[tokio::test]
    async fn the_callback_returns_to_the_asked_path() {
        let (app, redirect) = started().await;
        let back = format!("/auth/logout/callback?state={}", query(&redirect)["state"]);

        let finished = app
            .logout
            .finish(&request(&back, &redirect.cookies))
            .unwrap();

        assert_eq!(finished.location.to_string(), "/goodbye");
    }

    #[tokio::test]
    async fn another_state_is_refused() {
        let (app, redirect) = started().await;
        let other = request("/auth/logout/callback?state=x", &redirect.cookies);

        let error = app.logout.finish(&other).unwrap_err();

        assert_eq!(error.code().as_str(), "callback_invalid");
    }

    /// The status of a logout that a browser sends with these headers.
    async fn posted(headers: &[(&str, &str)]) -> http::StatusCode {
        let auth = ZitadelAuth::builder(web_config())
            .http_client(app().issuer)
            .build()
            .unwrap();
        let mut request = http::Request::post("https://app.test/auth/logout");
        for (name, value) in headers {
            request = request.header(*name, *value);
        }
        let request = request.body(String::new()).unwrap();
        let answer = auth.routes().unwrap().call(request).await.unwrap();
        answer.status()
    }

    #[tokio::test]
    async fn a_request_that_no_browser_marked_is_taken() {
        assert!(posted(&[]).await.is_redirection());
    }

    #[tokio::test]
    async fn the_same_origin_is_taken() {
        let status = posted(&[("sec-fetch-site", "same-origin")]).await;
        assert!(status.is_redirection());
    }

    #[tokio::test]
    async fn a_typed_address_is_taken() {
        let status = posted(&[("sec-fetch-site", "none")]).await;
        assert!(status.is_redirection());
    }

    #[tokio::test]
    async fn another_site_is_refused() {
        let status = posted(&[("sec-fetch-site", "cross-site")]).await;
        assert_eq!(status, http::StatusCode::FORBIDDEN);
    }

    #[tokio::test]
    async fn another_origin_of_the_site_is_refused() {
        let status = posted(&[("sec-fetch-site", "same-site")]).await;
        assert_eq!(status, http::StatusCode::FORBIDDEN);
    }

    #[tokio::test]
    async fn an_origin_with_the_host_of_the_request_is_taken() {
        let headers = [("origin", "https://app.test"), ("host", "app.test")];
        assert!(posted(&headers).await.is_redirection());
    }

    #[tokio::test]
    async fn an_origin_with_another_host_is_refused() {
        let headers = [("origin", "https://evil.test"), ("host", "app.test")];
        assert_eq!(posted(&headers).await, http::StatusCode::FORBIDDEN);
    }

    #[tokio::test]
    async fn a_hidden_origin_is_refused() {
        let status = posted(&[("origin", "null")]).await;
        assert_eq!(status, http::StatusCode::FORBIDDEN);
    }
}

#[tokio::test]
async fn revocation_skips_a_resource_without_a_token() {
    let app = app();
    let cookies = app.log_in().await;
    let source = app.sessions.load(&request("/", &cookies)).await;
    let mut held = source.unwrap().unwrap();
    let payroll = "https://payroll.example.com".parse().unwrap();
    let empty = ZitadelTokenSet::new(ZitadelAccessToken::new(""), 0);
    held.resources.insert(payroll, empty);
    let mut calendar = ZitadelTokenSet::new(ZitadelAccessToken::new("calendar"), NOW + 60);
    calendar.refresh_token = Some(ZitadelRefreshToken::new("calendar-refresh"));
    let address = "https://calendar.example.com".parse().unwrap();
    held.resources.insert(address, calendar);
    app.sessions.save(&held).await.unwrap();
    let stored = app.sessions.load(&request("/", &cookies)).await;
    assert_eq!(stored.unwrap().unwrap().resources.len(), 2);
    let options = ZitadelLogoutStartOptions::new().revoke_tokens();

    let redirect = app.logout.start(&request("/", &cookies), options).await;

    assert!(redirect.is_ok());

    assert_eq!(
        app.issuer.revoked(),
        ["refresh", "calendar-refresh", "calendar"]
    );
}

#[tokio::test]
async fn start_without_session_and_foreign_return() {
    let app = app();
    let options = ZitadelLogoutStartOptions::new().return_to("https://evil.example.com");

    let redirect = app.logout.start(&request("/", &[]), options).await.unwrap();

    assert_eq!(redirect.location.to_string(), "/");
}

fn receiver(app: &App, discovery: ZitadelDiscovery) -> ZitadelBackChannelReceiver {
    ZitadelBackChannelReceiver::new(
        ZitadelFakeIssuer::ISSUER.parse().unwrap(),
        "client".parse().unwrap(),
        discovery,
        Arc::default(),
        crate::jose::ZitadelStandardAlgorithms::all(),
        Arc::new(app.store.clone()),
        app.services.clone(),
        60,
    )
}

fn post(token: &str) -> http::Request<Bytes> {
    http::Request::post("/auth/backchannel-logout")
        .header("content-type", "application/x-www-form-urlencoded")
        .body(Bytes::from(format!("logout_token={token}")))
        .unwrap()
}

mod back_channel {
    use super::*;

    #[tokio::test]
    async fn the_type_has_no_case_and_an_old_message_counts() {
        let (app, receiver) = logged_in().await;
        let claims = serde_json::json!({
            "iss": ZitadelFakeIssuer::ISSUER, "aud": "client", "sid": "sid-ada", "jti": "old",
            "iat": 1, "exp": 4_000_000_000_u64,
            "events": {"http://schemas.openid.net/event/backchannel-logout": {}}
        });
        let token = app.issuer.sign("Logout+JWT", &claims).await;

        assert_eq!(status(&receiver, &token).await, 200);
    }

    /// The app with one session, and its receiver.
    async fn logged_in() -> (App, ZitadelBackChannelReceiver) {
        let app = app();
        let (_, discovery) = crate::grant::tests::client(&app.services);
        let receiver = receiver(&app, discovery);
        app.log_in().await;
        (app, receiver)
    }

    async fn status(receiver: &ZitadelBackChannelReceiver, body: &str) -> u16 {
        receiver.receive(post(body)).await.status().as_u16()
    }

    async fn typed(header: serde_json::Value) -> u16 {
        let (app, receiver) = logged_in().await;
        let claims = serde_json::json!({
            "iss": ZitadelFakeIssuer::ISSUER, "aud": "client", "sid": "sid-ada", "jti": "typed",
            "iat": NOW, "exp": NOW + 60,
            "events": {"http://schemas.openid.net/event/backchannel-logout": {}}
        });
        let signer = app.issuer.signer.as_ref();
        let token = ZitadelJwt::sign(signer, header, &claims).await.unwrap();
        status(&receiver, &token).await
    }

    #[tokio::test]
    async fn the_media_type_of_a_logout_token_is_accepted() {
        let (app, receiver) = logged_in().await;
        let claims = serde_json::json!({
            "iss": ZitadelFakeIssuer::ISSUER, "aud": "client", "sid": "sid-ada", "jti": "media",
            "iat": NOW, "exp": NOW + 60,
            "events": {"http://schemas.openid.net/event/backchannel-logout": {}}
        });
        let token = app.issuer.sign("application/logout+jwt", &claims).await;

        assert_eq!(status(&receiver, &token).await, 200);
    }

    #[tokio::test]
    async fn a_type_that_is_null_is_refused() {
        let status = typed(serde_json::json!({"typ": null})).await;

        assert_eq!(status, 400);
    }

    #[tokio::test]
    async fn a_logout_token_without_a_type_is_accepted() {
        assert_eq!(typed(serde_json::json!({})).await, 200);
    }

    #[tokio::test]
    async fn an_access_token_is_refused() {
        let (app, receiver) = logged_in().await;
        let user = ZitadelFakeUser::new("ada");
        let access = app.issuer.access_token(&user, "https://api", 3600).await;

        assert_eq!(status(&receiver, &access).await, 400);
        assert!(app.stored().await);
    }

    #[tokio::test]
    async fn nonsense_is_refused() {
        let (_, receiver) = logged_in().await;

        assert_eq!(status(&receiver, "nonsense").await, 400);
    }

    #[tokio::test]
    async fn a_logout_token_ends_the_session() {
        let (app, receiver) = logged_in().await;
        let token = app.issuer.logout_token(None, Some("sid-ada")).await;

        assert_eq!(status(&receiver, &token).await, 200);
        assert!(!app.stored().await);
    }

    #[tokio::test]
    async fn a_logout_token_works_once() {
        let (app, receiver) = logged_in().await;
        let token = app.issuer.logout_token(None, Some("sid-ada")).await;
        assert_eq!(status(&receiver, &token).await, 200);

        assert_eq!(status(&receiver, &token).await, 400);
    }

    #[tokio::test]
    async fn only_a_post_is_taken() {
        let (_, receiver) = logged_in().await;
        let get = http::Request::get("/").body(Bytes::new()).unwrap();

        let answer = receiver.receive(get).await;

        assert_eq!(answer.status(), http::StatusCode::METHOD_NOT_ALLOWED);
        assert_eq!(answer.headers()[http::header::ALLOW], "POST");
    }

    #[tokio::test]
    async fn a_logout_message_can_come_again_after_a_failure_of_the_store() {
        let app = app();
        let (_, discovery) = crate::grant::tests::client(&app.services);
        let mut receiver = receiver(&app, discovery);
        receiver.index = Arc::new(FailsOnce::default());
        let token = app.issuer.logout_token(None, Some("sid-ada")).await;

        let mut statuses = Vec::new();
        for _ in 0..3 {
            statuses.push(receiver.receive(post(&token)).await.status().as_u16());
        }

        assert_eq!(statuses, [503, 200, 400]);
    }
}

/// Sessions that live in cookies cannot be ended from outside, so there is no receiver.
#[tokio::test]
async fn back_channel_needs_an_index() {
    let auth = ZitadelAuth::builder(web_config())
        .http_client(app().issuer)
        .build()
        .unwrap();
    let request = http::Request::post("/auth/backchannel-logout")
        .body(String::from("logout_token=x"))
        .unwrap();

    let answer = auth.routes().unwrap().call(request).await.unwrap();

    assert_eq!(answer.status(), http::StatusCode::NOT_FOUND);
}

#[derive(Default)]
struct Deleted;

#[async_trait]
impl ZitadelSessionIndex for Deleted {
    async fn delete_by_user(&self, _: &ZitadelUserId) -> Result<()> {
        Ok(())
    }
    async fn delete_by_server_session(&self, _: &ZitadelServerSessionId) -> Result<()> {
        Ok(())
    }
}

#[tokio::test]
async fn logout_vectors() {
    let vectors = json_logout();
    let clock = ZitadelFixedClock::at(vectors["now"].as_u64().unwrap());
    let services = services(crate::testkit::ZitadelScriptedTransport::default(), clock);
    let keys: Vec<_> = vectors["jwks"]["keys"]
        .as_array()
        .unwrap()
        .iter()
        .map(|k| crate::jose::ZitadelPublicKey::from_jwk(k).unwrap())
        .collect();
    let issuer: ZitadelIssuer = vectors["issuer"].as_str().unwrap().parse().unwrap();
    let receiver = ZitadelBackChannelReceiver::new(
        issuer.clone(),
        vectors["clientId"].as_str().unwrap().parse().unwrap(),
        ZitadelDiscovery::new(issuer, services.clone()),
        Arc::new(crate::jose::Keys::new(Some(
            crate::jose::ZitadelKeySet::fixed(keys),
        ))),
        crate::jose::ZitadelStandardAlgorithms::all(),
        Arc::new(Deleted),
        services,
        60,
    );
    for case in json_logout()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let token = case["token"].as_str().unwrap();
        let status = receiver.receive(post(token)).await.status();
        assert_eq!(
            Some(status.is_success()),
            case["accepted"].as_bool(),
            "{}",
            case["name"]
        );
    }
}

#[tokio::test]
async fn a_hosted_logout_clears_the_cookie_when_the_server_is_down() {
    let transport = crate::testkit::ZitadelScriptedTransport::default();
    transport.fail();
    let session = crate::session::ZitadelHostedSession::new(
        "abc".parse().unwrap(),
        ZitadelSecret::new("x"),
        std::sync::Arc::new(transport),
        std::sync::Arc::new(ZitadelFixedClock::at(NOW)),
    )
    .for_server("https://zitadel.test".parse().unwrap(), true)
    .unwrap();
    let logout = ZitadelLogout::hosted(
        session,
        "/bye".to_owned(),
        "https://zitadel.test".to_owned(),
    );
    let request = http::Request::post("https://app.test/auth/logout")
        .header("host", "app.test")
        .header("cookie", "__Host-zitadel_session_abc=tok")
        .body(())
        .unwrap()
        .into_parts()
        .0;
    let options = ZitadelLogoutStartOptions::new();

    let redirect = logout.start(&request, options).await.unwrap();

    assert_eq!(redirect.location.to_string(), "/bye");
    assert_eq!(redirect.cookies.len(), 1);
}

#[tokio::test]
async fn logout_only_returns_to_this_site() {
    let app = app();
    for (asked, expected) in [
        ("/orders?page=2", "/orders?page=2"),
        ("/", "/"),
        ("//evil.example.com", "/"),
        (r"/\evil.example.com", "/"),
        ("/%2F%2Fevil.example.com", "/"),
        ("/%5Cevil.example.com", "/"),
        ("https://evil.example.com/a", "/"),
        ("javascript:alert(1)", "/"),
        ("orders", "/"),
    ] {
        let options = ZitadelLogoutStartOptions::new().return_to(asked);
        let redirect = app.logout.start(&request("/", &[]), options).await.unwrap();
        assert_eq!(redirect.location.to_string(), expected, "{asked}");
    }
}

/// An index whose first deletion fails.
#[derive(Default)]
struct FailsOnce(std::sync::atomic::AtomicBool);

#[async_trait]
impl ZitadelSessionIndex for FailsOnce {
    async fn delete_by_user(&self, _: &ZitadelUserId) -> Result<()> {
        Ok(())
    }
    async fn delete_by_server_session(&self, _: &ZitadelServerSessionId) -> Result<()> {
        if self.0.swap(true, std::sync::atomic::Ordering::Relaxed) {
            Ok(())
        } else {
            Err(ZitadelAuthError::unavailable())
        }
    }
}

fn json_logout() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("by session"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}"#, r#"{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"a","sid":"s1"}"#)), "accepted": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("by user, type JWT"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"JWT"}"#, r#"{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"b","sub":"ada"}"#)), "accepted": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("no event"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}"#, r#"{"aud":"app","exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"c","sid":"s1"}"#)), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("with nonce"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}"#, r#"{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"d","nonce":"n","sid":"s1"}"#)), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("wrong audience"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}"#, r#"{"aud":"other","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"e","sid":"s1"}"#)), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("wrong issuer"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}"#, r#"{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://evil.example.com","jti":"f","sid":"s1"}"#)), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("expired"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}"#, r#"{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1799996400,"iat":1799996300,"iss":"https://zitadel.example.com","jti":"g","sid":"s1"}"#)), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("no token ID"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}"#, r#"{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","sid":"s1"}"#)), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("no user and no session"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}"#, r#"{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"h"}"#)), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("access token type"), "token": serde_json::Value::from(keys::jws("rsa-1", r#"{"alg":"RS256","kid":"rsa-1","typ":"at+jwt"}"#, r#"{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"i","sid":"s1"}"#)), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("wrong key"), "token": serde_json::Value::from(keys::jws("other-rsa", r#"{"alg":"RS256","kid":"rsa-1","typ":"logout+jwt"}"#, r#"{"aud":"app","events":{"http://schemas.openid.net/event/backchannel-logout":{}},"exp":1800000120,"iat":1800000000,"iss":"https://zitadel.example.com","jti":"k","sid":"s1"}"#)), "accepted": serde_json::Value::Bool(false) })]), "clientId": serde_json::Value::from("app"), "issuer": serde_json::Value::from("https://zitadel.example.com"), "jwks": serde_json::json!({ "keys": serde_json::Value::Array(vec![keys::jwk_with("rsa-1", keys::jwk_with("rsa-1", serde_json::json!({ "use": serde_json::Value::from("sig"), "kid": serde_json::Value::from("rsa-1"), "alg": serde_json::Value::from("RS256") })))]) }), "now": serde_json::Value::from(1800000000) })
}

mod node_parity {
    use super::*;
    use serde_json::json;

    fn state_of(redirect: &ZitadelRedirect) -> String {
        let url = Url::parse(&redirect.location.to_string()).unwrap();
        url.query_pairs()
            .into_owned()
            .collect::<HashMap<String, String>>()["state"]
            .clone()
    }

    async fn logged_in_with_receiver() -> (App, ZitadelBackChannelReceiver) {
        let app = app();
        let (_, discovery) = crate::grant::tests::client(&app.services);
        let receiver = receiver(&app, discovery);
        app.log_in().await;
        (app, receiver)
    }

    fn logout_claims(jti: &str) -> serde_json::Value {
        json!({
            "iss": ZitadelFakeIssuer::ISSUER, "aud": "client", "sid": "sid-ada", "jti": jti,
            "iat": NOW, "exp": NOW + 60,
            "events": {"http://schemas.openid.net/event/backchannel-logout": {}}
        })
    }

    #[tokio::test]
    async fn a_return_address_with_a_dot_is_kept() {
        let app = app();
        let cookies = app.log_in().await;
        let options = ZitadelLogoutStartOptions::new().return_to("/bye.html");
        let redirect = app
            .logout
            .start(&request("/", &cookies), options)
            .await
            .unwrap();
        let back = format!("/auth/logout/callback?state={}", state_of(&redirect));

        let finished = app
            .logout
            .finish(&request(&back, &redirect.cookies))
            .unwrap();

        assert_eq!(finished.location.to_string(), "/bye.html");
    }

    #[tokio::test]
    async fn a_state_that_is_shorter_longer_or_in_another_case_is_refused() {
        let app = app();
        let cookies = app.log_in().await;
        let redirect = app
            .logout
            .start(&request("/", &cookies), ZitadelLogoutStartOptions::new())
            .await
            .unwrap();
        let state = state_of(&redirect);
        for changed in [
            state[1..].to_owned(),
            format!("{state}x"),
            state.to_uppercase(),
        ] {
            let back = request(
                &format!("/auth/logout/callback?state={changed}"),
                &redirect.cookies,
            );
            let error = app.logout.finish(&back).unwrap_err();
            assert_eq!(error.code().as_str(), "callback_invalid", "{changed}");
        }
    }

    #[tokio::test]
    async fn a_logout_cookie_the_application_did_not_seal_is_refused() {
        let app = app();
        let cookie = http::HeaderValue::from_static("__Host-zitadel-logout=x./bye");
        let back = request("/auth/logout/callback?state=x", &[cookie]);

        let error = app.logout.finish(&back).unwrap_err();

        assert_eq!(error.code().as_str(), "callback_invalid");
    }

    #[tokio::test]
    async fn a_logout_token_of_type_jwt_ends_the_session() {
        let (app, receiver) = logged_in_with_receiver().await;
        let token = ZitadelJwt::sign(
            app.issuer.signer.as_ref(),
            json!({"typ": "JWT"}),
            &logout_claims("jwt-type"),
        )
        .await
        .unwrap();

        let status = receiver.receive(post(&token)).await.status().as_u16();

        assert_eq!(status, 200);
        assert!(!app.stored().await);
    }

    #[tokio::test]
    async fn a_logout_token_of_type_logout_jwt_ends_the_session() {
        let (app, receiver) = logged_in_with_receiver().await;
        let token = ZitadelJwt::sign(
            app.issuer.signer.as_ref(),
            json!({"typ": "logout+jwt"}),
            &logout_claims("logout-jwt-type"),
        )
        .await
        .unwrap();

        let status = receiver.receive(post(&token)).await.status().as_u16();

        assert_eq!(status, 200);
        assert!(!app.stored().await);
    }

    #[tokio::test]
    async fn a_type_that_is_a_number_is_refused() {
        let (app, receiver) = logged_in_with_receiver().await;
        let token = ZitadelJwt::sign(
            app.issuer.signer.as_ref(),
            json!({"typ": 5}),
            &logout_claims("number"),
        )
        .await
        .unwrap();

        let status = receiver.receive(post(&token)).await.status().as_u16();

        assert_eq!(status, 400);
    }

    #[tokio::test]
    async fn two_equal_messages_at_the_same_moment_are_accepted_once() {
        let (app, receiver) = logged_in_with_receiver().await;
        let token = app.issuer.logout_token(None, Some("sid-ada")).await;

        let (first, second) = tokio::join!(
            receiver.receive(post(&token)),
            receiver.receive(post(&token))
        );

        let mut statuses = [first.status().as_u16(), second.status().as_u16()];
        statuses.sort_unstable();
        assert_eq!(statuses, [200, 400]);
    }

    #[tokio::test]
    async fn a_logout_token_over_one_mebibyte_is_refused_and_keeps_the_session() {
        let (app, receiver) = logged_in_with_receiver().await;
        let mut claims = logout_claims("big");
        claims["padding"] = json!("a".repeat(1024 * 1024));
        let token = app.issuer.sign("Logout+JWT", &claims).await;

        let status = receiver.receive(post(&token)).await.status().as_u16();

        assert_eq!(status, 400);
        assert!(app.stored().await);
    }
}
