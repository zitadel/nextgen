use super::*;
use crate::auth::{ZitadelAuth, ZitadelAuthBuilder};
use crate::authorize::{
    ZitadelAssurance, ZitadelAuthorizeAnswer, ZitadelAuthorizeRequest, ZitadelAuthorizeStep,
};
use crate::config::{ZitadelAuthConfig, ZitadelLifetime};
use crate::credential::ZitadelSecret;
use crate::port::ZitadelHttpClient;
use crate::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock};
use std::sync::Mutex;

const PAYROLL: &str = "https://payroll.example.com";
const CALENDAR: &str = "https://calendar.example.com";

/// Keeps the last form that was sent to the server.
#[derive(Clone)]
struct Recording {
    issuer: ZitadelFakeIssuer,
    last: Arc<Mutex<Vec<(String, String)>>>,
}

#[async_trait]
impl ZitadelHttpClient for Recording {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        if request.method() == http::Method::POST {
            *self.last.lock().unwrap() = url::form_urlencoded::parse(request.body())
                .into_owned()
                .collect();
        }
        self.issuer.send(request).await
    }
}

struct App {
    auth: ZitadelAuth,
    server: Recording,
}

fn config(scopes: &[&str]) -> ZitadelAuthConfig {
    let web = ZitadelWebLogin::new(
        "https://app.test/auth/callback",
        [ZitadelSecret::new("s".repeat(32))],
        ZitadelLifetime::idle(Duration::from_secs(3600)),
    )
    .unwrap();
    ZitadelAuthConfig::new(
        ZitadelFakeIssuer::ISSUER.parse().unwrap(),
        "client".parse().unwrap(),
    )
    .web_login(web)
    .scopes(scopes.iter().map(|s| ZitadelScope::new(*s)))
}

fn app_with(scopes: &[&str], change: impl FnOnce(ZitadelAuthBuilder) -> ZitadelAuthBuilder) -> App {
    let clock = ZitadelFixedClock::at(1_700_000_000);
    let server = Recording {
        issuer: ZitadelFakeIssuer::new(clock.clone()),
        last: Arc::default(),
    };
    server
        .issuer
        .sign_in(ZitadelFakeUser::new("ada").team("acme"));
    let builder = ZitadelAuth::builder(config(scopes))
        .dialect(crate::dialect::ZitadelV4Dialect)
        .http_client(server.clone())
        .clock(clock);
    let auth = change(builder).build().unwrap();
    App { auth, server }
}

fn app() -> App {
    app_with(&[], |builder| builder)
}

impl App {
    async fn start(&self, options: ZitadelLoginStartOptions) -> ZitadelRedirect {
        self.auth.login().start(options).await.unwrap()
    }

    /// The return from the login page, with the cookies of the redirect.
    fn browse(&self, redirect: &ZitadelRedirect) -> http::Request<String> {
        let query = self.server.issuer.authorize(&redirect.location.to_string());
        callback(&query, &redirect.cookies)
    }

    async fn finish(&self, redirect: &ZitadelRedirect) -> Result<ZitadelLoginResult> {
        self.auth.login().finish(self.browse(redirect)).await
    }
}

fn cookie_header(cookies: &[HeaderValue]) -> String {
    cookies
        .iter()
        .map(|c| c.to_str().unwrap().split(';').next().unwrap())
        .collect::<Vec<_>>()
        .join("; ")
}

fn callback(query: &str, cookies: &[HeaderValue]) -> http::Request<String> {
    http::Request::get(format!("https://app.test/auth/callback?{query}"))
        .header(http::header::COOKIE, cookie_header(cookies))
        .body(String::new())
        .unwrap()
}

fn code<T>(result: Result<T>) -> &'static str {
    match result {
        Ok(_) => "ok",
        Err(error) => error.code().as_str(),
    }
}

fn asked(redirect: &ZitadelRedirect, name: &str) -> String {
    let url = Url::parse(&redirect.location.to_string()).unwrap();
    let found = url.query_pairs().find(|(n, _)| n == name);
    found.map_or_else(String::new, |(_, v)| v.into_owned())
}

mod login {
    use super::*;

    async fn logged_in() -> ZitadelLoginResult {
        let app = app();
        let options = ZitadelLoginStartOptions::new()
            .return_to("/orders")
            .scopes([ZitadelScope::new("orders:read")]);
        let redirect = app.start(options).await;
        app.finish(&redirect).await.unwrap()
    }

