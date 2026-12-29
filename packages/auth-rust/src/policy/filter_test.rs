use std::collections::{BTreeMap, VecDeque};
use std::convert::Infallible;
use std::future::{Ready, ready};

use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use tower_service::Service as _;

use super::*;
use crate::auth::ZitadelAuth;
use crate::authzen::{ZitadelAuthZenDecider, ZitadelEvaluation};
use crate::credential::ZitadelAccessToken;
use crate::failure::{Result, ZitadelAuthError};
use crate::permission::ZitadelAnswer;
use crate::policy::endpoint::tests::{
    API, Policy, START, Todos, World, application, call, guarded, guarded_with, list, of, rpc,
    ruled, serve, shared, tokens, world,
};
use crate::policy::{ZitadelCoazEvaluation, ZitadelCoazEvaluator, ZitadelPolicy};
use crate::port::ZitadelHttpClient;
use crate::testkit::ZitadelFakeUser;
use crate::testkit::ZitadelFixedClock;
use crate::token::ZitadelTokenSource;

const LIST: &str =
    r#"{"jsonrpc":"2.0","id":7,"result":{"tools":[{"name":"open"},{"name":"closed"}]}}"#;

/// A body that gives one frame for each part.
struct Parts(VecDeque<Bytes>);

impl Body for Parts {
    type Data = Bytes;
    type Error = Infallible;

    fn poll_frame(
        mut self: Pin<&mut Self>,
        _: &mut Context<'_>,
    ) -> Poll<Option<std::result::Result<Frame<Bytes>, Infallible>>> {
        Poll::Ready(self.0.pop_front().map(|part| Ok(Frame::data(part))))
    }
}

/// Answers every request with the same body, as `rmcp` does when two requests of a session
/// have one `id`, or when it replays a stream for a `GET` with `Last-Event-ID`.
#[derive(Clone)]
struct Always(&'static str, Vec<&'static str>);

impl tower_service::Service<http::Request<ZitadelBody>> for Always {
    type Response = http::Response<Parts>;
    type Error = Infallible;
    type Future = Ready<std::result::Result<Self::Response, Infallible>>;

    fn poll_ready(&mut self, _: &mut Context<'_>) -> Poll<std::result::Result<(), Infallible>> {
        Poll::Ready(Ok(()))
    }

    fn call(&mut self, _: http::Request<ZitadelBody>) -> Self::Future {
        let parts = self.1.iter().map(|p| Bytes::from_static(p.as_bytes()));
        let mut response = http::Response::new(Parts(parts.collect()));
        response
            .headers_mut()
            .insert(header::CONTENT_TYPE, http::HeaderValue::from_static(self.0));
        ready(Ok(response))
    }
}

