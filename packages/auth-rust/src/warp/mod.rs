//! The Warp adapter: a filter that gives the handler the caller, and answers a refusal with the
//! status and headers of the guard.

mod filter;
mod rejection;

pub use filter::{ZitadelWarpPrincipal, ZitadelWarpRequire};
pub use rejection::{ZitadelWarpRejection, recover};
