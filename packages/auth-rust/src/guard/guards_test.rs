use super::super::guard::ZitadelGuardExt as _;
use super::*;
use crate::credential::ZitadelAccessToken;
use crate::dialect::{ZitadelV4Dialect, ZitadelV5Dialect};
use crate::identifier::{ZitadelAudience, ZitadelResourceUrl};
use crate::identifier::{ZitadelRole, ZitadelScope};
use crate::middleware::tests::App;
use crate::permission::{ZitadelAction, ZitadelAnswer, ZitadelDecider, ZitadelObjectRef};
use crate::port::ZitadelMemoryCache;
use crate::port::{ZitadelBody, ZitadelSystemClock};
use crate::proof::{
    ZitadelDPoPChecker, ZitadelDPoPSender, ZitadelProofChecker, ZitadelProofSender as _,
    ZitadelReplayGuard,
};
use crate::testkit::ZitadelFakeUser;
use crate::testkit::ec_signer;
use bytes::Bytes;
use http::Method;
use serde_json::{Value, json};
use std::convert::Infallible;
use std::fmt::{Debug, Write as _};
use std::sync::Mutex;
use std::task::{Context, Poll};
use std::time::Duration;
use tower_layer::Layer as _;
use tower_service::Service;
use tracing::field::{Field, Visit};
use tracing::span::{Attributes, Id, Record};
use tracing::{Event, Metadata, Subscriber};

fn dialect() -> Arc<dyn ZitadelDialect> {
    Arc::new(ZitadelV4Dialect)
}

fn request(user: Option<&ZitadelFakeUser>) -> ZitadelGuardRequest {
    let parts = match user {
        Some(user) => user.request(Method::GET, "/admin").into_parts().0,
        None => http::Request::new(()).into_parts().0,
    };
    ZitadelGuardRequest::new(parts)
}

fn status(result: &ZitadelGuardResult) -> u16 {
    match result {
        ZitadelGuardResult::Proceed(_) => 200,
        ZitadelGuardResult::Redirect(_) => 302,
        ZitadelGuardResult::Refuse(refuse) => refuse.status.as_u16(),
    }
}

fn code<T>(result: Result<T>) -> Option<&'static str> {
    result.err().map(|e| e.code().as_str())
}

struct Allow(bool);

/// Allows only a question about this object.
struct About(ZitadelObjectRef);

#[async_trait]
impl ZitadelDecider for About {
    async fn decide(&self, questions: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
        Ok(questions
            .iter()
            .map(|q| ZitadelAnswer::new(q.object.as_ref() == Some(&self.0), "test"))
            .collect())
    }
}

#[async_trait]
impl ZitadelDecider for Allow {
    async fn decide(&self, questions: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
        Ok(questions
            .iter()
            .map(|_| ZitadelAnswer::new(self.0, "test"))
            .collect())
    }
}

struct Broken(bool);

#[async_trait]
impl ZitadelDecider for Broken {
    async fn decide(&self, _: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
        Err(if self.0 {
            ZitadelAuthError::unavailable()
        } else {
            ZitadelAuthError::config_invalid("decider")
        })
    }
}

fn permission(
    subject: impl Into<ZitadelSubject>,
    decider: Option<Arc<dyn ZitadelDecider>>,
) -> Result<ZitadelPermissionGuard> {
    let deciders = Deciders { actions: decider };
    ZitadelPermissionGuard::new(subject.into(), deciders, dialect())
}

fn role(name: &str) -> ZitadelPermissionGuard {
    permission(ZitadelRole::new(name), None).unwrap()
}

fn assured(assurance: ZitadelAssurance) -> ZitadelAssuranceGuard {
    ZitadelAssuranceGuard::new(
        assurance,
        vec!["mfa".into()],
        Arc::new(ZitadelSystemClock),
        dialect(),
    )
}

fn a_scope(name: &str) -> ZitadelScope {
    ZitadelScope::try_from(name.to_owned()).unwrap()
}

fn edit() -> ZitadelAction {
    ZitadelAction::new("edit")
}

fn order() -> ZitadelObjectRef {
    ZitadelObjectRef::new("order", "1")
}

fn decider(one: impl ZitadelDecider + 'static) -> Arc<dyn ZitadelDecider> {
    Arc::new(one)
}

async fn decided(guard: Result<ZitadelPermissionGuard>, want: u16) {
    let ada = ZitadelFakeUser::new("ada")
        .role("admin", "acme")
        .scope("orders:read")
        .team("acme");
    let result = guard.unwrap().decide(request(Some(&ada))).await;
    assert_eq!(status(&result), want, "{result:?}");
}
mod permission_guard {
    use super::*;

    #[tokio::test]
    async fn answers_the_scope_with() {
        decided(permission(a_scope("orders:read"), None), 200).await;
        decided(permission(a_scope("admin"), None), 403).await;
    }

    #[tokio::test]
    async fn missing_scope() {
        decided(permission(a_scope("admin"), None), 403).await;
    }

    #[tokio::test]
    async fn follows_a_decider_that() {
        decided(permission(edit(), Some(decider(Allow(true)))), 200).await;
        decided(permission(edit(), Some(decider(Allow(false)))), 403).await;
        let guard = permission(edit(), Some(decider(About(order()))));
        decided(guard.and_then(|g| g.object(order())), 200).await;
        decided(permission(edit(), Some(decider(Broken(true)))), 503).await;
        decided(permission(edit(), Some(decider(Broken(false)))), 403).await;
    }

    #[tokio::test]
    async fn action_refused() {
        decided(permission(edit(), Some(decider(Allow(false)))), 403).await;
    }

    #[tokio::test]
    async fn decider_down() {
        decided(permission(edit(), Some(decider(Broken(true)))), 503).await;
    }

    #[tokio::test]
    async fn decider_broken() {
        decided(permission(edit(), Some(decider(Broken(false)))), 403).await;
    }

    #[tokio::test]
    async fn object_reaches_the_decider() {
        let guard = permission(edit(), Some(decider(About(order()))));
        decided(guard.and_then(|g| g.object(order())), 200).await;
    }

    #[test]
    fn refuses_to_build_for_an_action_without_a_decider() {
        let got = permission(edit(), None);
        assert_eq!(code(got), Some("config_invalid"));
    }

    #[test]
    fn object_without_decider() {
        let got = permission(a_scope("a"), None).and_then(|g| g.object(order()));
        assert_eq!(code(got), Some("config_invalid"));
    }
}

// A role belongs to a team. Without an active team, no role counts.
#[tokio::test]
async fn a_role_guard_needs_a_team() {
    let ada = ZitadelFakeUser::new("ada").claim(
        "urn:zitadel:iam:org:project:roles",
        json!({"admin": {"acme": "acme.example.com"}}),
    );
    let result = role("admin").decide(request(Some(&ada))).await;
    assert_eq!(status(&result), 403);
}

fn support(actor: &ZitadelUserId) -> bool {
    actor.as_str() == "support"
}

/// The status for a user for whom `actor` acts.
async fn acting(guard: ZitadelActorGuard, actor: Option<&str>, want: u16) {
    let mut ada = ZitadelFakeUser::new("ada");
    if let Some(actor) = actor {
        ada = ada.claim("act", json!({"sub": actor}));
    }
    let result = guard.decide(request(Some(&ada))).await;
    assert_eq!(status(&result), want);
}

fn nobody() -> ZitadelActorGuard {
    ZitadelActorGuard::new(|_: &ZitadelUserId| false, dialect())
}

fn supporters() -> ZitadelActorGuard {
    ZitadelActorGuard::new(support, dialect())
}
mod actor_guard {
    use super::*;

    #[tokio::test]
    async fn lets_a_caller_that_acts_for_nobody_pass() {
        acting(nobody(), None, 200).await;
    }

    #[tokio::test]
    async fn refuses_a_caller_that_acts_for_another_person() {
        acting(nobody(), Some("support"), 403).await;
        acting(supporters(), Some("support"), 200).await;
    }

    #[tokio::test]
    async fn an_allowed_actor() {
        acting(supporters(), Some("support"), 200).await;
    }

    #[tokio::test]
    async fn refuses_an_actor_that_is_not_allowed() {
        acting(supporters(), Some("eve"), 403).await;
    }

