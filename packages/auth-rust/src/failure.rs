//! The one error type, the closed code list, problem details and challenges.

use std::borrow::Cow;
use std::fmt;
use std::sync::Arc;

use http::{HeaderValue, StatusCode};
use url::Url;

/// The result type of the library.
pub type Result<T, E = ZitadelAuthError> = std::result::Result<T, E>;

type Source = Arc<dyn std::error::Error + Send + Sync>;

macro_rules! codes {
    ($($(#[$doc:meta])* $variant:ident => $text:literal),* $(,)?) => {
        /// One code of the closed list. It is equal in all libraries.
        #[derive(Debug, Clone, Copy, PartialEq, Eq, Hash)]
        #[non_exhaustive]
        pub enum ZitadelErrorCode {
            $($(#[$doc])* $variant),*
        }

        impl ZitadelErrorCode {
            /// Every code.
            pub const ALL: [Self; [$($text),*].len()] = [$(Self::$variant),*];

            /// The snake case code.
            pub fn as_str(self) -> &'static str {
                match self {
                    $(Self::$variant => $text),*
                }
            }
        }
    };
}

codes!(
    /// The login is too weak or too old.
    AssuranceRequired => "assurance_required",
    /// The login answer matches no attempt.
    CallbackInvalid => "callback_invalid",
    /// A setting is wrong or missing.
    ConfigInvalid => "config_invalid",
    /// A signer of the application failed.
    CredentialFailed => "credential_failed",
    /// Another issuer was named.
    IssuerMismatch => "issuer_mismatch",
    /// A login server is not accepted.
    IssuerNotAllowed => "issuer_not_allowed",
    /// The login was refused.
    LoginRefused => "login_refused",
    /// There is no session.
    LoginRequired => "login_required",
    /// A scope, role or team is missing.
    PermissionMissing => "permission_missing",
    /// A proof does not match.
    ProofInvalid => "proof_invalid",
    /// A proof or message was used before.
    ProofRepeated => "proof_repeated",
    /// The renewal of a session was refused.
    RenewalRefused => "renewal_refused",
    /// The server refused a standard.
    ServerRefused => "server_refused",
    /// The server did not answer.
    ServerUnavailable => "server_unavailable",
    /// The session does not fit into cookies.
    SessionTooLarge => "session_too_large",
    /// A store, cache or lock failed.
    StoreUnavailable => "store_unavailable",
    /// The token is no longer valid in time.
    TokenExpired => "token_expired",
    /// The token is wrong.
    TokenInvalid => "token_invalid",
    /// The same request can work a moment later.
    TryAgain => "try_again",
    /// A webhook call is not from ZITADEL.
    WebhookInvalid => "webhook_invalid",
);

impl ZitadelErrorCode {
    /// True when the same call can work later.
    pub fn is_temporary(self) -> bool {
        matches!(
            self,
            Self::CredentialFailed
                | Self::ServerUnavailable
                | Self::StoreUnavailable
                | Self::TryAgain
        )
    }

    /// The HTTP status with which a guard answers this error.
    pub fn status(self) -> StatusCode {
        match self {
            Self::LoginRequired
            | Self::AssuranceRequired
            | Self::ProofInvalid
            | Self::ProofRepeated
            | Self::TokenExpired
            | Self::TokenInvalid
            | Self::WebhookInvalid => StatusCode::UNAUTHORIZED,
            Self::CallbackInvalid | Self::IssuerMismatch => StatusCode::BAD_REQUEST,
            Self::LoginRefused | Self::PermissionMissing => StatusCode::FORBIDDEN,
            Self::ServerRefused => StatusCode::BAD_GATEWAY,
            Self::ConfigInvalid
            | Self::IssuerNotAllowed
            | Self::RenewalRefused
            | Self::SessionTooLarge => StatusCode::INTERNAL_SERVER_ERROR,
            Self::CredentialFailed
            | Self::ServerUnavailable
            | Self::StoreUnavailable
            | Self::TryAgain => StatusCode::SERVICE_UNAVAILABLE,
        }
    }
}

impl fmt::Display for ZitadelErrorCode {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(self.as_str())
    }
}

/// Every error of the library.
#[derive(Debug, Clone, thiserror::Error)]
#[non_exhaustive]
pub enum ZitadelAuthError {
    /// The login is too weak or too old (RFC 9470).
    #[error("a stronger or newer login is required")]
    #[non_exhaustive]
    AssuranceRequired {
        /// The accepted `acr` values.
        acr_values: Vec<String>,
        /// The oldest accepted login.
        max_age_seconds: Option<u64>,
    },
    /// The login answer matches no attempt.
    #[error("the login answer does not match a login attempt")]
    #[non_exhaustive]
    CallbackInvalid,
    /// A setting is wrong or missing.
    #[error("invalid configuration: {field}")]
    #[non_exhaustive]
    ConfigInvalid {
        /// The name of the value.
        field: Cow<'static, str>,
    },
    /// A signer of the application failed.
    #[error("the credential of the application failed")]
    #[non_exhaustive]
    CredentialFailed {
        /// The cause.
        #[source]
        source: Option<Source>,
    },
    /// Another issuer was named.
    #[error("the issuer does not match")]
    #[non_exhaustive]
    IssuerMismatch,
    /// A login server is not accepted.
    #[error("the login server is not accepted")]
    #[non_exhaustive]
    IssuerNotAllowed,
    /// The login was refused.
    #[error("login refused")]
    #[non_exhaustive]
    LoginRefused {
        /// The reason, for the developer.
        reason: Cow<'static, str>,
    },
    /// There is no session, or it ended.
    #[error("login required")]
    #[non_exhaustive]
    LoginRequired {
        /// Starts a new login.
        login_url: Option<Url>,
    },
    /// A scope, role or team is missing.
    #[error("permission missing")]
    #[non_exhaustive]
    PermissionMissing {
        /// The scopes that are needed.
        scopes: Vec<String>,
    },
    /// A proof does not match.
    #[error("the proof is invalid")]
    #[non_exhaustive]
    ProofInvalid,
    /// A proof or message was used before.
    #[error("the proof was already used")]
    #[non_exhaustive]
    ProofRepeated,
    /// The renewal was refused.
    #[error("the renewal of the session was refused")]
    #[non_exhaustive]
    RenewalRefused,
    /// The server refused a request or lacks a part.
    #[error("the server refused the request")]
    #[non_exhaustive]
    ServerRefused {
        /// The `error` value of the server.
        server_error: Option<String>,
        /// The `error_description`. Never logged.
        server_description: Option<String>,
    },
    /// The server did not answer.
    #[error("server unavailable")]
    #[non_exhaustive]
    ServerUnavailable {
        /// The cause.
        #[source]
        source: Option<Source>,
    },
    /// The session does not fit into cookies.
    #[error("the session is too large for a cookie")]
    #[non_exhaustive]
    SessionTooLarge,
    /// A store, cache or lock failed.
    #[error("store unavailable")]
    #[non_exhaustive]
    StoreUnavailable {
        /// The cause.
        #[source]
        source: Option<Source>,
    },
    /// The token is expired.
    #[error("the token is expired")]
    #[non_exhaustive]
    TokenExpired,
    /// The token is wrong.
    #[error("the token is invalid: {reason}")]
    #[non_exhaustive]
    TokenInvalid {
        /// Which check failed.
        reason: Cow<'static, str>,
    },
    /// The same request can work later.
    #[error("try again")]
    #[non_exhaustive]
    TryAgain,
    /// A webhook call is wrong.
    #[error("the webhook call is invalid")]
    #[non_exhaustive]
    WebhookInvalid,
}

impl ZitadelAuthError {
    /// The code.
    pub fn code(&self) -> ZitadelErrorCode {
        use ZitadelErrorCode as C;
        match self {
            Self::AssuranceRequired { .. } => C::AssuranceRequired,
            Self::CallbackInvalid => C::CallbackInvalid,
            Self::ConfigInvalid { .. } => C::ConfigInvalid,
            Self::CredentialFailed { .. } => C::CredentialFailed,
            Self::IssuerMismatch => C::IssuerMismatch,
            Self::IssuerNotAllowed => C::IssuerNotAllowed,
            Self::LoginRefused { .. } => C::LoginRefused,
            Self::LoginRequired { .. } => C::LoginRequired,
            Self::PermissionMissing { .. } => C::PermissionMissing,
            Self::ProofInvalid => C::ProofInvalid,
            Self::ProofRepeated => C::ProofRepeated,
            Self::RenewalRefused => C::RenewalRefused,
            Self::ServerRefused { .. } => C::ServerRefused,
            Self::ServerUnavailable { .. } => C::ServerUnavailable,
            Self::SessionTooLarge => C::SessionTooLarge,
            Self::StoreUnavailable { .. } => C::StoreUnavailable,
            Self::TokenExpired => C::TokenExpired,
            Self::TokenInvalid { .. } => C::TokenInvalid,
            Self::TryAgain => C::TryAgain,
            Self::WebhookInvalid => C::WebhookInvalid,
        }
    }

    /// True when the same call can work later.
    pub fn is_temporary(&self) -> bool {
        self.code().is_temporary()
    }

    /// The HTTP status with which a guard answers this error.
    pub fn status(&self) -> StatusCode {
        self.code().status()
    }

    /// There is no session.
    pub fn login_required(login_url: Option<Url>) -> Self {
        Self::LoginRequired { login_url }
    }

    /// The login was refused.
    pub fn login_refused(reason: impl Into<Cow<'static, str>>) -> Self {
        Self::LoginRefused {
            reason: reason.into(),
        }
    }

    /// A store failed.
    pub fn store_unavailable(source: impl std::error::Error + Send + Sync + 'static) -> Self {
        Self::StoreUnavailable {
            source: Some(Arc::new(source)),
        }
    }

    /// The server did not answer.
    pub fn server_unavailable(source: impl std::error::Error + Send + Sync + 'static) -> Self {
        Self::ServerUnavailable {
            source: Some(Arc::new(source)),
        }
    }

    /// A signer failed.
    pub fn credential_failed(source: impl std::error::Error + Send + Sync + 'static) -> Self {
        Self::CredentialFailed {
            source: Some(Arc::new(source)),
        }
    }

    /// A webhook call is wrong.
    pub fn webhook_invalid() -> Self {
        Self::WebhookInvalid
    }

    pub(crate) fn config_invalid(field: impl Into<Cow<'static, str>>) -> Self {
        Self::ConfigInvalid {
            field: field.into(),
        }
    }

    pub(crate) fn token_invalid(reason: &'static str) -> Self {
        Self::TokenInvalid {
            reason: Cow::Borrowed(reason),
        }
    }

    pub(crate) fn server_refused(
        server_error: Option<String>,
        description: Option<String>,
    ) -> Self {
        Self::ServerRefused {
            server_error,
            server_description: description,
        }
    }

    pub(crate) fn unavailable() -> Self {
        Self::ServerUnavailable { source: None }
    }

    pub(crate) fn permission_missing(scopes: Vec<String>) -> Self {
        Self::PermissionMissing { scopes }
    }
}

impl From<url::ParseError> for ZitadelAuthError {
    fn from(_: url::ParseError) -> Self {
        Self::config_invalid("url")
    }
}

impl From<http::Error> for ZitadelAuthError {
    fn from(_: http::Error) -> Self {
        Self::config_invalid("http")
    }
}

impl From<http::header::InvalidHeaderValue> for ZitadelAuthError {
    fn from(_: http::header::InvalidHeaderValue) -> Self {
        Self::config_invalid("header")
    }
}

/// An error body in the form of RFC 9457.
#[derive(Debug, Clone, PartialEq, Eq, serde::Serialize)]
#[non_exhaustive]
pub struct ZitadelProblem {
    /// The kind of error.
    #[serde(rename = "type")]
    pub problem_type: String,
    /// A short summary.
    pub title: String,
    /// The HTTP status.
    pub status: u16,
    /// This case.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub detail: Option<String>,
    /// Names this case.
    #[serde(skip_serializing_if = "Option::is_none")]
    pub instance: Option<String>,
}

impl ZitadelProblem {
    /// A problem of the type `about:blank`. The status must be 400 to 599.
    pub fn new(title: impl Into<String>, status: u16) -> Result<Self> {
        if !(400..600).contains(&status) {
            return Err(ZitadelAuthError::config_invalid("status"));
        }
        Ok(Self {
            problem_type: "about:blank".to_owned(),
            title: title.into(),
            status,
            detail: None,
            instance: None,
        })
    }

    /// Sets the type.
    #[must_use]
    pub fn problem_type(mut self, value: impl Into<String>) -> Self {
        self.problem_type = value.into();
        self
    }

    /// Sets the explanation of this case.
    #[must_use]
    pub fn detail(mut self, value: impl Into<String>) -> Self {
        self.detail = Some(value.into());
        self
    }

    /// Sets the name of this case.
    #[must_use]
    pub fn instance(mut self, value: impl Into<String>) -> Self {
        self.instance = Some(value.into());
        self
    }

    /// The response with the content type `application/problem+json`.
    pub fn to_response(&self) -> http::Response<bytes::Bytes> {
        let body = serde_json::to_vec(self).unwrap_or_default();
        let mut response = http::Response::new(body.into());
        *response.status_mut() =
            StatusCode::from_u16(self.status).unwrap_or(StatusCode::INTERNAL_SERVER_ERROR);
        response.headers_mut().insert(
            http::header::CONTENT_TYPE,
            HeaderValue::from_static("application/problem+json"),
        );
        response
    }
}

/// One `WWW-Authenticate` challenge (RFC 6750, RFC 9470, RFC 9728).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ZitadelChallenge {
    scheme: &'static str,
    parameters: Vec<(&'static str, String)>,
}

impl ZitadelChallenge {
    /// A `Bearer` challenge without parameters.
    pub fn bearer() -> Self {
        Self {
            scheme: "Bearer",
            parameters: Vec::new(),
        }
    }

    /// Reads the first `Bearer` or `DPoP` challenge of the `WWW-Authenticate` headers.
    pub fn parse<'a>(headers: impl IntoIterator<Item = &'a str>) -> Option<Self> {
        const NAMES: [&str; 7] = [
            "realm",
            "error",
            "error_description",
            "scope",
            "acr_values",
            "max_age",
            "resource_metadata",
        ];
        for header in headers {
            let header = header.trim();
            let (scheme, rest) = header.split_once(' ').unwrap_or((header, ""));
            let Some(scheme) = ["Bearer", "DPoP"]
                .into_iter()
                .find(|s| s.eq_ignore_ascii_case(scheme))
            else {
                continue;
            };
            let parameters = read_parameters(rest)
                .into_iter()
                .filter_map(|(name, value)| Some((*NAMES.iter().find(|n| **n == name)?, value)))
                .collect();
            return Some(Self { scheme, parameters });
        }
        None
    }

    /// The value of a parameter, such as `error`.
    pub fn parameter(&self, name: &str) -> Option<&str> {
        self.parameters
            .iter()
            .find(|(n, _)| *n == name)
            .map(|(_, v)| v.as_str())
    }

    /// Adds a parameter. Quotes, backslashes and control characters are removed.
    #[must_use]
    pub fn with(mut self, name: &'static str, value: impl AsRef<str>) -> Self {
        let clean = value
            .as_ref()
            .chars()
            .filter(|c| c.is_ascii() && !c.is_ascii_control() && *c != '"' && *c != '\\')
            .collect();
        self.parameters.push((name, clean));
        self
    }

    /// The challenge for an error, or none when the error has no challenge.
    pub fn for_error(error: &ZitadelAuthError) -> Option<Self> {
        let base = Self::bearer();
        match error {
            ZitadelAuthError::LoginRequired { .. } => Some(base),
            ZitadelAuthError::TokenExpired | ZitadelAuthError::TokenInvalid { .. } => {
                Some(base.with("error", "invalid_token"))
            }
            ZitadelAuthError::PermissionMissing { scopes } if !scopes.is_empty() => Some(
                base.with("error", "insufficient_scope")
                    .with("scope", scopes.join(" ")),
            ),
            ZitadelAuthError::AssuranceRequired {
                acr_values,
                max_age_seconds,
            } => {
                let mut challenge = base.with("error", "insufficient_user_authentication");
                if !acr_values.is_empty() {
                    challenge = challenge.with("acr_values", acr_values.join(" "));
                }
                if let Some(age) = max_age_seconds {
                    challenge = challenge.with("max_age", age.to_string());
                }
                Some(challenge)
            }
            _ => None,
        }
    }

    /// The header value.
    pub fn header_value(&self) -> HeaderValue {
        HeaderValue::from_str(&self.to_string())
            .unwrap_or_else(|_| HeaderValue::from_static("Bearer"))
    }
}

impl fmt::Display for ZitadelChallenge {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(self.scheme)?;
        for (i, (name, value)) in self.parameters.iter().enumerate() {
            let separator = if i == 0 { " " } else { ", " };
            // `max_age` is a number, which RFC 9470 writes without quotes.
            if *name == "max_age" {
                write!(f, "{separator}{name}={value}")?;
            } else {
                write!(f, "{separator}{name}=\"{value}\"")?;
            }
        }
        Ok(())
    }
}

