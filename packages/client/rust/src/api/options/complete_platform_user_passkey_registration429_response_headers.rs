use crate::api_http_response::ResponseHeaders;
use crate::errors::SerializationException;

/// The headers the success response of the complete_platform_user_passkey_registration operation declares,
/// read in their declared types.
#[derive(Debug, Clone, Default, PartialEq)]
pub struct CompletePlatformUserPasskeyRegistration429ResponseHeaders {
    /// The `Retry-After` response header.
    retry_after: Option<i32>,
}

/// The error for a header value that does not parse as its declared type.
fn invalid(name: &str, kind: &str, value: &str) -> SerializationException {
    SerializationException::new(
        format!("Response header '{}' is not a valid {}: '{}'", name, kind, value),
        None,
    )
}

impl CompletePlatformUserPasskeyRegistration429ResponseHeaders {
    /// Reads the declared headers from the response headers, as
    /// `ApiResult::headers()` returns them; names are compared without case. A
    /// header that is absent is left `None`, and a value that does not parse as
    /// its declared type is a `SerializationException`. A list header reads every
    /// line and splits each on its commas; a `Set-Cookie` header is read line by
    /// line, since a cookie may contain a comma.
    pub fn from_headers(headers: &ResponseHeaders) -> Result<Self, SerializationException> {
        Ok(Self {
            retry_after: headers
                .get("Retry-After")
                .as_deref()
                .map(|item| {
                    item.parse::<i32>().map_err(|_| invalid("Retry-After", "integer", item))
                })
                .transpose()?,
        })
    }

    /// The `Retry-After` response header.
    pub fn retry_after(&self) -> Option<i32> {
        self.retry_after
    }
}