async fn answered(inner: Always, method: &str, logged_in: bool) -> String {
    let world = serve(&json!({
        "open": ruled(&json!({"public": true})),
        "closed": ruled(&json!({"roles": ["admin"]})),
    }));
    let token = world.token("ada").await;
    let body = format!(r#"{{"jsonrpc":"2.0","id":7,"method":"{method}"}}"#);
    let mut request = http::Request::post(API).header(header::HOST, "mcp.test");
    if logged_in {
        request = request.header(header::AUTHORIZATION, format!("Bearer {token}"));
    }
    let request = request
        .body(http_body_util::Full::new(Bytes::from(body)))
        .unwrap();
    let response = world
        .endpoint
        .over(world.todos.clone(), inner)
        .call(request)
        .await
        .unwrap();
    let status = response.status();
    let body = response.into_body().collect().await.unwrap().to_bytes();
    format!("{} {}", status.as_u16(), String::from_utf8_lossy(&body))
}

/// The names in a list, in order.
fn names(text: &str, member: &str) -> Vec<String> {
    let answer: Value = serde_json::from_str(text).unwrap();
    let entries = answer["result"][member]
        .as_array()
        .unwrap_or_else(|| panic!("{text}"));
    let mut names: Vec<String> = entries
        .iter()
        .map(|e| e["name"].as_str().unwrap().to_owned())
        .collect();
    names.sort();
    names
}

async fn boss(world: &World) -> String {
    let user = ZitadelFakeUser::new("boss")
        .team("acme")
        .role("admin", "acme");
    world.token_of(&user).await
}

mod lists_show_what_the_caller_can_call {
    use super::*;

    /// What the list of one caller shows and hides, without and with a session.
    async fn sees(who: Option<bool>, shows: &[&str], hides: &[&str]) {
        for stateful in [false, true] {
            let world = guarded(stateful, None);
            let token = match who {
                None => None,
                Some(false) => Some(world.token("low").await),
                Some(true) => Some(boss(&world).await),
            };
            let token = token.as_deref();
            let id = if stateful {
                world.open(token).await
            } else {
                String::new()
            };
            let session = [("mcp-session-id", id.as_str())];
            let headers: &[_] = if stateful { &session } else { &[] };
            let (_, _, text) = world
                .request("POST", "/mcp", token, headers, list().into())
                .await;
            for shown in shows {
                assert!(text.contains(&format!("\"{shown}\"")), "{text}");
            }
            for hidden in hides {
                assert!(!text.contains(&format!("\"{hidden}\"")), "{text}");
            }
        }
    }

    #[tokio::test]
    async fn lists_nothing_without_a_token_when_anonymous_listing_is_off() {
        sees(None, &["open", "plain"], &["secret"]).await;
    }

    #[tokio::test]
    async fn a_caller_without_the_role() {
        sees(Some(false), &["open", "plain"], &["secret"]).await;
    }

    #[tokio::test]
    async fn a_caller_with_the_role() {
        sees(Some(true), &["secret"], &[]).await;
    }

    #[tokio::test]
    async fn filters_a_list_that_answers_another_method() {
        let event = "data: {\"result\":{\"tools\":[{\"name\":\"closed\"}]},\"id\":7}\n\n";
        for logged_in in [true, false] {
            for inner in [
                Always("application/json", vec![LIST]),
                Always("text/event-stream", vec![event]),
            ] {
                let got = answered(inner, "ping", logged_in).await;
                assert!(got.starts_with("200 "), "{got}");
                assert!(!got.contains("closed"), "{logged_in}: {got}");
            }
        }
    }

    #[tokio::test]
    async fn filters_a_list_that_a_stateful_transport_replays() {
        // A replayed list that comes in pieces.
        let pieces = vec![
            "id: 1\ndata: {\"result\":{\"tools\":[{\"na",
            "me\":\"open\"},{\"name\":\"closed\"}],\"nextCursor\":\"closed\"}}\n\n",
        ];
        let got = answered(Always("text/event-stream", pieces), "ping", true).await;
        assert_eq!(
            got,
            "200 id: 1\ndata: {\"result\":{\"tools\":[{\"name\":\"open\"}]}}\n\n"
        );
    }

    #[tokio::test]
    async fn an_event_is_read_whole() {
        // An event is read whole, and the rest passes.
        let split = "data: {\"id\":7,\"result\":\ndata: {\"tools\":[{\"name\":\"closed\"}]}}\n\n";
        let got = answered(Always("text/event-stream", vec![split]), "ping", true).await;
        assert!(got.contains("\"tools\":[]"), "{got}");
    }

    #[tokio::test]
    async fn other_events_pass() {
        for same in [
            "id: 0\nretry: 3000\ndata:\n\n: keep alive\n\n",
            "id: 1\ndata: {\"id\":7,\"result\":{}}\n\n",
        ] {
            let got = answered(Always("text/event-stream", vec![same]), "ping", true).await;
            assert_eq!(got, format!("200 {same}"));
        }
    }
}

mod the_policy_filters_lists {
    use super::*;

    /// One list of the boss, with a policy that denies some entries.
    async fn listed(body: String) -> String {
        let policy = Policy::denying(&["tool/plain", "tool/both", "doc/mapped", "list/"]);
        let world = guarded(false, Some(policy));
        let token = boss(&world).await;
        world.send(Some(&token), body).await.1
    }

    #[tokio::test]
    async fn tools() {
        let tools = listed(list()).await;
        // The mapping of onlist reads an argument, so only a call can ask about it.
        assert_eq!(names(&tools, "tools"), ["onlist", "open", "secret"]);
    }

    #[tokio::test]
    async fn resources() {
        let resources = listed(rpc("resources/list", &json!({}))).await;
        assert!(!resources.contains("file:///mapped"), "{resources}");
        assert!(resources.contains("file:///docs/admin"), "{resources}");
    }

    #[tokio::test]
    async fn templates_are_not_asked_about() {
        let templates = listed(rpc("resources/templates/list", &json!({}))).await;
        assert!(templates.contains("file:///items/{name}"), "{templates}");
    }
}

/// Allows the list itself and then answers nothing about its entries.
struct ListsOnly;

#[async_trait::async_trait]
impl ZitadelCoazEvaluator for ListsOnly {
    async fn evaluate(&self, questions: &[ZitadelEvaluation]) -> Result<Vec<ZitadelAnswer>> {
        if questions[0].resource.kind == "mcp_server" {
            return Ok(vec![ZitadelAnswer::new(true, "yes")]);
        }
        Err(ZitadelAuthError::unavailable())
    }
}

mod a_list_without_a_policy_answer_fails {
    use super::*;

    async fn unreadable(content_type: &'static str, body: &'static str) {
        let got = answered(Always(content_type, vec![body]), "tools/list", true).await;
        assert!(!got.contains("closed"), "{got}");
        assert!(got.contains("permission_missing"), "{got}");
    }

    #[tokio::test]
    async fn answers_a_list_with_an_error_when_the_decision_point_is_down() {
        let world = world(Todos::with_tools(&json!({"plain": {}})), false, |b| {
            b.decider(ListsOnly)
        });
        let token = world.token("low").await;
        let (_, text) = world.send(Some(&token), list()).await;
        assert!(!text.contains("\"tools\""), "{text}");
        assert!(
            text.contains("-32603") && text.contains("permission_missing"),
            "{text}"
        );
    }

    #[tokio::test]
    async fn an_unfinished_answer() {
        unreadable(
            "application/json",
            r#"{"result":{"tools":[{"name":"closed"}]}"#,
        )
        .await;
    }

    #[tokio::test]
    async fn a_batch_answer() {
        unreadable(
            "application/json",
            r#"[{"result":{"tools":[{"name":"closed"}]}}]"#,
        )
        .await;
    }

    #[tokio::test]
    async fn an_unreadable_event() {
        unreadable("text/event-stream", "data: {\"tools\": closed\n\n").await;
    }

    #[tokio::test]
    async fn another_content_type() {
        unreadable("text/plain", "closed").await;
    }
}

/// A decision point that stops at the first no, unless it is asked for every answer.
#[derive(Clone, Default)]
struct Stopping {
    complete: bool,
    calls: std::sync::Arc<std::sync::Mutex<Vec<&'static str>>>,
}

impl Stopping {
    fn answers(questions: &[ZitadelEvaluation], stop: bool) -> Vec<ZitadelAnswer> {
        let mut stopped = false;
        questions
            .iter()
            .map(|q| {
                let no = matches!(q.resource.id.as_str(), "both" | "open");
                let allowed = !no && !stopped;
                stopped |= no && stop;
                ZitadelAnswer::new(allowed, "x")
            })
            .collect()
    }
}

#[async_trait::async_trait]
impl ZitadelCoazEvaluator for Stopping {
    async fn evaluate(&self, questions: &[ZitadelEvaluation]) -> Result<Vec<ZitadelAnswer>> {
        self.calls.lock().unwrap().push("evaluate");
        Ok(Self::answers(questions, true))
    }

    async fn evaluate_all(
        &self,
        questions: &[ZitadelEvaluation],
    ) -> Option<Result<Vec<ZitadelAnswer>>> {
        if !self.complete {
            return None;
        }
        self.calls.lock().unwrap().push("evaluate_all");
        Some(Ok(Self::answers(questions, false)))
    }
}

/// A decision point over HTTP that keeps the requests for several answers.
#[derive(Clone, Default)]
struct Decisions(std::sync::Arc<std::sync::Mutex<Vec<Value>>>);

#[async_trait::async_trait]
impl ZitadelHttpClient for Decisions {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let asked: Value = serde_json::from_slice(request.body()).unwrap();
        let answer = match asked["evaluations"].as_array() {
            Some(questions) => {
                let all = vec![json!({"decision": true}); questions.len()];
                self.0.lock().unwrap().push(asked.clone());
                json!({ "evaluations": all })
            }
            None => json!({"decision": true}),
        };
        Ok(http::Response::new(Bytes::from(answer.to_string())))
    }
}

