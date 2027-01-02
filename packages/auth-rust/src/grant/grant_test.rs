use super::*;
use crate::credential::{ZitadelPublicCredential, ZitadelSecret, ZitadelSignedCredential};
use crate::jose::ZitadelJwt;
use crate::port::ZitadelHttpClient;
use crate::proof::ZitadelDPoPSender;
use crate::testkit::{ZitadelFixedClock, ec_signer, services};
use std::collections::HashMap;
use std::sync::Mutex;
use std::sync::atomic::{AtomicUsize, Ordering};

pub(crate) fn client(services: &ZitadelServices) -> (ZitadelTokenClient, ZitadelDiscovery) {
    let issuer: ZitadelIssuer = "https://issuer.test".parse().unwrap();
    let discovery = ZitadelDiscovery::new(issuer.clone(), services.clone());
    let client = ZitadelTokenClient::new(
        issuer,
        "app".parse().unwrap(),
        Arc::new(ZitadelPublicCredential),
        discovery.clone(),
        services.clone(),
    );
    (client, discovery)
}

type Form = HashMap<String, String>;

/// A login server whose token and revocation endpoints answer with `answer`.
struct Server(Box<Answer>);

type Answer = dyn Fn(&str, &Form) -> (u16, Value) + Send + Sync;

#[async_trait]
impl ZitadelHttpClient for Server {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let path = request.uri().path().to_owned();
        let (status, body) = if path.starts_with("/.well-known/") {
            let at = |path: &str| format!("https://issuer.test{path}");
            (
                200,
                json!({"issuer": "https://issuer.test", "token_endpoint": at("/token"),
                    "revocation_endpoint": at("/revoke"), "jwks_uri": at("/keys")}),
            )
        } else {
            let form = url::form_urlencoded::parse(request.body())
                .into_owned()
                .collect();
            (self.0)(&path, &form)
        };
        let mut response = http::Response::new(Bytes::from(body.to_string()));
        *response.status_mut() = http::StatusCode::from_u16(status).unwrap();
        Ok(response)
    }
}

fn server(
    answer: impl Fn(&str, &Form) -> (u16, Value) + Send + Sync + 'static,
) -> (ZitadelTokenClient, ZitadelServices) {
    let services = services(Server(Box::new(answer)), ZitadelFixedClock::at(1000));
    (client(&services).0, services)
}

fn sealer() -> ZitadelSealer {
    ZitadelSealer::new(&[ZitadelSecret::new("s".repeat(32))]).unwrap()
}

fn renewer(
    answer: impl Fn(&str, &Form) -> (u16, Value) + Send + Sync + 'static,
) -> ZitadelTokenRenewer {
    let (client, services) = server(answer);
    ZitadelTokenRenewer::new(client, Some(sealer()), services)
}

fn old() -> ZitadelRefreshGrant {
    ZitadelRefreshGrant::new(ZitadelRefreshToken::new("old"))
}

fn scopes() -> Vec<ZitadelScope> {
    vec!["a".parse().unwrap(), "b".parse().unwrap()]
}

mod send {
    use super::*;

    fn service() -> ZitadelTokenClient {
        server(|_, form| {
            let field = |name: &str| form.get(name).map(String::as_str);
            if field("client_id") != Some("app")
                || field("grant_type") != Some("client_credentials")
                || field("scope") != Some("a b")
            {
                return (400, json!({"error": "invalid_request"}));
            }
            (
                200,
                json!({"access_token": "at", "token_type": "bearer", "expires_in": 60,
                    "scope": "a b"}),
            )
        })
        .0
    }

    #[tokio::test]
    async fn sends_the_client_id_the_grant_and_the_scopes() {
        let received = Arc::new(Mutex::new(None));
        let recorded = Arc::clone(&received);
        let (client, _) = server(move |_, form| {
            *recorded.lock().unwrap() = Some(form.clone());
            (
                200,
                json!({"access_token": "at", "token_type": "bearer", "expires_in": 60,
                    "scope": "a b"}),
            )
        });

        let set = client
            .send(&ZitadelServiceGrant::new(scopes(), Vec::new()))
            .await
            .unwrap();

        let form: Form = received.lock().unwrap().take().unwrap();
        assert_eq!(form.get("client_id").map(String::as_str), Some("app"));
        assert_eq!(
            form.get("grant_type").map(String::as_str),
            Some("client_credentials")
        );
        assert_eq!(form.get("scope").map(String::as_str), Some("a b"));
        assert_eq!(set.access_token.reveal(), "at");
        assert_eq!(set.scopes.len(), 2);
    }

