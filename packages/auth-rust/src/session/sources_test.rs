#![allow(clippy::unreadable_literal)]
use super::*;
use crate::auth::ZitadelAuth;
use crate::config::ZitadelAuthConfig;
use crate::jose::ZitadelClaims;
use crate::port::ZitadelSystemClock;
use crate::session::tests::{LIFETIME, World, login, request, sealer, url};
use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport};
use serde_json::{Value, json};
use std::time::Duration;

const API: &str = "https://api.test";

fn resource(address: &str) -> crate::identifier::ZitadelResourceUrl {
    address.parse().unwrap()
}

fn value(cookie: &HeaderValue) -> &str {
    let pair = cookie.to_str().unwrap().split(';').next().unwrap();
    pair.split_once('=').unwrap().1
}

fn name(cookie: &HeaderValue) -> &str {
    cookie.to_str().unwrap().split('=').next().unwrap()
}

fn vector_sealer(vectors: &Value) -> ZitadelSealer {
    let secret = ZitadelSecret::new(vectors["secret"].as_str().unwrap());
    ZitadelSealer::new(&[secret]).unwrap()
}

fn open(sealer: &ZitadelSealer, purpose: &str, value: &str) -> Value {
    serde_json::from_slice(&sealer.open(purpose, value).unwrap()).unwrap()
}

/// The cookie source of the shared vectors at the time of this payload.
fn source_of(vectors: &Value, payload: &Value) -> ZitadelCookieSession {
    let clock = ZitadelFixedClock::at(payload["now"].as_u64().unwrap());
    let services = crate::testkit::services(ZitadelScriptedTransport::default(), clock);
    ZitadelCookieSession::new(vector_sealer(vectors), LIFETIME, &url(), services)
}

fn sent(payload: &Value) -> Parts {
    let cookie = format!("{SESSION_COOKIE}={}", payload["sealed"].as_str().unwrap());
    request(&[HeaderValue::from_str(&cookie).unwrap()])
}

mod cookie_round_trip {
    use super::*;

    #[test]
    fn the_first_cookie_of_a_name_wins() {
        let (parts, ()) = http::Request::get("/")
            .header(http::header::COOKIE, "a=1; a=2")
            .body(())
            .unwrap()
            .into_parts();
        assert_eq!(Cookies::read(&parts)["a"], "1");
    }

    async fn saved() -> (ZitadelCookieSession, Vec<HeaderValue>) {
        let source = World::new().cookie_source();
        let mut stored = login();
        let mut held = stored.tokens.clone();
        held.project = Some("287456".parse().unwrap());
        stored.resources.insert(resource(API), held);
        let cookies = source.save(&stored).await.unwrap();
        (source, cookies)
    }

    async fn loaded() -> ZitadelUserSession {
        let (source, cookies) = saved().await;
        source.load(&request(&cookies)).await.unwrap().unwrap()
    }

    #[tokio::test]
    async fn keeps_the_session_in_one_protected_cookie() {
        let (_, cookies) = saved().await;

        let first = cookies[0].to_str().unwrap();
        assert_eq!(name(&cookies[0]), "__Host-zitadel-session");
        for attribute in ["; Secure", "; HttpOnly", "; Path=/;"] {
            assert!(first.contains(attribute), "{attribute}");
        }
        assert!(!first.contains("access-old"));
    }

    #[tokio::test]
    async fn the_session_is_read_back() {
        let session = loaded().await;

        assert_eq!(session.user_id.as_str(), "ada");
        let project = session.resources[&resource(API)].project.as_ref();
        assert_eq!(project.unwrap().as_str(), "287456");
    }

    #[tokio::test]
    async fn a_resource_has_its_token() {
        let session = loaded().await;

        let token = session.access_token_for(&resource(API)).unwrap();

        assert_eq!(token.reveal(), "access-old");
    }

    #[tokio::test]
    async fn another_resource_needs_a_login() {
        let session = loaded().await;

        let other = session.access_token_for(&resource("https://other.test"));

        assert_eq!(other.unwrap_err().code().as_str(), "login_required");
    }

    #[test]
    fn has_no_prefix_over_http() {
        let http = url::Url::parse("http://localhost:3000/").unwrap();
        assert_eq!(
            Cookies::for_address(&http).name(SESSION_COOKIE),
            "zitadel-session"
        );
    }

    #[tokio::test]
    async fn junk_in_the_cookie_is_no_session() {
        let source = World::new().cookie_source();
        let junk = [HeaderValue::from_static("__Host-zitadel-session=junk")];
        assert!(source.load(&request(&junk)).await.unwrap().is_none());
    }

    #[tokio::test]
    async fn debug_text_hides_the_token() {
        let session = loaded().await;

        assert!(!format!("{session:?} {session:#?}").contains("access-old"));
    }
}

fn claims(name: &str, length: usize) -> ZitadelClaims {
    serde_json::from_value(json!({name: "a".repeat(length)})).unwrap()
}

mod cookie_chunks_and_limit {
    use super::*;

    async fn saved() -> (ZitadelCookieSession, Vec<HeaderValue>) {
        let source = World::new().cookie_source();
        let mut big = login();
        big.claims = claims("x", 9000);
        let cookies = source.save(&big).await.unwrap();
        (source, cookies)
    }

    #[tokio::test]
    async fn a_large_session_is_split_and_read_back() {
        let (source, cookies) = saved().await;

        assert_eq!(name(&cookies[0]), "__Host-zitadel-session.1");
        let session = source.load(&request(&cookies)).await.unwrap().unwrap();
        assert_eq!(session.claims.string("x").unwrap().len(), 9000);
    }

    #[tokio::test]
    async fn the_end_clears_every_part() {
        let (source, cookies) = saved().await;
        let session = source.load(&request(&cookies)).await.unwrap().unwrap();

        let cleared = source.end(session).await.unwrap();

        assert_eq!(cleared.len(), cookies.len());
    }

