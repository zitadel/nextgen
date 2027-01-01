use std::sync::OnceLock;

use rocket::Request;
use rocket::http::Status;
use rocket::request::{FromRequest, Outcome};

use crate::dialect::ZitadelPrincipal;

/// The caller that the guard of the route approved. Without one the request is answered 401.
#[derive(Debug, Clone)]
pub struct ZitadelRocketPrincipal(ZitadelPrincipal);

impl ZitadelRocketPrincipal {
    /// The caller.
    pub fn principal(&self) -> &ZitadelPrincipal {
        &self.0
    }
}

/// What the route guard admitted, kept for the rest of the request.
#[derive(Default)]
pub(crate) struct Admission(OnceLock<ZitadelPrincipal>);

impl Admission {
    pub(crate) fn admit(&self, principal: ZitadelPrincipal) {
        let _ = self.0.set(principal);
    }

    pub(crate) fn principal(&self) -> Option<&ZitadelPrincipal> {
        self.0.get()
    }
}

#[rocket::async_trait]
impl<'r> FromRequest<'r> for ZitadelRocketPrincipal {
    type Error = ();

    async fn from_request(request: &'r Request<'_>) -> Outcome<Self, Self::Error> {
        let admitted = request.local_cache(Admission::default).principal().cloned();
        match admitted {
            Some(principal) => Outcome::Success(Self(principal)),
            None => Outcome::Error((Status::Unauthorized, ())),
        }
    }
}

#[cfg(test)]
#[path = "principal_test.rs"]
mod tests;
