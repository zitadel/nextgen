use axum_core::body::Body;
use axum_core::extract::{FromRequestParts, OptionalFromRequestParts};
use axum_core::response::Response;
use http::request::Parts;

use crate::dialect::ZitadelPrincipal;
use crate::failure::ZitadelAuthError;
use crate::guard::{GuardRan, ZitadelRefuse};
use crate::session::{Checked, ZitadelUserSession};

fn refusal(error: ZitadelAuthError) -> Response {
    ZitadelRefuse::from(error).into_response().map(Body::new)
}

/// Whether the request has no value of its own because no caller was found. `Ok` means there is
/// no caller, and `Err` means that loading the session failed, or that nothing decided about the
/// request at all, which is a setup failure.
fn decided(parts: &Parts) -> Result<(), Response> {
    match parts.extensions.get::<Checked>() {
        Some(Checked {
            outcome: Some(error),
            ..
        }) if !matches!(error, ZitadelAuthError::RenewalRefused) => Err(refusal(error.clone())),
        Some(_) => Ok(()),
        None if parts.extensions.get::<GuardRan>().is_some() => Ok(()),
        None => Err(refusal(ZitadelAuthError::config_invalid(
            "session middleware or guard",
        ))),
    }
}

/// A session is missing. A token caller has no session, so that is no failure.
fn no_session(parts: &Parts) -> Result<(), Response> {
    if parts.extensions.get::<ZitadelPrincipal>().is_some() {
        return Ok(());
    }
    decided(parts)
}

/// A principal is missing. A session without its principal is a caller that the route refuses
/// with 401, as before.
fn no_principal(parts: &Parts) -> Result<(), Response> {
    if parts.extensions.get::<ZitadelUserSession>().is_some() {
        return Err(refusal(ZitadelAuthError::login_required(None)));
    }
    decided(parts)
}

/// What an extractor of this crate does: a value that a guard or the session layer put into the
/// request, and the rule for a request without it.
macro_rules! current {
    ($(#[$doc:meta])* $name:ident, $type:ty, $absent:ident) => {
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

        impl<S: Send + Sync> OptionalFromRequestParts<S> for $name {
            type Rejection = Response;

            #[allow(clippy::unused_async_trait_impl)]
            async fn from_request_parts(
                parts: &mut Parts,
                _: &S,
            ) -> Result<Option<Self>, Self::Rejection> {
                if let Some(value) = parts.extensions.get::<$type>().cloned() {
                    return Ok(Some($name(value)));
                }
                $absent(parts).map(|()| None)
            }
        }

        impl<S: Send + Sync> FromRequestParts<S> for $name {
            type Rejection = Response;

            #[allow(clippy::unused_async_trait_impl)]
            async fn from_request_parts(parts: &mut Parts, state: &S) -> Result<Self, Self::Rejection> {
                match <Self as OptionalFromRequestParts<S>>::from_request_parts(parts, state).await? {
                    Some(value) => Ok(value),
                    None => Err(refusal(ZitadelAuthError::login_required(None))),
                }
            }
        }
    };
}

current!(
    /// The caller that a guard found. `None` from an `Option` means that no caller was found;
    /// a session that names no principal is refused with 401.
    ZitadelAxumPrincipal,
    ZitadelPrincipal,
    no_principal
);
current!(
    /// The session of the request. `None` from an `Option` means that no session was found, also
    /// for a token caller, which has a principal and no session.
    ZitadelAxumUserSession,
    ZitadelUserSession,
    no_session
);

#[cfg(test)]
#[path = "extract_test.rs"]
mod tests;
