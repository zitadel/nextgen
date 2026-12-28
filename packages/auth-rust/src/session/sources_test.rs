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
    async fn the_cookie_is_protected_and_sealed() {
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
    async fn a_session_that_is_too_large_is_refused() {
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
    async fn when_the_value_is_changed() {
        let source = World::new().cookie_source();
        let cookies = source.save(&login()).await.unwrap();
        let tampered = format!("{SESSION_COOKIE}=AQAB{}", &value(&cookies[0])[4..]);
        let tampered = [HeaderValue::from_str(&tampered).unwrap()];

        assert!(source.load(&request(&tampered)).await.unwrap().is_none());
    }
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
async fn a_hosted_session_names_its_user() {
    let (session, cookies) = fresh(Zitadel::live().hosted(), OWN, "tok").await.unwrap();
    let session = session.unwrap();

    assert_eq!(cookies, Vec::<HeaderValue>::new());
    assert_eq!(session.user_id.as_str(), "ada");
    assert_eq!(session.identifier.as_deref(), Some("ada@example.com"));
    assert_eq!(session.identifier_property.as_deref(), Some("email"));
    assert_eq!(session.display.as_deref(), Some("Ada"));
}

#[tokio::test]
async fn probe_vectors() {
    for case in crate::vectors::cases("hosted.json", "probe") {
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
        case.passed();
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
async fn a_session_of_another_project_is_asked_once() {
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
async fn only_a_refused_shared_cookie_is_cleared() {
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
fn cookie_name_vectors() {
    for case in crate::vectors::cases("hosted.json", "cookieNames") {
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
        case.passed();
    }
}

#[test]
fn the_cookie_name_follows_the_request() {
    let cases = [
        ("localhost:3000", "", false, "zitadel_session_abc"),
        ("app.example.com", "", false, OWN),
        ("localhost:3000", "https", false, "zitadel_session_abc"),
        ("localhost:3000", "https", true, OWN),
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
fn a_hosted_session_needs_its_settings() {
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
async fn cookie_vectors() {
    let vectors = crate::vectors::load("cookie.json");
    let payload = crate::vectors::cases("cookie.json", "payloads")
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
    payload.passed();
}

mod cookie_vector_payloads_and_chunks {
    use super::*;

    fn size(vectors: &Value, name: &str) -> usize {
        usize::try_from(vectors[name].as_u64().unwrap()).unwrap()
    }

    #[test]
    fn each_payload_opens_to_its_clear_form() {
        let vectors = crate::vectors::load("cookie.json");
        let opener = vector_sealer(&vectors);
        for payload in crate::vectors::cases("cookie.json", "payloads") {
            let purpose = payload["purpose"].as_str().unwrap();
            let sealed = payload["sealed"].as_str().unwrap();
            assert_eq!(open(&opener, purpose, sealed), payload["json"], "{purpose}");
            payload.passed();
        }
    }

    /// Also an API that has no token yet.
    #[test]
    fn a_session_of_another_library_keeps_every_value() {
        let mut payloads: Vec<_> = crate::vectors::cases("cookie.json", "payloads")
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
        let resources = crate::vectors::load("resources.json");
        let sealer = vector_sealer(&resources);
        for shared in crate::vectors::cases("resources.json", "payloads") {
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
        let vectors = crate::vectors::load("cookie.json");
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
        let vectors = crate::vectors::load("cookie.json");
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
async fn resource_vector_session() {
    let vectors = crate::vectors::load("resources.json");
    let payload = crate::vectors::cases("resources.json", "payloads").remove(0);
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
    payload.passed();
}