/// `name=value` pairs with quoted strings. Names are lowercase.
fn read_parameters(text: &str) -> Vec<(String, String)> {
    let mut out = Vec::new();
    let mut rest = text;
    while let Some((name, after)) = rest.split_once('=') {
        let name = name.trim_matches([' ', ',', '\t']).to_ascii_lowercase();
        let after = after.trim_start();
        let (value, next) = after.strip_prefix('"').map_or_else(
            || {
                let (value, next) = after.split_once(',').unwrap_or((after, ""));
                (value.trim().to_owned(), next)
            },
            |quoted| {
                let mut value = String::new();
                let mut chars = quoted.char_indices();
                while let Some((at, c)) = chars.next() {
                    match c {
                        '"' => return (value, quoted.get(at + 1..).unwrap_or_default()),
                        '\\' => value.extend(chars.next().map(|(_, c)| c)),
                        other => value.push(other),
                    }
                }
                (value, "")
            },
        );
        out.push((name, value));
        rest = next;
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_shared_challenges_are_written_and_read() {
        let vectors = crate::vectors::load("challenge.json");
        let names = [
            ("realm", "realm"),
            ("error", "error"),
            ("errorDescription", "error_description"),
            ("scope", "scope"),
            ("acrValues", "acr_values"),
            ("maxAgeSeconds", "max_age"),
            ("resourceMetadata", "resource_metadata"),
        ];
        let text = |value: &serde_json::Value| match value {
            serde_json::Value::Array(items) => items
                .iter()
                .filter_map(serde_json::Value::as_str)
                .collect::<Vec<_>>()
                .join(" "),
            serde_json::Value::String(text) => text.clone(),
            other => other.to_string(),
        };
        let same = |read: &ZitadelChallenge, want: &serde_json::Value| {
            for (key, name) in names {
                let expected = want.get(key).map(text);
                assert_eq!(read.parameter(name), expected.as_deref(), "{name}");
            }
        };
        for case in vectors["build"].as_array().unwrap() {
            let mut built = ZitadelChallenge::bearer();
            for (key, name) in names {
                if let Some(value) = case["challenge"].get(key) {
                    built = built.with(name, text(value));
                }
            }
            if let Some(header) = case["header"].as_str() {
                assert_eq!(built.to_string(), header);
            }
            let read = ZitadelChallenge::parse([built.to_string().as_str()]).unwrap();
            same(&read, &case["challenge"]);
        }
        for case in vectors["read"].as_array().unwrap() {
            let headers = case["headers"].as_array().unwrap();
            let read =
                ZitadelChallenge::parse(headers.iter().filter_map(serde_json::Value::as_str));
            assert_eq!(Some(read.is_some()), case["found"].as_bool());
            if let Some(read) = read {
                same(&read, &case["challenge"]);
            }
        }
    }

    #[test]
    fn the_shared_error_codes_hold() {
        let vectors = crate::vectors::load("errors.json");
        let codes = vectors["codes"].as_array().unwrap();
        assert_eq!(codes.len(), ZitadelErrorCode::ALL.len());
        for case in codes {
            let code = ZitadelErrorCode::ALL
                .into_iter()
                .find(|c| c.as_str() == case["code"].as_str().unwrap())
                .unwrap();
            assert_eq!(code.is_temporary(), case["temporary"], "{}", code.as_str());
            assert_eq!(
                u64::from(code.status().as_u16()),
                case["httpStatus"],
                "{}",
                code.as_str()
            );
        }
    }

    #[test]
    fn codes_and_temporary_follow_the_table() {
        assert_eq!(ZitadelAuthError::TryAgain.code().to_string(), "try_again");
        assert!(ZitadelAuthError::unavailable().is_temporary());
        assert!(!ZitadelAuthError::login_required(None).is_temporary());
        assert_eq!(ZitadelAuthError::SessionTooLarge.status(), 500);
    }

    #[test]
    fn server_description_is_not_in_the_message() {
        let error = ZitadelAuthError::server_refused(Some("x".into()), Some("secret".into()));
        assert!(!error.to_string().contains("secret"));
    }

    #[test]
    fn challenge_names_the_scopes() {
        let error = ZitadelAuthError::permission_missing(vec!["a".into(), "b\"".into()]);
        let challenge = ZitadelChallenge::for_error(&error).unwrap();
        assert_eq!(
            challenge.to_string(),
            "Bearer error=\"insufficient_scope\", scope=\"a b\""
        );
    }

    #[test]
    fn problem_refuses_a_success_status() {
        assert!(ZitadelProblem::new("x", 200).is_err());
        let response = ZitadelProblem::new("x", 409).unwrap().to_response();
        assert_eq!(response.status(), 409);
        assert_eq!(
            response.headers()["content-type"],
            "application/problem+json"
        );
    }
}
