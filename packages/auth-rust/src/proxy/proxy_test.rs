use super::*;
use crate::credential::ZitadelSecret;
use crate::port::{ZitadelHttpClient, ZitadelSystemClock};
use async_trait::async_trait;
use std::sync::{Arc, Mutex};
use std::time::Duration;

const EXCHANGE: &str = "/__nextgen/api/v1/projects/abc/sessions/exchange";
const PROBE: &str = "/__nextgen/api/v1/projects/abc/sessions/me";
const OWN: &str = "__Host-zitadel_session_abc";
const SHARED: &str = "__Host-zitadel_session";
const ANSWER: &str =
    r#"{"session_id":"s","project_id":"abc","user_id":"ada","expires_at":"2100-01-01T00:00:00Z"}"#;

/// A call and the headers of its caller.
type Case<'a> = (Method, &'a str, &'a [(&'a str, &'a str)]);

type Reply = Arc<dyn Fn(&http::Request<Bytes>) -> http::Response<Bytes> + Send + Sync>;

/// A ZITADEL that keeps each request.
#[derive(Clone)]
struct Server {
    got: Arc<Mutex<Vec<(Method, String, HeaderMap)>>>,
    reply: Reply,
    delay: Duration,
    fails: bool,
}

#[async_trait]
impl ZitadelHttpClient for Server {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let address = request.uri().to_string();
        let seen = (request.method().clone(), address, request.headers().clone());
        self.got.lock().unwrap().push(seen);
        if self.fails {
            return Err(crate::failure::ZitadelAuthError::unavailable());
        }
        tokio::time::sleep(self.delay).await;
        Ok((self.reply)(&request))
    }
}

/// A proxy in front of a ZITADEL.
struct World {
    proxy: ZitadelHostedProxy,
    server: Server,
}

struct Setup {
    app: Option<&'static str>,
    per_request: bool,
    trust: bool,
    login_path: Option<&'static str>,
    timeout: Duration,
    delay: Duration,
    reply: Reply,
    fails: bool,
}

fn answer(status: u16, headers: &[(&str, &str)], body: &str) -> http::Response<Bytes> {
    let mut builder = http::Response::builder().status(status);
    for (name, value) in headers {
        builder = builder.header(*name, *value);
    }
    builder.body(Bytes::from(body.to_owned())).unwrap()
}

impl Default for Setup {
    fn default() -> Self {
        Self {
            app: Some("https://app.example.com"),
            per_request: false,
            trust: false,
            login_path: None,
            timeout: Duration::from_secs(5),
            delay: Duration::ZERO,
            reply: Arc::new(|_| answer(200, &[], "")),
            fails: false,
        }
    }
}

fn build(setup: Setup) -> World {
    let server = Server {
        got: Arc::default(),
        reply: setup.reply,
        delay: setup.delay,
        fails: setup.fails,
    };
    let mut hosted = ZitadelHostedSession::new(
        "abc".parse().unwrap(),
        ZitadelSecret::new("project-secret"),
        Arc::new(server.clone()),
        Arc::new(ZitadelSystemClock),
    )
    .call_timeout(setup.timeout);
    if setup.per_request {
        hosted = hosted.per_request_origin();
    }
    if setup.trust {
        hosted = hosted.trust_forwarded_headers();
    }
    let mut proxy = ZitadelHostedProxy::new(
        &hosted,
        "https://zitadel.test".parse().unwrap(),
        setup.app.map(|app| app.parse().unwrap()),
    )
    .unwrap();
    if let Some(path) = setup.login_path {
        proxy = proxy.login_path(path);
    }
    World { proxy, server }
}

fn pinned() -> World {
    build(Setup::default())
}

/// A proxy whose ZITADEL answers with this.
fn replying(
    reply: impl Fn(&http::Request<Bytes>) -> http::Response<Bytes> + Send + Sync + 'static,
) -> World {
    build(Setup {
        reply: Arc::new(reply),
        ..Setup::default()
    })
}

