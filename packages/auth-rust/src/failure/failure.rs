use http::{HeaderValue, StatusCode};
use std::borrow::Cow;
use std::fmt;
use std::sync::Arc;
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
    /// One user and client hold too many unexpired proofs.
    ProofLimitReached => "proof_limit_reached",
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
                | Self::ProofLimitReached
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
            Self::ProofLimitReached => StatusCode::TOO_MANY_REQUESTS,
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
#[derive(Debug, Clone)]
#[non_exhaustive]
pub enum ZitadelAuthError {
    /// The login is too weak or too old (RFC 9470).
    #[non_exhaustive]
    AssuranceRequired {
        /// The accepted `acr` values.
        acr_values: Vec<String>,
        /// The oldest accepted login.
        max_age_seconds: Option<u64>,
    },
    /// The login answer matches no attempt.
    #[non_exhaustive]
    CallbackInvalid,
    /// A setting is wrong or missing.
    #[non_exhaustive]
    ConfigInvalid {
        /// The name of the value.
        field: Cow<'static, str>,
    },
    /// A signer of the application failed.
    #[non_exhaustive]
    CredentialFailed {
        /// The cause.
        source: Option<Source>,
    },
    /// Another issuer was named.
    #[non_exhaustive]
    IssuerMismatch,
    /// A login server is not accepted.
    #[non_exhaustive]
    IssuerNotAllowed,
    /// The login was refused.
    #[non_exhaustive]
    LoginRefused {
        /// The reason, for the developer.
        reason: Cow<'static, str>,
    },
    /// There is no session, or it ended.
    #[non_exhaustive]
    LoginRequired {
        /// Starts a new login.
        login_url: Option<http::Uri>,
        /// The `error` and `error_description` of the server, when it asked for the login.
        /// Never logged.
        server: Option<Box<(String, Option<String>)>>,
    },
    /// A scope, role or team is missing.
    #[non_exhaustive]
    PermissionMissing {
        /// The scopes that are needed.
        scopes: Vec<String>,
    },
    /// A proof does not match.
    #[non_exhaustive]
    ProofInvalid,
    /// One user and client hold too many unexpired proofs.
    #[non_exhaustive]
    ProofLimitReached,
    /// A proof or message was used before.
    #[non_exhaustive]
    ProofRepeated,
    /// The renewal was refused.
    #[non_exhaustive]
    RenewalRefused,
    /// The server refused a request or lacks a part.
    #[non_exhaustive]
    ServerRefused {
        /// The `error` value of the server.
        server_error: Option<String>,
        /// The `error_description`. Never logged.
        server_description: Option<String>,
        /// The page where the user gives consent, and the reason of the server, from a
        /// `consent_required` answer.
        consent: Option<Box<(String, Option<String>)>>,
    },
    /// The server did not answer.
    #[non_exhaustive]
    ServerUnavailable {
        /// The cause.
        source: Option<Source>,
    },
    /// The session does not fit into cookies.
    #[non_exhaustive]
    SessionTooLarge,
    /// A store, cache or lock failed.
    #[non_exhaustive]
    StoreUnavailable {
        /// The cause.
        source: Option<Source>,
    },
    /// The token is expired.
    #[non_exhaustive]
    TokenExpired,
    /// The token is wrong.
    #[non_exhaustive]
    TokenInvalid {
        /// Which check failed.
        reason: Cow<'static, str>,
    },
    /// The same request can work later.
    #[non_exhaustive]
    TryAgain,
    /// A webhook call is wrong.
    #[non_exhaustive]
    WebhookInvalid,
}

impl fmt::Display for ZitadelAuthError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::AssuranceRequired { .. } => write!(f, "a stronger or newer login is required"),
            Self::CallbackInvalid => write!(f, "the login answer does not match a login attempt"),
            Self::ConfigInvalid { field, .. } => write!(f, "invalid configuration: {field}"),
            Self::CredentialFailed { .. } => write!(f, "the credential of the application failed"),
            Self::IssuerMismatch => write!(f, "the issuer does not match"),
            Self::IssuerNotAllowed => write!(f, "the login server is not accepted"),
            Self::LoginRefused { .. } => write!(f, "login refused"),
            Self::LoginRequired { .. } => write!(f, "login required"),
            Self::PermissionMissing { .. } => write!(f, "permission missing"),
            Self::ProofInvalid => write!(f, "the proof is invalid"),
            Self::ProofLimitReached => write!(f, "too many unexpired proofs"),
            Self::ProofRepeated => write!(f, "the proof was already used"),
            Self::RenewalRefused => write!(f, "the renewal of the session was refused"),
            Self::ServerRefused { .. } => write!(f, "the server refused the request"),
            Self::ServerUnavailable { .. } => write!(f, "server unavailable"),
            Self::SessionTooLarge => write!(f, "the session is too large for a cookie"),
            Self::StoreUnavailable { .. } => write!(f, "store unavailable"),
            Self::TokenExpired => write!(f, "the token is expired"),
            Self::TokenInvalid { reason, .. } => write!(f, "the token is invalid: {reason}"),
            Self::TryAgain => write!(f, "try again"),
            Self::WebhookInvalid => write!(f, "the webhook call is invalid"),
        }
    }
}

