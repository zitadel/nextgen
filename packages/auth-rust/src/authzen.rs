//! Asks a policy engine through AuthZEN 1.0.

use std::fmt::Write as _;
use std::sync::Arc;
use std::time::Duration;

use async_trait::async_trait;
use bytes::Bytes;
use serde_json::{Map, Value, json};
use url::Url;

use crate::auth::ZitadelAuth;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::secure_url;
use crate::permission::{ZitadelAnswer, ZitadelDecider, ZitadelQuestion, ZitadelSubject};
use crate::port::ZitadelServices;
use crate::token::ZitadelTokenSource;

/// A subject or a resource of a question.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ZitadelEntity {
    /// The type.
    pub kind: String,
    /// The ID.
    pub id: String,
}

/// One AuthZEN question.
#[derive(Debug, Clone, PartialEq)]
pub struct ZitadelEvaluation {
    /// Who asks.
    pub subject: ZitadelEntity,
    /// The name of the action.
    pub action: String,
    /// What the action is on.
    pub resource: ZitadelEntity,
    /// More facts for the policy.
    pub context: Map<String, Value>,
}

/// Fills the `$` expressions of a COAZ mapping. The expression comes without its `$`.
pub trait ZitadelExpressionEvaluator: Send + Sync {
    /// `None` when an optional selection finds no key.
    ///
    /// # Errors
    /// `config_invalid` for an expression that cannot be filled.
    fn evaluate(&self, expression: &str, token: &Value, params: &Value) -> Result<Option<Value>>;

    /// Refuses an expression before it is ever filled.
    ///
    /// # Errors
    /// `config_invalid` for an expression that the evaluator does not know.
    fn check(&self, expression: &str) -> Result<()> {
        let _ = expression;
        Ok(())
    }
}

/// The default evaluator: selection on `token` and `params`, optional selection with `.?`,
/// and literals. It is not full CEL.
#[derive(Debug, Clone, Copy, Default)]
pub struct ZitadelCelSubset;

enum Expression<'a> {
    Literal(Value),
    Selection {
        root: &'a str,
        steps: Vec<(bool, &'a str)>,
    },
}

fn unknown_expression() -> ZitadelAuthError {
    ZitadelAuthError::config_invalid("coaz expression")
}

fn literal(expression: &str) -> Option<Value> {
    match expression {
        "true" => return Some(Value::Bool(true)),
        "false" => return Some(Value::Bool(false)),
        "null" => return Some(Value::Null),
        _ => {}
    }
    for quote in ['\'', '"'] {
        if let Some(inner) = expression
            .strip_prefix(quote)
            .and_then(|r| r.strip_suffix(quote))
        {
            return (!inner.contains([quote, '\\'])).then(|| Value::String(inner.to_owned()));
        }
    }
    let numeric = expression
        .chars()
        .all(|c| c.is_ascii_digit() || matches!(c, '+' | '-' | '.' | 'e' | 'E'));
    if !numeric {
        return None;
    }
    if let Ok(whole) = expression.parse::<i64>() {
        return Some(Value::from(whole));
    }
    expression
        .parse::<f64>()
        .ok()
        .and_then(serde_json::Number::from_f64)
        .map(Value::Number)
}

fn parse(expression: &str) -> Result<Expression<'_>> {
    if let Some(value) = literal(expression) {
        return Ok(Expression::Literal(value));
    }
    let (root, mut rest) = expression
        .split_at_checked(expression.find('.').ok_or_else(unknown_expression)?)
        .ok_or_else(unknown_expression)?;
    if root != "token" && root != "params" {
        return Err(unknown_expression());
    }
    let mut steps = Vec::new();
    while let Some(after) = rest.strip_prefix('.') {
        let (optional, after) = after
            .strip_prefix('?')
            .map_or((false, after), |a| (true, a));
        let end = after
            .find(|c: char| !(c.is_ascii_alphanumeric() || c == '_'))
            .unwrap_or(after.len());
        let (name, next) = after.split_at_checked(end).ok_or_else(unknown_expression)?;
        if !name.starts_with(|c: char| c.is_ascii_alphabetic() || c == '_') {
            return Err(unknown_expression());
        }
        steps.push((optional, name));
        rest = next;
    }
    if !rest.is_empty() {
        return Err(unknown_expression());
    }
    Ok(Expression::Selection { root, steps })
}

