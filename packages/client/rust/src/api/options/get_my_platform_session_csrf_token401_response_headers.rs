use crate::api_http_response::ResponseHeaders;
use crate::errors::SerializationException;

/// The headers the success response of the get_my_platform_session_csrf_token operation declares,
/// read in their declared types.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct GetMyPlatformSessionCsrfToken401ResponseHeaders {
    /// Prevents browsers and shared caches from storing session-specific responses.
    /// Example:
    /// ```json
    /// private, no-store
    /// ```
    cache_control: Option<String>,
}

impl GetMyPlatformSessionCsrfToken401ResponseHeaders {
    /// Reads the declared headers from the response headers, as
    /// `ApiResult::headers()` returns them; names are compared without case. A
    /// header that is absent is left `None`, and a value that does not parse as
    /// its declared type is a `SerializationException`. A list header reads every
    /// line and splits each on its commas; a `Set-Cookie` header is read line by
    /// line, since a cookie may contain a comma.
    pub fn from_headers(headers: &ResponseHeaders) -> Result<Self, SerializationException> {
        Ok(Self {
            cache_control: headers.get("Cache-Control"),
        })
    }

    /// Prevents browsers and shared caches from storing session-specific responses.
    /// Example:
    /// ```json
    /// private, no-store
    /// ```
    pub fn cache_control(&self) -> Option<&str> {
        self.cache_control.as_deref()
    }
}
