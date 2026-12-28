use super::*;
use crate::credential::{ZitadelSealer, ZitadelSecret};
use serde_json::Value;

fn origin() -> Url {
    Url::parse("https://app.example.com/auth/callback").unwrap()
}

mod parse_return_to {
    use super::*;

    fn check(value: &str, wanted: &str) {
        let found = ZitadelReturnTo::parse(value, &origin());
        let path = found.as_ref().map_or("", ZitadelReturnTo::path);
        assert_eq!(path, wanted, "{value:?}");
        if let Some(found) = &found {
            let full = format!("https://app.example.com{wanted}");
            assert_eq!(found.url().as_str(), full);
        }
    }

    #[test]
    fn path_with_query_and_fragment() {
        check("/orders?x=1#y", "/orders?x=1#y");
    }

    #[test]
    fn own_origin() {
        check("https://app.example.com/a", "/a");
    }

    #[test]
    fn other_origin() {
        check("https://evil.example.com/a", "");
    }

    #[test]
    fn other_scheme() {
        check("http://app.example.com/a", "");
    }

    #[test]
    fn scheme_relative() {
        check("//evil.example.com", "");
    }

    #[test]
    fn slash_backslash() {
        check("/\\evil.example.com", "");
    }

    #[test]
    fn two_backslashes() {
        check("\\\\evil.example.com", "");
    }

    #[test]
    fn encoded_backslash() {
        check("/%5Cevil.example.com", "");
    }

    #[test]
    fn encoded_slashes() {
        check("/%2F%2Fevil", "");
    }

    #[test]
    fn script() {
        check("javascript:alert(1)", "");
    }

    #[test]
    fn line_break() {
        check("/a\n", "");
    }

    #[test]
    fn tab() {
        check("/\tx", "");
    }

    #[test]
    fn leading_space() {
        check(" /a", "");
    }

    #[test]
    fn relative() {
        check("orders", "");
    }

    #[test]
    fn empty() {
        check("", "");
    }

    #[test]
    fn user_info() {
        check("https://u@app.example.com/a", "");
    }

    #[test]
    fn double_slash_path() {
        check("https://app.example.com//evil", "");
    }
}

fn sealer(secret: &str) -> ZitadelSealer {
    ZitadelSealer::new(&[ZitadelSecret::new(secret)]).unwrap()
}

fn attempt(state: usize) -> ZitadelLoginAttempt {
    ZitadelLoginAttempt {
        state: ["a", "b", "c", "d", "e", "f", "g"][state].into(),
        nonce: String::new(),
        verifier: String::new(),
        return_to: String::new(),
        created_at: 1000,
        team: None,
        assurance: None,
        scopes: Vec::new(),
        resources: Vec::new(),
        projects: BTreeMap::new(),
    }
}

/// A request that carries this attempt cookie.
fn request(value: &str) -> Parts {
    http::Request::get("https://app.example.com/")
        .header(http::header::COOKIE, format!("{ATTEMPT_COOKIE}={value}"))
        .body(())
        .unwrap()
        .into_parts()
        .0
}

fn value(cookie: &HeaderValue) -> &str {
    let pair = cookie.to_str().unwrap().split(';').next().unwrap();
    pair.split_once('=').unwrap().1
}

mod attempt_cookie {
    use super::*;

    fn jar() -> ZitadelAttemptCookie {
        ZitadelAttemptCookie::new(sealer(&"s".repeat(32)), &origin())
    }

    /// The cookie of seven attempts.
    fn written() -> HeaderValue {
        let list: Vec<_> = (0..7).map(attempt).collect();
        jar().write(&list).unwrap()
    }

    #[test]
    fn the_cookie_is_protected() {
        let cookie = written();

        let text = cookie.to_str().unwrap();
        assert!(text.starts_with(&format!("{ATTEMPT_COOKIE}=")));
        assert!(text.contains("; Secure") && text.contains("; HttpOnly"));
    }

    #[test]
    fn the_newest_five_are_kept() {
        let found = jar().read(&request(value(&written())), 1000);

        assert_eq!(found.len(), 5);
        assert_eq!(found[0].state, "c");
    }

    #[test]
    fn old_attempts_end() {
        let found = jar().read(&request(value(&written())), 1000 + 11 * 60);

        assert!(found.is_empty());
    }

