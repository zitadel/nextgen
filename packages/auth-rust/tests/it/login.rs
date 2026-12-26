use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::login::ZitadelLoginStartOptions;
use zitadel_auth::logout::ZitadelLogoutStartOptions;

use crate::common::{body, cookie_header, get, server, sign_in};

#[tokio::test]
async fn a_user_logs_in_and_out() {
    let server = server().await;
    let auth = server.auth();
    let start = auth
        .login()
        .start(ZitadelLoginStartOptions::new().return_to("/orders"))
        .await
        .unwrap();
    let attempt = cookie_header(&start.cookies);
    let answer = sign_in(&start.location.to_string()).await;

    let callback = format!("/auth/callback?{}", answer.query().unwrap());
    let result = auth
        .login()
        .finish(body(get(&callback, &attempt)))
        .await
        .unwrap();

    assert_eq!(result.session.user_id.as_str(), "ada");
    assert_eq!(result.session.team.as_ref().unwrap().as_str(), "acme");
    assert_eq!(result.return_to, "/orders");
    let again = auth.login().finish(body(get(&callback, &attempt))).await;
    assert!(matches!(
        again,
        Err(ZitadelAuthError::CallbackInvalid { .. })
    ));

    let cookie = cookie_header(&result.cookies);
    let parts = get("/", &cookie).into_parts().0;
    assert!(
        auth.sessions()
            .unwrap()
            .load(&parts)
            .await
            .unwrap()
            .is_some()
    );
    let logout = auth
        .logout()
        .unwrap()
        .start(&parts, ZitadelLogoutStartOptions::new().revoke_tokens())
        .await
        .unwrap();
    assert!(logout.location.to_string().contains("id_token_hint="));
}

#[tokio::test]
async fn an_answer_with_another_state_is_refused() {
    let server = server().await;
    let auth = server.auth();
    let start = auth
        .login()
        .start(ZitadelLoginStartOptions::new())
        .await
        .unwrap();
    let request = get(
        "/auth/callback?code=x&state=y",
        &cookie_header(&start.cookies),
    );

    let result = auth.login().finish(body(request)).await;

    assert!(matches!(
        result,
        Err(ZitadelAuthError::CallbackInvalid { .. })
    ));
}
