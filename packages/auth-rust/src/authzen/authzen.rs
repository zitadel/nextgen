use crate::auth::ZitadelAuth;
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::secure_url;
use crate::permission::{ZitadelAnswer, ZitadelDecider, ZitadelQuestion, ZitadelSubject};
use crate::port::ZitadelHttpClient;
use crate::port::ZitadelServices;
use crate::token::ZitadelTokenSource;
use async_trait::async_trait;
use bytes::Bytes;
use serde_json::{Map, Value, json};
use std::fmt::Write as _;
use std::sync::Arc;
use std::time::Duration;
use url::Url;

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
                    // White space as ECMAScript defines it, the same in every library.
                    let space = c == '\u{feff}' || c.is_whitespace() && c != '\u{85}';
                    if matches!(c, ':' | '#' | '@' | '%') || space {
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
        if endpoint
            .as_ref()
            .is_some_and(|e| !e.username().is_empty() || e.password().is_some())
        {
            return Err(ZitadelAuthError::config_invalid("endpoint"));
        }
        Ok(ZitadelAuthZenDecider {
            issuer: self.issuer,
            services: self.services,
            token_source: self.token_source,
            endpoint,
            discovered: Arc::default(),
            max_evaluations: self.max_evaluations,
            id_encoding: self.id_encoding,
            nonce: Arc::default(),
        })
    }
}

/// The policy engine as the client that sends a proof.
struct Engine<'a>(&'a ZitadelServices);

#[async_trait]
impl ZitadelHttpClient for Engine<'_> {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        self.0.send(request).await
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
    /// The last `DPoP-Nonce` of the engine.
    nonce: Arc<std::sync::Mutex<Option<String>>>,
}

/// The addresses of the policy engine.
#[derive(Debug, Clone)]
struct Endpoints {
    one: Url,
    all: Option<Url>,
}

/// The longest answer that is read.
const ANSWER_LIMIT: usize = 1 << 20;

fn failed() -> ZitadelAuthError {
    ZitadelAuthError::server_refused(None, None)
}

fn below(base: impl AsRef<str>, path: &str) -> Result<Url> {
    Url::parse(&format!("{}{path}", base.as_ref().trim_end_matches('/'))).invalid("url")
}

/// The well-known part goes between the host and the path of the identifier of the decision
/// point (AuthZEN 1.0, section 9.2).
fn configuration_url(identifier: &str) -> Result<Url> {
    let mut url = Url::parse(identifier).invalid("url")?;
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
        Self::read(&self.services.send(request).await?)
    }

    fn read(response: &http::Response<Bytes>) -> Result<Option<Value>> {
        if response.status() == http::StatusCode::NOT_FOUND {
            return Ok(None);
        }
        if !response.status().is_success() {
            return Err(failed());
        }
        // A part of a longer answer is no answer.
        if response.body().len() > ANSWER_LIMIT {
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
                let request = http::Request::get(address.as_str())
                    .body(Bytes::new())
                    .invalid("http")?;
                let document = self.call(request).await?.ok_or_else(failed)?;
                let text = |name: &str| document.get(name).and_then(Value::as_str);
                // A configuration for another decision point is not trusted.
                if text("policy_decision_point").map(|p| p.trim_end_matches('/'))
                    != Some(self.issuer.trim_end_matches('/'))
                {
                    return Err(ZitadelAuthError::config_invalid("policy_decision_point"));
                }
                let all = text("access_evaluations_endpoint")
                    .map(|a| secure_url(a, "access_evaluations_endpoint"))
                    .transpose()?;
                let one = text("access_evaluation_endpoint").unwrap_or_default();
                let one = secure_url(one, "access_evaluation_endpoint")?;
                Ok(Endpoints { one, all })
            })
            .await
            .cloned()
    }

    async fn post(&self, address: &Url, body: &Value) -> Result<Option<Value>> {
        let token = self.token_source.token().await?;
        let message = http::Request::post(address.as_str())
            .header(http::header::CONTENT_TYPE, "application/json")
            .body(Bytes::from(serde_json::to_vec(body).map_err(|_| failed())?))
            .invalid("http")?;
        // A bound token goes with a proof.
        if let Some(sender) = self.token_source.dpop() {
            let engine = Engine(&self.services);
            let response =
                crate::token::proven(&engine, &sender, &self.nonce, message, &token).await?;
            return Self::read(&response);
        }
        let mut bearer =
            http::HeaderValue::from_str(&format!("Bearer {}", token.reveal())).invalid("header")?;
        bearer.set_sensitive(true);
        let mut request = message;
        request
            .headers_mut()
            .insert(http::header::AUTHORIZATION, bearer);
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
        if questions.len() > self.max_evaluations {
            return Err(ZitadelAuthError::config_invalid("max_evaluations"));
        }
        let endpoints = self.endpoints().await?;
        if let Some(all) = endpoints.all.as_ref().filter(|_| questions.len() > 1) {
            let semantic = if stop_at_deny {
                "deny_on_first_deny"
            } else {
                "execute_all"
            };
            let body = json!({
                "evaluations": questions.iter().map(|q| self.wire(q)).collect::<Vec<_>>(),
                "options": {"evaluations_semantic": semantic},
            });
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
            context: question
                .team
                .iter()
                .map(|team| ("team".to_owned(), Value::String(team.to_string())))
                .collect(),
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
#[cfg(feature = "tokio")]
#[path = "authzen_test.rs"]
mod tests;
