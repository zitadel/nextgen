use std::collections::{BTreeMap, VecDeque};
use std::convert::Infallible;
use std::future::{Ready, ready};

use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use tower_service::Service as _;

use super::*;
use crate::policy::ZitadelPolicy;
use crate::policy::endpoint::tests::{
    API, Todos, World, call, guarded, list, of, rpc, ruled, serve, shared, tokens, world,
};
use crate::testkit::ZitadelFakeUser;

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
            let world = guarded(stateful);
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

mod an_unreadable_answer_is_refused {
    use super::*;

    async fn unreadable(content_type: &'static str, body: &'static str) {
        let got = answered(Always(content_type, vec![body]), "tools/list", true).await;
        assert!(!got.contains("closed"), "{got}");
        assert!(got.contains("permission_missing"), "{got}");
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

/// Serves each entry as a tool, prompt, resource and template.
fn entries_world(entries: &serde_json::Map<String, Value>, everyone: bool) -> World {
    let mut todos = Todos::default();
    let mut rules = Vec::new();
    for (name, rule) in entries {
        let meta = ruled(rule);
        todos.set_tool(name, meta.clone());
        todos.prompts.insert(name.clone(), meta);
        let resource = format!("item://{name}");
        let template = format!("item://{name}/{{id}}");
        todos.resources.insert(resource.clone(), json!({}));
        todos.templates.insert(template.clone(), json!({}));
        for address in [resource, template] {
            todos.names.insert(address.clone(), name.clone());
            if rule.is_null() {
                rules.push((address, ZitadelPolicy::new()));
            } else {
                rules.push((address, ZitadelPolicy::read(rule).unwrap()));
            }
        }
    }
    todos.rules = rules;
    world(todos, false, |b| b.visible_to_everyone(everyone))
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
        let world = entries_world(entries, everyone);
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
        let world = entries_world(entries, everyone);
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

fn json_mcp_gate() -> serde_json::Value {
    serde_json::json!({ "callers": serde_json::json!({ "ada": serde_json::json!({ "team": serde_json::Value::from("acme"), "roles": serde_json::Value::Array(vec![]), "scopes": serde_json::Value::Array(vec![]) }), "boss": serde_json::json!({ "team": serde_json::Value::from("acme"), "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]), "scopes": serde_json::Value::Array(vec![serde_json::Value::from("todos:delete")]) }) }), "visibility": serde_json::json!({ "entries": serde_json::json!({ "open": serde_json::json!({ "public": serde_json::Value::Bool(true) }), "plain": serde_json::Value::Null, "admin": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "admin_shown": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]), "visibleToEveryone": serde_json::Value::Bool(true) }), "admin_hidden": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]), "visibleToEveryone": serde_json::Value::Bool(false) }), "team_shown": serde_json::json!({ "team": serde_json::json!({ "required": serde_json::Value::Bool(true) }), "visibleToEveryone": serde_json::Value::Bool(true) }), "scoped": serde_json::json!({ "scopes": serde_json::Value::Array(vec![serde_json::Value::from("todos:delete")]) }), "plain_shown": serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true) }) }), "lists": serde_json::Value::Array(vec![serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false), "caller": serde_json::Value::Null, "names": serde_json::Value::Array(vec![serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false), "caller": serde_json::Value::from("ada"), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(false), "caller": serde_json::Value::from("boss"), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_hidden"), serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true), "caller": serde_json::Value::Null, "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true), "caller": serde_json::Value::from("ada"), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Bool(true), "caller": serde_json::Value::from("boss"), "names": serde_json::Value::Array(vec![serde_json::Value::from("admin"), serde_json::Value::from("admin_hidden"), serde_json::Value::from("admin_shown"), serde_json::Value::from("open"), serde_json::Value::from("plain"), serde_json::Value::from("plain_shown"), serde_json::Value::from("scoped"), serde_json::Value::from("team_shown")]) })]), "calls": serde_json::Value::Array(vec![serde_json::json!({ "caller": serde_json::Value::Null, "tool": serde_json::Value::from("admin_shown"), "status": serde_json::Value::from(401) }), serde_json::json!({ "caller": serde_json::Value::Null, "tool": serde_json::Value::from("plain_shown"), "status": serde_json::Value::from(401) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "tool": serde_json::Value::from("admin_shown"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "tool": serde_json::Value::from("admin"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "tool": serde_json::Value::from("plain_shown"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("boss"), "tool": serde_json::Value::from("admin_shown"), "status": serde_json::Value::from(200) })]), "malformed": serde_json::Value::Array(vec![serde_json::json!({ "visibleToEveryone": serde_json::Value::from("yes") }), serde_json::json!({ "visibleToEveryone": serde_json::Value::Null }), serde_json::json!({ "public": serde_json::Value::Bool(true), "visibleToEveryone": serde_json::Value::Bool(true) })]) }), "sessions": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("the first token claims a session without one"), "opener": serde_json::Value::Null, "requests": serde_json::Value::Array(vec![serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "method": serde_json::Value::from("tools/call"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("boss"), "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(404) }), serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(404) }), serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/call"), "status": serde_json::Value::from(401) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "method": serde_json::Value::from("tools/call"), "status": serde_json::Value::from(200) })]) }), serde_json::json!({ "name": serde_json::Value::from("a session opened with a token"), "opener": serde_json::Value::from("ada"), "requests": serde_json::Value::Array(vec![serde_json::json!({ "caller": serde_json::Value::from("boss"), "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(404) }), serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(404) }), serde_json::json!({ "caller": serde_json::Value::Null, "method": serde_json::Value::from("tools/call"), "status": serde_json::Value::from(401) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(200) })]) })]), "streams": serde_json::Value::Array(vec![serde_json::json!({ "opener": serde_json::Value::Null, "caller": serde_json::Value::Null, "method": serde_json::Value::from("GET"), "status": serde_json::Value::from(200) }), serde_json::json!({ "opener": serde_json::Value::Null, "caller": serde_json::Value::Null, "method": serde_json::Value::from("DELETE"), "status": serde_json::Value::from(204) }), serde_json::json!({ "opener": serde_json::Value::from("ada"), "caller": serde_json::Value::Null, "method": serde_json::Value::from("GET"), "status": serde_json::Value::from(404) }), serde_json::json!({ "opener": serde_json::Value::from("ada"), "caller": serde_json::Value::Null, "method": serde_json::Value::from("DELETE"), "status": serde_json::Value::from(404) }), serde_json::json!({ "opener": serde_json::Value::from("ada"), "caller": serde_json::Value::from("boss"), "method": serde_json::Value::from("DELETE"), "status": serde_json::Value::from(404) })]), "uris": serde_json::json!({ "resources": serde_json::json!({ "https://tools.example/secret": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "note://vault/secret": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "file:///docs/admin": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "http://tools.example/plain": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "https://[::1]/secret": serde_json::json!({ "roles": serde_json::Value::Array(vec![serde_json::Value::from("admin")]) }), "doc://list": serde_json::Value::Null }), "templates": serde_json::Value::Array(vec![serde_json::Value::from("doc://{+path}"), serde_json::Value::from("https://{+rest}"), serde_json::Value::from("http://{+rest}"), serde_json::Value::from("note://{+rest}"), serde_json::Value::from("file://{+rest}")]), "cases": serde_json::Value::Array(vec![serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("doc://a%20b"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("doc://a%3Ab"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("doc://list"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("doc://list?page=2"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example/other"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("boss"), "uri": serde_json::Value::from("https://tools.example/secret"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example./secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://u@tools.example/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example:443/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://u@tools.example.:443/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example:/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example:0443/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("file://u@/docs/admin"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://u:pw@tools.example/secret/"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("http://tools.example:80/plain"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://[::1]:443/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example:8443/secret"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("https://tools.example.org/secret"), "status": serde_json::Value::from(200) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("note://vault./secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("note://u@vault/secret"), "status": serde_json::Value::from(403) }), serde_json::json!({ "caller": serde_json::Value::from("ada"), "uri": serde_json::Value::from("note://vault/other"), "status": serde_json::Value::from(200) })]) }), "noAnonymousListing": serde_json::json!({ "method": serde_json::Value::from("tools/list"), "status": serde_json::Value::from(401) }), "addresses": serde_json::Value::Array(vec![serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com:443/mcp"), "allowed": serde_json::Value::Array(vec![]), "host": serde_json::Value::from("tools.example.com"), "origin": serde_json::Value::from("https://tools.example.com"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com/mcp"), "allowed": serde_json::Value::Array(vec![]), "host": serde_json::Value::from("tools.example.com:443"), "origin": serde_json::Value::from("https://tools.example.com:443"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("http://localhost:80/mcp"), "allowed": serde_json::Value::Array(vec![]), "host": serde_json::Value::from("localhost"), "origin": serde_json::Value::from("http://localhost"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com/mcp"), "allowed": serde_json::Value::Array(vec![serde_json::Value::from("https://app.example.com:443")]), "host": serde_json::Value::from("tools.example.com"), "origin": serde_json::Value::from("https://app.example.com"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com/mcp"), "allowed": serde_json::Value::Array(vec![serde_json::Value::from("http://app.example.com")]), "host": serde_json::Value::from("tools.example.com"), "origin": serde_json::Value::from("http://app.example.com:80"), "status": serde_json::Value::from(204) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com/mcp"), "allowed": serde_json::Value::Array(vec![serde_json::Value::from("https://app.example.com:8443")]), "host": serde_json::Value::from("tools.example.com"), "origin": serde_json::Value::from("https://app.example.com"), "status": serde_json::Value::from(403) }), serde_json::json!({ "resource": serde_json::Value::from("https://tools.example.com:443/mcp"), "allowed": serde_json::Value::Array(vec![]), "host": serde_json::Value::from("other.example.com"), "origin": serde_json::Value::from("https://tools.example.com"), "status": serde_json::Value::from(421) })]) })
}

mod visible_entries {
    use super::*;

    #[tokio::test]
    async fn prompts_and_resources_stay_refused_when_visible() {
        let entries = json!({"shown": {"roles": ["admin"]}});
        let world = entries_world(entries.as_object().unwrap(), true);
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

mod a_replayed_list_is_decided_like_a_list {
    use super::*;
    use crate::policy::endpoint::tests::the_decider_of_the_application::{Verdict, deciding};

    const TOOLS: &str = r#"{"jsonrpc":"2.0","id":7,"result":{"tools":[{"name":"plain"},{"name":"admin"},{"name":"scoped"}]}}"#;

    async fn replayed(
        world: &World,
        token: &str,
        content: &'static str,
        body: &'static str,
    ) -> String {
        let request = http::Request::post(API)
            .header(header::HOST, "mcp.test")
            .header(header::AUTHORIZATION, format!("Bearer {token}"))
            .body(http_body_util::Full::new(Bytes::from(
                r#"{"jsonrpc":"2.0","id":7,"method":"ping"}"#,
            )))
            .unwrap();
        let response = world
            .endpoint
            .over(world.todos.clone(), Always(content, vec![body]))
            .call(request)
            .await
            .unwrap();
        let bytes = response.into_body().collect().await.unwrap().to_bytes();
        String::from_utf8_lossy(&bytes).into_owned()
    }

    #[tokio::test]
    async fn keeps_a_role_that_the_caller_holds_without_a_decider() {
        let world = serve(&json!({
            "plain": ruled(&json!({})),
            "admin": ruled(&json!({"roles": ["admin"]})),
            "scoped": ruled(&json!({"scopes": ["todos:delete"]})),
        }));
        let token = boss(&world).await;
        let text = replayed(&world, &token, "application/json", TOOLS).await;
        assert_eq!(
            names(&text, "tools"),
            ["admin", "plain", "scoped"],
            "{text}"
        );
    }

    #[tokio::test]
    async fn hides_a_role_and_a_scope_that_the_decider_refuses() {
        let world = deciding(Verdict::Deny);
        let token = boss(&world).await;
        let text = replayed(&world, &token, "application/json", TOOLS).await;
        assert_eq!(names(&text, "tools"), ["plain"], "{text}");
    }

    #[tokio::test]
    async fn decides_every_list_of_a_stream() {
        let world = deciding(Verdict::Deny);
        let token = boss(&world).await;
        let events = "data: {\"jsonrpc\":\"2.0\",\"id\":7,\"result\":{\"tools\":[{\"name\":\"admin\"}]}}\n\n\
                      data: {\"jsonrpc\":\"2.0\",\"id\":8,\"result\":{\"tools\":[{\"name\":\"plain\"},{\"name\":\"scoped\"}]}}\n\n";
        let text = replayed(&world, &token, "text/event-stream", events).await;
        assert!(!text.contains("\"admin\""), "{text}");
        assert!(text.contains("\"plain\""), "{text}");
        assert!(!text.contains("\"scoped\""), "{text}");
    }
}
