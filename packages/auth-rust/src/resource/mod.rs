//! Protection of APIs: verifiers, the protected resource and its document (RFC 9728).

mod resource;
pub(crate) mod verifier;

pub use resource::*;
pub use verifier::*;
