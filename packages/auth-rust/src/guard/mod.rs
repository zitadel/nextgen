//! Guards decide whether a request proceeds, is redirected, or is refused.

mod guard;
mod guards;

pub(crate) use guard::Approved;
#[cfg(any(
    feature = "warp",
    feature = "rocket",
    feature = "poem",
    feature = "salvo"
))]
pub(crate) use guard::Decided;
#[cfg(feature = "axum")]
pub(crate) use guard::GuardRan;
#[cfg(any(feature = "warp", feature = "poem", feature = "salvo"))]
pub(crate) use guard::SessionUser;
#[cfg(any(
    feature = "actix",
    feature = "warp",
    feature = "rocket",
    feature = "poem",
    feature = "salvo"
))]
pub(crate) use guard::buffered;
#[cfg(any(feature = "warp", feature = "rocket"))]
pub(crate) use guard::decide;
#[cfg(any(feature = "poem", feature = "salvo"))]
pub(crate) use guard::decide_with;

pub use guard::*;
pub use guards::*;
