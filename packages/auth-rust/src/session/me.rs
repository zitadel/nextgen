use super::ZitadelUserSession;
use super::sources::{ZitadelHostedSession, path_segment};
use crate::credential::ZitadelSecret;
use crate::failure::{Result, ZitadelAuthError};
use http::{Method, StatusCode};
use serde_json::Value;

/// The reads that a logged-in user makes about their own account, with the session of the
/// request. Each read answers with the document of ZITADEL.
#[derive(Clone)]
pub struct ZitadelMe {
    hosted: ZitadelHostedSession,
    token: ZitadelSecret,
}

/// Where a read lives.
enum Scope {
    /// Below the project, which a `project_id` value of the query replaces.
    Project(&'static str),
    /// Outside of the projects.
    Platform(&'static str),
}

impl ZitadelHostedSession {
    /// The reads of the user of a session. None for a session without a token.
    pub fn me(&self, session: &ZitadelUserSession) -> Option<ZitadelMe> {
        let token = session.tokens.access_token.reveal();
        (!token.is_empty()).then(|| ZitadelMe {
            hosted: self.clone(),
            token: ZitadelSecret::new(token),
        })
    }
}

impl ZitadelMe {
    async fn get(&self, scope: Scope, query: &[(&str, &str)]) -> Result<Value> {
        let server = self
            .hosted
            .server
            .as_ref()
            .ok_or_else(|| ZitadelAuthError::config_invalid("server"))?;
        let mut query = query.to_vec();
        let path = match scope {
            Scope::Project(rest) => {
                let named = query.iter().position(|(name, _)| *name == "project_id");
                let project = named.map_or_else(
                    || self.hosted.project_id.to_string(),
                    |at| query.remove(at).1.to_owned(),
                );
                format!("api/v1/projects/{}/{rest}", path_segment(&project))
            }
            Scope::Platform(path) => path.to_owned(),
        };
        let mut address = format!("{}/{path}", server.as_str().trim_end_matches('/'));
        if !query.is_empty() {
            let mut pairs = url::form_urlencoded::Serializer::new(String::new());
            pairs.extend_pairs(query);
            address.push('?');
            address.push_str(&pairs.finish());
        }
        let request =
            ZitadelHostedSession::request(Method::GET, &address, self.token.reveal(), None)?;
        let response = self
            .hosted
            .send(request)
            .await
            .map_err(ZitadelAuthError::server_unavailable)?;
        if response.status().is_server_error() || response.status() == StatusCode::TOO_MANY_REQUESTS
        {
            return Err(ZitadelAuthError::unavailable());
        }
        if response.status() != StatusCode::OK {
            return Err(refused(&response));
        }
        serde_json::from_slice(response.body())
            .map_err(|_| ZitadelAuthError::server_refused(None, None))
    }

    /// The profile of the user.
    pub async fn profile(&self, query: &[(&str, &str)]) -> Result<Value> {
        self.get(Scope::Project("users/me"), query).await
    }

    /// The schema of the user.
    pub async fn user_schema(&self, query: &[(&str, &str)]) -> Result<Value> {
        self.get(Scope::Project("users/me/schema"), query).await
    }

    /// This session.
    pub async fn session_details(&self, query: &[(&str, &str)]) -> Result<Value> {
        self.get(Scope::Project("sessions/me"), query).await
    }

    /// All sessions of the user.
    pub async fn sessions(&self, query: &[(&str, &str)]) -> Result<Value> {
        self.get(Scope::Project("users/me/sessions"), query).await
    }

    /// The passkeys.
    pub async fn passkeys(&self, query: &[(&str, &str)]) -> Result<Value> {
        self.get(Scope::Project("users/me/passkeys"), query).await
    }

    /// The linked accounts of other providers.
    pub async fn identity_links(&self, query: &[(&str, &str)]) -> Result<Value> {
        self.get(Scope::Project("users/me/identity_links"), query)
            .await
    }

    /// What the user consented to.
    pub async fn consents(&self, query: &[(&str, &str)]) -> Result<Value> {
        self.get(Scope::Project("users/me/consents"), query).await
    }

    /// Whether a password is set.
    pub async fn password_state(&self, query: &[(&str, &str)]) -> Result<Value> {
        self.get(Scope::Project("users/me/password"), query).await
    }

    /// The personal access tokens.
    pub async fn access_tokens(&self, query: &[(&str, &str)]) -> Result<Value> {
        let path = "api/v1/platform/users/me/personal_access_tokens";
        self.get(Scope::Platform(path), query).await
    }

    /// The teams of the user.
    pub async fn teams(&self, query: &[(&str, &str)]) -> Result<Value> {
        self.get(Scope::Project("users/me/teams"), query).await
    }
}

#[cfg(test)]
#[cfg(feature = "tokio")]
#[path = "me_test.rs"]
mod tests;

/// The refusal of the server, with its `error` and `error_description`.
fn refused(response: &http::Response<bytes::Bytes>) -> ZitadelAuthError {
    let json = response
        .headers()
        .get(http::header::CONTENT_TYPE)
        .and_then(|v| v.to_str().ok())
        .and_then(|v| v.split(';').next())
        .is_some_and(|v| v.trim().eq_ignore_ascii_case("application/json"));
    let answer: Value = json
        .then(|| serde_json::from_slice(response.body()).ok())
        .flatten()
        .unwrap_or_default();
    let text = |name: &str| answer[name].as_str().map(str::to_owned);
    ZitadelAuthError::server_refused(text("error"), text("error_description"))
}