impl World {
    async fn send(
        &self,
        method: Method,
        target: &str,
        headers: &[(&str, &str)],
        peer: Option<&str>,
    ) -> http::Response<Bytes> {
        let mut request = http::Request::builder()
            .method(method)
            .uri(target)
            .header("host", "app.internal");
        for (name, value) in headers {
            request = request.header(*name, *value);
        }
        if let Some(peer) = peer {
            let address: std::net::SocketAddr = format!("{peer}:1234").parse().unwrap();
            request = request.extension(address);
        }
        let (parts, ()) = request.body(()).unwrap().into_parts();
        self.server.got.lock().unwrap().clear();
        self.proxy.handle(parts, Bytes::from_static(b"{}")).await
    }

    async fn call(
        &self,
        method: Method,
        target: &str,
        headers: &[(&str, &str)],
    ) -> http::Response<Bytes> {
        self.send(method, target, headers, None).await
    }

    fn got(&self) -> Vec<(Method, String, HeaderMap)> {
        self.server.got.lock().unwrap().clone()
    }

    /// The headers of the first call to ZITADEL.
    fn sent(&self) -> HeaderMap {
        self.got().first().expect("a call").2.clone()
    }
}

fn header<'a>(headers: &'a HeaderMap, name: &str) -> &'a str {
    headers.get(name).map_or("", |v| v.to_str().unwrap())
}

/// The `Set-Cookie` of this name.
fn cookie<'a>(response: &'a http::Response<Bytes>, name: &str) -> Option<&'a str> {
    response
        .headers()
        .get_all("set-cookie")
        .iter()
        .map(|v| v.to_str().unwrap())
        .find(|v| v.split('=').next() == Some(name))
}

#[tokio::test]
async fn proxy_path_vectors() {
    let world = pinned();
    for case in json_hosted()
        .pointer("/proxyPaths/forwarded")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let target = case.as_str().unwrap();
        let response = world.call(Method::GET, target, &[]).await;
        assert_eq!(response.status(), 200, "{target}");
        assert_eq!(world.got().len(), 1, "{target}");
    }
    for case in json_hosted()
        .pointer("/proxyPaths/refused")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let target = case.as_str().unwrap();
        let response = world.call(Method::GET, target, &[]).await;
        assert_eq!(response.status(), 404, "{target}");
        assert!(world.got().is_empty(), "{target}");
    }
}

#[tokio::test]
async fn another_issuer_is_refused_like_the_server_refuses_it() {
    let response = pinned()
        .call(Method::GET, "/__nextgen/oauth/abcd/token", &[])
        .await;

    assert_eq!(response.headers()["cache-control"], "no-store");
    assert_eq!(
        std::str::from_utf8(response.body()).unwrap(),
        r#"{"error":"invalid_request","error_description":"no authorization server at this issuer"}"#
    );
    for path in ["/__nextgen/admin", "/__nextgen/api/v1/a/../b"] {
        let response = pinned().call(Method::GET, path, &[]).await;
        assert_eq!(response.status(), 404, "{path}");
        assert_eq!(response.body().len(), 0, "{path}");
    }
}

#[tokio::test]
async fn the_metadata_outside_the_reserved_path_is_asked() {
    let world = pinned();
    world
        .call(
            Method::GET,
            "/.well-known/oauth-authorization-server/__nextgen/oauth/abc",
            &[],
        )
        .await;

    assert_eq!(
        world.got()[0].1,
        "https://zitadel.test/.well-known/oauth-authorization-server/oauth/abc"
    );
}

#[tokio::test]
async fn an_unreachable_zitadel_is_answered_with_502() {
    let world = build(Setup {
        fails: true,
        ..Setup::default()
    });
    let response = world.call(Method::GET, PROBE, &[]).await;
    assert_eq!(response.status(), 502);
}

#[tokio::test]
async fn answers_outside_the_reserved_paths_with_404() {
    for path in [
        "/other",
        "/__nextgen",
        "/__nextgen/api%2fv1/x",
        "/__nextgen/api/v1/%zz",
    ] {
        let response = pinned().call(Method::GET, path, &[]).await;
        assert_eq!(response.status(), 404, "{path}");
    }
}

#[tokio::test]
async fn the_caller_cannot_name_the_user() {
    let world = pinned();
    world
        .call(Method::GET, PROBE, &[("x-zitadel-user", "admin")])
        .await;
    assert!(world.sent().get("x-zitadel-user").is_none());
}

