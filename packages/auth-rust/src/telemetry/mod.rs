//! The names of the spans and metrics. They are equal in all libraries, and no span or metric
//! holds a token, a secret or an account name.
//!
//! The spans are `tracing` spans, so a subscriber such as `tracing-opentelemetry` exports them.
//! With the `opentelemetry` feature the metrics go to the global meter.

mod telemetry;

pub use telemetry::*;