    #[tokio::test]
    async fn a_smaller_session_clears_the_unused_chunks() {
        let (source, cookies) = saved().await;
        let parts = cookies
            .iter()
            .filter(|c| name(c).starts_with("__Host-zitadel-session.") && !value(c).is_empty())
            .count();
        let mut loaded = source.load(&request(&cookies)).await.unwrap().unwrap();
        loaded.claims = ZitadelClaims::default();

        let small = source.save(&loaded).await.unwrap();

        let cleared = small
            .iter()
            .filter(|c| name(c).starts_with("__Host-zitadel-session.") && value(c).is_empty())
            .count();
        assert_eq!(cleared, parts);
    }

    #[tokio::test]
    async fn clears_the_parts_of_an_earlier_login() {
        let source = World::new().cookie_source();
        let cookies = source.save(&login()).await.unwrap();

        let cleared = cookies
            .iter()
            .filter(|c| name(c).starts_with("__Host-zitadel-session.") && value(c).is_empty())
            .count();

        assert_eq!(cleared, 9);
    }

    #[tokio::test]
    async fn the_end_of_a_small_login_clears_every_part() {
        let source = World::new().cookie_source();
        let cookies = source.save(&login()).await.unwrap();
        let session = source.load(&request(&cookies)).await.unwrap().unwrap();

        let cleared = source.end(session).await.unwrap();

        assert_eq!(cleared.len(), 10);
    }

    #[tokio::test]
    async fn refuses_a_session_that_is_too_large() {
        let source = World::new().cookie_source();
        let mut big = login();
        big.claims = claims("x", 40_000);

        let error = source.save(&big).await.unwrap_err();

        assert_eq!(error.code().as_str(), "session_too_large");
    }
}

mod cookie_ends {
    use super::*;

    async fn found_after(seconds: u64) -> bool {
        let world = World::new();
        let source = world.cookie_source();
        let cookies = source.save(&login()).await.unwrap();
        world.clock.advance(Duration::from_secs(seconds));
        source.load(&request(&cookies)).await.unwrap().is_some()
    }

    #[tokio::test]
    async fn at_the_idle_limit() {
        assert!(!found_after(3600).await);
    }

    #[tokio::test]
    async fn at_the_longest_lifetime() {
        assert!(!found_after(5 * 3600).await);
    }

    #[tokio::test]
    async fn treats_a_changed_cookie_as_no_session() {
        let source = World::new().cookie_source();
        let cookies = source.save(&login()).await.unwrap();
        let tampered = format!("{SESSION_COOKIE}=AQAB{}", &value(&cookies[0])[4..]);
        let tampered = [HeaderValue::from_str(&tampered).unwrap()];

        assert!(source.load(&request(&tampered)).await.unwrap().is_none());
    }
}

#[tokio::test]
async fn clears_the_cookie_of_an_expired_session() {
    let world = World::new();
    let cookie = world.cookie_source();
    let cookies = cookie.save(&login()).await.unwrap();
    let store = ZitadelMemoryStore::default();
    let stored = ZitadelStoredSession::new(
        store.clone(),
        sealer(),
        LIFETIME,
        &url(),
        world.services.clone(),
    );
    let stored_cookies = stored.save(&login()).await.unwrap();
    world.clock.advance(Duration::from_secs(5 * 3600));

    let (none, nothing) = cookie.load_lapsing(&request(&[])).await.unwrap();
    assert!(none.is_none() && nothing.is_empty());

    let (session, cleared) = cookie.load_lapsing(&request(&cookies)).await.unwrap();
    let names: Vec<&str> = cleared.iter().map(name).collect();
    assert!(session.is_none());
    assert_eq!(names.len(), 10);
    assert!(names.contains(&SESSION_COOKIE));
    assert!(names.contains(&"__Host-zitadel-session.9"));
    assert!(
        cleared
            .iter()
            .all(|c| c.to_str().unwrap().contains("Max-Age=0"))
    );

    let (session, cleared) = stored
        .load_lapsing(&request(&stored_cookies))
        .await
        .unwrap();
    assert!(session.is_none());
    assert_eq!(cleared.len(), 1);
    assert_eq!(name(&cleared[0]), SESSION_COOKIE);
    assert!(cleared[0].to_str().unwrap().contains("Max-Age=0"));
    let id = "s1".parse().unwrap();
    assert!(store.read(&id).await.unwrap().is_none());
}

mod stored_session {
    use super::*;

    struct Stored {
        store: ZitadelMemoryStore,
        source: ZitadelStoredSession,
        cookies: Vec<HeaderValue>,
    }

    async fn stored() -> Stored {
        let world = World::new();
        let store = ZitadelMemoryStore::default();
        let source = ZitadelStoredSession::new(
            store.clone(),
            sealer(),
            LIFETIME,
            &url(),
            world.services.clone(),
        );
        let cookies = source.save(&login()).await.unwrap();
        Stored {
            store,
            source,
            cookies,
        }
    }

    impl Stored {
        async fn load(&self) -> Option<ZitadelUserSession> {
            self.source.load(&request(&self.cookies)).await.unwrap()
        }
    }

    struct Down;

    fn down() -> ZitadelAuthError {
        ZitadelAuthError::store_unavailable(std::io::Error::other("down"))
    }

    #[async_trait]
    impl ZitadelUserSessionStore for Down {
        async fn create(&self, _: ZitadelUserSessionRecord) -> Result<()> {
            Err(down())
        }

        async fn read(&self, _: &ZitadelSessionId) -> Result<Option<ZitadelUserSessionRecord>> {
            Err(down())
        }

        async fn update_if_present(&self, _: ZitadelUserSessionRecord) -> Result<bool> {
            Err(down())
        }

        async fn delete(&self, _: &ZitadelSessionId) -> Result<()> {
            Err(down())
        }
    }

    #[tokio::test]
    async fn maps_a_failing_store() {
        let world = World::new();
        let source =
            ZitadelStoredSession::new(Down, sealer(), LIFETIME, &url(), world.services.clone());

        let error = source.save(&login()).await.unwrap_err();

        assert_eq!(error.code().as_str(), "store_unavailable");
    }

