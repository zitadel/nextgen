use super::*;
use crate::credential::ZitadelAccessToken;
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
    async fn a_redirect_is_not_followed_with_the_token() {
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
    async fn another_host_gets_no_token() {
        assert_eq!(sent("https://other.test/").await, "");
    }

    #[tokio::test]
    async fn another_scheme_gets_no_token() {
        assert_eq!(sent("http://api.test/").await, "");
    }

    #[test]
    fn a_plain_address_of_another_computer_is_refused() {
        let api = "http://api.example.com".parse::<ZitadelResourceUrl>();
        assert!(api.is_err());
    }
}
