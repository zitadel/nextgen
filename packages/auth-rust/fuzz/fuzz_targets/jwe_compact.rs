#![no_main]
use std::sync::LazyLock;

use zitadel_auth::jose::{ZitadelDecrypter as _, ZitadelPemDecrypter};

// The key of the test vectors. It protects nothing.
static KEY: LazyLock<ZitadelPemDecrypter> =
    LazyLock::new(|| ZitadelPemDecrypter::from_pem(EC_PRIVATE_KEY_PEM).expect("a key"));

const EC_PRIVATE_KEY_PEM: &str = "-----BEGIN PRIVATE KEY-----\nMIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgY4zq4VEmWxS40SUV\ns4bwqu/MtxjflMDDcQkCGqFe0OChRANCAAT8R6r+7EQA8mpYDrXxKteQU62Wo5ZD\nfAnaJHexKVcwFK0VRDXti/s3aRfpBU3HO/wK6M9Qw0vGSWtIxsyNAp0a\n-----END PRIVATE KEY-----\n";

libfuzzer_sys::fuzz_target!(|data: &[u8]| {
    let runtime = tokio::runtime::Builder::new_current_thread()
        .build()
        .expect("a runtime");
    let _ = runtime.block_on(KEY.decrypt(data));
});