    #[tokio::test]
    async fn returns_a_token_set_with_its_expiry() {
        let set = service()
            .send(&ZitadelServiceGrant::new(scopes(), Vec::new()))
            .await
            .unwrap();

        assert_eq!(set.access_token.reveal(), "at");
        assert_eq!(set.expires_at, 1060);
        assert_eq!(set.scopes, scopes());
    }

    #[tokio::test]
    async fn an_answer_without_a_lifetime_does_not_expire() {
        let (client, _) =
            server(|_, _| (200, json!({"access_token": "at", "token_type": "Bearer"})));

        let set = client.send(&ZitadelServiceGrant::default()).await.unwrap();

        assert_eq!(set.expires_at, 0);
    }
}

mod send_refusals {
    use super::*;

    async fn refused(answer: Value) {
        let (client, _) = server(move |_, _| (200, answer.clone()));
        let error = client
            .send(&ZitadelServiceGrant::default())
            .await
            .unwrap_err();
        assert_eq!(error.code().as_str(), "token_invalid");
    }

    #[tokio::test]
    async fn refuses_the_tokens_of_another_type() {
        refused(json!({"access_token": "at", "token_type": "DPoP"})).await;
    }

    #[tokio::test]
    async fn no_token_type() {
        refused(json!({"access_token": "at"})).await;
    }

    #[tokio::test]
    async fn refuses_the_tokens_without_an_access_token() {
        refused(json!({"token_type": "Bearer"})).await;
    }

    #[tokio::test]
    async fn maps_the_answer_200() {
        refused(json!({})).await;
    }

    #[tokio::test]
    async fn maps_the_answer_400() {
        let (client, _) = server(|_, _| {
            (
                400,
                json!({"error": "invalid_client", "error_description": "secret"}),
            )
        });
        let error = client
            .send(&ZitadelServiceGrant::default())
            .await
            .unwrap_err();
        assert_eq!(error.code().as_str(), "server_refused");
    }

    #[tokio::test]
    async fn maps_the_answer_500() {
        let (client, _) = server(|_, _| (500, json!({})));
        let error = client
            .send(&ZitadelServiceGrant::default())
            .await
            .unwrap_err();
        assert_eq!(error.code().as_str(), "server_unavailable");
    }

    #[tokio::test]
    async fn keeps_the_consent_link_and_cause_of_a_consent_required_answer() {
        let (client, _) = server(|_, _| {
            (
                400,
                json!({"error": "consent_required", "consent_url": "https://login.example/consent", "cause": "scope"}),
            )
        });
        let error = client
            .send(&ZitadelServiceGrant::default())
            .await
            .unwrap_err();
        assert!(matches!(
            &error,
            ZitadelAuthError::ServerRefused { consent: Some(consent), .. }
                if consent.0 == "https://login.example/consent" && consent.1.as_deref() == Some("scope")
        ));
    }

    #[tokio::test]
    async fn another_refusal_has_no_consent_link() {
        let (client, _) = server(|_, _| {
            (
                400,
                json!({"error": "invalid_request", "consent_url": "https://login.example/consent"}),
            )
        });
        let error = client
            .send(&ZitadelServiceGrant::default())
            .await
            .unwrap_err();
        assert!(matches!(
            &error,
            ZitadelAuthError::ServerRefused { consent: None, .. }
        ));
    }

    async fn life(expires_in: Option<Value>) -> Option<i64> {
        let (client, services) = server(move |_, _| {
            let mut answer = json!({"access_token": "at", "token_type": "Bearer"});
            if let Some(value) = &expires_in {
                answer["expires_in"] = value.clone();
            }
            (200, answer)
        });
        let set = client.send(&ZitadelServiceGrant::default()).await.unwrap();
        let now = services.unix_now();
        (set.expires_at != 0).then(|| set.expires_at.cast_signed() - now.cast_signed())
    }

    #[tokio::test]
    async fn a_lifetime_is_read_like_a_javascript_number() {
        let cases = [
            (json!(60), Some(60)),
            (json!("60"), Some(60)),
            (json!("0x3c"), Some(60)),
            (json!(["60"]), Some(60)),
            (json!(true), Some(1)),
            (json!(0), Some(0)),
            (json!(false), Some(0)),
            (json!(null), Some(0)),
            (json!(""), Some(0)),
            (json!([]), Some(0)),
            (json!(-60), Some(-60)),
            (json!("soon"), None),
            (json!("Infinity"), None),
            (json!({}), None),
            (json!([1, 2]), None),
            (json!([true]), None),
        ];
        for (value, wanted) in cases {
            let found = life(Some(value.clone())).await;
            assert_eq!(found, wanted, "{value}");
        }
    }

