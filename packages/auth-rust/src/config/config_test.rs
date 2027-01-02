use super::*;
use crate::auth::ZitadelAuth;

fn full() -> HashMap<&'static str, String> {
    let secrets = format!("{}, {}", "a".repeat(32), "b".repeat(32));
    HashMap::from([
        ("ZITADEL_ISSUER", "https://id.example.com".to_owned()),
        ("ZITADEL_CLIENT_ID", "app".to_owned()),
        (
            "ZITADEL_REDIRECT_URL",
            "https://app.example.com/auth/callback".to_owned(),
        ),
        ("ZITADEL_SECRET", secrets),
        ("ZITADEL_SESSION_IDLE", "60".to_owned()),
        ("ZITADEL_SESSION_MAX", "120".to_owned()),
    ])
}

fn read(variables: &HashMap<&'static str, String>) -> Result<ZitadelAuthConfig> {
    ZitadelAuthConfig::from_env(variables.iter().map(|(k, v)| ((*k).into(), v.into())))
}

fn field(result: Result<impl std::fmt::Debug>) -> String {
    match result {
        Err(ZitadelAuthError::ConfigInvalid { field }) => field.into_owned(),
        other => panic!("{other:?}"),
    }
}

fn with(name: &'static str, value: &str) -> HashMap<&'static str, String> {
    let mut variables = full();
    variables.insert(name, value.to_owned());
    variables
}

fn without(name: &str) -> HashMap<&'static str, String> {
    let mut variables = full();
    variables.remove(name);
    variables
}

fn secrets() -> [ZitadelSecret; 1] {
    [ZitadelSecret::new("s".repeat(32))]
}

fn config() -> ZitadelAuthConfig {
    let issuer: ZitadelIssuer = "https://id.example.com".parse().unwrap();
    ZitadelAuthConfig::new(issuer, "app".parse().unwrap())
}

fn web() -> ZitadelWebLogin {
    let second = ZitadelLifetime::idle(Duration::from_secs(1));
    ZitadelWebLogin::new("https://a.test/cb", secrets(), second).unwrap()
}

mod from_env {
    use super::*;

    #[test]
    fn reads_every_variable() {
        let config = read(&full()).unwrap();
        assert!(config.client_secret.is_none());
        let web = config.web_login.unwrap();
        assert_eq!(web.secrets().len(), 2);
        assert_eq!(web.lifetime().idle, Duration::from_secs(60));
        assert_eq!(web.lifetime().max, Duration::from_secs(120));
    }

    #[test]
    fn a_public_client() {
        assert!(read(&full()).unwrap().client_secret.is_none());
    }

    #[test]
    fn accepts_complete_web_settings() {
        assert!(read(&full()).unwrap().web_login.is_some());
    }

    #[test]
    fn every_secret() {
        let web = read(&full()).unwrap().web_login.unwrap();
        assert_eq!(web.secrets().len(), 2);
        assert_eq!(web.secrets()[1].reveal(), "b".repeat(32));
    }

    #[test]
    fn the_lifetime() {
        let web = read(&full()).unwrap().web_login.unwrap();
        assert_eq!(web.lifetime().max, Duration::from_secs(120));
    }
}

mod from_env_names_the_variable {
    use super::*;

    #[test]
    fn names_the_missing_variable_issuer() {
        assert_eq!(field(read(&without("ZITADEL_ISSUER"))), "ZITADEL_ISSUER");
    }

    #[test]
    fn an_empty_issuer() {
        assert_eq!(field(read(&with("ZITADEL_ISSUER", ""))), "ZITADEL_ISSUER");
    }

    #[test]
    fn an_empty_client_id() {
        assert_eq!(
            field(read(&with("ZITADEL_CLIENT_ID", ""))),
            "ZITADEL_CLIENT_ID"
        );
    }

    #[test]
    fn refuses_a_secret_that_is_set_but_empty() {
        assert_eq!(
            field(read(&with("ZITADEL_CLIENT_SECRET", ""))),
            "ZITADEL_CLIENT_SECRET"
        );
    }