struct Token;

#[async_trait::async_trait]
impl ZitadelTokenSource for Token {
    async fn token(&self) -> Result<ZitadelAccessToken> {
        Ok(ZitadelAccessToken::new("t"))
    }
}

mod a_denial_does_not_hide_the_entries_after_it {
    use super::*;

    /// The tools that the boss sees, and how the engine was asked.
    async fn lists_the_entries_after_a_denied_one(
        complete: bool,
    ) -> (Vec<String>, Vec<&'static str>) {
        let engine = Stopping {
            complete,
            ..Stopping::default()
        };
        let asked = engine.clone();
        let world = guarded_with(false, Some(Policy::default()), |b| b.decider(asked));
        let token = boss(&world).await;
        let (_, text) = world.send(Some(&token), list()).await;
        let calls = engine.calls.lock().unwrap().clone();
        (names(&text, "tools"), calls)
    }

    #[tokio::test]
    async fn the_questions_after_a_no_are_asked_again() {
        let (tools, calls) = lists_the_entries_after_a_denied_one(false).await;
        assert_eq!(tools, ["onlist", "plain", "secret"]);
        // The first call is about the list itself, and every no starts another one.
        assert_eq!(calls, ["evaluate"; 4]);
    }

    #[tokio::test]
    async fn an_engine_that_answers_everything_is_asked_once() {
        let (tools, calls) = lists_the_entries_after_a_denied_one(true).await;
        assert_eq!(tools, ["onlist", "plain", "secret"]);
        assert_eq!(calls, ["evaluate", "evaluate_all"]);
    }

