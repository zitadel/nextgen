//! Guards decide whether a request proceeds, is redirected, or is refused.

mod guard;
mod guards;

pub(crate) use guard::Approved;

pub use guard::*;
pub use guards::*;
