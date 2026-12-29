use std::sync::Mutex;

use rmcp::transport::streamable_http_client::{AuthRequiredError, InsufficientScopeError};
use serde_json::json;

use super::*;
use crate::config::ZitadelAuthConfig;
use crate::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock};

const CALLBACK: &str = "https://app.test/callback";
const SERVER: &str = "https://mcp.test/mcp";

/// The login server is in memory. `mcp.test` is an MCP server in memory, and every other host
/// is on a socket.
#[derive(Clone)]
struct Network {
    issuer: ZitadelFakeIssuer,
    /// Refuses every renewal.
    ended: Arc<std::sync::atomic::AtomicBool>,
    /// The scopes of the discovery document.
    scopes: Arc<Mutex<Vec<String>>>,
    /// The address that the MCP server publishes, when it is not `SERVER`.
    published: Arc<Mutex<Option<String>>>,
}

#[async_trait]
impl ZitadelHttpClient for Network {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let answer = |status: u16, body: String| {
            let response = http::Response::builder().status(status);
            response.body(Bytes::from(body)).invalid("http")
        };
        match request.uri().host() {
            Some("issuer.test") => {
                let form = String::from_utf8_lossy(request.body()).into_owned();
                if self.ended.load(std::sync::atomic::Ordering::Relaxed)
                    && form.contains("grant_type=refresh_token")
                {
                    return answer(400, json!({"error": "invalid_grant"}).to_string());
                }
                self.issuer.send(request).await
            }
            Some("mcp.test") if request.uri().path().starts_with(PROTECTED_PREFIX) => answer(
                200,
                json!({"resource": self.published.lock().unwrap().clone().unwrap_or_else(|| SERVER.to_owned()),
                    "authorization_servers": [ZitadelFakeIssuer::ISSUER],
                    "scopes_supported": *self.scopes.lock().unwrap()})
                .to_string(),
            ),
            Some("mcp.test") => answer(401, String::new()),
            #[cfg(feature = "reqwest")]
            _ => {
                crate::port::ZitadelReqwestClient::new()?
                    .send(request)
                    .await
            }
            #[cfg(not(feature = "reqwest"))]
            _ => answer(404, String::new()),
        }
    }
}

fn setup(private: &[&str]) -> (Network, ZitadelAuth, ZitadelFixedClock) {
    setup_with(private, [])
}

/// Like [`setup`], with more variables, such as a client secret that makes the application
/// confidential.
fn setup_with<'a>(
    private: &[&str],
    extra: impl IntoIterator<Item = (&'a str, &'a str)>,
) -> (Network, ZitadelAuth, ZitadelFixedClock) {
    let clock = ZitadelFixedClock::at(1_800_000_000);
    let issuer = ZitadelFakeIssuer::new(clock.clone());
    issuer.sign_in(ZitadelFakeUser::new("ada"));
    let network = Network {
        issuer,
        ended: Arc::default(),
        scopes: Arc::default(),
        published: Arc::default(),
    };
    let variables = [
        ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
        ("ZITADEL_CLIENT_ID", "client"),
    ]
    .into_iter()
    .chain(extra)
    .map(|(k, v)| (k.into(), v.into()));
    let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
        .http_client(network.clone())
        .allowed_private_hosts(private.iter().map(ToString::to_string))
        .clock(clock.clone())
        .build()
        .unwrap();
    (network, auth, clock)
}

/// Logs in at the fake issuer and returns the callback request.
fn follow(issuer: &ZitadelFakeIssuer, error: ZitadelAuthError) -> http::request::Parts {
    let ZitadelAuthError::LoginRequired {
        login_url: Some(login),
        ..
    } = error
    else {
        panic!("{error:?}");
    };
    let query = issuer.authorize(&login.to_string());
    http::Request::get(format!("{CALLBACK}?{query}"))
        .body(())
        .unwrap()
        .into_parts()
        .0
}

#[cfg(feature = "reqwest")]
#[tokio::test]
async fn connect_logs_in_and_calls_the_server() {
    use rmcp::ServiceExt as _;
    use rmcp::model::CallToolRequestParams;
    use rmcp::transport::StreamableHttpClientTransport;
    use rmcp::transport::streamable_http_client::StreamableHttpClientTransportConfig;
    use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
    use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;

    use crate::policy::ZitadelMcpEndpoint;
    use crate::policy::endpoint::tests::Todos;

    let (network, auth, _) = setup(&["127.0.0.1", "issuer.test"]);
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let address = format!("http://{}/mcp", listener.local_addr().unwrap());
    let todos = Todos::with_tools(&json!({"plain": {}}));
    let factory = move |_: &http::request::Parts| Ok(todos.hosted());
    let endpoint = ZitadelMcpEndpoint::builder(&auth)
        .resource_url(address.parse().unwrap())
        .build()
        .unwrap();
    let service = endpoint.serve(
        factory,
        Arc::new(LocalSessionManager::default()),
        StreamableHttpServerConfig::default(),
    );
    let app = axum::Router::new()
        .route_service(
            "/.well-known/oauth-protected-resource/mcp",
            endpoint.metadata(),
        )
        .route_service("/mcp", service);
    tokio::spawn(async move { axum::serve(listener, app).await });

    let client = ZitadelMcpClient::new(&auth)
        .unwrap()
        .app_client_servers([address.trim_end_matches("/mcp")])
        .unwrap()
        .redirect_url(CALLBACK.parse().unwrap());
    let refused = client.connect(&address, "user-1").await.err().unwrap();
    let callback = follow(&network.issuer, refused);
    let other = client.finish(&callback, "user-2").await.err().unwrap();
    assert!(
        matches!(other, ZitadelAuthError::CallbackInvalid),
        "{other:?}"
    );
    // The attempt is used up, also for the right owner.
    assert!(client.finish(&callback, "user-1").await.is_err());
    let refused = client.connect(&address, "user-1").await.err().unwrap();
    let callback = follow(&network.issuer, refused);
    client.finish(&callback, "user-1").await.unwrap();
    let transport = client.connect(&address, "user-1").await.unwrap();
    let transport = StreamableHttpClientTransport::with_client(
        transport,
        StreamableHttpClientTransportConfig::with_uri(address.as_str()),
    );
    let session = ().serve(transport).await.unwrap();
    let result = session
        .call_tool(CallToolRequestParams::new("plain"))
        .await
        .unwrap();
    let result = serde_json::to_string(&result).unwrap();
    assert!(result.contains("caller=ada"), "{result}");
    let refused = client.connect(&address, "user-3").await.err().unwrap();
    assert!(
        matches!(refused, ZitadelAuthError::LoginRequired { .. }),
        "the token of another owner: {refused:?}"
    );
}