    #[tokio::test]
    async fn the_server_is_asked_for_a_code_with_pkce() {
        let redirect = app().start(ZitadelLoginStartOptions::new()).await;

        assert_eq!(asked(&redirect, "response_type"), "code");
        assert_eq!(asked(&redirect, "code_challenge_method"), "S256");
    }

    #[tokio::test]
    async fn the_callback_makes_a_session() {
        let result = logged_in().await;

        assert_eq!(result.return_to.to_string(), "/orders");
        let session = result.session;
        assert_eq!(session.user_id.as_str(), "ada");
        assert_eq!(session.team.unwrap().as_str(), "acme");
        assert_eq!(session.server_session_id.unwrap().as_str(), "sid-ada");
        assert_eq!(session.claims.string("nonce"), None);
        assert!(session.tokens.refresh_token.is_some());
    }

    /// The server names no scope in its answer, so the asked ones are granted.
    #[tokio::test]
    async fn the_asked_scopes_are_granted() {
        let scopes = logged_in().await.session.tokens.scopes;

        assert!(scopes.contains(&ZitadelScope::new("orders:read")));
    }

    async fn own_scopes(configured: &[&str]) -> Vec<String> {
        let app = app_with(configured, |builder| builder);
        let redirect = app.start(ZitadelLoginStartOptions::new()).await;
        asked(&redirect, "scope")
            .split(' ')
            .filter(|s| !s.starts_with("urn:zitadel:"))
            .map(str::to_owned)
            .collect()
    }

    #[tokio::test]
    async fn offline_access_is_asked_by_default() {
        assert_eq!(own_scopes(&[]).await, ["openid", "offline_access"]);
    }

    #[tokio::test]
    async fn configured_scopes_replace_offline_access() {
        assert_eq!(own_scopes(&["email"]).await, ["openid", "email"]);
    }
}

mod finish_refusals {
    use super::*;

    #[tokio::test]
    async fn another_team() {
        let app = app();
        let options = ZitadelLoginStartOptions::new().team("other".parse().unwrap());
        let redirect = app.start(options).await;

        let result = app.finish(&redirect).await;

        assert_eq!(code(result), "login_refused");
    }

    struct Started {
        app: App,
        redirect: ZitadelRedirect,
        query: String,
    }

    async fn started() -> Started {
        let app = app();
        let redirect = app.start(ZitadelLoginStartOptions::new()).await;
        let query = app.server.issuer.authorize(&redirect.location.to_string());
        Started {
            app,
            redirect,
            query,
        }
    }

    impl Started {
        /// The result of a callback with this query and the cookies of the login.
        async fn finish(&self, query: &str) -> &'static str {
            let request = callback(query, &self.redirect.cookies);
            code(self.app.auth.login().finish(request).await)
        }

