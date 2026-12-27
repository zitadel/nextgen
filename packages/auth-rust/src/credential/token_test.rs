use super::*;
use crate::failure::ZitadelErrorCode;
use crate::grant::ZitadelTokenSet;

mod empty_values_are_refused {
    use super::*;

    #[test]
    fn a_secret() {
        let error = "".parse::<ZitadelSecret>().err().map(|e| e.code());
        assert_eq!(error, Some(ZitadelErrorCode::ConfigInvalid));
    }

    #[test]
    fn an_access_token() {
        let error = "".parse::<ZitadelAccessToken>().err().map(|e| e.code());
        assert_eq!(error, Some(ZitadelErrorCode::ConfigInvalid));
    }

    #[test]
    fn a_refresh_token() {
        let error = "".parse::<ZitadelRefreshToken>().err().map(|e| e.code());
        assert_eq!(error, Some(ZitadelErrorCode::ConfigInvalid));
    }

    #[test]
    fn an_id_token() {
        let error = "".parse::<ZitadelIdToken>().err().map(|e| e.code());
        assert_eq!(error, Some(ZitadelErrorCode::ConfigInvalid));
    }

    #[test]
    fn a_value_is_kept() {
        assert_eq!("x".parse::<ZitadelSecret>().unwrap().reveal(), "x");
    }
}

mod secrets_never_print {
    use super::*;

    // A token set is what a session keeps, sealed, so it must hold the values.
    fn stored() -> ZitadelTokenSet {
        let mut set = ZitadelTokenSet::new(ZitadelAccessToken::new("topsecret"), 10);
        set.refresh_token = Some(ZitadelRefreshToken::new("refresh"));
        set.id_token = Some(ZitadelIdToken::new("id"));
        let kept = serde_json::to_string(&set).unwrap();
        serde_json::from_str(&kept).unwrap()
    }

    #[test]
    fn a_secret_is_not_shown() {
        let value = ZitadelSecret::new("topsecret");
        let out = format!("{value:?} {value:#?}");
        assert!(!out.contains("topsecret"), "{out}");
    }

    #[test]
    fn a_secret_is_not_serialized() {
        let value = ZitadelSecret::new("topsecret");
        let out = serde_json::to_string(&vec![Some(value)]).unwrap();
        assert!(!out.contains("topsecret"), "{out}");
    }

    #[test]
    fn an_access_token_is_not_shown() {
        let value = ZitadelAccessToken::new("topsecret");
        let out = format!("{value:?} {value:#?}");
        assert!(!out.contains("topsecret"), "{out}");
    }

    #[test]
    fn an_access_token_is_not_serialized() {
        let value = ZitadelAccessToken::new("topsecret");
        let out = serde_json::to_string(&vec![Some(value)]).unwrap();
        assert!(!out.contains("topsecret"), "{out}");
    }

    #[test]
    fn a_refresh_token_is_not_shown() {
        let value = ZitadelRefreshToken::new("topsecret");
        let out = format!("{value:?} {value:#?}");
        assert!(!out.contains("topsecret"), "{out}");
    }

    #[test]
    fn a_refresh_token_is_not_serialized() {
        let value = ZitadelRefreshToken::new("topsecret");
        let out = serde_json::to_string(&vec![Some(value)]).unwrap();
        assert!(!out.contains("topsecret"), "{out}");
    }

    #[test]
    fn an_id_token_is_not_shown() {
        let value = ZitadelIdToken::new("topsecret");
        let out = format!("{value:?} {value:#?}");
        assert!(!out.contains("topsecret"), "{out}");
    }

    #[test]
    fn an_id_token_is_not_serialized() {
        let value = ZitadelIdToken::new("topsecret");
        let out = serde_json::to_string(&vec![Some(value)]).unwrap();
        assert!(!out.contains("topsecret"), "{out}");
    }

    #[test]
    fn a_stored_token_set_keeps_the_access_token() {
        assert_eq!(stored().access_token.reveal(), "topsecret");
    }

    #[test]
    fn a_stored_token_set_keeps_the_refresh_token() {
        assert_eq!(stored().refresh_token.unwrap().reveal(), "refresh");
    }

    #[test]
    fn a_stored_token_set_keeps_the_id_token() {
        assert_eq!(stored().id_token.unwrap().reveal(), "id");
    }
}