    #[tokio::test]
    async fn an_answer_without_a_lifetime_has_no_known_end() {
        assert_eq!(life(None).await, None);
    }
}

mod revoke {
    use super::*;

    fn revocation() -> ZitadelRevocation {
        let (client, _) = server(|path, form| {
            if path != "/revoke" || form.get("token").map(String::as_str) != Some("rt") {
                return (400, json!({"error": "invalid_request"}));
            }
            (200, json!({}))
        });
        ZitadelRevocation::new(client)
    }

    #[tokio::test]
    async fn a_token_is_revoked() {
        revocation().revoke("rt").await.unwrap();
    }

    #[tokio::test]
    async fn a_token_is_revoked_again() {
        let revocation = revocation();
        revocation.revoke("rt").await.unwrap();

        revocation.revoke("rt").await.unwrap();
    }

    #[tokio::test]
    async fn a_refusal_of_the_server_is_an_error() {
        assert!(revocation().revoke("other").await.is_err());
    }
}

mod renew_once_for_parallel_callers {
    use super::*;

    /// A renewer whose server counts the calls.
    fn counting() -> (ZitadelTokenRenewer, Arc<AtomicUsize>) {
        let calls = Arc::new(AtomicUsize::new(0));
        let counted = Arc::clone(&calls);
        let renewer = renewer(move |_, _| {
            counted.fetch_add(1, Ordering::SeqCst);
            (
                200,
                json!({"access_token": "new", "token_type": "Bearer", "expires_in": 60,
                    "refresh_token": "next"}),
            )
        });
        (renewer, calls)
    }

    #[tokio::test]
    async fn renews_once_for_twenty_parallel_callers() {
        let (renewer, calls) = counting();

        let jobs: Vec<_> = (0..20)
            .map(|_| {
                let renewer = renewer.clone();
                tokio::spawn(async move { renewer.renew(old()).await })
            })
            .collect();
        for job in jobs {
            let set = job.await.unwrap().unwrap();
            assert_eq!(set.access_token.reveal(), "new");
            assert_eq!(set.refresh_token.unwrap().reveal(), "next");
            assert_eq!(set.expires_at, 1060);
        }

        assert_eq!(calls.load(Ordering::SeqCst), 1);
    }

    /// Other libraries read these values from a shared cache.
    #[tokio::test]
    async fn renews_once_for_parallel_calls_and_keeps_the_result_for_late_ones() {
        let (renewer, calls) = counting();

        let (first, second) = tokio::join!(renewer.renew(old()), renewer.renew(old()));
        let first = first.unwrap();
        let second = second.unwrap();
        let late = renewer.renew(old()).await.unwrap();

        assert_eq!(calls.load(Ordering::SeqCst), 1);
        assert_eq!(second.access_token.reveal(), first.access_token.reveal());
        assert_eq!(late.access_token.reveal(), "new");
    }

    #[tokio::test]
    async fn round_trip_the_sealed_form() {
        let (renewer, _) = counting();
        let first = renewer.renew(old()).await.unwrap();

        let read = renewer.renew(old()).await.unwrap();

        assert_eq!(read.access_token.reveal(), first.access_token.reveal());
        assert_eq!(
            read.refresh_token.map(|t| t.reveal().to_owned()),
            first.refresh_token.map(|t| t.reveal().to_owned())
        );
        assert_eq!(read.expires_at, first.expires_at);
    }

    #[tokio::test]
    async fn has_the_form_and_the_key_that_all_libraries_share() {
        let (renewer, _) = counting();
        renewer.renew(old()).await.unwrap();

        let stored = stored(&renewer).await;

        assert_eq!(stored["RefreshToken"], "next");
        assert_eq!(stored["Sets"][""]["AccessToken"], "new");
        assert_eq!(stored["Sets"][""]["ExpiresAt"], "1970-01-01T00:17:40Z");
    }

    #[tokio::test]
    async fn no_expiry_is_cached_as_the_other_libraries_write_it() {
        let renewer = renewer(|_, _| (200, json!({"access_token": "new", "token_type": "Bearer"})));
        renewer.renew(old()).await.unwrap();

        let stored = stored(&renewer).await;

        assert_eq!(stored["Sets"][""]["ExpiresAt"], "0001-01-01T00:00:00Z");
        assert_eq!(renewer.renew(old()).await.unwrap().expires_at, 0);
    }

