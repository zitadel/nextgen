//! How a token was sent, and whether that fits the key that it is bound to. The resource
//! guard, the API guards and the MCP endpoint share it.

use super::dpop::ZitadelDPoPChecker;
use super::signature::{ZitadelProofChecker, without_default_port};
use crate::credential::ZitadelAccessToken;
use crate::failure::{ZitadelAuthError, ZitadelChallenge};
use crate::jose::ZitadelClaims;
use bytes::Bytes;
use http::request::Parts;
use http::{HeaderMap, HeaderValue, StatusCode, header};
use std::sync::Arc;

/// The scheme of the `Authorization` header.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub(crate) enum Scheme {
    Bearer,
    DPoP,
}

/// A token that cannot be read, with the scheme of the challenge.
#[derive(Debug)]
pub(crate) struct Unreadable {
    pub(crate) scheme: Scheme,
    pub(crate) error: ZitadelAuthError,
}

/// True when the request names the `Bearer` or `DPoP` scheme, even with a malformed token. Such a
/// request is decided by its token alone, so the session cookie is never read for it.
pub(crate) fn carries_token(parts: &Parts) -> bool {
    parts
        .headers
        .get_all(header::AUTHORIZATION)
        .iter()
        .any(|value| {
            let name = value
                .as_bytes()
                .split(u8::is_ascii_whitespace)
                .find(|part| !part.is_empty())
                .unwrap_or_default();
            name.eq_ignore_ascii_case(b"bearer") || name.eq_ignore_ascii_case(b"dpop")
        })
}

/// The one token of the request, and how it came. A token in the address (FR-065) and two
/// headers are an error (RFC 6750 section 3.1).
pub(crate) fn token(
    parts: &Parts,
) -> std::result::Result<Option<(Scheme, ZitadelAccessToken)>, Unreadable> {
    let unreadable = |scheme, why| Unreadable {
        scheme,
        error: ZitadelAuthError::token_invalid(why),
    };
    let in_query = parts.uri.query().is_some_and(|q| {
        url::form_urlencoded::parse(q.as_bytes()).any(|(k, _)| k == "access_token")
    });
    if in_query {
        return Err(unreadable(Scheme::Bearer, "token in the address"));
    }
    let mut values = parts.headers.get_all(header::AUTHORIZATION).iter();
    let Some(value) = values.next() else {
        return Ok(None);
    };
    if values.next().is_some() {
        return Err(unreadable(Scheme::Bearer, "two tokens"));
    }
    let value = value
        .to_str()
        .map_err(|_| unreadable(Scheme::Bearer, "scheme"))?;
    let (name, token) = value.split_once(' ').unwrap_or((value, ""));
    let scheme = if name.eq_ignore_ascii_case("bearer") {
        Scheme::Bearer
    } else if name.eq_ignore_ascii_case("dpop") {
        Scheme::DPoP
    } else {
        return Ok(None);
    };
    let token = token.trim();
    if token.is_empty() || token.contains([' ', ',']) {
        return Err(unreadable(scheme, "scheme"));
    }
    Ok(Some((scheme, ZitadelAccessToken::new(token))))
}

/// The first checker of DPoP proofs.
pub(crate) fn dpop(checkers: &[Arc<dyn ZitadelProofChecker>]) -> Option<&ZitadelDPoPChecker> {
    checkers.iter().find_map(|c| c.dpop())
}

/// False when a token must come with the `DPoP` scheme.
pub(crate) fn allows_bearer(checkers: &[Arc<dyn ZitadelProofChecker>]) -> bool {
    checkers
        .iter()
        .filter_map(|c| c.dpop())
        .all(ZitadelDPoPChecker::allows_bearer)
}

/// Why a token was not accepted.
pub(crate) struct Refusal {
    /// 401, 503 when the check could not be done, or 429 when the caller holds too many
    /// unexpired proofs.
    pub(crate) status: StatusCode,
    /// The `error` of the challenge.
    pub(crate) name: String,
    pub(crate) error: ZitadelAuthError,
}

/// The request as sent to the public address of the API, so that no proof is read from the
/// `Host` header.
pub(crate) fn public(parts: &Parts, address: &str) -> Parts {
    let mut out = parts.clone();
    if let Ok(address) = address.parse::<http::Uri>() {
        let mut target = parts.uri.clone().into_parts();
        let public = address.into_parts();
        target.scheme = public.scheme;
        target.authority = public.authority;
        target
            .path_and_query
            .get_or_insert_with(|| http::uri::PathAndQuery::from_static("/"));
        if let Ok(uri) = http::Uri::from_parts(target) {
            // A client names no default port in the `Host` header that it signs.
            if let Some(authority) = uri.authority() {
                let host = without_default_port(uri.scheme_str(), authority.as_str());
                if let Ok(value) = HeaderValue::from_str(host) {
                    out.headers.insert(header::HOST, value);
                }
            }
            out.uri = uri;
        }
    }
    out
}