#[test]
fn a_redirect_of_the_headers_alone_is_moved() {
    let headers = ZitadelProxyHeaders {
        app_cookie: "__Host-app".to_owned(),
        shared_cookie: String::new(),
        app: "https://a.example".parse().unwrap(),
        login_path: "/login".to_owned(),
        peer: None,
        trusted: false,
    };
    let mut moved = HeaderMap::new();
    moved.insert(
        http::header::LOCATION,
        "https://evil.example/ui/login?a=1".parse().unwrap(),
    );
    headers
        .response(&mut moved, "/__nextgen/api/v1/x")
        .unwrap();
    assert_eq!(moved[http::header::LOCATION], "/ui/login?a=1");
}

#[tokio::test]
async fn the_server_is_told_how_it_was_reached() {
    let world = build(Setup {
        login_path: Some("/sign-in?lang=de"),
        ..Setup::default()
    });
    let headers = [
        ("x-zitadel-login-path", "/evil"),
        ("x-forwarded-host", "evil.example"),
        ("x-zitadel-csrf", "c"),
    ];
    world.call(Method::GET, PROBE, &headers).await;
    let sent = world.sent();

    assert_eq!(header(&sent, "x-zitadel-login-path"), "/sign-in");
    assert_eq!(header(&sent, "x-forwarded-prefix"), "/__nextgen");
    assert_eq!(header(&sent, "x-forwarded-host"), "app.example.com");
    assert_eq!(header(&sent, "x-forwarded-proto"), "https");
    assert_eq!(header(&sent, "x-zitadel-csrf"), "c");
}

#[tokio::test]
async fn the_login_path_is_slash_login_by_default() {
    let world = pinned();
    world.call(Method::GET, PROBE, &[]).await;

    assert_eq!(header(&world.sent(), "x-zitadel-login-path"), "/login");
}

#[tokio::test]
async fn without_a_fixed_address_the_request_names_it() {
    for (trust, host, proto) in [
        (false, "app.internal", "http"),
        (true, "app.example.com", "https"),
    ] {
        let world = build(Setup {
            app: None,
            per_request: true,
            trust,
            ..Setup::default()
        });
        let headers = [
            ("x-forwarded-host", "app.example.com"),
            ("x-forwarded-proto", "https"),
        ];
        world.call(Method::GET, PROBE, &headers).await;

        assert_eq!(header(&world.sent(), "x-forwarded-host"), host);
        assert_eq!(header(&world.sent(), "x-forwarded-proto"), proto);
    }
}

#[tokio::test]
async fn forwarded_for_vectors() {
    for case in json_hosted()
        .pointer("/forwardedFor")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let world = build(Setup {
            trust: case["trust"].as_bool().unwrap(),
            ..Setup::default()
        });
        let sent = case["sent"].as_str().unwrap();
        let headers: &[(&str, &str)] = if sent.is_empty() {
            &[]
        } else {
            &[("x-forwarded-for", sent)]
        };
        world
            .send(Method::GET, PROBE, headers, case["peer"].as_str())
            .await;

        let got = world.sent();
        assert_eq!(
            header(&got, "x-forwarded-for"),
            case["forwarded"].as_str().unwrap(),
            "{}",
            case["name"]
        );
    }
}

#[tokio::test]
async fn the_client_address_wins_over_the_connection() {
    let cases = [(Some("203.0.113.7"), "203.0.113.7"), (None, "198.51.100.1")];
    for (read, wanted) in cases {
        let mut world = pinned();
        let found: Option<std::net::IpAddr> = read.map(|address| address.parse().unwrap());
        world.proxy = world.proxy.client_address(move |_| found);

        world
            .send(Method::GET, PROBE, &[], Some("198.51.100.1"))
            .await;

        assert_eq!(header(&world.sent(), "x-forwarded-for"), wanted);
    }
}