    #[tokio::test]
    async fn an_answer_without_a_refresh_token_keeps_the_old_one() {
        let renewer = renewer(|_, _| (200, json!({"access_token": "new", "token_type": "Bearer"})));

        let set = renewer.renew(old()).await.unwrap();

        assert_eq!(set.refresh_token.unwrap().reveal(), "old");
    }

    async fn stored(renewer: &ZitadelTokenRenewer) -> Value {
        let key = format!(
            "zitadel:renewal:{}",
            crate::jose::encode(&crate::jose::sha256(b"old"))
        );
        let value = renewer.services.cache.get(&key).await.unwrap().unwrap();
        let plain = sealer()
            .open("renewal", std::str::from_utf8(&value).unwrap())
            .unwrap();
        serde_json::from_slice(&plain).unwrap()
    }
}

mod renew_refused {
    use super::*;

    async fn code(status: u16, error: &'static str) -> ZitadelAuthError {
        let renewer = renewer(move |_, _| (status, json!({"error": error})));
        renewer.renew(old()).await.unwrap_err()
    }

    #[tokio::test]
    async fn treats_invalid_grant_as_a_refused_renewal() {
        let error = code(400, "invalid_grant").await;
        assert_eq!(error.code().as_str(), "renewal_refused");
    }

    #[tokio::test]
    async fn treats_invalid_request_as_a_refused_renewal() {
        let error = code(400, "invalid_request").await;
        assert_eq!(error.code().as_str(), "renewal_refused");
    }

    #[tokio::test]
    async fn is_unavailable_not_refused_when_the_server_is_down() {
        let error = code(503, "").await;
        assert_eq!(error.code().as_str(), "server_unavailable");
        assert!(error.is_temporary());
    }
}

mod parameters {
    use super::*;

    #[tokio::test]
    async fn a_code_grant() {
        let redirect = Url::parse("https://app.test/cb").unwrap();
        let form = ZitadelCodeGrant::new("c", "v", &redirect)
            .parameters()
            .await
            .unwrap();
        assert!(form.contains(&("code_verifier".into(), "v".into())));
        assert!(!form.iter().any(|(name, _)| name == "resource"));
    }

    #[tokio::test]
    async fn a_code_grant_sends_the_code_and_the_redirect() {
        let redirect = Url::parse("https://app.test/cb").unwrap();
        let form = ZitadelCodeGrant::new("c", "v", &redirect)
            .parameters()
            .await
            .unwrap();
        assert!(form.contains(&("code".into(), "c".into())));
        assert!(form.contains(&("redirect_uri".into(), "https://app.test/cb".into())));
    }

    #[tokio::test]
    async fn a_service_grant() {
        let resources = vec!["https://api.test".parse().unwrap()];
        let form = ZitadelServiceGrant::new(scopes(), resources)
            .parameters()
            .await
            .unwrap();
        assert_eq!(
            form,
            pairs(&[
                ("grant_type", "client_credentials"),
                ("scope", "a b"),
                ("resource", "https://api.test"),
            ])
        );
    }

    #[tokio::test]
    async fn write_their_parameters() {
        let redirect = Url::parse("https://app.test/cb").unwrap();
        let code = ZitadelCodeGrant::new("c", "v", &redirect)
            .parameters()
            .await
            .unwrap();
        assert_eq!(
            code,
            pairs(&[
                ("grant_type", "authorization_code"),
                ("code", "c"),
                ("code_verifier", "v"),
                ("redirect_uri", "https://app.test/cb"),
            ])
        );
        let resources = vec!["https://api.test".parse().unwrap()];
        let service = ZitadelServiceGrant::new(Vec::new(), resources)
            .parameters()
            .await
            .unwrap();
        assert_eq!(
            service,
            pairs(&[
                ("grant_type", "client_credentials"),
                ("resource", "https://api.test"),
            ])
        );
        let form = assertion("u").parameters().await.unwrap();
        let grant_type = &form
            .iter()
            .find(|(name, _)| name == "grant_type")
            .unwrap()
            .1;
        assert_eq!(grant_type, "urn:ietf:params:oauth:grant-type:jwt-bearer");
        let signed = &form.iter().find(|(name, _)| name == "assertion").unwrap().1;
        assert!(signed.starts_with("ey"));
    }

    #[tokio::test]
    async fn asks_for_the_given_scopes() {
        let form = old().scopes(scopes()).parameters().await.unwrap();
        assert_eq!(
            form,
            pairs(&[
                ("grant_type", "refresh_token"),
                ("refresh_token", "old"),
                ("scope", "a b"),
            ])
        );
    }