    #[tokio::test]
    async fn the_cookie_holds_only_the_id() {
        let stored = stored().await;

        assert!(stored.cookies[0].as_bytes().len() < 200);
    }

    #[tokio::test]
    async fn deletes_the_record_at_the_end() {
        let stored = stored().await;
        let session = stored.load().await.unwrap();

        stored.source.end(session).await.unwrap();

        let id = "s1".parse().unwrap();
        assert!(stored.store.read(&id).await.unwrap().is_none());
    }

    #[tokio::test]
    async fn the_record_is_sealed() {
        let stored = stored().await;

        let id = "s1".parse().unwrap();
        let record = stored.store.read(&id).await.unwrap().unwrap();

        assert!(!String::from_utf8_lossy(&record.sealed).contains("access-old"));
        assert!(stored.load().await.is_some());
    }

    #[tokio::test]
    async fn a_logout_at_the_server_ends_it() {
        let stored = stored().await;
        let session = stored.load().await.unwrap();

        let server = "z1".parse().unwrap();
        stored
            .store
            .delete_by_server_session(&server)
            .await
            .unwrap();

        assert!(stored.load().await.is_none());
        let error = stored.source.save(&session).await.unwrap_err();
        assert_eq!(error.code().as_str(), "login_required");
    }

    #[tokio::test]
    async fn the_end_of_the_user_ends_it() {
        let stored = stored().await;
        let session = stored.load().await.unwrap();

        stored.store.delete_by_user(&session.user_id).await.unwrap();

        assert!(stored.source.save(&session).await.is_err());
        assert!(stored.load().await.is_none());
    }
}

mod memory_store {
    use super::*;

    fn record(id: &str, user: &str) -> ZitadelUserSessionRecord {
        ZitadelUserSessionRecord {
            id: id.parse().unwrap(),
            user_id: user.parse().unwrap(),
            server_session_id: None,
            sealed: Bytes::from_static(b"sealed"),
            expires_at: u64::MAX,
        }
    }

    #[tokio::test]
    async fn drops_the_oldest_record_of_a_user_who_holds_one_hundred() {
        let store = ZitadelMemoryStore::default();
        for index in 0..=100 {
            let id = format!("r{index}");
            store.create(record(&id, "ada")).await.unwrap();
        }

        assert!(store.read(&"r0".parse().unwrap()).await.unwrap().is_none());
        for index in 1..=100 {
            let id = format!("r{index}");
            assert!(store.read(&id.parse().unwrap()).await.unwrap().is_some());
        }
    }

    #[tokio::test]
    async fn drops_the_oldest_record_overall_when_the_store_is_full() {
        let store = ZitadelMemoryStore::default();
        for index in 0..100_000 {
            let id = format!("s{index}");
            let user = format!("u{index}");
            store.create(record(&id, &user)).await.unwrap();
        }

        store.create(record("newest", "late")).await.unwrap();

        assert!(store.read(&"s0".parse().unwrap()).await.unwrap().is_none());
        assert!(
            store
                .read(&"newest".parse().unwrap())
                .await
                .unwrap()
                .is_some()
        );
        assert!(store.read(&"s1".parse().unwrap()).await.unwrap().is_some());
    }
}

/// The answer of `GET sessions/me` of a live session.
pub(crate) const LIVE: &str = r#"{"session_id":"s","project_id":"abc","user_id":"ada","expires_at":"2100-01-01T00:00:00Z","user":{"identifier":"ada@example.com","identifier_property":"email","display":"Ada"}}"#;

/// The cookie of the application and the one of the server.
pub(crate) const OWN: &str = "__Host-zitadel_session_abc";
pub(crate) const SHARED: &str = "__Host-zitadel_session";

/// Stands for the session server of the project `abc`.
#[derive(Clone)]
pub(crate) struct Zitadel {
    status: Arc<Mutex<u16>>,
    body: Arc<Mutex<String>>,
    calls: Arc<Mutex<Vec<String>>>,
}

impl Zitadel {
    pub(crate) fn answering(status: u16, body: &str) -> Self {
        Self {
            status: Arc::new(Mutex::new(status)),
            body: Arc::new(Mutex::new(body.to_owned())),
            calls: Arc::default(),
        }
    }

    pub(crate) fn live() -> Self {
        Self::answering(200, LIVE)
    }

    pub(crate) fn set_status(&self, status: u16) {
        *self.status.lock().unwrap() = status;
    }

    pub(crate) fn set_body(&self, body: &str) {
        body.clone_into(&mut self.body.lock().unwrap());
    }

    /// The method and the address of each call, without the server.
    pub(crate) fn calls(&self) -> Vec<String> {
        self.calls.lock().unwrap().clone()
    }

    pub(crate) fn forget(&self) {
        self.calls.lock().unwrap().clear();
    }

    pub(crate) fn hosted(&self) -> ZitadelHostedSession {
        ZitadelHostedSession::new(
            "abc".parse().unwrap(),
            ZitadelSecret::new("x"),
            Arc::new(self.clone()),
            Arc::new(ZitadelSystemClock),
        )
        .for_server("https://zitadel.test".parse().unwrap(), true)
        .unwrap()
    }

    /// An application of the hosted mode with this server.
    pub(crate) fn auth(&self) -> ZitadelAuth {
        ZitadelAuth::builder(ZitadelAuthConfig::hosted(
            "https://zitadel.test".parse().unwrap(),
            "abc".parse().unwrap(),
            ZitadelSecret::new("x"),
        ))
        .http_client(self.clone())
        .build()
        .unwrap()
    }
}