    #[tokio::test]
    async fn each_guard_of_a_pair_has_to_pass() {
        let reject = ZitadelRejectGuard::new(dialect()).into_shared();
        let all = ZitadelAllGuards::new([supporters().into_shared(), reject]).unwrap();
        assert_eq!(status(&all.decide(request(None)).await), 401);
    }
}

#[derive(Clone)]
struct Passed;

impl Service<http::Request<ZitadelBody>> for Passed {
    type Response = http::Response<ZitadelBody>;
    type Error = Infallible;
    type Future = std::future::Ready<std::result::Result<Self::Response, Infallible>>;
    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }
    fn call(&mut self, _: http::Request<ZitadelBody>) -> Self::Future {
        std::future::ready(Ok(http::Response::new(ZitadelBody::empty())))
    }
}

/// Keeps the values that the spans record as one text.
#[derive(Clone, Default)]
struct Recorder(Arc<Mutex<String>>);

struct Text<'a>(&'a mut String);

impl Visit for Text<'_> {
    fn record_debug(&mut self, field: &Field, value: &dyn Debug) {
        let _ = write!(self.0, " {}={value:?}", field.name());
    }
}

impl Subscriber for Recorder {
    fn enabled(&self, _: &Metadata<'_>) -> bool {
        true
    }
    fn new_span(&self, _: &Attributes<'_>) -> Id {
        Id::from_u64(1)
    }
    fn record(&self, _: &Id, values: &Record<'_>) {
        values.record(&mut Text(&mut self.0.lock().unwrap()));
    }
    fn record_follows_from(&self, _: &Id, _: &Id) {}
    fn event(&self, _: &Event<'_>) {}
    fn enter(&self, _: &Id) {}
    fn exit(&self, _: &Id) {}
}

#[tokio::test]
async fn records_the_code_on_the_span_of_the_guard() {
    let recorder = Recorder::default();
    // With two dispatchers, a thread without one cannot turn a span off for this thread.
    let _second = tracing::Dispatch::new(Recorder::default());
    let subscriber = tracing::subscriber::set_default(recorder.clone());
    let mut service = role("owner").into_layer().layer(Passed);
    let request = ZitadelFakeUser::new("ada")
        .request(Method::GET, "/")
        .map(|()| ZitadelBody::empty());
    service.call(request).await.unwrap();
    drop(subscriber);
    let text = recorder.0.lock().unwrap().clone();
    assert!(
        text.contains("zitadel.error.code=\"permission_missing\""),
        "{text}"
    );
}

struct Fixed;

#[async_trait]
impl ZitadelTokenVerifier for Fixed {
    async fn verify(
        &self,
        token: &ZitadelAccessToken,
        _: &ZitadelExpectation,
    ) -> Result<ZitadelPrincipal> {
        let claims = match token.reveal() {
            "user" => json!({"sub": "u", "sid": "s"}),
            "bound" => json!({"sub": "u", "sid": "s", "cnf": {"jkt": "k"}}),
            _ => return Err(ZitadelAuthError::token_invalid("unknown")),
        };
        ZitadelV5Dialect.principal(&serde_json::from_value(claims).unwrap())
    }
}

/// The status of a reject guard that also takes access tokens.
async fn answered(value: &str, uri: &str, want: u16) {
    let expectation = ZitadelExpectation::new(
        "https://issuer.test".parse().unwrap(),
        vec![crate::identifier::ZitadelAudience::new("api")],
    )
    .unwrap();
    let guard = ZitadelRejectGuard::new(dialect()).tokens(Arc::new(Fixed), expectation);
    let (parts, ()) = http::Request::get(uri)
        .header("authorization", value)
        .body(())
        .unwrap()
        .into_parts();
    let result = guard.decide(ZitadelGuardRequest::new(parts)).await;
    assert_eq!(status(&result), want);
}

fn cookies(result: &ZitadelGuardResult) -> usize {
    match result {
        ZitadelGuardResult::Refuse(refuse) => refuse
            .headers
            .get_all(http::header::SET_COOKIE)
            .iter()
            .count(),
        ZitadelGuardResult::Redirect(redirect) => redirect.cookies.len(),
        ZitadelGuardResult::Proceed(proceed) => proceed.cookies.len(),
    }
}

fn browser(app: &App, method: Method) -> ZitadelGuardRequest {
    let cookies: Vec<_> = app.jar.iter().map(|(k, v)| format!("{k}={v}")).collect();
    let (parts, ()) = http::Request::builder()
        .method(method)
        .uri("https://app.test/orders")
        .header(http::header::ACCEPT, "text/html")
        .header(http::header::COOKIE, cookies.join("; "))
        .body(())
        .unwrap()
        .into_parts();
    ZitadelGuardRequest::new(parts)
}

/// A logged in browser whose access token is due for renewal.
async fn due() -> App {
    let mut app = App::new(false);
    app.log_in().await;
    app.clock.advance(Duration::from_secs(3590));
    app
}

async fn without_session(method: Method, want: u16) {
    let app = App::new(false);
    let login = app.auth.guards().login().unwrap();
    let result = login.decide(browser(&app, method)).await;
    assert_eq!(status(&result), want);
}

/// The step up guard answers the due browser, and keeps its renewed cookie.
async fn weak_login(method: Method, want: u16) {
    let app = due().await;
    let assurance = ZitadelAssurance::new().mfa();
    let strong = app.auth.guards().step_up(assurance).unwrap();
    let ask = Asking {
        method,
        accept: Some("text/html"),
        authorization: None,
        signed_in: true,
    };
    let result = strong.decide(request_for(&app, &ask)).await;
    assert_eq!(status(&result), want);
    assert!(cookies(&result) > 0);
}

fn ada() -> ZitadelFakeUser {
    ZitadelFakeUser::new("ada")
        .team("acme")
        .role("admin", "acme")
}

fn login_guard(app: &App) -> Arc<dyn ZitadelGuard> {
    app.auth.guards().login().unwrap()
}

fn admin_of(team: &str) -> ZitadelPermissionGuard {
    role("admin").team(team.parse().unwrap()).unwrap()
}

async fn answers(guard: impl ZitadelGuard, user: Option<ZitadelFakeUser>, want: u16) {
    let result = guard.decide(request(user.as_ref())).await;
    assert_eq!(status(&result), want, "{result:?}");
}

/// The status of the login guard together with the role in this team.
async fn login_and_admin_of(team: &str, want: u16) {
    let app = App::new(false);
    let both = [login_guard(&app), admin_of(team).into_shared()];
    let all = ZitadelAllGuards::new(both).unwrap();
    answers(all, Some(ada()), want).await;
}
mod built_in_guards {
    use super::*;

    #[tokio::test]
    async fn lets_a_session_through() {
        answers(login_guard(&App::new(false)), Some(ada()), 200).await;
    }

    #[tokio::test]
    async fn does_not_pass_the_login_of_another_instance_on_the_caller_of_this_one() {
        let mut parts = ada().request(Method::POST, "/admin").into_parts().0;
        parts
            .extensions
            .get_mut::<ZitadelUserSession>()
            .expect("a session")
            .owner = 1;
        let login = login_guard(&App::new(false));
        let result = login.decide(ZitadelGuardRequest::new(parts)).await;
        assert_eq!(status(&result), 401);
    }

    #[tokio::test]
    async fn login_does_not_use_the_cookie_next_to_a_token() {
        let mut app = App::new(false);
        app.log_in().await;
        assert_eq!(
            status(&login_guard(&app).decide(browser(&app, Method::POST)).await),
            200
        );
        let mut posted = browser(&app, Method::POST);
        posted.parts.headers.insert(
            http::header::AUTHORIZATION,
            "Bearer nonsense".parse().unwrap(),
        );
        let result = login_guard(&app).decide(posted).await;
        assert_eq!(status(&result), 401);
    }

    #[tokio::test]
    async fn posts_without_a_session_are_refused() {
        let mut posted = request(None);
        posted.parts.method = Method::POST;
        let result = login_guard(&App::new(false)).decide(posted).await;
        assert_eq!(status(&result), 401);
    }