#[tokio::test]
async fn app_client_server_vectors() {
    let (_, auth, _) = setup(&["issuer.test"]);
    let new = || ZitadelMcpClient::with_client(&auth, Server::default());
    let issuer: ZitadelIssuer = ZitadelFakeIssuer::ISSUER.parse().unwrap();
    for case in json_app_client()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let listed = case["listed"].as_array().unwrap();
        let client = new()
            .app_client_servers(listed.iter().map(|s| s.as_str().unwrap()))
            .unwrap();
        let settings = &client.settings;
        let metadata = settings.login_server(&issuer).await.unwrap();
        let server = canonical(case["server"].as_str().unwrap()).unwrap();
        match settings.register(&metadata, &server).await {
            Ok(registered) => {
                assert!(case["used"].as_bool().unwrap(), "{case}");
                assert_eq!(registered.client_id.as_str(), "client", "{case}");
            }
            Err(error) => {
                assert!(!case["used"].as_bool().unwrap(), "{case}: {error:?}");
                assert!(
                    matches!(error, ZitadelAuthError::ServerRefused { .. }),
                    "{case}: {error:?}"
                );
            }
        }
    }
    for case in json_app_client()
        .pointer("/refused")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let error = new()
            .app_client_servers([case.as_str().unwrap()])
            .err()
            .unwrap();
        assert!(
            matches!(&error, ZitadelAuthError::ConfigInvalid { field, .. } if *field == "appClientServers"),
            "{case}: {error:?}"
        );
    }
}

mod connect_refuses_private_and_plain_addresses {
    use super::*;

    async fn refused(address: &str, owner: &str) -> ZitadelAuthError {
        let (_, auth, _) = setup(&[]);
        let client = ZitadelMcpClient::with_client(&auth, Server::default())
            .redirect_url(CALLBACK.parse().unwrap());
        client.connect(address, owner).await.err().unwrap()
    }

    #[tokio::test]
    async fn a_loopback_address() {
        let error = refused("http://127.0.0.1:9/mcp", "u").await;
        assert!(
            matches!(error, ZitadelAuthError::ServerRefused { .. }),
            "{error:?}"
        );
    }

    #[tokio::test]
    async fn a_metadata_address() {
        let error = refused("https://169.254.169.254/x", "u").await;
        assert!(
            matches!(error, ZitadelAuthError::ServerRefused { .. }),
            "{error:?}"
        );
    }

    #[tokio::test]
    async fn plain_http() {
        let error = refused("http://mcp.example.com/x", "u").await;
        assert!(
            matches!(error, ZitadelAuthError::ConfigInvalid { .. }),
            "{error:?}"
        );
    }

    #[tokio::test]
    async fn a_fragment() {
        let error = refused("https://mcp.example.com/x#f", "u").await;
        assert!(
            matches!(error, ZitadelAuthError::ConfigInvalid { .. }),
            "{error:?}"
        );
    }

    #[tokio::test]
    async fn another_scheme() {
        let error = refused("ftp://x", "u").await;
        assert!(
            matches!(error, ZitadelAuthError::ConfigInvalid { .. }),
            "{error:?}"
        );
    }

    #[tokio::test]
    async fn a_connection_without_an_owner() {
        refused(SERVER, "").await;
    }

    #[test]
    fn a_trailing_slash_does_not_make_another_server() {
        let url = |text: &str| address(&canonical(text).unwrap());
        assert_eq!(url("https://m.test/"), "https://m.test");
        assert_eq!(url("https://m.test/a/"), "https://m.test/a");
    }
}

mod the_login_request {
    use super::*;
    use std::collections::HashMap;

    fn client(auth: &ZitadelAuth) -> ZitadelMcpClient<Server> {
        ZitadelMcpClient::with_client(auth, Server::default())
            .app_client_servers(["https://mcp.test"])
            .unwrap()
            .redirect_url(CALLBACK.parse().unwrap())
    }

