//! The test data that the four libraries share.

use std::fmt;
use std::io::Write as _;
use std::ops::Deref;

use serde_json::Value;

pub(crate) fn load(name: &str) -> Value {
    let file = format!(
        "{}/../auth-testdata/vectors/{name}",
        env!("CARGO_MANIFEST_DIR")
    );
    serde_json::from_slice(&std::fs::read(&file).expect("the file is there")).expect("it is JSON")
}

/// One entry of a list of a shared file. [`Case::passed`] records that the test ran it, which
/// `auth-testdata/parity.test.mjs` checks.
pub(crate) struct Case {
    id: String,
    value: Value,
}

impl Case {
    /// Records the case. Call it after the last assertion about the case.
    pub(crate) fn passed(&self) {
        let folder = concat!(env!("CARGO_MANIFEST_DIR"), "/test-output");
        std::fs::create_dir_all(folder).expect("the folder");
        let mut record = std::fs::OpenOptions::new()
            .append(true)
            .create(true)
            .open(format!("{folder}/vectors.txt"))
            .expect("the record opens");
        // One write of the whole line, as tests run at the same time.
        record
            .write_all(format!("{}\n", self.id).as_bytes())
            .expect("the record is written");
    }
}

impl Deref for Case {
    type Target = Value;

    fn deref(&self) -> &Value {
        &self.value
    }
}

impl fmt::Display for Case {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        self.value.fmt(f)
    }
}

/// The list at the dotted path `section` of a shared file, such as `loginPaths.valid`.
pub(crate) fn cases(file: &str, section: &str) -> Vec<Case> {
    let shared = load(file);
    let list = section.split('.').fold(&shared, |value, key| &value[key]);
    list.as_array()
        .expect("a list")
        .iter()
        .enumerate()
        .map(|(index, value)| {
            let name = value["name"].as_str();
            let id = name.map_or_else(|| index.to_string(), str::to_owned);
            Case {
                id: format!("{file}#{section}/{id}"),
                value: value.clone(),
            }
        })
        .collect()
}