#[async_trait]
impl ZitadelHttpClient for Zitadel {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let path = request.uri().path_and_query().unwrap().as_str().to_owned();
        self.calls
            .lock()
            .unwrap()
            .push(format!("{} {path}", request.method()));
        let (status, body) = if path.ends_with("/csrf") {
            (200, r#"{"csrf_token":"c"}"#.to_owned())
        } else if request.method() == Method::DELETE {
            let csrf = request.headers().get(CSRF_HEADER);
            (
                if csrf.is_some_and(|c| c == "c") {
                    204
                } else {
                    403
                },
                String::new(),
            )
        } else {
            (
                *self.status.lock().unwrap(),
                self.body.lock().unwrap().clone(),
            )
        };
        let mut response = http::Response::new(Bytes::from(body));
        *response.status_mut() = StatusCode::from_u16(status).unwrap();
        let json = HeaderValue::from_static("application/json");
        response
            .headers_mut()
            .insert(http::header::CONTENT_TYPE, json);
        Ok(response)
    }
}

/// A request with these cookies.
pub(crate) fn carrying(cookies: &[(&str, &str)]) -> Parts {
    let cookies: Vec<_> = cookies
        .iter()
        .map(|(n, v)| HeaderValue::from_str(&format!("{n}={v}")).unwrap())
        .collect();
    request(&cookies)
}

/// What the middleware and the guards see of a request with one cookie.
async fn fresh(
    hosted: ZitadelHostedSession,
    name: &str,
    token: &str,
) -> Result<(Option<ZitadelUserSession>, Vec<HeaderValue>)> {
    hosted.probe(&carrying(&[(name, token)])).await
}

fn clears(cookie: &HeaderValue) -> bool {
    cookie.to_str().unwrap().contains("; Max-Age=0;")
}

#[tokio::test]
async fn reads_the_identity_of_the_user() {
    let (session, cookies) = fresh(Zitadel::live().hosted(), OWN, "tok").await.unwrap();
    let session = session.unwrap();

    assert_eq!(cookies, Vec::<HeaderValue>::new());
    assert_eq!(session.user_id.as_str(), "ada");
    assert_eq!(session.identifier.as_deref(), Some("ada@example.com"));
    assert_eq!(session.identifier_property.as_deref(), Some("email"));
    assert_eq!(session.display.as_deref(), Some("Ada"));
}

#[tokio::test]
async fn judges_each_probe() {
    for case in json_hosted()
        .pointer("/probe")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let body = case["body"]
            .as_str()
            .map_or_else(|| case["body"].to_string(), str::to_owned);
        let status = u16::try_from(case["status"].as_u64().unwrap()).unwrap();
        let hosted = Zitadel::answering(status, &body).hosted();
        let verdict = match fresh(hosted, OWN, "tok").await {
            Err(error) if error.code().as_str() == "server_unavailable" => "undecided",
            Err(error) => panic!("{error}"),
            Ok((Some(session), _)) if session.user_id.as_str() == "ada" => "live",
            Ok((None, cookies)) if cookies.iter().any(clears) => "refused",
            Ok(_) => "anonymous",
        };
        assert_eq!(verdict, case["verdict"], "{}", case["name"]);
    }
    // The times with which the server ends a session.
    assert_eq!(rfc3339("1970-01-01T00:00:00Z"), Some(0));
    assert_eq!(rfc3339("2027-01-15T08:00:00.5Z"), Some(1_800_000_000));
    assert_eq!(rfc3339("2027-01-15T09:00:00+01:00"), Some(1_800_000_000));
    assert_eq!(rfc3339("yesterday"), None);
    for seconds in [0, 951_782_400, 1_800_000_000, 4_102_444_799] {
        assert_eq!(rfc3339(&rfc3339_text(seconds)), Some(seconds));
    }
}

#[tokio::test]
async fn a_server_that_is_not_reached_decides_nothing() {
    let transport = ZitadelScriptedTransport::default();
    transport.fail();
    let hosted = ZitadelHostedSession::new(
        "abc".parse().unwrap(),
        ZitadelSecret::new("x"),
        Arc::new(transport),
        Arc::new(ZitadelSystemClock),
    )
    .for_server("https://zitadel.test".parse().unwrap(), true)
    .unwrap();

    let error = fresh(hosted, OWN, "tok").await.unwrap_err();

    assert_eq!(error.code().as_str(), "server_unavailable");
}

#[tokio::test]
async fn remembers_the_answer_in_every_copy() {
    let zitadel = Zitadel::answering(403, r#"{"code":"sess.project_mismatch"}"#);
    let hosted = zitadel.hosted();
    for _ in 0..3 {
        let (session, cookies) = fresh(hosted.clone(), SHARED, "console").await.unwrap();
        assert!(session.is_none() && cookies.is_empty());
    }
    assert_eq!(zitadel.calls().len(), 1);
}

#[tokio::test]
async fn a_shared_session_is_copied_to_the_cookie_of_the_application() {
    let (session, cookies) = fresh(Zitadel::live().hosted(), SHARED, "tok")
        .await
        .unwrap();

    assert!(session.is_some());
    assert_eq!(cookies.len(), 1);
    let text = cookies[0].to_str().unwrap();
    assert!(text.starts_with(&format!("{OWN}=tok; Path=/; Max-Age=")));
    assert!(text.ends_with("; HttpOnly; SameSite=Lax; Secure"), "{text}");
}

#[tokio::test]
async fn is_a_cookie_of_the_browser_session_without_an_end() {
    let endless = r#"{"session_id":"s","project_id":"abc","user_id":"ada","user":{"identifier":"ada@example.com","identifier_property":"email","display":"Ada"}}"#;

    let (session, cookies) = fresh(Zitadel::answering(200, endless).hosted(), SHARED, "tok")
        .await
        .unwrap();

    assert!(session.is_some());
    assert_eq!(cookies.len(), 1);
    assert_eq!(
        cookies[0].to_str().unwrap(),
        format!("{OWN}=tok; Path=/; HttpOnly; SameSite=Lax; Secure")
    );
}

#[tokio::test]
async fn clears_a_dead_cookie_of_the_server() {
    let (_, cookies) = fresh(Zitadel::answering(401, "{}").hosted(), SHARED, "dead")
        .await
        .unwrap();

    assert_eq!(cookies.len(), 1);
    assert!(clears(&cookies[0]));
    assert!(
        cookies[0]
            .to_str()
            .unwrap()
            .starts_with("__Host-zitadel_session=;")
    );
}

#[test]
fn names_the_cookies_of_each_project() {
    for case in json_hosted()
        .pointer("/cookieNames")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let hosted = ZitadelHostedSession::new(
            ZitadelProjectId::new(case["project"].as_str().unwrap()),
            ZitadelSecret::new("x"),
            Arc::new(Zitadel::live()),
            Arc::new(ZitadelSystemClock),
        )
        .for_server(
            "https://zitadel.test".parse().unwrap(),
            case["secure"].as_bool().unwrap(),
        )
        .unwrap();

        let (own, shared) = hosted.cookies(&request(&[]));

        assert_eq!(own, case["name"].as_str().unwrap());
        assert_eq!(shared, case["shared"].as_str().unwrap());
    }
}

