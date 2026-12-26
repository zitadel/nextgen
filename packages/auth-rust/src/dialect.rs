//! What differs between ZITADEL versions: claim names and scopes. Also the caller of a request.

use std::collections::{BTreeMap, BTreeSet};
use std::sync::Arc;

use async_trait::async_trait;

use crate::credential::ZitadelAccessToken;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::{
    ZitadelAudience, ZitadelClientId, ZitadelIdpId, ZitadelIssuer, ZitadelProjectId, ZitadelRole,
    ZitadelScope, ZitadelTeamId, ZitadelUserId,
};
use crate::jose::ZitadelClaims;

/// The kind of a caller.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Hash, serde::Serialize, serde::Deserialize)]
#[serde(rename_all = "lowercase")]
#[non_exhaustive]
pub enum ZitadelPrincipalKind {
    /// A person who logged in.
    User,
    /// A job or another application.
    Service,
}

/// The caller of a request, read from a token.
#[derive(Debug, Clone, serde::Serialize)]
#[non_exhaustive]
pub struct ZitadelPrincipal {
    /// Person or service.
    pub kind: ZitadelPrincipalKind,
    /// The `sub` claim.
    pub id: ZitadelUserId,
    /// The team that the roles belong to.
    pub team: Option<ZitadelTeamId>,
    /// Scopes of the token.
    pub scopes: Vec<ZitadelScope>,
    /// The application that got the token.
    pub client_id: Option<ZitadelClientId>,
    /// The login class.
    pub acr: Option<String>,
    /// The login methods.
    pub amr: Vec<String>,
    /// The time of the login, in seconds since 1970.
    pub auth_time: Option<u64>,
    /// Who acts for the user (`act.sub`, RFC 8693).
    pub actor: Option<ZitadelUserId>,
    /// All claims.
    pub claims: ZitadelClaims,
    /// The token that was checked. It is never serialized.
    #[serde(skip)]
    pub token: Option<ZitadelAccessToken>,
    roles: BTreeMap<String, BTreeSet<String>>,
}

impl ZitadelPrincipal {
    /// The `sub` claim.
    pub fn id(&self) -> &ZitadelUserId {
        &self.id
    }

    /// The roles, of one team or of all teams.
    pub fn roles(&self, team: Option<&ZitadelTeamId>) -> Vec<ZitadelRole> {
        self.roles
            .iter()
            .filter(|(_, teams)| team.is_none_or(|t| teams.contains(t.as_str())))
            .filter_map(|(role, _)| role.parse().ok())
            .collect()
    }

    /// True when the caller has the role, in the team when one is named.
    pub fn has_role(&self, role: &ZitadelRole, team: Option<&ZitadelTeamId>) -> bool {
        self.roles
            .get(role.as_str())
            .is_some_and(|teams| team.is_none_or(|t| teams.contains(t.as_str())))
    }

    /// True when the token has the scope.
    pub fn has_scope(&self, scope: &ZitadelScope) -> bool {
        self.scopes.contains(scope)
    }

    fn from_claims(
        claims: &ZitadelClaims,
        team: Option<ZitadelTeamId>,
        roles: BTreeMap<String, BTreeSet<String>>,
    ) -> Result<Self> {
        let subject = claims
            .string("sub")
            .ok_or_else(|| ZitadelAuthError::token_invalid("sub"))?;
        let scopes = claims
            .strings("scope")
            .iter()
            .flat_map(|s| s.split_whitespace())
            .filter_map(|s| s.parse().ok())
            .collect();
        let client_id = claims.string("client_id");
        let acr = claims.string("acr").map(str::to_owned);
        let amr: Vec<String> = claims
            .strings("amr")
            .into_iter()
            .map(str::to_owned)
            .collect();
        let auth_time = claims.number("auth_time");
        let person = auth_time.is_some()
            || acr.is_some()
            || !amr.is_empty()
            || claims.string("sid").is_some();
        // ZITADEL v4 answers introspection of a machine token with `amr` and `auth_time` too.
        // There `client_id` is the account name of the machine.
        let machine =
            client_id.is_some_and(|c| c == subject || Some(c) == claims.string("username"));
        Ok(Self {
            kind: if person && !machine {
                ZitadelPrincipalKind::User
            } else {
                ZitadelPrincipalKind::Service
            },
            id: subject.parse()?,
            team,
            scopes,
            client_id: client_id.and_then(|c| c.parse().ok()),
            acr,
            amr,
            auth_time,
            actor: claims
                .get("act")
                .and_then(|act| act.get("sub"))
                .and_then(|sub| sub.as_str())
                .and_then(|sub| sub.parse().ok()),
            claims: claims.clone(),
            token: None,
            roles,
        })
    }
}

