use super::*;
use crate::testkit::{ZitadelFixedClock, ec_signer};

fn request() -> ZitadelTokenRequest {
    ZitadelTokenRequest {
        client_id: "app".parse().unwrap(),
        issuer: "https://id.example.com".parse().unwrap(),
        endpoint: Url::parse("https://id.example.com/token").unwrap(),
        headers: http::HeaderMap::new(),
        form: Vec::new(),
    }
}

fn field<'a>(request: &'a ZitadelTokenRequest, name: &str) -> Vec<&'a str> {
    request
        .form
        .iter()
        .filter(|(n, _)| n == name)
        .map(|(_, v)| v.as_str())
        .collect()
}

async fn authenticate(
    credential: impl ZitadelCredential,
    request: ZitadelTokenRequest,
) -> ZitadelTokenRequest {
    credential.authenticate(request).await.unwrap()
}

mod public_credential {
    use super::*;

    #[tokio::test]
    async fn adds_only_the_client_id_without_a_secret() {
        let done = authenticate(ZitadelPublicCredential, request()).await;
        assert_eq!(field(&done, "client_id"), ["app"]);
    }

    #[tokio::test]
    async fn sends_no_authorization() {
        let done = authenticate(ZitadelPublicCredential, request()).await;
        assert!(!done.headers.contains_key(http::header::AUTHORIZATION));
    }
}

mod secret_credential {
    use super::*;

    async fn basic() -> ZitadelTokenRequest {
        let mut with_id = request();
        with_id.form.push(("client_id".into(), "app".into()));
        let secret = ZitadelSecret::new("p w:d");
        authenticate(ZitadelSecretCredential::new(secret), with_id).await
    }

    #[tokio::test]
    async fn form_encodes_the_basic_header() {
        let done = basic().await;
        // base64 of "app:p+w%3Ad"
        assert_eq!(done.headers["authorization"], "Basic YXBwOnArdyUzQWQ=");
    }

    #[tokio::test]
    async fn sends_no_secret_in_the_body_by_default() {
        let done = basic().await;
        assert_eq!(field(&done, "client_secret").len(), 0);
        assert_eq!(field(&done, "client_id").len(), 0);
    }

    #[tokio::test]
    async fn puts_the_secret_into_the_body_on_request() {
        let credential = ZitadelSecretCredential::new(ZitadelSecret::new("p w:d"))
            .client_id("job".parse().unwrap())
            .in_body();
        let done = authenticate(credential, request()).await;
        assert_eq!(field(&done, "client_secret"), ["p w:d"]);
        assert_eq!(field(&done, "client_id"), ["job"]);
    }

    #[tokio::test]
    async fn refuses_an_empty_secret() {
        let empty = ZitadelSecretCredential::new(ZitadelSecret::new(""));
        assert!(empty.authenticate(request()).await.is_err());
    }
}

mod signed_credential {
    use super::*;

    async fn signed() -> (
        crate::jose::ZitadelClaims,
        serde_json::Value,
        ZitadelTokenRequest,
    ) {
        let signer = ec_signer();
        let key = signer.public_key().clone();
        let credential =
            ZitadelSignedCredential::new(signer).clock(Arc::new(ZitadelFixedClock::at(1000)));
        let done = authenticate(credential, request()).await;
        let assertion = field(&done, "client_assertion")[0];
        let jwt = ZitadelJwt::parse(assertion).unwrap();
        let claims = jwt
            .verify(&key, &crate::jose::ZitadelStandardAlgorithms::all())
            .unwrap();
        let header = crate::jose::decode(assertion.split('.').next().unwrap()).unwrap();
        let header = serde_json::from_slice(&header).unwrap();
        (claims.clone(), header, done)
    }

    #[tokio::test]
    async fn signs_an_assertion_for_the_server() {
        let (claims, _, _) = signed().await;
        assert_eq!(claims.string("aud"), Some("https://id.example.com"));
        assert_eq!(claims.string("sub"), Some("app"));
        assert_eq!(claims.string("iss"), Some("app"));
    }

    #[tokio::test]
    async fn uses_the_client_id_and_the_issuer_of_the_request() {
        let signer = ec_signer();
        let key = signer.public_key().clone();
        let credential =
            ZitadelSignedCredential::new(signer).clock(Arc::new(ZitadelFixedClock::at(1000)));
        let mut tenant = request();
        tenant.issuer = "https://id.example.com/tenant".parse().unwrap();
        tenant.endpoint = Url::parse("https://id.example.com/oauth/token").unwrap();
        let done = authenticate(credential, tenant).await;
        let jwt = ZitadelJwt::parse(field(&done, "client_assertion")[0]).unwrap();
        let claims = jwt
            .verify(&key, &crate::jose::ZitadelStandardAlgorithms::all())
            .unwrap();
        assert_eq!(claims.string("aud"), Some("https://id.example.com/tenant"));
        assert_eq!(claims.string("sub"), Some("app"));
    }

    #[tokio::test]
    async fn lives_a_minute() {
        let (claims, _, _) = signed().await;
        assert_eq!(claims.number("exp"), Some(1060));
    }

    #[tokio::test]
    async fn the_assertion_verifies() {
        let (claims, _, _) = signed().await;
        assert!(claims.string("jti").is_some_and(|j| !j.is_empty()));
    }

    #[tokio::test]
    async fn has_the_type_of_a_client_assertion() {
        let (_, header, _) = signed().await;
        assert_eq!(header["typ"], "client-authentication+jwt");
    }

    #[tokio::test]
    async fn sends_the_assertion_fields() {
        let (_, _, done) = signed().await;
        assert_eq!(field(&done, "client_id"), ["app"]);
        assert_eq!(
            field(&done, "client_assertion_type"),
            ["urn:ietf:params:oauth:client-assertion-type:jwt-bearer"]
        );
    }
}