    #[test]
    fn an_idle_time_that_is_no_number() {
        assert_eq!(
            field(read(&with("ZITADEL_SESSION_IDLE", "x"))),
            "ZITADEL_SESSION_IDLE"
        );
    }

    #[test]
    fn a_longest_life_of_zero() {
        assert_eq!(
            field(read(&with("ZITADEL_SESSION_MAX", "0"))),
            "ZITADEL_SESSION_MAX"
        );
    }

    #[test]
    fn a_time_with_a_sign_or_a_leading_zero() {
        for name in ["ZITADEL_SESSION_IDLE", "ZITADEL_SESSION_MAX"] {
            for value in ["+900", "0900"] {
                assert_eq!(field(read(&with(name, value))), name, "{value}");
            }
        }
    }

    #[test]
    fn an_empty_secret_in_the_list() {
        assert_eq!(
            field(read(&with("ZITADEL_SECRET", "a,,b"))),
            "ZITADEL_SECRET"
        );
    }
}

mod from_env_without_a_client {
    use super::*;

    fn issuer_only() -> HashMap<&'static str, String> {
        HashMap::from([("ZITADEL_ISSUER", "https://id.example.com".to_owned())])
    }

    #[test]
    fn needs_no_client_id_to_check_tokens() {
        let config = read(&issuer_only()).unwrap();
        assert_eq!(config.client_id().as_str(), "");
        assert!(!config.is_hosted());
    }

    #[test]
    fn a_client_secret_needs_a_client_id() {
        let mut variables = issuer_only();
        variables.insert("ZITADEL_CLIENT_SECRET", "s".repeat(32));
        assert_eq!(field(read(&variables)), "ZITADEL_CLIENT_ID");
    }

    #[test]
    fn refuses_web_settings_without_a_client_id() {
        let mut variables = issuer_only();
        variables.insert(
            "ZITADEL_REDIRECT_URL",
            "https://app.example.com/cb".to_owned(),
        );
        assert_eq!(field(read(&variables)), "ZITADEL_CLIENT_ID");
    }

    #[test]
    fn an_empty_client_id_is_still_refused() {
        let mut variables = issuer_only();
        variables.insert("ZITADEL_CLIENT_ID", String::new());
        assert_eq!(field(read(&variables)), "ZITADEL_CLIENT_ID");
    }
}

mod validate_web_login {
    use super::*;

    #[test]
    fn names_the_missing_variable_secret() {
        assert_eq!(field(read(&without("ZITADEL_SECRET"))), "ZITADEL_SECRET");
    }

    #[test]
    fn names_the_missing_variable_session_idle() {
        assert_eq!(
            field(read(&without("ZITADEL_SESSION_IDLE"))),
            "ZITADEL_SESSION_IDLE"
        );
    }

    #[test]
    fn names_the_missing_variable_session_max() {
        let got = field(read(&without("ZITADEL_SESSION_MAX")));
        assert_eq!(got, "ZITADEL_SESSION_MAX");
    }

    #[test]
    fn needs_only_two_variables_without_web_login() {
        let mut variables = full();
        variables.retain(|name, _| ["ZITADEL_ISSUER", "ZITADEL_CLIENT_ID"].contains(name));
        assert!(read(&variables).unwrap().web_login.is_none());
    }

    #[test]
    fn names_the_missing_variable_redirect_url() {
        let got = field(read(&without("ZITADEL_REDIRECT_URL")));
        assert_eq!(got, "ZITADEL_REDIRECT_URL");
    }

    #[test]
    fn refuses_an_empty_redirect_address() {
        let second = ZitadelLifetime::idle(Duration::from_secs(1));
        let none = ZitadelWebLogin::new("", secrets(), second);
        assert_eq!(field(none), "redirect_url");
    }

