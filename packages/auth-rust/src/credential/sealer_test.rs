use super::*;
use crate::failure::ZitadelErrorCode;

fn secret(c: char) -> ZitadelSecret {
    ZitadelSecret::new(c.to_string().repeat(32))
}

fn sealer(secrets: &[ZitadelSecret]) -> ZitadelSealer {
    ZitadelSealer::new(secrets).unwrap()
}

fn sealed() -> String {
    sealer(&[secret('a')]).seal("session", b"data").unwrap()
}

fn rotated() -> ZitadelSealer {
    sealer(&[secret('b'), secret('a')])
}

mod sealer_rotation_and_purpose {
    use super::*;

    #[test]
    fn opens_with_an_older_secret() {
        assert_eq!(rotated().open("session", &sealed()).unwrap(), b"data");
    }

    #[test]
    fn refuses_another_purpose() {
        assert!(rotated().open("attempt", &sealed()).is_err());
    }

    #[test]
    fn refuses_another_secret() {
        assert!(sealer(&[secret('b')]).open("session", &sealed()).is_err());
    }

    #[test]
    fn refuses_a_changed_value() {
        let mut tampered = sealed().into_bytes();
        let middle = tampered.len() / 2;
        tampered[middle] ^= 1;
        let tampered = String::from_utf8(tampered).unwrap();
        assert!(rotated().open("session", &tampered).is_err());
    }

    #[test]
    fn refuses_nothing() {
        assert!(rotated().open("session", "").is_err());
    }

    #[test]
    fn refuses_no_base64() {
        assert!(rotated().open("session", "!!").is_err());
    }

    #[test]
    fn refuses_a_value_that_is_too_short() {
        assert!(rotated().open("session", "AQ").is_err());
    }
}

mod sealer_needs_long_secrets {
    use super::*;

    #[test]
    fn refuses_no_secret() {
        let error = ZitadelSealer::new(&[]).unwrap_err();
        assert_eq!(error.code(), ZitadelErrorCode::ConfigInvalid);
    }

    #[test]
    fn refuses_a_short_secret() {
        let error = ZitadelSealer::new(&[ZitadelSecret::new("short")]).unwrap_err();
        assert_eq!(error.code(), ZitadelErrorCode::ConfigInvalid);
    }
}

#[test]
fn open_shared_vectors() {
    let vectors = crate::vectors::load("cookie.json");
    let text = |v: &serde_json::Value| v.as_str().unwrap().to_owned();
    let sealer = sealer(&[ZitadelSecret::new(text(&vectors["secret"]))]);
    let cases = crate::vectors::cases("cookie.json", "cases");
    assert_ne!(cases.len(), 0);
    for case in cases {
        let opened = sealer
            .open(&text(&case["purpose"]), &text(&case["sealed"]))
            .unwrap();
        assert_eq!(opened, text(&case["plaintext"]).into_bytes());
        case.passed();
    }
}
