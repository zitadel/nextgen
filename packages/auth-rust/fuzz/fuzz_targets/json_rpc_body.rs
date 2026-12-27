#![no_main]
libfuzzer_sys::fuzz_target!(|data: &[u8]| {
    zitadel_auth::policy::fuzz_json_rpc(data);
});
