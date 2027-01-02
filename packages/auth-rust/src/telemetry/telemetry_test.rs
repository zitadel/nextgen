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

mod metric_names {
    use super::*;

    fn recorded() -> String {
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
        recorder.0.lock().unwrap().clone()
    }

    #[test]
    fn duration_has_the_prefix() {
        assert!(METRIC_DURATION.starts_with("zitadel.auth."));
    }

    #[test]
    fn token_requests_has_the_prefix() {
        assert!(METRIC_TOKEN_REQUESTS.starts_with("zitadel.auth."));
    }

    #[test]
    fn session_renewals_has_the_prefix() {
        assert!(METRIC_SESSION_RENEWALS.starts_with("zitadel.auth."));
    }

    #[test]
    fn guard_results_has_the_prefix() {
        assert!(METRIC_GUARD_RESULTS.starts_with("zitadel.auth."));
    }

    #[test]
    fn keys_fetches_has_the_prefix() {
        assert!(METRIC_KEYS_FETCHES.starts_with("zitadel.auth."));
    }

    #[test]
    fn cache_lookups_has_the_prefix() {
        assert!(METRIC_CACHE_LOOKUPS.starts_with("zitadel.auth."));
    }

    #[test]
    fn proofs_repeated_has_the_prefix() {
        assert!(METRIC_PROOFS_REPEATED.starts_with("zitadel.auth."));
    }

    #[test]
    fn are_unique() {
        let names = [
            METRIC_DURATION,
            METRIC_TOKEN_REQUESTS,
            METRIC_SESSION_RENEWALS,
            METRIC_GUARD_RESULTS,
            METRIC_KEYS_FETCHES,
            METRIC_CACHE_LOOKUPS,
            METRIC_PROOFS_REPEATED,
        ];
        let unique: std::collections::BTreeSet<_> = names.into_iter().collect();
        assert_eq!(unique.len(), 7);
    }

    #[tokio::test]
    async fn runs_the_work_when_nothing_listens() {
        let operation = Operation::new(
            SPAN_TOKEN_REQUEST,
            span!(SPAN_TOKEN_REQUEST, zitadel.grant.type),
        );

        assert_eq!(operation.run(async { 7 }).await, 7);
    }

    #[test]
    fn a_span_has_its_name() {
        let text = recorded();
        assert!(text.starts_with(SPAN_TOKEN_REQUEST), "{text}");
    }

    #[test]
    fn a_span_holds_the_host() {
        let text = recorded();
        assert!(text.contains("server.address=\"login.test\""), "{text}");
    }

    #[test]
    fn a_span_holds_the_grant_type() {
        let text = recorded();
        assert!(text.contains("zitadel.grant.type=refresh_token"), "{text}");
    }

    #[test]
    fn a_span_holds_the_error_code() {
        let text = recorded();
        assert!(text.contains("zitadel.error.code=\"try_again\""), "{text}");
    }

    #[test]
    fn a_span_holds_no_path_or_query() {
        let text = recorded();
        assert!(!text.contains("secret"), "{text}");
    }

    #[cfg(feature = "opentelemetry-0_33")]
    #[test]
    fn token_request_has_a_counter() {
        assert!(metrics::counter(SPAN_TOKEN_REQUEST).is_some());
    }

    #[cfg(feature = "opentelemetry-0_33")]
    #[test]
    fn session_renew_has_a_counter() {
        assert!(metrics::counter(SPAN_SESSION_RENEW).is_some());
    }

    #[cfg(feature = "opentelemetry-0_33")]
    #[test]
    fn guard_decide_has_a_counter() {
        assert!(metrics::counter(SPAN_GUARD_DECIDE).is_some());
    }

    #[cfg(feature = "opentelemetry-0_33")]
    #[test]
    fn keys_fetch_has_a_counter() {
        assert!(metrics::counter(SPAN_KEYS_FETCH).is_some());
    }

    #[cfg(feature = "opentelemetry-0_33")]
    #[test]
    fn login_start_has_no_counter() {
        assert!(metrics::counter(SPAN_LOGIN_START).is_none());
    }
}

#[test]
fn names_seven_different_metrics_of_the_library() {
    let names = [
        METRIC_DURATION,
        METRIC_TOKEN_REQUESTS,
        METRIC_SESSION_RENEWALS,
        METRIC_GUARD_RESULTS,
        METRIC_KEYS_FETCHES,
        METRIC_CACHE_LOOKUPS,
        METRIC_PROOFS_REPEATED,
    ];
    let unique: std::collections::HashSet<&str> = names.iter().copied().collect();

    assert_eq!(unique.len(), 7);
    for name in names {
        assert!(name.starts_with("zitadel.auth."), "{name}");
    }
}
