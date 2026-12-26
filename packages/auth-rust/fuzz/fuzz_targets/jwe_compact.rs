#![no_main]
use std::sync::LazyLock;

use zitadel_auth::jose::{ZitadelDecrypter as _, ZitadelPemDecrypter};

// The key of the test vectors. It protects nothing.
static KEY: LazyLock<ZitadelPemDecrypter> = LazyLock::new(|| {
    let vectors: serde_json::Value =
        serde_json::from_str(include_str!("../../../auth-testdata/vectors/jwe.json")).expect("vectors");
    let pem = vectors["ecPrivateKeyPem"].as_str().expect("a key");
    ZitadelPemDecrypter::from_pem(pem).expect("a key")
});

libfuzzer_sys::fuzz_target!(|data: &[u8]| {
    let runtime = tokio::runtime::Builder::new_current_thread()
        .build()
        .expect("a runtime");
    let _ = runtime.block_on(KEY.decrypt(data));
});
