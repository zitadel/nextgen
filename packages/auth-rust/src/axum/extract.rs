use axum_core::body::Body;
use axum_core::extract::FromRequestParts;
use axum_core::response::Response;
use http::request::Parts;

use crate::dialect::ZitadelPrincipal;
use crate::failure::ZitadelAuthError;
use crate::guard::ZitadelRefuse;
use crate::session::ZitadelUserSession;

/// What a guard or the session middleware put into the request. Without it the answer is 401.
macro_rules! current {
    ($(#[$doc:meta])* $name:ident, $type:ty) => {
        $(#[$doc])*
        pub struct $name(pub $type);

        impl $name {
            /// The value.
            pub fn into_inner(self) -> $type {
                self.0
            }
        }

        impl std::ops::Deref for $name {
            type Target = $type;
            fn deref(&self) -> &$type {
                &self.0
            }
        }

        impl<S: Send + Sync> FromRequestParts<S> for $name {
            type Rejection = Response;

            #[allow(clippy::unused_async_trait_impl)]
            async fn from_request_parts(parts: &mut Parts, _: &S) -> Result<Self, Self::Rejection> {
                parts.extensions.get::<$type>().cloned().map($name).ok_or_else(|| {
                    ZitadelRefuse::from(ZitadelAuthError::login_required(None))
                        .into_response()
                        .map(Body::new)
                })
            }
        }
    };
}

current!(
    /// The caller that a guard found.
    ZitadelAxumPrincipal,
    ZitadelPrincipal
);
current!(
    /// The session of the request.
    ZitadelAxumUserSession,
    ZitadelUserSession
);

#[cfg(test)]
#[path = "extract_test.rs"]
mod tests;
