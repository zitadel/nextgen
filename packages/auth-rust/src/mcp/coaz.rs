//! The COAZ-MCP mapping of an MCP call to AuthZEN questions.

use async_trait::async_trait;
use rmcp::model::MetaObject;
use serde_json::{Map, Value, json};

use crate::authzen::{
    ZitadelAuthZenDecider, ZitadelEntity, ZitadelEvaluation, ZitadelExpressionEvaluator,
};
use crate::dialect::ZitadelPrincipal;
use crate::failure::{Result, ZitadelAuthError};
use crate::permission::ZitadelAnswer;

use super::message::Message;

/// The `_meta` key of a mapping.
pub(super) const KEY: &str = "net.openid.authzen/coaz-mcp";
const MEMBERS: [&str; 4] = ["subject", "action", "resource", "context"];

/// Answers the questions of the gate.
#[async_trait]
pub trait ZitadelCoazEvaluator: Send + Sync {
    /// One answer for each question, in the order of the questions.
    async fn evaluate(&self, questions: &[ZitadelEvaluation]) -> Result<Vec<ZitadelAnswer>>;
}

#[async_trait]
impl ZitadelCoazEvaluator for ZitadelAuthZenDecider {
    async fn evaluate(&self, questions: &[ZitadelEvaluation]) -> Result<Vec<ZitadelAnswer>> {
        if questions.len() > self.max_evaluations() {
            return Err(ZitadelAuthError::config_invalid("max_evaluations"));
        }
        self.ask_evaluations(questions, true).await
    }
}

/// The resource of a mapping.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ZitadelCoazResource {
    /// The type.
    pub kind: String,
    /// The ID, or an expression that starts with `$`.
    pub id: String,
}

/// The question of one entry. A value that starts with `$` is an expression.
#[derive(Debug, Clone, PartialEq)]
pub struct ZitadelCoazEvaluation {
    /// The name of the action.
    pub action: String,
    /// What the action is on.
    pub resource: ZitadelCoazResource,
    /// More facts for the policy.
    pub context: Map<String, Value>,
}

impl ZitadelCoazEvaluation {
    /// An action on a resource.
    #[must_use]
    pub fn new(action: impl Into<String>, kind: impl Into<String>, id: impl Into<String>) -> Self {
        Self {
            action: action.into(),
            resource: ZitadelCoazResource {
                kind: kind.into(),
                id: id.into(),
            },
            context: Map::new(),
        }
    }

    /// Adds a fact for the policy.
    #[must_use]
    pub fn context(mut self, name: impl Into<String>, value: impl Into<Value>) -> Self {
        self.context.insert(name.into(), value.into());
        self
    }
}

/// The `_meta` of a mapping.
#[must_use]
pub fn coaz(evaluation: ZitadelCoazEvaluation) -> MetaObject {
    let mut wire = json!({
        "subject": {"type": "identity", "id": "$token.sub"},
        "action": {"name": evaluation.action},
        "resource": {"type": evaluation.resource.kind, "id": evaluation.resource.id},
    });
    if let Some(object) = wire.as_object_mut()
        && !evaluation.context.is_empty()
    {
        object.insert("context".into(), Value::Object(evaluation.context));
    }
    let mut meta = Map::new();
    meta.insert(KEY.to_owned(), json!({ "evaluation": wire }));
    MetaObject(meta)
}

fn malformed() -> ZitadelAuthError {
    ZitadelAuthError::config_invalid(KEY)
}

fn check(value: &Value, cel: &dyn ZitadelExpressionEvaluator) -> Result<()> {
    match value {
        Value::String(text) => match text.strip_prefix('$') {
            Some(expression) if !expression.starts_with('$') => cel.check(expression),
            _ => Ok(()),
        },
        Value::Object(map) => map.values().try_for_each(|v| check(v, cel)),
        Value::Array(list) => list.iter().try_for_each(|v| check(v, cel)),
        _ => Ok(()),
    }
}

