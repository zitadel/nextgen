//! The mock login server of the whole run, and an application with a browser.

use std::sync::{Arc, Mutex, PoisonError, Weak, mpsc};

use axum::Router;
use axum::routing::{MethodRouter, get};
use testcontainers::core::{IntoContainerPort, WaitFor, wait::HttpWaitStrategy};
use testcontainers::runners::AsyncRunner;
use testcontainers::{GenericImage, ImageExt};
use zitadel_auth::ZitadelAxumUserSession;
use zitadel_auth::auth::{ZitadelAuth, ZitadelAuthBuilder};
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::credential::ZitadelAccessToken;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::jose::ZitadelPemSigner;
use zitadel_auth::token::ZitadelTokenSource as _;

pub const API: &str = "https://orders.example.com";
pub const SECRET: &str = "0123456789abcdef0123456789abcdef";

/// The container lives in a thread of its own, so that every test can share it and the last one
/// removes it.
pub struct Server {
    pub address: String,
    stop: mpsc::Sender<()>,
    thread: Option<std::thread::JoinHandle<()>>,
}

impl Server {
    fn start() -> Self {
        let (ready, started) = mpsc::channel();
        let (stop, stopped) = mpsc::channel::<()>();
        let thread = std::thread::spawn(move || {
            let runtime = tokio::runtime::Builder::new_current_thread()
                .enable_all()
                .build()
                .unwrap();
            let container = runtime.block_on(async {
                GenericImage::new("ghcr.io/zitadel/mock-oauth2-server", "8.1.0-zitadel.5")
                    .with_exposed_port(8080.tcp())
                    .with_wait_for(WaitFor::http(
                        HttpWaitStrategy::new("/zitadel/.well-known/openid-configuration")
                            .with_port(8080.tcp())
                            .with_expected_status_code(200_u16),
                    ))
                    .with_env_var("JSON_CONFIG", include_str!("../../spec/navikt/config.json"))
                    .start()
                    .await
                    .expect("Docker runs the mock server")
            });
            let port = runtime
                .block_on(container.get_host_port_ipv4(8080.tcp()))
                .unwrap();
            ready.send(format!("http://localhost:{port}")).unwrap();
            let _ = stopped.recv();
            runtime.block_on(container.rm()).unwrap();
        });
        Self {
            address: started.recv().expect("the mock server starts"),
            stop,
            thread: Some(thread),
        }
    }
}

impl Drop for Server {
    fn drop(&mut self) {
        let _ = self.stop.send(());
        if let Some(thread) = self.thread.take() {
            let _ = thread.join();
        }
    }
}

pub fn server() -> Arc<Server> {
    static SHARED: Mutex<Weak<Server>> = Mutex::new(Weak::new());
    let mut shared = SHARED.lock().unwrap_or_else(PoisonError::into_inner);
    if let Some(server) = shared.upgrade() {
        return server;
    }
    let server = Arc::new(Server::start());
    *shared = Arc::downgrade(&server);
    server
}

/// An application that logs in at one issuer of the mock server.
pub struct App {
    pub auth: ZitadelAuth,
    pub url: String,
    pub server: Arc<Server>,
    /// Follows redirects, keeps cookies and sends `Accept: text/html` as a browser does.
    pub browser: reqwest::Client,
    /// Has the same cookies and stops at a redirect.
    pub still: reqwest::Client,
    listener: Option<tokio::net::TcpListener>,
}

pub async fn app(issuer: &str) -> App {
    app_with(issuer, |builder| builder).await
}

