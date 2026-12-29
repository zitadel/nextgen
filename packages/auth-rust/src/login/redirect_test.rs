#![allow(clippy::unreadable_literal)]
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
    fn keeps_a_path_with_its_query_and_fragment() {
        check("/orders?x=1#y", "/orders?x=1#y");
    }

    #[test]
    fn keeps_only_the_path_of_an_address_of_its_own_origin() {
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
    fn encoded_backslash_in_the_query() {
        check("/a?x=%5Cb", "/a?x=%5Cb");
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
    fn is_a_protected_cookie_with_the_host_prefix() {
        let cookie = written();

        let text = cookie.to_str().unwrap();
        assert!(text.starts_with(&format!("{ATTEMPT_COOKIE}=")));
        assert!(text.contains("; Secure") && text.contains("; HttpOnly"));
    }

    #[test]
    fn keeps_the_newest_five_attempts() {
        let found = jar().read(&request(value(&written())), 1000);

        assert_eq!(found.len(), 5);
        assert_eq!(found[0].state, "c");
    }

    #[test]
    fn forgets_an_attempt_after_ten_minutes() {
        let found = jar().read(&request(value(&written())), 1000 + 11 * 60);

        assert!(found.is_empty());
    }

    #[test]
    fn clears_the_cookie_for_an_empty_list() {
        let cleared = jar().write(&[]).unwrap();

        assert!(cleared.to_str().unwrap().contains("Max-Age=0"));
    }
}

/// The attempts of the sealed cookie of a shared vector, its clear form and the case.
fn shared(vectors: &Value) -> (Vec<ZitadelLoginAttempt>, Value, Value) {
    let secret = vectors["secret"].as_str().unwrap();
    let payload = vectors["payloads"]
        .as_array()
        .unwrap()
        .iter()
        .find(|p| p["purpose"] == "attempt")
        .unwrap()
        .clone();
    let sealed = payload["sealed"].as_str().unwrap();
    let jar = ZitadelAttemptCookie::new(sealer(secret), &origin());
    let now = payload["now"].as_u64().unwrap();
    let plain = sealer(secret).open("attempt", sealed).unwrap();
    let list = jar.read(&request(sealed), now);
    (list, serde_json::from_slice(&plain).unwrap(), payload)
}

#[test]
fn attempt_vectors() {
    let (list, _, _) = shared(&json_cookie());

    assert_eq!(list.len(), 1);
    assert_eq!(list[0].state, "state-1");
    assert_eq!(list[0].verifier, "verifier-1");
    assert!(list[0].assurance.as_ref().unwrap().mfa);
}

mod return_to_vectors {
    use super::*;

    fn vectors() -> (Value, Url) {
        let vectors = json_return_to();
        let origin = Url::parse(vectors["origin"].as_str().unwrap()).unwrap();
        (vectors, origin)
    }

    #[test]
    fn safe() {
        let (_, origin) = vectors();
        for case in json_return_to()
            .pointer("/safe")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let value = case["value"].as_str().unwrap();
            let found = ZitadelReturnTo::parse(value, &origin).unwrap();
            assert_eq!(
                found.url().path(),
                case["path"].as_str().unwrap(),
                "{value}"
            );
        }
    }

    #[test]
    fn refused() {
        let (_, origin) = vectors();
        for case in json_return_to()
            .pointer("/refused")
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let value = case.as_str().unwrap();
            assert_eq!(ZitadelReturnTo::parse(value, &origin), None, "{value:?}");
        }
    }
}

/// The login attempt names the APIs and their projects as the other libraries do.
#[test]
fn resource_vector_attempt() {
    let (list, clear, _) = shared(&json_resources());

    assert_eq!(list.len(), 1);
    assert_eq!(list[0].resources.len(), 2);
    let payroll = "https://payroll.example.com".parse().unwrap();
    assert_eq!(list[0].projects[&payroll].as_str(), "287456");
    assert_eq!(serde_json::to_value(&list).unwrap(), clear);
}

#[test]
fn login_page_vectors() {
    let query = |query: &str| -> std::collections::BTreeMap<String, String> {
        url::form_urlencoded::parse(query.as_bytes())
            .into_owned()
            .collect()
    };
    for case in json_hosted()
        .pointer("/loginRedirects")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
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
    }
}