impl ZitadelExpressionEvaluator for ZitadelCelSubset {
    fn check(&self, expression: &str) -> Result<()> {
        parse(expression).map(|_| ())
    }

    fn evaluate(&self, expression: &str, token: &Value, params: &Value) -> Result<Option<Value>> {
        let (root, steps) = match parse(expression)? {
            Expression::Literal(value) => return Ok(Some(value)),
            Expression::Selection { root, steps } => (root, steps),
        };
        let mut value = if root == "params" { params } else { token };
        for (optional, name) in steps {
            match value.get(name) {
                Some(next) => value = next,
                None if optional => return Ok(None),
                None => return Err(unknown_expression()),
            }
        }
        Ok(Some(value.clone()))
    }
}

/// How type and ID values are written.
#[derive(Debug, Clone, Copy, Default, PartialEq, Eq)]
#[non_exhaustive]
pub enum ZitadelIdEncoding {
    /// As they are.
    #[default]
    None,
    /// `:`, `#`, `@` and white space percent-encoded, for a direct call to an OpenFGA server.
    OpenFga,
}

impl ZitadelIdEncoding {
    fn encode(self, value: &str) -> String {
        match self {
            Self::None => value.to_owned(),
            Self::OpenFga => value
                .chars()
                .map(|c| {
                    if matches!(c, ':' | '#' | '@' | '%') || c.is_whitespace() {
                        let mut bytes = [0; 4];
                        let mut escaped = String::new();
                        for byte in c.encode_utf8(&mut bytes).bytes() {
                            let _ = write!(escaped, "%{byte:02X}");
                        }
                        escaped
                    } else {
                        c.to_string()
                    }
                })
                .collect(),
        }
    }
}

/// Collects the settings of the decider.
#[must_use]
pub struct ZitadelAuthZenDeciderBuilder {
    issuer: String,
    services: ZitadelServices,
    token_source: Arc<dyn ZitadelTokenSource>,
    endpoint: Option<String>,
    max_evaluations: usize,
    id_encoding: ZitadelIdEncoding,
}

impl ZitadelAuthZenDeciderBuilder {
    /// The base address of the policy engine, instead of the one of the issuer.
    pub fn endpoint(mut self, endpoint: impl Into<String>) -> Self {
        self.endpoint = Some(endpoint.into());
        self
    }

    /// The token that the decider sends.
    pub fn token_source(mut self, source: impl ZitadelTokenSource + 'static) -> Self {
        self.token_source = Arc::new(source);
        self
    }

    /// The most questions in one call. Default 20.
    pub fn max_evaluations(mut self, max: usize) -> Self {
        self.max_evaluations = max;
        self
    }

    /// How type and ID values are written.
    pub fn id_encoding(mut self, encoding: ZitadelIdEncoding) -> Self {
        self.id_encoding = encoding;
        self
    }

    /// The time limit of each call.
    pub fn timeout(mut self, timeout: Duration) -> Self {
        self.services.timeout = timeout;
        self
    }

    /// Checks the settings. It makes no network call.
    pub fn build(self) -> Result<ZitadelAuthZenDecider> {
        if self.max_evaluations == 0 {
            return Err(ZitadelAuthError::config_invalid("max_evaluations"));
        }
        let endpoint = self
            .endpoint
            .map(|e| secure_url(&e, "endpoint"))
            .transpose()?;
        Ok(ZitadelAuthZenDecider {
            issuer: self.issuer,
            services: self.services,
            token_source: self.token_source,
            endpoint,
            discovered: Arc::default(),
            max_evaluations: self.max_evaluations,
            id_encoding: self.id_encoding,
        })
    }
}