    #[tokio::test]
    async fn asks_for_pkce_the_resource_and_the_scopes() {
        let (network, auth, _) = setup(&["mcp.test", "issuer.test"]);
        *network.scopes.lock().unwrap() = vec!["a".to_owned()];
        let error = client(&auth).connect(SERVER, "u").await.err().unwrap();
        let ZitadelAuthError::LoginRequired {
            login_url: Some(login),
            ..
        } = error
        else {
            panic!("{error:?}");
        };
        let login = Url::parse(&login.to_string()).unwrap();
        let query: HashMap<String, String> = login.query_pairs().into_owned().collect();
        assert_eq!(query["resource"], SERVER);
        assert_eq!(query["code_challenge_method"], "S256");
        assert_eq!(query["scope"], "a");
        assert_eq!(query["client_id"], "client");
    }

    #[tokio::test]
    async fn refuses_an_answer_of_another_issuer() {
        let (_, auth, _) = setup(&["mcp.test", "issuer.test"]);
        let client = client(&auth);
        let error = client.connect(SERVER, "u").await.err().unwrap();
        let ZitadelAuthError::LoginRequired {
            login_url: Some(login),
            ..
        } = error
        else {
            panic!("{error:?}");
        };
        let login = Url::parse(&login.to_string()).unwrap();
        let state = login
            .query_pairs()
            .find(|(name, _)| name == "state")
            .unwrap()
            .1
            .into_owned();
        let uri = format!("{CALLBACK}?code=c&iss=https%3A%2F%2Fevil.example&state={state}");
        let callback = http::Request::get(uri).body(()).unwrap().into_parts().0;
        let error = client.finish(&callback, "u").await.err().unwrap();
        assert!(
            matches!(error, ZitadelAuthError::IssuerMismatch),
            "{error:?}"
        );
    }
}

mod the_published_address {
    use super::*;

    async fn refused_when_published(published: &str) -> ZitadelAuthError {
        let (network, auth, _) = setup(&["mcp.test", "issuer.test"]);
        *network.published.lock().unwrap() = Some(published.to_owned());
        let client = ZitadelMcpClient::with_client(&auth, Server::default())
            .app_client_servers(["https://mcp.test"])
            .unwrap()
            .redirect_url(CALLBACK.parse().unwrap());
        client.connect(SERVER, "u").await.err().unwrap()
    }

    #[tokio::test]
    async fn refuses_another_port() {
        let error = refused_when_published("https://mcp.test:8443/mcp").await;
        assert!(
            matches!(error, ZitadelAuthError::ServerRefused { .. }),
            "{error:?}"
        );
    }

    #[tokio::test]
    async fn refuses_a_non_address() {
        let error = refused_when_published("not an address").await;
        assert!(
            matches!(error, ZitadelAuthError::ServerRefused { .. }),
            "{error:?}"
        );
    }
}

mod a_job_cannot_log_in {
    use super::*;

    #[tokio::test]
    async fn a_missing_scope_is_permission_missing() {
        let secret = "s".repeat(32);
        let (_, auth, _) = setup_with(
            &["mcp.test", "issuer.test"],
            [("ZITADEL_CLIENT_SECRET", secret.as_str())],
        );
        let server = Server::default();
        *server.mood.lock().unwrap() = Mood::MissingScope;
        let client = ZitadelMcpClient::with_client(&auth, server)
            .app_client_servers(["https://mcp.test"])
            .unwrap()
            .redirect_url(CALLBACK.parse().unwrap());
        let transport = client
            .connect_service(&SERVER.parse().unwrap())
            .await
            .unwrap();
        let message = serde_json::from_value(
            json!({"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": "x"}}),
        )
        .unwrap();
        let answer = transport
            .post_message(SERVER.into(), message, None, None, Headers::new())
            .await;
        let Err(StreamableHttpError::Client(ZitadelMcpClientError::Auth(error))) = answer else {
            panic!("the call was not refused");
        };
        assert_eq!(error.code().as_str(), "permission_missing");
    }
}

mod guard_before_connect {
    use super::*;
    use crate::testkit::ZitadelScriptedTransport;

    fn guard(transport: &ZitadelScriptedTransport) -> Guard {
        Guard {
            inner: Arc::new(transport.clone()),
            allowed: Arc::from(Vec::<String>::new()),
            resolve: true,
        }
    }

    #[tokio::test]
    async fn gives_the_pinned_address_of_a_public_literal() {
        let transport = ZitadelScriptedTransport::default();
        let url = Url::parse("https://93.184.216.34/x").unwrap();
        let pinned = guard(&transport).check(&url).await.unwrap();
        assert_eq!(pinned, Some("93.184.216.34".parse().unwrap()));
    }

    #[tokio::test]
    async fn refuses_a_name_that_answers_privately_and_sends_nothing() {
        let transport = ZitadelScriptedTransport::default();
        let request = http::Request::get("https://localhost/token")
            .body(Bytes::new())
            .unwrap();
        let error = guard(&transport).send(request).await.unwrap_err();
        assert!(
            matches!(error, ZitadelAuthError::ServerRefused { .. }),
            "{error:?}"
        );
        assert_eq!(transport.requests(), Vec::new());
    }
}

#[cfg(feature = "reqwest")]
mod loopback_answers {
    use super::*;
    use tokio::io::{AsyncReadExt as _, AsyncWriteExt as _};

