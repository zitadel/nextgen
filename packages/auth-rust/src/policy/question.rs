//! Sends the user to a page of the MCP server during a tool call.

use std::collections::BTreeMap;
use std::fmt::Write as _;
use std::time::Duration;

use rmcp::model::{
    CallToolResult, ContentBlock, ElicitRequest, ElicitRequestParams, InputRequest,
    InputRequiredResult,
};
use serde::{Deserialize, Serialize};
use serde_json::Value;
use url::Url;

use crate::credential::ZitadelSealer;
use crate::failure::{Result, ZitadelAuthError};

use super::endpoint::{CalledTool, ZitadelMcpEndpoint};

const PURPOSE: &str = "mcp-question";
const MAXIMUM: Duration = Duration::from_hours(1);

/// A page of the MCP server that the user must open.
#[derive(Debug, Clone)]
pub struct ZitadelUrlQuestion {
    /// A path on the origin of the MCP server.
    pub path: String,
    /// The text next to the link.
    pub message: String,
    /// How long the question stays open. At most one hour.
    pub ttl: Duration,
}

impl ZitadelUrlQuestion {
    /// Open for ten minutes.
    #[must_use]
    pub fn new(path: impl Into<String>, message: impl Into<String>) -> Self {
        Self {
            path: path.into(),
            message: message.into(),
            ttl: QUESTION_LIFE,
        }
    }
}

/// What a tool returns when its user must give consent.
#[derive(Debug)]
#[non_exhaustive]
pub enum ZitadelConsentPrompt {
    /// The client opens the consent page from the link.
    Link(InputRequiredResult),
    /// The client cannot open links, so the text asks the user to give consent in a browser.
    Text(CallToolResult),
}

/// The state of a question in one tool call.
#[derive(Debug)]
#[non_exhaustive]
pub struct ZitadelUrlQuestionState {
    /// The user has done the work, and this answer counts once.
    pub answered: bool,
    /// What the tool returns while the question has no answer.
    pub result: Option<InputRequiredResult>,
}

#[derive(Debug, Serialize, Deserialize)]
struct Record {
    key: String,
    user: String,
    expires: u64,
}

/// Arguments in any order and spacing bind to the same question.
fn canonical(value: &Value) -> Value {
    match value {
        Value::Object(map) => {
            let sorted: BTreeMap<_, _> = map.iter().map(|(k, v)| (k, canonical(v))).collect();
            Value::Array(
                sorted
                    .into_iter()
                    .map(|(k, v)| Value::Array(vec![Value::String(k.clone()), v]))
                    .collect(),
            )
        }
        Value::Array(list) => Value::Array(list.iter().map(canonical).collect()),
        other => other.clone(),
    }
}

fn hex(bytes: &[u8]) -> String {
    bytes.iter().fold(String::new(), |mut out, b| {
        let _ = write!(out, "{b:02x}");
        out
    })
}

/// A question that its own user opened.
#[must_use]
pub struct ZitadelUrlAnswer {
    endpoint: ZitadelMcpEndpoint,
    record: Record,
}

impl ZitadelUrlAnswer {
    /// Marks the question as done.
    pub async fn complete(self) -> Result<()> {
        let services = self.endpoint.auth().services();
        let life = self.record.expires.saturating_sub(services.unix_now());
        if life == 0 {
            return Err(ZitadelAuthError::CallbackInvalid);
        }
        let mark = services.random_token()?;
        services
            .cache
            .put(
                &format!("{}:answered", self.record.key),
                mark.into(),
                Duration::from_secs(life),
            )
            .await
    }
}

impl ZitadelMcpEndpoint {
    fn sealer(&self) -> Result<ZitadelSealer> {
        let config = self.auth().config();
        let web = config
            .web_login
            .as_ref()
            .ok_or_else(|| ZitadelAuthError::config_invalid("secrets"))?;
        ZitadelSealer::with_random(web.secrets(), self.auth().services().random.clone())
    }

    /// Asks the user of the tool call to do something on a page. The question is bound to the
    /// user, the tool and its arguments, so the retry of the same call finds the answer.
    ///
    /// # Errors
    /// `login_required` without a caller, `config_invalid` for a question that could lead away
    /// from the server.
    pub async fn ask_url(
        &self,
        parts: &http::request::Parts,
        question: ZitadelUrlQuestion,
    ) -> Result<ZitadelUrlQuestionState> {
        let caller =
            super::policy::caller(parts).ok_or_else(|| ZitadelAuthError::login_required(None))?;
        let tool = parts
            .extensions
            .get::<CalledTool>()
            .ok_or_else(|| ZitadelAuthError::config_invalid("tool"))?;
        let path = question.path.as_str();
        let invalid = || ZitadelAuthError::config_invalid("question");
        if question.message.is_empty()
            || question.ttl.is_zero()
            || question.ttl > MAXIMUM
            || !path.starts_with('/')
            || path.starts_with("//")
            || path.contains('\\')
        {
            return Err(invalid());
        }
        let mut page = self.address().join(path).map_err(|_| invalid())?;
        if page.origin() != self.address().origin() {
            return Err(invalid());
        }
        let bound = serde_json::to_vec(&canonical(&Value::Array(vec![
            self.auth().config().issuer.as_str().into(),
            caller.id.as_str().into(),
            tool.name.clone().into(),
            tool.arguments.clone(),
            path.into(),
        ])))
        .map_err(|_| invalid())?;
        let digest = crate::jose::sha256(&bound);
        let key = format!("zitadel:mcp:question:{}", hex(&digest));
        let services = self.auth().services();
        if let Some(mark) = services.cache.get(&format!("{key}:answered")).await? {
            // Only one of two retries at the same time uses the answer.
            let used = format!("{key}:used:{}", String::from_utf8_lossy(&mark));
            if services.cache.add_if_absent(&used, MAXIMUM).await? {
                return Ok(ZitadelUrlQuestionState {
                    answered: true,
                    result: None,
                });
            }
        }
        let record = Record {
            key,
            user: caller.id.as_str().to_owned(),
            expires: services.unix_now() + question.ttl.as_secs(),
        };
        let sealed = self.sealer()?.seal(
            PURPOSE,
            &serde_json::to_vec(&record).map_err(|_| invalid())?,
        )?;
        page.query_pairs_mut().append_pair("question", &sealed);
        let id = hex(digest.first_chunk::<16>().ok_or_else(invalid)?);
        let elicit = ElicitRequest::new(ElicitRequestParams::UrlElicitationParams {
            meta: None,
            message: question.message,
            url: page.to_string(),
            elicitation_id: id.clone(),
        });
        let mut requests = BTreeMap::new();
        requests.insert("url".to_owned(), InputRequest::Elicitation(elicit));
        let mut result = InputRequiredResult::from_input_requests(requests);
        result.request_state = Some(id);
        Ok(ZitadelUrlQuestionState {
            answered: false,
            result: Some(result),
        })
    }