#[test]
fn the_cookie_name_follows_the_request() {
    let cases = [
        ("localhost:3000", "", false, "zitadel_session_abc"),
        ("app.example.com", "", false, OWN),
        ("localhost:3000", "https", false, "zitadel_session_abc"),
        ("localhost:3000", "https", true, OWN),
        ("127.0.0.2:3000", "", false, OWN),
    ];
    for (host, proto, trust, wanted) in cases {
        let mut hosted = Zitadel::live().hosted().per_request_origin();
        if trust {
            hosted = hosted.trust_forwarded_headers();
        }
        let mut builder = http::Request::get("/").header("host", host);
        if !proto.is_empty() {
            builder = builder.header("x-forwarded-proto", proto);
        }
        let parts = builder.body(()).unwrap().into_parts().0;

        assert_eq!(hosted.cookies(&parts).0, wanted, "{host} {proto} {trust}");
    }
}

#[tokio::test]
async fn sign_out_ends_the_session_with_its_csrf_token() {
    let zitadel = Zitadel::live();
    let cookies = zitadel.hosted().sign_out(&carrying(&[(OWN, "tok")])).await;

    assert_eq!(cookies.len(), 1);
    assert!(clears(&cookies[0]));
    assert!(
        zitadel
            .calls()
            .contains(&"DELETE /api/v1/projects/abc/sessions/me".to_owned())
    );
}

#[tokio::test]
async fn sign_out_retires_the_shared_session_of_the_project() {
    let other = r#"{"code":"sess.project_mismatch"}"#;
    let jwt = "eyJhbGciOiJSUzI1NiJ9.e30.sig";
    let cases = [
        (Zitadel::live(), "other", 2),
        (Zitadel::answering(401, "{}"), "other", 2),
        (Zitadel::answering(403, other), "other", 1),
        (Zitadel::answering(500, "{}"), "other", 1),
        (Zitadel::answering(401, "{}"), jwt, 1),
    ];
    for (number, (zitadel, shared, wanted)) in cases.into_iter().enumerate() {
        let request = carrying(&[(OWN, "tok"), (SHARED, shared)]);
        let cookies = zitadel.hosted().sign_out(&request).await;
        assert_eq!(cookies.len(), wanted, "case {number}");
    }
}

#[test]
fn needs_its_settings() {
    assert!("".parse::<ZitadelProjectId>().is_err());
    let hosted = |project: &str, secret: &str| {
        ZitadelHostedSession::new(
            ZitadelProjectId::new(project),
            ZitadelSecret::new(secret),
            Arc::new(Zitadel::live()),
            Arc::new(ZitadelSystemClock),
        )
        .for_server("https://zitadel.test".parse().unwrap(), true)
    };
    for result in [hosted("abc", ""), hosted("", "x")] {
        assert_eq!(result.err().unwrap().code().as_str(), "config_invalid");
    }
}

/// The sealed session of the shared vectors opens with the shared secret.
#[tokio::test]
async fn opens_the_shared_session_cookie() {
    let vectors = json_cookie();
    let payload = json_cookie()
        .pointer("/payloads")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
        .into_iter()
        .find(|p| p["name"] == "session")
        .unwrap();
    let source = source_of(&vectors, &payload);

    let session = source.load(&sent(&payload)).await.unwrap().unwrap();

    assert_eq!(session.user_id.as_str(), "ada");
    assert_eq!(session.team.as_ref().unwrap().as_str(), "acme");
    assert_eq!(session.tokens.access_token.reveal(), "access-1");
    let held = &session.resources[&resource("https://api.example.com")];
    assert_eq!(held.refresh_token.as_ref().unwrap().reveal(), "refresh-1");
}

mod cookie_vector_payloads_and_chunks {
    use super::*;

    fn size(vectors: &Value, name: &str) -> usize {
        usize::try_from(vectors[name].as_u64().unwrap()).unwrap()
    }

    #[test]
    fn each_payload_opens_to_its_clear_form() {
        let vectors = json_cookie();
        let opener = vector_sealer(&vectors);
        for payload in json_cookie()
            .pointer("/payloads")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let purpose = payload["purpose"].as_str().unwrap();
            let sealed = payload["sealed"].as_str().unwrap();
            assert_eq!(open(&opener, purpose, sealed), payload["json"], "{purpose}");
        }
    }

    /// Also an API that has no token yet.
    #[test]
    fn a_session_of_another_library_keeps_every_value() {
        let mut payloads: Vec<_> = json_cookie()
            .pointer("/payloads")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
            .iter()
            .filter(|p| p["purpose"] == "session")
            .map(|p| p["json"].clone())
            .collect();
        let mut asked = payloads[0].clone();
        asked["resources"] = json!({
            "https://billing.example.com": {},
            "https://payroll.example.com": {"project": "287123"}
        });
        payloads.push(asked);
        let resources = json_resources();
        let sealer = vector_sealer(&resources);
        for shared in json_resources()
            .pointer("/payloads")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            if shared["purpose"] == "session" {
                payloads.push(open(&sealer, "session", shared["sealed"].as_str().unwrap()));
            }
        }
        for payload in payloads {
            let session: ZitadelUserSession = serde_json::from_value(payload.clone()).unwrap();
            assert_eq!(serde_json::to_value(&session).unwrap(), payload);
        }
    }

    #[tokio::test]
    async fn a_large_session_is_split_as_the_vectors_say() {
        let vectors = json_cookie();
        let size = size(&vectors, "chunkSize");
        let source = World::new().cookie_source();
        let mut big = login();
        big.claims = claims("large", 2 * size);

        let cookies = source.save(&big).await.unwrap();

        assert!(cookies.len() >= 3);
        assert_eq!(value(&cookies[0]).len(), size);
        assert_eq!(name(&cookies[0]), format!("{SESSION_COOKIE}.1"));
    }

    #[tokio::test]
    async fn more_parts_than_the_vectors_allow_are_refused() {
        let vectors = json_cookie();
        let most = size(&vectors, "maxChunks");
        let source = World::new().cookie_source();
        let mut big = login();
        big.claims = claims("large", size(&vectors, "chunkSize") * most);

        let error = source.save(&big).await.unwrap_err();

        assert_eq!(error.code().as_str(), "session_too_large");
    }
}