    #[test]
    fn refuses_an_idle_time_of_zero() {
        let web = ZitadelWebLogin::new(
            "https://a.test/cb",
            secrets(),
            ZitadelLifetime::idle(Duration::ZERO),
        );
        assert_eq!(field(web), "lifetime.idle");
    }

    #[test]
    fn refuses_an_http_redirect_address() {
        let web = ZitadelWebLogin::new(
            "http://app.example/cb",
            secrets(),
            ZitadelLifetime::idle(Duration::from_secs(1)),
        );
        assert_eq!(field(web), "redirect_url");
    }

    #[test]
    fn refuses_a_redirect_address_with_a_fragment() {
        let web = ZitadelWebLogin::new(
            "https://app.example/cb#part",
            secrets(),
            ZitadelLifetime::idle(Duration::from_secs(1)),
        );
        assert_eq!(field(web), "redirect_url");
    }

    #[test]
    fn refuses_a_redirect_address_ending_in_a_hash() {
        let web = ZitadelWebLogin::new(
            "https://app.example/cb#",
            secrets(),
            ZitadelLifetime::idle(Duration::from_secs(1)),
        );
        assert_eq!(field(web), "redirect_url");
    }

    #[test]
    fn refuses_a_short_secret() {
        let web = ZitadelWebLogin::new(
            "https://a.test/cb",
            [ZitadelSecret::new("short")],
            ZitadelLifetime::idle(Duration::from_secs(1)),
        );
        assert_eq!(field(web), "secrets");
    }

    #[test]
    fn refuses_a_life_shorter_than_the_idle_time() {
        let backwards = ZitadelLifetime::idle(Duration::from_secs(2)).max(Duration::from_secs(1));
        let web = ZitadelWebLogin::new("https://a.test/cb", secrets(), backwards);
        assert_eq!(field(web), "lifetime.max");
    }
}

mod with_defaults {
    use super::*;

    #[test]
    fn leeway_of_a_minute() {
        assert_eq!(config().leeway, Duration::from_secs(60));
    }

    #[test]
    fn no_web_login() {
        assert!(config().web_login.is_none());
    }

    #[test]
    fn keeps_a_leeway_of_0() {
        assert_eq!(config().leeway(Duration::ZERO).leeway, Duration::ZERO);
    }

    #[cfg(all(feature = "tokio", feature = "reqwest"))]
    #[test]
    fn keeps_a_leeway_of_5_minutes() {
        let longest = config().leeway(Duration::from_secs(300));
        assert!(ZitadelAuth::builder(longest).build().is_ok());
    }

    #[cfg(all(feature = "tokio", feature = "reqwest"))]
    #[test]
    fn a_longer_leeway_is_refused() {
        let longer = config().leeway(Duration::from_secs(301));
        let built = ZitadelAuth::builder(longer).build().map(|_| ());
        assert_eq!(field(built), "leeway");
    }

    #[test]
    fn mfa_values() {
        assert_eq!(ZitadelAuth::builder(config()).mfa_values, ["mfa"]);
    }

    #[test]
    fn fills_the_leeway_and_the_return_address() {
        assert_eq!(config().leeway, Duration::from_secs(60));
        assert_eq!(web().default_return_to, "/");
    }

    #[test]
    fn refuses_a_foreign_return_address() {
        let refused = web().default_return_to("//evil.example");
        assert_eq!(field(refused), "default_return_to");
    }

    #[test]
    fn refuses_a_wrong_issuer() {
        assert_eq!(
            field("http://id.example.com".parse::<ZitadelIssuer>()),
            "issuer"
        );
    }

    #[test]
    fn refuses_an_empty_client_id() {
        assert_eq!(field("".parse::<ZitadelClientId>()), "client_id");
    }
}

fn hosted_variables() -> HashMap<&'static str, String> {
    HashMap::from([
        ("ZITADEL_URL", "https://id.example.com".to_owned()),
        ("ZITADEL_PROJECT_ID", "abc".to_owned()),
        ("ZITADEL_PROJECT_SECRET", "x".to_owned()),
    ])
}