    #[tokio::test]
    async fn needs_a_login_without_a_refresh_token() {
        let empty = ZitadelRefreshGrant::new(ZitadelRefreshToken::new(""));
        let error = empty.parameters().await.unwrap_err();
        assert_eq!(error.code().as_str(), "login_required");
    }

    fn assertion(subject: &str) -> ZitadelAssertionGrant {
        let issuer: ZitadelIssuer = "https://issuer.test".parse().unwrap();
        let server = Server(Box::new(|_, _| (404, json!({}))));
        ZitadelAssertionGrant::new(
            ec_signer(),
            subject,
            issuer,
            Vec::new(),
            services(server, ZitadelFixedClock::at(1000)),
        )
    }

    #[tokio::test]
    async fn signs_the_subject_and_the_audience_into_the_assertion() {
        let form = assertion("u").parameters().await.unwrap();
        let signed = &form.iter().find(|(name, _)| name == "assertion").unwrap().1;
        let token = ZitadelJwt::parse(signed).unwrap();
        assert_eq!(token.unverified_claims().string("sub"), Some("u"));
        assert_eq!(
            token.unverified_claims().strings("aud"),
            ["https://issuer.test"]
        );
    }

    #[tokio::test]
    async fn needs_a_signer_and_a_subject_for_an_assertion() {
        let error = assertion("").parameters().await.unwrap_err();
        assert_eq!(error.code().as_str(), "config_invalid");
    }
}

#[tokio::test]
async fn uses_the_successor_of_a_spent_token_for_another_resource() {
    let seen = Arc::new(Mutex::new(Vec::new()));
    let recorded = Arc::clone(&seen);
    let renewer = renewer(move |_, form| {
        recorded
            .lock()
            .unwrap()
            .push(form.get("refresh_token").cloned().unwrap_or_default());
        (
            200,
            json!({"access_token": "new", "token_type": "Bearer", "expires_in": 60,
                "refresh_token": "next"}),
        )
    });
    let for_a = old().resource("https://a.test".parse().unwrap());
    let for_b = old().resource("https://b.test".parse().unwrap());

    renewer.renew(for_a.clone()).await.unwrap();
    renewer.renew(for_b).await.unwrap();

    assert_eq!(*seen.lock().unwrap(), ["old", "next"]);
    renewer.renew(for_a).await.unwrap();
    assert_eq!(seen.lock().unwrap().len(), 2);
}

#[tokio::test]
async fn renews_each_of_two_apis_once_for_twenty_callers() {
    let state = Arc::new(Mutex::new(("r0".to_owned(), 0)));
    let shared = Arc::clone(&state);
    let renewer = renewer(move |_, form| {
        let mut state = shared.lock().unwrap();
        if form.get("refresh_token") != Some(&state.0) {
            return (400, json!({"error": "invalid_grant"}));
        }
        state.1 += 1;
        state.0 = format!("r{}", state.1);
        (
            200,
            json!({"access_token": form.get("resource"), "token_type": "Bearer",
                "expires_in": 60, "refresh_token": state.0}),
        )
    });

    let jobs: Vec<_> = (0..20)
        .map(|i| {
            let renewer = renewer.clone();
            let resource = ["https://a", "https://b"][i % 2];
            tokio::spawn(async move {
                let grant = ZitadelRefreshGrant::new(ZitadelRefreshToken::new("r0"))
                    .resource(resource.parse().unwrap());
                let set = renewer.renew(grant).await.unwrap();
                assert_eq!(set.access_token.reveal(), resource);
            })
        })
        .collect();
    for job in jobs {
        job.await.unwrap();
    }

    assert_eq!(state.lock().unwrap().1, 2);
}

#[tokio::test]
async fn refresh_vectors() {
    for case in json_refresh()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let status = u16::try_from(case["status"].as_u64().unwrap()).unwrap();
        let body = case["body"].clone();
        let renewer = renewer(move |_, _| (status, body.clone()));
        let code = renewer.renew(old()).await.err().map(|e| e.code().as_str());
        assert_eq!(code, case["error"].as_str(), "{}", case["name"]);
    }
}