#[test]
fn pending_sign_in_vectors() {
    for (kind, pending) in [("pending", true), ("none", false)] {
        for case in json_hosted()
            .pointer(&format!("/pendingSignIn/{kind}"))
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let query = case.as_str().unwrap();
            assert_eq!(pending_sign_in(query), pending, "{query:?}");
        }
    }
}

fn json_return_to() -> serde_json::Value {
    serde_json::json!({ "origin": serde_json::Value::from("https://app.example.com/auth/callback"), "safe": serde_json::Value::Array(vec![serde_json::json!({ "value": serde_json::Value::from("/"), "path": serde_json::Value::from("/") }), serde_json::json!({ "value": serde_json::Value::from("/orders"), "path": serde_json::Value::from("/orders") }), serde_json::json!({ "value": serde_json::Value::from("/orders?page=2#top"), "path": serde_json::Value::from("/orders") }), serde_json::json!({ "value": serde_json::Value::from("https://app.example.com/orders"), "path": serde_json::Value::from("/orders") })]), "refused": serde_json::Value::Array(vec![serde_json::Value::from(""), serde_json::Value::from("orders"), serde_json::Value::from("https://evil.example.com/"), serde_json::Value::from("//evil.com"), serde_json::Value::from("/\\evil.com"), serde_json::Value::from("\\\\evil.com"), serde_json::Value::from("/%5Cevil.com"), serde_json::Value::from("/\tevil.com"), serde_json::Value::from("/\n/evil.com"), serde_json::Value::from(" /orders"), serde_json::Value::from("https://user@app.example.com/"), serde_json::Value::from("javascript:alert(1)"), serde_json::Value::from("http://app.example.com/orders"), serde_json::Value::from("/%2F%2Fevil.com")]) })
}