/// Checks the proofs of a verified token that came with the scheme. The headers belong to
/// the answer, also after a refusal. `address` is the public address of the API.
pub(crate) async fn check(
    parts: &Parts,
    body: &Bytes,
    address: Option<&str>,
    scheme: Scheme,
    claims: &ZitadelClaims,
    checkers: &[Arc<dyn ZitadelProofChecker>],
) -> (HeaderMap, Option<Refusal>) {
    let mut headers = HeaderMap::new();
    let has_dpop = dpop(checkers).is_some();
    let confirmation = claims.get("cnf");
    let fits = match scheme {
        Scheme::DPoP => {
            has_dpop
                && confirmation
                    .and_then(|c| c.get("jkt"))
                    .and_then(serde_json::Value::as_str)
                    .is_some_and(|jkt| !jkt.is_empty())
        }
        // A token that is bound to a key is worthless without a check of that key.
        Scheme::Bearer => {
            !(confirmation.is_some() && (has_dpop || !checkers.iter().any(|c| c.binds_key(claims))))
                && (!has_dpop || allows_bearer(checkers))
        }
    };
    if !fits {
        let refusal = Refusal {
            status: StatusCode::UNAUTHORIZED,
            name: "invalid_token".into(),
            error: ZitadelAuthError::ProofInvalid,
        };
        return (headers, Some(refusal));
    }
    let public = address.map(|address| public(parts, address));
    for checker in checkers {
        let outcome: std::result::Result<HeaderMap, (HeaderMap, String, ZitadelAuthError)> =
            match checker.dpop() {
                Some(_) if scheme != Scheme::DPoP => continue,
                Some(dpop) => dpop
                    .examine(public.as_ref().unwrap_or(parts), claims)
                    .await
                    .map_err(|r| (r.headers, r.name.to_owned(), r.error)),
                None => checker
                    .check(public.as_ref().unwrap_or(parts), body, claims)
                    .await
                    .map_err(|error| {
                        let name = match &error {
                            ZitadelAuthError::ServerRefused {
                                server_error: Some(server_error),
                                ..
                            } if scheme == Scheme::DPoP => server_error.clone(),
                            _ => "invalid_token".into(),
                        };
                        (HeaderMap::new(), name, error)
                    }),
            };
        match outcome {
            Ok(added) => append(&mut headers, added),
            Err((added, name, error)) => {
                append(&mut headers, added);
                let status = match error {
                    ZitadelAuthError::ProofLimitReached => StatusCode::TOO_MANY_REQUESTS,
                    ZitadelAuthError::StoreUnavailable { .. }
                    | ZitadelAuthError::ServerUnavailable { .. } => StatusCode::SERVICE_UNAVAILABLE,
                    _ => StatusCode::UNAUTHORIZED,
                };
                return (
                    headers,
                    Some(Refusal {
                        status,
                        name,
                        error,
                    }),
                );
            }
        }
    }
    (headers, None)
}

/// Adds headers and keeps the ones that are there.
pub(crate) fn append(into: &mut HeaderMap, more: HeaderMap) {
    let mut name = None;
    for (next, value) in more {
        // A repeated header has a name the first time only.
        name = next.or(name);
        if let Some(name) = &name {
            into.append(name.clone(), value);
        }
    }
}

/// The challenges of an API with these checkers. The one of the scheme that was used comes
/// first and carries the error. An API that needs DPoP has no `Bearer` challenge.
pub(crate) fn challenges(
    challenge: ZitadelChallenge,
    scheme: Option<Scheme>,
    checkers: &[Arc<dyn ZitadelProofChecker>],
) -> Vec<ZitadelChallenge> {
    let Some(checker) = dpop(checkers) else {
        return vec![challenge];
    };
    let algorithms = checker.accepted_algorithms();
    if !allows_bearer(checkers) {
        return vec![challenge.dpop(&algorithms)];
    }
    if scheme == Some(Scheme::DPoP) {
        vec![
            challenge.clone().dpop(&algorithms),
            challenge.without_error(),
        ]
    } else {
        vec![
            challenge.clone(),
            challenge.without_error().dpop(&algorithms),
        ]
    }
}

/// Puts the challenges into the headers, in place of what is there.
pub(crate) fn write(headers: &mut HeaderMap, challenges: &[ZitadelChallenge]) {
    headers.remove(header::WWW_AUTHENTICATE);
    for challenge in challenges {
        headers.append(header::WWW_AUTHENTICATE, challenge.header_value());
    }
}

#[cfg(test)]
#[path = "binding_test.rs"]
mod tests;
