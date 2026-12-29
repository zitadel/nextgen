use super::*;
use crate::guard::ZitadelGuardResult;
use serde_json::{Value, json};

const NAMES: [(&str, &str); 7] = [
    ("realm", "realm"),
    ("error", "error"),
    ("errorDescription", "error_description"),
    ("scope", "scope"),
    ("acrValues", "acr_values"),
    ("maxAgeSeconds", "max_age"),
    ("resourceMetadata", "resource_metadata"),
];

fn text(value: &Value) -> String {
    match value {
        Value::Array(items) => items
            .iter()
            .filter_map(Value::as_str)
            .collect::<Vec<_>>()
            .join(" "),
        Value::String(text) => text.clone(),
        other => other.to_string(),
    }
}

fn same(read: &ZitadelChallenge, want: &Value) {
    for (key, name) in NAMES {
        let expected = want.get(key).map(text);
        assert_eq!(read.parameter(name), expected.as_deref(), "{name}");
    }
}

mod error_matches_code_and_cause {
    use super::*;

    fn canceled() -> ZitadelAuthError {
        ZitadelAuthError::server_unavailable(std::io::Error::other("canceled"))
    }

    #[test]
    fn has_its_own_code() {
        assert_eq!(canceled().code(), ZitadelErrorCode::ServerUnavailable);
    }

    #[test]
    fn has_no_other_code() {
        assert_ne!(canceled().code(), ZitadelErrorCode::TryAgain);
    }

    #[test]
    fn keeps_the_field_of_a_config_error() {
        let error = ZitadelAuthError::config_invalid("issuer");
        assert!(
            matches!(error, ZitadelAuthError::ConfigInvalid { ref field } if field == "issuer")
        );
    }

    #[test]
    fn keeps_its_cause() {
        let error = canceled();
        let source = std::error::Error::source(&error).unwrap();
        assert_eq!(source.to_string(), "canceled");
    }

    #[test]
    fn carries_the_code_the_details_and_the_cause() {
        let error = canceled();
        assert_eq!(error.code(), ZitadelErrorCode::ServerUnavailable);
        let source = std::error::Error::source(&error).unwrap();
        assert_eq!(source.to_string(), "canceled");
        let config = ZitadelAuthError::config_invalid("issuer");
        assert!(
            matches!(config, ZitadelAuthError::ConfigInvalid { ref field } if field == "issuer")
        );
    }
}

#[test]
fn never_puts_the_server_description_into_the_message() {
    let error =
        ZitadelAuthError::server_refused(Some("invalid_grant".into()), Some("code abc123".into()));
    assert!(!error.to_string().contains("abc123"));
}

mod codes {
    use super::*;

    #[test]
    fn callback_invalid() {
        assert_eq!(ZitadelErrorCode::CallbackInvalid.status(), 400);
        assert!(!ZitadelErrorCode::CallbackInvalid.is_temporary());
    }

    #[test]
    fn token_expired() {
        assert_eq!(ZitadelErrorCode::TokenExpired.status(), 401);
        assert!(!ZitadelErrorCode::TokenExpired.is_temporary());
    }

    #[test]
    fn permission_missing() {
        assert_eq!(ZitadelErrorCode::PermissionMissing.status(), 403);
        assert!(!ZitadelErrorCode::PermissionMissing.is_temporary());
    }

    #[test]
    fn config_invalid() {
        assert_eq!(ZitadelErrorCode::ConfigInvalid.status(), 500);
        assert!(!ZitadelErrorCode::ConfigInvalid.is_temporary());
    }

    #[test]
    fn server_refused() {
        assert_eq!(ZitadelErrorCode::ServerRefused.status(), 502);
        assert!(!ZitadelErrorCode::ServerRefused.is_temporary());
    }

    #[test]
    fn try_again() {
        assert_eq!(ZitadelErrorCode::TryAgain.status(), 503);
        assert!(ZitadelErrorCode::TryAgain.is_temporary());
    }

    #[test]
    fn store_unavailable() {
        assert_eq!(ZitadelErrorCode::StoreUnavailable.status(), 503);
        assert!(ZitadelErrorCode::StoreUnavailable.is_temporary());
    }