pub async fn app_with(
    issuer: &str,
    change: impl FnOnce(ZitadelAuthBuilder) -> ZitadelAuthBuilder,
) -> App {
    let server = server();
    let listener = tokio::net::TcpListener::bind("127.0.0.1:0").await.unwrap();
    let url = format!("http://{}", listener.local_addr().unwrap());
    let variables = [
        ("ZITADEL_ISSUER", format!("{}/{issuer}", server.address)),
        ("ZITADEL_CLIENT_ID", "test-client".to_owned()),
        ("ZITADEL_CLIENT_SECRET", "test-client-secret".to_owned()),
        ("ZITADEL_REDIRECT_URL", format!("{url}/auth/callback")),
        ("ZITADEL_SECRET", SECRET.to_owned()),
        ("ZITADEL_SESSION_IDLE", "3600".to_owned()),
        ("ZITADEL_SESSION_MAX", "7200".to_owned()),
    ]
    .map(|(k, v)| (k.into(), v.into()));
    let config = ZitadelAuthConfig::from_env(variables).unwrap();
    let builder = ZitadelAuth::builder(config).dialect(zitadel_auth::ZitadelV4Dialect);
    let auth = change(builder).build().unwrap();
    let jar = Arc::new(reqwest::cookie::Jar::default());
    let client = |redirects| {
        let accept = reqwest::header::HeaderValue::from_static("text/html");
        reqwest::Client::builder()
            .cookie_provider(Arc::clone(&jar))
            .default_headers([(reqwest::header::ACCEPT, accept)].into_iter().collect())
            .redirect(redirects)
            .build()
            .unwrap()
    };
    App {
        auth,
        url,
        server,
        browser: client(reqwest::redirect::Policy::default()),
        still: client(reqwest::redirect::Policy::none()),
        listener: Some(listener),
    }
}

/// Answers with the user of the session and their access token.
pub async fn whoami(session: ZitadelAxumUserSession) -> ([(&'static str, String); 1], String) {
    let token = session.access_token().unwrap().reveal().to_owned();
    ([("x-token", token)], session.user_id.to_string())
}

impl App {
    /// Starts the application with the login routes and these routes.
    pub fn serve(&mut self, routes: Router) {
        let listener = self.listener.take().expect("served once");
        let app = routes.route_service("/auth/{*path}", self.auth.routes().unwrap());
        tokio::spawn(async move { axum::serve(listener, app).await });
    }

    /// A page that needs a login.
    pub fn guarded(&self) -> MethodRouter {
        get(whoami).route_layer(self.auth.guards().login().unwrap().into_layer())
    }

    pub async fn get(&self, path: &str) -> reqwest::Response {
        self.browser
            .get(format!("{}{path}", self.url))
            .send()
            .await
            .unwrap()
    }

    /// Follows a login up to the address that leads back to the application.
    pub async fn callback(&self, path: &str) -> url::Url {
        let to_server = self
            .still
            .get(format!("{}{path}", self.url))
            .send()
            .await
            .unwrap();
        let at_server = self
            .still
            .get(location(&to_server))
            .header(reqwest::header::ACCEPT, "*/*")
            .send()
            .await
            .unwrap();
        let back = url::Url::parse(&location(&at_server)).unwrap();
        assert_eq!(back.path(), "/auth/callback");
        back
    }

    /// A token of a job of the mock server.
    pub async fn service_token(&self) -> ZitadelAccessToken {
        self.auth
            .service_tokens(Vec::new(), vec![API.parse().unwrap()])
            .token()
            .await
            .unwrap()
    }
}

pub fn location(response: &reqwest::Response) -> String {
    response.headers()["location"].to_str().unwrap().to_owned()
}

/// A new key of the application.
pub fn signer() -> ZitadelPemSigner {
    zitadel_auth::testkit::ec_signer()
}

/// A transport that cannot reach the server.
pub struct Broken;

#[async_trait::async_trait]
impl zitadel_auth::port::ZitadelHttpClient for Broken {
    async fn send(
        &self,
        _: http::Request<bytes::Bytes>,
    ) -> Result<http::Response<bytes::Bytes>, zitadel_auth::failure::ZitadelAuthError> {
        Err(zitadel_auth::failure::ZitadelAuthError::server_unavailable(
            std::io::Error::other("no route"),
        ))
    }
}

/// The application that cannot reach the server.
pub async fn cut_off() -> App {
    app_with("zitadel", |builder| builder.http_client(Broken)).await
}
