use std::sync::{Arc, Mutex};

use super::*;
use crate::authzen::ZitadelCelSubset;
use crate::dialect::{ZitadelDialect, ZitadelV4Dialect};
use crate::jose::ZitadelClaims;
use crate::policy::endpoint::tests::{
    API, Policy, Spans, Todos, World, call, guarded, list, rpc, world,
};

/// Allows or denies every question, or gives no answer, and keeps the first request.
#[derive(Clone, Default)]
struct Engine {
    allow: Arc<Mutex<bool>>,
    down: Arc<Mutex<bool>>,
    asked: Arc<Mutex<Vec<ZitadelEvaluation>>>,
}

#[async_trait]
impl ZitadelCoazEvaluator for Engine {
    async fn evaluate(&self, questions: &[ZitadelEvaluation]) -> Result<Vec<ZitadelAnswer>> {
        let mut asked = self.asked.lock().unwrap();
        if asked.is_empty() {
            asked.extend_from_slice(questions);
        }
        if *self.down.lock().unwrap() {
            return Err(ZitadelAuthError::unavailable());
        }
        let allow = *self.allow.lock().unwrap();
        Ok(questions
            .iter()
            .map(|_| ZitadelAnswer::new(allow, "x"))
            .collect())
    }
}

fn wire(evaluation: ZitadelCoazEvaluation) -> Value {
    Value::Object(crate::policy::create(ZitadelPolicy::new().coaz([evaluation])).0)
}

mod coaz {
    use super::*;

    struct Asked {
        world: World,
        engine: Engine,
        ada: String,
    }

    impl Asked {
        async fn new() -> Self {
            let refund =
                ZitadelCoazEvaluation::new("can_refund", "invoice", "$params.arguments.invoice")
                    .context("note", "$$5")
                    .context("agent", "$token.?nothing");
            let bad = ZitadelCoazEvaluation::new("x", "t", "$size(params)");
            let todos = Todos::with_tools(&json!({
                "refund": wire(refund),
                "plain": {},
                "bad": wire(bad),
            }));
            let engine = Engine::default();
            let world = world(todos, false, |b| b.decider(engine.clone()));
            let ada = world.token("ada").await;
            Self { world, engine, ada }
        }

        /// The answer of a call, and the questions that the engine got for it.
        async fn ask(
            &self,
            body: String,
            allow: bool,
            down: bool,
        ) -> (u16, String, Vec<ZitadelEvaluation>) {
            *self.engine.allow.lock().unwrap() = allow;
            *self.engine.down.lock().unwrap() = down;
            self.engine.asked.lock().unwrap().clear();
            let (status, text) = self.world.send(Some(&self.ada), body).await;
            (status, text, self.engine.asked.lock().unwrap().clone())
        }

        /// The call is refused with a JSON-RPC error.
        async fn refuses(&self, body: String, down: bool, code: &str) {
            let (status, text, _) = self.ask(body, false, down).await;
            assert_eq!(status, 200, "{text}");
            assert!(text.contains(code), "{text}");
            assert!(!text.contains("caller="), "{text}");
        }
    }

    #[tokio::test]
    async fn asks_the_declared_mapping_of_a_tool_filled_from_the_call() {
        let it = Asked::new().await;
        let body = call("refund", &json!({"invoice": "$token.sub"}));
        let (_, text, asked) = it.ask(body, true, false).await;
        assert!(text.contains("caller=ada"), "{text}");
        let question = &asked[0];
        assert_eq!(question.action, "can_refund");
        assert_eq!(question.resource.id, "$token.sub");
        assert_eq!(question.subject.id, "ada");
        assert_eq!(
            Value::Object(question.context.clone()),
            json!({"note": "$5"})
        );
    }

    #[tokio::test]
    async fn asks_the_default_question_of_a_call() {
        let it = Asked::new().await;
        let (_, _, asked) = it.ask(call("plain", &json!({})), true, false).await;
        let got = &asked[0];
        assert_eq!(
            (
                got.action.as_str(),
                got.resource.kind.as_str(),
                got.resource.id.as_str()
            ),
            ("tools/call", "tool", "plain")
        );
        let (_, _, asked) = it.ask(list(), true, false).await;
        assert_eq!(asked[0].resource.kind, "mcp_server");
        assert_eq!(asked[0].resource.id, API);
    }

    #[tokio::test]
    async fn a_no_refuses_and_the_span_says_why() {
        let it = Asked::new().await;
        Spans::install();
        it.refuses(call("plain", &json!({})), false, "-32001").await;
        assert_eq!(Spans::last().as_deref(), Some("permission_missing"));
    }

    #[tokio::test]
    async fn an_unknown_method_is_refused() {
        let it = Asked::new().await;
        it.refuses(rpc("things/do", &json!({})), false, "-32001")
            .await;
    }