    #[test]
    fn text_of_a_code() {
        assert_eq!(ZitadelAuthError::TryAgain.code().to_string(), "try_again");
    }

    #[test]
    fn marks_server_unavailable_as_temporary() {
        assert!(ZitadelAuthError::unavailable().is_temporary());
    }

    #[test]
    fn a_missing_login_is_not_temporary() {
        assert!(!ZitadelAuthError::login_required(None).is_temporary());
    }

    #[test]
    fn a_session_too_large_is_an_own_fault() {
        assert_eq!(ZitadelAuthError::SessionTooLarge.status(), 500);
    }
}

mod code_of {
    use super::*;

    fn code(error: &(dyn std::error::Error + 'static)) -> Option<ZitadelErrorCode> {
        error
            .downcast_ref::<ZitadelAuthError>()
            .map(ZitadelAuthError::code)
    }

    #[test]
    fn reads_the_code_of_an_error_of_this_library_only() {
        let refused = ZitadelAuthError::login_refused("blocked");
        assert_eq!(code(&refused), Some(ZitadelErrorCode::LoginRefused));
    }

    #[test]
    fn another_error() {
        assert_eq!(code(&std::io::Error::other("x")), None);
    }
}

mod problem_write {
    use super::*;

    fn closed() -> http::Response<bytes::Bytes> {
        ZitadelProblem::new("Closed", 409)
            .unwrap()
            .extension("status", 200)
            .extension("order", "1")
            .to_response()
    }

    #[test]
    fn refuses_the_status_200() {
        assert!(ZitadelProblem::new("x", 200).is_err());
    }

    #[test]
    fn refuses_the_status_600() {
        assert!(ZitadelProblem::new("x", 600).is_err());
    }

    #[test]
    fn keeps_the_status() {
        assert_eq!(closed().status(), 409);
    }

    #[test]
    fn has_the_content_type() {
        assert_eq!(
            closed().headers()["content-type"],
            "application/problem+json"
        );
    }

    #[test]
    fn is_not_cached() {
        assert_eq!(closed().headers()["cache-control"], "no-store");
    }

    #[test]
    fn writes_sorted_members_without_a_blank_type() {
        assert_eq!(
            closed().body().as_ref(),
            br#"{"order":"1","status":409,"title":"Closed"}"#
        );
    }

    #[test]
    fn writes_an_own_type() {
        let typed = ZitadelProblem::new("x", 400)
            .unwrap()
            .problem_type("https://a.test/p");
        assert_eq!(
            serde_json::to_value(typed).unwrap()["type"],
            json!("https://a.test/p")
        );
    }
}

mod challenge_round_trip {
    use super::*;