fn hosted() -> ZitadelAuthConfig {
    read(&hosted_variables()).unwrap()
}

#[test]
fn hosted_settings_from_env() {
    let config = hosted();
    assert!(config.is_hosted());
    assert_eq!(config.issuer().as_str(), "https://id.example.com");
    assert_eq!(config.project_id().unwrap().as_str(), "abc");
    for name in ["ZITADEL_URL", "ZITADEL_PROJECT_SECRET"] {
        let mut variables = hosted_variables();
        variables.remove(name);
        assert_eq!(field(read(&variables)), name);
    }
}

#[test]
fn a_client_id_keeps_the_oidc_settings() {
    let mut variables = hosted_variables();
    variables.extend(full());
    assert!(!read(&variables).unwrap().is_hosted());
}

#[test]
fn hosted_defaults() {
    let config = hosted();
    assert_eq!(config.login_path, "/login");
    assert_eq!(config.proxy_timeout, Duration::from_secs(5));
    assert!(!config.trust_forwarded_headers);
    config.check_hosted().unwrap();
    let mut without_secret = hosted();
    without_secret.project_secret = Some(ZitadelSecret::new(""));
    assert_eq!(field(without_secret.check_hosted()), "project_secret");
    let slow = hosted().proxy_timeout(Duration::ZERO);
    assert_eq!(field(slow.check_hosted()), "proxy_timeout");
    let odd = hosted().sign_in(ZitadelSignInOptions::new().flow_purpose("other"));
    assert_eq!(field(odd.check_hosted()), "flow_purpose");
    let away = hosted().default_return_to("//evil.test");
    assert_eq!(field(away.check_hosted()), "default_return_to");
}

#[test]
fn hosted_needs_no_web_secret_with_a_redirect_address() {
    let config =
        hosted().redirect_url(Url::parse("https://app.example.com/auth/callback").unwrap());
    config.check_hosted().unwrap();
}

#[test]
fn login_path_vectors() {
    for (kind, valid) in [("valid", true), ("invalid", false)] {
        for case in json_hosted()
            .pointer(&format!("/loginPaths/{kind}"))
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let path = case.as_str().unwrap();
            let result = hosted().login_path(path).check_hosted();
            assert_eq!(result.is_ok(), valid, "{path:?}");
        }
    }
}

#[test]
fn sign_in_option_vectors() {
    for (kind, valid) in [("valid", true), ("invalid", false)] {
        for case in json_hosted()
            .pointer(&format!("/signInOptions/{kind}"))
            .expect("a section")
            .as_array()
            .expect("a list")
            .clone()
        {
            let text = |name: &str| case[name].as_str().unwrap_or_default();
            let options = ZitadelSignInOptions::new()
                .account_name(text("accountName"))
                .flow_purpose(text("flowPurpose"))
                .team_id(text("teamId"));
            assert_eq!(options.validate().is_ok(), valid, "{case}");
        }
    }
}