    #[tokio::test]
    async fn answers_a_mapping_that_cannot_be_filled_with_32602() {
        let it = Asked::new().await;
        it.refuses(call("refund", &json!({})), false, "-32602")
            .await;
    }

    #[tokio::test]
    async fn an_engine_that_is_down_refuses() {
        let it = Asked::new().await;
        it.refuses(call("plain", &json!({})), true, "-32603").await;
    }

    #[tokio::test]
    async fn an_expression_outside_the_subset() {
        let it = Asked::new().await;
        let (status, text, _) = it.ask(call("bad", &json!({})), true, false).await;
        assert_eq!(status, 500, "{text}");
    }

    #[tokio::test]
    async fn refuses_a_malformed_mapping() {
        let broken = json!({"evaluation": {"action": {"name": "a"}}});
        let todos = Todos::with_tools(&json!({"broken": {KEY: broken}}));
        let engine = Engine::default();
        let world = world(todos, false, |b| b.decider(engine.clone()));
        let ada = world.token("ada").await;
        let (status, text) = world.send(Some(&ada), call("broken", &json!({}))).await;
        assert_eq!(status, 500, "{text}");
    }

    #[tokio::test]
    async fn a_ping_is_not_asked() {
        let it = Asked::new().await;
        let (_, text, asked) = it.ask(rpc("ping", &json!({})), false, false).await;
        assert!(!text.contains("-32001") && asked.is_empty(), "{text}");
    }

    #[test]
    fn a_mapping_that_cannot_be_filled_later() {
        // Mappings that cannot be filled later are refused.
        let subject = json!({"type": "identity", "id": "$token.sub"});
        for wrong in [
            json!({}),
            json!({"evaluation": {"action": {"name": "a"}}}),
            json!({"evaluation": {"action": {"name": "a"}, "resource": {}, "for_each": "x"}}),
            json!({"evaluation": {"action": {"name": "a"}, "resource": {"id": "$size(token)"}}}),
            json!({"evaluations": []}),
            json!({"evaluations": [{"subject": subject, "action": {"name": "a"},
            "resource": {"type": "t", "id": "1"}}]}),
        ] {
            let meta = MetaObject(Map::from_iter([(KEY.to_owned(), wrong.clone())]));
            assert!(mapping(Some(&meta), &ZitadelCelSubset).is_err(), "{wrong}");
        }
    }

    #[tokio::test]
    async fn a_mapping_cannot_name_another_subject() {
        let it = Asked::new().await;
        // A mapping cannot name another subject.
        let other = json!({"evaluation": {"subject": {"type": "identity", "id": "bob"},
        "action": {"name": "a"}, "resource": {"type": "t", "id": "1"}}});
        it.world.todos.set_tool("plain", json!({ KEY: other }));
        let (_, text, asked) = it.ask(call("plain", &json!({})), true, false).await;
        assert!(
            text.contains("config_invalid") && asked.is_empty(),
            "{text}"
        );
    }

    #[tokio::test]
    async fn refuses_the_number_that_is_no_exact_id() {
        let it = Asked::new().await;
        for value in [
            json!(1.5),
            json!(1e-7),
            json!(9_007_199_254_740_992_u64),
            json!(1e21),
            json!(1e30),
        ] {
            let body = call("refund", &json!({"invoice": value}));
            let (_, _, asked) = it.ask(body, true, false).await;
            assert!(asked.is_empty(), "{value}");
        }
    }

    #[tokio::test]
    async fn a_numeric_id_is_written_as_text() {
        let it = Asked::new().await;
        for (value, text) in [
            (json!(1.0), "1"),
            (json!(1e3), "1000"),
            (json!(-0.0), "0"),
            (json!(-7), "-7"),
            (json!(9_007_199_254_740_991_u64), "9007199254740991"),
        ] {
            let body = call("refund", &json!({"invoice": value}));
            let (_, _, asked) = it.ask(body, true, false).await;
            assert_eq!(asked[0].resource.id, text);
        }
    }

    #[tokio::test]
    async fn the_notifications_of_a_subscription_are_data() {
        let it = Asked::new().await;
        let notifications = json!({"toolsListChanged": true, "note": "$token.sub"});
        let body = rpc(
            "subscriptions/listen",
            &json!({ "notifications": notifications }),
        );
        let (_, _, asked) = it.ask(body, true, false).await;
        assert_eq!(asked[0].context["notifications"], notifications);
    }