    #[test]
    fn reads_what_it_writes() {
        let built = ZitadelChallenge::bearer()
            .with("error", "insufficient_user_authentication")
            .with("error_description", r#"say "hi" \ bye"#)
            .with("scope", "a b")
            .with("acr_values", "mfa")
            .with("max_age", "300")
            .with(
                "resource_metadata",
                "https://x/.well-known/oauth-protected-resource",
            );
        let header = built.to_string();
        let read = ZitadelChallenge::parse(["Basic x", header.as_str()]).unwrap();
        assert_eq!(read, built);
    }

    #[test]
    fn names_the_missing_scopes() {
        let error = ZitadelAuthError::permission_missing(vec!["a".into(), "b".into()]);
        let challenge = ZitadelChallenge::for_error(&error).unwrap();
        assert_eq!(
            challenge.to_string(),
            "Bearer error=\"insufficient_scope\", scope=\"a b\""
        );
    }
}

#[test]
fn cannot_add_a_header_line_through_the_realm() {
    let header = ZitadelChallenge::bearer()
        .with("realm", "a\r\nX: y")
        .to_string();
    assert!(!header.contains(['\r', '\n']), "{header}");
}

#[test]
fn cannot_add_a_header_line() {
    let header = ZitadelChallenge::bearer()
        .with("error", "a\r\nb")
        .to_string();
    assert_eq!(header, "Bearer error=\"ab\"");
}

#[test]
fn reads_only_a_bearer_or_dpop_challenge() {
    assert!(ZitadelChallenge::parse(["Basic realm=\"x\""]).is_none());
}

#[test]
fn reads_the_max_age_of_a_dpop_challenge() {
    let challenge = ZitadelChallenge::parse(["DPoP max_age=60"]).unwrap();
    assert_eq!(challenge.parameter("max_age"), Some("60"));
}

#[test]
fn reads_a_bearer_after_a_basic_challenge() {
    let challenge = ZitadelChallenge::parse(["Basic x", "Bearer"]).unwrap();
    assert_eq!(challenge.to_string(), "Bearer");
}

#[test]
fn reads_a_run_of_dashes_quickly() {
    let header = format!("Bearer {}", "-".repeat(200_000));
    let start = std::time::Instant::now();
    let challenge = ZitadelChallenge::parse([header.as_str()]).unwrap();
    assert!(start.elapsed() < std::time::Duration::from_secs(1));
    assert_eq!(challenge.parameter("error"), None);
}

#[test]
fn reads_quoted_values_that_never_end_quickly() {
    let header = format!("Bearer {}", "a=\"\\".repeat(50_000));
    let start = std::time::Instant::now();
    let challenge = ZitadelChallenge::parse([header.as_str()]).unwrap();
    assert!(start.elapsed() < std::time::Duration::from_secs(1));
    assert_eq!(challenge.parameter("error"), None);
}

/// An error of this code, as a part of the library raises it.
fn raised(code: ZitadelErrorCode) -> ZitadelAuthError {
    use ZitadelErrorCode as C;
    match code {
        C::AssuranceRequired => ZitadelAuthError::AssuranceRequired {
            acr_values: Vec::new(),
            max_age_seconds: None,
        },
        C::CallbackInvalid => ZitadelAuthError::CallbackInvalid,
        C::ConfigInvalid => ZitadelAuthError::config_invalid("issuer"),
        C::CredentialFailed => ZitadelAuthError::credential_failed(std::fmt::Error),
        C::IssuerMismatch => ZitadelAuthError::IssuerMismatch,
        C::IssuerNotAllowed => ZitadelAuthError::IssuerNotAllowed,
        C::LoginRefused => ZitadelAuthError::login_refused("access_denied"),
        C::LoginRequired => ZitadelAuthError::login_required(None),
        C::PermissionMissing => ZitadelAuthError::permission_missing(vec!["read".into()]),
        C::ProofInvalid => ZitadelAuthError::ProofInvalid,
        C::ProofLimitReached => ZitadelAuthError::ProofLimitReached,
        C::ProofRepeated => ZitadelAuthError::ProofRepeated,
        C::RenewalRefused => ZitadelAuthError::RenewalRefused,
        C::ServerRefused => ZitadelAuthError::ServerRefused {
            server_error: None,
            server_description: None,
            consent: None,
        },
        C::ServerUnavailable => ZitadelAuthError::server_unavailable(std::fmt::Error),
        C::SessionTooLarge => ZitadelAuthError::SessionTooLarge,
        C::StoreUnavailable => ZitadelAuthError::store_unavailable(std::fmt::Error),
        C::TokenExpired => ZitadelAuthError::TokenExpired,
        C::TokenInvalid => ZitadelAuthError::TokenInvalid {
            reason: "signature".into(),
        },
        C::TryAgain => ZitadelAuthError::TryAgain,
        C::WebhookInvalid => ZitadelAuthError::webhook_invalid(),
    }
}

/// The answer of a guard that refuses with an error of this code is the one of the vectors.
fn guard_answers(code: ZitadelErrorCode, want: &Value) {
    let ZitadelGuardResult::Refuse(refuse) = ZitadelGuardResult::refuse(raised(code)) else {
        panic!("{code}: not refused");
    };
    let answer = refuse.into_response();
    let header = |name: &str| {
        let value = answer.headers().get(name)?;
        Some(value.to_str().unwrap().to_owned())
    };
    assert_eq!(
        u64::from(answer.status().as_u16()),
        want["status"],
        "{code}"
    );
    let retry = want["retryAfterSeconds"].as_u64().map(|s| s.to_string());
    assert_eq!(header("retry-after"), retry, "{code}");
    let challenge = header("www-authenticate").unwrap_or_default();
    match want["challenge"].as_str() {
        Some(error) => assert!(challenge.contains(error), "{code}: {challenge}"),
        None => assert!(!challenge.contains("error="), "{code}: {challenge}"),
    }
}

#[test]
fn has_the_same_codes() {
    let codes = json_errors()
        .pointer("/codes")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone();
    assert_eq!(codes.len(), 21);
    assert_eq!(codes.len(), ZitadelErrorCode::ALL.len());
    for case in codes {
        let code = ZitadelErrorCode::ALL
            .into_iter()
            .find(|c| c.as_str() == case["code"].as_str().unwrap())
            .unwrap();
        assert_eq!(code.is_temporary(), case["temporary"], "{code}");
        assert_eq!(
            u64::from(code.status().as_u16()),
            case["httpStatus"],
            "{code}"
        );
        guard_answers(code, &case["guard"]);
    }
}

mod challenge_vectors {
    use super::*;