        fn changed(&self, name: &str, value: &str) -> String {
            let mut pairs: Vec<(String, String)> =
                url::form_urlencoded::parse(self.query.as_bytes())
                    .into_owned()
                    .collect();
            pairs.retain(|(n, _)| n != name);
            pairs.push((name.into(), value.into()));
            url::form_urlencoded::Serializer::new(String::new())
                .extend_pairs(pairs)
                .finish()
        }
    }

    #[tokio::test]
    async fn another_state() {
        let started = started().await;
        let query = started.changed("state", "x");
        assert_eq!(started.finish(&query).await, "callback_invalid");
    }

    #[tokio::test]
    async fn another_issuer() {
        let started = started().await;
        let query = started.changed("iss", "https://evil");
        assert_eq!(started.finish(&query).await, "issuer_mismatch");
    }

    #[tokio::test]
    async fn a_refusal_of_the_server() {
        let started = started().await;
        let query = started.changed("error", "access_denied");
        assert_eq!(started.finish(&query).await, "login_refused");
    }

    #[tokio::test]
    async fn no_cookie() {
        let started = started().await;
        let request = callback(&started.query, &[]);
        let result = started.app.auth.login().finish(request).await;
        assert_eq!(code(result), "callback_invalid");
    }

    #[tokio::test]
    async fn a_callback_works_once() {
        let started = started().await;
        assert_eq!(started.finish(&started.query).await, "ok");
        assert_eq!(started.finish(&started.query).await, "callback_invalid");
    }

    /// A refused code must not stay in the cache for the life of the attempt.
    #[tokio::test]
    async fn a_refused_code_exchange_releases_the_attempt_after_a_second() {
        let clock = ZitadelFixedClock::at(1_700_000_000);
        let server = Recording {
            issuer: ZitadelFakeIssuer::new(clock.clone()),
            last: Arc::default(),
        };
        server.issuer.sign_in(ZitadelFakeUser::new("ada"));
        let auth = ZitadelAuth::builder(config(&[]))
            .http_client(server.clone())
            .clock(clock.clone())
            .build()
            .unwrap();
        let app = App { auth, server };
        let redirect = app.start(ZitadelLoginStartOptions::new()).await;
        let good = app.server.issuer.authorize(&redirect.location.to_string());
        let bad: String = url::form_urlencoded::Serializer::new(String::new())
            .extend_pairs(url::form_urlencoded::parse(good.as_bytes()).map(|(n, v)| {
                if n == "code" {
                    (n, "bad".into())
                } else {
                    (n, v)
                }
            }))
            .finish();
        let finish = async |query: &str| {
            let request = callback(query, &redirect.cookies);
            code(app.auth.login().finish(request).await)
        };

        assert_eq!(finish(&bad).await, "server_refused");
        clock.advance(Duration::from_secs(2));

        assert_eq!(finish(&good).await, "ok");
    }

    #[tokio::test]
    async fn hook_fails() {
        let app = app_with(&[], |builder| builder.login_hook(Failing));
        let redirect = app.start(ZitadelLoginStartOptions::new()).await;

        let result = app.finish(&redirect).await;

        assert_eq!(code(result), "login_refused");
    }

    #[tokio::test]
    async fn hook_changes_the_user() {
        let app = app_with(&[], |builder| builder.login_hook(Impersonating));
        let redirect = app.start(ZitadelLoginStartOptions::new()).await;

        let result = app.finish(&redirect).await;

        assert_eq!(code(result), "config_invalid");
    }
}

struct Refusing;

#[async_trait]
impl ZitadelLoginHook for Refusing {
    async fn after_login(&self, _: ZitadelUserSession) -> Result<ZitadelUserSession> {
        Err(ZitadelAuthError::login_refused("no"))
    }
}

#[tokio::test]
async fn an_azp_that_is_not_a_string_is_refused() {
    let app = app();
    let mut user = ZitadelFakeUser::new("ada");
    user.claims
        .insert("azp".into(), serde_json::json!(["other"]));
    app.server.issuer.sign_in(user);
    let redirect = app.start(ZitadelLoginStartOptions::new()).await;

    let result = app.finish(&redirect).await;

    assert_eq!(code(result), "token_invalid");
}

#[tokio::test]
async fn hook_refuses() {
    let app = app_with(&[], |builder| builder.login_hook(Refusing));
    let redirect = app.start(ZitadelLoginStartOptions::new()).await;

    let result = app.finish(&redirect).await;

    assert_eq!(code(result), "login_refused");
}

struct Failing;

#[async_trait]
impl ZitadelLoginHook for Failing {
    async fn after_login(&self, _: ZitadelUserSession) -> Result<ZitadelUserSession> {
        Err(ZitadelAuthError::unavailable())
    }
}

struct Impersonating;

#[async_trait]
impl ZitadelLoginHook for Impersonating {
    async fn after_login(&self, mut session: ZitadelUserSession) -> Result<ZitadelUserSession> {
        session.user_id = "eve".parse()?;
        Ok(session)
    }
}

#[tokio::test]
async fn assurance_refused() {
    let app = app();
    let mut assurance = ZitadelAssurance::new();
    assurance.mfa = true;
    let options = ZitadelLoginStartOptions::new().assurance(assurance);
    let redirect = app.start(options).await;

    let result = app.finish(&redirect).await;

    assert_eq!(code(result), "assurance_required");
}

struct Replacing;

#[async_trait]
impl ZitadelAuthorizeStep for Replacing {
    async fn prepare(&self, request: ZitadelAuthorizeRequest) -> Result<ZitadelAuthorizeRequest> {
        request.parameter("state", "mine")
    }

    async fn accept(&self, answer: ZitadelAuthorizeAnswer) -> Result<ZitadelAuthorizeAnswer> {
        Ok(answer)
    }
}

struct Adding;

#[async_trait]
impl ZitadelAuthorizeStep for Adding {
    async fn prepare(&self, request: ZitadelAuthorizeRequest) -> Result<ZitadelAuthorizeRequest> {
        request.parameter("request", "mine")
    }