/// Answers action questions with a policy engine.
#[derive(Clone)]
pub struct ZitadelAuthZenDecider {
    issuer: String,
    services: ZitadelServices,
    token_source: Arc<dyn ZitadelTokenSource>,
    endpoint: Option<Url>,
    discovered: Arc<tokio::sync::OnceCell<Endpoints>>,
    max_evaluations: usize,
    id_encoding: ZitadelIdEncoding,
}

/// The addresses of the policy engine.
#[derive(Debug, Clone)]
struct Endpoints {
    one: Url,
    all: Option<Url>,
}

fn failed() -> ZitadelAuthError {
    ZitadelAuthError::server_refused(None, None)
}

fn below(base: impl AsRef<str>, path: &str) -> Result<Url> {
    Ok(Url::parse(&format!(
        "{}{path}",
        base.as_ref().trim_end_matches('/')
    ))?)
}

/// The well-known part goes between the host and the path of the identifier of the decision
/// point (AuthZEN 1.0, section 9.2).
fn configuration_url(identifier: &str) -> Result<Url> {
    let mut url = Url::parse(identifier)?;
    let path = format!(
        "/.well-known/authzen-configuration{}",
        url.path().trim_end_matches('/')
    );
    url.set_path(&path);
    Ok(url)
}

impl ZitadelAuthZenDecider {
    /// Uses the settings of the application.
    pub fn builder(auth: &ZitadelAuth) -> ZitadelAuthZenDeciderBuilder {
        let issuer = auth.config().issuer();
        ZitadelAuthZenDeciderBuilder {
            issuer: issuer.as_str().to_owned(),
            services: auth.services().clone(),
            token_source: Arc::new(auth.service_tokens(Vec::new(), Vec::new())),
            endpoint: None,
            max_evaluations: 20,
            id_encoding: ZitadelIdEncoding::None,
        }
    }

    /// The answer of the engine. `None` when it has no such address.
    async fn call(&self, request: http::Request<Bytes>) -> Result<Option<Value>> {
        let response = self.services.send(request).await?;
        if response.status() == http::StatusCode::NOT_FOUND {
            return Ok(None);
        }
        if !response.status().is_success() {
            return Err(failed());
        }
        serde_json::from_slice(response.body())
            .map(Some)
            .map_err(|_| failed())
    }

    /// The addresses, from the settings or from the issuer.
    async fn endpoints(&self) -> Result<Endpoints> {
        if let Some(endpoint) = &self.endpoint {
            return Ok(Endpoints {
                one: below(endpoint, "/access/v1/evaluation")?,
                all: Some(below(endpoint, "/access/v1/evaluations")?),
            });
        }
        self.discovered
            .get_or_try_init(|| async {
                let address = configuration_url(&self.issuer)?;
                let request = http::Request::get(address.as_str()).body(Bytes::new())?;
                let document = self.call(request).await?.ok_or_else(failed)?;
                let text = |name: &str| document.get(name).and_then(Value::as_str);
                // A configuration for another decision point is not trusted.
                if text("policy_decision_point")
                    .is_some_and(|p| p.trim_end_matches('/') != self.issuer.trim_end_matches('/'))
                {
                    return Err(ZitadelAuthError::config_invalid("policy_decision_point"));
                }
                let all = text("access_evaluations_endpoint")
                    .map(|a| secure_url(a, "access_evaluations_endpoint"))
                    .transpose()?;
                let one = match text("access_evaluation_endpoint") {
                    Some(one) => secure_url(one, "access_evaluation_endpoint")?,
                    None => below(&self.issuer, "/access/v1/evaluation")?,
                };
                Ok(Endpoints { one, all })
            })
            .await
            .cloned()
    }

    async fn post(&self, address: &Url, body: &Value) -> Result<Option<Value>> {
        let token = self.token_source.token().await?;
        let mut bearer = http::HeaderValue::from_str(&format!("Bearer {}", token.reveal()))?;
        bearer.set_sensitive(true);
        let request = http::Request::post(address.as_str())
            .header(http::header::AUTHORIZATION, bearer)
            .header(http::header::CONTENT_TYPE, "application/json")
            .body(Bytes::from(serde_json::to_vec(body).map_err(|_| failed())?))?;
        self.call(request).await
    }