    #[tokio::test]
    async fn answers_with() {
        let without_team = ZitadelFakeUser::new("ada").claim(
            "urn:zitadel:iam:org:project:roles",
            json!({"admin": {"acme": "acme.example.com"}}),
        );
        answers(admin_of("acme"), Some(ada()), 200).await;
        answers(admin_of("other"), Some(ada()), 403).await;
        answers(role("admin"), Some(ZitadelFakeUser::new("ada")), 403).await;
        answers(role("admin"), Some(without_team), 403).await;
    }

    #[tokio::test]
    async fn looks_at_the_named_team() {
        answers(admin_of("other"), Some(ada()), 403).await;
    }

    #[tokio::test]
    async fn accepts_a_session_on_an_api_route() {
        let app = App::new(false);
        let reject = app.auth.guards().reject().into_shared();
        let result = reject.decide(request(Some(&ada()))).await;
        assert_eq!(status(&result), 200);
    }

    #[tokio::test]
    async fn answers_401_on_an_api_route() {
        let app = App::new(false);
        let reject = app.auth.guards().reject().into_shared();
        let result = reject.decide(request(None)).await;
        assert_eq!(status(&result), 401);
        let ZitadelGuardResult::Refuse(refuse) = result else {
            panic!("{result:?}");
        };
        assert_eq!(refuse.headers["www-authenticate"], "Bearer");
    }

    #[tokio::test]
    async fn passes_a_request_that_every_guard_passes() {
        login_and_admin_of("acme", 200).await;
    }

    #[tokio::test]
    async fn one_of_all_refuses() {
        login_and_admin_of("other", 403).await;
    }

    #[tokio::test]
    async fn step_up() {
        let strong = assured(ZitadelAssurance::new().mfa());
        let ZitadelGuardResult::Refuse(refuse) = strong.decide(request(Some(&ada()))).await else {
            panic!("a weak login passed");
        };
        assert_eq!(refuse.status, 401);
        assert_eq!(
            refuse.headers["www-authenticate"],
            "Bearer error=\"insufficient_user_authentication\", acr_values=\"mfa\""
        );
    }

    #[test]
    fn refuses_an_empty_list() {
        assert_eq!(code(ZitadelAllGuards::new([])), Some("config_invalid"));
    }

    #[test]
    fn an_empty_role() {
        let empty = permission(ZitadelRole::new(""), None);
        assert_eq!(code(empty), Some("config_invalid"));
    }

    #[test]
    fn step_up_to_nothing() {
        let app = App::new(false);
        let guard = app.auth.guards().step_up(ZitadelAssurance::new());
        assert_eq!(code(guard), Some("config_invalid"));
    }

    #[tokio::test]
    async fn a_user_token() {
        answered("Bearer user", "/", 200).await;
    }

    #[tokio::test]
    async fn a_key_bound_token() {
        answered("Bearer bound", "/", 401).await;
    }

    #[tokio::test]
    async fn a_bad_token() {
        answered("Bearer bad", "/", 401).await;
    }

    #[tokio::test]
    async fn a_malformed_header() {
        answered("Bearer a b", "/", 400).await;
    }

    #[tokio::test]
    async fn a_token_in_the_query() {
        answered("Bearer user", "/?access_token=x", 400).await;
    }

    #[tokio::test]
    async fn another_scheme() {
        answered("Basic x", "/", 401).await;
    }

    #[tokio::test]
    async fn a_page_load_goes_to_the_login() {
        without_session(Method::GET, 302).await;
    }

    #[tokio::test]
    async fn a_head_request_goes_to_the_login() {
        without_session(Method::HEAD, 302).await;
    }

    #[tokio::test]
    async fn does_not_send_a_post_to_the_login_page() {
        without_session(Method::POST, 401).await;
        let mut app = App::new(false);
        app.log_in().await;
        let weak = app
            .auth
            .guards()
            .step_up(ZitadelAssurance::new().mfa())
            .unwrap();
        let result = weak.decide(browser(&app, Method::POST)).await;
        assert_eq!(status(&result), 401);
    }

    #[tokio::test]
    async fn a_refused_role_keeps_the_renewed_cookie() {
        let app = due().await;
        let admin = app
            .auth
            .guards()
            .permission(ZitadelRole::new("admin"))
            .unwrap();
        let result = admin.decide(browser(&app, Method::GET)).await;
        assert_eq!(status(&result), 403);
        assert!(cookies(&result) > 0);
    }

    #[tokio::test]
    async fn a_weak_call_keeps_the_renewed_cookie() {
        weak_login(Method::POST, 401).await;
    }

    #[tokio::test]
    async fn a_weak_page_load_goes_to_a_stronger_login() {
        weak_login(Method::GET, 302).await;
    }

    #[tokio::test]
    async fn runs_the_inner_guard_also_with_a_caller_that_a_middleware_found() {
        let app = App::new(false);
        // Without a session the inner login guard must say no, whatever the request holds.
        let mut claimed = request(None);
        claimed.parts.method = Method::POST;
        let claims = serde_json::from_value(json!({"sub": "eve"})).unwrap();
        let eve = ZitadelV4Dialect.principal(&claims).unwrap();
        claimed.parts.extensions.insert(eve);
        let guard = app.auth.guards().actor(|_| true);

        let got = guard.decide(claimed).await;

        assert_eq!(status(&got), 401);
    }

    #[tokio::test]
    async fn a_write_of_a_session_comes_from_the_application() {
        let app = App::new(false);
        let guards = app.auth.guards();
        let login: Arc<dyn ZitadelGuard> = guards.login().unwrap();
        let actor = guards.actor(|_| true).into_shared();
        let reject = guards.reject().into_shared();
        let stacked = ZitadelAllGuards::new([Arc::clone(&login), Arc::clone(&actor)])
            .unwrap()
            .into_shared();
        let bare = ZitadelActorGuard::new(|_| true, dialect()).into_shared();
        for (method, header, want) in [
            (Method::POST, ("sec-fetch-site", "cross-site"), 403),
            (Method::DELETE, ("sec-fetch-site", "same-site"), 403),
            (Method::PUT, ("origin", "https://evil.example"), 403),
            (Method::POST, ("sec-fetch-site", "same-origin"), 200),
            (Method::GET, ("sec-fetch-site", "cross-site"), 200),
            (Method::POST, ("accept", "*/*"), 200),
        ] {
            for (name, guard) in [
                ("login", &login),
                ("actor", &actor),
                ("reject", &reject),
                ("all", &stacked),
                ("no inner guard", &bare),
            ] {
                let got = guard.decide(behind(method.clone(), &[header]).await).await;
                assert_eq!(status(&got), want, "{name} {method} {header:?}");
            }
        }
    }

    type Row = (
        &'static str,
        Option<(&'static str, &'static str)>,
        Method,
        u16,
    );

    #[tokio::test]
    async fn answers_a_session_with() {
        let mut app = App::new(false);
        app.log_in().await;
        let guards = [login_guard(&app), app.auth.guards().reject().into_shared()];
        let rows: [Row; 9] = [
            (
                "a read of another site",
                Some(("sec-fetch-site", "cross-site")),
                Method::GET,
                200,
            ),
            (
                "a write of the own page",
                Some(("sec-fetch-site", "same-origin")),
                Method::POST,
                200,
            ),
            (
                "a write that the user typed",
                Some(("sec-fetch-site", "none")),
                Method::POST,
                200,
            ),
            ("a write without a browser", None, Method::DELETE, 200),
            (
                "a write of the own origin",
                Some(("origin", "https://app.test")),
                Method::PUT,
                200,
            ),
            (
                "a write of a sibling subdomain",
                Some(("sec-fetch-site", "same-site")),
                Method::POST,
                403,
            ),
            (
                "a write of another site",
                Some(("sec-fetch-site", "cross-site")),
                Method::PATCH,
                403,
            ),
            (
                "a write of another origin",
                Some(("origin", "https://evil.example")),
                Method::POST,
                403,
            ),
            (
                "a write of an opaque origin",
                Some(("origin", "null")),
                Method::POST,
                403,
            ),
        ];
        for (name, header, method, want) in rows {
            for guard in &guards {
                let mut request = browser(&app, method.clone());
                if let Some((key, value)) = header {
                    request.parts.headers.insert(key, value.parse().unwrap());
                }
                let result = guard.decide(request).await;
                assert_eq!(status(&result), want, "{name}");
            }
        }
    }

