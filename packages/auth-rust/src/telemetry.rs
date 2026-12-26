//! The names of the spans and metrics. They are equal in all libraries, and no span or metric
//! holds a token, a secret or an account name.
//!
//! The spans are `tracing` spans, so a subscriber such as `tracing-opentelemetry` exports them.
//! With the `opentelemetry` feature the metrics go to the global meter.

use std::future::Future;
use std::sync::Arc;
use std::time::{Duration, Instant};

use async_trait::async_trait;
use bytes::Bytes;
use tracing::{Instrument as _, Span, field};
use url::Url;

use crate::failure::Result;
use crate::port::ZitadelCache;

macro_rules! names {
    ($($(#[$doc:meta])* $name:ident = $text:literal;)*) => {
        $(
            #[doc = concat!("`", $text, "`")]
            pub const $name: &str = $text;
        )*
    };
}

names! {
    SPAN_LOGIN_START = "zitadel.login.start";
    SPAN_LOGIN_CALLBACK = "zitadel.login.callback";
    SPAN_SESSION_RENEW = "zitadel.session.renew";
    SPAN_LOGOUT_START = "zitadel.logout.start";
    SPAN_LOGOUT_RECEIVE = "zitadel.logout.receive";
    SPAN_TOKEN_VERIFY = "zitadel.token.verify";
    SPAN_TOKEN_INTROSPECT = "zitadel.token.introspect";
    SPAN_KEYS_FETCH = "zitadel.keys.fetch";
    SPAN_METADATA_FETCH = "zitadel.metadata.fetch";
    SPAN_TOKEN_REQUEST = "zitadel.token.request";
    SPAN_GUARD_DECIDE = "zitadel.guard.decide";
    SPAN_MCP_CALL = "zitadel.mcp.call";

    ATTRIBUTE_OPERATION = "zitadel.operation";
    ATTRIBUTE_ERROR_CODE = "zitadel.error.code";
    ATTRIBUTE_SERVER_ADDRESS = "server.address";
    ATTRIBUTE_STATUS_CODE = "http.response.status_code";
    ATTRIBUTE_AUTHORIZE_STEPS = "zitadel.authorize.steps";
    ATTRIBUTE_RENEWAL_RESULT = "zitadel.renewal.result";
    ATTRIBUTE_LOGOUT_REVOKE = "zitadel.logout.revoke";
    ATTRIBUTE_LOGOUT_KIND = "zitadel.logout.kind";
    ATTRIBUTE_TOKEN_KIND = "zitadel.token.kind";
    ATTRIBUTE_KEYS_REASON = "zitadel.keys.reason";
    ATTRIBUTE_GRANT_TYPE = "zitadel.grant.type";
    ATTRIBUTE_SERVER_ERROR = "zitadel.server.error";
    ATTRIBUTE_GUARD_NAME = "zitadel.guard.name";
    ATTRIBUTE_GUARD_RESULT = "zitadel.guard.result";
    ATTRIBUTE_MCP_METHOD = "mcp.method.name";
    ATTRIBUTE_MCP_TOOL = "zitadel.mcp.tool";
    ATTRIBUTE_CACHE_KIND = "zitadel.cache.kind";
    ATTRIBUTE_CACHE_RESULT = "zitadel.cache.result";
    ATTRIBUTE_PROOF_KIND = "zitadel.proof.kind";

    METRIC_DURATION = "zitadel.auth.duration";
    METRIC_TOKEN_REQUESTS = "zitadel.auth.token.requests";
    METRIC_SESSION_RENEWALS = "zitadel.auth.session.renewals";
    METRIC_GUARD_RESULTS = "zitadel.auth.guard.results";
    METRIC_KEYS_FETCHES = "zitadel.auth.keys.fetches";
    METRIC_CACHE_LOOKUPS = "zitadel.auth.cache.lookups";
    METRIC_PROOFS_REPEATED = "zitadel.auth.proofs.repeated";
}

/// A span with the fields that every operation can fill, and the given ones.
macro_rules! span {
    ($name:expr $(, $($field:tt).+)*) => {
        tracing::info_span!(
            $name,
            server.address = tracing::field::Empty,
            zitadel.error.code = tracing::field::Empty,
            $($($field).+ = tracing::field::Empty,)*
        )
    };
}
pub(crate) use span;

/// One operation: its span, and the values that its metrics carry.
pub(crate) struct Operation {
    name: &'static str,
    span: Span,
    started: Instant,
    attributes: Vec<(&'static str, String)>,
}

impl Operation {
    pub(crate) fn new(name: &'static str, span: Span) -> Self {
        Self {
            name,
            span,
            started: Instant::now(),
            attributes: Vec::new(),
        }
    }

    /// Only the host of the server, never a path or a query.
    pub(crate) fn server(&self, address: &str) {
        if let Some(host) = Url::parse(address).ok().as_ref().and_then(Url::host_str) {
            self.span.record(ATTRIBUTE_SERVER_ADDRESS, host);
        }
    }

    pub(crate) fn set(&mut self, key: &'static str, value: impl Into<String>) {
        let value = value.into();
        self.span.record(key, field::display(&value));
        self.attributes.push((key, value));
    }

    /// Runs the work inside the span.
    pub(crate) async fn run<F: Future>(&self, work: F) -> F::Output {
        work.instrument(self.span.clone()).await
    }

    /// Records the error code and the duration. The text of an error is left out, because it
    /// can come from the server.
    pub(crate) fn end<T>(self, result: &Result<T>) {
        let code = result.as_ref().err().map(|e| e.code().as_str());
        if let Some(code) = code {
            self.span.record(ATTRIBUTE_ERROR_CODE, code);
        }
        metrics::record(self.name, self.started.elapsed(), code, &self.attributes);
    }
}

/// A lookup in a cache.
fn cache_lookup(kind: &str, hit: bool) {
    let result = if hit { "hit" } else { "miss" };
    metrics::count(
        METRIC_CACHE_LOOKUPS,
        &[
            (ATTRIBUTE_CACHE_KIND, kind),
            (ATTRIBUTE_CACHE_RESULT, result),
        ],
    );
}

/// The parts of a key of the library, `zitadel:<name>:<rest>`.
fn kind(key: &str) -> Option<(&str, &str)> {
    let mut parts = key.strip_prefix("zitadel:")?.split(':');
    Some((parts.next()?, parts.next().unwrap_or_default()))
}

/// Counts the lookups and the repeated proofs of a cache, also of an own one.
pub(crate) struct CountingCache(pub(crate) Arc<dyn ZitadelCache>);

#[async_trait]
impl ZitadelCache for CountingCache {
    async fn get(&self, key: &str) -> Result<Option<Bytes>> {
        let value = self.0.get(key).await;
        if let (Some((name, _)), Ok(found)) = (kind(key), &value) {
            cache_lookup(name, found.is_some());
        }
        value
    }

    async fn put(&self, key: &str, value: Bytes, life: Duration) -> Result<()> {
        self.0.put(key, value, life).await
    }

    async fn add_if_absent(&self, key: &str, life: Duration) -> Result<bool> {
        let added = self.0.add_if_absent(key, life).await;
        if let (Some(("replay", proof)), Ok(false)) = (kind(key), &added) {
            proof_repeated(proof);
        }
        added
    }
}

/// A proof or a message that was used before.
fn proof_repeated(kind: &str) {
    metrics::count(METRIC_PROOFS_REPEATED, &[(ATTRIBUTE_PROOF_KIND, kind)]);
}

#[cfg(not(feature = "opentelemetry-0_33"))]
mod metrics {
    pub(super) fn record(
        _: &str,
        _: std::time::Duration,
        _: Option<&str>,
        _: &[(&'static str, String)],
    ) {
    }

    pub(super) fn count(_: &str, _: &[(&'static str, &str)]) {}
}

#[cfg(feature = "opentelemetry-0_33")]
mod metrics {
    use std::time::Duration;

    use opentelemetry::{KeyValue, global};

    use super::{
        ATTRIBUTE_ERROR_CODE, ATTRIBUTE_GRANT_TYPE, ATTRIBUTE_GUARD_NAME, ATTRIBUTE_GUARD_RESULT,
        ATTRIBUTE_KEYS_REASON, ATTRIBUTE_OPERATION, ATTRIBUTE_RENEWAL_RESULT, METRIC_DURATION,
        METRIC_GUARD_RESULTS, METRIC_KEYS_FETCHES, METRIC_SESSION_RENEWALS, METRIC_TOKEN_REQUESTS,
        SPAN_GUARD_DECIDE, SPAN_KEYS_FETCH, SPAN_SESSION_RENEW, SPAN_TOKEN_REQUEST,
    };

    const SCOPE: &str = "zitadel-auth";

    /// The counter of an operation, and the attributes of the count.
    pub(super) fn counter(operation: &str) -> Option<(&'static str, &'static [&'static str])> {
        match operation {
            SPAN_TOKEN_REQUEST => Some((
                METRIC_TOKEN_REQUESTS,
                &[ATTRIBUTE_GRANT_TYPE, ATTRIBUTE_ERROR_CODE],
            )),
            SPAN_SESSION_RENEW => Some((METRIC_SESSION_RENEWALS, &[ATTRIBUTE_RENEWAL_RESULT])),
            SPAN_GUARD_DECIDE => Some((
                METRIC_GUARD_RESULTS,
                &[ATTRIBUTE_GUARD_NAME, ATTRIBUTE_GUARD_RESULT],
            )),
            SPAN_KEYS_FETCH => Some((METRIC_KEYS_FETCHES, &[ATTRIBUTE_KEYS_REASON])),
            _ => None,
        }
    }

    pub(super) fn record(
        operation: &'static str,
        time: Duration,
        code: Option<&'static str>,
        attributes: &[(&'static str, String)],
    ) {
        let meter = global::meter(SCOPE);
        let mut values = vec![KeyValue::new(ATTRIBUTE_OPERATION, operation)];
        values.extend(code.map(|c| KeyValue::new(ATTRIBUTE_ERROR_CODE, c)));
        meter
            .f64_histogram(METRIC_DURATION)
            .with_unit("s")
            .build()
            .record(time.as_secs_f64(), &values);
        if let Some((name, keys)) = counter(operation) {
            let mut counted: Vec<KeyValue> = attributes
                .iter()
                .filter(|(k, _)| keys.contains(k))
                .map(|(k, v)| KeyValue::new(*k, v.clone()))
                .collect();
            if keys.contains(&ATTRIBUTE_ERROR_CODE) {
                counted.extend(code.map(|c| KeyValue::new(ATTRIBUTE_ERROR_CODE, c)));
            }
            meter.u64_counter(name).build().add(1, &counted);
        }
    }

    pub(super) fn count(name: &'static str, attributes: &[(&'static str, &str)]) {
        let values: Vec<_> = attributes
            .iter()
            .map(|(k, v)| KeyValue::new(*k, (*v).to_owned()))
            .collect();
        global::meter(SCOPE)
            .u64_counter(name)
            .build()
            .add(1, &values);
    }
}

#[cfg(test)]
mod tests {
    use std::fmt::{Debug, Write as _};
    use std::sync::{Arc, Mutex};

    use tracing::field::{Field, Visit};
    use tracing::span::{Attributes, Id, Record};
    use tracing::{Event, Metadata, Subscriber};

    use super::*;
    use crate::failure::ZitadelAuthError;

    /// Keeps the names and the values of the spans as one text.
    #[derive(Clone, Default)]
    pub(crate) struct Recorder(Arc<Mutex<String>>);

    struct Write<'a>(&'a mut String);

    impl Visit for Write<'_> {
        fn record_debug(&mut self, field: &Field, value: &dyn Debug) {
            let _ = write!(self.0, " {}={value:?}", field.name());
        }
    }

    impl Subscriber for Recorder {
        fn enabled(&self, _: &Metadata<'_>) -> bool {
            true
        }
        fn new_span(&self, span: &Attributes<'_>) -> Id {
            let mut text = self.0.lock().unwrap();
            text.push_str(span.metadata().name());
            span.record(&mut Write(&mut text));
            Id::from_u64(1)
        }
        fn record(&self, _: &Id, values: &Record<'_>) {
            values.record(&mut Write(&mut self.0.lock().unwrap()));
        }
        fn record_follows_from(&self, _: &Id, _: &Id) {}
        fn event(&self, _: &Event<'_>) {}
        fn enter(&self, _: &Id) {}
        fn exit(&self, _: &Id) {}
    }

    #[test]
    fn a_span_holds_the_host_and_the_code_but_no_path() {
        let recorder = Recorder::default();
        tracing::subscriber::with_default(recorder.clone(), || {
            let mut operation = Operation::new(
                SPAN_TOKEN_REQUEST,
                span!(SPAN_TOKEN_REQUEST, zitadel.grant.type),
            );
            operation.server("https://login.test/oauth/token?code=secret");
            operation.set(ATTRIBUTE_GRANT_TYPE, "refresh_token");
            operation.end::<()>(&Err(ZitadelAuthError::TryAgain));
        });
        let text = recorder.0.lock().unwrap().clone();
        assert!(text.starts_with(SPAN_TOKEN_REQUEST), "{text}");
        assert!(text.contains("server.address=\"login.test\""), "{text}");
        assert!(text.contains("zitadel.grant.type=refresh_token"), "{text}");
        assert!(text.contains("zitadel.error.code=\"try_again\""), "{text}");
        assert!(!text.contains("secret"), "{text}");
    }

    #[cfg(feature = "opentelemetry-0_33")]
    #[test]
    fn only_four_operations_have_a_counter() {
        for name in [
            SPAN_TOKEN_REQUEST,
            SPAN_SESSION_RENEW,
            SPAN_GUARD_DECIDE,
            SPAN_KEYS_FETCH,
        ] {
            assert!(metrics::counter(name).is_some(), "{name}");
        }
        assert!(metrics::counter(SPAN_LOGIN_START).is_none());
    }
}
