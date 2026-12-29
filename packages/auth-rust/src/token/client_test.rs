use super::*;
use crate::credential::ZitadelAccessToken;
use crate::jose::ZitadelJwt;
use crate::proof::ZitadelDPoPSender;
use crate::testkit::ec_signer;
use std::sync::Mutex;

struct Static;

#[async_trait]
impl ZitadelTokenSource for Static {
    async fn token(&self) -> Result<ZitadelAccessToken> {
        Ok(ZitadelAccessToken::new("at"))
    }
}

/// Records where each request goes and its `Authorization` header. `/away` redirects.
#[derive(Clone, Default)]
struct Seen(Arc<Mutex<Vec<(String, String)>>>);

#[async_trait]
impl ZitadelHttpClient for Seen {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let authorization = request
            .headers()
            .get(http::header::AUTHORIZATION)
            .map_or_else(String::new, |v| v.to_str().unwrap().to_owned());
        self.0
            .lock()
            .unwrap()
            .push((request.uri().to_string(), authorization));
        let mut response = http::Response::new(Bytes::new());
        if request.uri().path() == "/away" {
            *response.status_mut() = http::StatusCode::FOUND;
            response.headers_mut().insert(
                http::header::LOCATION,
                http::HeaderValue::from_static("https://other.test/"),
            );
        }
        Ok(response)
    }
}

mod client_sends_the_token_to_one_origin_only {
    use super::*;

    /// The `Authorization` of a request to this address.
    async fn sent(url: &str) -> String {
        let seen = Seen::default();
        let api = "https://api.test/orders".parse().unwrap();
        let client = ZitadelAuthorizedClient::new(seen.clone(), Static, &api).unwrap();
        let request = http::Request::get(url).body(Bytes::new()).unwrap();
        client.send(request).await.unwrap();
        let requests = seen.0.lock().unwrap();
        requests[0].1.clone()
    }

    #[tokio::test]
    async fn the_origin_of_the_api_gets_the_token() {
        assert_eq!(sent("https://api.test/").await, "Bearer at");
    }

    #[tokio::test]
    async fn adds_the_token_and_refuses_redirects() {
        let seen = Seen::default();
        let api = "https://api.test/orders".parse().unwrap();
        let client = ZitadelAuthorizedClient::new(seen.clone(), Static, &api).unwrap();
        let request = http::Request::get("https://api.test/away")
            .body(Bytes::new())
            .unwrap();

        let status = client.send(request).await.unwrap().status();

        assert_eq!(status, http::StatusCode::FOUND);
        let requests = seen.0.lock().unwrap().clone();
        assert_eq!(
            requests,
            [("https://api.test/away".to_owned(), "Bearer at".to_owned())]
        );
    }

    #[tokio::test]
    async fn never_sends_the_token_to_another_origin() {
        assert_eq!(sent("https://other.test/").await, "");
    }

    #[tokio::test]
    async fn another_scheme_gets_no_token() {
        assert_eq!(sent("http://api.test/").await, "");
    }

    #[tokio::test]
    async fn applies_a_proof() {
        let seen = Seen::default();
        let api = "https://api.test/orders".parse().unwrap();
        let proof = ZitadelDPoPSender::new(ec_signer()).unwrap();
        let client = ZitadelAuthorizedClient::new(seen.clone(), Static, &api)
            .unwrap()
            .proof(proof);
        let request = http::Request::get("https://api.test/")
            .body(Bytes::new())
            .unwrap();
        client.send(request).await.unwrap();
        let requests = seen.0.lock().unwrap();
        assert_eq!(requests[0].1, "DPoP at");
    }

    #[test]
    fn a_plain_address_of_another_computer_is_refused() {
        let api = "http://api.example.com".parse::<ZitadelResourceUrl>();
        assert!(api.is_err());
    }
}

/// A source whose token is bound to the key of the sender.
struct Proven(ZitadelDPoPSender);