    /// Asks the user of the tool call to give consent on the page that a `consent_required` error
    /// names. The link must be `https` on the origin of the login server or on a listed
    /// `consent_origins` origin, and it is never fetched. A client without URL mode gets a text
    /// without the link. Retrying the call after consent works. The consent page of the login
    /// server must check that it is the same user. The error is returned unchanged when it names
    /// no link.
    ///
    /// # Errors
    /// `login_required` without a caller, `config_invalid` for a missing tool and `server_refused`
    /// for a link that does not lead to a listed origin.
    pub fn ask_consent(
        &self,
        parts: &http::request::Parts,
        error: &ZitadelAuthError,
    ) -> Result<ZitadelConsentPrompt> {
        let ZitadelAuthError::ServerRefused {
            consent: Some(consent),
            ..
        } = error
        else {
            return Err(error.clone());
        };
        let consent_url = &consent.0;
        let caller =
            super::policy::caller(parts).ok_or_else(|| ZitadelAuthError::login_required(None))?;
        let tool = parts
            .extensions
            .get::<CalledTool>()
            .ok_or_else(|| ZitadelAuthError::config_invalid("tool"))?;
        let refused = || ZitadelAuthError::server_refused(None, None);
        let link = Url::parse(consent_url).map_err(|_| refused())?;
        if link.scheme() != "https"
            || !link.username().is_empty()
            || link.password().is_some()
            || !self.consent().contains(&link.origin())
        {
            return Err(refused());
        }
        if !tool.url_mode {
            let text = "Give consent in your browser, then try again.";
            return Ok(ZitadelConsentPrompt::Text(CallToolResult::error(vec![
                ContentBlock::text(text),
            ])));
        }
        let bound = serde_json::to_vec(&canonical(&Value::Array(vec![
            self.auth().config().issuer.as_str().into(),
            caller.id.as_str().into(),
            tool.name.clone().into(),
            tool.arguments.clone(),
            link.as_str().into(),
        ])))
        .map_err(|_| refused())?;
        let digest = crate::jose::sha256(&bound);
        let id = hex(digest.first_chunk::<16>().ok_or_else(refused)?);
        let elicit = ElicitRequest::new(ElicitRequestParams::UrlElicitationParams {
            meta: None,
            message: "Give consent to continue, then try again.".into(),
            url: link.to_string(),
            elicitation_id: id.clone(),
        });
        let mut requests = BTreeMap::new();
        requests.insert("url".to_owned(), InputRequest::Elicitation(elicit));
        let mut result = InputRequiredResult::from_input_requests(requests);
        result.request_state = Some(id);
        Ok(ZitadelConsentPrompt::Link(result))
    }

    /// Reads the question of a page request. The request must carry the web session of the user
    /// who was asked, so the page sits behind the login guard.
    ///
    /// # Errors
    /// `callback_invalid` for an unknown or old question, `login_required` without a session and
    /// `permission_missing` for another user.
    pub async fn url_answer(&self, parts: &http::request::Parts) -> Result<ZitadelUrlAnswer> {
        let invalid = || ZitadelAuthError::CallbackInvalid;
        let value = url::form_urlencoded::parse(parts.uri.query().unwrap_or_default().as_bytes())
            .find_map(|(k, v)| (k == "question").then(|| v.into_owned()))
            .ok_or_else(invalid)?;
        let raw = self
            .sealer()?
            .open(PURPOSE, &value)
            .map_err(|_| invalid())?;
        let record: Record = serde_json::from_slice(&raw).map_err(|_| invalid())?;
        if self.auth().services().unix_now() >= record.expires {
            return Err(invalid());
        }
        if crate::proof::binding::carries_token(parts) {
            return Err(ZitadelAuthError::login_required(None));
        }
        let session = self
            .auth()
            .sessions()?
            .load(parts)
            .await?
            .ok_or_else(|| ZitadelAuthError::login_required(None))?;
        if session.user_id.as_str() != record.user {
            return Err(ZitadelAuthError::permission_missing(Vec::new()));
        }
        Ok(ZitadelUrlAnswer {
            endpoint: self.clone(),
            record,
        })
    }
}

#[cfg(test)]
#[path = "question_test.rs"]
mod tests;

/// The default lifetime of a URL question.
const QUESTION_LIFE: Duration = Duration::from_mins(10);
