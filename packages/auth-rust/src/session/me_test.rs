use crate::session::source_tests::{OWN, Zitadel, carrying};
use crate::session::{ZitadelMe, ZitadelUserSession};

/// The reads of the user of a live session, without the call that loaded it.
async fn reads(zitadel: &Zitadel) -> ZitadelMe {
    let hosted = zitadel.hosted();
    let session = hosted.probe(&carrying(&[(OWN, "tok")])).await.unwrap().0;
    zitadel.forget();
    hosted.me(&session.unwrap()).unwrap()
}

#[tokio::test]
async fn me_read_vectors() {
    let zitadel = Zitadel::live();
    let me = reads(&zitadel).await;
    let vectors = json_hosted();
    let wanted = vectors["meReads"].as_object().unwrap();
    assert_eq!(wanted.len(), 10);
    for (name, path) in wanted {
        zitadel.forget();
        let document = match name.as_str() {
            "profile" => me.profile(&[]).await,
            "userSchema" => me.user_schema(&[]).await,
            "sessionDetails" => me.session_details(&[]).await,
            "sessions" => me.sessions(&[]).await,
            "passkeys" => me.passkeys(&[]).await,
            "identityLinks" => me.identity_links(&[]).await,
            "consents" => me.consents(&[]).await,
            "passwordState" => me.password_state(&[]).await,
            "accessTokens" => me.access_tokens(&[]).await,
            "teams" => me.teams(&[]).await,
            other => panic!("{other}"),
        };
        assert!(document.is_ok(), "{name}");
        assert_eq!(zitadel.calls(), [format!("GET {}", path.as_str().unwrap())]);
    }
}

#[tokio::test]
async fn me_sends_the_query_and_the_named_project() {
    let zitadel = Zitadel::live();
    let me = reads(&zitadel).await;

    me.sessions(&[("limit", "2"), ("project_id", "other")])
        .await
        .unwrap();

    assert_eq!(
        zitadel.calls(),
        ["GET /api/v1/projects/other/users/me/sessions?limit=2"]
    );
}

