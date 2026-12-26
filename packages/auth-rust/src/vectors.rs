//! The test data that the four libraries share.

use serde_json::Value;

pub(crate) fn load(name: &str) -> Value {
    let file = format!(
        "{}/../auth-testdata/vectors/{name}",
        env!("CARGO_MANIFEST_DIR")
    );
    serde_json::from_slice(&std::fs::read(&file).expect("the file is there")).expect("it is JSON")
}
