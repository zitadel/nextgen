use super::*;
use crate::dialect::{ZitadelDialect as _, ZitadelV5Dialect};
use serde_json::json;

fn principal(sub: &str) -> ZitadelPrincipal {
    let claims = json!({"sub": sub, "sid": "s"});
    let claims = claims.as_object().cloned().unwrap_or_default();
    ZitadelV5Dialect
        .principal(&claims.into())
        .expect("a principal")
}

#[test]
fn a_second_caller_of_the_request_is_refused() {
    let admission = Admission::default();

    assert!(admission.admit(principal("alice")));
    assert!(!admission.admit(principal("bob")));
    assert_eq!(
        admission.principal().map(|p| p.id().to_string()),
        Some(principal("alice").id().to_string())
    );
}

#[test]
fn a_cleared_admission_has_no_caller() {
    let admission = Admission::default();
    assert!(admission.admit(principal("alice")));

    admission.clear();

    assert!(admission.principal().is_none());
}

#[test]
fn a_pending_refusal_answers_only_its_status() {
    let pending = Pending::default();
    pending.set(Some(Status::Unauthorized), http::HeaderMap::new());

    assert!(pending.for_status(Status::Unauthorized).is_some());
    assert!(pending.for_status(Status::Ok).is_none());
}