#[tokio::test]
async fn me_fails_when_the_server_refuses() {
    let zitadel = Zitadel::live();
    let me = reads(&zitadel).await;
    for (status, code) in [
        (401, "server_refused"),
        (502, "server_unavailable"),
        (429, "server_unavailable"),
    ] {
        zitadel.set_status(status);
        let error = me.profile(&[]).await.unwrap_err();
        assert_eq!(error.code().as_str(), code);
    }
    zitadel.set_status(403);
    zitadel.set_body(r#"{"error":"denied","error_description":"not yours"}"#);
    let error = me.profile(&[]).await.unwrap_err();
    let crate::failure::ZitadelAuthError::ServerRefused {
        server_error,
        server_description,
        ..
    } = error
    else {
        panic!("{error}");
    };
    assert_eq!(server_error.as_deref(), Some("denied"));
    assert_eq!(server_description.as_deref(), Some("not yours"));
}

#[test]
fn me_needs_a_session() {
    let tokens =
        crate::grant::ZitadelTokenSet::new(crate::credential::ZitadelAccessToken::new(""), 0);
    let session = ZitadelUserSession::new("s".parse().unwrap(), "ada".parse().unwrap(), tokens, 0);

    assert!(Zitadel::live().hosted().me(&session).is_none());
}

fn json_hosted() -> serde_json::Value {
    serde_json::json!({ "description": serde_json::Value::from("Hosted mode. The project is abc and the login page is /login unless a case says otherwise. Compare the query of a redirect as parameters, not as text."), "loginPaths": serde_json::json!({ "valid": serde_json::Value::Array(vec![serde_json::Value::from("/login"), serde_json::Value::from("/auth/sign-in"), serde_json::Value::from("/login/"), serde_json::Value::from("/login?lang=de"), serde_json::Value::from("/a.b/login")]), "invalid": serde_json::Value::Array(vec![serde_json::Value::from(""), serde_json::Value::from("login"), serde_json::Value::from("//evil.example"), serde_json::Value::from("https://evil.example/login"), serde_json::Value::from("/\\evil.example"), serde_json::Value::from("/a//b"), serde_json::Value::from("/../admin"), serde_json::Value::from("/a/%2e%2e/b"), serde_json::Value::from("/./login"), serde_json::Value::from("/\tlogin"), serde_json::Value::from("/log\nin")]) }), "signInOptions": serde_json::json!({ "valid": serde_json::Value::Array(vec![serde_json::json!({}), serde_json::json!({ "accountName": serde_json::Value::from("ada@example.com"), "flowPurpose": serde_json::Value::from("reauth"), "teamId": serde_json::Value::from("acme") }), serde_json::json!({ "flowPurpose": serde_json::Value::from("link_account") })]), "invalid": serde_json::Value::Array(vec![serde_json::json!({ "flowPurpose": serde_json::Value::from("other") }), serde_json::json!({ "accountName": serde_json::Value::from("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") }), serde_json::json!({ "accountName": serde_json::Value::from("a\u{0}b") }), serde_json::json!({ "accountName": serde_json::Value::from("a\u{202e}b") }), serde_json::json!({ "teamId": serde_json::Value::from("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa") }), serde_json::json!({ "teamId": serde_json::Value::from("a\nb") })]) }), "loginRedirects": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("next holds the path and the query"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/reports?tab=open"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/reports?tab=open") }) }), serde_json::json!({ "name": serde_json::Value::from("sign-in options go beside next"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/a"), "options": serde_json::json!({ "accountName": serde_json::Value::from("ada@example.com"), "flowPurpose": serde_json::Value::from("reauth"), "teamId": serde_json::Value::from("acme") }), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/a"), "account_name": serde_json::Value::from("ada@example.com"), "flow_purpose": serde_json::Value::from("reauth"), "team_id": serde_json::Value::from("acme") }) }), serde_json::json!({ "name": serde_json::Value::from("an earlier next is not nested"), "loginPath": serde_json::Value::from("/login"), "request": serde_json::Value::from("/a?next=%2Fb&x=1"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "next": serde_json::Value::from("/a?x=1") }) }), serde_json::json!({ "name": serde_json::Value::from("the login path keeps its query but not its next"), "loginPath": serde_json::Value::from("/login?lang=de&next=%2Fz"), "request": serde_json::Value::from("/a"), "options": serde_json::json!({}), "path": serde_json::Value::from("/login"), "query": serde_json::json!({ "lang": serde_json::Value::from("de"), "next": serde_json::Value::from("/a") }) })]), "pendingSignIn": serde_json::json!({ "pending": serde_json::Value::Array(vec![serde_json::Value::from("auth_request=1"), serde_json::Value::from("flow=abc"), serde_json::Value::from("flow="), serde_json::Value::from("flow_purpose=profiling"), serde_json::Value::from("flow_purpose=reauth"), serde_json::Value::from("flow_purpose=link_account")]), "none": serde_json::Value::Array(vec![serde_json::Value::from(""), serde_json::Value::from("flow_purpose=login"), serde_json::Value::from("flow_purpose=register"), serde_json::Value::from("flow_purpose=recovery"), serde_json::Value::from("next=%2Fa")]) }), "probe": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("live"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abc"), "user_id": serde_json::Value::from("ada"), "user": serde_json::json!({ "identifier": serde_json::Value::from("ada@example.com"), "identifier_property": serde_json::Value::from("email"), "display": serde_json::Value::from("Ada") }) }), "verdict": serde_json::Value::from("live") }), serde_json::json!({ "name": serde_json::Value::from("unauthorized"), "status": serde_json::Value::from(401), "body": serde_json::json!({ "code": serde_json::Value::from("auth.unauthorized") }), "verdict": serde_json::Value::from("refused") }), serde_json::json!({ "name": serde_json::Value::from("session not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({ "code": serde_json::Value::from("sess.not_found") }), "verdict": serde_json::Value::from("refused") }), serde_json::json!({ "name": serde_json::Value::from("route not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({ "code": serde_json::Value::from("req.not_found") }), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("bare not found"), "status": serde_json::Value::from(404), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("another project"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "code": serde_json::Value::from("sess.project_mismatch") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("forbidden"), "status": serde_json::Value::from(403), "body": serde_json::json!({ "code": serde_json::Value::from("auth.forbidden") }), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("answer of another project"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abcd"), "user_id": serde_json::Value::from("ada") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("no user"), "status": serde_json::Value::from(200), "body": serde_json::json!({ "session_id": serde_json::Value::from("s"), "project_id": serde_json::Value::from("abc") }), "verdict": serde_json::Value::from("anonymous") }), serde_json::json!({ "name": serde_json::Value::from("not JSON"), "status": serde_json::Value::from(200), "body": serde_json::Value::from("<html>"), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("server error"), "status": serde_json::Value::from(500), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") }), serde_json::json!({ "name": serde_json::Value::from("rate limit"), "status": serde_json::Value::from(429), "body": serde_json::json!({}), "verdict": serde_json::Value::from("undecided") })]), "cookieNames": serde_json::Value::Array(vec![serde_json::json!({ "project": serde_json::Value::from("abc"), "secure": serde_json::Value::Bool(true), "name": serde_json::Value::from("__Host-zitadel_session_abc"), "shared": serde_json::Value::from("__Host-zitadel_session") }), serde_json::json!({ "project": serde_json::Value::from("abc"), "secure": serde_json::Value::Bool(false), "name": serde_json::Value::from("zitadel_session_abc"), "shared": serde_json::Value::from("zitadel_session") }), serde_json::json!({ "project": serde_json::Value::from("a b;c"), "secure": serde_json::Value::Bool(true), "name": serde_json::Value::from("__Host-zitadel_session_a%20b%3Bc"), "shared": serde_json::Value::from("__Host-zitadel_session") })]), "proxyPaths": serde_json::json!({ "forwarded": serde_json::Value::Array(vec![serde_json::Value::from("/__nextgen/api/v1/projects/abc/sessions/me"), serde_json::Value::from("/__nextgen/idp/google/callback"), serde_json::Value::from("/__nextgen/oauth/abc"), serde_json::Value::from("/__nextgen/oauth/abc/token"), serde_json::Value::from("/__nextgen/oauth/abc/.well-known/openid-configuration"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth/abc"), serde_json::Value::from("/__nextgen/.well-known/openid-configuration/oauth/abc"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abc")]), "refused": serde_json::Value::Array(vec![serde_json::Value::from("/__nextgen/oauth"), serde_json::Value::from("/__nextgen/oauth/abcd"), serde_json::Value::from("/__nextgen/oauth/abcd/token"), serde_json::Value::from("/__nextgen/oauth/ab"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth/abcd"), serde_json::Value::from("/__nextgen/.well-known/openid-configuration/oauth/abcd"), serde_json::Value::from("/__nextgen/.well-known/oauth-authorization-server/oauth"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abcd"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth/abc/x"), serde_json::Value::from("/.well-known/oauth-authorization-server/__nextgen/oauth"), serde_json::Value::from("/__nextgen/%6Fauth/abc/token"), serde_json::Value::from("/__nextgen/oauth/abc/../abcd/token"), serde_json::Value::from("/__nextgen/oauth/abc%2F..%2Fabcd"), serde_json::Value::from("/__nextgen/admin")]) }), "forwardedFor": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("not trusted"), "trust": serde_json::Value::Bool(false), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from("203.0.113.9"), "forwarded": serde_json::Value::from("192.0.2.1") }), serde_json::json!({ "name": serde_json::Value::from("trusted"), "trust": serde_json::Value::Bool(true), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from("203.0.113.9"), "forwarded": serde_json::Value::from("203.0.113.9, 192.0.2.1") }), serde_json::json!({ "name": serde_json::Value::from("trusted without a chain"), "trust": serde_json::Value::Bool(true), "peer": serde_json::Value::from("192.0.2.1"), "sent": serde_json::Value::from(""), "forwarded": serde_json::Value::from("192.0.2.1") })]), "meReads": serde_json::json!({ "profile": serde_json::Value::from("/api/v1/projects/abc/users/me"), "userSchema": serde_json::Value::from("/api/v1/projects/abc/users/me/schema"), "sessionDetails": serde_json::Value::from("/api/v1/projects/abc/sessions/me"), "sessions": serde_json::Value::from("/api/v1/projects/abc/users/me/sessions"), "passkeys": serde_json::Value::from("/api/v1/projects/abc/users/me/passkeys"), "identityLinks": serde_json::Value::from("/api/v1/projects/abc/users/me/identity_links"), "consents": serde_json::Value::from("/api/v1/projects/abc/users/me/consents"), "passwordState": serde_json::Value::from("/api/v1/projects/abc/users/me/password"), "accessTokens": serde_json::Value::from("/api/v1/platform/users/me/personal_access_tokens"), "teams": serde_json::Value::from("/api/v1/projects/abc/users/me/teams") }) })
}