    /// Answers each connection with the raw reply to its method, path and body.
    async fn loopback(reply: fn(&str, &str, &[u8]) -> String) -> String {
        let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
        let address = format!("http://{}", listener.local_addr().unwrap());
        tokio::spawn(async move {
            while let Ok((mut socket, _)) = listener.accept().await {
                let mut raw = Vec::new();
                let mut chunk = [0_u8; 1024];
                let head = loop {
                    if let Some(at) = raw.windows(4).position(|w| w == b"\r\n\r\n") {
                        break at + 4;
                    }
                    let read = socket.read(&mut chunk).await.unwrap_or(0);
                    if read == 0 {
                        break raw.len();
                    }
                    raw.extend_from_slice(&chunk[..read]);
                };
                let text = String::from_utf8_lossy(&raw[..head]).into_owned();
                let length: usize = text
                    .lines()
                    .find_map(|line| {
                        let (name, value) = line.split_once(':')?;
                        name.eq_ignore_ascii_case("content-length")
                            .then(|| value.trim().parse().ok())?
                    })
                    .unwrap_or(0);
                while raw.len() < head + length {
                    let read = socket.read(&mut chunk).await.unwrap_or(0);
                    if read == 0 {
                        break;
                    }
                    raw.extend_from_slice(&chunk[..read]);
                }
                let mut line = text.lines().next().unwrap_or_default().split(' ');
                let method = line.next().unwrap_or_default().to_owned();
                let path = line.next().unwrap_or_default().to_owned();
                let body = &raw[head..(head + length).min(raw.len())];
                let answer = reply(&method, &path, body);
                let _ = socket.write_all(answer.as_bytes()).await;
            }
        });
        address
    }

    fn guarded(address: &str) -> (Guard, String) {
        let allowed: Arc<[String]> = Arc::from(vec!["127.0.0.1".to_owned()]);
        let inner = crate::port::ZitadelReqwestClient::from_client(
            guarded_reqwest(Arc::clone(&allowed)).unwrap(),
        );
        let guard = Guard {
            inner: Arc::new(inner),
            allowed,
            resolve: false,
        };
        (guard, format!("{address}/x"))
    }

    #[tokio::test]
    async fn sends_the_body_and_gives_the_answer() {
        let address = loopback(|method, _, body| {
            let text = format!("{method} {}", String::from_utf8_lossy(body));
            format!(
                "HTTP/1.1 200 OK\r\nset-cookie: a=1\r\nset-cookie: b=2\r\ncontent-length: {}\r\nconnection: close\r\n\r\n{text}",
                text.len()
            )
        })
        .await;
        let (guard, url) = guarded(&address);
        let request = http::Request::post(url)
            .body(Bytes::from_static(b"hello"))
            .unwrap();
        let answer = guard.send(request).await.unwrap();
        let cookies: Vec<&str> = answer
            .headers()
            .get_all(http::header::SET_COOKIE)
            .iter()
            .map(|value| value.to_str().unwrap())
            .collect();
        assert_eq!(cookies, ["a=1", "b=2"]);
        assert_eq!(answer.body().as_ref(), b"POST hello");
    }

    #[tokio::test]
    async fn gives_no_body_where_there_is_none_and_follows_no_redirect() {
        let address = loopback(|_, path, _| match path {
            "/empty" => "HTTP/1.1 204 No Content\r\nconnection: close\r\n\r\n".to_owned(),
            "/moved" => "HTTP/1.1 302 Found\r\nlocation: /x\r\ncontent-length: 0\r\nconnection: close\r\n\r\n".to_owned(),
            _ => "HTTP/1.1 200 OK\r\ncontent-length: 2\r\nconnection: close\r\n\r\nok".to_owned(),
        })
        .await;
        let (guard, _) = guarded(&address);
        let empty = http::Request::get(format!("{address}/empty"))
            .body(Bytes::new())
            .unwrap();
        assert!(guard.send(empty).await.unwrap().body().is_empty());
        let moved = http::Request::get(format!("{address}/moved"))
            .body(Bytes::new())
            .unwrap();
        assert_eq!(guard.send(moved).await.unwrap().status(), 302);
    }
}

mod only_public_addresses_are_dialed {
    use super::*;

    async fn send(host: &str) -> Result<http::Response<Bytes>> {
        let guard = Guard {
            inner: Arc::new(Network {
                issuer: ZitadelFakeIssuer::new(ZitadelFixedClock::at(0)),
                ended: Arc::default(),
                scopes: Arc::default(),
                published: Arc::default(),
            }),
            allowed: vec!["mcp.test".to_owned()].into(),
            resolve: false,
        };
        let request = http::Request::get(format!("https://{host}/")).body(Bytes::new());
        guard.send(request.unwrap()).await
    }

    #[test]
    fn the_shared_addresses() {
        for (list, expected) in [("private", true), ("public", false)] {
            for one in json_addresses()[list].as_array().expect("a list").clone() {
                let ip: IpAddr = one.as_str().unwrap().parse().unwrap();
                assert_eq!(private(ip), expected, "{ip}");
            }
        }
    }

    #[test]
    fn a_mapped_address_is_refused() {
        assert!(private("::ffff:8.8.8.8".parse().unwrap()));
    }

    #[tokio::test]
    async fn private_addresses_are_refused() {
        for ip in [
            "127.0.0.1",
            "::1",
            "169.254.169.254",
            "10.0.0.1",
            "192.168.1.1",
            "100.100.100.200",
            "0.0.0.0",
            "fd00::1",
            "fe80::1",
            "::ffff:127.0.0.1",
            "64:ff9b::a9fe:a9fe",
            "64:ff9b:1::a00:1",
            "2002:7f00:1::",
            "2002:a9fe:a9fe::1",
            "::127.0.0.1",
            "::a9fe:a9fe",
            "198.18.0.1",
            "198.19.255.1",
            "192.0.0.192",
            "192.0.0.1",
            "240.0.0.1",
            "2001::1",
        ] {
            let parsed: IpAddr = ip.parse().unwrap();
            assert!(private(parsed), "{ip}");
            let host = if parsed.is_ipv6() {
                format!("[{ip}]")
            } else {
                ip.to_owned()
            };
            assert!(send(&host).await.is_err(), "{ip}");
        }
    }

