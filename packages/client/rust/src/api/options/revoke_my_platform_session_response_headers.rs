use crate::api_http_response::ResponseHeaders;
use crate::errors::SerializationException;

/// The headers the success response of the revoke_my_platform_session operation declares,
/// read in their declared types.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct RevokeMyPlatformSessionResponseHeaders {
    /// The session cookie holding the token of the latest session:
/// `__Host-zitadel_session` with `Secure`, or `zitadel_session` without it over
/// plain http to a loopback host.
/// The server rotates it on every session exchange, and clients use it to authenticate API requests.
/// The server clears it when the session is revoked (sign-out).
    /// Example:
    /// ```json
    /// __Host-zitadel_session=<session-token>; HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=<ttl-seconds>
    /// ```
    set_cookie: Option<Vec<String>>,
}

impl RevokeMyPlatformSessionResponseHeaders {
    /// Reads the declared headers from the response headers, as
    /// `ApiResult::headers()` returns them; names are compared without case. A
    /// header that is absent is left `None`, and a value that does not parse as
    /// its declared type is a `SerializationException`. A list header reads every
    /// line and splits each on its commas; a `Set-Cookie` header is read line by
    /// line, since a cookie may contain a comma.
    pub fn from_headers(headers: &ResponseHeaders) -> Result<Self, SerializationException> {
        Ok(Self {
            set_cookie: Some(headers.get_all("Set-Cookie")).filter(|lines| !lines.is_empty()),
        })
    }

    /// The session cookie holding the token of the latest session:
/// `__Host-zitadel_session` with `Secure`, or `zitadel_session` without it over
/// plain http to a loopback host.
/// The server rotates it on every session exchange, and clients use it to authenticate API requests.
/// The server clears it when the session is revoked (sign-out).
    /// Example:
    /// ```json
    /// __Host-zitadel_session=<session-token>; HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=<ttl-seconds>
    /// ```
    pub fn set_cookie(&self) -> Option<&[String]> {
        self.set_cookie.as_deref()
    }
}
