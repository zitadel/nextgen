//! The caller that a guard of a Poem route approved, as an extractor.

use std::future::Future;

use poem::http::StatusCode;
use poem::{Error, Request, Result};
use poem::{FromRequest, RequestBody};

use crate::dialect::ZitadelPrincipal;

/// The caller that the guard of the route approved. Without one the request is answered `401`.
#[derive(Debug, Clone)]
pub struct ZitadelPoemPrincipal(ZitadelPrincipal);

impl ZitadelPoemPrincipal {
    /// The caller.
    pub fn principal(&self) -> &ZitadelPrincipal {
        &self.0
    }
}

impl<'a> FromRequest<'a> for ZitadelPoemPrincipal {
    fn from_request(
        request: &'a Request,
        _body: &mut RequestBody,
    ) -> impl Future<Output = Result<Self>> + Send {
        std::future::ready(
            request
                .extensions()
                .get::<ZitadelPrincipal>()
                .cloned()
                .map(Self)
                .ok_or_else(|| Error::from_status(StatusCode::UNAUTHORIZED)),
        )
    }
}

#[cfg(test)]
#[path = "principal_test.rs"]
mod tests;