    #[test]
    fn builds_each_challenge_vector() {
        for case in json_challenge()
            .pointer("/build")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let mut built = ZitadelChallenge::bearer();
            for (key, name) in NAMES {
                if let Some(value) = case["challenge"].get(key) {
                    built = built.with(name, text(value));
                }
            }
            assert_eq!(Some(built.to_string().as_str()), case["header"].as_str());
            let read = ZitadelChallenge::parse([built.to_string().as_str()]).unwrap();
            same(&read, &case["challenge"]);
        }
    }

    #[test]
    fn read() {
        for case in json_challenge()
            .pointer("/read")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let headers = case["headers"].as_array().unwrap();
            let read = ZitadelChallenge::parse(headers.iter().filter_map(Value::as_str));
            assert_eq!(Some(read.is_some()), case["found"].as_bool());
            if let Some(read) = read {
                same(&read, &case["challenge"]);
            }
        }
    }
}

#[test]
fn writes_the_address_before_the_algorithms() {
    let challenge = ZitadelChallenge::bearer()
        .with("resource_metadata", "https://a.example/m")
        .dpop(&["ES256", "EdDSA"]);
    let want = r#"DPoP resource_metadata="https://a.example/m", algs="ES256 EdDSA""#;
    assert_eq!(challenge.to_string(), want);
    let read = ZitadelChallenge::parse([want]).unwrap();
    assert_eq!(read.parameter("algs"), Some("ES256 EdDSA"));
}

#[test]
fn a_dpop_challenge_names_the_algorithms() {
    let challenge = ZitadelChallenge::bearer()
        .with("error", "use_dpop_nonce")
        .dpop(&["ES256", "EdDSA"]);
    let want = r#"DPoP error="use_dpop_nonce", algs="ES256 EdDSA""#;
    assert_eq!(challenge.to_string(), want);
    let read = ZitadelChallenge::parse([want]).map(|c| c.to_string());
    assert_eq!(read.as_deref(), Some(want));
}