/// A token client with DPoP, whose server names these algorithms. It counts the token
/// requests.
fn dpop_client(
    algorithms: &'static [&'static str],
    answer: impl Fn(&str, &ZitadelJwt) -> (u16, Value, Option<&'static str>) + Send + Sync + 'static,
) -> (ZitadelTokenClient, Arc<AtomicUsize>) {
    let calls = Arc::new(AtomicUsize::new(0));
    let server = Bound {
        algorithms,
        calls: calls.clone(),
        answer: Box::new(answer),
    };
    let services = services(server, ZitadelFixedClock::at(1000));
    let sender = ZitadelDPoPSender::new(ec_signer()).unwrap();
    let client = client(&services)
        .0
        .with_credential(Arc::new(ZitadelSignedCredential::new(ec_signer())));
    (client.proof_sender(Arc::new(sender)), calls)
}

type Proven = dyn Fn(&str, &ZitadelJwt) -> (u16, Value, Option<&'static str>) + Send + Sync;

struct Bound {
    algorithms: &'static [&'static str],
    calls: Arc<AtomicUsize>,
    answer: Box<Proven>,
}

#[async_trait]
impl ZitadelHttpClient for Bound {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let path = request.uri().path().to_owned();
        let at = |path: &str| format!("https://issuer.test{path}");
        let mut nonce = None;
        let (status, body) = if path.starts_with("/.well-known/") {
            (
                200,
                json!({"issuer": "https://issuer.test", "token_endpoint": at("/token"),
                    "introspection_endpoint": at("/introspect"),
                    "revocation_endpoint": at("/revoke"), "jwks_uri": at("/keys"),
                    "dpop_signing_alg_values_supported": self.algorithms}),
            )
        } else {
            self.calls.fetch_add(1, Ordering::SeqCst);
            let proof = request.headers()["dpop"].to_str().unwrap();
            let (status, body, next) = (self.answer)(&path, &ZitadelJwt::parse(proof)?);
            nonce = next;
            (status, body)
        };
        let mut response = http::Response::new(Bytes::from(body.to_string()));
        *response.status_mut() = http::StatusCode::from_u16(status).unwrap();
        if let Some(nonce) = nonce {
            let value = http::HeaderValue::from_static(nonce);
            response.headers_mut().insert("dpop-nonce", value);
        }
        Ok(response)
    }
}

#[tokio::test]
async fn sends_a_proof_takes_the_nonce_and_keeps_it_also_with_another_credential() {
    let (client, calls) = dpop_client(&["ES256"], |_, proof| {
        let claims = proof.unverified_claims();
        let good = claims.string("htm") == Some("POST")
            && claims.string("htu") == Some("https://issuer.test/token")
            && claims.get("ath").is_none();
        if !good {
            (400, json!({"error": "invalid_dpop_proof"}), None)
        } else if claims.string("nonce") != Some("n-1") {
            (400, json!({"error": "use_dpop_nonce"}), Some("n-1"))
        } else {
            (
                200,
                json!({"access_token": "at", "token_type": "DPoP"}),
                None,
            )
        }
    });
    for want in [2, 3] {
        let set = client.send(&ZitadelServiceGrant::default()).await.unwrap();
        assert_eq!(set.access_token.reveal(), "at");
        assert_eq!(calls.load(Ordering::SeqCst), want);
    }
    // Another credential keeps the binding.
    let other = client
        .clone()
        .with_credential(Arc::new(ZitadelPublicCredential));
    other.send(&ZitadelServiceGrant::default()).await.unwrap();
}

#[derive(Clone, Copy, Debug)]
enum TokenCall {
    Introspect,
    Revoke,
}

const TOKEN_CALLS: [TokenCall; 2] = [TokenCall::Introspect, TokenCall::Revoke];

impl TokenCall {
    fn path(self) -> &'static str {
        match self {
            Self::Introspect => "introspect",
            Self::Revoke => "revoke",
        }
    }

    async fn run(self, client: &ZitadelTokenClient) -> Result<()> {
        match self {
            Self::Introspect => client.introspect("at").await.map(drop),
            Self::Revoke => client.revoke("at").await,
        }
    }
}

mod a_dpop_introspection_and_revocation {
    use super::*;

    type Seen = Arc<Mutex<Vec<(Option<String>, Option<String>)>>>;

    /// Records the proof and the client assertion of each request.
    struct Recorder {
        seen: Seen,
        answer: Box<Recorded>,
    }

    type Recorded = dyn Fn(usize, Option<&str>) -> (u16, Value, Option<String>) + Send + Sync;

