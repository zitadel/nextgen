#![doc = include_str!("../README.md")]

use axum_core::body::Body;
use axum_core::extract::FromRequestParts;
use axum_core::response::Response;
use http::request::Parts;
use zitadel_auth::dialect::ZitadelPrincipal;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::guard::ZitadelRefuse;
use zitadel_auth::session::ZitadelUserSession;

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
    ZitadelCurrentPrincipal,
    ZitadelPrincipal
);
current!(
    /// The session of the request.
    ZitadelCurrentSession,
    ZitadelUserSession
);

/// Compiles the snippets of `SKILL.md`.
#[cfg(doctest)]
#[doc = include_str!("../SKILL.md")]
struct Skill;

#[cfg(test)]
mod tests {
    use super::*;

    #[tokio::test]
    async fn a_request_without_a_guard_is_refused() {
        let mut parts = http::Request::new(()).into_parts().0;
        let result = ZitadelCurrentSession::from_request_parts(&mut parts, &()).await;
        let status = result.err().map(|r| r.status());
        assert_eq!(status, Some(http::StatusCode::UNAUTHORIZED));
    }
}