    async fn accept(&self, answer: ZitadelAuthorizeAnswer) -> Result<ZitadelAuthorizeAnswer> {
        Ok(answer)
    }
}

#[tokio::test]
async fn own_step_cannot_replace_security_values() {
    let adding = app_with(&[], |builder| builder.authorize_step(Adding));
    let added = adding
        .auth
        .login()
        .start(ZitadelLoginStartOptions::new())
        .await;
    assert_eq!(code(added), "config_invalid");

    let app = app_with(&[], |builder| builder.authorize_step(Replacing));

    let result = app
        .auth
        .login()
        .start(ZitadelLoginStartOptions::new())
        .await;

    assert_eq!(code(result), "config_invalid");
}

#[tokio::test]
async fn second_tab_stays_valid() {
    let app = app();
    let first = app.start(ZitadelLoginStartOptions::new()).await;
    let request = callback("", &first.cookies).into_parts().0;
    let second = app
        .auth
        .login()
        .start_for(&request, ZitadelLoginStartOptions::new())
        .await
        .unwrap();

    let first = ZitadelRedirect {
        cookies: second.cookies,
        ..first
    };

    assert_eq!(code(app.finish(&first).await), "ok");
}

mod loopback {
    use super::*;

    use tokio::io::{AsyncReadExt, AsyncWriteExt};

    #[tokio::test]
    async fn the_browser_returns_to_this_computer() {
        let app = app();
        let issuer = app.server.issuer.clone();
        let loopback = ZitadelLoopbackLogin::new(app.auth.login());

        let tokens = loopback
            .login(move |location| {
                let url = Url::parse(location)?;
                let (_, back) = url
                    .query_pairs()
                    .find(|(n, _)| n == "redirect_uri")
                    .ok_or("no redirect_uri")?;
                let back = Url::parse(&back)?;
                let address = format!("127.0.0.1:{}", back.port().ok_or("no port")?);
                let query = issuer.authorize(location);
                tokio::spawn(async move {
                    let mut forged = tokio::net::TcpStream::connect(&address).await.unwrap();
                    let other = b"GET /callback?state=other HTTP/1.1\r\nHost: x\r\n\r\n";
                    forged.write_all(other).await.unwrap();
                    let mut ignored = Vec::new();
                    let _ = forged.read_to_end(&mut ignored).await;
                    assert!(ignored.starts_with(b"HTTP/1.1 404"));
                    let mut stream = tokio::net::TcpStream::connect(&address).await.unwrap();
                    let head = format!("GET /callback?{query} HTTP/1.1\r\nHost: x\r\n\r\n");
                    stream.write_all(head.as_bytes()).await.unwrap();
                    let mut answer = Vec::new();
                    let _ = stream.read_to_end(&mut answer).await;
                });
                Ok(())
            })
            .timeout(Duration::from_secs(10))
            .await
            .unwrap();

        assert_ne!(tokens.access_token.reveal(), "");
    }

    #[tokio::test]
    async fn a_browser_that_does_not_return_times_out() {
        let app = app();

        let silent = ZitadelLoopbackLogin::new(app.auth.login())
            .login(|_| Ok(()))
            .timeout(Duration::from_millis(10))
            .await;

        assert_eq!(code(silent), "try_again");
    }
}

mod the_session_keeps_the_resources_of_the_login {
    use super::*;

    async fn logged_in() -> (App, ZitadelLoginResult) {
        let app = app();
        let payroll: ZitadelResourceUrl = PAYROLL.parse().unwrap();
        let options = ZitadelLoginStartOptions::new()
            .resources([payroll.clone(), CALENDAR.parse().unwrap()])
            .project(payroll, "287456".parse().unwrap());
        let redirect = app.start(options).await;
        let result = app.finish(&redirect).await.unwrap();
        (app, result)
    }

    #[tokio::test]
    async fn the_code_exchange_names_each_resource() {
        let (app, _) = logged_in().await;

        let sent: Vec<_> = app
            .server
            .last
            .lock()
            .unwrap()
            .iter()
            .filter(|(name, _)| name == "resource")
            .map(|(_, value)| value.clone())
            .collect();

        assert_eq!(sent, [PAYROLL, CALENDAR]);
    }