    fn wire(&self, question: &ZitadelEvaluation) -> Value {
        let entity = |e: &ZitadelEntity| json!({"type": self.id_encoding.encode(&e.kind), "id": self.id_encoding.encode(&e.id)});
        let mut wire = json!({
            "subject": entity(&question.subject),
            "action": {"name": question.action},
            "resource": entity(&question.resource),
        });
        if let Some(object) = wire.as_object_mut()
            && !question.context.is_empty()
        {
            object.insert("context".into(), Value::Object(question.context.clone()));
        }
        wire
    }

    /// Asks the questions. With `stop_at_deny` the engine can stop at the first no, and the
    /// questions after it count as no. Every error means that nothing is allowed.
    pub(crate) async fn ask_evaluations(
        &self,
        questions: &[ZitadelEvaluation],
        stop_at_deny: bool,
    ) -> Result<Vec<ZitadelAnswer>> {
        let allowed = |v: &Value| {
            v.get("decision")
                .and_then(Value::as_bool)
                .ok_or_else(failed)
        };
        let endpoints = self.endpoints().await?;
        if let Some(all) = endpoints.all.as_ref().filter(|_| questions.len() > 1) {
            let mut body = json!({
                "evaluations": questions.iter().map(|q| self.wire(q)).collect::<Vec<_>>(),
            });
            if stop_at_deny && let Some(object) = body.as_object_mut() {
                object.insert(
                    "options".into(),
                    json!({"evaluations_semantic": "deny_on_first_deny"}),
                );
            }
            if let Some(reply) = self.post(all, &body).await? {
                let decisions = reply
                    .get("evaluations")
                    .and_then(Value::as_array)
                    .ok_or_else(failed)?
                    .iter()
                    .map(allowed)
                    .collect::<Result<Vec<_>>>()?;
                let stopped = stop_at_deny
                    && decisions.len() < questions.len()
                    && decisions.last() == Some(&false);
                if decisions.len() != questions.len() && !stopped {
                    return Err(failed());
                }
                return Ok(questions
                    .iter()
                    .enumerate()
                    .map(|(i, _)| ZitadelAnswer::new(decisions.get(i) == Some(&true), "authzen"))
                    .collect());
            }
        }
        let mut answers = Vec::with_capacity(questions.len());
        for question in questions {
            let reply = self.post(&endpoints.one, &self.wire(question)).await?;
            let decision = allowed(&reply.ok_or_else(failed)?)?;
            answers.push(ZitadelAnswer::new(decision, "authzen"));
        }
        Ok(answers)
    }

    /// The most questions of one call.
    #[cfg(feature = "mcp-rmcp-3")]
    pub(crate) fn max_evaluations(&self) -> usize {
        self.max_evaluations
    }

    fn evaluation(question: &ZitadelQuestion) -> Result<ZitadelEvaluation> {
        let ZitadelSubject::Action(action) = &question.subject else {
            return Err(ZitadelAuthError::config_invalid("decider"));
        };
        let object = question
            .object
            .as_ref()
            .ok_or_else(|| ZitadelAuthError::config_invalid("object"))?;
        Ok(ZitadelEvaluation {
            subject: ZitadelEntity {
                kind: "identity".into(),
                id: question.principal.id.as_str().to_owned(),
            },
            action: action.as_str().to_owned(),
            resource: ZitadelEntity {
                kind: object.kind.clone(),
                id: object.id.clone(),
            },
            context: Map::new(),
        })
    }
}

