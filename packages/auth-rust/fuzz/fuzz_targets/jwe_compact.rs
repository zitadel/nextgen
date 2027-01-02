#![no_main]
use std::sync::LazyLock;

use p256::pkcs8::{EncodePrivateKey as _, LineEnding};
use zitadel_auth::jose::{ZitadelDecrypter as _, ZitadelPemDecrypter};

static KEY: LazyLock<ZitadelPemDecrypter> = LazyLock::new(|| {
    let key = loop {
        let mut bytes = [0_u8; 32];
        getrandom::fill(&mut bytes).expect("the system random source works");
        if let Ok(key) = p256::SecretKey::from_slice(&bytes) {
            break key;
        }
    };
    let pem = key.to_pkcs8_pem(LineEnding::LF).expect("a key encodes");
    ZitadelPemDecrypter::from_pem(&pem).expect("a key")
});

libfuzzer_sys::fuzz_target!(|data: &[u8]| {
    let runtime = tokio::runtime::Builder::new_current_thread()
        .build()
        .expect("a runtime");
    let _ = runtime.block_on(KEY.decrypt(data));
});