/// Reads a declared mapping, one template for each question, and refuses what it cannot fill
/// later.
pub(super) fn mapping(
    meta: Option<&MetaObject>,
    cel: &dyn ZitadelExpressionEvaluator,
) -> Result<Option<Vec<Map<String, Value>>>> {
    let Some(value) = meta.and_then(|m| m.0.get(KEY)) else {
        return Ok(None);
    };
    let top = value.as_object().ok_or_else(malformed)?;
    let templates = match (top.get("evaluation"), top.get("evaluations")) {
        (Some(Value::Object(one)), None) if top.len() == 1 => vec![one.clone()],
        (None, Some(Value::Array(many))) if !many.is_empty() => many
            .iter()
            .map(|item| {
                let mut merged = top.clone();
                merged.remove("evaluations");
                merged.extend(item.as_object().ok_or_else(malformed)?.clone());
                Ok(merged)
            })
            .collect::<Result<_>>()?,
        _ => return Err(malformed()),
    };
    for template in &templates {
        let known = template.keys().all(|k| MEMBERS.contains(&k.as_str()));
        if !known || !template.contains_key("action") || !template.contains_key("resource") {
            return Err(malformed());
        }
        template.values().try_for_each(|v| check(v, cel))?;
    }
    Ok(Some(templates))
}

/// Replaces the expressions of a template. A missing optional value leaves its member out.
fn fill(
    value: &Value,
    token: &Value,
    params: &Value,
    cel: &dyn ZitadelExpressionEvaluator,
) -> Result<Option<Value>> {
    Ok(Some(match value {
        Value::String(text) => match text.strip_prefix('$') {
            Some(literal) if literal.starts_with('$') => Value::String(literal.to_owned()),
            Some(expression) => return cel.evaluate(expression, token, params),
            None => value.clone(),
        },
        Value::Object(map) => {
            let mut filled = Map::new();
            for (key, item) in map {
                if let Some(item) = fill(item, token, params, cel)? {
                    filled.insert(key.clone(), item);
                }
            }
            Value::Object(filled)
        }
        Value::Array(list) => Value::Array(
            list.iter()
                .filter_map(|item| fill(item, token, params, cel).transpose())
                .collect::<Result<_>>()?,
        ),
        other => other.clone(),
    }))
}

/// The value of `aud` that names this server.
fn audience(claims: &Value, address: &str, accepted: &[String]) -> String {
    match claims.get("aud") {
        Some(Value::String(one)) => one.clone(),
        Some(Value::Array(list)) => list
            .iter()
            .filter_map(Value::as_str)
            .find(|a| *a == address || accepted.iter().any(|x| x == a))
            .unwrap_or(address)
            .to_owned(),
        _ => address.to_owned(),
    }
}

/// Text from the request is data, never an expression.
fn data(text: &str) -> String {
    if text.starts_with('$') {
        format!("${text}")
    } else {
        text.to_owned()
    }
}

fn template(action: &str, kind: &str, id: &str) -> Map<String, Value> {
    let question = json!({
        "action": {"name": action},
        "resource": {"type": kind, "id": id},
        "context": {"agent": "$token.?client_id"},
    });
    match question {
        Value::Object(map) => map,
        _ => Map::new(),
    }
}

/// The mappings of the binding for methods without a declared one. `None` for a method that the
/// binding does not name.
fn defaults(server: &str, message: &Message) -> Result<Option<Vec<Map<String, Value>>>> {
    let method = message.method.as_str();
    let text = |key: &str| {
        data(
            message
                .params
                .get(key)
                .and_then(Value::as_str)
                .unwrap_or_default(),
        )
    };
    let one = |kind: &str, id: String| Ok(Some(vec![template(method, kind, &id)]));
    match method {
        "tools/list"
        | "resources/list"
        | "resources/templates/list"
        | "prompts/list"
        | "tasks/list" => one("mcp_server", data(server)),
        "logging/setLevel" => {
            let mut question = template(method, "mcp_server", &data(server));
            if let Some(context) = question.get_mut("context").and_then(Value::as_object_mut) {
                context.insert("level".into(), Value::String(text("level")));
            }
            Ok(Some(vec![question]))
        }
        "tools/call" => one("tool", data(&message.name)),
        "prompts/get" => one("prompt", data(&message.name)),
        "resources/read" | "resources/subscribe" | "resources/unsubscribe" => {
            one("resource", data(&message.uri))
        }
        "completion/complete" if message.ref_type == "ref/prompt" => {
            one("prompt", data(&message.name))
        }
        "completion/complete" => one("resource", data(&message.uri)),
        "tasks/get" | "tasks/result" | "tasks/cancel" => one("task", text("taskId")),
        "subscriptions/listen" => {
            let mut questions = vec![template(method, "mcp_server", &data(server))];
            for uri in super::gate::subscribed(message)
                .ok_or_else(|| ZitadelAuthError::config_invalid("resourceSubscriptions"))?
            {
                questions.push(template("resources/subscribe", "resource", &data(&uri)));
            }
            Ok(Some(questions))
        }
        _ => Ok(None),
    }
}