    #[tokio::test]
    async fn a_guard_for_tokens_takes_no_session_of_a_middleware() {
        let got = tokens_of("ada")
            .decide(behind(Method::GET, &[]).await)
            .await;

        assert_eq!(status(&got), 401);
    }

    #[tokio::test]
    async fn refuses_a_guard_that_finds_another_caller() {
        let guards = [
            Arc::new(SessionOf("ada")) as Arc<dyn ZitadelGuard>,
            Arc::new(SessionOf("bob")),
            tokens_of("ada").into_shared(),
            tokens_of("bob").into_shared(),
            Arc::new(SeesOnly("ada")),
            // It answers 403 when the caller that it sees is not the first one.
            ZitadelActorGuard::new(|_| true, dialect()).into_shared(),
        ];
        let all = ZitadelAllGuards::new(guards).unwrap();
        let mut with_token = request(None);
        with_token
            .parts
            .headers
            .insert("authorization", "Bearer at".parse().unwrap());

        assert_eq!(status(&all.decide(with_token).await), 403);
    }

    #[tokio::test]
    async fn an_expired_token_passes_no_guard() {
        let app = App::new(false);
        let token = crate::credential::ZitadelAccessToken::new("at");
        let session = crate::session::ZitadelUserSession::new(
            "s1".parse().unwrap(),
            "ada".parse().unwrap(),
            crate::ZitadelTokenSet::new(token, 1),
            100,
        );
        let guards = app.auth.guards();
        let all: [Arc<dyn ZitadelGuard>; 3] = [
            guards.login().unwrap().into_shared(),
            guards.reject().into_shared(),
            guards.signed_out("/").unwrap().into_shared(),
        ];
        for guard in all {
            let mut request = browser(&app, Method::GET);
            request.parts.extensions.insert(session.clone());
            assert_eq!(status(&guard.decide(request).await), 503);
        }
    }
}

/// A guard that passes with the session of this user, and names no caller.
struct SessionOf(&'static str);

#[async_trait::async_trait]
impl ZitadelGuard for SessionOf {
    async fn decide(&self, _: ZitadelGuardRequest) -> ZitadelGuardResult {
        let tokens =
            crate::ZitadelTokenSet::new(crate::credential::ZitadelAccessToken::new("at"), 0);
        ZitadelGuardResult::Proceed(ZitadelProceed {
            session: Some(crate::session::ZitadelUserSession::new(
                "s1".parse().unwrap(),
                self.0.parse().unwrap(),
                tokens,
                0,
            )),
            ..ZitadelProceed::default()
        })
    }
}

use crate::config::ZitadelSignInOptions;
use crate::session::source_tests::{LIVE, Zitadel};

const HOSTED_COOKIE: &str = "__Host-zitadel_session_abc=tok";

async fn asked(guard: &dyn ZitadelGuard, method: Method, target: &str) -> ZitadelGuardResult {
    let request = http::Request::builder()
        .method(method)
        .uri(target)
        .header("host", "app.test")
        .header("accept", "text/html")
        .header("cookie", HOSTED_COOKIE)
        .body(())
        .unwrap();
    guard
        .decide(ZitadelGuardRequest::new(request.into_parts().0))
        .await
}

/// The status, the `Location` and the cookies of an answer.
async fn answer(
    guard: &dyn ZitadelGuard,
    method: Method,
    target: &str,
) -> (u16, String, Vec<String>) {
    let response = match asked(guard, method, target).await {
        ZitadelGuardResult::Proceed(_) => return (200, String::new(), Vec::new()),
        ZitadelGuardResult::Redirect(redirect) => redirect.found::<ZitadelBody>(),
        ZitadelGuardResult::Refuse(refuse) => refuse.into_response(),
    };
    let headers = response.headers();
    let location = headers
        .get("location")
        .map_or("", |v| v.to_str().unwrap())
        .to_owned();
    let cookies = headers
        .get_all("set-cookie")
        .iter()
        .map(|v| v.to_str().unwrap().to_owned())
        .collect();
    (response.status().as_u16(), location, cookies)
}

fn hosted_guard(status: u16) -> Arc<dyn ZitadelGuard> {
    let zitadel = Zitadel::answering(status, LIVE);
    zitadel.auth().guards().login().unwrap()
}

#[tokio::test]
async fn names_the_caller() {
    let found = asked(hosted_guard(200).as_ref(), Method::GET, "/reports").await;
    let ZitadelGuardResult::Proceed(proceed) = found else {
        panic!("{found:?}");
    };
    assert_eq!(proceed.session.unwrap().user_id.as_str(), "ada");
}

#[tokio::test]
async fn a_hosted_guard_sends_to_the_login_page() {
    let config = Zitadel::answering(401, "{}");
    let auth = config.auth();
    let guard = auth
        .guards()
        .login_with(ZitadelSignInOptions::new().team_id("acme"))
        .unwrap();

    let (status, location, cookies) = answer(&guard, Method::GET, "/reports?tab=open").await;

    assert_eq!(status, 302);
    assert_eq!(location, "/login?next=%2Freports%3Ftab%3Dopen&team_id=acme");
    assert_eq!(cookies.len(), 1);
}

#[tokio::test]
async fn replaces_those_of_the_settings() {
    let auth = Zitadel::answering(401, "{}").auth();
    let guard = auth
        .guards()
        .login_with(ZitadelSignInOptions::new().flow_purpose("reauth"))
        .unwrap();

    let (_, location, _) = answer(&guard, Method::GET, "/a").await;

    assert_eq!(location, "/login?flow_purpose=reauth&next=%2Fa");
}

#[tokio::test]
async fn answers_401() {
    let (status, location, _) = answer(hosted_guard(401).as_ref(), Method::POST, "/a").await;

    assert_eq!((status, location.as_str()), (401, ""));
}

#[tokio::test]
async fn answers_500_instead_of_a_loop() {
    let (status, ..) = answer(hosted_guard(401).as_ref(), Method::GET, "/login/").await;

    assert_eq!(status, 500);
}

#[tokio::test]
async fn keeps_the_cookie() {
    let (status, _, cookies) = answer(hosted_guard(500).as_ref(), Method::GET, "/a").await;

    assert_eq!(status, 503);
    assert_eq!(cookies, Vec::<String>::new());
    let reject = Zitadel::answering(500, LIVE).auth().guards().reject();
    let request = http::Request::get("https://app.test/a")
        .header("cookie", "__Host-zitadel_session_abc=tok")
        .body(())
        .unwrap()
        .into_parts()
        .0;
    let found = reject.decide(ZitadelGuardRequest::new(request)).await;
    let ZitadelGuardResult::Refuse(refuse) = found else {
        panic!("{found:?}");
    };
    assert_eq!(refuse.status, 503);
    assert_eq!(refuse.headers["retry-after"], "5");
}

#[tokio::test]
async fn handles() {
    let cases = [
        (200, "/login", 302),
        (401, "/login", 200),
        (500, "/login", 200),
        (200, "/login?flow=1", 200),
        (200, "/login?auth_request=1", 200),
        (200, "/login?flow_purpose=reauth", 200),
        (200, "/login?flow_purpose=login", 302),
        (200, "/home/", 500),
    ];
    for (status, target, wanted) in cases {
        let auth = Zitadel::answering(status, LIVE).auth();
        let guard = auth.guards().signed_out("/home").unwrap();

        let (got, location, _) = answer(&guard, Method::GET, target).await;

        assert_eq!(got, wanted, "{status} {target}");
        assert_eq!(location == "/home", wanted == 302, "{status} {target}");
    }
}

#[tokio::test]
async fn passes_without_one_after() {
    for status in [401, 500] {
        let auth = Zitadel::answering(status, "{}").auth();
        let guard = auth.guards().signed_out("").unwrap();

        let found = asked(&guard, Method::GET, "/login").await;

        let ZitadelGuardResult::Proceed(proceed) = found else {
            panic!("{found:?}");
        };
        assert!(proceed.principal.is_none() && proceed.session.is_none());
    }
}

#[test]
fn refuses_another_site() {
    let auth = Zitadel::live().auth();
    let error = auth.guards().signed_out("//evil.example").err().unwrap();

    assert_eq!(error.code().as_str(), "config_invalid");
}

/// Accepts every token with the claims.
struct Claimed(Value);

#[async_trait]
impl ZitadelTokenVerifier for Claimed {
    async fn verify(
        &self,
        _: &ZitadelAccessToken,
        _: &ZitadelExpectation,
    ) -> Result<ZitadelPrincipal> {
        let claims = self.0.as_object().cloned().unwrap_or_default();
        ZitadelV5Dialect.principal(&claims.into())
    }
}

#[tokio::test]
async fn answers_the_proof_cases() {
    const API: &str = "https://orders.example.com";
    let clock = Arc::new(ZitadelSystemClock);
    let sender = ZitadelDPoPSender::new(ec_signer()).unwrap();
    let checker = || -> Arc<dyn ZitadelProofChecker> {
        let cache = ZitadelMemoryCache::new(ZitadelSystemClock);
        let replay = ZitadelReplayGuard::new(Arc::new(cache));
        Arc::new(ZitadelDPoPChecker::new(replay, clock.clone()))
    };
    let claims = json!({"sub": "ada", "auth_time": 1_700_000_000,
        "cnf": {"jkt": sender.thumbprint().as_str()}});
    let expectation = ZitadelExpectation::new(
        "https://id.example.com".parse().unwrap(),
        vec![ZitadelAudience::new(API)],
    )
    .unwrap();
    let plain = || {
        ZitadelRejectGuard::new(dialect())
            .tokens(Arc::new(Claimed(claims.clone())), expectation.clone())
    };
    let address = || API.parse::<ZitadelResourceUrl>().unwrap();
    let proven = plain().proofs(address(), [checker()]).unwrap();
    let unproven = plain();
    let request = http::Request::get("https://orders.example.com/orders")
        .body(Bytes::new())
        .unwrap();
    let token = ZitadelAccessToken::new("at");
    let signed = sender.prove(request, Some(&token), None).await.unwrap();
    let mut signed = signed.into_parts().0;
    signed.uri = "/orders".parse().unwrap();
    let bearer = http::Request::get("/orders")
        .header("authorization", "Bearer at")
        .body(())
        .unwrap()
        .into_parts()
        .0;
    let none = http::Request::new(()).into_parts().0;
    for (name, guard, parts, want, says) in [
        ("a proven token", &proven, signed.clone(), 200, ""),
        (
            "a bound token as bearer",
            &proven,
            bearer.clone(),
            401,
            r#"DPoP error="invalid_token""#,
        ),
        (
            "a bound bearer token, no proofs",
            &unproven,
            bearer,
            401,
            r#"Bearer error="invalid_token""#,
        ),
        (
            "DPoP without a checker",
            &unproven,
            signed,
            401,
            r#"Bearer error="invalid_token""#,
        ),
        ("no token", &proven, none, 401, "DPoP algs="),
    ] {
        let result = guard.decide(ZitadelGuardRequest::new(parts)).await;
        assert_eq!(status(&result), want, "{name}");
        if let ZitadelGuardResult::Refuse(refuse) = result {
            let challenge = refuse.headers["www-authenticate"].to_str().unwrap();
            assert!(challenge.contains(says), "{name}: {challenge}");
        }
    }
    // The type of the address refuses plain `http`.
    assert!(
        "http://orders.example.com"
            .parse::<ZitadelResourceUrl>()
            .is_err()
    );
    let without_tokens = ZitadelRejectGuard::new(dialect());
    for (name, outcome) in [
        (
            "no expectation",
            without_tokens.proofs(address(), [checker()]),
        ),
        ("no checker", plain().proofs(address(), [])),
    ] {
        assert_eq!(code(outcome), Some("config_invalid"), "{name}");
    }
}

#[tokio::test]
async fn refuses_each_option_on_each_guard() {
    let own = App::new(false);
    let options = ZitadelSignInOptions::new().team_id("acme");
    let refused = own.auth.guards().login_with(options.clone());
    assert_eq!(
        refused.err().map(|e| e.to_string()),
        Some(ZitadelAuthError::config_invalid("signIn").to_string())
    );
    let hosted = Zitadel::answering(401, "{}").auth();
    assert!(hosted.guards().login_with(options).is_ok());

    let team = || "acme".parse::<ZitadelTeamId>().unwrap();
    let scoped = permission(a_scope("orders:read"), Some(decider(Allow(true))));
    assert_eq!(
        scoped
            .and_then(|g| g.team(team()))
            .err()
            .map(|e| e.to_string()),
        Some(ZitadelAuthError::config_invalid("team").to_string())
    );
    let about = permission(a_scope("orders:read"), Some(decider(Allow(true))));
    assert!(
        about
            .and_then(|g| g.object(order()))
            .and_then(|g| g.team(team()))
            .is_ok()
    );
    assert!(role("admin").team(team()).is_ok());
}

/// Proceeds with one header.
fn adding(name: &'static str, value: &'static str) -> Arc<dyn ZitadelGuard> {
    Arc::new(crate::guard::from_fn(move |_| async move {
        let mut proceed = ZitadelProceed::default();
        proceed
            .headers
            .append(name, http::HeaderValue::from_static(value));
        ZitadelGuardResult::Proceed(proceed)
    }))
}

#[tokio::test]
async fn adds_the_headers_of_both_guards() {
    let guards = [
        adding("dpop-nonce", "n"),
        adding("x-other", "o"),
        adding("x-other", "p"),
    ];
    let all = ZitadelAllGuards::new(guards).unwrap();
    let ZitadelGuardResult::Proceed(proceed) = all.decide(request(None)).await else {
        panic!("refused")
    };
    assert_eq!(proceed.headers["dpop-nonce"], "n");
    assert_eq!(proceed.headers.get_all("x-other").iter().count(), 2);
}

/// The request as a session middleware leaves it.
async fn behind(method: Method, headers: &[(&'static str, &str)]) -> ZitadelGuardRequest {
    let mut app = App::new(false);
    app.log_in().await;
    let login = app.auth.guards().login().unwrap();
    let found = login.decide(browser(&app, Method::GET)).await;
    let ZitadelGuardResult::Proceed(proceed) = found else {
        panic!("{found:?}");
    };
    let mut request = browser(&app, method);
    request.parts.extensions.insert(proceed.principal.unwrap());
    request.parts.extensions.insert(proceed.session.unwrap());
    for (name, value) in headers {
        request.parts.headers.insert(*name, value.parse().unwrap());
    }
    request
}

/// A reject guard that takes every token as this user.
fn tokens_of(sub: &str) -> ZitadelRejectGuard {
    let expectation = ZitadelExpectation::new(
        "https://id.example.com".parse().unwrap(),
        vec![ZitadelAudience::new("api")],
    )
    .unwrap();
    ZitadelRejectGuard::new(dialect()).tokens(
        Arc::new(Claimed(json!({"sub": sub, "auth_time": 1_700_000_000}))),
        expectation,
    )
}

/// A guard that refuses a request whose caller or session is of another user.
struct SeesOnly(&'static str);

#[async_trait::async_trait]
impl ZitadelGuard for SeesOnly {
    async fn decide(&self, request: ZitadelGuardRequest) -> ZitadelGuardResult {
        let extensions = &request.parts.extensions;
        let caller = extensions.get::<crate::dialect::ZitadelPrincipal>();
        let session = extensions.get::<crate::session::ZitadelUserSession>();
        if caller.is_some_and(|c| c.id.as_str() == self.0)
            && session.is_some_and(|s| s.user_id.as_str() == self.0)
        {
            ZitadelGuardResult::Proceed(ZitadelProceed::default())
        } else {
            let error = ZitadelAuthError::permission_missing(Vec::new());
            ZitadelGuardResult::Refuse(ZitadelRefuse::from(error))
        }
    }
}

struct Refusing;

#[async_trait]
impl ZitadelTokenVerifier for Refusing {
    async fn verify(
        &self,
        _: &ZitadelAccessToken,
        _: &ZitadelExpectation,
    ) -> Result<ZitadelPrincipal> {
        Err(ZitadelAuthError::token_invalid("another instance"))
    }
}

mod two_instances {
    use super::*;

    fn expectation() -> ZitadelExpectation {
        ZitadelExpectation::new(
            "https://issuer.test".parse().unwrap(),
            vec![ZitadelAudience::new("api")],
        )
        .unwrap()
    }

    #[tokio::test]
    async fn a_caller_of_another_instance_is_checked_again() {
        let first = ZitadelRejectGuard::new(dialect()).tokens(Arc::new(Fixed), expectation());
        let second = ZitadelRejectGuard::new(dialect()).tokens(Arc::new(Refusing), expectation());
        let guard = ZitadelAllGuards::new([first.into_shared(), second.into_shared()]).unwrap();
        let request = http::Request::get("/")
            .header(http::header::AUTHORIZATION, "Bearer user")
            .body(ZitadelBody::empty())
            .unwrap();
        let mut service = guard.into_layer().layer(Passed);
        let response = service.call(request).await.unwrap();
        assert_eq!(response.status(), StatusCode::UNAUTHORIZED);
    }
}

mod a_chain_checks_the_caller_it_returns {
    use super::*;

    const API: &str = "https://orders.example.com";

    /// The guard of an API that takes every token as the one of bob.
    fn api(app: &App, mut claims: Value) -> Arc<dyn ZitadelGuard> {
        claims["sub"] = json!("bob");
        claims["sid"] = json!("s");
        let api = app.auth.resource(API.parse().unwrap());
        api.verifier(Claimed(claims)).into_shared()
    }

    /// A request with the session of one caller and the token of another.
    fn both(user: &ZitadelFakeUser) -> ZitadelGuardRequest {
        let mut found = request(Some(user));
        let token = "Bearer at".parse().unwrap();
        found.parts.headers.insert("authorization", token);
        found
    }

    async fn chain(guards: [Arc<dyn ZitadelGuard>; 2], user: ZitadelFakeUser, want: u16) {
        let all = ZitadelAllGuards::new(guards).unwrap();
        let result = all.decide(both(&user)).await;
        assert_eq!(status(&result), want, "{result:?}");
    }

    fn admin(app: &App) -> Arc<dyn ZitadelGuard> {
        let guards = app.auth.guards();
        let role = ZitadelRole::new("admin");
        guards.permission(role).unwrap().into_shared()
    }

    fn step_up(app: &App) -> Arc<dyn ZitadelGuard> {
        let assurance = ZitadelAssurance::new().mfa();
        app.auth.guards().step_up(assurance).unwrap().into_shared()
    }

    #[tokio::test]
    async fn refuses_a_token_without_the_role_next_to_the_session_of_an_admin() {
        let app = App::new(false);
        chain([api(&app, json!({})), admin(&app)], ada(), 403).await;
    }

    #[tokio::test]
    async fn refuses_two_instances_that_find_different_callers() {
        let (first, second) = (App::new(false), App::new(false));
        let other = second.auth.resource(API.parse().unwrap());
        let other = other.verifier(Claimed(json!({"sub": "alice", "sid": "a"})));
        chain([api(&first, json!({})), other.into_shared()], ada(), 403).await;
    }

    #[tokio::test]
    async fn refuses_step_up_on_the_token_caller_next_to_a_stronger_session() {
        let app = App::new(false);
        chain([api(&app, json!({})), step_up(&app)], ada().mfa(), 401).await;
    }

    #[tokio::test]
    async fn refuses_an_actor_token_next_to_the_session_of_a_caller_without_an_actor() {
        let app = App::new(false);
        let token = api(&app, json!({"act": {"sub": "eve"}}));
        let actor = app.auth.guards().actor(|_| false).into_shared();
        chain([token, actor], ada(), 403).await;
    }

    #[tokio::test]
    async fn checks_the_token_caller_next_to_a_weaker_session() {
        let app = App::new(false);
        let token = api(&app, json!({"amr": ["mfa"]}));
        let all = ZitadelAllGuards::new([token, step_up(&app)]).unwrap();
        let ZitadelGuardResult::Proceed(proceed) = all.decide(both(&ada())).await else {
            panic!("refused");
        };
        assert_eq!(proceed.principal.unwrap().id.as_str(), "bob");
    }

    #[tokio::test]
    async fn refuses_a_resource_guard_that_finds_another_caller_than_the_session() {
        let app = App::new(false);
        let guards = [login_guard(&app), api(&app, json!({}))];
        chain(guards, ada(), 401).await;
    }

    #[tokio::test]
    async fn does_not_pass_the_role_of_another_instance_on_the_token_caller() {
        let app = App::new(false);
        let other = App::new(false);
        let roles = json!({"urn:zitadel:iam:org:project:roles": {"admin": {"acme": "acme"}},
            "urn:zitadel:iam:user:resourceowner:id": "acme"});
        chain([api(&app, roles), admin(&other)], ada(), 401).await;
    }

    #[tokio::test]
    async fn refuses_stacked_guards_that_find_different_callers() {
        let mut app = App::new(false);
        app.log_in().await;
        let inner = login_guard(&app).into_layer().layer(Passed);
        let mut outer = api(&app, json!({})).into_layer().layer(inner);
        let cookies: Vec<_> = app.jar.iter().map(|(k, v)| format!("{k}={v}")).collect();
        let mut parts = both(&ada()).parts;
        let cookie = cookies.join("; ").parse().unwrap();
        parts.headers.insert(http::header::COOKIE, cookie);
        let request = http::Request::from_parts(parts, ZitadelBody::empty());

        let response = outer.call(request).await.unwrap();

        assert_eq!(response.status(), StatusCode::UNAUTHORIZED);
    }
}

mod node_parity {
    use super::*;
    use crate::dialect::ZitadelPrincipalKind;

    const ORDERS: &str = "https://orders.example.com";

    fn api_expectation() -> ZitadelExpectation {
        ZitadelExpectation::new(
            "https://issuer.test".parse().unwrap(),
            vec![ZitadelAudience::new("api")],
        )
        .unwrap()
    }

    fn bearer_only() -> ZitadelGuardRequest {
        let mut found = request(None);
        found
            .parts
            .headers
            .insert("authorization", "Bearer at".parse().unwrap());
        found
    }

    fn api_verifier(app: &App, claims: Value) -> Arc<dyn ZitadelGuard> {
        app.auth
            .resource(ORDERS.parse().unwrap())
            .verifier(Claimed(claims))
            .into_shared()
    }

    fn step_up_guard(app: &App) -> Arc<dyn ZitadelGuard> {
        let assurance = ZitadelAssurance::new().mfa();
        app.auth.guards().step_up(assurance).unwrap().into_shared()
    }

    async fn refused_bearer(value: &str, uri: &str) -> ZitadelRefuse {
        let guard = ZitadelRejectGuard::new(dialect()).tokens(Arc::new(Fixed), api_expectation());
        let (parts, ()) = http::Request::get(uri)
            .header("authorization", value)
            .body(())
            .unwrap()
            .into_parts();
        match guard.decide(ZitadelGuardRequest::new(parts)).await {
            ZitadelGuardResult::Refuse(refuse) => refuse,
            other => panic!("{other:?}"),
        }
    }

    #[tokio::test]
    async fn sends_a_user_without_a_session_to_the_login() {
        let app = App::new(false);
        let found = login_guard(&app).decide(browser(&app, Method::GET)).await;
        let ZitadelGuardResult::Redirect(redirect) = found else {
            panic!("{found:?}");
        };
        assert!(redirect.location.to_string().contains("/authorize?"));
        assert!(
            redirect.cookies[0]
                .to_str()
                .unwrap()
                .contains("zitadel-attempt")
        );
    }

    #[tokio::test]
    async fn accepts_a_service_token_only_where_services_are_callers() {
        let claims = json!({"sub": "svc", "client_id": "svc"});
        let users = ZitadelRejectGuard::new(dialect())
            .tokens(Arc::new(Claimed(claims.clone())), api_expectation());
        let open = ZitadelRejectGuard::new(dialect())
            .tokens(Arc::new(Claimed(claims)), api_expectation())
            .callers([ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service])
            .unwrap();
        assert_eq!(status(&users.decide(bearer_only()).await), 403);
        let ZitadelGuardResult::Proceed(proceed) = open.decide(bearer_only()).await else {
            panic!("a service token was refused");
        };
        assert_eq!(proceed.principal.unwrap().id.as_str(), "svc");
    }

    #[tokio::test]
    async fn applies_the_callers_of_a_later_api_guard_to_the_checked_caller() {
        let claims = json!({"sub": "svc", "client_id": "svc"});
        let both = ZitadelRejectGuard::new(dialect())
            .tokens(Arc::new(Claimed(claims.clone())), api_expectation())
            .callers([ZitadelPrincipalKind::User, ZitadelPrincipalKind::Service])
            .unwrap()
            .into_shared();
        let users = ZitadelRejectGuard::new(dialect())
            .tokens(Arc::new(Claimed(claims)), api_expectation())
            .into_shared();
        let all = ZitadelAllGuards::new([both, users]).unwrap();
        let result = all.decide(bearer_only()).await;
        assert_eq!(status(&result), 403);
        let ZitadelGuardResult::Refuse(refuse) = result else {
            panic!("{result:?}");
        };
        assert!(refuse.headers.get("www-authenticate").is_none());
    }

    #[tokio::test]
    async fn answers_an_api_caller_with_a_challenge_after_the_guard_of_the_api() {
        let app = App::new(false);
        let guard = ZitadelAllGuards::new([
            api_verifier(&app, json!({"sub": "bob", "sid": "s"})),
            step_up_guard(&app),
        ])
        .unwrap();
        let ZitadelGuardResult::Refuse(refuse) = guard.decide(bearer_only()).await else {
            panic!("a token without a second factor passed");
        };
        assert_eq!(refuse.status, 401);
        assert!(
            refuse.headers["www-authenticate"]
                .to_str()
                .unwrap()
                .contains("insufficient_user_authentication")
        );
    }

    #[tokio::test]
    async fn checks_the_caller_of_the_guard_before_it() {
        let app = App::new(false);
        let guard = ZitadelAllGuards::new([
            api_verifier(&app, json!({"sub": "bob", "sid": "s", "amr": ["pwd"]})),
            step_up_guard(&app),
        ])
        .unwrap();
        let ZitadelGuardResult::Refuse(refuse) = guard.decide(bearer_only()).await else {
            panic!("a token with a password only passed");
        };
        assert!(
            refuse.headers["www-authenticate"]
                .to_str()
                .unwrap()
                .contains("insufficient_user_authentication")
        );
    }

    #[tokio::test]
    async fn starts_a_new_login_for_a_web_session_that_is_too_weak() {
        let mut app = App::new(false);
        app.log_in().await;
        let guard = app
            .auth
            .guards()
            .step_up(ZitadelAssurance::new().mfa())
            .unwrap();
        let ask = Asking {
            method: Method::GET,
            accept: Some("text/html"),
            authorization: None,
            signed_in: true,
        };
        let found = guard.decide(request_for(&app, &ask)).await;
        let ZitadelGuardResult::Redirect(redirect) = found else {
            panic!("{found:?}");
        };
        assert!(redirect.location.to_string().contains("acr_values=mfa"));
    }

    #[tokio::test]
    async fn lets_a_strong_enough_login_pass() {
        answers(
            assured(ZitadelAssurance::new().mfa()),
            Some(ada().mfa()),
            200,
        )
        .await;
    }

    #[test]
    fn refuses_to_build_a_step_up_with_a_maximum_age_of_0() {
        let app = App::new(false);
        let guard = app
            .auth
            .guards()
            .step_up(ZitadelAssurance::new().max_age(Duration::ZERO));
        assert_eq!(code(guard), Some("config_invalid"));
    }

    #[tokio::test]
    async fn stops_at_the_first_guard_that_does_not_proceed() {
        let ran = Arc::new(std::sync::atomic::AtomicBool::new(false));
        let flag = Arc::clone(&ran);
        let second = crate::guard::from_fn(move |_| {
            let flag = Arc::clone(&flag);
            async move {
                flag.store(true, std::sync::atomic::Ordering::SeqCst);
                ZitadelGuardResult::Proceed(ZitadelProceed::default())
            }
        });
        let refusing = crate::guard::from_fn(|_| async {
            let error = ZitadelAuthError::permission_missing(Vec::new());
            ZitadelGuardResult::Refuse(ZitadelRefuse::from(error))
        });
        let all = ZitadelAllGuards::new([
            Arc::new(refusing) as Arc<dyn ZitadelGuard>,
            Arc::new(second) as Arc<dyn ZitadelGuard>,
        ])
        .unwrap();

        assert_eq!(status(&all.decide(request(None)).await), 403);
        assert!(!ran.load(std::sync::atomic::Ordering::SeqCst));
    }

    #[tokio::test]
    async fn names_a_bad_bearer_token_in_the_challenge() {
        let refuse = refused_bearer("Bearer bad", "/").await;
        assert_eq!(
            refuse.headers["www-authenticate"],
            "Bearer error=\"invalid_token\""
        );
    }

    #[tokio::test]
    async fn answers_an_ambiguous_bearer_with_400() {
        let refuse = refused_bearer("Bearer a b", "/").await;
        assert_eq!(refuse.status, 400);
        assert_eq!(
            refuse.headers["www-authenticate"],
            "Bearer error=\"invalid_request\""
        );
    }

    #[tokio::test]
    async fn lets_a_token_write_from_another_site() {
        let guard = ZitadelRejectGuard::new(dialect()).tokens(Arc::new(Fixed), api_expectation());
        let (parts, ()) = http::Request::post("/")
            .header("authorization", "Bearer user")
            .header("sec-fetch-site", "cross-site")
            .body(())
            .unwrap()
            .into_parts();

        let result = guard.decide(ZitadelGuardRequest::new(parts)).await;

        assert_eq!(status(&result), 200);
    }

    #[tokio::test]
    async fn lets_a_login_guard_inside_all_take_the_checked_token_caller() {
        let app = App::new(false);
        let guard = ZitadelAllGuards::new([
            api_verifier(&app, json!({"sub": "ada", "sid": "s"})),
            app.auth.guards().actor(|_| true).into_shared(),
        ])
        .unwrap();
        assert_eq!(status(&guard.decide(bearer_only()).await), 200);
    }

    #[tokio::test]
    async fn the_token_caller_checked_next_to_a_weaker_session_is_the_one_passed_on() {
        let app = App::new(false);
        let guard = ZitadelAllGuards::new([
            api_verifier(&app, json!({"sub": "bob", "sid": "s", "amr": ["mfa"]})),
            step_up_guard(&app),
        ])
        .unwrap();
        let mut found = request(Some(&ada()));
        found
            .parts
            .headers
            .insert("authorization", "Bearer at".parse().unwrap());
        let ZitadelGuardResult::Proceed(proceed) = guard.decide(found).await else {
            panic!("refused");
        };
        assert_eq!(proceed.principal.unwrap().id.as_str(), "bob");
    }

    #[tokio::test]
    async fn keeps_the_requested_page_and_clears_the_refused_cookie() {
        let auth = Zitadel::answering(401, "{}").auth();
        let guard = auth
            .guards()
            .login_with(ZitadelSignInOptions::new().team_id("acme"))
            .unwrap();
        let found = asked(&guard, Method::GET, "/reports?tab=open").await;
        let ZitadelGuardResult::Redirect(redirect) = found else {
            panic!("{found:?}");
        };
        let location = redirect.location.to_string();
        assert_eq!(location, "/login?next=%2Freports%3Ftab%3Dopen&team_id=acme");
        assert_eq!(redirect.cookies.len(), 1);
        let response = redirect.found::<ZitadelBody>();
        assert_eq!(response.headers()["cache-control"], "private, no-store");
    }

    #[tokio::test]
    async fn adds_the_headers_of_a_guard_that_is_used_again_once() {
        let once = adding("dpop-nonce", "n");
        let all = ZitadelAllGuards::new([Arc::clone(&once), once]).unwrap();
        let ZitadelGuardResult::Proceed(proceed) = all.decide(request(None)).await else {
            panic!("refused");
        };
        assert_eq!(proceed.headers["dpop-nonce"], "n");
    }

    #[tokio::test]
    async fn answers_429_to_a_user_with_too_many_unexpired_proofs() {
        let clock = Arc::new(ZitadelSystemClock);
        let sender = ZitadelDPoPSender::new(ec_signer()).unwrap();
        let cache = ZitadelMemoryCache::new(ZitadelSystemClock);
        let replay = ZitadelReplayGuard::new(Arc::new(cache));
        let checker = ZitadelDPoPChecker::new(replay, clock)
            .max_proofs_per_user(1)
            .unwrap();
        let claims = json!({"sub": "ada", "auth_time": 1_700_000_000,
            "cnf": {"jkt": sender.thumbprint().as_str()}});
        let guard = ZitadelRejectGuard::new(dialect())
            .tokens(Arc::new(Claimed(claims)), api_expectation())
            .proofs(
                ORDERS.parse().unwrap(),
                [Arc::new(checker) as Arc<dyn ZitadelProofChecker>],
            )
            .unwrap();
        let token = ZitadelAccessToken::new("at");
        for want in [200, 429] {
            let request = http::Request::get(format!("{ORDERS}/orders"))
                .body(Bytes::new())
                .unwrap();
            let signed = sender.prove(request, Some(&token), None).await.unwrap();
            let mut parts = signed.into_parts().0;
            parts.uri = "/orders".parse().unwrap();
            let result = guard.decide(ZitadelGuardRequest::new(parts)).await;
            assert_eq!(status(&result), want);
            if want == 429 {
                let ZitadelGuardResult::Refuse(refuse) = result else {
                    panic!("{result:?}");
                };
                assert_eq!(refuse.headers["retry-after"], "5");
                assert!(refuse.headers.get("www-authenticate").is_none());
            }
        }
    }

    #[test]
    fn refuses_to_build_with() {
        let address = || ORDERS.parse::<ZitadelResourceUrl>().unwrap();
        let checker = || -> Arc<dyn ZitadelProofChecker> {
            let clock = Arc::new(ZitadelSystemClock);
            let cache = ZitadelMemoryCache::new(ZitadelSystemClock);
            let replay = ZitadelReplayGuard::new(Arc::new(cache));
            Arc::new(ZitadelDPoPChecker::new(replay, clock))
        };
        let no_expectation = ZitadelRejectGuard::new(dialect()).proofs(address(), [checker()]);
        assert_eq!(code(no_expectation), Some("config_invalid"));
        let no_checker = ZitadelRejectGuard::new(dialect())
            .tokens(Arc::new(Claimed(json!({"sub": "ada"}))), api_expectation())
            .proofs(address(), Vec::<Arc<dyn ZitadelProofChecker>>::new());
        assert_eq!(code(no_checker), Some("config_invalid"));
        assert!(
            "http://orders.example.com"
                .parse::<ZitadelResourceUrl>()
                .is_err()
        );
    }

    #[test]
    fn keeps_the_options_that_a_guard_uses() {
        let guard = ZitadelRejectGuard::new(dialect())
            .tokens(Arc::new(Fixed), api_expectation())
            .callers([ZitadelPrincipalKind::User]);
        assert!(guard.is_ok());
        assert!(role("admin").team("acme".parse().unwrap()).is_ok());
    }
}

/// A request that a role or a scope guard judges, with the headers that it asks with.
struct Asking {
    method: Method,
    accept: Option<&'static str>,
    authorization: Option<&'static str>,
    signed_in: bool,
}

fn request_for(app: &App, ask: &Asking) -> ZitadelGuardRequest {
    let mut request = browser(app, ask.method.clone());
    if !ask.signed_in {
        request.parts.headers.remove(http::header::COOKIE);
    }
    request.parts.headers.remove(http::header::ACCEPT);
    if let Some(accept) = ask.accept {
        let accept = HeaderValue::from_static(accept);
        request.parts.headers.insert(http::header::ACCEPT, accept);
    }
    if let Some(authorization) = ask.authorization {
        let authorization = HeaderValue::from_static(authorization);
        request
            .parts
            .headers
            .insert(http::header::AUTHORIZATION, authorization);
    }
    request
}

/// Asks the guards that lead with the login: the role, scope, step-up and actor guards.
async fn role_and_scope(app: &App, ask: &Asking, want: u16, challenged: bool) {
    let guards = app.auth.guards();
    let all = [
        guards.role("admin").unwrap().into_shared(),
        guards.scope("orders:read").unwrap().into_shared(),
        guards
            .step_up(ZitadelAssurance::new().mfa())
            .unwrap()
            .into_shared(),
        guards.actor(|_| true).into_shared(),
        guards.login().unwrap(),
        Arc::new(
            ZitadelAllGuards::new([
                login_guard(app),
                guards.role("admin").unwrap().into_shared(),
            ])
            .unwrap(),
        ),
    ];
    for guard in all {
        let result = guard.decide(request_for(app, ask)).await;
        assert_eq!(status(&result), want, "{result:?}");
        if challenged {
            let ZitadelGuardResult::Refuse(refuse) = &result else {
                panic!("{result:?}");
            };
            assert!(refuse.headers.contains_key(http::header::WWW_AUTHENTICATE));
        }
    }
}

mod page_load_rule {
    use super::*;

    fn get(accept: Option<&'static str>) -> Asking {
        Asking {
            method: Method::GET,
            accept,
            authorization: None,
            signed_in: false,
        }
    }

    #[tokio::test]
    async fn a_page_load_that_accepts_html_goes_to_the_login() {
        let app = App::new(false);
        role_and_scope(&app, &get(Some("text/html")), 302, false).await;
    }

    #[tokio::test]
    async fn a_head_request_that_accepts_html_goes_to_the_login() {
        let app = App::new(false);
        let ask = Asking {
            method: Method::HEAD,
            ..get(Some("text/html"))
        };
        role_and_scope(&app, &ask, 302, false).await;
    }

    #[tokio::test]
    async fn html_among_other_types_and_with_parameters_goes_to_the_login() {
        let app = App::new(false);
        role_and_scope(
            &app,
            &get(Some("application/json, TEXT/HTML;q=0.9")),
            302,
            false,
        )
        .await;
    }

    #[tokio::test]
    async fn a_page_load_that_accepts_any_type_is_answered_with_401() {
        let app = App::new(false);
        role_and_scope(&app, &get(Some("*/*")), 401, true).await;
    }

    #[tokio::test]
    async fn a_page_load_without_accept_is_answered_with_401() {
        let app = App::new(false);
        role_and_scope(&app, &get(None), 401, true).await;
    }

    #[tokio::test]
    async fn a_page_load_that_accepts_only_json_is_answered_with_401() {
        let app = App::new(false);
        role_and_scope(&app, &get(Some("application/json")), 401, true).await;
    }

    #[tokio::test]
    async fn a_post_that_accepts_html_is_answered_with_401() {
        let app = App::new(false);
        let ask = Asking {
            method: Method::POST,
            ..get(Some("text/html"))
        };
        role_and_scope(&app, &ask, 401, true).await;
    }

    #[tokio::test]
    async fn a_page_load_with_a_token_is_answered_with_401_even_with_a_session() {
        let mut app = App::new(false);
        app.log_in().await;
        let ask = Asking {
            authorization: Some("Bearer at"),
            signed_in: true,
            ..get(Some("text/html"))
        };
        role_and_scope(&app, &ask, 401, true).await;
    }

    #[tokio::test]
    async fn an_api_request_that_needs_a_newer_login_is_answered_with_401() {
        let app = due().await;
        let strong = app
            .auth
            .guards()
            .step_up(ZitadelAssurance::new().mfa())
            .unwrap();
        let ask = Asking {
            signed_in: true,
            ..get(Some("application/json"))
        };
        let result = strong.decide(request_for(&app, &ask)).await;
        assert_eq!(status(&result), 401, "{result:?}");
        let ZitadelGuardResult::Refuse(refuse) = &result else {
            panic!("{result:?}");
        };
        assert!(refuse.headers.contains_key(http::header::WWW_AUTHENTICATE));
    }

    #[tokio::test]
    async fn a_page_load_of_an_ended_session_goes_to_the_login() {
        let mut app = App::new(false);
        app.log_in().await;
        app.clock.advance(Duration::from_hours(24 * 30));
        let ask = Asking {
            signed_in: true,
            ..get(Some("text/html"))
        };
        role_and_scope(&app, &ask, 302, false).await;
    }

    #[tokio::test]
    async fn an_ended_session_answered_for_an_api_is_401() {
        let mut app = App::new(false);
        app.log_in().await;
        app.clock.advance(Duration::from_hours(24 * 30));
        let ask = Asking {
            signed_in: true,
            ..get(Some("application/json"))
        };
        role_and_scope(&app, &ask, 401, true).await;
    }

    #[tokio::test]
    async fn the_login_guard_still_sends_a_page_load_to_the_login() {
        without_session(Method::GET, 302).await;
    }
}