/// A session lists each resource of its login, with or without a token.
#[tokio::test]
async fn keeps_each_entry_of_another_library() {
    let vectors = json_resources();
    let payload = json_resources()
        .pointer("/payloads")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
        .remove(0);
    let source = source_of(&vectors, &payload);

    let session = source.load(&sent(&payload)).await.unwrap().unwrap();

    assert_eq!(session.resources.len(), 3);
    let payroll = &session.resources[&resource("https://payroll.example.com")];
    assert_eq!(payroll.project.as_ref().unwrap().as_str(), "287456");
    let calendar = &session.resources[&resource("https://calendar.example.com")];
    assert_eq!(calendar.access_token.reveal(), "");
    let saved = source.save(&session).await.unwrap();
    let purpose = payload["name"].as_str().unwrap();
    let plain = open(&vector_sealer(&vectors), purpose, value(&saved[0]));
    assert_eq!(plain["resources"], payload["json"]["resources"]);
}

fn json_hosted() -> serde_json::Value {
    serde_json::json!({ "description": serde_json::Value::from("Hosted mode. The project is abc and the login page is /login unless a case says otherwise. Compare the query of a redirect as parameters, not as text."), "loginPaths": serde_json::json!({ "valid": serde_json::Value::Array(vec![serde_json::Value::from("/login"), serde_json::Value::from("/auth/sign-in"), serde_json::Value::from("/login/"), serde_json::Value::from("/login?lang=de"), serde_json::Value::from("/a.b/login")]), "invalid": serde_json::Value::Array(vec![serde_json::Value::from(""), serde_json::Value::from("login"), serde_json::Value::from("//evil.example"), serde_json::Value::from("https://evil.example/login"), serde_json::Value::from("/\\evil.example"), serde_json::Value::from("/a//b"), serde_json::Value::from("/../admin"), serde_json::Value::from("/a/%2e%2e/b"), serde_json::Value::from("/./login"), serde_json::Value::from("/\tlogin"), serde_json::Value::from("/log\nin")]) }), "signInOptions": serde_json::json!({ "valid": serde_json::Value::Array(vec![serde_json::json!({}), serde_json::json!({ "accountName": serde_json::Value::from("ada@example.com"), "flowPurpose": serde_json::Value::from("reauth"), "teamId": serde_json::Value::from("acme") }), serde_json::json!({ "flowPurpose": serde_json::Value::from("link_account") })]), "invalid": serde_json::Value::Array(vec![serde_json::json!({ "flowPurpose": serde_json::Value::from("other") }), serde_json::json!({ "accountName": serde_json::Value::from("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") }), serde_json::json!({ "accountName": serde_json::Value::from("a\u{0}b") }), serde_json::json!({ "accountName": serde_json::Value::from("a\u{202e}b") }), serde_json::json!({ "teamId": serde_json::Value::from("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") }), serde_json::json!({ "teamId": serde_json::Value::from("a\nb") })]) }), "loginRedirects": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("next holds the path and the query"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/reports?tab=open"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/reports?tab=open") }) }), serde_json::json!({ "name": serde_json::Value::from("sign-in options go beside next"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/a"), "options": serde_json::json!({ "accountName": serde_json::Value::from("ada@example.com"), "flowPurpose": serde_json::Value::from("reauth"), "teamId": serde_json::Value::from("acme") }), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/a"), "account_name": serde_json::Value::from("ada@example.com"), "flow_purpose": serde_json::Value::from("reauth"), "team_id": serde_json::Value::from("acme") }) }), serde_json::json!({ "name": serde_json::Value::from("an earlier next is not nested"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/a?next=%2Fb&x=1"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/a?x=1") }) }), serde_json::json!({ "name": serde_json::Value::from("the login path keeps its query but not its next"), "loginPath": serde_json::Value::from("/login?lang=de&next=%2Fz"), "request": serde_json::Value::from("/a"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "lang": serde_json::Value::from("de"), "next": serde_json::Value::from("/a") }) })]), "pendingSignIn": serde_json::json!({ "pending": serde_json::Value::Array(vec![serde_json::Value::from("auth_request=1"), serde_json::Value::from("flow=abc"), serde_json::Value::from("flow="), serde_json::Value::from("flow_purpose=profiling"), serde_json::Value::from("flow_purpose=reauth"), serde_json::Value::from("flow_purpose=link_account")]), "none": serde_json::Value::Array(vec![serde_json::Value::from(""), serde_json::Value::from("flow_purpose=login"), serde_json::Value::from("flow_purpose=register"), serde_json::Value::from("flow_purpose=recovery"), serde_json::Value::from("next=%2Fa")]) }), "probe": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("live"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abc"), "user_id": serde_json::Value::from("ada"), "user": serde_json::json!({ "identifier": serde_json::Value::from("ada@example.com"), "identifier_property": serde_json::Value::from("email"), "display": serde_json::Value::from("Ada") }) }), "verdict": serde_json::Value::from("live") }), serde_json::json!({ "name": serde_json::Value::from("unauthorized"), "status": serde_json::Value::from(401), "body": serde_json::json!({ "code": serde_json::Value::from("auth.unauthorized") }), "verdict": serde_json::Value::from("refused") }), serde_json::json!({ "name": serde_json::Value::from("session not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({ "code": serde_json::Value::from("sess.not_found") }), "verdict": serde_json::Value::from("refused") }), serde_json::json!({ "name": serde_json::Value::from("route not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({ "code": serde_json::Value::from("req.not_found") }), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("bare not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("another project"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "code": serde_json::Value::from("sess.project_mismatch") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("forbidden"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "code": serde_json::Value::from("auth.forbidden") }), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("answer of another project"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abcd"), "user_id": serde_json::Value::from("ada") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("no user"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abc") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("not JSON"), "status": serde_json::Value::from(200), "body": serde_json::Value::from("<html>"), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("server error"), "status": serde_json::Value::from(500), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("rate limit"), "status": serde_json::Value::from(429), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") })]), "cookieNames": serde_json::Value::Array(vec![serde_json::json!({ "project": serde_json::Value::from("abc"), "secure": serde_json::Value::Bool(true), "name": serde_json::Value::from("__Host-zitadel_session_abc"), "shared": serde_json::Value::from("__Host-zitadel_session") }), serde_json::json!({ "project": serde_json::Value::from("abc"), "secure": serde_json::Value::Bool(false), "name": serde_json::Value::from("zitadel_session_abc"), "shared": serde_json::Value::from("zitadel_session") }), serde_json::json!({ "project": serde_json::Value::from("a b;c"), "secure": serde_json::Value::Bool(true), "name": serde_json::Value::from("__Host-zitadel_session_a%20b%3Bc"), "shared": serde_json::Value::from("__Host-zitadel_session") })]), "proxyPaths": serde_json::json!({ "forwarded": serde_json::Value::Array(vec![serde_json::Value::from("/__nextgen/api/v1/projects/abc/sessions/me"), serde_json::Value::from("/__nextgen/idp/google/callback"), serde_json::Value::from("/__nextgen/oauth/abc"), serde_json::Value::from("/__nextgen/oauth/abc/token"), serde_json::Value::from("/__nextgen/oauth/abc/.well-known/openid-configuration"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth/abc"), serde_json::Value::from("/__nextgen/.well-known/openid-configuration/oauth/abc"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abc")]), "refused": serde_json::Value::Array(vec![serde_json::Value::from("/__nextgen/oauth"), serde_json::Value::from("/__nextgen/oauth/abcd"), serde_json::Value::from("/__nextgen/oauth/abcd/token"), serde_json::Value::from("/__nextgen/oauth/ab"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth/abcd"), serde_json::Value::from("/__nextgen/.well-known/openid-configuration/oauth/abcd"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abcd"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth"), serde_json::Value::from("/__nextgen/%6Fauth/abc/token"), serde_json::Value::from("/__nextgen/oauth/abc/../abcd/token"), serde_json::Value::from("/__nextgen/oauth/abc%2F..%2Fabcd"), serde_json::Value::from("/__nextgen/admin")]) }), "forwardedFor": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("not trusted"), "trust": serde_json::Value::Bool(false), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from("203.0.113.9"), "forwarded": serde_json::Value::from("192.0.2.1") }), serde_json::json!({ "name": serde_json::Value::from("trusted"), "trust": serde_json::Value::Bool(true), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from("203.0.113.9"), "forwarded": serde_json::Value::from("203.0.113.9, 192.0.2.1") }), serde_json::json!({ "name": serde_json::Value::from("trusted without a chain"), "trust": serde_json::Value::Bool(true), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from(""), "forwarded": serde_json::Value::from("192.0.2.1") })]), "meReads": serde_json::json!({ "profile": serde_json::Value::from("/api/v1/projects/abc/users/me"), "userSchema": serde_json::Value::from("/api/v1/projects/abc/users/me/schema"), "sessionDetails": serde_json::Value::from("/api/v1/projects/abc/sessions/me"), "sessions": serde_json::Value::from("/api/v1/projects/abc/users/me/sessions"), "passkeys": serde_json::Value::from("/api/v1/projects/abc/users/me/passkeys"), "identityLinks": serde_json::Value::from("/api/v1/projects/abc/users/me/identity_links"), "consents": serde_json::Value::from("/api/v1/projects/abc/users/me/consents"), "passwordState": serde_json::Value::from("/api/v1/projects/abc/users/me/password"), "accessTokens": serde_json::Value::from("/api/v1/platform/users/me/personal_access_tokens"), "teams": serde_json::Value::from("/api/v1/projects/abc/users/me/teams") }) })
}

