use std::sync::Mutex;

use http::HeaderMap;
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

/// The caller that the guards of this request admitted. It is cleared when a guarded route
/// forwards, so that the route that the request reaches next does not see it.
#[derive(Default)]
pub(crate) struct Admission(Mutex<Option<ZitadelPrincipal>>);

impl Admission {
    /// Keeps the caller. Returns false when an earlier guard of the request admitted another one.
    pub(crate) fn admit(&self, principal: ZitadelPrincipal) -> bool {
        let mut slot = self
            .0
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner);
        if let Some(earlier) = slot.as_ref() {
            earlier.same_caller(&principal)
        } else {
            *slot = Some(principal);
            true
        }
    }

    pub(crate) fn principal(&self) -> Option<ZitadelPrincipal> {
        self.0
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner)
            .clone()
    }

    pub(crate) fn clear(&self) {
        *self
            .0
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner) = None;
    }
}

/// The headers of the guards of this request, and the status that they answer, if the guard
/// refused. A proceeding guard has no status, so its headers go on every answer of the request.
#[derive(Default)]
pub(crate) struct Pending(Mutex<Option<(Option<Status>, HeaderMap)>>);

impl Pending {
    pub(crate) fn set(&self, status: Option<Status>, headers: HeaderMap) {
        *self
            .0
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner) = Some((status, headers));
    }

    pub(crate) fn clear(&self) {
        *self
            .0
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner) = None;
    }

    /// The headers that go on an answer with this status, if any.
    pub(crate) fn for_status(&self, answer: Status) -> Option<HeaderMap> {
        let slot = self
            .0
            .lock()
            .unwrap_or_else(std::sync::PoisonError::into_inner);
        let (status, headers) = slot.as_ref()?;
        status
            .is_none_or(|status| status == answer)
            .then(|| headers.clone())
    }
}

#[rocket::async_trait]
impl<'r> FromRequest<'r> for ZitadelRocketPrincipal {
    type Error = ();

    async fn from_request(request: &'r Request<'_>) -> Outcome<Self, Self::Error> {
        match request.local_cache(Admission::default).principal() {
            Some(principal) => Outcome::Success(Self(principal)),
            None => Outcome::Error((Status::Unauthorized, ())),
        }
    }
}

#[cfg(test)]
#[path = "principal_test.rs"]
mod tests;
