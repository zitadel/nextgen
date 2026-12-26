//! The mock login server and a browser for it.

use std::ffi::OsString;

use bytes::Bytes;
use testcontainers::core::{IntoContainerPort, WaitFor, wait::HttpWaitStrategy};
use testcontainers::runners::AsyncRunner;
use testcontainers::{ContainerAsync, GenericImage, ImageExt};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::port::ZitadelHttpClient;

const IMAGE: &str = "ghcr.io/zitadel/mock-oauth2-server";
const TAG: &str = "8.1.0-zitadel.5";

pub const REDIRECT_URL: &str = "http://localhost:3000/auth/callback";
pub const API: &str = "https://orders.example.com";

pub struct Server {
    _container: ContainerAsync<GenericImage>,
    pub issuer: String,
}

/// A server whose tokens belong to `ada`, an admin of the team `acme`.
pub async fn server() -> Server {
    let config = serde_json::json!({
        "interactiveLogin": false,
        "rotateRefreshToken": true,
        "tokenCallbacks": [{
            "issuerId": "zitadel",
            "tokenExpiry": 3600,
            "requestMappings": [{
                "requestParam": "grant_type",
                "match": "*",
                "typeHeader": "JWT",
                "claims": {
                    "sub": "ada",
                    "aud": [API, "test-client"],
                    "urn:zitadel:iam:user:resourceowner:id": "acme",
                    "urn:zitadel:iam:org:project:roles": {"admin": {"acme": "acme.example.com"}}
                }
            }]
        }]
    });
    let container = GenericImage::new(IMAGE, TAG)
        .with_exposed_port(8080.tcp())
        .with_wait_for(WaitFor::http(
            HttpWaitStrategy::new("/zitadel/.well-known/openid-configuration")
                .with_port(8080.tcp())
                .with_expected_status_code(200_u16),
        ))
        .with_env_var("JSON_CONFIG", config.to_string())
        .start()
        .await
        .expect("Docker runs the mock server");
    let port = container.get_host_port_ipv4(8080.tcp()).await.unwrap();
    Server {
        _container: container,
        issuer: format!("http://localhost:{port}/zitadel"),
    }
}

impl Server {
    /// The application with web login.
    pub fn auth(&self) -> ZitadelAuth {
        ZitadelAuth::builder(self.config()).build().unwrap()
    }

    /// The application with another transport.
    pub fn auth_with_transport(&self, transport: impl ZitadelHttpClient + 'static) -> ZitadelAuth {
        ZitadelAuth::builder(self.config())
            .http_client(transport)
            .build()
            .unwrap()
    }

    fn config(&self) -> ZitadelAuthConfig {
        let variables = [
            ("ZITADEL_ISSUER", self.issuer.as_str()),
            ("ZITADEL_CLIENT_ID", "test-client"),
            ("ZITADEL_CLIENT_SECRET", "test-secret"),
            ("ZITADEL_REDIRECT_URL", REDIRECT_URL),
            ("ZITADEL_SECRET", "0123456789abcdef0123456789abcdef"),
            ("ZITADEL_SESSION_IDLE", "600"),
            ("ZITADEL_SESSION_MAX", "3600"),
        ]
        .map(|(k, v)| (OsString::from(k), OsString::from(v)));
        ZitadelAuthConfig::from_env(variables).unwrap()
    }
}

/// Follows the redirect to the login page, as a browser does, and returns the answer.
pub async fn sign_in(login_page: &str) -> url::Url {
    let client = reqwest::Client::builder()
        .redirect(reqwest::redirect::Policy::none())
        .build()
        .unwrap();
    let response = client.get(login_page).send().await.unwrap();
    let location = response.headers()["location"].to_str().unwrap();
    url::Url::parse(location).unwrap()
}

/// The `Cookie` header that a browser sends after these `Set-Cookie` headers.
pub fn cookie_header(cookies: &[http::HeaderValue]) -> String {
    cookies
        .iter()
        .filter_map(|c| c.to_str().ok()?.split(';').next())
        .filter(|pair| !pair.ends_with('='))
        .collect::<Vec<_>>()
        .join("; ")
}

pub fn get(uri: &str, cookie: &str) -> http::Request<String> {
    let mut request = http::Request::get(uri);
    if !cookie.is_empty() {
        request = request.header(http::header::COOKIE, cookie);
    }
    request.body(String::new()).unwrap()
}

/// A request body of bytes.
pub fn body(request: http::Request<String>) -> http::Request<http_body_util::Full<Bytes>> {
    request.map(|b| http_body_util::Full::new(Bytes::from(b)))
}
