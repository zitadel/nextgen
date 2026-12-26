//! Protects an MCP server made with `rmcp`, and logs in to MCP servers.
//!
//! The rules of a tool or a prompt sit in its `_meta` under [`ZitadelAccess::KEY`]. The
//! [`ZitadelMcpGate`] reads them and checks every call. [`ZitadelMcpClient`] is the other side.

mod client;
mod coaz;
mod gate;
mod message;
mod question;
mod registration;
mod server_card;
mod store;

use std::time::Duration;

use rmcp::model::MetaObject;
use serde::{Deserialize, Serialize};
use serde_json::Value;

use crate::dialect::{ZitadelPrincipal, ZitadelPrincipalKind};
use crate::failure::{Result, ZitadelAuthError};

/// The entry of the fuzz target of the JSON-RPC reader.
#[cfg(fuzzing)]
pub fn fuzz_json_rpc(data: &[u8]) {
    let _ = message::parse(data);
}

pub use client::{ZitadelMcpClient, ZitadelMcpClientError, ZitadelMcpTransportClient};
pub use coaz::{ZitadelCoazEvaluation, ZitadelCoazEvaluator, ZitadelCoazResource, coaz};
pub use gate::{ZitadelMcpDocument, ZitadelMcpGate, ZitadelMcpGateBuilder, ZitadelMcpGateService};
pub use question::{ZitadelUrlAnswer, ZitadelUrlQuestion, ZitadelUrlQuestionState};
pub use registration::{
    ZitadelClientDocument, ZitadelClientInfo, ZitadelFixedRegistration, ZitadelRegisteredClient,
    ZitadelRegistration,
};
pub use server_card::ZitadelServerCard;
pub use store::{ZitadelMemoryTokenStore, ZitadelTokenStore};

/// Asks for an active team.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ZitadelTeamRule {
    /// A team must be active.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub required: bool,
    /// The tool or prompt argument that must name the active team.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub argument: Option<String>,
}

impl ZitadelTeamRule {
    /// Any active team.
    #[must_use]
    pub fn required() -> Self {
        Self {
            required: true,
            argument: None,
        }
    }

    /// The argument must name the active team.
    #[must_use]
    pub fn argument(name: impl Into<String>) -> Self {
        Self {
            required: false,
            argument: Some(name.into()),
        }
    }
}

/// Asks for a strong or recent login.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(rename_all = "camelCase", deny_unknown_fields)]
pub struct ZitadelLoginRule {
    /// A second factor.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub mfa: bool,
    /// The oldest login, in seconds.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub max_age_seconds: Option<u64>,
    /// Accepted `acr` values.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub acr: Vec<String>,
}

impl ZitadelLoginRule {
    /// A login with a second factor.
    #[must_use]
    pub fn mfa() -> Self {
        Self {
            mfa: true,
            ..Self::default()
        }
    }

    /// A login not older than this.
    #[must_use]
    pub fn max_age_seconds(mut self, seconds: u64) -> Self {
        self.max_age_seconds = Some(seconds);
        self
    }

    /// Accepted `acr` values.
    #[must_use]
    pub fn acr(mut self, values: impl IntoIterator<Item = impl Into<String>>) -> Self {
        self.acr = values.into_iter().map(Into::into).collect();
        self
    }
}

/// The rule of one tool, prompt or resource. Every field is optional.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ZitadelAccess {
    /// The entry needs no token. No other field can be set with it.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub public: bool,
    /// Every one is needed.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub scopes: Vec<String>,
    /// One of them in the active team.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub roles: Vec<String>,
    /// The team rule.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub team: Option<ZitadelTeamRule>,
    /// The login rule.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub login: Option<ZitadelLoginRule>,
    /// Narrows the callers of the gate.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub callers: Option<Vec<ZitadelPrincipalKind>>,
}

fn words(values: impl IntoIterator<Item = impl Into<String>>) -> Vec<String> {
    values.into_iter().map(Into::into).collect()
}

fn malformed() -> ZitadelAuthError {
    ZitadelAuthError::config_invalid(ZitadelAccess::KEY)
}

impl ZitadelAccess {
    /// The `_meta` key of a rule.
    pub const KEY: &'static str = "com.zitadel/access";

    /// A rule that asks only for a valid token.
    #[must_use]
    pub fn new() -> Self {
        Self::default()
    }

    /// A rule for an entry that needs no token.
    #[must_use]
    pub fn public() -> Self {
        Self {
            public: true,
            ..Self::default()
        }
    }