    #[async_trait]
    impl ZitadelHttpClient for Recorder {
        async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
            let at = |path: &str| format!("https://issuer.test{path}");
            let (status, body, nonce) = if request.uri().path().starts_with("/.well-known/") {
                let metadata = json!({"issuer": "https://issuer.test",
                    "token_endpoint": at("/token"), "introspection_endpoint": at("/introspect"),
                    "revocation_endpoint": at("/revoke"), "jwks_uri": at("/keys")});
                (200, metadata, None)
            } else {
                let proof = request
                    .headers()
                    .get("dpop")
                    .map(|value| value.to_str().unwrap().to_owned());
                let assertion = url::form_urlencoded::parse(request.body())
                    .find(|(name, _)| name == "client_assertion")
                    .map(|(_, value)| value.into_owned());
                let mut seen = self.seen.lock().unwrap();
                seen.push((proof.clone(), assertion));
                (self.answer)(seen.len(), proof.as_deref())
            };
            let mut response = http::Response::new(Bytes::from(body.to_string()));
            *response.status_mut() = http::StatusCode::from_u16(status).unwrap();
            if let Some(nonce) = nonce {
                let value = http::HeaderValue::from_str(&nonce).unwrap();
                response.headers_mut().insert("dpop-nonce", value);
            }
            Ok(response)
        }
    }

    fn recording(
        bound: bool,
        answer: impl Fn(usize, Option<&str>) -> (u16, Value, Option<String>) + Send + Sync + 'static,
    ) -> (ZitadelTokenClient, Seen) {
        let seen = Seen::default();
        let server = Recorder {
            seen: seen.clone(),
            answer: Box::new(answer),
        };
        let services = services(server, ZitadelFixedClock::at(1000));
        let mut client = client(&services)
            .0
            .with_credential(Arc::new(ZitadelSignedCredential::new(ec_signer())));
        if bound {
            let sender = ZitadelDPoPSender::new(ec_signer()).unwrap();
            client = client.proof_sender(Arc::new(sender));
        }
        (client, seen)
    }

    fn active(_: usize, _: Option<&str>) -> (u16, Value, Option<String>) {
        (200, json!({"active": true}), None)
    }

    fn claim(proof: Option<&str>, name: &str) -> Option<String> {
        let token = ZitadelJwt::parse(proof?).unwrap();
        token.unverified_claims().string(name).map(str::to_owned)
    }

    #[tokio::test]
    async fn sends_a_proof_on_each_path() {
        for call in TOKEN_CALLS {
            let (client, seen) = recording(true, active);

            call.run(&client).await.unwrap();

            let seen = seen.lock().unwrap();
            assert_eq!(seen.len(), 1, "{call:?}");
            let proof = seen[0].0.as_deref();
            let target = format!("https://issuer.test/{}", call.path());
            assert_eq!(claim(proof, "htm").as_deref(), Some("POST"), "{call:?}");
            assert_eq!(claim(proof, "htu"), Some(target), "{call:?}");
            assert_eq!(claim(proof, "ath"), None, "{call:?}");
            assert_eq!(claim(proof, "nonce"), None, "{call:?}");
        }
    }

    #[tokio::test]
    async fn tries_on_each_path_once_more_with_the_nonce_and_a_fresh_client_assertion() {
        for call in TOKEN_CALLS {
            let (client, seen) = recording(true, |_, proof| {
                if claim(proof, "nonce").as_deref() == Some("n-1") {
                    (200, json!({"active": true}), None)
                } else {
                    let error = json!({"error": "use_dpop_nonce"});
                    (400, error, Some("n-1".to_owned()))
                }
            });

            call.run(&client).await.unwrap();

            {
                let seen = seen.lock().unwrap();
                assert_eq!(seen.len(), 2, "{call:?}");
                let nonce = claim(seen[1].0.as_deref(), "nonce");
                assert_eq!(nonce.as_deref(), Some("n-1"), "{call:?}");
                assert_ne!(seen[0].1, seen[1].1, "{call:?}");
            }
            call.run(&client).await.unwrap();
            assert_eq!(seen.lock().unwrap().len(), 3, "{call:?}");
        }
    }

    #[tokio::test]
    async fn tries_on_each_path_only_once_more() {
        for call in TOKEN_CALLS {
            let (client, seen) = recording(true, |number, _| {
                let error = json!({"error": "use_dpop_nonce"});
                (400, error, Some(format!("n-{number}")))
            });

            let error = call.run(&client).await.unwrap_err();

            assert!(
                matches!(&error, ZitadelAuthError::ServerRefused { server_error, .. }
                    if server_error.as_deref() == Some("use_dpop_nonce")),
                "{call:?}"
            );
            assert_eq!(seen.lock().unwrap().len(), 2, "{call:?}");
        }
    }

    #[tokio::test]
    async fn asks_on_each_path_a_server_that_lists_no_algorithm() {
        for call in TOKEN_CALLS {
            let (client, seen) = recording(true, active);

            call.run(&client).await.unwrap();

            let seen = seen.lock().unwrap();
            assert_eq!(seen.len(), 1, "{call:?}");
            assert!(seen[0].0.is_some(), "{call:?}");
        }
    }

    #[tokio::test]
    async fn sends_no_proof_on_each_path_without_dpop() {
        for call in TOKEN_CALLS {
            let (client, seen) = recording(false, active);

            call.run(&client).await.unwrap();

            let seen = seen.lock().unwrap();
            assert_eq!(seen.len(), 1, "{call:?}");
            assert_eq!(seen[0].0, None, "{call:?}");
        }
    }
}

