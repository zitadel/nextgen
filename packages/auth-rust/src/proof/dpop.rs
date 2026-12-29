use super::replay::ZitadelReplayGuard;
use super::signature::{ZitadelProofChecker, ZitadelProofSender, without_default_port};
use crate::credential::{ZitadelAccessToken, ZitadelSealer};
use crate::failure::Invalid as _;
use crate::failure::{Result, ZitadelAuthError, ZitadelChallenge};
use crate::jose::{
    ZitadelAlgorithm, ZitadelClaims, ZitadelJwt, ZitadelPublicKey, ZitadelSigner,
    ZitadelStandardAlgorithms, ZitadelThumbprint, encode, sha256,
};
use crate::port::{
    ZitadelClock, ZitadelQuota, ZitadelRandom, ZitadelSystemClock, ZitadelSystemRandom,
};
use async_trait::async_trait;
use bytes::Bytes;
use http::request::Parts;
use http::{HeaderMap, HeaderValue, StatusCode, header};
use serde_json::{Value, json};
use std::fmt::Write as _;
use std::sync::Arc;
use std::time::{Duration, SystemTime, UNIX_EPOCH};

pub(crate) const PROOF_HEADER: &str = "dpop";
pub(crate) const NONCE_HEADER: &str = "dpop-nonce";
const PROOF_TYPE: &str = "dpop+jwt";
/// The most that the MCP DPoP profile allows.
const MAX_WINDOW: Duration = Duration::from_mins(5);
/// A proof with an RSA key of 4096 bits fits.
const MAX_PROOF: usize = 4 * 1024;
const DEFAULT_PROOFS_PER_USER: usize = 5000;
const NONCE_PURPOSE: &str = "dpop-nonce";

// The error names of RFC 9449.
const INVALID_PROOF: &str = "invalid_dpop_proof";
const INVALID_TOKEN: &str = "invalid_token";
pub(crate) const USE_NONCE: &str = "use_dpop_nonce";

/// Signs a DPoP proof for each request (RFC 9449).
#[derive(Clone)]
pub struct ZitadelDPoPSender {
    signer: Arc<dyn ZitadelSigner>,
    jwk: Value,
    thumbprint: ZitadelThumbprint,
    clock: Arc<dyn ZitadelClock>,
}

impl std::fmt::Debug for ZitadelDPoPSender {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("ZitadelDPoPSender")
            .field("thumbprint", &self.thumbprint)
            .finish_non_exhaustive()
    }
}

impl ZitadelDPoPSender {
    /// Binds tokens to the key of this signer.
    ///
    /// # Errors
    /// `config_invalid` when the key does not sign with `ES256` or `EdDSA`.
    pub fn new(signer: impl ZitadelSigner + 'static) -> Result<Self> {
        let public = signer.public_key();
        if !matches!(public.algorithm(), "ES256" | "EdDSA") {
            return Err(ZitadelAuthError::config_invalid("dpop"));
        }
        Ok(Self {
            jwk: public.required_members(),
            thumbprint: public.thumbprint(),
            signer: Arc::new(signer),
            clock: Arc::new(ZitadelSystemClock),
        })
    }

    /// Another clock.
    #[must_use]
    pub fn clock(mut self, clock: Arc<dyn ZitadelClock>) -> Self {
        self.clock = clock;
        self
    }

    /// The fingerprint of the key, which bound tokens carry as `cnf.jkt`.
    pub fn thumbprint(&self) -> ZitadelThumbprint {
        self.thumbprint.clone()
    }

    /// The signature algorithm of the proofs.
    pub fn algorithm(&self) -> &str {
        self.signer.public_key().algorithm()
    }
}

