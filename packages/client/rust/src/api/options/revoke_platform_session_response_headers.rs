use crate::api_http_response::ResponseHeaders;
use crate::errors::SerializationException;

/// The headers the success response of the revoke_platform_session operation declares,
/// read in their declared types.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct RevokePlatformSessionResponseHeaders {
    /// Present only when the cookie revoked its own session: the session cookie, cleared (`Max-Age=0`).
    /// Example:
    /// ```json
    /// __Host-zitadel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax
    /// ```
    set_cookie: Option<Vec<String>>,
}

impl RevokePlatformSessionResponseHeaders {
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

    /// Present only when the cookie revoked its own session: the session cookie, cleared (`Max-Age=0`).
    /// Example:
    /// ```json
    /// __Host-zitadel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax
    /// ```
    pub fn set_cookie(&self) -> Option<&[String]> {
        self.set_cookie.as_deref()
    }
}
