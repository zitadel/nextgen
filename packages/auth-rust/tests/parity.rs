//! The values that all libraries share, and the public names of this one, are those of
//! `auth-testdata/parity.json`. After a wanted change of the names, run the test with
//! `PARITY_UPDATE=1`. It writes only the `rust` section.

use std::collections::{BTreeMap, BTreeSet};
use std::path::{Path, PathBuf};

use serde_json::Value;

fn root() -> PathBuf {
    PathBuf::from(env!("CARGO_MANIFEST_DIR"))
}

fn parity_file() -> PathBuf {
    root().join("../auth-testdata/parity.json")
}

fn json(path: &Path) -> Value {
    serde_json::from_slice(&std::fs::read(path).unwrap()).unwrap()
}

fn shared() -> Value {
    json(&parity_file())["shared"].clone()
}

fn strings(value: &Value) -> BTreeSet<String> {
    value
        .as_array()
        .unwrap()
        .iter()
        .map(|item| item.as_str().unwrap().to_owned())
        .collect()
}

/// A file of unit tests, which declares no public name.
fn is_test(path: &Path) -> bool {
    let name = path.file_stem().unwrap().to_string_lossy();
    name.ends_with("_test") || name.ends_with("_tests")
}

fn sources(directory: &Path) -> Vec<PathBuf> {
    let mut files = Vec::new();
    for entry in std::fs::read_dir(directory).unwrap() {
        let path = entry.unwrap().path();
        if path.is_dir() {
            files.extend(sources(&path));
        } else if path.extension().is_some_and(|e| e == "rs") && !is_test(&path) {
            files.push(path);
        }
    }
    files.sort();
    files
}

/// The text of a file before its tests.
fn code(path: &Path) -> String {
    let text = std::fs::read_to_string(path).unwrap();
    text.split_once("mod tests {")
        .map_or(text.as_str(), |(before, _)| before)
        .to_owned()
}

/// The name that a line declares as public. `rustfmt` keeps top level items at the start of
/// the line, and the names that a macro declares are on their own indented line.
fn declared(line: &str, in_macro: bool) -> Option<&str> {
    let end = |text: &str| {
        text.find(|c: char| !c.is_ascii_alphanumeric() && c != '_')
            .unwrap_or(text.len())
    };
    if in_macro {
        let name = line.strip_prefix("    ")?;
        let name = name.strip_suffix(',').unwrap_or(name);
        return (name.starts_with("Zitadel") && end(name) == name.len()).then_some(name);
    }
    let rest = line.strip_prefix("pub ")?;
    let rest = rest.strip_prefix("async ").unwrap_or(rest);
    let rest = [
        "const fn ",
        "struct ",
        "enum ",
        "trait ",
        "type ",
        "fn ",
        "const ",
        "static ",
    ]
    .iter()
    .find_map(|kind| rest.strip_prefix(kind))?;
    Some(&rest[..end(rest)])
}

/// The area of a file: the module of the library, or the framework package.
fn area(path: &Path) -> Option<String> {
    let relative = path.strip_prefix(root()).unwrap();
    let mut parts = relative.iter().map(|part| part.to_str().unwrap());
    let package = parts.next()?;
    if package == "actix" || package == "axum" {
        return Some(package.into());
    }
    let module = parts.next()?.trim_end_matches(".rs");
    (module != "lib" && module != "vectors").then(|| module.to_owned())
}

fn public_names() -> BTreeMap<String, BTreeSet<String>> {
    let mut names: BTreeMap<String, BTreeSet<String>> = BTreeMap::new();
    let files = sources(&root().join("src"));
    let packages = ["actix/src", "axum/src"].map(|p| sources(&root().join(p)));
    for path in files.iter().chain(packages.iter().flatten()) {
        let Some(area) = area(path) else { continue };
        let mut in_macro = false;
        for line in code(path).lines() {
            if line.starts_with("identifier!") || line.starts_with("opaque!") {
                in_macro = true;
            } else if line.starts_with(')') || line.starts_with('}') {
                in_macro = false;
            }
            // The list of codes is declared inside its macro.
            let line = line
                .strip_prefix("        pub enum ")
                .map_or_else(|| line.to_owned(), |rest| format!("pub enum {rest}"));
            if let Some(name) = declared(&line, in_macro) {
                names
                    .entry(area.clone())
                    .or_default()
                    .insert(name.to_owned());
            }
        }
    }
    names
}

#[test]
fn the_public_names_are_those_of_parity_json() {
    let names = public_names();
    if std::env::var_os("PARITY_UPDATE").is_some() {
        write_section(&names);
        return;
    }
    let listed: BTreeMap<String, BTreeSet<String>> = json(&parity_file())["rust"]
        .as_object()
        .expect("run with PARITY_UPDATE=1")
        .iter()
        .map(|(area, list)| (area.clone(), strings(list)))
        .collect();
    assert_eq!(names, listed);
}