/// Where the gate is, for the default mappings.
pub(super) struct Server<'a> {
    pub(super) address: &'a str,
    pub(super) audiences: &'a [String],
}

fn entity(question: &Map<String, Value>, key: &str) -> Option<ZitadelEntity> {
    let object = question.get(key)?.as_object()?;
    let text = |name: &str| {
        object
            .get(name)
            .and_then(Value::as_str)
            .filter(|v| !v.is_empty())
            .map(str::to_owned)
    };
    Some(ZitadelEntity {
        kind: text("type")?,
        id: text("id")?,
    })
}

/// The questions of one call. `None` when the binding has no mapping for the method.
pub(super) fn questions(
    principal: &ZitadelPrincipal,
    declared: Option<Vec<Map<String, Value>>>,
    message: &Message,
    server: &Server<'_>,
    cel: &dyn ZitadelExpressionEvaluator,
) -> Result<Option<Vec<ZitadelEvaluation>>> {
    let claims = serde_json::to_value(&principal.claims)
        .map_err(|_| ZitadelAuthError::config_invalid("claims"))?;
    let templates = if let Some(templates) = declared {
        templates
    } else {
        let name = audience(&claims, server.address, server.audiences);
        let Some(templates) = defaults(&name, message)? else {
            return Ok(None);
        };
        templates
    };
    let params = Value::Object(message.params.clone());
    let mut out = Vec::with_capacity(templates.len());
    for template in templates {
        let filled = fill(&Value::Object(template), &claims, &params, cel)?.unwrap_or_default();
        let question = filled.as_object().ok_or_else(malformed)?;
        let own = ZitadelEntity {
            kind: "identity".into(),
            id: principal.id.as_str().to_owned(),
        };
        let subject = match question.get("subject") {
            Some(_) => entity(question, "subject")
                .filter(|s| s.id == own.id)
                .ok_or_else(|| ZitadelAuthError::config_invalid("subject"))?,
            None => own,
        };
        let action = question
            .get("action")
            .and_then(|a| a.get("name"))
            .and_then(Value::as_str)
            .filter(|a| !a.is_empty())
            .ok_or_else(malformed)?;
        out.push(ZitadelEvaluation {
            subject,
            action: action.to_owned(),
            resource: entity(question, "resource").ok_or_else(malformed)?,
            context: question
                .get("context")
                .and_then(Value::as_object)
                .cloned()
                .unwrap_or_default(),
        });
    }
    Ok(Some(out))
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::authzen::ZitadelCelSubset;
    use crate::dialect::{ZitadelDialect, ZitadelV4Dialect};
    use crate::jose::ZitadelClaims;

    fn principal() -> ZitadelPrincipal {
        let claims: ZitadelClaims =
            serde_json::from_value(json!({"sub": "ada", "aud": ["mcp"]})).unwrap();
        ZitadelV4Dialect.principal(&claims).unwrap()
    }

    #[allow(clippy::needless_pass_by_value)]
    fn call(arguments: Value) -> Message {
        super::super::message::parse(
            json!({"method": "tools/call", "params": {"name": "refund", "arguments": arguments}})
                .to_string()
                .as_bytes(),
        )
        .unwrap()
    }

    fn ask(meta: Option<&MetaObject>, message: &Message) -> Result<Vec<ZitadelEvaluation>> {
        let server = Server {
            address: "https://mcp.test/mcp",
            audiences: &[],
        };
        let declared = mapping(meta, &ZitadelCelSubset)?;
        Ok(questions(&principal(), declared, message, &server, &ZitadelCelSubset)?.unwrap())
    }

    #[test]
    fn a_declared_mapping_is_filled_from_the_call_and_the_token() {
        let meta = coaz(
            ZitadelCoazEvaluation::new("can_refund", "invoice", "$params.arguments.invoiceId")
                .context("agent", "$token.?client_id")
                .context("price", "$$5"),
        );
        let got = ask(Some(&meta), &call(json!({"invoiceId": "7"}))).unwrap();
        assert_eq!(got[0].subject.id, "ada");
        assert_eq!(got[0].resource.id, "7");
        assert_eq!(
            got[0].context,
            json!({"price": "$5"}).as_object().unwrap().clone()
        );
        assert!(ask(Some(&meta), &call(json!({}))).is_err());
    }

    #[test]
    fn a_method_without_mapping_asks_the_default_question() {
        let got = ask(None, &call(json!({}))).unwrap();
        assert_eq!(
            (
                got[0].action.as_str(),
                got[0].resource.kind.as_str(),
                got[0].resource.id.as_str()
            ),
            ("tools/call", "tool", "refund")
        );
    }

    #[test]
    fn mappings_that_cannot_be_filled_later_are_refused() {
        for bad in [
            json!({}),
            json!({"evaluation": {"action": {"name": "a"}}}),
            json!({"evaluation": {"action": {"name": "a"}, "resource": {}, "for_each": "x"}}),
            json!({"evaluation": {"action": {"name": "a"}, "resource": {"id": "$size(token)"}}}),
            json!({"evaluations": []}),
        ] {
            let meta = MetaObject(Map::from_iter([(KEY.to_owned(), bad.clone())]));
            assert!(mapping(Some(&meta), &ZitadelCelSubset).is_err(), "{bad}");
        }
    }

    #[test]
    fn a_mapping_cannot_name_another_subject() {
        let meta = MetaObject(Map::from_iter([(
            KEY.to_owned(),
            json!({"evaluation": {
                "subject": {"type": "identity", "id": "bob"},
                "action": {"name": "a"},
                "resource": {"type": "t", "id": "1"},
            }}),
        )]));
        assert!(ask(Some(&meta), &call(json!({}))).is_err());
    }

    #[test]
    fn the_shared_mappings_hold() {
        let vectors = crate::vectors::load("coaz.json");
        let (token, params) = (&vectors["token"], &vectors["params"]);
        for case in vectors["expressions"].as_array().unwrap() {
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
        for expression in vectors["refused"].as_array().unwrap() {
            let expression = expression.as_str().unwrap();
            let value = ZitadelCelSubset.evaluate(expression, token, params);
            assert!(value.is_err(), "{expression}");
        }
        let meta = vectors["mapping"].as_object().unwrap().clone();
        let declared = mapping(Some(&MetaObject(meta)), &ZitadelCelSubset).unwrap();
        let claims: ZitadelClaims = serde_json::from_value(token.clone()).unwrap();
        let principal = ZitadelV4Dialect.principal(&claims).unwrap();
        let message = super::super::message::parse(
            json!({"method": "tools/call", "params": params})
                .to_string()
                .as_bytes(),
        )
        .unwrap();
        let server = Server {
            address: "https://mcp.test",
            audiences: &[],
        };
        let asked = questions(&principal, declared, &message, &server, &ZitadelCelSubset)
            .unwrap()
            .unwrap();
        let want = &vectors["evaluation"];
        let [only] = asked.as_slice() else {
            panic!("one question");
        };
        assert_eq!(only.subject.kind, want["subject"]["type"]);
        assert_eq!(only.subject.id, want["subject"]["id"]);
        assert_eq!(only.action, want["action"]["name"]);
        assert_eq!(only.resource.kind, want["resource"]["type"]);
        assert_eq!(only.resource.id, want["resource"]["id"]);
        assert_eq!(Value::Object(only.context.clone()), want["context"]);
    }
}