fn json_hosted() -> serde_json::Value {
    serde_json::json!({ "description": serde_json::Value::from("Hosted mode. The project is abc and the login page is /login unless a case says otherwise. Compare the query of a redirect as parameters, not as text."), "loginPaths": serde_json::json!({ "valid": serde_json::Value::Array(vec![serde_json::Value::from("/login"), serde_json::Value::from("/auth/sign-in"), serde_json::Value::from("/login/"), serde_json::Value::from("/login?lang=de"), serde_json::Value::from("/a.b/login")]), "invalid": serde_json::Value::Array(vec![serde_json::Value::from(""), serde_json::Value::from("login"), serde_json::Value::from("//evil.example"), serde_json::Value::from("https://evil.example/login"), serde_json::Value::from("/\\evil.example"), serde_json::Value::from("/a//b"), serde_json::Value::from("/../admin"), serde_json::Value::from("/a/%2e%2e/b"), serde_json::Value::from("/./login"), serde_json::Value::from("/\tlogin"), serde_json::Value::from("/log\nin")]) }), "signInOptions": serde_json::json!({ "valid": serde_json::Value::Array(vec![serde_json::json!({}), serde_json::json!({ "accountName": serde_json::Value::from("ada@example.com"), "flowPurpose": serde_json::Value::from("reauth"), "teamId": serde_json::Value::from("acme") }), serde_json::json!({ "flowPurpose": serde_json::Value::from("link_account") })]), "invalid": serde_json::Value::Array(vec![serde_json::json!({ "flowPurpose": serde_json::Value::from("other") }), serde_json::json!({ "accountName": serde_json::Value::from("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") }), serde_json::json!({ "accountName": serde_json::Value::from("a\u{0}b") }), serde_json::json!({ "accountName": serde_json::Value::from("a\u{202e}b") }), serde_json::json!({ "teamId": serde_json::Value::from("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") }), serde_json::json!({ "teamId": serde_json::Value::from("a\nb") })]) }), "loginRedirects": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("next holds the path and the query"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/reports?tab=open"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/reports?tab=open") }) }), serde_json::json!({ "name": serde_json::Value::from("sign-in options go beside next"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/a"), "options": serde_json::json!({ "accountName": serde_json::Value::from("ada@example.com"), "flowPurpose": serde_json::Value::from("reauth"), "teamId": serde_json::Value::from("acme") }), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/a"), "account_name": serde_json::Value::from("ada@example.com"), "flow_purpose": serde_json::Value::from("reauth"), "team_id": serde_json::Value::from("acme") }) }), serde_json::json!({ "name": serde_json::Value::from("an earlier next is not nested"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/a?next=%2Fb&x=1"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/a?x=1") }) }), serde_json::json!({ "name": serde_json::Value::from("the login path keeps its query but not its next"), "loginPath": serde_json::Value::from("/login?lang=de&next=%2Fz"), "request": serde_json::Value::from("/a"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "lang": serde_json::Value::from("de"), "next": serde_json::Value::from("/a") }) })]), "pendingSignIn": serde_json::json!({ "pending": serde_json::Value::Array(vec![serde_json::Value::from("auth_request=1"), serde_json::Value::from("flow=abc"), serde_json::Value::from("flow="), serde_json::Value::from("flow_purpose=profiling"), serde_json::Value::from("flow_purpose=reauth"), serde_json::Value::from("flow_purpose=link_account")]), "none": serde_json::Value::Array(vec![serde_json::Value::from(""), serde_json::Value::from("flow_purpose=login"), serde_json::Value::from("flow_purpose=register"), serde_json::Value::from("flow_purpose=recovery"), serde_json::Value::from("next=%2Fa")]) }), "probe": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("live"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abc"), "user_id": serde_json::Value::from("ada"), "user": serde_json::json!({ "identifier": serde_json::Value::from("ada@example.com"), "identifier_property": serde_json::Value::from("email"), "display": serde_json::Value::from("Ada") }) }), "verdict": serde_json::Value::from("live") }), serde_json::json!({ "name": serde_json::Value::from("unauthorized"), "status": serde_json::Value::from(401), "body": serde_json::json!({ "code": serde_json::Value::from("auth.unauthorized") }), "verdict": serde_json::Value::from("refused") }), serde_json::json!({ "name": serde_json::Value::from("session not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({ "code": serde_json::Value::from("sess.not_found") }), "verdict": serde_json::Value::from("refused") }), serde_json::json!({ "name": serde_json::Value::from("route not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({ "code": serde_json::Value::from("req.not_found") }), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("bare not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("another project"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "code": serde_json::Value::from("sess.project_mismatch") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("forbidden"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "code": serde_json::Value::from("auth.forbidden") }), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("answer of another project"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abcd"), "user_id": serde_json::Value::from("ada") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("no user"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abc") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("not JSON"), "status": serde_json::Value::from(200), "body": serde_json::Value::from("<html>"), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("server error"), "status": serde_json::Value::from(500), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("rate limit"), "status": serde_json::Value::from(429), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") })]), "cookieNames": serde_json::Value::Array(vec![serde_json::json!({ "project": serde_json::Value::from("abc"), "secure": serde_json::Value::Bool(true), "name": serde_json::Value::from("__Host-zitadel_session_abc"), "shared": serde_json::Value::from("__Host-zitadel_session") }), serde_json::json!({ "project": serde_json::Value::from("abc"), "secure": serde_json::Value::Bool(false), "name": serde_json::Value::from("zitadel_session_abc"), "shared": serde_json::Value::from("zitadel_session") }), serde_json::json!({ "project": serde_json::Value::from("a b;c"), "secure": serde_json::Value::Bool(true), "name": serde_json::Value::from("__Host-zitadel_session_a%20b%3Bc"), "shared": serde_json::Value::from("__Host-zitadel_session") })]), "proxyPaths": serde_json::json!({ "forwarded": serde_json::Value::Array(vec![serde_json::Value::from("/__nextgen/api/v1/projects/abc/sessions/me"), serde_json::Value::from("/__nextgen/idp/google/callback"), serde_json::Value::from("/__nextgen/oauth/abc"), serde_json::Value::from("/__nextgen/oauth/abc/token"), serde_json::Value::from("/__nextgen/oauth/abc/.well-known/openid-configuration"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth/abc"), serde_json::Value::from("/__nextgen/.well-known/openid-configuration/oauth/abc"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abc")]), "refused": serde_json::Value::Array(vec![serde_json::Value::from("/__nextgen/oauth"), serde_json::Value::from("/__nextgen/oauth/abcd"), serde_json::Value::from("/__nextgen/oauth/abcd/token"), serde_json::Value::from("/__nextgen/oauth/ab"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth/abcd"), serde_json::Value::from("/__nextgen/.well-known/openid-configuration/oauth/abcd"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abcd"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth"), serde_json::Value::from("/__nextgen/%6Fauth/abc/token"), serde_json::Value::from("/__nextgen/oauth/abc/../abcd/token"), serde_json::Value::from("/__nextgen/oauth/abc%2F..%2Fabcd"), serde_json::Value::from("/__nextgen/admin")]) }), "forwardedFor": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("not trusted"), "trust": serde_json::Value::Bool(false), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from("203.0.113.9"), "forwarded": serde_json::Value::from("192.0.2.1") }), serde_json::json!({ "name": serde_json::Value::from("trusted"), "trust": serde_json::Value::Bool(true), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from("203.0.113.9"), "forwarded": serde_json::Value::from("203.0.113.9, 192.0.2.1") }), serde_json::json!({ "name": serde_json::Value::from("trusted without a chain"), "trust": serde_json::Value::Bool(true), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from(""), "forwarded": serde_json::Value::from("192.0.2.1") })]), "meReads": serde_json::json!({ "profile": serde_json::Value::from("/api/v1/projects/abc/users/me"), "userSchema": serde_json::Value::from("/api/v1/projects/abc/users/me/schema"), "sessionDetails": serde_json::Value::from("/api/v1/projects/abc/sessions/me"), "sessions": serde_json::Value::from("/api/v1/projects/abc/users/me/sessions"), "passkeys": serde_json::Value::from("/api/v1/projects/abc/users/me/passkeys"), "identityLinks": serde_json::Value::from("/api/v1/projects/abc/users/me/identity_links"), "consents": serde_json::Value::from("/api/v1/projects/abc/users/me/consents"), "passwordState": serde_json::Value::from("/api/v1/projects/abc/users/me/password"), "accessTokens": serde_json::Value::from("/api/v1/platform/users/me/personal_access_tokens"), "teams": serde_json::Value::from("/api/v1/projects/abc/users/me/teams") }) })
}

