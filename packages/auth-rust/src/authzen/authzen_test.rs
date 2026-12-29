use std::sync::{Arc, Mutex};

use super::*;
use crate::config::ZitadelAuthConfig;
use crate::credential::ZitadelAccessToken;
use crate::credential::ZitadelSecret;
use crate::permission::{ZitadelAction, ZitadelObjectRef};
use crate::port::ZitadelHttpClient;
use crate::proof::ZitadelDPoPSender;
use crate::testkit::{ZitadelFakeIssuer, ZitadelFixedClock};

const PDP: &str = "https://pdp.test";

#[derive(Default)]
struct State {
    paths: Vec<String>,
    bodies: Vec<String>,
    status: u16,
    no_batch: bool,
    response: Option<String>,
    metadata: Option<String>,
}

/// A login server and a decision point in one transport.
#[derive(Clone)]
struct Engine {
    issuer: String,
    state: Arc<Mutex<State>>,
}

impl Engine {
    fn new(issuer: &str) -> Self {
        let state = State {
            status: 200,
            ..State::default()
        };
        Self {
            issuer: issuer.to_owned(),
            state: Arc::new(Mutex::new(state)),
        }
    }

    fn set(&self, change: impl FnOnce(&mut State)) {
        change(&mut self.state.lock().unwrap());
    }

    fn paths(&self) -> Vec<String> {
        self.state.lock().unwrap().paths.clone()
    }

    fn body(&self, at: usize) -> String {
        self.state.lock().unwrap().bodies[at].clone()
    }

    /// The configuration and the token endpoint of the login server.
    fn server(&self, url: &str) -> Option<String> {
        let base = self.issuer.trim_end_matches('/');
        let parsed = Url::parse(&self.issuer).unwrap();
        let origin = parsed.origin().ascii_serialization();
        let path = parsed.path().trim_end_matches('/');
        if url == format!("{origin}/.well-known/authzen-configuration{path}") {
            if let Some(document) = self.state.lock().unwrap().metadata.clone() {
                return Some(document);
            }
            let one = format!("{PDP}/access/v1/evaluation");
            let document = json!({
                "policy_decision_point": self.issuer,
                "access_evaluation_endpoint": one,
            });
            return Some(document.to_string());
        }
        if url == format!("{base}/.well-known/openid-configuration") {
            let token = format!("{base}/token");
            return Some(json!({"issuer": self.issuer, "token_endpoint": token}).to_string());
        }
        (url == format!("{base}/token")).then(|| {
            json!({"access_token": "t", "token_type": "Bearer", "expires_in": 60}).to_string()
        })
    }
}

#[async_trait]
impl ZitadelHttpClient for Engine {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let url = request.uri().to_string();
        let answer = |status: u16, body: String| {
            let mut response = http::Response::new(Bytes::from(body));
            *response.status_mut() = http::StatusCode::from_u16(status).unwrap();
            Ok(response)
        };
        if let Some(body) = self.server(&url) {
            return answer(200, body);
        }
        if request.uri().host() != Some("pdp.test") {
            return answer(404, String::new());
        }
        let mut state = self.state.lock().unwrap();
        let path = request.uri().path().to_owned();
        let body = String::from_utf8(request.body().to_vec()).unwrap();
        state.paths.push(path.clone());
        state.bodies.push(body.clone());
        if state.no_batch && path.ends_with("evaluations") {
            return answer(404, String::new());
        }
        let reply = state.response.clone().unwrap_or_else(|| {
            if body.contains("\"evaluations\"") {
                r#"{"evaluations":[{"decision":true},{"decision":false}]}"#.to_owned()
            } else {
                r#"{"decision":true}"#.to_owned()
            }
        });
        answer(state.status, reply)
    }
}

fn application(engine: &Engine) -> ZitadelAuth {
    let config = ZitadelAuthConfig::new(engine.issuer.parse().unwrap(), "c".parse().unwrap());
    let mut config = config;
    config.client_secret = Some(ZitadelSecret::new("secret"));
    ZitadelAuth::builder(config)
        .http_client(engine.clone())
        .clock(ZitadelFixedClock::at(1000))
        .build()
        .unwrap()
}

fn builder(engine: &Engine) -> ZitadelAuthZenDeciderBuilder {
    ZitadelAuthZenDecider::builder(&application(engine))
}

fn engine() -> Engine {
    Engine::new(ZitadelFakeIssuer::ISSUER)
}

fn decider(engine: &Engine) -> ZitadelAuthZenDecider {
    builder(engine).endpoint(PDP).build().unwrap()
}

fn question(id: &str) -> ZitadelEvaluation {
    ZitadelEvaluation {
        subject: ZitadelEntity {
            kind: "identity".to_owned(),
            id: "ada".to_owned(),
        },
        action: "read".to_owned(),
        resource: ZitadelEntity {
            kind: "doc".to_owned(),
            id: id.to_owned(),
        },
        context: Map::new(),
    }
}