fn json_cookie() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "plaintext": serde_json::Value::from("{\"sub\":\"ada\"}"), "purpose": serde_json::Value::from("session"), "sealed": serde_json::Value::from("AUxfJC7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66") }), serde_json::json!({ "plaintext": serde_json::Value::from(""), "purpose": serde_json::Value::from("attempt"), "sealed": serde_json::Value::from("AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo") })]), "secret": serde_json::Value::from("0123456789abcdef0123456789abcdef"), "names": serde_json::json!({ "session": serde_json::Value::from("__Host-zitadel-session"), "chunk": serde_json::Value::from("__Host-zitadel-session.{1..9}"), "attempt": serde_json::Value::from("__Host-zitadel-attempt"), "logout": serde_json::Value::from("__Host-zitadel-logout") }), "chunkSize": serde_json::Value::from(4000), "maxChunks": serde_json::Value::from(9), "loopbackDropsPrefix": serde_json::Value::Bool(true), "purposes": serde_json::Value::Array(vec![serde_json::Value::from("session"), serde_json::Value::from("session-id"), serde_json::Value::from("attempt"), serde_json::Value::from("logout"), serde_json::Value::from("renewal"), serde_json::Value::from("service-token"), serde_json::Value::from("mcp-question"), serde_json::Value::from("mcp-client"), serde_json::Value::from("dpop-nonce")]), "payloads": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("session"), "purpose": serde_json::Value::from("session"), "now": serde_json::Value::from(1700000000), "sealed": serde_json::Value::from("AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV"), "json": serde_json::json!({ "id": serde_json::Value::from("s1"), "user_id": serde_json::Value::from("ada"), "server_session_id": serde_json::Value::from("z1"), "team": serde_json::Value::from("acme"), "auth_time": serde_json::Value::from(1700000000), "acr": serde_json::Value::from("mfa"), "amr": serde_json::Value::Array(vec![serde_json::Value::from("pwd"), serde_json::Value::from("mfa")]), "claims": serde_json::json!({ "sub": serde_json::Value::from("ada") }), "tokens": serde_json::json!({ "access_token": serde_json::Value::from("access-1"), "expires_at": serde_json::Value::from(1700003600), "refresh_token": serde_json::Value::from("refresh-1"), "id_token": serde_json::Value::from("id-1") }), "resources": serde_json::json!({ "https://api.example.com": serde_json::json!({ "access_token": serde_json::Value::from("access-1"), "expires_at": serde_json::Value::from(1700003600), "refresh_token": serde_json::Value::from("refresh-1"), "id_token": serde_json::Value::from("id-1") }) }), "created_at": serde_json::Value::from(1700000000), "last_used": serde_json::Value::from(1700000000) }) }), serde_json::json!({ "name": serde_json::Value::from("login attempts"), "purpose": serde_json::Value::from("attempt"), "now": serde_json::Value::from(1700000000), "sealed": serde_json::Value::from("ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX"), "json": serde_json::Value::Array(vec![serde_json::json!({ "state": serde_json::Value::from("state-1"), "nonce": serde_json::Value::from("nonce-1"), "verifier": serde_json::Value::from("verifier-1"), "return_to": serde_json::Value::from("/home"), "scopes": serde_json::Value::Array(vec![serde_json::Value::from("openid"), serde_json::Value::from("offline_access")]), "created_at": serde_json::Value::from(1700000000), "team": serde_json::Value::from("acme"), "assurance": serde_json::json!({ "mfa": serde_json::Value::Bool(true), "maxAgeSeconds": serde_json::Value::from(300), "acrValues": serde_json::Value::Array(vec![serde_json::Value::from("mfa")]) }) })]) })]) })
}