fn json_cookie() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "plaintext": serde_json::Value::from("{\"sub\":\"ada\"}"), "purpose": serde_json::Value::from("session"), "sealed": serde_json::Value::from("AUxfJC7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66") }), serde_json::json!({ "plaintext": serde_json::Value::from(""), "purpose": serde_json::Value::from("attempt"), "sealed": serde_json::Value::from("AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo") })]), "secret": serde_json::Value::from("0123456789abcdef0123456789abcdef"), "names": serde_json::json!({ "session": serde_json::Value::from("__Host-zitadel-session"), "chunk": serde_json::Value::from("__Host-zitadel-session.{1..9}"), "attempt": serde_json::Value::from("__Host-zitadel-attempt"), "logout": serde_json::Value::from("__Host-zitadel-logout") }), "chunkSize": serde_json::Value::from(4000), "maxChunks": serde_json::Value::from(9), "loopbackDropsPrefix": serde_json::Value::Bool(true), "purposes": serde_json::Value::Array(vec![serde_json::Value::from("session"), serde_json::Value::from("session-id"), serde_json::Value::from("attempt"), serde_json::Value::from("logout"), serde_json::Value::from("renewal"), serde_json::Value::from("service-token"), serde_json::Value::from("mcp-question"), serde_json::Value::from("mcp-client"), serde_json::Value::from("dpop-nonce")]), "payloads": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("session"), "purpose": serde_json::Value::from("session"), "now": serde_json::Value::from(1700000000), "sealed": serde_json::Value::from("AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV"), "json": serde_json::json!({ "id": serde_json::Value::from("s1"), "user_id": serde_json::Value::from("ada"), "server_session_id": serde_json::Value::from("z1"), "team": serde_json::Value::from("acme"), "auth_time": serde_json::Value::from(1700000000), "acr": serde_json::Value::from("mfa"), "amr": serde_json::Value::Array(vec![serde_json::Value::from("pwd"), serde_json::Value::from("mfa")]), "claims": serde_json::json!({ "sub": serde_json::Value::from("ada") }), "tokens": serde_json::json!({ "access_token": serde_json::Value::from("access-1"), "expires_at": serde_json::Value::from(1700003600), "refresh_token": serde_json::Value::from("refresh-1"), "id_token": serde_json::Value::from("id-1") }), "resources": serde_json::json!({ "https://api.example.com": serde_json::json!({ "access_token": serde_json::Value::from("access-1"), "expires_at": serde_json::Value::from(1700003600), "refresh_token": serde_json::Value::from("refresh-1"), "id_token": serde_json::Value::from("id-1") }) }), "created_at": serde_json::Value::from(1700000000), "last_used": serde_json::Value::from(1700000000) }) }), serde_json::json!({ "name": serde_json::Value::from("login attempts"), "purpose": serde_json::Value::from("attempt"), "now": serde_json::Value::from(1700000000), "sealed": serde_json::Value::from("ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX"), "json": serde_json::Value::Array(vec![serde_json::json!({ "state": serde_json::Value::from("state-1"), "nonce": serde_json::Value::from("nonce-1"), "verifier": serde_json::Value::from("verifier-1"), "return_to": serde_json::Value::from("/home"), "scopes": serde_json::Value::Array(vec![serde_json::Value::from("openid"), serde_json::Value::from("offline_access")]), "created_at": serde_json::Value::from(1700000000), "team": serde_json::Value::from("acme"), "assurance": serde_json::json!({ "mfa": serde_json::Value::Bool(true), "maxAgeSeconds": serde_json::Value::from(300), "acrValues": serde_json::Value::Array(vec![serde_json::Value::from("mfa")]) }) })]) })]) })
}

