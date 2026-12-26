use axum_core::body::Body;
use axum_core::response::{IntoResponse, Response};

use crate::failure::ZitadelAuthError;
use crate::guard::ZitadelRefuse;
use crate::login::{ZitadelLoginResult, ZitadelRedirect};

impl IntoResponse for ZitadelAuthError {
    fn into_response(self) -> Response {
        ZitadelRefuse::from(self).into_response().map(Body::new)
    }
}

impl IntoResponse for ZitadelRedirect {
    fn into_response(self) -> Response {
        self.into()
    }
}

impl IntoResponse for ZitadelLoginResult {
    /// Sets the cookies and sends the user to the page that they asked for.
    fn into_response(self) -> Response {
        ZitadelRedirect {
            location: self.return_to,
            cookies: self.cookies,
        }
        .into()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn an_error_answers_with_its_status() {
        let response = ZitadelAuthError::login_required(None).into_response();
        assert_eq!(response.status(), 401);
    }
}