#[async_trait]
impl ZitadelDecider for ZitadelAuthZenDecider {
    async fn decide(&self, questions: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
        let evaluations: Vec<ZitadelEvaluation> = questions
            .iter()
            .map(Self::evaluation)
            .collect::<Result<_>>()?;
        let mut answers = Vec::with_capacity(questions.len());
        for batch in evaluations.chunks(self.max_evaluations) {
            answers.extend(self.ask_evaluations(batch, false).await?);
        }
        Ok(answers)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_subset_selects_fills_literals_and_omits_optional_values() {
        let token = json!({"sub": "ada", "act": {"sub": "bot"}});
        let params = json!({"arguments": {"invoiceId": "7", "amount": 3}});
        let fill = |e: &str| ZitadelCelSubset.evaluate(e, &token, &params).unwrap();
        assert_eq!(fill("token.sub"), Some(json!("ada")));
        assert_eq!(fill("token.act.sub"), Some(json!("bot")));
        assert_eq!(fill("params.arguments.amount"), Some(json!(3)));
        assert_eq!(fill("token.?client_id"), None);
        assert_eq!(fill("'x y'"), Some(json!("x y")));
        assert_eq!(fill("1"), Some(json!(1)));
        assert_eq!(fill("1.5"), Some(json!(1.5)));
        assert!(
            ZitadelCelSubset
                .evaluate("token.client_id", &token, &params)
                .is_err()
        );
    }

    #[test]
    fn expressions_outside_the_subset_are_refused() {
        for expression in [
            "",
            "token",
            "claims.sub",
            "token.sub + 1",
            "token.sub[0]",
            "token.1",
            "size(token.sub)",
            "'a' + 'b'",
            "inf",
            "nan",
            "params.items.all(x, x)",
        ] {
            assert!(ZitadelCelSubset.check(expression).is_err(), "{expression}");
        }
    }

    #[test]
    fn open_fga_identifiers_are_encoded() {
        let id = "https://a.test/x #1";
        assert_eq!(ZitadelIdEncoding::None.encode(id), id);
        assert_eq!(
            ZitadelIdEncoding::OpenFga.encode(id),
            "https%3A//a.test/x%20%231"
        );
    }

    #[test]
    fn the_well_known_part_goes_before_the_path_of_the_issuer() {
        for (identifier, expected) in [
            (
                "https://pdp.test",
                "https://pdp.test/.well-known/authzen-configuration",
            ),
            (
                "https://pdp.test/",
                "https://pdp.test/.well-known/authzen-configuration",
            ),
            (
                "https://pdp.test/tenant1/",
                "https://pdp.test/.well-known/authzen-configuration/tenant1",
            ),
        ] {
            assert_eq!(configuration_url(identifier).unwrap().as_str(), expected);
        }
    }

    /// OpenFGA answers `deny_on_first_deny` with only the entries up to the first no.
    #[cfg(feature = "tokio")]
    #[tokio::test]
    async fn an_answer_that_stops_at_the_first_no_is_a_refusal() {
        use crate::credential::ZitadelAccessToken;
        use crate::testkit::{ZitadelFixedClock, ZitadelScriptedTransport, services};

        struct Fixed;
        #[async_trait]
        impl ZitadelTokenSource for Fixed {
            async fn token(&self) -> Result<ZitadelAccessToken> {
                Ok(ZitadelAccessToken::new("t"))
            }
        }
        let transport = ZitadelScriptedTransport::default();
        transport.answer(
            200,
            &json!({"evaluations": [{"decision": true}, {"decision": false}]}),
        );
        let decider = ZitadelAuthZenDecider {
            issuer: "https://issuer.test".to_owned(),
            services: services(transport, ZitadelFixedClock::at(1000)),
            token_source: Arc::new(Fixed),
            endpoint: Some(Url::parse("https://pdp.test").unwrap()),
            discovered: Arc::default(),
            max_evaluations: 20,
            id_encoding: ZitadelIdEncoding::None,
        };
        let entity = ZitadelEntity {
            kind: "list".to_owned(),
            id: "1".to_owned(),
        };
        let question = ZitadelEvaluation {
            subject: entity.clone(),
            action: "read".to_owned(),
            resource: entity,
            context: Map::new(),
        };

        let answers = decider
            .ask_evaluations(&[question.clone(), question.clone(), question], true)
            .await
            .unwrap();

        let allowed: Vec<_> = answers.iter().map(|a| a.allowed).collect();
        assert_eq!(allowed, [true, false, false]);
    }
}
