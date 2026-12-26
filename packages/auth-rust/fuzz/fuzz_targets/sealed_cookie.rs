#![no_main]
use std::sync::LazyLock;

use zitadel_auth::credential::{ZitadelSealer, ZitadelSecret};

static SEALER: LazyLock<ZitadelSealer> = LazyLock::new(|| {
    ZitadelSealer::new(&[ZitadelSecret::new("a".repeat(32))]).expect("a sealer")
});

libfuzzer_sys::fuzz_target!(|data: &str| {
    let _ = SEALER.open("session", data);
});
