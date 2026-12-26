use axum_core::extract::FromRequestParts;
use http::request::Parts;

use crate::dialect::ZitadelPrincipal;
use crate::failure::ZitadelAuthError;
use crate::session::ZitadelUserSession;

/// What a guard or the session middleware put into the request. Without it the answer is 401.
macro_rules! extractor {
    ($type:ty) => {
        #[allow(clippy::unused_async_trait_impl)]
        impl<S: Send + Sync> FromRequestParts<S> for $type {
            type Rejection = ZitadelAuthError;

            async fn from_request_parts(parts: &mut Parts, _: &S) -> Result<Self, Self::Rejection> {
                parts
                    .extensions
                    .get::<$type>()
                    .cloned()
                    .ok_or_else(|| ZitadelAuthError::login_required(None))
            }
        }
    };
}

extractor!(ZitadelPrincipal);
extractor!(ZitadelUserSession);

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn a_request_without_a_guard_is_refused() {
        let mut parts = http::Request::new(()).into_parts().0;
        let result = ZitadelUserSession::from_request_parts(&mut parts, &()).await;
        assert!(result.is_err());
    }
}