    #[tokio::test]
    async fn each_resource_has_an_entry_without_a_token() {
        let (_, result) = logged_in().await;

        let payroll: ZitadelResourceUrl = PAYROLL.parse().unwrap();
        let held = &result.session.resources[&payroll];
        assert_eq!(held.access_token.reveal(), "");
        assert_eq!(held.project.as_ref().unwrap().as_str(), "287456");
    }
}

mod without_a_client_id {
    use super::*;

    fn app() -> ZitadelAuth {
        let clock = ZitadelFixedClock::at(1_700_000_000);
        let server = Recording {
            issuer: ZitadelFakeIssuer::new(clock.clone()),
            last: Arc::default(),
        };
        let config = ZitadelAuthConfig::new(
            ZitadelFakeIssuer::ISSUER.parse().unwrap(),
            ZitadelClientId::new(""),
        );
        ZitadelAuth::builder(config)
            .dialect(crate::dialect::ZitadelV4Dialect)
            .http_client(server)
            .clock(clock)
            .build()
            .unwrap()
    }

    #[tokio::test]
    async fn a_login_names_the_client_id() {
        let auth = app();
        let started = auth.login().start(ZitadelLoginStartOptions::new()).await;
        assert_eq!(code(started), "config_invalid");
    }

    #[tokio::test]
    async fn a_callback_names_the_client_id() {
        let auth = app();
        let request = http::Request::get("https://app.test/auth/callback?code=x")
            .body(String::new())
            .unwrap();
        let finished = auth.login().finish(request).await;
        assert_eq!(code(finished), "config_invalid");
    }
}

mod node_parity {
    use super::*;