#[async_trait]
impl ZitadelProofSender for ZitadelDPoPSender {
    /// Returns the request with a `DPoP` header, and with a token also the `Authorization`
    /// header of the `DPoP` scheme. Token, introspection and revocation requests pass no
    /// token.
    async fn prove(
        &self,
        mut request: http::Request<Bytes>,
        token: Option<&ZitadelAccessToken>,
        nonce: Option<&str>,
    ) -> Result<http::Request<Bytes>> {
        let mut jti = [0_u8; 16];
        ZitadelSystemRandom.fill(&mut jti)?;
        let uri = request.uri();
        let host = request
            .headers()
            .get(header::HOST)
            .and_then(|h| h.to_str().ok())
            .or_else(|| uri.authority().map(http::uri::Authority::as_str));
        let htu = canonical_target(
            uri.scheme_str().unwrap_or_default(),
            host.unwrap_or_default(),
            uri.path(),
        );
        let iat = self
            .clock
            .now()
            .duration_since(UNIX_EPOCH)
            .map_or(0, |d| d.as_secs());
        let mut claims = json!({
            "htm": request.method().as_str(),
            "htu": htu,
            "iat": iat,
            "jti": encode(&jti),
        });
        if let Some(nonce) = nonce.filter(|n| !n.is_empty()) {
            claims["nonce"] = json!(nonce);
        }
        if let Some(token) = token {
            claims["ath"] = json!(token_hash(token.reveal()));
        }
        let head = json!({"typ": PROOF_TYPE, "jwk": self.jwk});
        let proof = ZitadelJwt::sign(self.signer.as_ref(), head, &claims).await?;
        let headers = request.headers_mut();
        headers.insert(
            PROOF_HEADER,
            HeaderValue::try_from(proof).invalid("header")?,
        );
        if let Some(token) = token {
            let mut value =
                HeaderValue::try_from(format!("DPoP {}", token.reveal())).invalid("header")?;
            value.set_sensitive(true);
            headers.insert(header::AUTHORIZATION, value);
        }
        Ok(request)
    }

    fn dpop(&self) -> Option<&ZitadelDPoPSender> {
        Some(self)
    }
}

fn token_hash(token: &str) -> String {
    encode(&sha256(token.as_bytes()))
}

/// One segment of a path with one way to escape it. A segment with a broken escape
/// stays as it is.
fn canonical_segment(segment: &str) -> String {
    let hex = |b: u8| char::from(b).to_digit(16);
    let mut bytes = segment.bytes();
    let mut out = String::new();
    while let Some(byte) = bytes.next() {
        let byte = if byte == b'%' {
            let pair = bytes.next().and_then(hex).zip(bytes.next().and_then(hex));
            let Some(value) = pair.and_then(|(high, low)| u8::try_from(high * 16 + low).ok())
            else {
                return segment.to_owned();
            };
            value
        } else {
            byte
        };
        if byte.is_ascii_alphanumeric() || b"-_.~$&+:=@".contains(&byte) {
            out.push(char::from(byte));
        } else {
            let _ = write!(out, "%{byte:02X}");
        }
    }
    out
}

/// The path without `.` and `..` segments, also escaped ones (RFC 3986 section 6.2.2.3).
fn without_dot_segments(path: &str) -> String {
    let mut kept: Vec<&str> = Vec::new();
    let mut segments = path.strip_prefix('/').unwrap_or(path).split('/').peekable();
    while let Some(segment) = segments.next() {
        let dots = segment.to_ascii_lowercase().replace("%2e", ".");
        match dots.as_str() {
            "." | ".." => {
                if dots == ".." {
                    kept.pop();
                }
                if segments.peek().is_none() {
                    kept.push("");
                }
            }
            _ => kept.push(segment),
        }
    }
    format!("/{}", kept.join("/"))
}

/// An address in the one form in which two addresses of one resource are equal
/// (RFC 3986 sections 6.2.2 and 6.2.3): scheme and host in lower case, no default port,
/// `/` for an empty path, and one way to escape each segment, so that an escaped slash
/// stays apart from a slash.
fn canonical_target(scheme: &str, host: &str, path: &str) -> String {
    let scheme = scheme.to_ascii_lowercase();
    let mut host = host.to_ascii_lowercase();
    let port = match scheme.as_str() {
        "https" => ":443",
        "http" => ":80",
        _ => "",
    };
    if !port.is_empty() && host.ends_with(port) {
        host.truncate(host.len() - port.len());
    }
    let path = without_dot_segments(path)
        .split('/')
        .map(canonical_segment)
        .collect::<Vec<_>>()
        .join("/");
    format!("{scheme}://{host}{path}")
}

/// The canonical form of an `htu`. Query and fragment go (RFC 9449 section 4.3).
fn canonical_htu(htu: &str) -> Option<String> {
    let (scheme, rest) = htu.split_once("://")?;
    let rest = rest.split(['?', '#']).next().unwrap_or_default();
    let (host, path) = rest.split_at(rest.find('/').unwrap_or(rest.len()));
    if host.contains('@') {
        return None;
    }
    Some(canonical_target(scheme, host, path))
}