    #[test]
    fn public_addresses_are_not_private() {
        for ip in ["93.184.216.34", "198.20.0.1", "2606:4700::1111"] {
            assert!(!private(ip.parse().unwrap()), "{ip}");
        }
    }

    #[derive(Default)]
    struct Seen(Mutex<Vec<Option<ZitadelPinnedAddress>>>);

    #[async_trait]
    impl ZitadelHttpClient for Seen {
        async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
            let pinned = request.extensions().get::<ZitadelPinnedAddress>().copied();
            self.0.lock().unwrap().push(pinned);
            Ok(http::Response::new(Bytes::new()))
        }
    }

    #[tokio::test]
    async fn the_client_of_the_application_gets_the_checked_address() {
        let seen = Arc::new(Seen::default());
        let guard = Guard {
            inner: seen.clone(),
            allowed: Arc::from(Vec::new()),
            resolve: true,
        };
        let request = http::Request::get("https://93.184.216.34/").body(Bytes::new());
        guard.send(request.unwrap()).await.unwrap();
        let expected = ZitadelPinnedAddress("93.184.216.34".parse().unwrap());
        assert_eq!(*seen.0.lock().unwrap(), vec![Some(expected)]);
    }

    #[tokio::test]
    async fn an_allowed_host_is_dialed() {
        assert!(send("mcp.test").await.is_ok());
    }
}

/// What the MCP server answers to the next calls.
#[derive(Default)]
enum Mood {
    #[default]
    Fine,
    MissingScope,
    /// Refuses with a 403 for another reason.
    Forbidden,
    /// Refuses the token once, then accepts.
    OldToken,
}

/// The streaming client of an MCP server.
#[derive(Clone, Default)]
struct Server {
    mood: Arc<Mutex<Mood>>,
    tokens: Arc<Mutex<Vec<String>>>,
}

#[allow(clippy::unused_async_trait_impl)]
impl StreamableHttpClient for Server {
    type Error = std::io::Error;

    async fn post_message(
        &self,
        _: Arc<str>,
        _: ClientJsonRpcMessage,
        _: Option<Arc<str>>,
        token: Option<String>,
        _: Headers,
    ) -> std::result::Result<StreamableHttpPostResponse, StreamableHttpError<Self::Error>> {
        self.tokens.lock().unwrap().push(token.unwrap_or_default());
        let mut mood = self.mood.lock().unwrap();
        match *mood {
            Mood::Fine => Ok(StreamableHttpPostResponse::Accepted),
            Mood::MissingScope => Err(StreamableHttpError::InsufficientScope(
                InsufficientScopeError::new(
                    r#"Bearer error="insufficient_scope", scope="more""#.to_owned(),
                    Some("more".to_owned()),
                ),
            )),
            Mood::Forbidden => Err(StreamableHttpError::InsufficientScope(
                InsufficientScopeError::new(r#"Bearer error="access_denied""#.to_owned(), None),
            )),
            Mood::OldToken => {
                *mood = Mood::Fine;
                Err(StreamableHttpError::AuthRequired(AuthRequiredError::new(
                    r#"Bearer error="invalid_token""#.to_owned(),
                )))
            }
        }
    }

    async fn delete_session(
        &self,
        _: Arc<str>,
        _: Arc<str>,
        _: Option<String>,
        _: Headers,
    ) -> std::result::Result<(), StreamableHttpError<Self::Error>> {
        Ok(())
    }

    async fn get_stream(
        &self,
        _: Arc<str>,
        _: Option<Arc<str>>,
        _: Option<String>,
        _: Option<String>,
        _: Headers,
    ) -> std::result::Result<Events, StreamableHttpError<Self::Error>> {
        Err(StreamableHttpError::ServerDoesNotSupportSse)
    }
}

/// One tool call. The error is the one of the login.
async fn call(client: &ZitadelMcpClient<Server>) -> std::result::Result<(), ZitadelAuthError> {
    let transport = client.connect(SERVER, "u").await?;
    let message = serde_json::from_value(
        json!({"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": "x"}}),
    )
    .unwrap();
    let answer = transport
        .post_message(SERVER.into(), message, None, None, Headers::new())
        .await;
    match answer {
        Ok(_) => Ok(()),
        Err(StreamableHttpError::Client(ZitadelMcpClientError::Auth(error))) => Err(error),
        Err(error) => panic!("{error:?}"),
    }
}

mod renewal_and_step_ups {
    use super::*;

    struct Connected {
        network: Network,
        clock: ZitadelFixedClock,
        server: Server,
        client: ZitadelMcpClient<Server>,
    }

    impl Connected {
        async fn new() -> Self {
            let (network, auth, clock) = setup(&["mcp.test", "issuer.test"]);
            let server = Server::default();
            let client = ZitadelMcpClient::with_client(&auth, server.clone())
                .app_client_servers(["https://mcp.test"])
                .unwrap()
                .redirect_url(CALLBACK.parse().unwrap());
            let connected = Self {
                network,
                clock,
                server,
                client,
            };
            let refused = connected.client.connect(SERVER, "u").await.err().unwrap();
            connected.login(refused).await;
            connected
        }

        async fn login(&self, error: ZitadelAuthError) {
            let callback = follow(&self.network.issuer, error);
            self.client.finish(&callback, "u").await.unwrap();
        }

