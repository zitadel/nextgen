use zitadel_auth::identifier::{ZitadelClientId, ZitadelUserId};

fn needs_client_id(_: ZitadelClientId) {}

fn main() {
    let user: ZitadelUserId = "1".parse().unwrap();
    needs_client_id(user);
}