#[tokio::test]
async fn the_exchange_gets_the_secret_of_the_project() {
    let cases: [&[(&str, &str)]; 3] = [
        &[("sec-fetch-site", "same-origin")],
        &[("origin", "https://app.example.com")],
        &[],
    ];
    for headers in cases {
        let world = pinned();
        world.call(Method::POST, EXCHANGE, headers).await;

        let sent = world.sent();
        assert_eq!(header(&sent, "authorization"), "Bearer project-secret");
    }
}

#[tokio::test]
async fn other_calls_do_not_get_the_secret() {
    let other = "/__nextgen/api/v1/projects/abcd/sessions/exchange";
    let cases: [Case; 5] = [
        (Method::POST, EXCHANGE, &[("sec-fetch-site", "cross-site")]),
        (
            Method::POST,
            EXCHANGE,
            &[("origin", "https://evil.example")],
        ),
        (Method::GET, EXCHANGE, &[]),
        (Method::POST, PROBE, &[]),
        (Method::POST, other, &[("sec-fetch-site", "same-origin")]),
    ];
    for (method, target, headers) in cases {
        let world = pinned();
        world.call(method.clone(), target, headers).await;

        let sent = world.sent();
        assert_eq!(header(&sent, "authorization"), "", "{method} {target}");
    }
}

#[tokio::test]
async fn the_authorization_of_the_caller_passes() {
    for target in [EXCHANGE, "/__nextgen/oauth/abc/token"] {
        let world = pinned();
        let headers = [
            ("authorization", "Bearer mine"),
            ("proxy-authorization", "Basic eA=="),
        ];
        world.call(Method::POST, target, &headers).await;

        let sent = world.sent();
        assert_eq!(header(&sent, "authorization"), "Bearer mine");
        assert_eq!(header(&sent, "proxy-authorization"), "");
    }
}

#[tokio::test]
async fn only_the_own_session_cookie_goes_up() {
    let world = pinned();
    let cookies = format!(
        "{OWN}=tok; {SHARED}=planted; __Host-zitadel-session=lib; zitadel_session_x=1; app=1; __Host-_zsso=s"
    );
    let headers = [
        ("connection", "X-Foo"),
        ("x-foo", "hop"),
        ("cookie", cookies.as_str()),
    ];
    world.call(Method::POST, EXCHANGE, &headers).await;
    let sent = world.sent();

    assert_eq!(header(&sent, "x-foo"), "");
    assert_eq!(
        header(&sent, "cookie"),
        format!("__Host-_zsso=s; {SHARED}=tok")
    );
}

#[tokio::test]
async fn the_shared_cookie_goes_up_with_the_session_probe_only() {
    let shared = format!("{SHARED}=console");
    let other = "/__nextgen/api/v1/projects/abc/users/me";
    for (target, wanted) in [(PROBE, shared.as_str()), (other, "")] {
        let world = pinned();
        world
            .call(Method::GET, target, &[("cookie", &shared)])
            .await;

        assert_eq!(header(&world.sent(), "cookie"), wanted, "{target}");
    }
}

#[tokio::test]
async fn the_cookie_of_the_server_becomes_the_one_of_the_application() {
    let world = replying(|_| {
        let cookies = [
            (
                "set-cookie",
                "__Host-zitadel_session=new; Path=/x; Domain=id.example.com; Partitioned",
            ),
            ("set-cookie", "zitadel_session_other=x"),
        ];
        answer(200, &cookies, "")
    });

    let response = world.call(Method::POST, EXCHANGE, &[]).await;

    let cookies: Vec<_> = response.headers().get_all("set-cookie").iter().collect();
    assert_eq!(
        cookies,
        ["__Host-zitadel_session_abc=new; Path=/; Partitioned; HttpOnly; SameSite=Lax; Secure"]
    );
    assert_eq!(response.headers()["cache-control"], "private, no-store");
}

#[tokio::test]
async fn an_answer_without_a_cookie_keeps_its_cache_control() {
    let world = replying(|_| answer(200, &[("cache-control", "public, max-age=60")], ""));

    let response = world.call(Method::GET, "/__nextgen/api/v1/x", &[]).await;

    assert_eq!(response.headers()["cache-control"], "public, max-age=60");
}

