//! Questions about what a caller may do, and who answers them.

use std::sync::Arc;

use async_trait::async_trait;

use crate::dialect::ZitadelPrincipal;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::{ZitadelRole, ZitadelScope, ZitadelTeamId};

/// Something that a caller wants to do with an object.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ZitadelAction(String);

impl ZitadelAction {
    /// The name of the action, such as `edit`.
    pub fn new(name: impl Into<String>) -> Self {
        Self(name.into())
    }

    /// The name.
    pub fn as_str(&self) -> &str {
        &self.0
    }
}

/// One object, such as a document.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ZitadelObjectRef {
    /// The kind, such as `document`.
    pub kind: String,
    /// The ID.
    pub id: String,
}

impl ZitadelObjectRef {
    /// An object.
    pub fn new(kind: impl Into<String>, id: impl Into<String>) -> Self {
        Self {
            kind: kind.into(),
            id: id.into(),
        }
    }
}

/// What a question is about.
#[derive(Debug, Clone, PartialEq, Eq)]
#[non_exhaustive]
pub enum ZitadelSubject {
    /// A role.
    Role(ZitadelRole),
    /// A scope.
    Scope(ZitadelScope),
    /// An action on an object.
    Action(ZitadelAction),
}

impl From<ZitadelRole> for ZitadelSubject {
    fn from(value: ZitadelRole) -> Self {
        Self::Role(value)
    }
}

impl From<ZitadelScope> for ZitadelSubject {
    fn from(value: ZitadelScope) -> Self {
        Self::Scope(value)
    }
}

impl From<ZitadelAction> for ZitadelSubject {
    fn from(value: ZitadelAction) -> Self {
        Self::Action(value)
    }
}

/// May this caller do this?
#[derive(Debug, Clone)]
#[non_exhaustive]
pub struct ZitadelQuestion {
    /// The caller.
    pub principal: ZitadelPrincipal,
    /// The role, scope or action.
    pub subject: ZitadelSubject,
    /// The object.
    pub object: Option<ZitadelObjectRef>,
    /// The team for a role. Default: the team of the caller.
    pub team: Option<ZitadelTeamId>,
}

impl ZitadelQuestion {
    /// A question without an object.
    pub fn new(principal: ZitadelPrincipal, subject: impl Into<ZitadelSubject>) -> Self {
        Self {
            principal,
            subject: subject.into(),
            object: None,
            team: None,
        }
    }

    /// Names the object.
    #[must_use]
    pub fn object(mut self, object: ZitadelObjectRef) -> Self {
        self.object = Some(object);
        self
    }

    /// Names the team.
    #[must_use]
    pub fn team(mut self, team: ZitadelTeamId) -> Self {
        self.team = Some(team);
        self
    }
}

/// The answer to one question.
#[derive(Debug, Clone, PartialEq, Eq)]
#[must_use]
#[non_exhaustive]
pub struct ZitadelAnswer {
    /// True when allowed.
    pub allowed: bool,
    /// Why.
    pub reason: String,
}

impl ZitadelAnswer {
    /// An answer.
    pub fn new(allowed: bool, reason: impl Into<String>) -> Self {
        Self {
            allowed,
            reason: reason.into(),
        }
    }
}

/// Answers questions. It returns one answer for each question, in order.
#[async_trait]
pub trait ZitadelDecider: Send + Sync {
    /// Decides.
    async fn decide(&self, questions: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>>;

    /// False when this decider can never answer actions, so that setup can refuse them.
    fn answers_actions(&self) -> bool {
        true
    }
}

#[async_trait]
impl<T: ZitadelDecider + ?Sized> ZitadelDecider for Arc<T> {
    async fn decide(&self, questions: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
        (**self).decide(questions).await
    }
    fn answers_actions(&self) -> bool {
        (**self).answers_actions()
    }
}

/// Answers role questions from the roles of the caller in one team.
#[derive(Debug, Clone, Copy, Default)]
pub struct ZitadelRoleDecider;

#[async_trait]
impl ZitadelDecider for ZitadelRoleDecider {
    async fn decide(&self, questions: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
        questions
            .iter()
            .map(|q| {
                let ZitadelSubject::Role(role) = &q.subject else {
                    return Err(ZitadelAuthError::config_invalid("decider"));
                };
                let team = q.team.as_ref().or(q.principal.team.as_ref());
                // Without a team there is no team to hold the role in.
                let allowed = team.is_some() && q.principal.has_role(role, team);
                Ok(ZitadelAnswer::new(allowed, "role"))
            })
            .collect()
    }