fn json_resources() -> serde_json::Value {
    serde_json::json!({ "audience": serde_json::Value::Array(vec![serde_json::json!({ "accepted": serde_json::Value::Bool(true), "aud": serde_json::Value::Array(vec![serde_json::Value::from("287456")]), "dialect": serde_json::Value::from("v4"), "name": serde_json::Value::from("v4 with a project"), "project": serde_json::Value::from("287456"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(false), "aud": serde_json::Value::Array(vec![serde_json::Value::from("https://payroll.example.com")]), "dialect": serde_json::Value::from("v4"), "name": serde_json::Value::from("v4 with a project, only the resource"), "project": serde_json::Value::from("287456"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(true), "aud": serde_json::Value::Array(vec![serde_json::Value::from("https://payroll.example.com")]), "dialect": serde_json::Value::from("v4"), "name": serde_json::Value::from("v4 without a project"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(false), "aud": serde_json::Value::Array(vec![serde_json::Value::from("287456")]), "dialect": serde_json::Value::from("v4"), "name": serde_json::Value::from("v4 without a project, another audience"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(false), "aud": serde_json::Value::Array(vec![serde_json::Value::from("287456")]), "dialect": serde_json::Value::from("v5"), "name": serde_json::Value::from("v5 ignores the project"), "project": serde_json::Value::from("287456"), "resource": serde_json::Value::from("https://payroll.example.com") }), serde_json::json!({ "accepted": serde_json::Value::Bool(false), "aud": serde_json::Value::Array(vec![serde_json::Value::from("https://payroll.example.com/")]), "dialect": serde_json::Value::from("v5"), "name": serde_json::Value::from("a slash is another address"), "resource": serde_json::Value::from("https://payroll.example.com") })]), "payloads": serde_json::Value::Array(vec![serde_json::json!({ "json": serde_json::json!({ "id": serde_json::Value::from("s1"), "user_id": serde_json::Value::from("ada"), "tokens": serde_json::json!({ "access_token": serde_json::Value::from("access-1"), "expires_at": serde_json::Value::from(1700003600), "refresh_token": serde_json::Value::from("refresh-1") }), "resources": serde_json::json!({ "https://api.example.com": serde_json::json!({ "access_token": serde_json::Value::from("access-2"), "expires_at": serde_json::Value::from(1700003600) }), "https://calendar.example.com": serde_json::json!({}), "https://payroll.example.com": serde_json::json!({ "project": serde_json::Value::from("287456") }) }), "created_at": serde_json::Value::from(1700000000), "last_used": serde_json::Value::from(1700000000) }), "name": serde_json::Value::from("session"), "now": serde_json::Value::from(1700000000), "purpose": serde_json::Value::from("session"), "sealed": serde_json::Value::from("AYdqNb0uu-dJ2dZBHCujumz9OpuAEZ_esZ3J1zmtuGQC4V3Gq_YIigdZgX9WB4jDbx7ekmItdZh7fUWjeeKZIMykfoKglDzNynIFk6pntMR82qQbzyCNulDtuqRZVVqF-JsKhJujZbnxZlmmEvpCwDIqVWV1l-3pRTYw754etN6pZ831TB2Z_wUiFw9svsetOt-HwqMOSxufQqzWLURMo6QtLEkYGVu7iN4xqlhqLY-IPoT-Tx8znBzUvduotZLKAH42Ih488zmv4Bi8UdVc-Zab-tOz900L7a1hxZcIgjJm1sDiVEMiKeOSg3rR4QL06TJvXzHVGaKYVDlJQK2Q-7oBst5sfhiGvdAxMCXeBCZbLjvlQynzioHwvE-D9F3fCNFqs1ATWKWBKN0BBgHmpUR4ezfVYjAYWUMmYgBvRVq_Zd7BBcftTRci7dZqc0Z_fNUWYA8rOqExFSgPNN5FiFHN-R4GF3XEHTMogIjDcwOZ") }), serde_json::json!({ "json": serde_json::Value::Array(vec![serde_json::json!({ "state": serde_json::Value::from("state-1"), "nonce": serde_json::Value::from("nonce-1"), "verifier": serde_json::Value::from("verifier-1"), "return_to": serde_json::Value::from("/home"), "created_at": serde_json::Value::from(1700000000), "resources": serde_json::Value::Array(vec![serde_json::Value::from("https://calendar.example.com"), serde_json::Value::from("https://payroll.example.com")]), "projects": serde_json::json!({ "https://payroll.example.com": serde_json::Value::from("287456") }) })]), "name": serde_json::Value::from("login attempts"), "now": serde_json::Value::from(1700000000), "purpose": serde_json::Value::from("attempt"), "sealed": serde_json::Value::from("AXLntN22yAsJZFqsj0AII_9vcfrxC6Xg0Ft1XGorCjxKz-zJKfpiqobwWJTOyPsowtLEYNU48lebUxwIOw6i4n8WbiHbEDfWO49acFeCisOMMXvulgPQbtrKe61KrCqUdcDGDHZd-0u2qHSSk015n25wul4jYrkodXEQ4rlHXcLG7hbt8X0CNJAdaIBRWAUn_8UHamKFvcyOiM0rpEQI4uS6tYwMJKBnCAcjXSyf4RWptSgrDQ-YiYsbQRh-qn_MGyz7eDWth1o0j9i6d0_rBCCxGy27_a07K5Hb1WyHxtlwJIF7IKp-0xwmFS1gOZj_rBTIjOamiokgqnsIRYfrhs2nkAqK39o") })]), "secret": serde_json::Value::from("0123456789abcdef0123456789abcdef") })
}

mod node_parity {
    use super::*;
    use crate::authorize::ZitadelAssurance as Assurance;
    use serde_json::json;

    #[test]
    fn writes_the_assurance_in_the_form_that_all_libraries_share() {
        let mut one = attempt(0);
        one.assurance = Some(
            Assurance::new()
                .mfa()
                .max_age(Duration::from_secs(2))
                .acr(["x"]),
        );
        let jar = ZitadelAttemptCookie::new(sealer(&"s".repeat(32)), &origin());

        let cookie = jar.write(&[one]).unwrap();
        let plain = sealer(&"s".repeat(32))
            .open("attempt", value(&cookie))
            .unwrap();
        let written: Value = serde_json::from_slice(&plain).unwrap();

        assert_eq!(
            written[0]["assurance"],
            json!({"mfa": true, "maxAgeSeconds": 2, "acrValues": ["x"]})
        );
    }

    #[test]
    fn never_names_another_host_in_next() {
        let request: http::Uri = "https://app.example.com//evil.example".parse().unwrap();

        let page = login_page_url("/login", &request, &ZitadelSignInOptions::new());

        assert_eq!(page, "/login?next=%2Fevil.example");
    }
}