    #[tokio::test]
    async fn the_authzen_decider_is_asked_to_execute_all() {
        let engine = Decisions::default();
        let (_, application) = application(&ZitadelFixedClock::at(START));
        let auth = ZitadelAuth::builder(application.config().clone())
            .http_client(engine.clone())
            .build()
            .unwrap();
        let decider = ZitadelAuthZenDecider::builder(&auth)
            .endpoint("https://pdp.test")
            .token_source(Token)
            .build()
            .unwrap();
        let world = guarded_with(false, Some(Policy::default()), |b| b.decider(decider));
        let token = boss(&world).await;
        let (status, text) = world.send(Some(&token), list()).await;
        assert_eq!(status, 200, "{text}");
        let asked = engine.0.lock().unwrap().clone();
        let [request] = asked.as_slice() else {
            panic!("one request for the list: {asked:?}");
        };
        assert_eq!(request["options"]["evaluations_semantic"], "execute_all");
        assert_eq!(request["evaluations"].as_array().unwrap().len(), 4);
    }
}

/// A server with one entry on each page, and `more` public entries after the first four.
fn paged(more: usize) -> Todos {
    let public = ruled(&json!({"public": true}));
    let mut todos = Todos::with_tools(&json!({
        "a_open": public,
        "b_payroll": ruled(&json!({"roles": ["admin"]})),
        "c_open": public,
        "d_hidden": ruled(&json!({"scopes": ["todos:read"]})),
    }));
    for i in 0..more {
        todos.set_tool(&format!("e{i:03}"), public.clone());
    }
    todos.page = 1;
    todos
}

mod a_filtered_list_is_one_page_without_a_cursor {
    use super::*;

    #[tokio::test]
    async fn without_a_session() {
        let stateless = world(paged(0), false, |b| b);
        let cursor = rpc("tools/list", &json!({"cursor": "3"}));
        for body in [list(), cursor] {
            let (status, text) = stateless.send(None, body).await;
            assert_eq!(status, 200, "{text}");
            assert_eq!(names(&text, "tools"), ["a_open", "c_open"]);
            assert!(!text.contains("nextCursor"), "{text}");
        }
    }

    #[tokio::test]
    async fn in_a_session_with_events() {
        // The same in a session, whose answers are streams of events.
        let todos = paged(0);
        let config = StreamableHttpServerConfig::default().with_allowed_hosts(["mcp.test"]);
        let mut streaming = world(todos.clone(), true, |b| b);
        let service = streaming.endpoint.serve(
            move |_: &http::request::Parts| Ok(todos.hosted()),
            std::sync::Arc::new(LocalSessionManager::default()),
            config,
        );
        streaming.service = service;
        let id = streaming.open(None).await;
        let session = [("mcp-session-id", id.as_str())];
        let (status, _, text) = streaming
            .request("POST", "/mcp", None, &session, list().into())
            .await;
        assert_eq!(status, 200, "{text}");
        assert_eq!(names(&text, "tools"), ["a_open", "c_open"]);
        assert!(!text.contains("nextCursor"), "{text}");
    }
}