    struct NamedParameter(&'static str);

    #[async_trait]
    impl ZitadelAuthorizeStep for NamedParameter {
        async fn prepare(
            &self,
            request: ZitadelAuthorizeRequest,
        ) -> Result<ZitadelAuthorizeRequest> {
            request.parameter(self.0, "mine")
        }

        async fn accept(&self, answer: ZitadelAuthorizeAnswer) -> Result<ZitadelAuthorizeAnswer> {
            Ok(answer)
        }
    }

    async fn own_scopes_of(configured: &[&str]) -> Vec<String> {
        let app = app_with(configured, |builder| builder);
        let redirect = app.start(ZitadelLoginStartOptions::new()).await;
        asked(&redirect, "scope")
            .split(' ')
            .filter(|s| !s.starts_with("urn:"))
            .map(str::to_owned)
            .collect()
    }

    #[tokio::test]
    async fn the_login_page_gets_state_nonce_scopes_and_hints() {
        let app = app();
        let options = ZitadelLoginStartOptions::new()
            .team("t1".parse().unwrap())
            .login_hint("a@b.c".to_string())
            .prompt(ZitadelPrompt::Login);

        let redirect = app.start(options).await;

        let scope = asked(&redirect, "scope");
        assert!(scope.contains("openid offline_access"));
        assert!(scope.contains("urn:zitadel:iam:org:id:t1"));
        assert_eq!(asked(&redirect, "login_hint"), "a@b.c");
        assert_eq!(asked(&redirect, "prompt"), "login");
        assert_ne!(asked(&redirect, "state"), "");
        assert_ne!(asked(&redirect, "nonce"), "");
        let cookie = redirect.cookies[0].to_str().unwrap();
        assert!(cookie.starts_with(&format!("{}=", crate::login::ATTEMPT_COOKIE)));
        assert!(!cookie.contains(&asked(&redirect, "state")));
    }

    #[tokio::test]
    async fn offline_access_is_kept_when_it_is_configured() {
        assert_eq!(
            own_scopes_of(&["offline_access"]).await,
            ["openid", "offline_access"]
        );
    }

    #[tokio::test]
    async fn offline_access_is_kept_when_the_list_is_empty() {
        assert_eq!(own_scopes_of(&[]).await, ["openid", "offline_access"]);
    }

    #[tokio::test]
    async fn the_callback_sends_the_verifier_and_sets_the_session_cookie() {
        let app = app();
        let redirect = app
            .start(ZitadelLoginStartOptions::new().return_to("/orders"))
            .await;

        let result = app.finish(&redirect).await.unwrap();

        let sent = app.server.last.lock().unwrap().clone();
        assert!(
            sent.iter()
                .any(|(name, value)| name == "code_verifier" && !value.is_empty())
        );
        assert!(result.cookies.iter().any(|c| {
            c.to_str()
                .unwrap()
                .starts_with(&format!("{}=", crate::session::SESSION_COOKIE))
        }));
    }

    #[tokio::test]
    async fn a_callback_without_a_code_is_refused_without_a_token_request() {
        let app = app();
        let redirect = app.start(ZitadelLoginStartOptions::new()).await;
        let query = app.server.issuer.authorize(&redirect.location.to_string());
        let pairs: Vec<(String, String)> = url::form_urlencoded::parse(query.as_bytes())
            .into_owned()
            .filter(|(name, _)| name != "code")
            .collect();
        let query = url::form_urlencoded::Serializer::new(String::new())
            .extend_pairs(pairs)
            .finish();

        let result = app
            .auth
            .login()
            .finish(callback(&query, &redirect.cookies))
            .await;

        assert_eq!(code(result), "callback_invalid");
        assert!(app.server.last.lock().unwrap().is_empty());
    }

    #[tokio::test]
    async fn an_attempt_older_than_ten_minutes_is_refused() {
        let clock = ZitadelFixedClock::at(1_700_000_000);
        let server = Recording {
            issuer: ZitadelFakeIssuer::new(clock.clone()),
            last: Arc::default(),
        };
        server.issuer.sign_in(ZitadelFakeUser::new("ada"));
        let auth = ZitadelAuth::builder(config(&[]))
            .http_client(server.clone())
            .clock(clock.clone())
            .build()
            .unwrap();
        let app = App { auth, server };
        let redirect = app.start(ZitadelLoginStartOptions::new()).await;

        clock.advance(Duration::from_secs(601));

        assert_eq!(code(app.finish(&redirect).await), "callback_invalid");
    }

    #[tokio::test]
    async fn a_refusal_of_a_hook_keeps_its_cause() {
        let app = app_with(&[], |builder| builder.login_hook(Refusing));
        let redirect = app.start(ZitadelLoginStartOptions::new()).await;

        let error = app.finish(&redirect).await.err().unwrap();

        assert_eq!(
            error.to_string(),
            ZitadelAuthError::login_refused("no").to_string()
        );
    }

    #[tokio::test]
    async fn a_step_cannot_set_or_append_the_scope() {
        let app = app_with(&[], |builder| {
            builder.authorize_step(NamedParameter("scope"))
        });

        let result = app
            .auth
            .login()
            .start(ZitadelLoginStartOptions::new())
            .await;

        assert_eq!(code(result), "config_invalid");
    }

    #[tokio::test]
    async fn an_azp_of_another_client_is_refused() {
        let app = app();
        let mut user = ZitadelFakeUser::new("ada");
        user.claims.insert("azp".into(), serde_json::json!("other"));
        app.server.issuer.sign_in(user);
        let redirect = app.start(ZitadelLoginStartOptions::new()).await;

        assert_eq!(code(app.finish(&redirect).await), "token_invalid");
    }

    #[tokio::test]
    async fn an_azp_of_the_own_client_passes() {
        let app = app();
        let mut user = ZitadelFakeUser::new("ada");
        user.claims
            .insert("azp".into(), serde_json::json!("client"));
        app.server.issuer.sign_in(user);
        let redirect = app.start(ZitadelLoginStartOptions::new()).await;

        assert_eq!(code(app.finish(&redirect).await), "ok");
    }

    #[tokio::test]
    async fn the_scope_asks_for_the_audience_of_the_project_of_a_resource() {
        let app = app();
        let payroll: ZitadelResourceUrl = PAYROLL.parse().unwrap();
        let options = ZitadelLoginStartOptions::new()
            .resource(payroll.clone())
            .project(payroll, "287".parse().unwrap());

        let redirect = app.start(options).await;

        assert!(asked(&redirect, "scope").contains("project:id:287:aud"));
    }

    #[tokio::test]
    async fn a_project_of_a_resource_that_is_not_asked_is_refused() {
        let app = app();
        let payroll: ZitadelResourceUrl = PAYROLL.parse().unwrap();
        let options = ZitadelLoginStartOptions::new().project(payroll, "287".parse().unwrap());

        let result = app.auth.login().start(options).await;

        assert_eq!(code(result), "config_invalid");
    }

    #[tokio::test]
    async fn a_browser_that_cannot_be_opened_is_a_refused_login() {
        let app = app();

        let refused = ZitadelLoopbackLogin::new(app.auth.login())
            .login(|_| Err("no browser".into()))
            .await;

        assert_eq!(code(refused), "login_refused");
    }
}
