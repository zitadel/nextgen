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
    fn a_public_client() {
        assert!(read(&full()).unwrap().client_secret.is_none());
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
    fn an_empty_client_secret() {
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
    fn an_empty_secret_in_the_list() {
        assert_eq!(
            field(read(&with("ZITADEL_SECRET", "a,,b"))),
            "ZITADEL_SECRET"
        );
    }
}

mod validate_web_login {
    use super::*;

    #[test]
    fn needs_secrets() {
        assert_eq!(field(read(&without("ZITADEL_SECRET"))), "ZITADEL_SECRET");
    }

    #[test]
    fn needs_an_idle_time() {
        assert_eq!(
            field(read(&without("ZITADEL_SESSION_IDLE"))),
            "ZITADEL_SESSION_IDLE"
        );
    }

    #[test]
    fn needs_a_longest_life() {
        let got = field(read(&without("ZITADEL_SESSION_MAX")));
        assert_eq!(got, "ZITADEL_SESSION_MAX");
    }

    #[test]
    fn is_off_without_any_setting_of_it() {
        let mut variables = full();
        variables.retain(|name, _| ["ZITADEL_ISSUER", "ZITADEL_CLIENT_ID"].contains(name));
        assert!(read(&variables).unwrap().web_login.is_none());
    }

    #[test]
    fn needs_a_redirect_address_next_to_the_other_settings() {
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
    fn leeway_can_be_zero() {
        assert_eq!(config().leeway(Duration::ZERO).leeway, Duration::ZERO);
    }

    #[test]
    fn mfa_values() {
        assert_eq!(ZitadelAuth::builder(config()).mfa_values, ["mfa"]);
    }

    #[test]
    fn return_to_the_root() {
        assert_eq!(web().default_return_to, "/");
    }

    #[test]
    fn refuses_a_foreign_return_address() {
        let refused = web().default_return_to("//evil.example");
        assert_eq!(field(refused), "default_return_to");
    }

    #[test]
    fn refuses_a_plain_http_issuer() {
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
fn login_path_vectors() {
    for (kind, valid) in [("valid", true), ("invalid", false)] {
        for case in crate::vectors::cases("hosted.json", &format!("loginPaths.{kind}")) {
            let path = case.as_str().unwrap();
            let result = hosted().login_path(path).check_hosted();
            assert_eq!(result.is_ok(), valid, "{path:?}");
            case.passed();
        }
    }
}

#[test]
fn sign_in_option_vectors() {
    for (kind, valid) in [("valid", true), ("invalid", false)] {
        for case in crate::vectors::cases("hosted.json", &format!("signInOptions.{kind}")) {
            let text = |name: &str| case[name].as_str().unwrap_or_default();
            let options = ZitadelSignInOptions::new()
                .account_name(text("accountName"))
                .flow_purpose(text("flowPurpose"))
                .team_id(text("teamId"));
            assert_eq!(options.validate().is_ok(), valid, "{case}");
            case.passed();
        }
    }
}