#[tokio::test(flavor = "multi_thread")]
async fn filters_lists_that_are_asked_for_at_once_on_a_fresh_stateful_gate() {
    for _ in 0..20 {
        let world = std::sync::Arc::new(world(paged(0), false, |b| b));
        let requests: Vec<_> = (0..16)
            .map(|_| {
                let world = std::sync::Arc::clone(&world);
                tokio::spawn(async move { world.send(None, list()).await.1 })
            })
            .collect();
        for request in requests {
            let text = request.await.unwrap();
            assert!(
                !text.contains("payroll") && !text.contains("hidden"),
                "{text}"
            );
        }
    }
}

// Four entries are on the first pages. 96 more make 100 pages, which is the most.
mod at_most_100_pages_are_read {
    use super::*;

    async fn check(count: usize, served: bool) {
        let world = world(paged(count), false, |b| b);
        let (status, text) = world.send(None, list()).await;
        assert_eq!(status, 200, "{text}");
        assert_eq!(text.contains("\"name\":\"a_open\""), served, "{text}");
        assert_eq!(text.contains("too many pages"), !served, "{text}");
    }

    #[tokio::test]
    async fn a_list_of_100_pages_is_served() {
        check(96, true).await;
    }

    #[tokio::test]
    async fn a_call_after_a_refused_list_is_answered_503() {
        let world = world(paged(97), false, |b| b);
        let body = call("a_open", &json!({}));
        let (status, text) = world.send(None, body).await;
        assert_eq!(status, 503, "{text}");
    }

    #[tokio::test]
    async fn a_prompt_or_resource_call_after_a_refused_list_is_answered_503() {
        let world = world(paged(97), false, |b| b);
        for body in [
            rpc("prompts/get", &json!({"name": "a_open"})),
            rpc("resources/read", &json!({"uri": "item://a_open"})),
        ] {
            let (status, text) = world.send(None, body).await;
            assert_eq!(status, 503, "{text}");
        }
    }

    #[tokio::test]
    async fn a_longer_list_is_refused() {
        check(97, false).await;
    }
}

/// Serves each entry as a tool, prompt, resource and template. A mapped entry asks the policy.
fn entries_world(
    entries: &serde_json::Map<String, Value>,
    policy: Option<Policy>,
    everyone: bool,
) -> World {
    let mut todos = Todos::default();
    let mut rules = Vec::new();
    let mut mappings = Vec::new();
    for (name, entry) in entries {
        // The entries of the policy cases hold `rule` and `mapped`, the others are the rule.
        let (rule, mapped) = if policy.is_some() {
            (&entry["rule"], entry["mapped"] == true)
        } else {
            (entry, false)
        };
        let evaluation = ZitadelCoazEvaluation::new("use", "entry", name.clone());
        let mut meta = ruled(rule);
        if mapped {
            let declared = crate::policy::create(ZitadelPolicy::new().coaz([evaluation.clone()])).0;
            meta.as_object_mut().unwrap().extend(declared);
        }
        todos.set_tool(name, meta.clone());
        todos.prompts.insert(name.clone(), meta);
        let resource = format!("item://{name}");
        let template = format!("item://{name}/{{id}}");
        todos.resources.insert(resource.clone(), json!({}));
        todos.templates.insert(template.clone(), json!({}));
        for address in [resource, template] {
            todos.names.insert(address.clone(), name.clone());
            if mapped {
                mappings.push((address.clone(), evaluation.clone()));
            }
            if !rule.is_null() {
                rules.push((address, ZitadelPolicy::read(rule).unwrap()));
            } else if !mapped {
                rules.push((address, ZitadelPolicy::new()));
            }
        }
    }
    todos.rules = rules;
    if policy.is_some() {
        todos.mappings = mappings;
    }
    world(todos, false, |b| {
        let b = b.visible_to_everyone(everyone);
        match policy {
            Some(policy) => b.decider(policy),
            None => b,
        }
    })
}

/// Asks for every list and compares the names in it.
async fn expect_lists(world: &World, token: Option<&str>, want: &Value) {
    let want: Vec<String> = serde_json::from_value(want.clone()).unwrap();
    for (method, member) in [
        ("tools/list", "tools"),
        ("prompts/list", "prompts"),
        ("resources/list", "resources"),
        ("resources/templates/list", "resourceTemplates"),
    ] {
        let (status, text) = world.send(token, rpc(method, &json!({}))).await;
        assert_eq!(status, 200, "{method}: {text}");
        assert_eq!(names(&text, member), want, "{method}");
    }
}