fn two() -> [ZitadelEvaluation; 2] {
    [question("a"), question("b")]
}

fn allowed(answers: &[ZitadelAnswer]) -> Vec<bool> {
    answers.iter().map(|a| a.allowed).collect()
}

mod evaluate {
    use super::*;

    fn encoding(engine: &Engine) -> ZitadelAuthZenDecider {
        builder(engine)
            .endpoint(PDP)
            .id_encoding(ZitadelIdEncoding::OpenFga)
            .build()
            .unwrap()
    }

    #[tokio::test]
    async fn asks_one_question_with_an_encoded_id() {
        let engine = engine();
        let one = encoding(&engine)
            .ask_evaluations(&[question("a:b c")], true)
            .await;
        assert_eq!(allowed(&one.unwrap()), [true]);
        assert!(engine.body(0).contains(r#""id":"a%3Ab%20c""#));
    }

    #[tokio::test]
    async fn asks_more_questions_in_one_batch() {
        let engine = engine();
        let both = decider(&engine)
            .ask_evaluations(&two(), true)
            .await
            .unwrap();
        assert_eq!(allowed(&both), [true, false]);
        assert_eq!(engine.paths(), ["/access/v1/evaluations"]);
    }

    #[tokio::test]
    async fn asks_one_by_one_without_a_batch_address() {
        let engine = engine();
        engine.set(|s| s.no_batch = true);
        let both = decider(&engine)
            .ask_evaluations(&two(), true)
            .await
            .unwrap();
        assert_eq!(allowed(&both), [true, true]);
        assert_eq!(engine.paths().len(), 3);
    }

    #[test]
    fn keeps_identifiers_without_an_encoding() {
        let id = "https://a.test/x #1";
        assert_eq!(ZitadelIdEncoding::None.encode(id), id);
    }

    #[test]
    fn encodes_identifiers_for_open_fga() {
        let id = "https://a.test/x #1";
        assert_eq!(
            ZitadelIdEncoding::OpenFga.encode(id),
            "https%3A//a.test/x%20%231"
        );
        assert_eq!(
            ZitadelIdEncoding::OpenFga.encode("\u{feff}\u{85}"),
            "%EF%BB%BF\u{85}"
        );
    }
}

mod evaluate_fails_closed {
    use super::*;

    async fn ask(status: u16, response: Option<&str>) -> Result<Vec<ZitadelAnswer>> {
        let engine = engine();
        engine.set(|s| {
            s.status = status;
            s.response = response.map(str::to_owned);
        });
        decider(&engine)
            .ask_evaluations(&[question("a")], true)
            .await
    }

    #[tokio::test]
    async fn on_an_error_status() {
        assert!(ask(500, None).await.is_err());
    }

    #[tokio::test]
    async fn on_a_redirect() {
        assert!(ask(302, None).await.is_err());
    }

    #[tokio::test]
    async fn without_a_decision() {
        assert!(ask(200, Some("{}")).await.is_err());
    }

    #[tokio::test]
    async fn on_a_text_decision() {
        assert!(ask(200, Some(r#"{"decision":"true"}"#)).await.is_err());
    }

    #[tokio::test]
    async fn on_no_json() {
        assert!(ask(200, Some("yes")).await.is_err());
    }

    #[tokio::test]
    async fn on_too_many_questions() {
        let small = builder(&engine())
            .endpoint(PDP)
            .max_evaluations(1)
            .build()
            .unwrap();
        assert!(small.ask_evaluations(&two(), true).await.is_err());
    }
}

mod decide_asks_for_every_answer_and_finds_the_decision_point {
    use super::*;

    fn answering(response: &str) -> Engine {
        let engine = engine();
        engine.set(|s| s.response = Some(response.to_owned()));
        engine
    }

    fn both() -> [ZitadelQuestion; 2] {
        let claims = serde_json::from_value(json!({"sub": "ada"})).unwrap();
        let principal =
            crate::dialect::ZitadelDialect::principal(&crate::dialect::ZitadelV4Dialect, &claims)
                .unwrap();
        let one = ZitadelQuestion::new(principal, ZitadelAction::new("read"))
            .object(ZitadelObjectRef::new("doc", "1"));
        [one.clone(), one.team("acme".parse().unwrap())]
    }

    #[tokio::test]
    async fn asks_every_question_with_its_team() {
        let engine = engine();
        let got = decider(&engine).decide(&both()).await.unwrap();
        assert_eq!(allowed(&got), [true, false]);
        assert!(engine.body(0).contains("execute_all"));
        assert!(engine.body(0).contains(r#""context":{"team":"acme"}"#));
    }

    #[tokio::test]
    async fn refuses_a_short_answer() {
        let engine = answering(r#"{"evaluations":[{"decision":false}]}"#);
        assert!(decider(&engine).decide(&both()).await.is_err());
    }

    #[tokio::test]
    async fn stops_at_the_first_no_when_asked() {
        let engine = answering(r#"{"evaluations":[{"decision":false}]}"#);
        let got = decider(&engine)
            .ask_evaluations(&two(), true)
            .await
            .unwrap();
        assert_eq!(allowed(&got), [false, false]);
        assert!(engine.body(0).contains("deny_on_first_deny"));
    }

    #[tokio::test]
    async fn a_yes_then_a_no_refuses_the_rest() {
        let engine = answering(r#"{"evaluations":[{"decision":true},{"decision":false}]}"#);
        let three = [question("a"), question("b"), question("c")];
        let got = decider(&engine)
            .ask_evaluations(&three, true)
            .await
            .unwrap();
        assert_eq!(allowed(&got), [true, false, false]);
    }

    #[tokio::test]
    async fn fails_on_an_empty_list_of_answers() {
        let engine = answering(r#"{"evaluations":[]}"#);
        assert!(
            decider(&engine)
                .ask_evaluations(&two(), true)
                .await
                .is_err()
        );
    }

    #[tokio::test]
    async fn refuses_a_question_without_an_object() {
        let claims = serde_json::from_value(json!({"sub": "ada"})).unwrap();
        let principal =
            crate::dialect::ZitadelDialect::principal(&crate::dialect::ZitadelV4Dialect, &claims)
                .unwrap();
        let bare = ZitadelQuestion::new(principal, ZitadelAction::new("read"));
        let engine = answering(r#"{"decision":true}"#);
        let error = decider(&engine).decide(&[bare]).await.unwrap_err();
        assert_eq!(error.code().as_str(), "config_invalid");
    }

    #[tokio::test]
    async fn refuses_more_answers_than_questions() {
        let engine = answering(
            r#"{"evaluations":[{"decision":true},{"decision":true},{"decision":false}]}"#,
        );
        assert!(
            decider(&engine)
                .ask_evaluations(&two(), true)
                .await
                .is_err()
        );
    }

    #[tokio::test]
    async fn fails_without_a_configuration_of_a_decision_point() {
        let elsewhere = Engine::new("https://other.test");
        let mut lost = builder(&elsewhere).build().unwrap();
        lost.issuer = "https://nothing.test".to_owned();
        assert!(lost.ask_evaluations(&[question("a")], true).await.is_err());
    }
}

mod discovery_of_the_decision_point {
    use super::*;

    // The well-known part goes between the host and the path of the issuer (AuthZEN 1.0,
    // section 9.2).
    async fn discovered(path: &str) -> Vec<bool> {
        let engine = Engine::new(&format!("https://login.test{path}"));
        let found = builder(&engine).build().unwrap();
        let got = found.ask_evaluations(&[question("a")], true).await;
        allowed(&got.unwrap())
    }

    #[tokio::test]
    async fn refuses_metadata_of_another_decision_point() {
        let engine = engine();
        engine.set(|s| {
            s.metadata = Some(
                json!({
                    "policy_decision_point": "https://other.test",
                    "access_evaluation_endpoint": "https://pdp.test/access/v1/evaluation",
                })
                .to_string(),
            );
        });
        let found = builder(&engine).build().unwrap();
        let error = found
            .ask_evaluations(&[question("a")], true)
            .await
            .unwrap_err();
        assert_eq!(error.code().as_str(), "config_invalid");
        assert_eq!(engine.paths(), Vec::<String>::new());
    }

    #[tokio::test]
    async fn refuses_metadata_without_an_endpoint() {
        let engine = engine();
        engine.set(|s| {
            s.metadata =
                Some(json!({"policy_decision_point": ZitadelFakeIssuer::ISSUER}).to_string());
        });
        let found = builder(&engine).build().unwrap();
        let error = found
            .ask_evaluations(&[question("a")], true)
            .await
            .unwrap_err();
        assert_eq!(error.code().as_str(), "config_invalid");
        assert_eq!(engine.paths(), Vec::<String>::new());
    }

    #[tokio::test]
    async fn refuses_metadata_with_a_plain_http_endpoint() {
        let engine = engine();
        engine.set(|s| {
            s.metadata = Some(
                json!({
                    "policy_decision_point": ZitadelFakeIssuer::ISSUER,
                    "access_evaluation_endpoint": "http://pdp.test/access/v1/evaluation",
                })
                .to_string(),
            );
        });
        let found = builder(&engine).build().unwrap();
        let error = found
            .ask_evaluations(&[question("a")], true)
            .await
            .unwrap_err();
        assert_eq!(error.code().as_str(), "config_invalid");
        assert_eq!(engine.paths(), Vec::<String>::new());
    }

    #[test]
    fn address_of_a_host() {
        assert_eq!(
            configuration_url("https://pdp.test").unwrap().as_str(),
            "https://pdp.test/.well-known/authzen-configuration"
        );
    }

    #[test]
    fn address_of_a_host_with_a_slash() {
        assert_eq!(
            configuration_url("https://pdp.test/").unwrap().as_str(),
            "https://pdp.test/.well-known/authzen-configuration"
        );
    }

    #[test]
    fn address_of_a_path() {
        assert_eq!(
            configuration_url("https://pdp.test/tenant1/")
                .unwrap()
                .as_str(),
            "https://pdp.test/.well-known/authzen-configuration/tenant1"
        );
    }

    #[tokio::test]
    async fn from_an_issuer_without_a_path() {
        assert_eq!(discovered("").await, [true]);
    }

    #[tokio::test]
    async fn from_an_issuer_with_a_path() {
        assert_eq!(discovered("/tenant1").await, [true]);
    }

    #[tokio::test]
    async fn from_an_issuer_with_a_path_and_a_slash() {
        assert_eq!(discovered("/tenant1/").await, [true]);
    }

    #[test]
    fn refuses_a_hidden_other_host() {
        assert!(
            builder(&engine())
                .endpoint("http://localhost:x@evil.example.com")
                .build()
                .is_err()
        );
    }

    #[test]
    fn refuses_an_address_with_a_user() {
        assert!(
            builder(&engine())
                .endpoint("https://user@pdp.test")
                .build()
                .is_err()
        );
    }

    #[test]
    fn refuses_plain_http() {
        assert!(
            builder(&engine())
                .endpoint("http://evil.example.com")
                .build()
                .is_err()
        );
    }
}

mod an_answer_that_is_too_long_is_no_answer {
    use super::*;

    async fn ask(response: String) -> Result<Vec<ZitadelAnswer>> {
        let engine = engine();
        engine.set(|s| s.response = Some(response));
        decider(&engine)
            .ask_evaluations(&[question("a")], true)
            .await
    }

    #[tokio::test]
    async fn more_after_the_answer() {
        let response = r#"{"decision":true}{"decision":false}"#;
        assert!(ask(response.to_owned()).await.is_err());
    }

    #[tokio::test]
    async fn too_large() {
        let long = 2 << 20;
        assert!(
            ask(format!(
                r#"{{"decision":true,"context":"{}"}}"#,
                "a".repeat(long)
            ))
            .await
            .is_err()
        );
    }

    #[tokio::test]
    async fn cut_off() {
        let long = 2 << 20;
        assert!(
            ask(format!(r#"{{"decision":true}}{}x"#, " ".repeat(long)))
                .await
                .is_err()
        );
    }
}

#[tokio::test]
async fn evaluate_all_asks_for_every_answer() {
    let engine = engine();
    let got = decider(&engine).ask_evaluations(&two(), false).await;
    assert_eq!(allowed(&got.unwrap()), [true, false]);
    assert!(engine.body(0).contains("execute_all"));
}

/// A source of a DPoP-bound token.
struct Bound(ZitadelDPoPSender);

#[async_trait]
impl ZitadelTokenSource for Bound {
    async fn token(&self) -> Result<ZitadelAccessToken> {
        Ok(ZitadelAccessToken::new("at"))
    }

    fn dpop(&self) -> Option<ZitadelDPoPSender> {
        Some(self.0.clone())
    }
}

/// An engine that records how the token came.
#[derive(Clone, Default)]
struct Proofs(Arc<Mutex<Vec<(String, bool)>>>);

#[async_trait]
impl ZitadelHttpClient for Proofs {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let authorization = request.headers()["authorization"].to_str().unwrap();
        let signed = request.headers().contains_key("dpop");
        self.0
            .lock()
            .unwrap()
            .push((authorization.to_owned(), signed));
        Ok(http::Response::new(Bytes::from_static(
            br#"{"decision":true}"#,
        )))
    }
}

#[tokio::test]
async fn a_bound_token_goes_with_a_proof() {
    let engine = Proofs::default();
    let services = crate::testkit::services(engine.clone(), ZitadelFixedClock::at(1000));
    let auth = application(&self::engine());
    let mut builder = ZitadelAuthZenDecider::builder(&auth)
        .token_source(Bound(
            ZitadelDPoPSender::new(crate::testkit::ec_signer()).unwrap(),
        ))
        .endpoint(PDP);
    builder.services = services;
    let answers = builder
        .build()
        .unwrap()
        .ask_evaluations(&[question("a")], false)
        .await
        .unwrap();
    assert!(answers[0].allowed);
    assert_eq!(*engine.0.lock().unwrap(), [("DPoP at".to_owned(), true)]);
}