/// Replaces the `rust` section and keeps every other byte of the file.
fn write_section(names: &BTreeMap<String, BTreeSet<String>>) {
    let text = std::fs::read_to_string(parity_file()).unwrap();
    let body = serde_json::to_string_pretty(names)
        .unwrap()
        .replace('\n', "\n  ");
    let section = format!("\n  \"rust\": {body},");
    let before_shared = || {
        let start = text.find("\n  \"shared\":").unwrap();
        (start, start)
    };
    let (start, end) = text
        .find("\n  \"rust\": {")
        .map_or_else(before_shared, |start| {
            (start, start + text[start..].find("\n  },").unwrap() + 5)
        });
    let text = format!("{}{section}{}", &text[..start], &text[end..]);
    std::fs::write(parity_file(), text).unwrap();
}

#[test]
fn the_error_codes_are_those_of_the_vectors() {
    let vectors = json(&root().join("../auth-testdata/vectors/errors.json"));
    let codes: Vec<_> = vectors["codes"]
        .as_array()
        .unwrap()
        .iter()
        .map(|case| case["code"].clone())
        .collect();

    assert_eq!(Value::from(codes), shared()["errorCodes"]);
}

#[test]
fn the_variables_and_settings_are_the_shared_ones() {
    let config = code(&root().join("src/config/config.rs"));
    let auth = ["auth", "options"]
        .map(|file| code(&root().join(format!("src/auth/{file}.rs"))))
        .concat();
    let variables: BTreeSet<String> = config
        .split("\"ZITADEL_")
        .skip(1)
        .filter_map(|rest| rest.split_once('"'))
        .map(|(name, _)| format!("ZITADEL_{name}"))
        .collect();
    assert_eq!(variables, strings(&shared()["environment"]));

    for setting in strings(&shared()["settings"]) {
        let snake: String = setting
            .chars()
            .flat_map(|c| {
                let gap = c.is_ascii_uppercase().then_some('_');
                gap.into_iter().chain([c.to_ascii_lowercase()])
            })
            .collect();
        let field = format!("pub(crate) {snake}:");
        let method = format!("pub fn {snake}(");
        assert!(
            [&config, &auth]
                .iter()
                .any(|text| text.contains(&field) || text.contains(&method)),
            "{setting}"
        );
    }
}

#[test]
fn every_shared_spec_has_a_file() {
    let specs: BTreeSet<String> = sources(&root().join("tests/spec"))
        .iter()
        .map(|path| path.file_stem().unwrap().to_str().unwrap().to_owned())
        .filter(|name| name != "main" && name != "fixture")
        .collect();

    assert_eq!(specs, strings(&shared()["specs"]));
}

#[test]
fn the_cookies_and_sealed_purposes_are_the_shared_ones() {
    let mut purposes = BTreeSet::new();
    for path in sources(&root().join("src")) {
        for line in code(&path).lines() {
            if let Some((name, value)) = line.split_once(" = \"")
                && name.contains("PURPOSE:")
            {
                purposes.insert(value.trim_end_matches("\";").to_owned());
            }
        }
    }
    let vectors = json(&root().join("../auth-testdata/vectors/cookie.json"));

    assert_eq!(purposes, strings(&vectors["purposes"]));
    let cookies = shared()["cookies"].clone();
    assert_eq!(cookies["session"], zitadel_auth::session::SESSION_COOKIE);
    assert_eq!(cookies["attempt"], zitadel_auth::login::ATTEMPT_COOKIE);
}

#[test]
fn the_routes_are_the_shared_ones() {
    let routes = shared()["routes"].clone();

    assert_eq!(routes["login"], zitadel_auth::auth::LOGIN_PATH);
    assert_eq!(routes["logout"], zitadel_auth::auth::LOGOUT_PATH);
    assert_eq!(
        routes["logoutReturn"],
        zitadel_auth::auth::LOGOUT_RETURN_PATH
    );
    assert_eq!(
        routes["backChannelLogout"],
        zitadel_auth::auth::BACK_CHANNEL_LOGOUT_PATH
    );
}

#[test]
fn the_readmes_link_with_full_addresses() {
    // The crate pages show these files, where a relative address leads nowhere.
    for file in ["README.md", "axum/README.md", "actix/README.md"] {
        let text = std::fs::read_to_string(root().join(file)).unwrap();
        for target in text.split("](").skip(1) {
            assert!(
                target.starts_with("https://") || target.starts_with('#'),
                "{file}: {}",
                &target[..target.find(')').unwrap_or(target.len())]
            );
        }
    }
}
