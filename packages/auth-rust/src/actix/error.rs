use actix_web::http::StatusCode;
use actix_web::{HttpResponse, ResponseError};

use crate::failure::ZitadelAuthError;

/// The answer to a handler that asks for something that no guard has put there.
#[derive(Debug)]
pub struct ZitadelActixError(ZitadelAuthError);

impl From<ZitadelAuthError> for ZitadelActixError {
    fn from(error: ZitadelAuthError) -> Self {
        Self(error)
    }
}

impl std::fmt::Display for ZitadelActixError {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        self.0.fmt(f)
    }
}

impl ResponseError for ZitadelActixError {
    fn status_code(&self) -> StatusCode {
        StatusCode::from_u16(self.0.status().as_u16()).unwrap_or(StatusCode::INTERNAL_SERVER_ERROR)
    }

    /// The text of the error stays on the server.
    fn error_response(&self) -> HttpResponse {
        HttpResponse::new(self.status_code())
    }
}