        fn answer_with(&self, mood: Mood) {
            *self.server.mood.lock().unwrap() = mood;
        }
    }

    #[tokio::test]
    async fn a_missing_scope_starts_a_login_every_time() {
        let it = Connected::new().await;
        for _ in 0..3 {
            it.answer_with(Mood::MissingScope);
            let error = call(&it.client).await.unwrap_err();
            it.login(error).await;
            it.answer_with(Mood::Fine);
            call(&it.client).await.unwrap();
        }
    }

    #[tokio::test]
    async fn abandoned_logins_count_against_the_limit() {
        let it = Connected::new().await;
        it.answer_with(Mood::MissingScope);
        for _ in 0..2 {
            let error = call(&it.client).await.unwrap_err();
            assert!(
                matches!(error, ZitadelAuthError::LoginRequired { .. }),
                "{error:?}"
            );
        }
        let error = call(&it.client).await.unwrap_err();
        assert!(
            matches!(error, ZitadelAuthError::PermissionMissing { .. }),
            "{error:?}"
        );
    }

    #[tokio::test]
    async fn another_403_starts_no_login() {
        let it = Connected::new().await;
        it.answer_with(Mood::Forbidden);
        let transport = it.client.connect(SERVER, "u").await.unwrap();
        let message = serde_json::from_value(json!({"jsonrpc": "2.0", "id": 1, "method": "ping"}));
        let answer = transport
            .post_message(SERVER.into(), message.unwrap(), None, None, Headers::new())
            .await;
        assert!(matches!(
            answer,
            Err(StreamableHttpError::InsufficientScope(_))
        ));
    }

    #[tokio::test]
    async fn a_request_outside_the_server_is_not_sent() {
        let it = Connected::new().await;
        let transport = it.client.connect(SERVER, "u").await.unwrap();
        let message = serde_json::from_value(json!({"jsonrpc": "2.0", "id": 1, "method": "ping"}));
        let other = "https://other.test/mcp";
        let answer = transport
            .post_message(other.into(), message.unwrap(), None, None, Headers::new())
            .await;
        assert!(matches!(
            answer,
            Err(StreamableHttpError::Client(ZitadelMcpClientError::Auth(
                ZitadelAuthError::ConfigInvalid { .. }
            )))
        ));
        assert!(it.server.tokens.lock().unwrap().is_empty());
    }

    #[tokio::test]
    async fn tokens_are_stored_sealed_without_secrets() {
        let it = Connected::new().await;
        let name = key(&["token", "u", SERVER]);
        let stored = it.client.settings.store.get(&name).await.unwrap().unwrap();
        assert!(serde_json::from_slice::<serde_json::Value>(&stored).is_err());
        assert!(it.client.settings.load(&name).await.unwrap().is_some());
    }

    /// A store of the application, such as one in a database.
    struct Shared(ZitadelMemoryTokenStore);

    #[async_trait::async_trait]
    impl ZitadelTokenStore for Shared {
        async fn get(&self, key: &str) -> Result<Option<Bytes>> {
            self.0.get(key).await
        }
        async fn put(&self, key: &str, value: Bytes, life: Option<Duration>) -> Result<()> {
            self.0.put(key, value, life).await
        }
        async fn take(&self, key: &str) -> Result<Option<Bytes>> {
            self.0.take(key).await
        }
    }

    #[tokio::test]
    async fn a_store_of_the_application_needs_secrets() {
        let (_, auth, clock) = setup(&["mcp.test", "issuer.test"]);
        let store = |clock| ZitadelMemoryTokenStore::new(Arc::new(clock));
        let client = || {
            ZitadelMcpClient::with_client(&auth, Server::default())
                .redirect_url(CALLBACK.parse().unwrap())
                .app_client_servers(["https://mcp.test"])
                .unwrap()
        };

        let shared = client().store(Shared(store(clock.clone())));
        let error = shared.connect(SERVER, "u").await.err().unwrap();
        assert!(
            matches!(&error, ZitadelAuthError::ConfigInvalid { field } if field == "secrets"),
            "{error:?}"
        );

        let own = client().store(store(clock));
        let error = own.connect(SERVER, "u").await.err().unwrap();
        assert!(matches!(error, ZitadelAuthError::LoginRequired { .. }));
    }

    #[tokio::test]
    async fn a_finished_login_waits_for_a_renewal() {
        let it = Connected::new().await;
        let refused = it.client.connect(SERVER, "other").await.err().unwrap();
        let callback = follow(&it.network.issuer, refused);
        let limit = Duration::from_mins(1);
        let locker = &it.client.settings.services.locker;
        let name = key(&["token", "other", SERVER]);
        let lease = locker.lock(&name, limit, limit).await.unwrap();
        let finish = it.client.finish(&callback, "other");
        let early = tokio::time::timeout(Duration::from_millis(100), finish).await;
        lease.release().await;
        assert!(early.is_err());
    }

    #[tokio::test]
    async fn a_refused_login_at_the_callback_is_login_refused() {
        let it = Connected::new().await;
        let refused = it.client.connect(SERVER, "other").await.err().unwrap();
        let mut callback = follow(&it.network.issuer, refused);
        callback.uri = format!("{}&error=access_denied", callback.uri)
            .parse()
            .unwrap();
        let error = it.client.finish(&callback, "other").await.err().unwrap();
        assert!(
            matches!(error, ZitadelAuthError::LoginRefused { .. }),
            "{error:?}"
        );
    }

