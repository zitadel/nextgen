//! Fakes for tests of applications and own implementations.

#[cfg(feature = "tokio")]
mod contracts;
mod fakes;
#[cfg(feature = "tokio")]
mod issuer;
#[cfg(test)]
pub(crate) use fakes::keys;
#[cfg(test)]
pub(crate) mod callers;
#[cfg(all(test, feature = "tokio"))]
pub(crate) mod web;

#[cfg(feature = "tokio")]
pub use contracts::*;
pub use fakes::*;
#[cfg(feature = "tokio")]
pub use issuer::*;