fn json_resources() -> serde_json::Value {
    serde_json::json!({ "audience": serde_json::Value::Array(vec![serde_json::json!({ "accepted": serde_json::Value::Bool(true), "aud": serde_json::Value::Array(vec![serde_json::Value::from("287456")]), "dialect": serde_json::Value::from("v4"), "name": serde_json::Value::from("v4 with a project"), "project": serde_json::Value::from("287456"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(false), "aud": serde_json::Value::Array(vec![serde_json::Value::from("https://payroll.example.com")]), "dialect": serde_json::Value::from("v4"), "name": serde_json::Value::from("v4 with a project, only the resource"), "project": serde_json::Value::from("287456"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(true), "aud": serde_json::Value::Array(vec![serde_json::Value::from("https://payroll.example.com")]), "dialect": serde_json::Value::from("v4"), "name": serde_json::Value::from("v4 without a project"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(false), "aud": serde_json::Value::Array(vec![serde_json::Value::from("287456")]), "dialect": serde_json::Value::from("v4"), "name": serde_json::Value::from("v4 without a project, another audience"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(false), "aud": serde_json::Value::Array(vec![serde_json::Value::from("287456")]), "dialect": serde_json::Value::from("v5"), "name": serde_json::Value::from("v5 ignores the project"), "project": serde_json::Value::from("287456"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(false), "aud": serde_json::Value::Array(vec![serde_json::Value::from("https://payroll.example.com/")]), "dialect": serde_json::Value::from("v5"), "name": serde_json::Value::from("a slash is another address"), "resource": serde_json::Value::from("https://payroll.example.com") })]), "payloads": serde_json::Value::Array(vec![serde_json::json!({ "json": serde_json::json!({ "id": serde_json::Value::from("s1"), "user_id": serde_json::Value::from("ada"), "tokens": serde_json::json!({ "access_token": serde_json::Value::from("access-1"), "expires_at": serde_json::Value::from(1700003600), "refresh_token": serde_json::Value::from("refresh-1") }), "resources": serde_json::json!({ "https://api.example.com": serde_json::json!({ "access_token": serde_json::Value::from("access-2"), "expires_at": serde_json::Value::from(1700003600) }), "https://calendar.example.com": serde_json::json!({}), "https://payroll.example.com": serde_json::json!({ "project": serde_json::Value::from("287456") }) }), "created_at": serde_json::Value::from(1700000000), "last_used": serde_json::Value::from(1700000000) }), "name": serde_json::Value::from("session"), "now": serde_json::Value::from(1700000000), "purpose": serde_json::Value::from("session"), "sealed": serde_json::Value::from("AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ") }), serde_json::json!({ "json": serde_json::Value::Array(vec![serde_json::json!({ "state": serde_json::Value::from("state-1"), "nonce": serde_json::Value::from("nonce-1"), "verifier": serde_json::Value::from("verifier-1"), "return_to": serde_json::Value::from("/home"), "created_at": serde_json::Value::from(1700000000), "resources": serde_json::Value::Array(vec![serde_json::Value::from("https://calendar.example.com"), serde_json::Value::from("https://payroll.example.com")]), "projects": serde_json::json!({ "https://payroll.example.com": serde_json::Value::from("287456") }) })]), "name": serde_json::Value::from("login attempts"), "now": serde_json::Value::from(1700000000), "purpose": serde_json::Value::from("attempt"), "sealed": serde_json::Value::from("AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o") })]), "secret": serde_json::Value::from("0123456789abcdef0123456789abcdef") })
}
