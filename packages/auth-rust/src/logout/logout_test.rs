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
        Arc::new(tokio::sync::OnceCell::new_with(Some(ZitadelKeySet::fixed(
            keys,
        )))),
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
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("by session"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImEiLCJzaWQiOiJzMSJ9.RTHbjq1B0HPReio4ytoRDGGOvxSskpwvefxOPUe44wf93agdRN5BbglCvmjAtpdb8QsCKPUQNskZCnu2ItbscFOVdCH02umnfm9ZoAEbllIudvu2X8lGuFVkBSwVz79U4v7vR5tkU8nVNLzJ1IV-AKivUXpciQSyqC18ZLMRjxdCWK10eZDYWRdGlZuAuuaGnUu1-1PGsgr2IsgvSTuDHeKXAxtl03UN1-OlKopm44x9KeWftFrElHU7sm89AgvWCNSJVtKxC6dXfy_VMXht2otIprCMS6QfcBaWrqT6rD61LxpFppBSvg73yo4H-vo0kQtbN8rCjPWHG_g6a9Fcdw"), "accepted": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("by user, type JWT"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImIiLCJzdWIiOiJhZGEifQ.V4JmqHmeQjh6W7QMCZinsSqsZYUyc9JV2-zXTMg3_L7hXZ2aUQBFTuDVGpg3LrcymHTe1Gy7sZIU5DShNZe-fgoe18WPzuN0Yv500b9hqRUF2zfEfJaSukYi_N_7lmM8y-vO0mMP_zEgi0NKJTYAkRoHSJyBR_85GB3fD9QR49p5DE7ZBJivgC-4zDosYumeQs87lkDxr0a--50j2q84pegTNGua2NAhykXBxJo30bcukso9GBOfKyVw9_vFGiuwuIvdUebre6dp4RWzYHO8jkRtOkJECiRJVnkUbYOcQSf9FAgzG3z_43DAurEqn5sSYDtsVf663Z2IkDQS8wRC3A"), "accepted": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("no event"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiYyIsInNpZCI6InMxIn0.aIxmOMgTq5K0VCozfLBe-OkgkNPXrkPASl0nY9vlZ9gu5-Zx9cOVYuOfQeoCR7ylpkX2SE0EV4yTO-ZmPzwqSscnbuK0iVCoOTcAkyOBnTP5cinIBm8UXYVerOOEoeSXliiLMsV6EYZ5wVUynS1Ok2Z-dNGRSiAeIbATQDmiUTUkvxbbGP3hwxCGMTXCGsnlblRGiwNT1aQp1mC55XVKY9-2eR3_t-Fkk16MFepx2S5MdbU2g7epY68irV91wyUvGBY3erwkI2TpzYWzU4l989CUoryAwxnoDPiVQSZ4-u5sBurwRHYvJr3obNuXsyoeSHl5vtaUpF7gaBA5rHWrhQ"), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("with nonce"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImQiLCJub25jZSI6Im4iLCJzaWQiOiJzMSJ9.HyEJX9SCDq4yhPtsTIVOqoEWw-wa4EhU0EsKnYJCSuPupMqiUDNR0jXZyycG_c0rTt3apBI7LZ5K1obr9MxomWuITgn8rklsllWLmN5aIdIkMZjITmRi_5ExIRcEe4JqpyrXQUdGQMj5sipcPEBberqpm1wGnuZe54HR5K6yvxXxak4WUdBVHIRrWQt7QginuzvXzB_TMqq7S6Ftt6zIH8z9vCsYc1o9qSfu4EKPegeg9_23Hy2KO8SSMFysFKE_eNs-NKyptz57IsMeDHKf738DtaCIq6s_R8BaTB-aaDkxYev03ysOAHwta_EaJEMTXIMpHfKY6bebAOpXb013HQ"), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("wrong audience"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJvdGhlciIsImV2ZW50cyI6eyJodHRwOi8vc2NoZW1hcy5vcGVuaWQubmV0L2V2ZW50L2JhY2tjaGFubmVsLWxvZ291dCI6e319LCJleHAiOjE4MDAwMDAxMjAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiZSIsInNpZCI6InMxIn0.I-Ghm7aR4kWidOUlIvJwydrViKGSpriCJfCiGZ1mVZo5nIdRUJ1rZg-u5BHcXhJH_Eya2NpYotKGyQHYB6Hztz7CYPH1eMMZUCWD3xzPLmzrcn3yLDV8wCVMdLb9QyTpuIn02YBqWUQjqdnCbAsIgjtgbWttFD77YFqiXJKTHXv2Ah2qO5bfIwsc-AoeIp9MfSuvWlGAhoys0yLQ47tMQ3wJDUXcHzfqtIldplAGfI3zy3kn7_FdN1oD51VlR5TgEkpiqDm4zry80Y6-WKbnPyYPHbVphfGtfIgBSmKZEjD1dwGTVI9USMtuU38eWlyngPC1kxj2103C0E4QwfLVXQ"), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("wrong issuer"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImYiLCJzaWQiOiJzMSJ9.clydkLoJWL-_DEXBQZ_24AJS-KZFpi343EwmPogEQDXlBHtQdboGKQJ6slCu5xJq2WYU8_Q_X6E2eD4c92wkCezB6u85jCcYwSSwuic-ZYMF2YOmg_xAoK9kc0-YYNr6DuqYSi-MIBLnTBfWEAB458MsM1kjV3qWFJj31l4ZW8sw816-xUes_f_vO8ypOpCM-5MnKUe4GQEn_7MisN_cDk8w1gxSGLm3BLbxvksnDxOZFmGQ5sCoRTGlc3LY7J30Y7zx-n-t51nCgV-EtM6wIwJhVB8_lNa8sbSPONLt7qWgA8dtxYR1qefSmM0tziMMnDcnjS5iBdYxmCngbcT9vw"), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("expired"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTYzMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImciLCJzaWQiOiJzMSJ9.L0C6TWhY5iGs2K8Catd3B6g6KBo5JIkbSeVLVJdDGZOGcqWOtpUFCKQ-bNMrSwoy_UijwLp0RxK8I1tiwul6daiRoDeEj8FPY016QUb3EOCy-7uonz4asq_JXLSsn5Q4Sabn05jrqmuayoI4cYYcwaweoCMrqz1bIQGr8MV8tJWBQ22M2oDGf1hglNmvOZj5IJroTmvDYwuvIwrSWsMq7GgNHppjeYrbTv7snAugq39f6eYOZG5nFRyyU5oEaGlZyACU4UVX-ryfZU1bdprbsMFOuboJ3y1V-5B3aIBnBC6lJArpnXa01EjeF94jDiFkCiZcLxsXgBuvOOsfWKAHJg"), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("no token ID"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsInNpZCI6InMxIn0.Ze1XbfiZEBccodCc7BeGomAng0o4flLv-A9BhkSqxUFzgn6YTJfpC97wPydz9B95Nn4LUOGT0ZRyxQpRTpzEhrhF5DC-QzFsllTCCbNXd1BtZiVNXnmg6ksySF1jBWj22oFoFd01fOMGl6wRXC_wKhhFpES1ZBmrjto2oPc-TwPD6AoW0IG5mMYcErxGIo6VKYwU-sJfCgqI5tktR4Na3IoB0lqBn9zP42sxKDhUvQ85m0e6Wctpy3Sv5JGUYKDLfWqjEMsXMU5ObNHBGOwtc2Vb5gDQzyYicV-O8Z5CKgv-gmR4xYG1Og9ib1mBj4nqqUTT0XYspQu4CgXNtFRfpQ"), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("no user and no session"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImgifQ.gvgS2FPIsW9-UywMx-E3ZaqE2ICGANOhMhHOh5BKPHNIdiqF7H1bwAl77od44LI8M-_dkBevWdRL5KKLBTKroVT6ciWnphdDNbdDJYNdFiQse02_O9J3BZ6Mq4sBWuvYpcinaeO8YPLB4dcWoF78lkpNdJCiKScV2sLxVFr9sEECij2lJqCgkfxdLAWvvXz_CcdWN1C1OschaBLYWHqNao-UXZeP1q38MXbz5jQlQ8Bck06Ea68lR04NrzLX5XxO16hRjVYV3av17SnUbh5wODcJ2Hq65dXOiZV-jkKApybjlJZTZZOBjKrAqmKpsum_pKjD2aFye96tgmwkMg0v3A"), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("access token type"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImkiLCJzaWQiOiJzMSJ9.iCnt7jkTrk0Sgviat4SxU4Ewe2i7HxgjS5V53sYVcEwFMiUMbrOVLXeGdXwg-MSq9fCFQ8Qku08QydWeytMLWXSJyroKcJkl9ddMxkI7JrTY5AY16HFAEUwMSxShTkUsYE8IeYfpPCkiibE8MVEu-W5ufjoXIIFqWh1y2R8PAy0D1FZ5c15kYngK5LLNQZIjfH_i5Cw-z76UJ0e4W3wiVX5z0FflnzZshSy03DUyPqzDMEbB2ljJVwe56GC59ZvR9BaQBxb6vRdYTBEnBLZ_a-Qrh1NClfQk8MnC8BjlFHaIk0_iNkQGJzKtj6X70KHPwPoSDT7RAAWQKjERw_QFfg"), "accepted": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("wrong key"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOiJhcHAiLCJldmVudHMiOnsiaHR0cDovL3NjaGVtYXMub3BlbmlkLm5ldC9ldmVudC9iYWNrY2hhbm5lbC1sb2dvdXQiOnt9fSwiZXhwIjoxODAwMDAwMTIwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImsiLCJzaWQiOiJzMSJ9.ClqV9bu5QwXiqGAWSrLWo9QEnyxF1ra8ZjF2ypd8Hdk2p4l58yjs95ZcFzxivwreQpcG8d3IlZyXlDDB1VMAwfRmM1Ykzg0iTnigtUbkEr_e5Za9uLUyjuVu6kHC3bTQD8pXUs4pFa9jlwLZEHUYaV52R-Z1Rvg0C-9qye-0yJdNSbbgRr5GqrwQ4mmaTRy8WBTRaCAj46k-UnIXnkTXJpedDm07zsVoFplBdt_9yV4krp3mGC3EilhsKc8APpvQUAdVzPlpgQ_K-RVkScU6j8Ju1GOofwEQY-dACr2WC8fzryGYRz-uyKbXQiLyElcz4Ks2evUfiq7JbuRxkbKqJQ"), "accepted": serde_json::Value::Bool(false) })]), "clientId": serde_json::Value::from("app"), "issuer": serde_json::Value::from("https://zitadel.example.com"), "jwks": serde_json::json!({ "keys": serde_json::Value::Array(vec![serde_json::json!({ "use": serde_json::Value::from("sig"), "kty": serde_json::Value::from("RSA"), "kid": serde_json::Value::from("rsa-1"), "alg": serde_json::Value::from("RS256"), "n": serde_json::Value::from("nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-I0qbNwW4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXXrJR6dQ2G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5IyfcdeHzd8ghiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q"), "e": serde_json::Value::from("AQAB") })]) }), "now": serde_json::Value::from(1800000000) })
}