/// Why a proof did not pass.
pub(crate) struct Refused {
    pub(crate) error: ZitadelAuthError,
    /// The `error` of the challenge.
    pub(crate) name: &'static str,
    /// Headers of the answer, such as a new nonce.
    pub(crate) headers: HeaderMap,
}

impl From<ZitadelAuthError> for Box<Refused> {
    fn from(error: ZitadelAuthError) -> Self {
        Box::new(Refused {
            error,
            name: INVALID_TOKEN,
            headers: HeaderMap::new(),
        })
    }
}

fn refused(name: &'static str) -> Box<Refused> {
    let mut refused: Box<Refused> = ZitadelAuthError::ProofInvalid.into();
    refused.name = name;
    refused
}

/// The owner of a proof: one user and client, as compact JSON. A token without `sub` counts
/// against its key, so that such tokens do not share one limit.
fn proof_owner(claims: &ZitadelClaims, thumbprint: &str) -> String {
    let user = claims
        .get("sub")
        .and_then(Value::as_str)
        .filter(|sub| !sub.is_empty())
        .map_or(("jkt", thumbprint), |sub| ("sub", sub));
    let client = claims.get("client_id").and_then(Value::as_str);
    let issuer = claims.get("iss").and_then(Value::as_str);
    json!([user.0, issuer, user.1, client]).to_string()
}

/// The `jwk` header, which must be a public key only.
fn public_key(jwk: Option<&Value>) -> Option<ZitadelPublicKey> {
    let members = jwk?.as_object()?;
    let private = ["d", "p", "q", "dp", "dq", "qi", "oth", "k"];
    if private.iter().any(|name| members.contains_key(*name)) {
        return None;
    }
    // The algorithm of a proof is in its header, so an `alg` of the key is not read.
    let mut members = members.clone();
    members.remove("alg");
    ZitadelPublicKey::from_jwk(&Value::Object(members)).ok()
}

fn seconds(time: SystemTime) -> f64 {
    time.duration_since(UNIX_EPOCH)
        .map_or(0.0, |d| d.as_secs_f64())
}

/// Checks DPoP proofs (RFC 9449 section 4.3).
///
/// The request that it gets must have the public address of the API, which the guards of
/// this library set. A server that asks for a nonce sends it in the answer of a guard of
/// this library. [`check`](ZitadelProofChecker::check) cannot return it with its error.
#[derive(Clone)]
pub struct ZitadelDPoPChecker {
    replay: ZitadelReplayGuard,
    clock: Arc<dyn ZitadelClock>,
    accepted: Vec<Arc<dyn ZitadelAlgorithm>>,
    window: Duration,
    nonce: Option<ZitadelSealer>,
    allow_bearer: bool,
    max_proofs_per_user: usize,
}

impl std::fmt::Debug for ZitadelDPoPChecker {
    fn fmt(&self, f: &mut std::fmt::Formatter<'_>) -> std::fmt::Result {
        f.debug_struct("ZitadelDPoPChecker")
            .field("algorithms", &self.accepted_algorithms())
            .field("window", &self.window)
            .field("allow_bearer", &self.allow_bearer)
            .field("max_proofs_per_user", &self.max_proofs_per_user)
            .finish_non_exhaustive()
    }
}

impl ZitadelDPoPChecker {
    /// Needs a replay guard, which several servers must share, and the clock.
    pub fn new(replay: ZitadelReplayGuard, clock: Arc<dyn ZitadelClock>) -> Self {
        Self {
            replay,
            clock,
            accepted: ZitadelStandardAlgorithms::all(),
            window: MAX_WINDOW,
            nonce: None,
            allow_bearer: false,
            max_proofs_per_user: DEFAULT_PROOFS_PER_USER,
        }
    }