fn json_errors() -> serde_json::Value {
    serde_json::json!({ "codes": serde_json::Value::Array(vec![serde_json::json!({ "code": serde_json::Value::from("assurance_required"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("The login is too weak or too old for the rule (RFC 9470). The rule needs mfa, an acr value, or a login that is newer than maxAgeSeconds. For mfa, the acr of the login must be one of mfaAcrValues, or the amr claim must contain mfa (RFC 8176)"), "guard": serde_json::json!({ "status": serde_json::Value::from(401), "challenge": serde_json::Value::from("insufficient_user_authentication") }) }), serde_json::json!({ "code": serde_json::Value::from("callback_invalid"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(400), "meaning": serde_json::Value::from("The login answer does not match a login attempt: unknown or used state, an attempt older than 10 minutes, or no code"), "guard": serde_json::json!({ "status": serde_json::Value::from(400) }) }), serde_json::json!({ "code": serde_json::Value::from("config_invalid"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(500), "meaning": serde_json::Value::from("A setting or a part is wrong or missing, or a question about an object has no decider. field names the value"), "guard": serde_json::json!({ "status": serde_json::Value::from(500) }) }), serde_json::json!({ "code": serde_json::Value::from("credential_failed"), "temporary": serde_json::Value::Bool(true), "httpStatus": serde_json::Value::from(503), "meaning": serde_json::Value::from("A signer or a key service of the application failed, so the library cannot prove the identity of the application"), "guard": serde_json::json!({ "status": serde_json::Value::from(503), "retryAfterSeconds": serde_json::Value::from(5) }) }), serde_json::json!({ "code": serde_json::Value::from("issuer_mismatch"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(400), "meaning": serde_json::Value::from("The metadata or the login answer names another issuer (RFC 9207)"), "guard": serde_json::json!({ "status": serde_json::Value::from(400) }) }), serde_json::json!({ "code": serde_json::Value::from("issuer_not_allowed"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(500), "meaning": serde_json::Value::from("An MCP server names a login server that the application does not accept"), "guard": serde_json::json!({ "status": serde_json::Value::from(500) }) }), serde_json::json!({ "code": serde_json::Value::from("login_refused"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(403), "meaning": serde_json::Value::from("ZITADEL refused the login, such as with access_denied or invalid_scope, or the login hook refused it"), "guard": serde_json::json!({ "status": serde_json::Value::from(403) }) }), serde_json::json!({ "code": serde_json::Value::from("login_required"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("There is no session, or it ended. loginUrl starts a new login"), "guard": serde_json::json!({ "status": serde_json::Value::from(401) }) }), serde_json::json!({ "code": serde_json::Value::from("permission_missing"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(403), "meaning": serde_json::Value::from("The caller lacks a scope, a role or a team, the caller is of the wrong kind, or the decider said no"), "guard": serde_json::json!({ "status": serde_json::Value::from(403), "challenge": serde_json::Value::from("insufficient_scope") }) }), serde_json::json!({ "code": serde_json::Value::from("proof_invalid"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("A DPoP proof or an HTTP signature does not match the token or the request"), "guard": serde_json::json!({ "status": serde_json::Value::from(401) }) }), serde_json::json!({ "code": serde_json::Value::from("proof_limit_reached"), "temporary": serde_json::Value::Bool(true), "httpStatus": serde_json::Value::from(429), "meaning": serde_json::Value::from("One user and client hold too many unexpired proofs"), "guard": serde_json::json!({ "status": serde_json::Value::from(429), "retryAfterSeconds": serde_json::Value::from(5) }) }), serde_json::json!({ "code": serde_json::Value::from("proof_repeated"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("A proof or a message was already used"), "guard": serde_json::json!({ "status": serde_json::Value::from(401) }) }), serde_json::json!({ "code": serde_json::Value::from("renewal_refused"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(500), "meaning": serde_json::Value::from("ZITADEL refused the renewal of a session. ZITADEL v4 sends invalid_request for this, and the library treats it like invalid_grant"), "guard": serde_json::json!({ "status": serde_json::Value::from(500) }) }), serde_json::json!({ "code": serde_json::Value::from("server_refused"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(502), "meaning": serde_json::Value::from("The server refused a standard that the application uses, such as PAR or a client credential, or its metadata lacks a required address. The library never retries with less security"), "guard": serde_json::json!({ "status": serde_json::Value::from(502) }) }), serde_json::json!({ "code": serde_json::Value::from("server_unavailable"), "temporary": serde_json::Value::Bool(true), "httpStatus": serde_json::Value::from(503), "meaning": serde_json::Value::from("The server did not answer in time, the network failed, or the server answered 429 or 5xx"), "guard": serde_json::json!({ "status": serde_json::Value::from(503), "retryAfterSeconds": serde_json::Value::from(5) }) }), serde_json::json!({ "code": serde_json::Value::from("session_too_large"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(500), "meaning": serde_json::Value::from("The sealed session is larger than a browser accepts in a cookie. The application must keep the session in a store with ZitadelStoredSession"), "guard": serde_json::json!({ "status": serde_json::Value::from(500) }) }), serde_json::json!({ "code": serde_json::Value::from("store_unavailable"), "temporary": serde_json::Value::Bool(true), "httpStatus": serde_json::Value::from(503), "meaning": serde_json::Value::from("The session store, the cache or the locker failed"), "guard": serde_json::json!({ "status": serde_json::Value::from(503), "retryAfterSeconds": serde_json::Value::from(5) }) }), serde_json::json!({ "code": serde_json::Value::from("token_expired"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("The token is no longer valid in time, also after leeway"), "guard": serde_json::json!({ "status": serde_json::Value::from(401), "challenge": serde_json::Value::from("invalid_token") }) }), serde_json::json!({ "code": serde_json::Value::from("token_invalid"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("The signature, the issuer, the audience, the kind or the algorithm of the token is wrong, or the token cannot be opened"), "guard": serde_json::json!({ "status": serde_json::Value::from(401), "challenge": serde_json::Value::from("invalid_token") }) }), serde_json::json!({ "code": serde_json::Value::from("try_again"), "temporary": serde_json::Value::Bool(true), "httpStatus": serde_json::Value::from(503), "meaning": serde_json::Value::from("Another worker renews the same session at this moment, or the rule of FR-028 applies after a refused renewal. The same request can work a moment later"), "guard": serde_json::json!({ "status": serde_json::Value::from(503), "retryAfterSeconds": serde_json::Value::from(5) }) }), serde_json::json!({ "code": serde_json::Value::from("webhook_invalid"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("The signature or the time of a webhook from ZITADEL is wrong"), "guard": serde_json::json!({ "status": serde_json::Value::from(401) }) })]) })
}

fn json_challenge() -> serde_json::Value {
    serde_json::json!({ "build": serde_json::Value::Array(vec![serde_json::json!({ "challenge": serde_json::json!({}), "header": serde_json::Value::from("Bearer") }), serde_json::json!({ "challenge": serde_json::json!({ "error": serde_json::Value::from("insufficient_scope"), "scope": serde_json::Value::Array(vec![serde_json::Value::from("a"), serde_json::Value::from("b")]), "resourceMetadata": serde_json::Value::from("https://api.example.com/.well-known/oauth-protected-resource") }), "header": serde_json::Value::from("Bearer error=\"insufficient_scope\", scope=\"a b\", resource_metadata=\"https://api.example.com/.well-known/oauth-protected-resource\"") }), serde_json::json!({ "challenge": serde_json::json!({ "error": serde_json::Value::from("insufficient_user_authentication"), "acrValues": serde_json::Value::Array(vec![serde_json::Value::from("mfa")]), "maxAgeSeconds": serde_json::Value::from(300) }), "header": serde_json::Value::from("Bearer error=\"insufficient_user_authentication\", acr_values=\"mfa\", max_age=300") })]), "read": serde_json::Value::Array(vec![serde_json::json!({ "headers": serde_json::Value::Array(vec![serde_json::Value::from("Bearer")]), "found": serde_json::Value::Bool(true), "challenge": serde_json::json!({}) }), serde_json::json!({ "headers": serde_json::Value::Array(vec![serde_json::Value::from("Basic realm=\"x\"")]), "found": serde_json::Value::Bool(false) }), serde_json::json!({ "headers": serde_json::Value::Array(vec![serde_json::Value::from("bearer error=\"invalid_token\", error_description=\"a \\\"quoted\\\", text\"")]), "found": serde_json::Value::Bool(true), "challenge": serde_json::json!({ "error": serde_json::Value::from("invalid_token"), "errorDescription": serde_json::Value::from("a \"quoted\", text") }) }), serde_json::json!({ "headers": serde_json::Value::Array(vec![serde_json::Value::from("Basic x"), serde_json::Value::from("Bearer scope=\"a b\", resource_metadata=\"https://m.example.com/x\", max_age=\"0\"")]), "found": serde_json::Value::Bool(true), "challenge": serde_json::json!({ "scope": serde_json::Value::Array(vec![serde_json::Value::from("a"), serde_json::Value::from("b")]), "resourceMetadata": serde_json::Value::from("https://m.example.com/x"), "maxAgeSeconds": serde_json::Value::from(0) }) }), serde_json::json!({ "headers": serde_json::Value::Array(vec![serde_json::Value::from("DPoP error=\"use_dpop_nonce\"")]), "found": serde_json::Value::Bool(true), "challenge": serde_json::json!({ "error": serde_json::Value::from("use_dpop_nonce") }) })]) })
}