/// Reads the claims and builds the scopes of one ZITADEL version.
pub trait ZitadelDialect: Send + Sync {
    /// The scopes that a login needs.
    fn scopes(
        &self,
        team: Option<&ZitadelTeamId>,
        idp_hint: Option<&ZitadelIdpId>,
        projects: &[ZitadelProjectId],
    ) -> Vec<ZitadelScope>;
    /// The caller that the claims describe.
    fn principal(&self, claims: &ZitadelClaims) -> Result<ZitadelPrincipal>;
}

fn parsed(names: &[String]) -> Vec<ZitadelScope> {
    names.iter().filter_map(|n| n.parse().ok()).collect()
}

/// ZITADEL v4.
#[derive(Debug, Clone, Copy, Default)]
pub struct ZitadelV4Dialect;

impl ZitadelDialect for ZitadelV4Dialect {
    fn scopes(
        &self,
        team: Option<&ZitadelTeamId>,
        idp_hint: Option<&ZitadelIdpId>,
        projects: &[ZitadelProjectId],
    ) -> Vec<ZitadelScope> {
        let mut names = vec![
            "urn:zitadel:iam:user:resourceowner".to_owned(),
            "urn:zitadel:iam:org:projects:roles".to_owned(),
        ];
        names.extend(team.map(|t| format!("urn:zitadel:iam:org:id:{t}")));
        names.extend(
            idp_hint
                .filter(|h| !h.as_str().is_empty())
                .map(|h| format!("urn:zitadel:iam:org:idp:id:{h}")),
        );
        names.extend(
            projects
                .iter()
                .map(|p| format!("urn:zitadel:iam:org:project:id:{p}:aud")),
        );
        parsed(&names)
    }

    fn principal(&self, claims: &ZitadelClaims) -> Result<ZitadelPrincipal> {
        let mut roles = BTreeMap::new();
        if let Some(object) = claims
            .get("urn:zitadel:iam:org:project:roles")
            .and_then(|v| v.as_object())
        {
            for (role, teams) in object {
                let teams = teams
                    .as_object()
                    .map_or_else(std::collections::BTreeSet::new, |t| {
                        t.keys().cloned().collect()
                    });
                roles.insert(role.clone(), teams);
            }
        }
        let team = claims
            .string("urn:zitadel:iam:user:resourceowner:id")
            .and_then(|t| t.parse().ok());
        let mut principal = ZitadelPrincipal::from_claims(claims, team, roles)?;
        // A signed access token of a person has no claim of the login, but its audience holds
        // the application in `client_id`. A machine is never in its own audience.
        if let Some(client) = claims.string("client_id")
            && claims.strings("aud").contains(&client)
            && client != principal.id.as_str()
            && claims.string("username") != Some(client)
        {
            principal.kind = ZitadelPrincipalKind::User;
        }
        Ok(principal)
    }
}

/// ZITADEL v5.
#[derive(Debug, Clone, Copy, Default)]
pub struct ZitadelV5Dialect;

impl ZitadelDialect for ZitadelV5Dialect {
    fn scopes(
        &self,
        team: Option<&ZitadelTeamId>,
        idp_hint: Option<&ZitadelIdpId>,
        _projects: &[ZitadelProjectId],
    ) -> Vec<ZitadelScope> {
        let mut names = Vec::new();
        names.extend(team.map(|t| format!("team:{t}")));
        names.extend(
            idp_hint
                .filter(|h| !h.as_str().is_empty())
                .map(|h| format!("idp:{h}")),
        );
        parsed(&names)
    }

    fn principal(&self, claims: &ZitadelClaims) -> Result<ZitadelPrincipal> {
        let team: Option<ZitadelTeamId> = claims.string("team_id").and_then(|t| t.parse().ok());
        let teams: BTreeSet<String> = team.iter().map(ToString::to_string).collect();
        let roles = claims
            .strings("roles")
            .into_iter()
            .map(|role| (role.to_owned(), teams.clone()))
            .collect();
        ZitadelPrincipal::from_claims(claims, team, roles)
    }
}

/// What a resource expects of a token.
#[derive(Debug, Clone)]
pub struct ZitadelExpectation {
    pub(crate) issuer: ZitadelIssuer,
    pub(crate) audiences: Vec<ZitadelAudience>,
    pub(crate) token_type: Option<String>,
}