    /// The accepted algorithms of proofs, instead of `RS256`, `PS256`, `ES256`, `ES384`
    /// and `EdDSA`.
    ///
    /// # Errors
    /// `config_invalid` for an empty list, or a name outside the default list.
    pub fn algorithms<'a>(mut self, names: impl IntoIterator<Item = &'a str>) -> Result<Self> {
        let invalid = || ZitadelAuthError::config_invalid("algorithms");
        let all = ZitadelStandardAlgorithms::all();
        self.accepted = names
            .into_iter()
            .map(|name| {
                all.iter()
                    .find(|a| a.name() == name)
                    .cloned()
                    .ok_or_else(invalid)
            })
            .collect::<Result<_>>()?;
        if self.accepted.is_empty() {
            return Err(invalid());
        }
        Ok(self)
    }

    /// How far `iat` can be from now. The default, and the most, is five minutes.
    ///
    /// # Errors
    /// `config_invalid` for zero or more than five minutes.
    pub fn window(mut self, window: Duration) -> Result<Self> {
        if window.is_zero() || window > MAX_WINDOW {
            return Err(ZitadelAuthError::config_invalid("window"));
        }
        self.window = window;
        Ok(self)
    }

    /// Needs a nonce of this server in each proof. The sealer makes it, so servers need no
    /// shared state for it.
    #[must_use]
    pub fn nonce(mut self, sealer: ZitadelSealer) -> Self {
        self.nonce = Some(sealer);
        self
    }

    /// Also accepts tokens that are bound to no key, sent with `Bearer`. A bound token is
    /// never accepted with `Bearer`.
    #[must_use]
    pub fn allow_bearer(mut self) -> Self {
        self.allow_bearer = true;
        self
    }

    /// The most unexpired proofs that one user and client can hold, by the `sub` and
    /// `client_id` of the token. A token without `sub` counts against its key. The default
    /// is 5000.
    ///
    /// # Errors
    /// `config_invalid` for zero.
    pub fn max_proofs_per_user(mut self, limit: usize) -> Result<Self> {
        if limit == 0 {
            return Err(ZitadelAuthError::config_invalid("maxProofsPerUser"));
        }
        self.max_proofs_per_user = limit;
        Ok(self)
    }

    /// The most unexpired proofs that one user and client can hold.
    pub fn proofs_per_user(&self) -> usize {
        self.max_proofs_per_user
    }

    pub(crate) fn allows_bearer(&self) -> bool {
        self.allow_bearer
    }

    pub(crate) fn accepted_algorithms(&self) -> Vec<&'static str> {
        self.accepted.iter().map(|a| a.name()).collect()
    }

    /// The check, with the name of the refusal and the headers of the answer.
    pub(crate) async fn examine(
        &self,
        request: &http::request::Parts,
        claims: &ZitadelClaims,
    ) -> std::result::Result<HeaderMap, Box<Refused>> {
        let bad = || refused(INVALID_PROOF);
        let mut proofs = request.headers.get_all(PROOF_HEADER).iter();
        let proof = proofs
            .next()
            .filter(|p| proofs.next().is_none() && p.len() <= MAX_PROOF)
            .and_then(|p| p.to_str().ok())
            .ok_or_else(bad)?;
        let mut values = request.headers.get_all(header::AUTHORIZATION).iter();
        let authorization = values
            .next()
            .filter(|_| values.next().is_none())
            .and_then(|v| v.to_str().ok())
            .ok_or_else(bad)?;
        let (scheme, token) = authorization.split_once(' ').unwrap_or((authorization, ""));
        let token = token.trim();
        if !scheme.eq_ignore_ascii_case("DPoP") || token.is_empty() {
            return Err(refused(INVALID_TOKEN));
        }

        // The key that the proof carries, and the signature made with it.
        let parsed = ZitadelJwt::parse(proof).map_err(|_| bad())?;
        if parsed.header("typ") != Some(PROOF_TYPE) {
            return Err(bad());
        }
        let key = public_key(parsed.header_value("jwk"))
            .ok_or_else(bad)?
            .for_algorithm(parsed.header("alg"));
        let signed = parsed.verify(&key, &self.accepted).map_err(|_| bad())?;

        // The request that it was made for.
        let uri = &request.uri;
        let target = uri.authority().map(|authority| {
            canonical_target(
                uri.scheme_str().unwrap_or_default(),
                authority.as_str(),
                uri.path(),
            )
        });
        if signed.string("htm") != Some(request.method.as_str())
            || target.is_none()
            || signed.string("htu").and_then(canonical_htu) != target
        {
            return Err(bad());
        }

        // Its time and its ID.
        let now = self.clock.now();
        let iat = signed.get("iat").and_then(Value::as_f64).ok_or_else(bad)?;
        let age = seconds(now) - iat;
        if age.abs() > self.window.as_secs_f64() {
            return Err(bad());
        }
        let id = signed
            .string("jti")
            .filter(|id| !id.is_empty())
            .ok_or_else(bad)?;
        if signed.string("ath") != Some(token_hash(token).as_str()) {
            return Err(bad());
        }

        // The binding of the token.
        let thumbprint = key.thumbprint();
        let bound = claims
            .get("cnf")
            .and_then(|c| c.get("jkt"))
            .and_then(Value::as_str);
        if bound != Some(thumbprint.as_str()) {
            return Err(refused(INVALID_TOKEN));
        }

        let headers = self.check_nonce(signed.string("nonce"), now)?;

        // Last, so that only a proof that holds is used up. The entry must outlive the last
        // moment at which the proof is fresh.
        let life = Duration::from_secs_f64((self.window.as_secs_f64() - age).max(0.0) + 1.0);
        let once = format!("{}.{id}", thumbprint.as_str());
        let quota = ZitadelQuota {
            owner: proof_owner(claims, thumbprint.as_str()),
            limit: self.max_proofs_per_user,
        };
        match self
            .replay
            .first_use_within("dpop", &once, life, Some(&quota))
            .await
        {
            Ok(()) => Ok(headers),
            Err(error @ ZitadelAuthError::ProofRepeated) => Err(Box::new(Refused {
                error,
                name: INVALID_PROOF,
                headers: HeaderMap::new(),
            })),
            Err(error) => Err(error.into()),
        }
    }

    /// The header with a new nonce when the client needs one.
    fn check_nonce(
        &self,
        nonce: Option<&str>,
        now: SystemTime,
    ) -> std::result::Result<HeaderMap, Box<Refused>> {
        let mut headers = HeaderMap::new();
        let Some(sealer) = &self.nonce else {
            return Ok(headers);
        };
        let now = now.duration_since(UNIX_EPOCH).unwrap_or_default();
        let age = nonce
            .and_then(|n| sealer.open(NONCE_PURPOSE, n).ok())
            .and_then(|raw| std::str::from_utf8(&raw).ok()?.parse::<u64>().ok())
            .map(|at| (now.as_secs_f64(), at))
            .map(|(now, at)| {
                #[allow(clippy::cast_precision_loss)]
                let at = at as f64;
                now - at
            });
        let window = self.window.as_secs_f64();
        let valid = age.is_some_and(|age| age.abs() <= window);
        if valid && age.is_some_and(|age| age <= window / 2.0) {
            return Ok(headers);
        }
        let fresh = sealer.seal(NONCE_PURPOSE, now.as_secs().to_string().as_bytes())?;
        headers.insert(
            NONCE_HEADER,
            HeaderValue::try_from(fresh).invalid("header")?,
        );
        if valid {
            Ok(headers)
        } else {
            let mut refused = refused(USE_NONCE);
            refused.headers = headers;
            Err(refused)
        }
    }
}