impl std::error::Error for ZitadelAuthError {
    fn source(&self) -> Option<&(dyn std::error::Error + 'static)> {
        match self {
            Self::CredentialFailed { source }
            | Self::ServerUnavailable { source }
            | Self::StoreUnavailable { source } => source
                .as_deref()
                .map(|cause| cause as &(dyn std::error::Error + 'static)),
            _ => None,
        }
    }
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
            Self::ProofLimitReached => C::ProofLimitReached,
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
        Self::LoginRequired {
            login_url: login_url.and_then(|url| url.as_str().parse().ok()),
            server: None,
        }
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
            consent: None,
        }
    }

    pub(crate) fn unavailable() -> Self {
        Self::ServerUnavailable { source: None }
    }

    pub(crate) fn permission_missing(scopes: Vec<String>) -> Self {
        Self::PermissionMissing { scopes }
    }
}

/// Names the value that another library refused. It is not public, so no application can
/// turn such an error into one of these by accident.
pub(crate) trait Invalid<T> {
    fn invalid(self, field: &'static str) -> Result<T>;
}

impl<T, E: std::error::Error> Invalid<T> for std::result::Result<T, E> {
    fn invalid(self, field: &'static str) -> Result<T> {
        self.map_err(|_| ZitadelAuthError::config_invalid(field))
    }
}

/// An error body in the form of RFC 9457.
#[derive(Debug, Clone, PartialEq, Eq, serde::Serialize)]
#[non_exhaustive]
pub struct ZitadelProblem {
    /// The kind of error.
    #[serde(rename = "type", skip_serializing_if = "is_blank")]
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
    /// Further members, at the top level of the body.
    #[serde(flatten)]
    pub extensions: std::collections::BTreeMap<String, serde_json::Value>,
}

/// The type that a body without a type has (RFC 9457 section 4.2.1).
fn is_blank(problem_type: &str) -> bool {
    problem_type == "about:blank"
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
            extensions: std::collections::BTreeMap::new(),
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

    /// Adds a member. A member of the standard cannot be replaced.
    #[must_use]
    pub fn extension(mut self, name: &str, value: impl Into<serde_json::Value>) -> Self {
        if !["type", "title", "status", "detail", "instance"].contains(&name) {
            self.extensions.insert(name.to_owned(), value.into());
        }
        self
    }

    /// The response with the content type `application/problem+json`.
    pub fn to_response(&self) -> http::Response<bytes::Bytes> {
        // Through a value, which writes the members in one order.
        let body = serde_json::to_value(self)
            .map_or_else(|_| Vec::new(), |value| value.to_string().into_bytes());
        let mut response = http::Response::new(body.into());
        *response.status_mut() =
            StatusCode::from_u16(self.status).unwrap_or(StatusCode::INTERNAL_SERVER_ERROR);
        response.headers_mut().insert(
            http::header::CONTENT_TYPE,
            HeaderValue::from_static("application/problem+json"),
        );
        response.headers_mut().insert(
            http::header::CACHE_CONTROL,
            HeaderValue::from_static("no-store"),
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
        const NAMES: [&str; 8] = [
            "realm",
            "error",
            "error_description",
            "scope",
            "acr_values",
            "max_age",
            "resource_metadata",
            "algs",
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
                .filter(|(name, value)| name != "max_age" || value.parse::<u64>().is_ok())
                .filter_map(|(name, value)| Some((*NAMES.iter().find(|n| **n == name)?, value)))
                .collect();
            return Some(Self { scheme, parameters });
        }
        None
    }

    /// The same challenge of the `DPoP` scheme (RFC 9449), which names the algorithms.
    pub(crate) fn dpop(mut self, algorithms: &[&str]) -> Self {
        self.scheme = "DPoP";
        self.with("algs", algorithms.join(" "))
    }

    /// The same challenge without what went wrong.
    pub(crate) fn without_error(mut self) -> Self {
        self.parameters
            .retain(|(name, _)| !matches!(*name, "error" | "error_description"));
        self
    }

    /// The value of a parameter, such as `error`.
    pub fn parameter(&self, name: &str) -> Option<&str> {
        self.parameters
            .iter()
            .find(|(n, _)| *n == name)
            .map(|(_, v)| v.as_str())
    }

    /// Adds a parameter. Control characters are removed, and quotes are escaped in the header.
    #[must_use]
    pub fn with(mut self, name: &'static str, value: impl AsRef<str>) -> Self {
        let clean = value
            .as_ref()
            .chars()
            .filter(|c| c.is_ascii() && !c.is_ascii_control())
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
                let value = value.replace('\\', "\\\\").replace('"', "\\\"");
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
#[path = "failure_test.rs"]
mod tests;
