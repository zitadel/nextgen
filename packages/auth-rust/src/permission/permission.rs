use crate::dialect::ZitadelPrincipal;
use crate::failure::{Result, ZitadelAuthError};
use crate::identifier::{ZitadelRole, ZitadelScope, ZitadelTeamId};
use async_trait::async_trait;
use std::sync::Arc;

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

    /// True for a decider that replaces the one of the library for roles.
    fn answers_roles(&self) -> bool {
        false
    }

    /// True for a decider that replaces the one of the library for scopes.
    fn answers_scopes(&self) -> bool {
        false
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
    fn answers_roles(&self) -> bool {
        (**self).answers_roles()
    }
    fn answers_scopes(&self) -> bool {
        (**self).answers_scopes()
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
                let (ZitadelSubject::Role(role), None) = (&q.subject, &q.object) else {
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
            .map(|q| match (&q.subject, &q.object) {
                (ZitadelSubject::Scope(scope), None) => {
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
        questions.iter().try_for_each(check)?;
        one_each(decider.decide(questions).await?, questions.len())
    }

    /// A role or a scope without an object is in the token. All else is for the decider of the
    /// application.
    pub(crate) async fn ask(&self, question: ZitadelQuestion) -> Result<ZitadelAnswer> {
        check(&question)?;
        let own = self.actions.as_deref();
        let decider: &dyn ZitadelDecider = match (&question.subject, &question.object) {
            (ZitadelSubject::Role(_), None) if !own.is_some_and(ZitadelDecider::answers_roles) => {
                &ZitadelRoleDecider
            }
            (ZitadelSubject::Scope(_), None)
                if !own.is_some_and(ZitadelDecider::answers_scopes) =>
            {
                &ZitadelScopeDecider
            }
            _ => self
                .actions
                .as_deref()
                .ok_or_else(|| ZitadelAuthError::config_invalid("decider"))?,
        };
        let answers = decider.decide(std::slice::from_ref(&question)).await?;
        one_each(answers, 1)?
            .pop()
            .ok_or_else(|| ZitadelAuthError::server_refused(None, None))
    }
}

/// A decider that does not answer every question has not said yes.
/// An empty name asks about nothing, so no decider sees it.
fn check(question: &ZitadelQuestion) -> Result<()> {
    if matches!(&question.subject, ZitadelSubject::Action(a) if a.as_str().is_empty()) {
        return Err(ZitadelAuthError::config_invalid("action"));
    }
    if matches!(&question.subject, ZitadelSubject::Role(r) if r.as_str().is_empty()) {
        return Err(ZitadelAuthError::config_invalid("role"));
    }
    if matches!(&question.subject, ZitadelSubject::Scope(s) if s.as_str().is_empty()) {
        return Err(ZitadelAuthError::config_invalid("scope"));
    }
    if question
        .object
        .as_ref()
        .is_some_and(|o| o.kind.is_empty() || o.id.is_empty())
    {
        return Err(ZitadelAuthError::config_invalid("object"));
    }
    Ok(())
}

fn one_each(answers: Vec<ZitadelAnswer>, questions: usize) -> Result<Vec<ZitadelAnswer>> {
    (answers.len() == questions)
        .then_some(answers)
        .ok_or_else(|| ZitadelAuthError::server_refused(None, None))
}

#[cfg(test)]
#[path = "permission_test.rs"]
mod tests;