#[tokio::test]
async fn lists_with_the_gate_to_each_caller() {
    let vectors = shared();
    let visibility = &vectors["visibility"];
    let entries = visibility["entries"].as_object().unwrap();
    for everyone in [false, true] {
        let world = entries_world(entries, None, everyone);
        let tokens: BTreeMap<_, _> = tokens(&world, &vectors).await;
        let mut lists = 0;
        for case in json_mcp_gate()
            .pointer("/visibility/lists")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            if case["visibleToEveryone"] != everyone {
                continue;
            }
            lists += 1;
            expect_lists(&world, of(&tokens, &case["caller"]), &case["names"]).await;
        }
        assert_eq!(lists, 3);
    }
}

#[tokio::test]
async fn answers_a_call_of_each_tool_by_each_caller_with_its_status() {
    let vectors = shared();
    let visibility = &vectors["visibility"];
    let entries = visibility["entries"].as_object().unwrap();
    for everyone in [false, true] {
        let world = entries_world(entries, None, everyone);
        let tokens: BTreeMap<_, _> = tokens(&world, &vectors).await;
        for case in json_mcp_gate()
            .pointer("/visibility/calls")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let body = call(case["tool"].as_str().unwrap(), &json!({}));
            let (status, text) = world.send(of(&tokens, &case["caller"]), body).await;
            assert_eq!(
                u64::from(status),
                case["status"],
                "{everyone} {case}: {text}"
            );
        }
    }
}

#[tokio::test]
async fn answers_the_broken_rule_with_500() {
    let malformed = json_mcp_gate()
        .pointer("/visibility/malformed")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone();
    let todos = Todos::default();
    for (i, rule) in malformed.iter().enumerate() {
        todos.set_tool(&format!("malformed{i}"), ruled(rule));
    }
    let world = world(todos, false, |b| b);
    let ada = world.token("ada").await;
    for (i, rule) in malformed.iter().enumerate() {
        let body = call(&format!("malformed{i}"), &json!({}));
        let (status, text) = world.send(Some(&ada), body).await;
        assert_eq!(status, 500, "{rule}: {text}");
    }
}

#[tokio::test]
async fn lists_with_the_gate_to_a_caller_without_a_token() {
    let vectors = shared();
    let cases = &vectors["policy"];
    let entries = cases["entries"].as_object().unwrap();
    for case in json_mcp_gate()
        .pointer("/policy/anonymousLists")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let policy = Policy::default();
        let everyone = case["visibleToEveryone"].as_bool().unwrap();
        let world = entries_world(entries, Some(policy.clone()), everyone);
        expect_lists(&world, None, &case["names"]).await;
        for answer in json_mcp_gate()
            .pointer("/policy/anonymousCalls")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let body = call(answer["name"].as_str().unwrap(), &json!({}));
            let (status, text) = world.send(None, body).await;
            assert_eq!(u64::from(status), answer["status"], "{answer}: {text}");
        }
        assert!(policy.asked().is_empty(), "{:?}", policy.asked());
    }
}