#[async_trait]
impl ZitadelTokenSource for Proven {
    async fn token(&self) -> Result<ZitadelAccessToken> {
        Ok(ZitadelAccessToken::new("at"))
    }

    fn dpop(&self) -> Option<ZitadelDPoPSender> {
        Some(self.0.clone())
    }
}

/// An API that asks for its nonce, and records the ID of each proof.
#[derive(Clone, Default)]
struct Nonces(Arc<Mutex<Vec<String>>>);

#[async_trait]
impl ZitadelHttpClient for Nonces {
    async fn send(&self, request: http::Request<Bytes>) -> Result<http::Response<Bytes>> {
        let proof = ZitadelJwt::parse(request.headers()["dpop"].to_str().unwrap())?;
        let claims = proof.unverified_claims();
        assert_eq!(request.headers()["authorization"], "DPoP at");
        assert!(claims.string("ath").is_some());
        let id = claims.string("jti").unwrap_or_default().to_owned();
        self.0.lock().unwrap().push(id);
        let mut response = http::Response::new(request.body().clone());
        if claims.string("nonce") != Some("n-1") || request.uri().path() == "/always" {
            *response.status_mut() = http::StatusCode::UNAUTHORIZED;
            let headers = response.headers_mut();
            headers.insert("dpop-nonce", http::HeaderValue::from_static("n-1"));
            headers.append(
                http::header::WWW_AUTHENTICATE,
                http::HeaderValue::from_static(r#"Bearer realm="a""#),
            );
            headers.append(
                http::header::WWW_AUTHENTICATE,
                http::HeaderValue::from_static(r#"DPoP error="use_dpop_nonce", algs="ES256""#),
            );
        }
        Ok(response)
    }
}

fn proven_client<C: ZitadelHttpClient>(inner: C) -> ZitadelAuthorizedClient<C> {
    let sender = ZitadelDPoPSender::new(ec_signer()).unwrap();
    let api = "https://api.test".parse().unwrap();
    ZitadelAuthorizedClient::new(inner, Proven(sender), &api).unwrap()
}

fn order(address: &str) -> http::Request<Bytes> {
    http::Request::post(address)
        .body(Bytes::from_static(b"order"))
        .unwrap()
}

#[tokio::test]
async fn learns_the_nonce_sends_the_body_again_and_keeps_the_nonce() {
    let api = Nonces::default();
    let client = proven_client(api.clone());
    let calls = || api.0.lock().unwrap().len();
    // The first call learns the nonce and sends the body again.
    let response = client.send(order("https://api.test/")).await.unwrap();
    assert_eq!((response.status().as_u16(), calls()), (200, 2));
    assert_eq!(response.body().as_ref(), b"order");
    let response = client.send(order("https://api.test/")).await.unwrap();
    assert_eq!((response.status().as_u16(), calls()), (200, 3));
    // It retries once.
    let response = client.send(order("https://api.test/always")).await.unwrap();
    assert_eq!((response.status().as_u16(), calls()), (401, 5));
    let mut ids = api.0.lock().unwrap().clone();
    ids.sort();
    ids.dedup();
    assert_eq!(ids.len(), 5, "a proof was used twice");
}

#[tokio::test]
async fn sends_neither_the_token_nor_a_proof_there() {
    let seen = Seen::default();
    let client = proven_client(seen.clone());
    client.send(order("https://other.test/")).await.unwrap();
    let calls = seen.0.lock().unwrap().clone();
    assert_eq!(calls, [("https://other.test/".to_owned(), String::new())]);
}

#[tokio::test]
async fn tries_only_once_more() {
    let api = Nonces::default();
    let client = proven_client(api.clone());
    let response = client.send(order("https://api.test/always")).await.unwrap();
    assert_eq!(response.status().as_u16(), 401);
    assert_eq!(api.0.lock().unwrap().len(), 2);
}
