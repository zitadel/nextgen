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
    let vectors = crate::vectors::load("hosted.json");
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
