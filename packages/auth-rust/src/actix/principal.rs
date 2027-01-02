use std::future::{Ready, ready};

use actix_web::dev::Payload;
use actix_web::{FromRequest, HttpMessage, HttpRequest};

use super::error::ZitadelActixError;
use crate::dialect::ZitadelPrincipal;
use crate::failure::ZitadelAuthError;
use crate::session::ZitadelUserSession;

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

        impl FromRequest for $name {
            type Error = ZitadelActixError;
            type Future = Ready<Result<Self, Self::Error>>;

            fn from_request(request: &HttpRequest, _: &mut Payload) -> Self::Future {
                ready(
                    request
                        .extensions()
                        .get::<$type>()
                        .cloned()
                        .map($name)
                        .ok_or_else(|| ZitadelActixError::from(ZitadelAuthError::login_required(None))),
                )
            }
        }
    };
}

current!(
    /// The caller that a guard found.
    ZitadelActixPrincipal,
    ZitadelPrincipal
);
current!(
    /// The session of the request.
    ZitadelActixUserSession,
    ZitadelUserSession
);

#[cfg(test)]
#[path = "principal_test.rs"]
mod tests;
