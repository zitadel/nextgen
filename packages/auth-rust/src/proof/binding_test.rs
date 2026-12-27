use super::*;

fn parts(value: &str, address: &str) -> Parts {
    let request = http::Request::get(address).header("authorization", value);
    request.body(()).unwrap().into_parts().0
}

#[test]
fn a_token_and_its_scheme() {
    for (value, want) in [
        ("Bearer a", Ok(Some((Scheme::Bearer, "a")))),
        ("dpop a", Ok(Some((Scheme::DPoP, "a")))),
        ("DPoP  a", Ok(Some((Scheme::DPoP, "a")))),
        ("Basic a", Ok(None)),
        ("DPoP", Err(Scheme::DPoP)),
        ("DPoP a, b", Err(Scheme::DPoP)),
    ] {
        let got = token(&parts(value, "/"));
        let got = match &got {
            Ok(found) => Ok(found.as_ref().map(|(s, t)| (*s, t.reveal()))),
            Err(unreadable) => Err(unreadable.scheme),
        };
        assert_eq!(got, want, "{value}");
    }
}

#[test]
fn public_does_not_change_the_request() {
    let request = parts("Bearer a", "/a%2Fb?c=1");
    let got = public(&request, "https://api.example.com/base");
    assert_eq!(got.uri, "https://api.example.com/a%2Fb?c=1");
    assert_eq!(request.uri, "/a%2Fb?c=1");
}

#[test]
fn challenges_without_a_dpop_checker() {
    let base = ZitadelChallenge::bearer().with("error", "invalid_token");
    let got = challenges(base, Some(Scheme::DPoP), &[]);
    let got: Vec<_> = got.iter().map(ToString::to_string).collect();
    assert_eq!(got, [r#"Bearer error="invalid_token""#]);
}