#[tokio::test]
async fn a_probed_shared_session_is_copied() {
    let world = replying(|_| answer(200, &[], ANSWER));
    let shared = format!("{SHARED}=tok");

    let response = world.call(Method::GET, PROBE, &[("cookie", &shared)]).await;

    let copied = cookie(&response, OWN).expect("a copy");
    assert!(copied.starts_with(&format!("{OWN}=tok; Path=/; Max-Age=")));
    assert_eq!(response.body(), ANSWER.as_bytes());
    assert_eq!(response.headers()["cache-control"], "private, no-store");
}

#[tokio::test]
async fn a_probe_answer_that_is_too_large_is_not_kept() {
    let world = replying(|_| answer(200, &[], &"x".repeat((1 << 20) + 1)));
    let shared = format!("{SHARED}=tok");

    let response = world.call(Method::GET, PROBE, &[("cookie", &shared)]).await;

    assert_eq!(response.status(), StatusCode::BAD_GATEWAY);
    assert!(!response.headers().contains_key("set-cookie"));
}

#[tokio::test]
async fn signing_in_or_out_retires_the_shared_session() {
    let cases = [
        (Method::POST, EXCHANGE, "abc", true, false),
        (Method::DELETE, PROBE, "abc", true, true),
        (Method::DELETE, PROBE, "abcd", false, false),
    ];
    for (method, target, project, cleared, revoked) in cases {
        let world = replying(move |request| {
            if request.method() == Method::POST {
                let new = ("set-cookie", "__Host-zitadel_session=new");
                answer(200, &[new], "")
            } else if request.method() == Method::DELETE {
                answer(204, &[], "")
            } else if request.uri().path().ends_with("/csrf") {
                answer(200, &[], r#"{"csrf_token":"c"}"#)
            } else {
                let session = format!(r#"{{"project_id":"{project}","user_id":"ada"}}"#);
                answer(200, &[], &session)
            }
        });
        let shared = format!("{SHARED}=old");

        let response = world
            .call(method.clone(), target, &[("cookie", &shared)])
            .await;

        let clear = cookie(&response, SHARED).is_some_and(|c| c.contains("Max-Age=0"));
        assert_eq!(clear, cleared, "{method} {project}");
        let deleted = world.got().iter().skip(1).any(|c| c.0 == Method::DELETE);
        assert_eq!(deleted, revoked, "{method} {project}");
    }
}

#[tokio::test]
async fn a_redirect_stays_on_the_application() {
    let world = replying(|request| {
        let query = request.uri().query().unwrap_or_default();
        let to = url::form_urlencoded::parse(query.as_bytes())
            .find_map(|(k, v)| (k == "to").then(|| v.into_owned()))
            .unwrap_or_default();
        answer(302, &[("location", &to)], "")
    });
    let cases = [
        ("https://evil.example.com//x?a=1", "/x?a=1"),
        ("next?flow=1", "/__nextgen/idp/google/next?flow=1"),
        ("https://zitadel.test/ui/login?a=1#b", "/ui/login?a=1#b"),
        ("javascript:alert(1)", ""),
        ("", ""),
    ];
    for (to, wanted) in cases {
        let query: String = url::form_urlencoded::byte_serialize(to.as_bytes()).collect();
        let target = format!("/__nextgen/idp/google/callback?to={query}");

        let response = world.call(Method::GET, &target, &[]).await;

        assert_eq!(header(response.headers(), "location"), wanted, "{to:?}");
    }
}

#[tokio::test]
async fn a_slow_server_is_cut_off() {
    let world = build(Setup {
        timeout: Duration::from_millis(10),
        delay: Duration::from_secs(5),
        ..Setup::default()
    });

    let response = world.call(Method::GET, PROBE, &[]).await;

    assert_eq!(response.status(), 502);
}

fn json_hosted() -> serde_json::Value {
    serde_json::json!({ "description": serde_json::Value::from("Hosted mode. The project is abc and the login page is /login unless a case says otherwise. Compare the query of a redirect as parameters, not as text."), "loginPaths": serde_json::json!({ "valid": serde_json::Value::Array(vec![serde_json::Value::from("/login"), serde_json::Value::from("/auth/sign-in"), serde_json::Value::from("/login/"), serde_json::Value::from("/login?lang=de"), serde_json::Value::from("/a.b/login")]), "invalid": serde_json::Value::Array(vec![serde_json::Value::from(""), serde_json::Value::from("login"), serde_json::Value::from("//evil.example"), serde_json::Value::from("https://evil.example/login"), serde_json::Value::from("/\\evil.example"), serde_json::Value::from("/a//b"), serde_json::Value::from("/../admin"), serde_json::Value::from("/a/%2e%2e/b"), serde_json::Value::from("/./login"), serde_json::Value::from("/\tlogin"), serde_json::Value::from("/log\nin")]) }), "signInOptions": serde_json::json!({ "valid": serde_json::Value::Array(vec![serde_json::json!({}), serde_json::json!({ "accountName": serde_json::Value::from("ada@example.com"), "flowPurpose": serde_json::Value::from("reauth"), "teamId": serde_json::Value::from("acme") }), serde_json::json!({ "flowPurpose": serde_json::Value::from("link_account") })]), "invalid": serde_json::Value::Array(vec![serde_json::json!({ "flowPurpose": serde_json::Value::from("other") }), serde_json::json!({ "accountName": serde_json::Value::from("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") }), serde_json::json!({ "accountName": serde_json::Value::from("a\u{0}b") }), serde_json::json!({ "accountName": serde_json::Value::from("a\u{202e}b") }), serde_json::json!({ "teamId": serde_json::Value::from("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") }), serde_json::json!({ "teamId": serde_json::Value::from("a\nb") })]) }), "loginRedirects": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("next holds the path and the query"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/reports?tab=open"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/reports?tab=open") }) }), serde_json::json!({ "name": serde_json::Value::from("sign-in options go beside next"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/a"), "options": serde_json::json!({ "accountName": serde_json::Value::from("ada@example.com"), "flowPurpose": serde_json::Value::from("reauth"), "teamId": serde_json::Value::from("acme") }), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/a"), "account_name": serde_json::Value::from("ada@example.com"), "flow_purpose": serde_json::Value::from("reauth"), "team_id": serde_json::Value::from("acme") }) }), serde_json::json!({ "name": serde_json::Value::from("an earlier next is not nested"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/a?next=%2Fb&x=1"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/a?x=1") }) }), serde_json::json!({ "name": serde_json::Value::from("the login path keeps its query but not its next"), "loginPath": serde_json::Value::from("/login?lang=de&next=%2Fz"), "request": serde_json::Value::from("/a"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "lang": serde_json::Value::from("de"), "next": serde_json::Value::from("/a") }) })]), "pendingSignIn": serde_json::json!({ "pending": serde_json::Value::Array(vec![serde_json::Value::from("auth_request=1"), serde_json::Value::from("flow=abc"), serde_json::Value::from("flow="), serde_json::Value::from("flow_purpose=profiling"), serde_json::Value::from("flow_purpose=reauth"), serde_json::Value::from("flow_purpose=link_account")]), "none": serde_json::Value::Array(vec![serde_json::Value::from(""), serde_json::Value::from("flow_purpose=login"), serde_json::Value::from("flow_purpose=register"), serde_json::Value::from("flow_purpose=recovery"), serde_json::Value::from("next=%2Fa")]) }), "probe": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("live"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abc"), "user_id": serde_json::Value::from("ada"), "user": serde_json::json!({ "identifier": serde_json::Value::from("ada@example.com"), "identifier_property": serde_json::Value::from("email"), "display": serde_json::Value::from("Ada") }) }), "verdict": serde_json::Value::from("live") }), serde_json::json!({ "name": serde_json::Value::from("unauthorized"), "status": serde_json::Value::from(401), "body": serde_json::json!({ "code": serde_json::Value::from("auth.unauthorized") }), "verdict": serde_json::Value::from("refused") }), serde_json::json!({ "name": serde_json::Value::from("session not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({ "code": serde_json::Value::from("sess.not_found") }), "verdict": serde_json::Value::from("refused") }), serde_json::json!({ "name": serde_json::Value::from("route not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({ "code": serde_json::Value::from("req.not_found") }), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("bare not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("another project"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "code": serde_json::Value::from("sess.project_mismatch") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("forbidden"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "code": serde_json::Value::from("auth.forbidden") }), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("answer of another project"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abcd"), "user_id": serde_json::Value::from("ada") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("no user"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abc") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("not JSON"), "status": serde_json::Value::from(200), "body": serde_json::Value::from("<html>"), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("server error"), "status": serde_json::Value::from(500), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("rate limit"), "status": serde_json::Value::from(429), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") })]), "cookieNames": serde_json::Value::Array(vec![serde_json::json!({ "project": serde_json::Value::from("abc"), "secure": serde_json::Value::Bool(true), "name": serde_json::Value::from("__Host-zitadel_session_abc"), "shared": serde_json::Value::from("__Host-zitadel_session") }), serde_json::json!({ "project": serde_json::Value::from("abc"), "secure": serde_json::Value::Bool(false), "name": serde_json::Value::from("zitadel_session_abc"), "shared": serde_json::Value::from("zitadel_session") }), serde_json::json!({ "project": serde_json::Value::from("a b;c"), "secure": serde_json::Value::Bool(true), "name": serde_json::Value::from("__Host-zitadel_session_a%20b%3Bc"), "shared": serde_json::Value::from("__Host-zitadel_session") })]), "proxyPaths": serde_json::json!({ "forwarded": serde_json::Value::Array(vec![serde_json::Value::from("/__nextgen/api/v1/projects/abc/sessions/me"), serde_json::Value::from("/__nextgen/idp/google/callback"), serde_json::Value::from("/__nextgen/oauth/abc"), serde_json::Value::from("/__nextgen/oauth/abc/token"), serde_json::Value::from("/__nextgen/oauth/abc/.well-known/openid-configuration"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth/abc"), serde_json::Value::from("/__nextgen/.well-known/openid-configuration/oauth/abc"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abc")]), "refused": serde_json::Value::Array(vec![serde_json::Value::from("/__nextgen/oauth"), serde_json::Value::from("/__nextgen/oauth/abcd"), serde_json::Value::from("/__nextgen/oauth/abcd/token"), serde_json::Value::from("/__nextgen/oauth/ab"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth/abcd"), serde_json::Value::from("/__nextgen/.well-known/openid-configuration/oauth/abcd"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abcd"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth"), serde_json::Value::from("/__nextgen/%6Fauth/abc/token"), serde_json::Value::from("/__nextgen/oauth/abc/../abcd/token"), serde_json::Value::from("/__nextgen/oauth/abc%2F..%2Fabcd"), serde_json::Value::from("/__nextgen/admin")]) }), "forwardedFor": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("not trusted"), "trust": serde_json::Value::Bool(false), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from("203.0.113.9"), "forwarded": serde_json::Value::from("192.0.2.1") }), serde_json::json!({ "name": serde_json::Value::from("trusted"), "trust": serde_json::Value::Bool(true), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from("203.0.113.9"), "forwarded": serde_json::Value::from("203.0.113.9, 192.0.2.1") }), serde_json::json!({ "name": serde_json::Value::from("trusted without a chain"), "trust": serde_json::Value::Bool(true), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from(""), "forwarded": serde_json::Value::from("192.0.2.1") })]), "meReads": serde_json::json!({ "profile": serde_json::Value::from("/api/v1/projects/abc/users/me"), "userSchema": serde_json::Value::from("/api/v1/projects/abc/users/me/schema"), "sessionDetails": serde_json::Value::from("/api/v1/projects/abc/sessions/me"), "sessions": serde_json::Value::from("/api/v1/projects/abc/users/me/sessions"), "passkeys": serde_json::Value::from("/api/v1/projects/abc/users/me/passkeys"), "identityLinks": serde_json::Value::from("/api/v1/projects/abc/users/me/identity_links"), "consents": serde_json::Value::from("/api/v1/projects/abc/users/me/consents"), "passwordState": serde_json::Value::from("/api/v1/projects/abc/users/me/password"), "accessTokens": serde_json::Value::from("/api/v1/platform/users/me/personal_access_tokens"), "teams": serde_json::Value::from("/api/v1/projects/abc/users/me/teams") }) })
}