fn bearer_answer(_: &str, _: &ZitadelJwt) -> (u16, Value, Option<&'static str>) {
    (
        200,
        json!({"access_token": "at", "token_type": "Bearer"}),
        None,
    )
}

#[tokio::test]
async fn refuses_a_bearer_answer() {
    let (client, _) = dpop_client(&["ES256"], bearer_answer);
    let error = client
        .send(&ZitadelServiceGrant::default())
        .await
        .unwrap_err();
    assert_eq!(error.code().as_str(), "proof_invalid");
}

#[tokio::test]
async fn asks_no_server_that_lists_algorithms() {
    for algorithms in [&[] as &[&str], &["EdDSA"]] {
        let (client, calls) = dpop_client(algorithms, bearer_answer);
        let error = client
            .send(&ZitadelServiceGrant::default())
            .await
            .unwrap_err();
        assert_eq!(error.code().as_str(), "server_refused", "{algorithms:?}");
        assert_eq!(calls.load(Ordering::SeqCst), 0);
    }
}

#[tokio::test]
async fn tries_a_server_that_keeps_asking_for_a_nonce_only_once_more() {
    let (client, calls) = dpop_client(&["ES256"], |_, _| {
        (400, json!({"error": "use_dpop_nonce"}), Some("n"))
    });
    let error = client
        .send(&ZitadelServiceGrant::default())
        .await
        .unwrap_err();
    assert_eq!(error.code().as_str(), "server_refused");
    assert!(matches!(
        &error,
        ZitadelAuthError::ServerRefused { server_error, .. }
            if server_error.as_deref() == Some("use_dpop_nonce")
    ));
    assert_eq!(calls.load(Ordering::SeqCst), 2);
}

fn json_refresh() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("renewed"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "access_token": serde_json::Value::from("new"), "token_type": serde_json::Value::from("Bearer"), "expires_in": serde_json::Value::from(3600), "refresh_token": serde_json::Value::from("r2") }), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("invalid grant"), "status": serde_json::Value::from(400), "body": serde_json::json!({ "error": serde_json::Value::from("invalid_grant") }), "error": serde_json::Value::from("renewal_refused") }), serde_json::json!({ "name": serde_json::Value::from("invalid request"), "status": serde_json::Value::from(400), "body": serde_json::json!({ "error": serde_json::Value::from("invalid_request") }), "error": serde_json::Value::from("renewal_refused") }), serde_json::json!({ "name": serde_json::Value::from("invalid client"), "status": serde_json::Value::from(401), "body": serde_json::json!({ "error": serde_json::Value::from("invalid_client") }), "error": serde_json::Value::from("server_refused") }), serde_json::json!({ "name": serde_json::Value::from("server error"), "status": serde_json::Value::from(500), "body": serde_json::json!({}), "error": serde_json::Value::from("server_unavailable") }), serde_json::json!({ "name": serde_json::Value::from("too many requests"), "status": serde_json::Value::from(429), "body": serde_json::json!({}), "error": serde_json::Value::from("server_unavailable") })]) })
}

mod without_a_client_id {
    use super::*;

    #[tokio::test]
    async fn a_grant_names_the_client_id() {
        let issuer: ZitadelIssuer = "https://issuer.test".parse().unwrap();
        let services = services(
            Server(Box::new(|_, _| (200, json!({})))),
            ZitadelFixedClock::at(1000),
        );
        let client = ZitadelTokenClient::new(
            issuer.clone(),
            ZitadelClientId::new(""),
            Arc::new(ZitadelPublicCredential),
            ZitadelDiscovery::new(issuer, services.clone()),
            services,
        );
        let code = match client.send(&old()).await {
            Ok(_) => "ok",
            Err(error) => error.code().as_str(),
        };
        assert_eq!(code, "config_invalid");
    }
}