    #[tokio::test]
    async fn an_empty_list_of_issuers_allows_none() {
        let (_, auth, _) = setup(&["mcp.test", "issuer.test"]);
        let client = ZitadelMcpClient::with_client(&auth, Server::default())
            .redirect_url(CALLBACK.parse().unwrap())
            .allowed_issuers([]);
        let error = client.connect(SERVER, "u").await.err().unwrap();
        assert!(
            matches!(error, ZitadelAuthError::IssuerNotAllowed),
            "{error:?}"
        );
    }

    #[tokio::test]
    async fn a_refused_token_is_renewed_and_the_call_sent_again() {
        let it = Connected::new().await;
        it.clock.advance(Duration::from_secs(1));
        it.answer_with(Mood::OldToken);
        call(&it.client).await.unwrap();
        let sent = it.server.tokens.lock().unwrap().clone();
        assert_eq!(sent.len(), 2);
        assert_ne!(sent[0], sent[1]);
    }

    #[tokio::test]
    async fn a_refused_renewal_starts_a_new_login() {
        let it = Connected::new().await;
        it.network
            .ended
            .store(true, std::sync::atomic::Ordering::Relaxed);
        it.answer_with(Mood::OldToken);
        let refused = call(&it.client).await.unwrap_err();
        assert!(
            matches!(refused, ZitadelAuthError::LoginRequired { .. }),
            "{refused:?}"
        );
    }

    #[tokio::test]
    async fn a_server_cannot_ask_for_reserved_scopes() {
        let listed: [ZitadelScope; 2] = [ZitadelScope::new("read"), ZitadelScope::new(PROJECTS)];
        let both = format!("read {PROJECTS}");
        for (name, allowed, own, first, second) in [
            ("by default", None, None, "read x", "more read x"),
            (
                "the list",
                Some(&listed[..]),
                None,
                both.as_str(),
                both.as_str(),
            ),
            ("none", Some(&[][..]), None, "", ""),
            (
                "the application asks too",
                None,
                Some(PROJECTS),
                "read urn:zitadel:iam:org:project:id:zitadel:aud x",
                "more read urn:zitadel:iam:org:project:id:zitadel:aud x",
            ),
        ] {
            let (network, auth, _) = setup(&["mcp.test", "issuer.test"]);
            *network.scopes.lock().unwrap() = [
                "read".to_owned(),
                format!("x {PROJECTS}"),
                "URN:Zitadel:iam:user".to_owned(),
                "team:other".to_owned(),
                "idp:evil".to_owned(),
            ]
            .into();
            let server = Server::default();
            let mut client = ZitadelMcpClient::with_client(&auth, server.clone())
                .app_client_servers(["https://mcp.test"])
                .unwrap()
                .redirect_url(CALLBACK.parse().unwrap())
                .scopes(own.map(ZitadelScope::new));
            if let Some(allowed) = allowed {
                client = client.server_scopes(allowed.iter().cloned());
            }
            let refused = client.connect(SERVER, "u").await.err().unwrap();
            let callback = follow(&network.issuer, refused);
            assert_eq!(asked_again(&client).await, first, "{name}");
            client.finish(&callback, "u").await.unwrap();
            *server.mood.lock().unwrap() = Mood::MissingScope;
            let step_up = call(&client).await.unwrap_err();
            assert_eq!(asked(step_up), second, "{name}: step-up");
        }
    }

    /// A setting that is made after a connection still counts.
    #[tokio::test]
    async fn settings_after_a_connection_are_not_ignored() {
        let (network, auth, _) = setup(&["mcp.test", "issuer.test"]);
        *network.scopes.lock().unwrap() = vec!["read".to_owned()];
        let client = ZitadelMcpClient::with_client(&auth, Server::default())
            .app_client_servers(["https://mcp.test"])
            .unwrap()
            .redirect_url(CALLBACK.parse().unwrap());
        let refused = client.connect(SERVER, "u").await.err().unwrap();
        client
            .finish(&follow(&network.issuer, refused), "u")
            .await
            .unwrap();
        let kept = client.connect(SERVER, "u").await.unwrap();

        let client = client.server_scopes([]);

        assert_eq!(asked_again_as(&client, "other").await, "");
        drop(kept);
    }
}

mod the_token_stays_below_the_server_address {
    use super::*;

    fn covers(path: &str) -> bool {
        let server = Url::parse(SERVER).unwrap();
        within(&server, &format!("https://mcp.test{path}"))
    }

    #[test]
    fn paths_below_the_address() {
        for path in ["/mcp", "/mcp/x", "/mcp/a?x=%2f"] {
            assert!(covers(path), "{path}");
        }
    }

    #[test]
    fn paths_that_leave_the_address() {
        for path in [
            "/mcpx",
            "/mcp/../other",
            "/mcp/%2e%2e/other",
            "/mcp/x%2F..%2F..%2Fother",
            "/mcp/x%5c..",
            "/mcp/./x",
            "/mcp/..%2fadmin",
            "/mcp/a%2Fb",
            "/mcp/../mcp/a",
            "/mcp/%2e%2e/mcp",
        ] {
            assert!(!covers(path), "{path}");
        }
    }
}

const PROJECTS: &str = "urn:zitadel:iam:org:project:id:zitadel:aud";

/// The scopes of the login address.
fn asked(error: ZitadelAuthError) -> String {
    let ZitadelAuthError::LoginRequired {
        login_url: Some(login),
        ..
    } = error
    else {
        panic!("{error:?}");
    };
    let login = Url::parse(&login.to_string()).unwrap();
    let scope = login.query_pairs().find(|(n, _)| n == "scope");
    scope.map_or_else(String::new, |(_, v)| v.into_owned())
}