    fn answers_actions(&self) -> bool {
        false
    }
}

/// Answers scope questions from the scopes of the token.
#[derive(Debug, Clone, Copy, Default)]
pub struct ZitadelScopeDecider;

#[async_trait]
impl ZitadelDecider for ZitadelScopeDecider {
    async fn decide(&self, questions: &[ZitadelQuestion]) -> Result<Vec<ZitadelAnswer>> {
        questions
            .iter()
            .map(|q| match &q.subject {
                ZitadelSubject::Scope(scope) => {
                    Ok(ZitadelAnswer::new(q.principal.has_scope(scope), "scope"))
                }
                _ => Err(ZitadelAuthError::config_invalid("decider")),
            })
            .collect()
    }

    fn answers_actions(&self) -> bool {
        false
    }
}

/// Roles and scopes go to the library, actions to the decider of the application.
#[derive(Clone, Default)]
pub(crate) struct Deciders {
    pub actions: Option<Arc<dyn ZitadelDecider>>,
}

impl Deciders {
    /// Actions only: the decider of the application answers all at once.
    pub(crate) async fn ask_all(
        &self,
        questions: &[ZitadelQuestion],
    ) -> Result<Vec<ZitadelAnswer>> {
        let decider = self
            .actions
            .as_deref()
            .ok_or_else(|| ZitadelAuthError::config_invalid("decider"))?;
        let answers = decider.decide(questions).await?;
        // A decider that does not answer every question has not said yes.
        (answers.len() == questions.len())
            .then_some(answers)
            .ok_or_else(|| ZitadelAuthError::permission_missing(Vec::new()))
    }

    pub(crate) async fn ask(&self, question: ZitadelQuestion) -> Result<ZitadelAnswer> {
        let decider: &dyn ZitadelDecider = match question.subject {
            ZitadelSubject::Role(_) => &ZitadelRoleDecider,
            ZitadelSubject::Scope(_) => &ZitadelScopeDecider,
            ZitadelSubject::Action(_) => self
                .actions
                .as_deref()
                .ok_or_else(|| ZitadelAuthError::config_invalid("decider"))?,
        };
        let answers = decider.decide(std::slice::from_ref(&question)).await?;
        // A decider without an answer has not said yes.
        answers
            .into_iter()
            .next()
            .ok_or_else(|| ZitadelAuthError::permission_missing(Vec::new()))
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::dialect::{ZitadelDialect, ZitadelV5Dialect};
    use serde_json::json;

    fn principal() -> ZitadelPrincipal {
        let claims = serde_json::from_value(
            json!({"sub": "u", "team_id": "t", "roles": ["admin"], "scope": "owner"}),
        )
        .unwrap();
        ZitadelV5Dialect.principal(&claims).unwrap()
    }

    #[tokio::test]
    async fn a_scope_never_passes_a_role_check() {
        let deciders = Deciders::default();
        let ask =
            |subject: ZitadelSubject| deciders.ask(ZitadelQuestion::new(principal(), subject));
        assert!(ask(ZitadelRole::new("admin").into()).await.unwrap().allowed);
        assert!(!ask(ZitadelRole::new("owner").into()).await.unwrap().allowed);
        assert!(
            ask(ZitadelScope::new("owner").into())
                .await
                .unwrap()
                .allowed
        );
        assert!(matches!(
            ask(ZitadelAction::new("edit").into()).await,
            Err(ZitadelAuthError::ConfigInvalid { .. })
        ));
    }

    #[tokio::test]
    async fn a_role_counts_only_in_its_team() {
        let question = ZitadelQuestion::new(principal(), ZitadelRole::new("admin"))
            .team(ZitadelTeamId::new("other"));
        assert!(!Deciders::default().ask(question).await.unwrap().allowed);
    }
}