    #[test]
    fn a_mapping_names_its_members_with_texts_and_paths() {
        for (id, subject, read) in [
            (json!("1"), "$token.sub", true),
            (json!("$params.arguments.?id"), "$token.sub", true),
            (json!(1), "$token.sub", false),
            (json!("$params"), "$token.sub", false),
            (json!("$params.arguments[\"id\"]"), "$token.sub", false),
            (json!("1"), "bob", false),
        ] {
            let wire = json!({"evaluation": {"subject": {"type": "identity", "id": subject},
                "action": {"name": "a"}, "resource": {"type": "t", "id": id}}});
            let meta = MetaObject(Map::from_iter([(KEY.to_owned(), wire.clone())]));
            let mapped = mapping(Some(&meta), &ZitadelCelSubset);
            assert_eq!(mapped.is_ok(), read, "{wire}");
        }
    }
}

mod coaz_vectors {
    use super::*;

    #[test]
    fn the_shared_expressions() {
        let vectors = json_coaz();
        let (token, params) = (&vectors["token"], &vectors["params"]);
        for case in json_coaz()
            .pointer("/expressions")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let expression = case["expression"].as_str().unwrap();
            let value = ZitadelCelSubset
                .evaluate(expression, token, params)
                .unwrap();
            if case["absent"] == true {
                assert_eq!(value, None, "{expression}");
            } else {
                assert_eq!(value.as_ref(), Some(&case["value"]), "{expression}");
            }
        }
    }

    #[test]
    fn the_refused_expressions() {
        let vectors = json_coaz();
        let (token, params) = (&vectors["token"], &vectors["params"]);
        for case in json_coaz()
            .pointer("/refused")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let expression = case.as_str().unwrap();
            let value = ZitadelCelSubset.evaluate(expression, token, params);
            assert!(value.is_err(), "{expression}");
        }
    }
}

mod coaz_mapping_vectors {
    use super::*;

    #[tokio::test]
    async fn asks_the_decision_point_as_the_shared_mapping_says() {
        let vectors = json_coaz();
        let todos = Todos::with_tools(&json!({ "refund": vectors["mapping"] }));
        let engine = Engine::default();
        *engine.allow.lock().unwrap() = true;
        let world = world(todos, false, |b| b.decider(engine.clone()));
        let ada = world.token("ada").await;
        let body = call("refund", &json!({"invoiceId": "7", "amount": 2}));
        let (status, text) = world.send(Some(&ada), body).await;
        assert_eq!(status, 200, "{text}");
        let asked = engine.asked.lock().unwrap().clone();
        let [got] = asked.as_slice() else {
            panic!("one question: {asked:?}");
        };
        let want = &vectors["evaluation"];
        assert_eq!(got.subject.kind, want["subject"]["type"]);
        assert_eq!(got.subject.id, want["subject"]["id"]);
        assert_eq!(got.action, want["action"]["name"]);
        assert_eq!(got.resource.kind, want["resource"]["type"]);
        assert_eq!(got.resource.id, want["resource"]["id"]);
        assert_eq!(Value::Object(got.context.clone()), want["context"]);
    }

    #[test]
    fn the_shared_parameters_fill_the_mapping() {
        let vectors = json_coaz();
        let want = &vectors["evaluation"];
        // The parameters of the vector file fill the same mapping.
        let meta = vectors["mapping"].as_object().unwrap().clone();
        let declared = mapping(Some(&MetaObject(meta)), &ZitadelCelSubset).unwrap();
        let claims: ZitadelClaims = serde_json::from_value(vectors["token"].clone()).unwrap();
        let principal = ZitadelV4Dialect.principal(&claims).unwrap();
        let call = json!({"method": "tools/call", "params": vectors["params"]});
        let message = crate::policy::message::parse(call.to_string().as_bytes()).unwrap();
        let server = Server {
            address: "https://mcp.test",
            audiences: &[],
        };
        let asked = questions(&principal, declared, &message, &server, &ZitadelCelSubset)
            .unwrap()
            .unwrap();
        assert_eq!(asked.len(), 1);
        assert_eq!(asked[0].resource.id, want["resource"]["id"]);
        assert_eq!(Value::Object(asked[0].context.clone()), want["context"]);
    }
}

mod anonymous_callers_do_not_skip_the_policy {
    use super::*;

    /// The answer to a caller without a token. The policy is not asked.
    async fn anonymous(body: String) -> (u16, String) {
        let policy = Policy::denying(&["tool/both"]);
        let world = guarded(false, Some(policy.clone()));
        let answer = world.send(None, body).await;
        assert_eq!(policy.asked(), Vec::<String>::new());
        answer
    }

    #[tokio::test]
    async fn a_mapped_public_tool_asks_for_a_token() {
        let (status, text) = anonymous(call("both", &json!({}))).await;
        assert_eq!(status, 401, "{text}");
    }

