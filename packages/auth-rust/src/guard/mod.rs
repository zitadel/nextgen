//! Guards decide whether a request proceeds, is redirected, or is refused.

mod guard;
mod guards;

pub(crate) use guard::Approved;
#[cfg(any(feature = "poem", feature = "salvo"))]
pub(crate) use guard::SessionUser;
#[cfg(any(feature = "warp", feature = "rocket"))]
pub(crate) use guard::decide;
#[cfg(any(feature = "poem", feature = "salvo"))]
pub(crate) use guard::decide_with;
#[cfg(any(
    feature = "warp",
    feature = "rocket",
    feature = "poem",
    feature = "salvo"
))]
pub(crate) use guard::{Decided, buffered};

pub use guard::*;
pub use guards::*;
