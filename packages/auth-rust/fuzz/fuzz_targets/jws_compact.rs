#![no_main]
use zitadel_auth::jose::ZitadelJwt;

libfuzzer_sys::fuzz_target!(|data: &str| {
    let _ = ZitadelJwt::parse(data);
});
