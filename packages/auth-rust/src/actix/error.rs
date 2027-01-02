use actix_web::body::BoxBody;
use actix_web::http::StatusCode;
use actix_web::{HttpResponse, ResponseError};
use bytes::Bytes;

use super::response::append;
use crate::failure::ZitadelAuthError;
use crate::guard::buffered;
use crate::port::ZitadelBody;

/// An error of this crate for Actix. A handler that asks for a caller that no guard put there gets
/// one without a body. A refusal of a guard keeps its status, headers and body, so the error
/// handlers of the application see it and the headers of the answer stay.
#[derive(Debug)]
pub struct ZitadelActixError {
    status: StatusCode,
    headers: http::HeaderMap,
    body: Bytes,
    cause: Option<ZitadelAuthError>,
}

impl ZitadelActixError {
    /// The status of the answer.
    #[must_use]
    pub fn status(&self) -> StatusCode {
        self.status
    }

    /// The headers of the answer, such as `WWW-Authenticate` and `Set-Cookie`.
    #[must_use]
    pub fn headers(&self) -> &http::HeaderMap {
        &self.headers
    }
}

impl From<ZitadelAuthError> for ZitadelActixError {
    fn from(error: ZitadelAuthError) -> Self {
        Self {
            status: StatusCode::from_u16(error.status().as_u16())
                .unwrap_or(StatusCode::INTERNAL_SERVER_ERROR),
            headers: http::HeaderMap::new(),
            body: Bytes::new(),
            cause: Some(error),
        }
    }
}

/// The refusal of a guard as an error. Its cause stays in the logs, not in the answer.
pub(super) async fn refused(answer: http::Response<ZitadelBody>) -> ZitadelActixError {
    let (parts, body) = buffered(answer).await.into_parts();
    ZitadelActixError {
        status: StatusCode::from_u16(parts.status.as_u16())
            .unwrap_or(StatusCode::INTERNAL_SERVER_ERROR),
        headers: parts.headers,
        body,
        cause: None,
    }
}

impl std::fmt::Display for ZitadelActixError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        match &self.cause {
            Some(cause) => cause.fmt(f),
            None => write!(f, "{}", self.status),
        }
    }
}

impl ResponseError for ZitadelActixError {
    fn status_code(&self) -> StatusCode {
        self.status
    }

    /// The text of the error stays on the server. The headers of the answer are kept.
    fn error_response(&self) -> HttpResponse {
        let mut response = HttpResponse::with_body(self.status, BoxBody::new(self.body.clone()));
        append(
            response.headers_mut(),
            self.headers.iter().map(|(n, v)| (n.as_str(), v.as_bytes())),
        );
        response
    }
}
