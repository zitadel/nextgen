use crate::api_http_response::ResponseHeaders;
use crate::errors::SerializationException;

/// The headers the success response of the submit_platform_flow_step operation declares,
/// read in their declared types.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct SubmitPlatformFlowStep400ResponseHeaders {
    /// The cookies this response sets, one `Set-Cookie` line per element; the
/// generated server emits the lines separately, since the comma-joined form
/// OpenAPI prescribes for array headers is invalid for `Set-Cookie`
/// (RFC 6265). Browsers never expose the header to script, so this shape
/// concerns server-side and generated non-browser clients only.
///
/// The first element is always the flow's cookie, `_zflow_{id}` for the
/// response's `id`, holding the encrypted flow state: HttpOnly, Secure,
/// SameSite=Strict, Path=/. Starting a flow and every submit response that
/// returns a step rotate it, including validation failures; a submission
/// refused with an error sets no cookie. `GET /flows/{flow_id}` sets it only
/// when the render resolved a parked SSO identity. A response whose `id`
/// differs from the request's deletes the cookie under the old one. Starting
/// a flow deletes the oldest flow cookies the request carried, so a browser
/// holds at most three. The `sso-redirect` response appends the
/// browser-binding cookie the callback checks.
    set_cookie: Option<Vec<String>>,
    /// Prevents browsers and shared caches from storing session-specific responses.
    /// Example:
    /// ```json
    /// private, no-store
    /// ```
    cache_control: Option<String>,
}

impl SubmitPlatformFlowStep400ResponseHeaders {
    /// Reads the declared headers from the response headers, as
    /// `ApiResult::headers()` returns them; names are compared without case. A
    /// header that is absent is left `None`, and a value that does not parse as
    /// its declared type is a `SerializationException`. A list header reads every
    /// line and splits each on its commas; a `Set-Cookie` header is read line by
    /// line, since a cookie may contain a comma.
    pub fn from_headers(headers: &ResponseHeaders) -> Result<Self, SerializationException> {
        Ok(Self {
            set_cookie: Some(headers.get_all("Set-Cookie")).filter(|lines| !lines.is_empty()),
            cache_control: headers.get("Cache-Control"),
        })
    }

    /// The cookies this response sets, one `Set-Cookie` line per element; the
/// generated server emits the lines separately, since the comma-joined form
/// OpenAPI prescribes for array headers is invalid for `Set-Cookie`
/// (RFC 6265). Browsers never expose the header to script, so this shape
/// concerns server-side and generated non-browser clients only.
///
/// The first element is always the flow's cookie, `_zflow_{id}` for the
/// response's `id`, holding the encrypted flow state: HttpOnly, Secure,
/// SameSite=Strict, Path=/. Starting a flow and every submit response that
/// returns a step rotate it, including validation failures; a submission
/// refused with an error sets no cookie. `GET /flows/{flow_id}` sets it only
/// when the render resolved a parked SSO identity. A response whose `id`
/// differs from the request's deletes the cookie under the old one. Starting
/// a flow deletes the oldest flow cookies the request carried, so a browser
/// holds at most three. The `sso-redirect` response appends the
/// browser-binding cookie the callback checks.
    pub fn set_cookie(&self) -> Option<&[String]> {
        self.set_cookie.as_deref()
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
