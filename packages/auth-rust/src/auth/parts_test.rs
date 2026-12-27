use std::sync::{Arc, Mutex};
use std::time::Duration;

use super::*;
use crate::auth::{DEFAULT_TIMEOUT, ZitadelAuth};
use crate::config::ZitadelAuthConfig;

fn issuer() -> ZitadelIssuer {
    "https://id.example.com".parse().unwrap()
}

/// An application whose decorator waits one second longer, and the issuer it saw.
fn decorated() -> (ZitadelAuth, Option<ZitadelIssuer>) {
    let seen: Arc<Mutex<Option<ZitadelIssuer>>> = Arc::default();
    let keep = Arc::clone(&seen);
    let config = ZitadelAuthConfig::new(issuer(), "app".parse().unwrap());
    let auth = ZitadelAuth::builder(config)
        .decorator(move |mut parts| {
            *keep.lock().unwrap() = Some(parts.issuer.clone());
            parts.services.timeout += Duration::from_secs(1);
            parts
        })
        .build()
        .unwrap();
    let seen = seen.lock().unwrap().take();
    (auth, seen)
}

mod parts_have_defaults_and_a_decorator_sees_them {
    use super::*;

    #[tokio::test]
    async fn the_decorator_sees_the_issuer() {
        let (_, seen) = decorated();
        assert_eq!(seen, Some(issuer()));
    }

    #[tokio::test]
    async fn what_it_returns_is_used() {
        let (auth, _) = decorated();
        let expected = DEFAULT_TIMEOUT + Duration::from_secs(1);
        assert_eq!(auth.parts().services.timeout, expected);
        assert_eq!(auth.services().timeout, expected);
    }

    #[tokio::test]
    async fn a_cache() {
        let (auth, _) = decorated();
        let cache = &auth.parts().services.cache;
        assert!(cache.add_if_absent("k", DEFAULT_TIMEOUT).await.unwrap());
    }

    #[tokio::test]
    async fn a_locker() {
        let (auth, _) = decorated();
        let locker = &auth.parts().services.locker;
        let lease = locker.lock("k", DEFAULT_TIMEOUT, DEFAULT_TIMEOUT).await;
        assert!(lease.unwrap().is_held());
    }

    #[tokio::test]
    async fn a_public_credential() {
        let (auth, _) = decorated();
        assert!(auth.parts().credential.is_public());
    }

    #[tokio::test]
    async fn a_dialect() {
        let (auth, _) = decorated();
        assert_ne!(auth.parts().dialect.scopes(None, None, &[]).len(), 0);
    }

    #[tokio::test]
    async fn algorithms() {
        let (auth, _) = decorated();
        assert_ne!(auth.parts().algorithms.len(), 0);
    }
}