impl ZitadelExpectation {
    /// Needs at least one audience.
    pub fn new(
        issuer: ZitadelIssuer,
        audiences: impl IntoIterator<Item = ZitadelAudience>,
    ) -> Result<Self> {
        let audiences: Vec<_> = audiences.into_iter().collect();
        if audiences.is_empty() {
            return Err(ZitadelAuthError::config_invalid("audiences"));
        }
        Ok(Self {
            issuer,
            audiences,
            token_type: None,
        })
    }

    /// The expected `typ` header.
    #[must_use]
    pub fn token_type(mut self, token_type: &str) -> Self {
        self.token_type = Some(token_type.to_owned());
        self
    }

    /// The issuer that a token must name.
    pub fn issuer(&self) -> &ZitadelIssuer {
        &self.issuer
    }

    /// The accepted audiences.
    pub fn audiences(&self) -> &[ZitadelAudience] {
        &self.audiences
    }
}

/// Turns an access token into a principal.
#[async_trait]
pub trait ZitadelTokenVerifier: Send + Sync {
    /// Checks the token against the expectation.
    async fn verify(
        &self,
        token: &ZitadelAccessToken,
        want: &ZitadelExpectation,
    ) -> Result<ZitadelPrincipal>;
}

#[async_trait]
impl<T: ZitadelTokenVerifier + ?Sized> ZitadelTokenVerifier for Arc<T> {
    async fn verify(
        &self,
        token: &ZitadelAccessToken,
        want: &ZitadelExpectation,
    ) -> Result<ZitadelPrincipal> {
        (**self).verify(token, want).await
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use serde_json::json;

    fn claims(value: serde_json::Value) -> ZitadelClaims {
        serde_json::from_value(value).unwrap()
    }

    #[test]
    fn v4_roles_belong_to_teams() {
        let principal = ZitadelV4Dialect
            .principal(&claims(json!({
                "sub": "u", "auth_time": 1,
                "urn:zitadel:iam:user:resourceowner:id": "a",
                "urn:zitadel:iam:org:project:roles": {"admin": {"b": "b.test"}},
            })))
            .unwrap();
        let admin: ZitadelRole = "admin".parse().unwrap();
        assert_eq!(principal.kind, ZitadelPrincipalKind::User);
        assert!(principal.has_role(&admin, None));
        assert!(!principal.has_role(&admin, principal.team.as_ref()));
    }

    #[test]
    fn v5_reads_team_roles_scope_and_actor() {
        let principal = ZitadelV5Dialect
            .principal(&claims(json!({
                "sub": "job", "client_id": "job", "team_id": "t", "roles": ["r"],
                "scope": "a b", "act": {"sub": "support"},
            })))
            .unwrap();
        assert_eq!(principal.kind, ZitadelPrincipalKind::Service);
        assert_eq!(principal.roles(principal.team.as_ref()).len(), 1);
        assert!(principal.has_scope(&"b".parse().unwrap()));
        assert_eq!(principal.actor.unwrap().as_str(), "support");
    }

    #[test]
    fn scopes_differ_by_version() {
        let team: ZitadelTeamId = "t".parse().unwrap();
        let v4 = ZitadelV4Dialect.scopes(Some(&team), None, &[]);
        assert!(v4.iter().any(|s| s.as_str() == "urn:zitadel:iam:org:id:t"));
        assert_eq!(
            ZitadelV5Dialect.scopes(Some(&team), None, &[])[0].as_str(),
            "team:t"
        );
    }

    #[test]
    fn the_shared_callers_hold() {
        for case in crate::vectors::load("roles.json")["cases"]
            .as_array()
            .unwrap()
        {
            let claims: ZitadelClaims = serde_json::from_value(case["claims"].clone()).unwrap();
            let principal = if case["dialect"] == "v5" {
                ZitadelV5Dialect.principal(&claims)
            } else {
                ZitadelV4Dialect.principal(&claims)
            }
            .unwrap();
            let name = &case["name"];
            assert_eq!(
                serde_json::to_value(principal.kind).unwrap(),
                case["kind"],
                "{name}"
            );
            let team = principal.team.as_ref().map_or("", ZitadelTeamId::as_str);
            assert_eq!(team, case["team"].as_str().unwrap(), "{name}");
            let roles: serde_json::Map<String, serde_json::Value> =
                case["roles"].as_object().unwrap().clone();
            for (role, teams) in &roles {
                for team in teams.as_array().unwrap() {
                    let team: ZitadelTeamId = team.as_str().unwrap().parse().unwrap();
                    assert!(
                        principal.has_role(&role.parse().unwrap(), Some(&team)),
                        "{name}"
                    );
                }
            }
        }
    }
}
