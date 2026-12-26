#![no_main]
libfuzzer_sys::fuzz_target!(|data: &[u8]| {
    zitadel_auth::mcp::fuzz_json_rpc(data);
});