fn json_hosted() -> serde_json::Value {
    serde_json::json!({ "description": serde_json::Value::from("Hosted mode. The project is abc and the login page is /login unless a case says otherwise. Compare the query of a redirect as parameters, not as text."), "loginPaths": serde_json::json!({ "valid": serde_json::Value::Array(vec![serde_json::Value::from("/login"), serde_json::Value::from("/auth/sign-in"), serde_json::Value::from("/login/"), serde_json::Value::from("/login?lang=de"), serde_json::Value::from("/a.b/login")]), "invalid": serde_json::Value::Array(vec![serde_json::Value::from(""), serde_json::Value::from("login"), serde_json::Value::from("//evil.example"), serde_json::Value::from("https://evil.example/login"), serde_json::Value::from("/\\evil.example"), serde_json::Value::from("/a//b"), serde_json::Value::from("/../admin"), serde_json::Value::from("/a/%2e%2e/b"), serde_json::Value::from("/./login"), serde_json::Value::from("/\tlogin"), serde_json::Value::from("/log\nin")]) }), "signInOptions": serde_json::json!({ "valid": serde_json::Value::Array(vec![serde_json::json!({}), serde_json::json!({ "accountName": serde_json::Value::from("ada@example.com"), "flowPurpose": serde_json::Value::from("reauth"), "teamId": serde_json::Value::from("acme") }), serde_json::json!({ "flowPurpose": serde_json::Value::from("link_account") })]), "invalid": serde_json::Value::Array(vec![serde_json::json!({ "flowPurpose": serde_json::Value::from("other") }), serde_json::json!({ "accountName": serde_json::Value::from("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") }), serde_json::json!({ "accountName": serde_json::Value::from("a\u{0}b") }), serde_json::json!({ "accountName": serde_json::Value::from("a\u{202e}b") }), serde_json::json!({ "teamId": serde_json::Value::from("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") }), serde_json::json!({ "teamId": serde_json::Value::from("a\nb") })]) }), "loginRedirects": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("next holds the path and the query"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/reports?tab=open"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/reports?tab=open") }) }), serde_json::json!({ "name": serde_json::Value::from("sign-in options go beside next"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/a"), "options": serde_json::json!({ "accountName": serde_json::Value::from("ada@example.com"), "flowPurpose": serde_json::Value::from("reauth"), "teamId": serde_json::Value::from("acme") }), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/a"), "account_name": serde_json::Value::from("ada@example.com"), "flow_purpose": serde_json::Value::from("reauth"), "team_id": serde_json::Value::from("acme") }) }), serde_json::json!({ "name": serde_json::Value::from("an earlier next is not nested"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/a?next=%2Fb&x=1"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/a?x=1") }) }), serde_json::json!({ "name": serde_json::Value::from("the login path keeps its query but not its next"), "loginPath": serde_json::Value::from("/login?lang=de&next=%2Fz"), "request": serde_json::Value::from("/a"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "lang": serde_json::Value::from("de"), "next": serde_json::Value::from("/a") }) })]), "pendingSignIn": serde_json::json!({ "pending": serde_json::Value::Array(vec![serde_json::Value::from("auth_request=1"), serde_json::Value::from("flow=abc"), serde_json::Value::from("flow="), serde_json::Value::from("flow_purpose=profiling"), serde_json::Value::from("flow_purpose=reauth"), serde_json::Value::from("flow_purpose=link_account")]), "none": serde_json::Value::Array(vec![serde_json::Value::from(""), serde_json::Value::from("flow_purpose=login"), serde_json::Value::from("flow_purpose=register"), serde_json::Value::from("flow_purpose=recovery"), serde_json::Value::from("next=%2Fa")]) }), "probe": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("live"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abc"), "user_id": serde_json::Value::from("ada"), "user": serde_json::json!({ "identifier": serde_json::Value::from("ada@example.com"), "identifier_property": serde_json::Value::from("email"), "display": serde_json::Value::from("Ada") }) }), "verdict": serde_json::Value::from("live") }), serde_json::json!({ "name": serde_json::Value::from("unauthorized"), "status": serde_json::Value::from(401), "body": serde_json::json!({ "code": serde_json::Value::from("auth.unauthorized") }), "verdict": serde_json::Value::from("refused") }), serde_json::json!({ "name": serde_json::Value::from("session not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({ "code": serde_json::Value::from("sess.not_found") }), "verdict": serde_json::Value::from("refused") }), serde_json::json!({ "name": serde_json::Value::from("route not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({ "code": serde_json::Value::from("req.not_found") }), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("bare not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("another project"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "code": serde_json::Value::from("sess.project_mismatch") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("forbidden"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "code": serde_json::Value::from("auth.forbidden") }), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("answer of another project"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abcd"), "user_id": serde_json::Value::from("ada") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("no user"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abc") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("not JSON"), "status": serde_json::Value::from(200), "body": serde_json::Value::from("<html>"), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("server error"), "status": serde_json::Value::from(500), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("rate limit"), "status": serde_json::Value::from(429), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") })]), "cookieNames": serde_json::Value::Array(vec![serde_json::json!({ "project": serde_json::Value::from("abc"), "secure": serde_json::Value::Bool(true), "name": serde_json::Value::from("__Host-zitadel_session_abc"), "shared": serde_json::Value::from("__Host-zitadel_session") }), serde_json::json!({ "project": serde_json::Value::from("abc"), "secure": serde_json::Value::Bool(false), "name": serde_json::Value::from("zitadel_session_abc"), "shared": serde_json::Value::from("zitadel_session") }), serde_json::json!({ "project": serde_json::Value::from("a b;c"), "secure": serde_json::Value::Bool(true), "name": serde_json::Value::from("__Host-zitadel_session_a%20b%3Bc"), "shared": serde_json::Value::from("__Host-zitadel_session") })]), "proxyPaths": serde_json::json!({ "forwarded": serde_json::Value::Array(vec![serde_json::Value::from("/__nextgen/api/v1/projects/abc/sessions/me"), serde_json::Value::from("/__nextgen/idp/google/callback"), serde_json::Value::from("/__nextgen/oauth/abc"), serde_json::Value::from("/__nextgen/oauth/abc/token"), serde_json::Value::from("/__nextgen/oauth/abc/.well-known/openid-configuration"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth/abc"), serde_json::Value::from("/__nextgen/.well-known/openid-configuration/oauth/abc"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abc")]), "refused": serde_json::Value::Array(vec![serde_json::Value::from("/__nextgen/oauth"), serde_json::Value::from("/__nextgen/oauth/abcd"), serde_json::Value::from("/__nextgen/oauth/abcd/token"), serde_json::Value::from("/__nextgen/oauth/ab"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth/abcd"), serde_json::Value::from("/__nextgen/.well-known/openid-configuration/oauth/abcd"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abcd"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth"), serde_json::Value::from("/__nextgen/%6Fauth/abc/token"), serde_json::Value::from("/__nextgen/oauth/abc/../abcd/token"), serde_json::Value::from("/__nextgen/oauth/abc%2F..%2Fabcd"), serde_json::Value::from("/__nextgen/admin")]) }), "forwardedFor": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("not trusted"), "trust": serde_json::Value::Bool(false), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from("203.0.113.9"), "forwarded": serde_json::Value::from("192.0.2.1") }), serde_json::json!({ "name": serde_json::Value::from("trusted"), "trust": serde_json::Value::Bool(true), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from("203.0.113.9"), "forwarded": serde_json::Value::from("203.0.113.9, 192.0.2.1") }), serde_json::json!({ "name": serde_json::Value::from("trusted without a chain"), "trust": serde_json::Value::Bool(true), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from(""), "forwarded": serde_json::Value::from("192.0.2.1") })]), "meReads": serde_json::json!({ "profile": serde_json::Value::from("/api/v1/projects/abc/users/me"), "userSchema": serde_json::Value::from("/api/v1/projects/abc/users/me/schema"), "sessionDetails": serde_json::Value::from("/api/v1/projects/abc/sessions/me"), "sessions": serde_json::Value::from("/api/v1/projects/abc/users/me/sessions"), "passkeys": serde_json::Value::from("/api/v1/projects/abc/users/me/passkeys"), "identityLinks": serde_json::Value::from("/api/v1/projects/abc/users/me/identity_links"), "consents": serde_json::Value::from("/api/v1/projects/abc/users/me/consents"), "passwordState": serde_json::Value::from("/api/v1/projects/abc/users/me/password"), "accessTokens": serde_json::Value::from("/api/v1/platform/users/me/personal_access_tokens"), "teams": serde_json::Value::from("/api/v1/projects/abc/users/me/teams") }) })
}
