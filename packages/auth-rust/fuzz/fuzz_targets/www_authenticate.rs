#![no_main]
use zitadel_auth::failure::ZitadelChallenge;

libfuzzer_sys::fuzz_target!(|data: &str| {
    let _ = ZitadelChallenge::parse(data.split('\n'));
});
