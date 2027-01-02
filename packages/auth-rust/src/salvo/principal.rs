//! The caller that a guard of a Salvo route approved, as it is kept in the depot.

use salvo::Depot;
use salvo::http::errors::StatusError;

use crate::dialect::ZitadelPrincipal;

/// The caller that the hoop of the route approved. The hoop puts it into the depot before the
/// handler runs, and [`ZitadelSalvoDepotExt::zitadel_principal`] reads it from there.
#[derive(Debug, Clone)]
pub struct ZitadelSalvoPrincipal(ZitadelPrincipal);

impl ZitadelSalvoPrincipal {
    /// The caller.
    pub fn principal(&self) -> &ZitadelPrincipal {
        &self.0
    }
}

impl From<ZitadelPrincipal> for ZitadelSalvoPrincipal {
    fn from(principal: ZitadelPrincipal) -> Self {
        Self(principal)
    }
}

/// Reads the caller of a Salvo request from its depot, as Salvo's own auth does for its users.
pub trait ZitadelSalvoDepotExt {
    /// The caller that the hoop approved. Without one the handler answers `401`, so a route
    /// that is not behind the hoop never runs with an empty caller.
    ///
    /// # Errors
    /// `401 Unauthorized` when the request has no approved caller.
    fn zitadel_principal(&self) -> Result<&ZitadelSalvoPrincipal, StatusError>;
}

impl ZitadelSalvoDepotExt for Depot {
    fn zitadel_principal(&self) -> Result<&ZitadelSalvoPrincipal, StatusError> {
        self.get_typed::<ZitadelSalvoPrincipal>()
            .map_err(|_| StatusError::unauthorized())
    }
}

#[cfg(test)]
#[path = "principal_test.rs"]
mod tests;