/// The scopes of a further login before the first one ends.
async fn asked_again(client: &ZitadelMcpClient<Server>) -> String {
    asked(client.connect(SERVER, "u").await.err().unwrap())
}

async fn asked_again_as(client: &ZitadelMcpClient<Server>, owner: &str) -> String {
    asked(client.connect(SERVER, owner).await.err().unwrap())
}

fn json_app_client() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("the listed origin"), "listed": serde_json::Value::Array(vec![serde_json::Value::from("https://mcp.example.com")]), "server": serde_json::Value::from("https://mcp.example.com/mcp"), "used": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("a trailing slash"), "listed": serde_json::Value::Array(vec![serde_json::Value::from("https://mcp.example.com/")]), "server": serde_json::Value::from("https://mcp.example.com/mcp"), "used": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("the default port"), "listed": serde_json::Value::Array(vec![serde_json::Value::from("https://mcp.example.com:443")]), "server": serde_json::Value::from("https://mcp.example.com/mcp"), "used": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("another letter case"), "listed": serde_json::Value::Array(vec![serde_json::Value::from("https://MCP.example.com")]), "server": serde_json::Value::from("https://mcp.example.com/mcp"), "used": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("a local server"), "listed": serde_json::Value::Array(vec![serde_json::Value::from("http://localhost:3000")]), "server": serde_json::Value::from("http://localhost:3000/mcp"), "used": serde_json::Value::Bool(true) }), serde_json::json!({ "name": serde_json::Value::from("an empty list"), "listed": serde_json::Value::Array(vec![]), "server": serde_json::Value::from("https://mcp.example.com/mcp"), "used": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("another host"), "listed": serde_json::Value::Array(vec![serde_json::Value::from("https://mcp.example.com")]), "server": serde_json::Value::from("https://other.example.com/mcp"), "used": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("a subdomain"), "listed": serde_json::Value::Array(vec![serde_json::Value::from("https://example.com")]), "server": serde_json::Value::from("https://mcp.example.com/mcp"), "used": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("a longer host"), "listed": serde_json::Value::Array(vec![serde_json::Value::from("https://mcp.example.com")]), "server": serde_json::Value::from("https://mcp.example.com.other.test/mcp"), "used": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("another port"), "listed": serde_json::Value::Array(vec![serde_json::Value::from("https://mcp.example.com")]), "server": serde_json::Value::from("https://mcp.example.com:8443/mcp"), "used": serde_json::Value::Bool(false) }), serde_json::json!({ "name": serde_json::Value::from("another scheme"), "listed": serde_json::Value::Array(vec![serde_json::Value::from("https://localhost:3000")]), "server": serde_json::Value::from("http://localhost:3000/mcp"), "used": serde_json::Value::Bool(false) })]), "refused": serde_json::Value::Array(vec![serde_json::Value::from(""), serde_json::Value::from("mcp.example.com"), serde_json::Value::from("http://mcp.example.com"), serde_json::Value::from("ftp://mcp.example.com"), serde_json::Value::from("https://mcp.example.com/mcp"), serde_json::Value::from("https://mcp.example.com?a=1"), serde_json::Value::from("https://mcp.example.com#a"), serde_json::Value::from("https://user@mcp.example.com"), serde_json::Value::from("https://*.example.com")]) })
}

fn json_addresses() -> serde_json::Value {
    serde_json::json!({ "private": serde_json::Value::Array(vec![serde_json::Value::from("0.0.0.0"), serde_json::Value::from("0.1.2.3"), serde_json::Value::from("10.0.0.1"), serde_json::Value::from("100.64.0.1"), serde_json::Value::from("100.100.100.200"), serde_json::Value::from("127.0.0.1"), serde_json::Value::from("169.254.169.254"), serde_json::Value::from("172.16.0.1"), serde_json::Value::from("192.0.0.192"), serde_json::Value::from("192.0.2.1"), serde_json::Value::from("192.88.99.1"), serde_json::Value::from("192.168.1.1"), serde_json::Value::from("198.18.0.1"), serde_json::Value::from("198.19.255.1"), serde_json::Value::from("198.51.100.1"), serde_json::Value::from("203.0.113.1"), serde_json::Value::from("224.0.0.1"), serde_json::Value::from("240.0.0.1"), serde_json::Value::from("255.255.255.255"), serde_json::Value::from("::"), serde_json::Value::from("::1"), serde_json::Value::from("::127.0.0.1"), serde_json::Value::from("::ffff:127.0.0.1"), serde_json::Value::from("64:ff9b::a9fe:a9fe"), serde_json::Value::from("64:ff9b:1::a00:1"), serde_json::Value::from("100::1"), serde_json::Value::from("2001::1"), serde_json::Value::from("2001:db8::1"), serde_json::Value::from("2002:7f00:1::"), serde_json::Value::from("3fff::1"), serde_json::Value::from("fc00::1"), serde_json::Value::from("fd00::1"), serde_json::Value::from("fe80::1"), serde_json::Value::from("fec0::1"), serde_json::Value::from("ff02::1")]), "public": serde_json::Value::Array(vec![serde_json::Value::from("1.1.1.1"), serde_json::Value::from("8.8.8.8"), serde_json::Value::from("100.128.0.1"), serde_json::Value::from("193.0.0.1"), serde_json::Value::from("2001:4860:4860::8888"), serde_json::Value::from("2606:4700:4700::1111")]) })
}