fn json_mcp_gate() -> serde_json::Value {
    serde_json::json!({ "callers": serde_json::json!({ "ada": serde_json::json!({ "team": serde_json::Value::from("acme"), "roles": serde_json::Value::Array(vec![]), "scopes": serde_json::Value::Array(vec![]) }), "boss": serde_json::json!({ "team": serde_json::Value::from("acme"), "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]), "scopes": serde_json::Value::Array(vec![serde_json::Value::from("todos:delete")]) }) }), "visibility": serde_json::json!({ "entries": serde_json::json!({ "open": serde_json::json!({ "public": serde_json::Value::Bool(true) }), "plain": serde_json::Value::Null, "admin": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "admin_shown": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]), "visibleToEveryone": serde_json::Value::Bool(true) }), "admin_hidden": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]), "visibleToEveryone": serde_json::Value::Bool(false) }), "team_shown": serde_json::json!({ "team": serde_json::json!({ "required": serde_json::Value::Bool(true) }), "visibleToEveryone": serde_json::Value::Bool(true) }), "scoped": serde_json::json!({ "scopes": serde_json::Value::Array(vec![serde_json::Value::from("todos:delete")]) }), "plain_shown": serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true) }) }), "lists": serde_json::Value::Array(vec![serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false), "caller": serde_json::Value::Null, "names": serde_json::Value::Array(vec![serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false), "caller": serde_json::Value::from("ada"), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false), "caller": serde_json::Value::from("boss"), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_hidden"), serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true), "caller": serde_json::Value::Null, "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true), "caller": serde_json::Value::from("ada"), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true), "caller": serde_json::Value::from("boss"), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_hidden"), serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) })]), "calls": serde_json::Value::Array(vec![serde_json::json!({ "caller": serde_json::Value::Null, "tool": serde_json::Value::from("admin_shown"), "status": serde_json::Value::from(401) }), serde_json::json!({ "caller": serde_json::Value::Null, "tool": serde_json::Value::from("plain_shown"), "status": serde_json::Value::from(401) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "tool": serde_json::Value::from("admin_shown"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "tool": serde_json::Value::from("admin"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "tool": serde_json::Value::from("plain_shown"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("boss"), "tool": serde_json::Value::from("admin_shown"), "status": serde_json::Value::from(200) })]), "malformed": serde_json::Value::Array(vec![serde_json::json!({ "visibleToEveryone": serde_json::Value::from("yes") }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Null }), serde_json::json!({ "public": serde_json::Value::Bool(true), "visibleToEveryone": serde_json::Value::Bool(true) })]) }), "policy": serde_json::json!({ "entries": serde_json::json!({ "open": serde_json::json!({ "rule": serde_json::json!({ "public": serde_json::Value::Bool(true) }) }), "plain": serde_json::json!({}), "mapped": serde_json::json!({ "mapped": serde_json::Value::Bool(true) }), "public_mapped": serde_json::json!({ "rule": serde_json::json!({ "public": serde_json::Value::Bool(true) }), "mapped": serde_json::Value::Bool(true) }), "mapped_shown": serde_json::json!({ "rule": serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true) }), "mapped": serde_json::Value::Bool(true) }), "admin": serde_json::json!({ "rule": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }) }), "admin_shown": serde_json::json!({ "rule": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]), "visibleToEveryone": serde_json::Value::Bool(true) }) }), "plain_hidden": serde_json::json!({ "rule": serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false) }) }) }), "anonymousLists": serde_json::Value::Array(vec![serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin_shown"), serde_json::Value::from("mapped_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_shown"), serde_json::Value::from("mapped"), serde_json::Value::from("mapped_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("public_mapped")]) })]), "anonymousCalls": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("plain"), "status": serde_json::Value::from(401) }), serde_json::json!({ "name": serde_json::Value::from("mapped"), "status": serde_json::Value::from(401) }), serde_json::json!({ "name": serde_json::Value::from("public_mapped"), "status": serde_json::Value::from(401) }), serde_json::json!({ "name": serde_json::Value::from("mapped_shown"), "status": serde_json::Value::from(401) }), serde_json::json!({ "name": serde_json::Value::from("open"), "status": serde_json::Value::from(200) })]) }), "sessions": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("the first token claims a session without one"), "opener": serde_json::Value::Null, "requests": serde_json::Value::Array(vec![serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "method": serde_json::Value::from("tools/call"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("boss"), "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(404) }), serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(404) }), serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/call"), "status": serde_json::Value::from(401) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "method": serde_json::Value::from("tools/call"), "status": serde_json::Value::from(200) })]) }), serde_json::json!({ "name": serde_json::Value::from("a session opened with a token"), "opener": serde_json::Value::from("ada"), "requests": serde_json::Value::Array(vec![serde_json::json!({ "caller": serde_json::Value::from("boss"), "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(404) }), serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(404) }), serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/call"), "status": serde_json::Value::from(401) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(200) })]) })]), "streams": serde_json::Value::Array(vec![serde_json::json!({ "opener": serde_json::Value::Null, "caller": serde_json::Value::Null, "method": serde_json::Value::from("GET"), "status": serde_json::Value::from(200) }), serde_json::json!({ "opener": serde_json::Value::Null, "caller": serde_json::Value::Null, "method": serde_json::Value::from("DELETE"), "status": serde_json::Value::from(204) }), serde_json::json!({ "opener": serde_json::Value::from("ada"), "caller": serde_json::Value::Null, "method": serde_json::Value::from("GET"), "status": serde_json::Value::from(404) }), serde_json::json!({ "opener": serde_json::Value::from("ada"), "caller": serde_json::Value::Null, "method": serde_json::Value::from("DELETE"), "status": serde_json::Value::from(404) }), serde_json::json!({ "opener": serde_json::Value::from("ada"), "caller": serde_json::Value::from("boss"), "method": serde_json::Value::from("DELETE"), "status": serde_json::Value::from(404) })]), "uris": serde_json::json!({ "resources": serde_json::json!({ "https://tools.example/secret": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "note://vault/secret": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "file:///docs/admin": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "http://tools.example/plain": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "https://[::1]/secret": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "doc://list": serde_json::Value::Null }), "templates": serde_json::Value::Array(vec![serde_json::Value::from("doc://{+path}"), serde_json::Value::from("https://{+rest}"), serde_json::Value::from("http://{+rest}"), serde_json::Value::from("note://{+rest}"), serde_json::Value::from("file://{+rest}")]), "cases": serde_json::Value::Array(vec![serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("doc://a%20b"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("doc://a%3Ab"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("doc://list"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("doc://list?page=2"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example/other"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("boss"), "uri": serde_json::Value::from("https://tools.example/secret"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example./secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://u@tools.example/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example:443/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://u@tools.example.:443/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example:/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example:0443/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("file://u@/docs/admin"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://u:pw@tools.example/secret/"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("http://tools.example:80/plain"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://[::1]:443/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example:8443/secret"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example.org/secret"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("note://vault./secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("note://u@vault/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("note://vault/other"), "status": serde_json::Value::from(200) })]) }), "noAnonymousListing": serde_json::json!({ "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(401) }), "addresses": serde_json::Value::Array(vec![serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com:443/mcp"), "allowed": serde_json::Value::Array(vec![]), "host": serde_json::Value::from("tools.example.com"), "origin": serde_json::Value::from("https://tools.example.com"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com/mcp"), "allowed": serde_json::Value::Array(vec![]), "host": serde_json::Value::from("tools.example.com:443"), "origin": serde_json::Value::from("https://tools.example.com:443"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("http://localhost:80/mcp"), "allowed": serde_json::Value::Array(vec![]), "host": serde_json::Value::from("localhost"), "origin": serde_json::Value::from("http://localhost"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com/mcp"), "allowed": serde_json::Value::Array(vec![serde_json::Value::from("https://app.example.com:443")]), "host": serde_json::Value::from("tools.example.com"), "origin": serde_json::Value::from("https://app.example.com"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com/mcp"), "allowed": serde_json::Value::Array(vec![serde_json::Value::from("http://app.example.com")]), "host": serde_json::Value::from("tools.example.com"), "origin": serde_json::Value::from("http://app.example.com:80"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com/mcp"), "allowed": serde_json::Value::Array(vec![serde_json::Value::from("https://app.example.com:8443")]), "host": serde_json::Value::from("tools.example.com"), "origin": serde_json::Value::from("https://app.example.com"), "status": serde_json::Value::from(403) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com:443/mcp"), "allowed": serde_json::Value::Array(vec![]), "host": serde_json::Value::from("other.example.com"), "origin": serde_json::Value::from("https://tools.example.com"), "status": serde_json::Value::from(421) })]) })
}

mod a_visible_entry_still_asks {
    use super::*;

    #[tokio::test]
    async fn hides_an_entry_with_a_mapping_that_no_decision_point_can_check() {
        let evaluation = ZitadelCoazEvaluation::new("use", "entry", "mapped");
        let declared = crate::policy::create(ZitadelPolicy::new().coaz([evaluation])).0;
        let mut meta = ruled(&json!({"public": true}));
        meta.as_object_mut().unwrap().extend(declared);
        let todos = Todos::default();
        todos.set_tool("mapped", meta);
        let world = world(todos, false, |b| b.visible_to_everyone(true));
        let (status, text) = world.send(None, list()).await;
        assert_eq!(status, 200, "{text}");
        assert!(
            !names(&text, "tools").contains(&"mapped".to_owned()),
            "{text}"
        );
    }

    #[tokio::test]
    async fn prompts_and_resources_stay_refused_when_visible() {
        let entries = json!({"shown": {"roles": ["admin"]}});
        let world = entries_world(entries.as_object().unwrap(), None, true);
        let token = world.token("low").await;
        for body in [
            rpc("prompts/get", &json!({"name": "shown"})),
            rpc("resources/read", &json!({"uri": "item://shown"})),
        ] {
            let (status, _) = world.send(None, body.clone()).await;
            assert_eq!(status, 401, "{body}");
            let (status, _) = world.send(Some(&token), body.clone()).await;
            assert_eq!(status, 403, "{body}");
        }
    }
}
