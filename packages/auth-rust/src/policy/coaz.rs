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
use super::policy::ZitadelPolicy;

/// The `_meta` key of a mapping.
pub(super) const KEY: &str = "net.openid.authzen/coaz-mcp";
const MEMBERS: [&str; 4] = ["subject", "action", "resource", "context"];

/// Answers the questions of the endpoint.
#[async_trait]
pub trait ZitadelCoazEvaluator: Send + Sync {
    /// One answer for each question, in the order of the questions.
    async fn evaluate(&self, questions: &[ZitadelEvaluation]) -> Result<Vec<ZitadelAnswer>>;

    /// Answers every question, also the ones after a no, as a list of entries needs. `None`
    /// for an engine that cannot; the endpoint then asks the questions after a no again.
    async fn evaluate_all(
        &self,
        questions: &[ZitadelEvaluation],
    ) -> Option<Result<Vec<ZitadelAnswer>>> {
        let _ = questions;
        None
    }
}

#[async_trait]
impl ZitadelCoazEvaluator for ZitadelAuthZenDecider {
    async fn evaluate(&self, questions: &[ZitadelEvaluation]) -> Result<Vec<ZitadelAnswer>> {
        if questions.len() > self.max_evaluations() {
            return Err(ZitadelAuthError::config_invalid("max_evaluations"));
        }
        self.ask_evaluations(questions, true).await
    }

    async fn evaluate_all(
        &self,
        questions: &[ZitadelEvaluation],
    ) -> Option<Result<Vec<ZitadelAnswer>>> {
        Some(self.ask_evaluations(questions, false).await)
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
#[derive(Debug, Clone, PartialEq, Eq)]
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

/// The `_meta` of one call that asks the policy server about an action on a resource. `id` is
/// a literal, or an expression such as the one of [`arg`](super::arg).
#[must_use]
pub fn coaz(
    action: impl Into<String>,
    kind: impl Into<String>,
    id: impl Into<String>,
) -> MetaObject {
    super::create(ZitadelPolicy::new().coaz([ZitadelCoazEvaluation::new(action, kind, id)]))
}

/// One question of a mapping, without its subject.
fn question(evaluation: &ZitadelCoazEvaluation) -> Value {
    let mut item = json!({
        "action": {"name": evaluation.action},
        "resource": {"type": evaluation.resource.kind, "id": evaluation.resource.id},
    });
    if let Some(object) = item.as_object_mut()
        && !evaluation.context.is_empty()
    {
        object.insert("context".into(), Value::Object(evaluation.context.clone()));
    }
    item
}

/// The value of the mapping key for these questions. `None` for none of them. One question is
/// written as `evaluation`, and several as `evaluations` under the one subject of the call.
pub(super) fn wire(evaluations: &[ZitadelCoazEvaluation]) -> Option<Value> {
    let subject = json!({"type": "identity", "id": "$token.sub"});
    match evaluations {
        [] => None,
        [one] => {
            let mut wire = question(one);
            wire.as_object_mut()?.insert("subject".into(), subject);
            Some(json!({ "evaluation": wire }))
        }
        many => Some(json!({
            "subject": subject,
            "evaluations": many.iter().map(question).collect::<Vec<_>>(),
        })),
    }
}

fn malformed() -> ZitadelAuthError {
    ZitadelAuthError::config_invalid(KEY)
}

fn check(value: &Value, cel: &dyn ZitadelExpressionEvaluator) -> Result<()> {
    match value {
        Value::String(text) if !expression_text(text) => Err(malformed()),
        Value::String(text) => match text.strip_prefix('$') {
            Some(expression) if !expression.starts_with('$') => cel.check(expression),
            _ => Ok(()),
        },
        Value::Object(map) => map.values().try_for_each(|v| check(v, cel)),
        Value::Array(list) => list.iter().try_for_each(|v| check(v, cel)),
        _ => Ok(()),
    }
}

/// A literal, or one path below the token or the parameters.
fn expression_text(text: &str) -> bool {
    let Some(expression) = text.strip_prefix('$') else {
        return true;
    };
    if expression.starts_with('$') {
        return true;
    }
    expression
        .strip_prefix("token.")
        .or_else(|| expression.strip_prefix("params."))
        .is_some_and(|path| {
            path.split('.').all(|part| {
                let name = part.strip_prefix('?').unwrap_or(part);
                name.starts_with(|c: char| c.is_ascii_alphabetic() || c == '_')
                    && name.chars().all(|c| c.is_ascii_alphanumeric() || c == '_')
            })
        })
}

/// The members that name a question are texts, and only the caller can be the subject.
fn shaped(template: &Map<String, Value>) -> bool {
    let text = |member: &str, key: &str| {
        template
            .get(member)
            .and_then(|m| m.get(key))
            .is_some_and(Value::is_string)
    };
    text("action", "name")
        && text("resource", "type")
        && text("resource", "id")
        && template
            .get("subject")
            .is_none_or(|s| s.get("id").and_then(Value::as_str) == Some("$token.sub"))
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
                let item = item.as_object().ok_or_else(malformed)?;
                // One call has one subject, which only the top of the mapping can name.
                if item.contains_key("subject") {
                    return Err(malformed());
                }
                let mut merged = top.clone();
                merged.remove("evaluations");
                merged.extend(item.clone());
                Ok(merged)
            })
            .collect::<Result<_>>()?,
        _ => return Err(malformed()),
    };
    for template in &templates {
        let known = template.keys().all(|k| MEMBERS.contains(&k.as_str()));
        if !known || !shaped(template) {
            return Err(malformed());
        }
        template.values().try_for_each(|v| check(v, cel))?;
    }
    Ok(Some(templates))
}

