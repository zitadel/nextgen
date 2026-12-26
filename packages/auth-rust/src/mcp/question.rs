//! Sends the user to a page of the MCP server during a tool call.

use std::collections::BTreeMap;
use std::fmt::Write as _;
use std::time::Duration;

use rmcp::model::{ElicitRequest, ElicitRequestParams, InputRequest, InputRequiredResult};
use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::credential::ZitadelSealer;
use crate::failure::{Result, ZitadelAuthError};

use super::QUESTION_LIFE;
use super::gate::{CalledTool, ZitadelMcpGate};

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
    gate: ZitadelMcpGate,
    record: Record,
}

impl ZitadelUrlAnswer {
    /// Marks the question as done.
    pub async fn complete(self) -> Result<()> {
        let services = self.gate.auth().services();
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

impl ZitadelMcpGate {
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
        let caller = super::caller(parts).ok_or_else(|| ZitadelAuthError::login_required(None))?;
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
            gate: self.clone(),
            record,
        })
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use async_trait::async_trait;
    use http::HeaderValue;
    use serde_json::json;

    use crate::auth::ZitadelAuth;
    use crate::config::ZitadelAuthConfig;
    use crate::credential::ZitadelAccessToken;
    use crate::dialect::{ZitadelDialect as _, ZitadelV4Dialect};
    use crate::grant::ZitadelTokenSet;
    use crate::session::{ZitadelUserSession, ZitadelUserSessionSource};
    use crate::testkit::{ZitadelFakeIssuer, ZitadelFixedClock};

    /// The web session of one user, named by the header `x-user`.
    struct Signed;

    #[async_trait]
    impl ZitadelUserSessionSource for Signed {
        async fn load(&self, parts: &http::request::Parts) -> Result<Option<ZitadelUserSession>> {
            let Some(user) = parts.headers.get("x-user") else {
                return Ok(None);
            };
            let tokens = ZitadelTokenSet::new(ZitadelAccessToken::new("a"), u64::MAX / 2);
            Ok(Some(ZitadelUserSession::new(
                "s".parse()?,
                user.to_str().unwrap().parse()?,
                tokens,
                0,
            )))
        }
        async fn save(&self, _: &ZitadelUserSession) -> Result<Vec<HeaderValue>> {
            Ok(Vec::new())
        }
        async fn end(&self, _: ZitadelUserSession) -> Result<Vec<HeaderValue>> {
            Ok(Vec::new())
        }
    }

    #[derive(Clone)]
    struct Server;

    impl rmcp::ServerHandler for Server {}

    fn gate(clock: &ZitadelFixedClock) -> ZitadelMcpGate {
        let secret = "s".repeat(32);
        let variables = [
            ("ZITADEL_ISSUER", ZitadelFakeIssuer::ISSUER),
            ("ZITADEL_CLIENT_ID", "client"),
            ("ZITADEL_REDIRECT_URL", "https://app.test/auth/callback"),
            ("ZITADEL_SECRET", &secret),
            ("ZITADEL_SESSION_IDLE", "600"),
            ("ZITADEL_SESSION_MAX", "600"),
        ]
        .map(|(k, v)| (k.into(), v.into()));
        let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(variables).unwrap())
            .http_client(ZitadelFakeIssuer::new(clock.clone()))
            .clock(clock.clone())
            .session_source(Signed)
            .build()
            .unwrap();
        ZitadelMcpGate::builder(&auth)
            .resource_url("https://app.test/mcp".parse().unwrap())
            .build(|| Ok(Server))
            .unwrap()
    }

    fn call(amount: u32) -> http::request::Parts {
        let mut parts = http::Request::new(()).into_parts().0;
        let claims = serde_json::from_value(json!({"sub": "ada"})).unwrap();
        parts
            .extensions
            .insert(ZitadelV4Dialect.principal(&claims).unwrap());
        parts.extensions.insert(CalledTool {
            name: "pay".into(),
            arguments: json!({"amount": amount}),
        });
        parts
    }

    fn page(address: &str, user: &str) -> http::request::Parts {
        http::Request::get(address)
            .header("x-user", user)
            .body(())
            .unwrap()
            .into_parts()
            .0
    }

    #[tokio::test]
    async fn only_the_asked_user_answers_and_the_answer_counts_once() {
        let clock = ZitadelFixedClock::at(1000);
        let gate = gate(&clock);
        let question = || ZitadelUrlQuestion::new("/confirm", "Confirm the payment");

        let asked = gate.ask_url(&call(5), question()).await.unwrap();
        assert!(!asked.answered);
        let result = serde_json::to_value(asked.result.unwrap()).unwrap();
        let address = result["inputRequests"]["url"]["params"]["url"]
            .as_str()
            .unwrap()
            .to_owned();
        assert!(address.starts_with("https://app.test/confirm?question="));

        let other = gate.url_answer(&page(&address, "eve")).await;
        assert!(matches!(
            other,
            Err(ZitadelAuthError::PermissionMissing { .. })
        ));
        let answer = gate.url_answer(&page(&address, "ada")).await.unwrap();
        answer.complete().await.unwrap();

        // Other arguments ask again.
        assert!(!gate.ask_url(&call(6), question()).await.unwrap().answered);
        assert!(gate.ask_url(&call(5), question()).await.unwrap().answered);
        assert!(!gate.ask_url(&call(5), question()).await.unwrap().answered);
    }

    #[tokio::test]
    async fn an_old_question_and_a_leading_away_path_are_refused() {
        let clock = ZitadelFixedClock::at(1000);
        let gate = gate(&clock);
        for path in ["//evil.test", "https://evil.test", "/\\evil.test"] {
            let question = ZitadelUrlQuestion::new(path, "Confirm");
            assert!(gate.ask_url(&call(1), question).await.is_err(), "{path}");
        }
        let question = ZitadelUrlQuestion::new("/confirm", "Confirm");
        let asked = gate.ask_url(&call(1), question).await.unwrap();
        let result = serde_json::to_value(asked.result.unwrap()).unwrap();
        let address = result["inputRequests"]["url"]["params"]["url"]
            .as_str()
            .unwrap();
        clock.advance(Duration::from_secs(3600));
        let late = gate.url_answer(&page(address, "ada")).await;
        assert!(matches!(late, Err(ZitadelAuthError::CallbackInvalid)));
    }

    #[test]
    fn the_order_of_arguments_does_not_matter() {
        let a: Value = serde_json::from_str(r#"{"a":1,"b":{"d":2,"c":3}}"#).unwrap();
        let b: Value = serde_json::from_str(r#"{"b":{"c":3,"d":2},"a":1}"#).unwrap();
        assert_eq!(canonical(&a), canonical(&b));
        assert_ne!(canonical(&a), canonical(&json!({"a": 2})));
    }
}