#[async_trait]
impl ZitadelProofChecker for ZitadelDPoPChecker {
    async fn check(
        &self,
        request: &http::request::Parts,
        _body: &Bytes,
        claims: &ZitadelClaims,
    ) -> Result<HeaderMap> {
        self.examine(request, claims).await.map_err(|r| r.error)
    }

    fn binds_key(&self, _claims: &ZitadelClaims) -> bool {
        true
    }

    fn dpop(&self) -> Option<&ZitadelDPoPChecker> {
        Some(self)
    }
}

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
            value
                .as_bytes()
                .split(|byte| *byte == b',')
                .any(|one| scheme_of(one).is_some())
        })
}

/// The Bearer or DPoP scheme that starts one part of an `Authorization` value, if it names one.
fn scheme_of(part: &[u8]) -> Option<Scheme> {
    let name = part
        .split(u8::is_ascii_whitespace)
        .find(|word| !word.is_empty())
        .unwrap_or_default();
    if name.eq_ignore_ascii_case(b"bearer") {
        Some(Scheme::Bearer)
    } else if name.eq_ignore_ascii_case(b"dpop") {
        Some(Scheme::DPoP)
    } else {
        None
    }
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
    if value
        .split(',')
        .skip(1)
        .any(|one| scheme_of(one.as_bytes()).is_some())
    {
        return Err(unreadable(Scheme::Bearer, "two tokens"));
    }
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
#[cfg(feature = "tokio")]
#[path = "dpop_test.rs"]
mod tests;
