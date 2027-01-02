use zitadel_auth::credential::{ZitadelAccessToken, ZitadelIdToken};

fn needs_id_token(_: ZitadelIdToken) {}

fn main() {
    needs_id_token(ZitadelAccessToken::new("token"));
}
