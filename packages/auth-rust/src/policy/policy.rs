use crate::dialect::{ZitadelPrincipal, ZitadelPrincipalKind};
use crate::failure::{Result, ZitadelAuthError};
use rmcp::model::MetaObject;
use serde::{Deserialize, Serialize};
use serde_json::{Map, Value};

use super::coaz::{self, ZitadelCoazEvaluation};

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

/// The proof of possession that an entry needs.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Serialize, Deserialize)]
#[non_exhaustive]
pub enum ZitadelProof {
    /// Only DPoP-bound tokens with a valid proof (RFC 9449).
    #[serde(rename = "dpop")]
    DPoP,
}

/// The policy of one tool, prompt or resource. Every field is optional.
#[derive(Debug, Clone, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ZitadelPolicy {
    /// The entry needs no token. No other field can be set with it.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub public: bool,
    /// Every one is needed.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub scopes: Vec<String>,
    /// All of them in the active team.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub roles: Vec<String>,
    /// The team rule.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub team: Option<ZitadelTeamRule>,
    /// The login rule.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub login: Option<ZitadelLoginRule>,
    /// The proof of possession that the entry needs.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub proof: Option<ZitadelProof>,
    /// Narrows the callers of the endpoint.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub callers: Option<Vec<ZitadelPrincipalKind>>,
    /// Who sees the entry in a list: every caller, or only one who may use it. It allows no
    /// call. `None` takes the setting of the endpoint.
    #[serde(
        default,
        rename = "visibleToEveryone",
        skip_serializing_if = "Option::is_none"
    )]
    pub visible_to_everyone: Option<bool>,
    /// The questions that the policy server answers for the entry, one for each evaluation. They
    /// are written in their own `_meta` key, not in the access object.
    #[serde(skip)]
    pub coaz: Vec<ZitadelCoazEvaluation>,
}

pub(super) fn words(values: impl IntoIterator<Item = impl Into<String>>) -> Vec<String> {
    values.into_iter().map(Into::into).collect()
}

pub(super) fn malformed() -> ZitadelAuthError {
    ZitadelAuthError::config_invalid(ZitadelPolicy::KEY)
}

impl ZitadelPolicy {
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

    /// Every role in the active team.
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

    /// The proof of possession that the entry needs.
    #[must_use]
    pub fn proof(mut self, proof: ZitadelProof) -> Self {
        self.proof = Some(proof);
        self
    }

    /// Who sees the entry in a list: every caller, or only one who may use it.
    #[must_use]
    pub fn visible_to_everyone(mut self, everyone: bool) -> Self {
        self.visible_to_everyone = Some(everyone);
        self
    }

    /// Narrows the callers.
    #[must_use]
    pub fn callers(mut self, callers: impl IntoIterator<Item = ZitadelPrincipalKind>) -> Self {
        self.callers = Some(callers.into_iter().collect());
        self
    }

    /// Questions for the policy server, which the endpoint needs a decider for.
    #[must_use]
    pub fn coaz(mut self, evaluations: impl IntoIterator<Item = ZitadelCoazEvaluation>) -> Self {
        self.coaz = evaluations.into_iter().collect();
        self
    }

    /// Reads a rule strictly: a mistake never opens an entry.
    pub(crate) fn read(value: &Value) -> Result<Self> {
        let rule: Self = serde_json::from_value(value.clone()).map_err(|_| malformed())?;
        let keys = value.as_object().ok_or_else(malformed)?;
        let holds_null = |v: &Value| {
            v.is_null()
                || v.as_object()
                    .is_some_and(|o| o.values().any(Value::is_null))
        };
        // A nested rule is an object, never a list of its fields.
        let listed = ["team", "login"]
            .iter()
            .any(|k| keys.get(*k).is_some_and(Value::is_array));
        let null = listed || keys.values().any(holds_null);
        let argument = rule.team.as_ref().and_then(|t| t.argument.as_deref());
        let empty = |list: &[String]| list.iter().any(String::is_empty);
        let login = rule.login.as_ref();
        if null
            || (rule.public && keys.len() > 1)
            || argument == Some("")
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
    pub(crate) fn of(meta: Option<&MetaObject>) -> Result<Option<Self>> {
        meta.and_then(|m| m.0.get(Self::KEY))
            .map(Self::read)
            .transpose()
    }
}

/// The `_meta` of an entry with this policy. The access object sits under
/// [`ZitadelPolicy::KEY`] and holds only the fields that are set. The questions sit under the key
/// of a mapping. Nothing is written for an empty policy.
#[must_use]
pub fn create(mut policy: ZitadelPolicy) -> MetaObject {
    let mut meta = Map::new();
    let coaz = coaz::wire(&policy.coaz);
    // The questions are written in their own key, so they are cleared before the access object.
    policy.coaz.clear();
    if let Ok(Value::Object(access)) = serde_json::to_value(policy)
        && !access.is_empty()
    {
        meta.insert(ZitadelPolicy::KEY.to_owned(), Value::Object(access));
    }
    if let Some(mapping) = coaz {
        meta.insert(coaz::KEY.to_owned(), mapping);
    }
    MetaObject(meta)
}

/// The `_meta` of an entry that needs all of these roles in the active team.
#[must_use]
pub fn roles(roles: impl IntoIterator<Item = impl Into<String>>) -> MetaObject {
    create(ZitadelPolicy::new().roles(roles))
}

/// The `_meta` of an entry that needs every one of these scopes.
#[must_use]
pub fn scopes(scopes: impl IntoIterator<Item = impl Into<String>>) -> MetaObject {
    create(ZitadelPolicy::new().scopes(scopes))
}

/// The expression for the value of a tool argument, to use as the ID of a [`coaz`](super::coaz)
/// question.
#[must_use]
pub fn arg(name: &str) -> String {
    format!("$params.arguments.{name}")
}

/// The checked caller of the request of a tool, from the `Parts` that `rmcp` gives it.
/// `None` for a public call without a token.
#[must_use]
pub fn caller(parts: &http::request::Parts) -> Option<ZitadelPrincipal> {
    parts.extensions.get::<ZitadelPrincipal>().cloned()
}

#[cfg(test)]
#[path = "policy_test.rs"]
mod tests;