/// The names of the tool arguments that the expressions of a mapping read.
pub(super) fn arguments(templates: Option<&[Map<String, Value>]>) -> Vec<String> {
    fn word(text: &str) -> usize {
        text.find(|c: char| !(c.is_ascii_alphanumeric() || c == '_'))
            .unwrap_or(text.len())
    }
    fn read(value: &Value, out: &mut Vec<String>) {
        match value {
            Value::String(text) if text.starts_with('$') && !text.starts_with("$$") => {
                for mut rest in text.split("arguments").skip(1) {
                    loop {
                        rest = rest.trim_start_matches('?');
                        if let Some(after) = rest.strip_prefix('.') {
                            let after = after.trim_start_matches('?');
                            let (name, next) = after.split_at(word(after));
                            if name.is_empty() {
                                break;
                            }
                            out.push(name.to_owned());
                            rest = next;
                        } else if let Some(after) = rest.strip_prefix('[') {
                            let after = after.trim_start();
                            let Some(quote) = after.chars().next().filter(|c| "\"'".contains(*c))
                            else {
                                break;
                            };
                            let Some((name, next)) = after[1..].split_once(quote) else {
                                break;
                            };
                            out.push(name.to_owned());
                            rest = next.trim_start().trim_start_matches(']');
                        } else {
                            break;
                        }
                    }
                }
            }
            Value::Object(map) => map.values().for_each(|v| read(v, out)),
            Value::Array(list) => list.iter().for_each(|v| read(v, out)),
            _ => {}
        }
    }
    let mut out = Vec::new();
    for template in templates.into_iter().flatten() {
        template.values().for_each(|v| read(v, &mut out));
    }
    out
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
        let value = message.params.get(key).and_then(written);
        data(&value.unwrap_or_default())
    };
    let one = |kind: &str, id: String| Ok(Some(vec![template(method, kind, &id)]));
    match method {
        "tools/list"
        | "resources/list"
        | "resources/templates/list"
        | "prompts/list"
        | "tasks/list"
        // The endpoint asks about each resource on its own, so that its mapping counts.
        | "subscriptions/listen" => one("mcp_server", data(server)),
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
        _ => Ok(None),
    }
}

/// Where the endpoint is, for the default mappings.
pub(super) struct Server<'a> {
    pub(super) address: &'a str,
    pub(super) audiences: &'a [String],
}

/// A text as it is, and a number as ECMAScript writes it, so that `1.0` is `1` in every
/// library.
fn written(value: &Value) -> Option<String> {
    let number = match value {
        Value::String(text) => return Some(text.clone()),
        Value::Number(number) => number,
        _ => return None,
    };
    if number.is_i64() || number.is_u64() {
        return Some(number.to_string());
    }
    let float = number.as_f64()?;
    Some(if float == 0.0 {
        "0".to_owned()
    } else if (1e-6..1e21).contains(&float.abs()) {
        format!("{float}")
    } else {
        let text = format!("{float:e}");
        match text.split_once('e') {
            Some((digits, power)) if !power.starts_with('-') => format!("{digits}e+{power}"),
            _ => text,
        }
    })
}

fn entity(question: &Map<String, Value>, key: &str) -> Option<ZitadelEntity> {
    let object = question.get(key)?.as_object()?;
    let text = |name: &str| object.get(name).and_then(written).filter(|v| !v.is_empty());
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
    // What a client listens for is data, so it is added after the expressions are filled.
    let notifications = (declared.is_none() && message.method == "subscriptions/listen")
        .then(|| message.params.get("notifications").cloned())
        .flatten();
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
            .and_then(written)
            .filter(|a| !a.is_empty())
            .ok_or_else(malformed)?;
        out.push(ZitadelEvaluation {
            subject,
            action,
            resource: entity(question, "resource").ok_or_else(malformed)?,
            context: question
                .get("context")
                .and_then(Value::as_object)
                .cloned()
                .unwrap_or_default(),
        });
    }
    if let (Some(first), Some(notifications)) = (out.first_mut(), notifications) {
        first.context.insert("notifications".into(), notifications);
    }
    Ok(Some(out))
}

#[cfg(test)]
#[path = "coaz_test.rs"]
mod tests;