    #[test]
    fn no_attempt_clears_the_cookie() {
        let cleared = jar().write(&[]).unwrap();

        assert!(cleared.to_str().unwrap().contains("Max-Age=0"));
    }
}

/// The attempts of the sealed cookie of a shared vector, its clear form and the case.
fn shared(file: &str) -> (Vec<ZitadelLoginAttempt>, Value, crate::vectors::Case) {
    let vectors = crate::vectors::load(file);
    let secret = vectors["secret"].as_str().unwrap();
    let payload = crate::vectors::cases(file, "payloads")
        .into_iter()
        .find(|p| p["purpose"] == "attempt")
        .unwrap();
    let sealed = payload["sealed"].as_str().unwrap();
    let jar = ZitadelAttemptCookie::new(sealer(secret), &origin());
    let now = payload["now"].as_u64().unwrap();
    let plain = sealer(secret).open("attempt", sealed).unwrap();
    let list = jar.read(&request(sealed), now);
    (list, serde_json::from_slice(&plain).unwrap(), payload)
}

#[test]
fn attempt_vectors() {
    let (list, _, case) = shared("cookie.json");

    assert_eq!(list.len(), 1);
    assert_eq!(list[0].state, "state-1");
    assert_eq!(list[0].verifier, "verifier-1");
    assert!(list[0].assurance.as_ref().unwrap().mfa);
    case.passed();
}

mod return_to_vectors {
    use super::*;

    fn vectors() -> (Value, Url) {
        let vectors = crate::vectors::load("return_to.json");
        let origin = Url::parse(vectors["origin"].as_str().unwrap()).unwrap();
        (vectors, origin)
    }

    #[test]
    fn safe() {
        let (_, origin) = vectors();
        for case in crate::vectors::cases("return_to.json", "safe") {
            let value = case["value"].as_str().unwrap();
            let found = ZitadelReturnTo::parse(value, &origin).unwrap();
            assert_eq!(
                found.url().path(),
                case["path"].as_str().unwrap(),
                "{value}"
            );
            case.passed();
        }
    }

    #[test]
    fn refused() {
        let (_, origin) = vectors();
        for case in crate::vectors::cases("return_to.json", "refused") {
            let value = case.as_str().unwrap();
            assert_eq!(ZitadelReturnTo::parse(value, &origin), None, "{value:?}");
            case.passed();
        }
    }
}

/// The login attempt names the APIs and their projects as the other libraries do.
#[test]
fn resource_vector_attempt() {
    let (list, clear, case) = shared("resources.json");

    assert_eq!(list.len(), 1);
    assert_eq!(list[0].resources.len(), 2);
    let payroll = "https://payroll.example.com".parse().unwrap();
    assert_eq!(list[0].projects[&payroll].as_str(), "287456");
    assert_eq!(serde_json::to_value(&list).unwrap(), clear);
    case.passed();
}

#[test]
fn login_page_vectors() {
    let query = |query: &str| -> std::collections::BTreeMap<String, String> {
        url::form_urlencoded::parse(query.as_bytes())
            .into_owned()
            .collect()
    };
    for case in crate::vectors::cases("hosted.json", "loginRedirects") {
        let text = |name: &str| case["options"][name].as_str().unwrap_or_default();
        let options = crate::config::ZitadelSignInOptions::new()
            .account_name(text("accountName"))
            .flow_purpose(text("flowPurpose"))
            .team_id(text("teamId"));
        let request: http::Uri = case["request"].as_str().unwrap().parse().unwrap();

        let page = login_page_url(case["loginPath"].as_str().unwrap(), &request, &options);

        let (path, got) = page.split_once('?').unwrap();
        assert_eq!(path, case["path"].as_str().unwrap(), "{}", case["name"]);
        let wanted = case["query"].as_object().unwrap().iter();
        let wanted = wanted.map(|(k, v)| (k.clone(), v.as_str().unwrap().to_owned()));
        assert_eq!(query(got), wanted.collect(), "{}", case["name"]);
        case.passed();
    }
}

#[test]
fn pending_sign_in_vectors() {
    for (kind, pending) in [("pending", true), ("none", false)] {
        for case in crate::vectors::cases("hosted.json", &format!("pendingSignIn.{kind}")) {
            let query = case.as_str().unwrap();
            assert_eq!(pending_sign_in(query), pending, "{query:?}");
            case.passed();
        }
    }
}