    /// Every scope is needed.
    #[must_use]
    pub fn scopes(mut self, scopes: impl IntoIterator<Item = impl Into<String>>) -> Self {
        self.scopes = words(scopes);
        self
    }

    /// One role in the active team.
    #[must_use]
    pub fn roles(mut self, roles: impl IntoIterator<Item = impl Into<String>>) -> Self {
        self.roles = words(roles);
        self
    }

    /// The team rule.
    #[must_use]
    pub fn team(mut self, team: ZitadelTeamRule) -> Self {
        self.team = Some(team);
        self
    }

    /// The login rule.
    #[must_use]
    pub fn login(mut self, login: ZitadelLoginRule) -> Self {
        self.login = Some(login);
        self
    }

    /// Narrows the callers.
    #[must_use]
    pub fn callers(mut self, callers: impl IntoIterator<Item = ZitadelPrincipalKind>) -> Self {
        self.callers = Some(callers.into_iter().collect());
        self
    }

    /// Reads a rule strictly: a mistake never opens an entry.
    fn read(value: &Value) -> Result<Self> {
        let rule: Self = serde_json::from_value(value.clone()).map_err(|_| malformed())?;
        let keys = value.as_object().ok_or_else(malformed)?;
        let null = keys.values().any(Value::is_null);
        let empty = |list: &[String]| list.iter().any(String::is_empty);
        let login = rule.login.as_ref();
        if null
            || (rule.public && keys.len() > 1)
            || empty(&rule.scopes)
            || empty(&rule.roles)
            || login.is_some_and(|l| empty(&l.acr) || l.max_age_seconds == Some(0))
            || rule.callers.as_ref().is_some_and(Vec::is_empty)
        {
            return Err(malformed());
        }
        Ok(rule)
    }

    /// The rule in a `_meta` object. `None` without the key.
    fn of(meta: Option<&MetaObject>) -> Result<Option<Self>> {
        meta.and_then(|m| m.0.get(Self::KEY))
            .map(Self::read)
            .transpose()
    }
}

/// The `_meta` of an entry with this rule.
#[must_use]
pub fn rule(access: ZitadelAccess) -> MetaObject {
    let mut meta = serde_json::Map::new();
    meta.insert(
        ZitadelAccess::KEY.to_owned(),
        serde_json::to_value(access).unwrap_or(Value::Null),
    );
    MetaObject(meta)
}

/// Joins the `_meta` of [`rule`] and [`coaz`].
#[must_use]
pub fn meta(parts: impl IntoIterator<Item = MetaObject>) -> MetaObject {
    MetaObject(parts.into_iter().flat_map(|m| m.0).collect())
}

/// The checked caller of the request of a tool, from the `Parts` that `rmcp` gives it.
/// `None` for a public call without a token.
#[must_use]
pub fn caller(parts: &http::request::Parts) -> Option<ZitadelPrincipal> {
    parts.extensions.get::<ZitadelPrincipal>().cloned()
}

/// The default lifetime of a URL question.
const QUESTION_LIFE: Duration = Duration::from_mins(10);

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    #[test]
    fn a_rule_round_trips_through_meta() {
        let access = ZitadelAccess::new()
            .scopes(["todos:delete"])
            .roles(["admin"])
            .team(ZitadelTeamRule::argument("team_id"))
            .login(ZitadelLoginRule::mfa().max_age_seconds(300))
            .callers([ZitadelPrincipalKind::User]);
        let meta = rule(access.clone());
        assert_eq!(
            meta.0[ZitadelAccess::KEY],
            json!({
                "scopes": ["todos:delete"],
                "roles": ["admin"],
                "team": {"argument": "team_id"},
                "login": {"mfa": true, "maxAgeSeconds": 300},
                "callers": ["user"],
            })
        );
        assert_eq!(ZitadelAccess::of(Some(&meta)).unwrap(), Some(access));
        assert_eq!(ZitadelAccess::of(None).unwrap(), None);
    }

    #[test]
    fn a_malformed_rule_is_refused() {
        for bad in [
            json!(null),
            json!([]),
            json!({"scope": ["a"]}),
            json!({"proof": "dpop"}),
            json!({"public": true, "scopes": ["a"]}),
            json!({"public": true, "scopes": []}),
            json!({"scopes": [""]}),
            json!({"scopes": null}),
            json!({"callers": []}),
            json!({"callers": ["admin"]}),
            json!({"team": {"arg": "x"}}),
            json!({"login": {"maxAgeSeconds": 0}}),
        ] {
            assert!(ZitadelAccess::read(&bad).is_err(), "{bad}");
        }
    }
}