    #[tokio::test]
    async fn a_tool_list_hides_what_is_restricted() {
        let (status, tools) = anonymous(list()).await;
        assert_eq!(status, 200, "{tools}");
        for name in ["both", "onlist", "secret"] {
            assert!(!tools.contains(&format!("\"name\":\"{name}\"")), "{tools}");
        }
    }

    #[tokio::test]
    async fn a_resource_list_hides_what_is_mapped() {
        let (status, text) = anonymous(rpc("resources/list", &json!({}))).await;
        assert_eq!(status, 200, "{text}");
        assert!(!text.contains("mapped"), "{text}");
    }
}

mod subscriptions_follow_the_mappings {
    use super::*;

    /// Subscribes to the resources, and returns what the policy was asked.
    async fn listen(uris: &[&str]) -> (u16, String, Vec<String>) {
        let policy = Policy::denying(&["doc/mapped"]);
        let world = guarded(false, Some(policy.clone()));
        let low = world.token("low").await;
        let body = rpc(
            "subscriptions/listen",
            &json!({"notifications": {"resourceSubscriptions": uris}}),
        );
        let (status, text) = world.send(Some(&low), body).await;
        (status, text, policy.asked())
    }

    #[tokio::test]
    async fn each_resource_asks_its_mapping() {
        let (_, text, asked) = listen(&["file:///mapped", "note://1"]).await;
        assert!(text.contains("permission_missing"), "{text}");
        assert_eq!(
            asked,
            [
                format!("subscriptions/listen mcp_server:{API}"),
                "read doc:mapped".to_owned(),
            ]
        );
    }

    #[tokio::test]
    async fn refuses_20_subscriptions_of_one_call_and_asks_nothing() {
        let (status, text, asked) = listen(&["file:///mapped"; 101]).await;
        assert_eq!(status, 400, "{text}");
        assert!(!asked.iter().any(|q| q.contains("doc:mapped")), "{asked:?}");
    }
}

fn json_coaz() -> serde_json::Value {
    serde_json::json!({ "token": serde_json::json!({ "sub": serde_json::Value::from("ada"), "aud": serde_json::Value::Array(vec![serde_json::Value::from("x")]) }), "params": serde_json::json!({ "name": serde_json::Value::from("refund"), "arguments": serde_json::json!({ "invoiceId": serde_json::Value::from("7"), "amount": serde_json::Value::from(2) }) }), "expressions": serde_json::Value::Array(vec![serde_json::json!({ "expression": serde_json::Value::from("token.sub"), "value": serde_json::Value::from("ada") }), serde_json::json!({ "expression": serde_json::Value::from("params.arguments.invoiceId"), "value": serde_json::Value::from("7") }), serde_json::json!({ "expression": serde_json::Value::from("params.arguments.amount"), "value": serde_json::Value::from(2) }), serde_json::json!({ "expression": serde_json::Value::from("params.name"), "value": serde_json::Value::from("refund") }), serde_json::json!({ "expression": serde_json::Value::from("'text'"), "value": serde_json::Value::from("text") }), serde_json::json!({ "expression": serde_json::Value::from("12"), "value": serde_json::Value::from(12) }), serde_json::json!({ "expression": serde_json::Value::from("true"), "value": serde_json::Value::Bool(true) }), serde_json::json!({ "expression": serde_json::Value::from("token.?client_id"), "absent": serde_json::Value::Bool(true) })]), "refused": serde_json::Value::Array(vec![serde_json::Value::from("token.client_id"), serde_json::Value::from("size(token.sub)"), serde_json::Value::from("token.sub + 'a'"), serde_json::Value::from("other.x"), serde_json::Value::from("token"), serde_json::Value::from("params.arguments.invoiceId.more")]), "mapping": serde_json::json!({ "net.openid.authzen/coaz-mcp": serde_json::json!({ "evaluation": serde_json::json!({ "subject": serde_json::json!({ "type": serde_json::Value::from("identity"), "id": serde_json::Value::from("$token.sub") }), "action": serde_json::json!({ "name": serde_json::Value::from("can_refund") }), "resource": serde_json::json!({ "type": serde_json::Value::from("invoice"), "id": serde_json::Value::from("$params.arguments.invoiceId") }), "context": serde_json::json!({ "agent": serde_json::Value::from("$token.?nothing"), "amount": serde_json::Value::from("$params.arguments.amount"), "literal": serde_json::Value::from("$$5") }) }) }) }), "evaluation": serde_json::json!({ "subject": serde_json::json!({ "type": serde_json::Value::from("identity"), "id": serde_json::Value::from("ada") }), "action": serde_json::json!({ "name": serde_json::Value::from("can_refund") }), "resource": serde_json::json!({ "type": serde_json::Value::from("invoice"), "id": serde_json::Value::from("7") }), "context": serde_json::json!({ "amount": serde_json::Value::from(2), "literal": serde_json::Value::from("$5") }) }) })
}
