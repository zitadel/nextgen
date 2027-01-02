//! The values that the Zitadel auth libraries share, and the public names of this one. The
//! tables at the end of this file hold them; a wanted change of the public names changes the
//! `rust` table.
#![allow(clippy::unreadable_literal)]

use std::collections::{BTreeMap, BTreeSet};
use std::path::{Path, PathBuf};

use serde_json::Value;

fn root() -> PathBuf {
    PathBuf::from(env!("CARGO_MANIFEST_DIR"))
}

fn shared() -> Value {
    json_parity()["shared"].clone()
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
    parts.next()?;
    let module = parts.next()?.trim_end_matches(".rs");
    (module != "lib").then(|| module.to_owned())
}

fn public_names() -> BTreeMap<String, BTreeSet<String>> {
    let mut names: BTreeMap<String, BTreeSet<String>> = BTreeMap::new();
    let files = sources(&root().join("src"));
    for path in &files {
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
fn the_public_names_are_the_listed_ones() {
    let names = public_names();
    let listed: BTreeMap<String, BTreeSet<String>> = json_parity()["rust"]
        .as_object()
        .unwrap()
        .iter()
        .map(|(area, list)| (area.clone(), strings(list)))
        .collect();
    assert_eq!(names, listed);
}

#[test]
fn the_error_codes_are_the_listed_ones() {
    let vectors = json_errors();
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
        .map(|file| code(&root().join(format!("src/{file}.rs"))))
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
    let vectors = json_cookie();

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
fn the_readme_has_the_sections_of_the_shared_list() {
    let text = std::fs::read_to_string(root().join("README.md")).unwrap();
    let headings: Vec<&str> = text
        .lines()
        .filter_map(|line| line.strip_prefix("## "))
        .collect();
    assert_eq!(
        headings,
        [
            "Supported frameworks",
            "Install",
            "Quick start",
            "Login",
            "Protect routes",
            "Protect an API",
            "Protect an MCP server",
            "Sessions and logout",
            "Hosted login",
            "Permissions",
            "Configuration",
            "Testing",
            "Examples",
            "License",
        ]
    );
}

#[test]
fn the_readmes_link_with_full_addresses() {
    // The crate pages show these files, where a relative address leads nowhere.
    for file in ["README.md", "src/axum/README.md", "src/actix/README.md"] {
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

fn source_text() -> String {
    sources(&root().join("src"))
        .iter()
        .map(|path| code(path))
        .collect::<Vec<_>>()
        .join("\n")
}

#[test]
fn the_hosted_proxy_is_under_the_shared_path() {
    let path = shared()["routes"]["hostedProxy"]
        .as_str()
        .unwrap()
        .to_owned();
    assert!(source_text().contains(&format!("\"{path}\"")));
}

#[test]
fn the_session_cookie_is_split_in_the_shared_chunks() {
    assert!(source_text().contains("CHUNK: usize = 4000;"));
}

#[test]
fn the_cookies_have_the_shared_names_in_the_source() {
    let source = source_text();
    for name in ["session", "attempt", "logoutState"] {
        let cookie = shared()["cookies"][name].as_str().unwrap().to_owned();
        assert!(source.contains(&format!("\"{cookie}\"")), "{cookie}");
    }
}

#[test]
fn the_cache_keys_are_the_shared_ones() {
    let source = source_text();
    for prefix in shared()["cacheKeys"].as_array().unwrap() {
        let prefix = prefix.as_str().unwrap();
        assert!(source.contains(prefix), "{prefix}");
    }
}

#[test]
fn the_skill_has_the_sections_of_the_shared_list() {
    let text = std::fs::read_to_string(root().join("SKILL.md")).unwrap();
    let headings: Vec<&str> = text
        .lines()
        .filter_map(|line| line.strip_prefix("## "))
        .collect();
    assert_eq!(
        headings,
        [
            "Rules",
            "Getting started",
            "Login",
            "Protect routes",
            "Protect an API",
            "Protect an MCP server",
            "Sessions and logout",
            "Hosted login",
            "Permissions",
            "Errors",
            "Testing",
        ]
    );
}

#[test]
fn the_skill_has_no_deeper_headings() {
    let text = std::fs::read_to_string(root().join("SKILL.md")).unwrap();
    assert!(!text.lines().any(|line| line.starts_with("###")));
}

#[test]
fn the_readme_names_each_setting_the_library_reads() {
    let readme = std::fs::read_to_string(root().join("README.md")).unwrap();
    let config = code(&root().join("src/config/config.rs"));
    let names = config.split(|c: char| !(c.is_ascii_uppercase() || c == '_'));
    for name in names.filter(|word| word.starts_with("ZITADEL_") && word.len() > 8) {
        assert!(readme.contains(&format!("`{name}`")), "{name}");
    }
}

fn json_parity() -> serde_json::Value {
    serde_json::json!({ "shared": serde_json::json!({ "cacheKeys": serde_json::Value::Array(vec![serde_json::Value::from("zitadel:keys:"), serde_json::Value::from("zitadel:metadata:"), serde_json::Value::from("zitadel:token:"), serde_json::Value::from("zitadel:renewal:"), serde_json::Value::from("zitadel:introspection:"), serde_json::Value::from("zitadel:attempt:"), serde_json::Value::from("zitadel:replay:"), serde_json::Value::from("zitadel:mcp:"), serde_json::Value::from("zitadel:mcp:question:")]), "errorCodes": serde_json::Value::Array(vec![serde_json::Value::from("assurance_required"), serde_json::Value::from("callback_invalid"), serde_json::Value::from("config_invalid"), serde_json::Value::from("credential_failed"), serde_json::Value::from("issuer_mismatch"), serde_json::Value::from("issuer_not_allowed"), serde_json::Value::from("login_refused"), serde_json::Value::from("login_required"), serde_json::Value::from("permission_missing"), serde_json::Value::from("proof_invalid"), serde_json::Value::from("proof_limit_reached"), serde_json::Value::from("proof_repeated"), serde_json::Value::from("renewal_refused"), serde_json::Value::from("server_refused"), serde_json::Value::from("server_unavailable"), serde_json::Value::from("session_too_large"), serde_json::Value::from("store_unavailable"), serde_json::Value::from("token_expired"), serde_json::Value::from("token_invalid"), serde_json::Value::from("try_again"), serde_json::Value::from("webhook_invalid")]), "environment": serde_json::Value::Array(vec![serde_json::Value::from("ZITADEL_ISSUER"), serde_json::Value::from("ZITADEL_CLIENT_ID"), serde_json::Value::from("ZITADEL_CLIENT_SECRET"), serde_json::Value::from("ZITADEL_REDIRECT_URL"), serde_json::Value::from("ZITADEL_SECRET"), serde_json::Value::from("ZITADEL_SESSION_IDLE"), serde_json::Value::from("ZITADEL_SESSION_MAX"), serde_json::Value::from("ZITADEL_URL"), serde_json::Value::from("ZITADEL_PROJECT_ID"), serde_json::Value::from("ZITADEL_PROJECT_SECRET")]), "settings": serde_json::Value::Array(vec![serde_json::Value::from("issuer"), serde_json::Value::from("clientId"), serde_json::Value::from("clientSecret"), serde_json::Value::from("redirectUrl"), serde_json::Value::from("secrets"), serde_json::Value::from("lifetime"), serde_json::Value::from("scopes"), serde_json::Value::from("defaultReturnTo"), serde_json::Value::from("leeway"), serde_json::Value::from("timeout"), serde_json::Value::from("mfaAcrValues"), serde_json::Value::from("projectId"), serde_json::Value::from("projectSecret"), serde_json::Value::from("loginPath"), serde_json::Value::from("signIn"), serde_json::Value::from("trustForwardedHeaders"), serde_json::Value::from("proxyTimeout")]), "routes": serde_json::json!({ "hostedProxy": serde_json::Value::from("/__nextgen"), "login": serde_json::Value::from("/auth/login"), "callback": serde_json::Value::from("/auth/callback"), "logout": serde_json::Value::from("/auth/logout"), "logoutReturn": serde_json::Value::from("/auth/logout/callback"), "backChannelLogout": serde_json::Value::from("/auth/backchannel-logout"), "hostedProxy": serde_json::Value::from("/__nextgen") }), "cookies": serde_json::json!({ "logoutState": serde_json::Value::from("__Host-zitadel-logout"), "session": serde_json::Value::from("__Host-zitadel-session"), "sessionChunks": serde_json::Value::from("__Host-zitadel-session.1 to .9, at most 4000 bytes each"), "attempt": serde_json::Value::from("__Host-zitadel-attempt"), "logoutState": serde_json::Value::from("__Host-zitadel-logout"), "loopbackHttp": serde_json::Value::from("the same names without __Host-") }), "seal": serde_json::Value::from("base64url(0x01 || nonce(12) || AES-256-GCM ciphertext and tag), additional data = purpose, key = HKDF-SHA256(secret, no salt, info \"zitadel/v1/\"+purpose, 32 bytes)"), "cacheKeys": serde_json::Value::Array(vec![serde_json::Value::from("zitadel:keys:"), serde_json::Value::from("zitadel:metadata:"), serde_json::Value::from("zitadel:token:"), serde_json::Value::from("zitadel:renewal:"), serde_json::Value::from("zitadel:introspection:"), serde_json::Value::from("zitadel:attempt:"), serde_json::Value::from("zitadel:replay:"), serde_json::Value::from("zitadel:mcp:"), serde_json::Value::from("zitadel:mcp:question:")]), "specs": serde_json::Value::Array(vec![serde_json::Value::from("api_introspect"), serde_json::Value::from("api_local"), serde_json::Value::from("assertion_token"), serde_json::Value::from("back_channel_logout"), serde_json::Value::from("client_document"), serde_json::Value::from("cookie_renewal"), serde_json::Value::from("cookie_session"), serde_json::Value::from("dependency_injection"), serde_json::Value::from("discovery"), serde_json::Value::from("guard"), serde_json::Value::from("hosted_session"), serde_json::Value::from("http_signature"), serde_json::Value::from("issuer"), serde_json::Value::from("login"), serde_json::Value::from("logout"), serde_json::Value::from("loopback"), serde_json::Value::from("mcp_client"), serde_json::Value::from("mcp_server"), serde_json::Value::from("middleware"), serde_json::Value::from("own_transport"), serde_json::Value::from("permission"), serde_json::Value::from("problem_details"), serde_json::Value::from("refresh"), serde_json::Value::from("resource_token"), serde_json::Value::from("revoke"), serde_json::Value::from("server_refusal"), serde_json::Value::from("service_token"), serde_json::Value::from("signed_credential"), serde_json::Value::from("step_up"), serde_json::Value::from("stored_session"), serde_json::Value::from("team_login"), serde_json::Value::from("team_switch"), serde_json::Value::from("webhook")]), "behaviour": serde_json::Value::Array(vec![serde_json::Value::from("Building the library does no network call."), serde_json::Value::from("A v4 token is a user token when client_id is not equal to sub, nor to username in a token without sid, and either it has a login claim (auth_time, acr, amr or sid) or its aud contains its client_id. A signed access token of v4.2.0 has no login claim."), serde_json::Value::from("A wrong client credential at the token or introspection endpoint is server_refused. invalid_grant or invalid_request on renewal is renewal_refused."), serde_json::Value::from("A login attempt is valid for 10 minutes and is used one time."), serde_json::Value::from("Metadata issuer equals the configured issuer, character for character. All endpoints are https, or http on a loopback address."), serde_json::Value::from("The MCP gate refuses repeated keys, keys in another letter case, batches and invalid UTF-8 before it reads rules."), serde_json::Value::from("The MCP gate checks the token before it checks the rules."), serde_json::Value::from("The scopes of a session are those of the token set. A login answer without scope means that all asked scopes were granted. A renewal answer without scope keeps the earlier ones. The login attempt cookie holds the asked scopes in \"scopes\"."), serde_json::Value::from("An action or a question about an object needs a decider, else config_invalid at start. No session: the answer of the login guard. Allowed: pass. Denied or a decider error: 403 permission_missing, the error is the cause. server_unavailable or store_unavailable: 503."), serde_json::Value::from("A session with another actor is refused with 403, unless the function of the application allows that actor. A session without an actor passes."), serde_json::Value::from("webhookReplayKey: the replay value of a webhook call is base64url(SHA-256(\"<t>.\" + body)), never the signature header."), serde_json::Value::from("sharedKeyCache: keys that come from the shared cache do not stop a fetch for an unknown key ID."), serde_json::Value::from("signatureReplayKey: the replay value of an HTTP message signature is the signature base (the signed data), never the signature bytes."), serde_json::Value::from("dpopCheck (vectors/dpop.json): a proof is checked in this order: one DPoP header of at most 4096 bytes and one Authorization header with the DPoP scheme; typ dpop+jwt, a public jwk without private members, an allowed algorithm and the signature; htm, htu (the public address of the API plus the path of the request, never the Host header; at an MCP gate the resource address), iat within the window, jti, ath; cnf.jkt equal to the key thumbprint; the nonce; the replay guard last, so that a refused proof is not used up. A key or binding mismatch is invalid_token, every other refusal of a proof is invalid_dpop_proof, both with code proof_invalid; a repeat is proof_repeated and invalid_dpop_proof; a failing cache is 503 store_unavailable."), serde_json::Value::from("dpopReplayKey: the replay value of a proof is \"<key thumbprint>.<jti>\" with kind dpop, kept until iat plus the window plus one second."), serde_json::Value::from("dpopLimit: one user and client, by the sub and client_id of the token (the key thumbprint in place of a missing sub), hold at most 5000 unexpired proofs by default. A new proof over the limit is proof_limit_reached with status 429; a used proof is still proof_repeated. No unexpired proof is removed to make room."), serde_json::Value::from("dpopScheme: with a DPoP checker a token with any cnf claim is never accepted as Bearer, a token without cnf is accepted as Bearer only with allowBearer, and the DPoP scheme needs cnf.jkt. Without a DPoP checker the DPoP scheme is invalid_token. Without allowBearer every challenge is one DPoP challenge with algs; with it there is a Bearer and a DPoP challenge, and the one of the used scheme comes first and carries the error."), serde_json::Value::from("dpopNonce: the nonce is the seal of the current unix time in seconds with purpose dpop-nonce. It passes while it is at most one window old; after half a window the answer of a passing request carries a new one."), serde_json::Value::from("dpopSend: every token endpoint request carries a proof, and no other endpoint does. The server metadata must list the algorithm in dpop_signing_alg_values_supported (else server_refused) and the answer must have token_type DPoP (else proof_invalid and the token is dropped). use_dpop_nonce is retried once, with fresh grant parameters at the token endpoint, and at an API only when the body can be read again. The last nonce is kept for each endpoint. The cache key of a service token includes the key thumbprint."), serde_json::Value::from("requestedResources (vectors/resources.json): accessTokenFor serves only a resource that the login asked for, compared as text, else config_invalid. The login attempt cookie holds them in \"resources\" and their ZITADEL v4 projects in \"projects\" (resource to project ID). The session has one entry in \"resources\" for each one, with no access_token until it is fetched, and the v4 project in \"project\". A new JWT must name the resource in \"aud\", or with the v4 dialect the project of the resource when there is one, else token_invalid: the token is not kept for the resource, but the returned session holds the rotated refresh token and the application saves it. An opaque token is not checked. With the v4 dialect the new access token also replaces the access token of the login, also when it is refused for the resource, because v4 cancels the old one."), serde_json::Value::from("loginScopes: a login asks for openid, the configured scopes or, when none are configured, offline_access, then the scopes of the login and of the dialect. Configured scopes replace offline_access."), serde_json::Value::from("A refusal of a guard has an empty body, unless the problem details option is set."), serde_json::Value::from("nextgenResourceWithoutGrant: with any dialect but v4, an invalid_target answer to the renewal of accessTokenFor gives login_required. Its loginUrl is the login route with \"resource=<the resource>\", and the login route sends each \"resource\" value of its query as a resource of the login. With v4 the answer stays server_refused. Without web routes the loginUrl is empty."), serde_json::Value::from("visibleToEveryone (vectors/mcp_gate.json): a gate setting, off by default, and a rule field and _meta key that overrides it for its entry, in the casing of the language. It shows an entry in lists to every caller who can list and never allows a call. false shows it only to callers that the rule of kind, role and team allows."), serde_json::Value::from("anonymousListing (vectors/mcp_gate.json): on by default. A caller without a token sees in lists the public entries, the entries without a rule, and the visibleToEveryone entries. Restricted entries are hidden unless visible to everyone. Listing never allows a call."), serde_json::Value::from("sessionClaim (vectors/mcp_gate.json): the first caller with a token claims a session that was opened without one. After that any other caller gets 404, and a request without a token that needs one gets 401. While a session has no owner, a GET or DELETE without a token passes, unless anonymousListing is off. The claim closes a stream that was opened without a token."), serde_json::Value::from("addresses and uris (vectors/mcp_gate.json): a default port in the resource URL or an allowed origin equals the portless form. A user before the host, a default port or a final dot does not step around the rule of a single resource."), serde_json::Value::from("Hosted mode: ZITADEL_PROJECT_ID without ZITADEL_CLIENT_ID. ZITADEL_URL and ZITADEL_PROJECT_SECRET are required, no OIDC setting is read. There are no login, callback, logout-callback or back-channel routes, and ready needs no network call. loginPath (default /login) is a relative path (vectors/hosted.json loginPaths). proxyTimeout is 5 seconds and limits each call to ZITADEL."), serde_json::Value::from("Hosted proxy: it serves /__nextgen/ and /.well-known/oauth-authorization-server/__nextgen/oauth/{project} (vectors/hosted.json proxyPaths, forwardedFor). Another issuer gets 404 {\"error\":\"invalid_request\",\"error_description\":\"no authorization server at this issuer\"}. It sends x-zitadel-login-path (the path of loginPath), x-forwarded-prefix, -host, -proto and -for, keeps the Authorization of the caller, and adds the project secret only to a POST of the session exchange without an Authorization, and then only when: Sec-Fetch-Site is present and is same-origin; else Origin is present and its host equals the application host; else (neither header) always. A failed or slow call is 502."), serde_json::Value::from("Hosted session probe (GET /api/v1/projects/{project}/sessions/me): vectors/hosted.json probe. Only a refused cookie is cleared. undecided (no answer): public pages render, the login guard answers 503 with the cookie kept, the signed-out guard passes. A request is probed once."), serde_json::Value::from("Hosted cookies (vectors/hosted.json cookieNames): __Host-zitadel_session_{project}, without __Host- only over http on loopback. Without it, the cookie zitadel_session of the server is probed, and copied when it is live and of this project. At sign-in and sign-out it is cleared when it is dead or of this project (sign-out also ends it), also when the DELETE of the caller was refused. A JWT-shaped shared cookie stays. A response that writes a session cookie has Cache-Control private, no-store."), serde_json::Value::from("Hosted guards (vectors/hosted.json loginRedirects, pendingSignIn): GET and HEAD without a session redirect to loginPath with next, account_name, flow_purpose and team_id; other methods get 401. A guard on loginPath is 500 config_invalid. StepUp refuses. The signed-out guard (redirectTo default /, local path only) passes anonymous and pending sign-ins, else 302; redirectTo equal to the request path is 500. Team switch goes to loginPath with team_id."), serde_json::Value::from("Hosted logout: no probe. The session and a shared one of the project end at ZITADEL with the CSRF token, the cookies are cleared also when ZITADEL does not answer, and the redirect goes to the local return path."), serde_json::Value::from("Hosted identity and me reads: the session has identifier, identifierProperty and display from user in the probe answer. me has ten reads (vectors/hosted.json meReads) that send the session cookie __Host-zitadel_session, take extra query values (project_id replaces the project of the path) and fail with server_unavailable (5xx, no answer) or server_refused."), serde_json::Value::from("Session tokens of the hosted mode are opaque. JWT session tokens are not read: ZITADEL serves no keys for them.")]) }), "rust": serde_json::json!({ "actix": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelActixError"), serde_json::Value::from("ZitadelActixRequire"), serde_json::Value::from("ZitadelActixRequireService"), serde_json::Value::from("ZitadelActixRoutes"), serde_json::Value::from("ZitadelActixSession"), serde_json::Value::from("ZitadelActixSessionService"), serde_json::Value::from("fake_user")]), "auth": serde_json::Value::Array(vec![serde_json::Value::from("BACK_CHANNEL_LOGOUT_PATH"), serde_json::Value::from("DEFAULT_TIMEOUT"), serde_json::Value::from("LOGIN_PATH"), serde_json::Value::from("LOGOUT_PATH"), serde_json::Value::from("LOGOUT_RETURN_PATH"), serde_json::Value::from("ZitadelAuth"), serde_json::Value::from("ZitadelGuards")]), "options": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelAuthBuilder")]), "parts": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelParts")]), "authorize": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelAssurance"), serde_json::Value::from("ZitadelAssuranceStep"), serde_json::Value::from("ZitadelAuthorizeAnswer"), serde_json::Value::from("ZitadelAuthorizeRequest"), serde_json::Value::from("ZitadelAuthorizeStep"), serde_json::Value::from("ZitadelIssuerStep"), serde_json::Value::from("ZitadelPkceStep"), serde_json::Value::from("ZitadelResourceStep"), serde_json::Value::from("ZitadelStateStep")]), "client": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelClientDocument"), serde_json::Value::from("ZitadelClientInfo"), serde_json::Value::from("ZitadelDefaultStream"), serde_json::Value::from("ZitadelFixedRegistration"), serde_json::Value::from("ZitadelMcpClient"), serde_json::Value::from("ZitadelMcpClientError"), serde_json::Value::from("ZitadelMcpTransportClient"), serde_json::Value::from("ZitadelMemoryTokenStore"), serde_json::Value::from("ZitadelRegisteredClient"), serde_json::Value::from("ZitadelRegistration"), serde_json::Value::from("ZitadelTokenStore")]), "config": serde_json::Value::Array(vec![serde_json::Value::from("DEFAULT_LOGIN_PATH"), serde_json::Value::from("DEFAULT_PROXY_TIMEOUT"), serde_json::Value::from("ZitadelAuthConfig"), serde_json::Value::from("ZitadelLifetime"), serde_json::Value::from("ZitadelSignInOptions"), serde_json::Value::from("ZitadelWebLogin"), serde_json::Value::from("parse_local_path")]), "credential": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelAccessToken"), serde_json::Value::from("ZitadelCredential"), serde_json::Value::from("ZitadelIdToken"), serde_json::Value::from("ZitadelPublicCredential"), serde_json::Value::from("ZitadelRefreshToken"), serde_json::Value::from("ZitadelSealer"), serde_json::Value::from("ZitadelSecret"), serde_json::Value::from("ZitadelSecretCredential"), serde_json::Value::from("ZitadelSignedCredential"), serde_json::Value::from("ZitadelTokenRequest")]), "dialect": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelDialect"), serde_json::Value::from("ZitadelExpectation"), serde_json::Value::from("ZitadelPrincipal"), serde_json::Value::from("ZitadelPrincipalKind"), serde_json::Value::from("ZitadelTokenVerifier"), serde_json::Value::from("ZitadelV4Dialect"), serde_json::Value::from("ZitadelV5Dialect")]), "failure": serde_json::Value::Array(vec![serde_json::Value::from("Result"), serde_json::Value::from("ZitadelAuthError"), serde_json::Value::from("ZitadelChallenge"), serde_json::Value::from("ZitadelErrorCode"), serde_json::Value::from("ZitadelProblem")]), "grant": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelAssertionGrant"), serde_json::Value::from("ZitadelCodeGrant"), serde_json::Value::from("ZitadelGrant"), serde_json::Value::from("ZitadelRefreshGrant"), serde_json::Value::from("ZitadelRevocation"), serde_json::Value::from("ZitadelServiceGrant"), serde_json::Value::from("ZitadelTokenClient"), serde_json::Value::from("ZitadelTokenRenewer"), serde_json::Value::from("ZitadelTokenSet")]), "guard": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelActorGuard"), serde_json::Value::from("ZitadelAllGuards"), serde_json::Value::from("ZitadelAssuranceGuard"), serde_json::Value::from("ZitadelFnGuard"), serde_json::Value::from("ZitadelGuard"), serde_json::Value::from("ZitadelGuardExt"), serde_json::Value::from("ZitadelGuardLayer"), serde_json::Value::from("ZitadelGuardRequest"), serde_json::Value::from("ZitadelGuardResult"), serde_json::Value::from("ZitadelGuardService"), serde_json::Value::from("ZitadelLoginGuard"), serde_json::Value::from("ZitadelPermissionGuard"), serde_json::Value::from("ZitadelProceed"), serde_json::Value::from("ZitadelRefuse"), serde_json::Value::from("ZitadelRejectGuard"), serde_json::Value::from("ZitadelSignedOutGuard"), serde_json::Value::from("from_fn"), serde_json::Value::from("owner_of")]), "identifier": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelAudience"), serde_json::Value::from("ZitadelClientId"), serde_json::Value::from("ZitadelIdpId"), serde_json::Value::from("ZitadelIssuer"), serde_json::Value::from("ZitadelKeyId"), serde_json::Value::from("ZitadelProjectId"), serde_json::Value::from("ZitadelResourceUrl"), serde_json::Value::from("ZitadelRole"), serde_json::Value::from("ZitadelScope"), serde_json::Value::from("ZitadelServerSessionId"), serde_json::Value::from("ZitadelSessionId"), serde_json::Value::from("ZitadelTeamId"), serde_json::Value::from("ZitadelUserId")]), "jose": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelAlgorithm"), serde_json::Value::from("ZitadelClaims"), serde_json::Value::from("ZitadelDecrypter"), serde_json::Value::from("ZitadelJwt"), serde_json::Value::from("ZitadelKeyFileSigner"), serde_json::Value::from("ZitadelKeySet"), serde_json::Value::from("ZitadelPemDecrypter"), serde_json::Value::from("ZitadelPemSigner"), serde_json::Value::from("ZitadelPublicKey"), serde_json::Value::from("ZitadelSigner"), serde_json::Value::from("ZitadelStandardAlgorithms"), serde_json::Value::from("ZitadelThumbprint")]), "login": serde_json::Value::Array(vec![serde_json::Value::from("ATTEMPT_COOKIE"), serde_json::Value::from("ZitadelLogin"), serde_json::Value::from("ZitadelLoginHook"), serde_json::Value::from("ZitadelLoginResult"), serde_json::Value::from("ZitadelLoginStartOptions"), serde_json::Value::from("ZitadelLoopbackLogin"), serde_json::Value::from("ZitadelLoopbackRequest"), serde_json::Value::from("ZitadelPrompt"), serde_json::Value::from("ZitadelRedirect"), serde_json::Value::from("ZitadelReturnTo")]), "logout": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelLogout"), serde_json::Value::from("ZitadelLogoutReceiver"), serde_json::Value::from("ZitadelLogoutStartOptions"), serde_json::Value::from("ZitadelLogoutTarget")]), "metadata": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelDiscovery"), serde_json::Value::from("ZitadelServerMetadata")]), "middleware": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelRouteHandler"), serde_json::Value::from("ZitadelSessionMiddleware"), serde_json::Value::from("ZitadelSessionService")]), "permission": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelAction"), serde_json::Value::from("ZitadelAnswer"), serde_json::Value::from("ZitadelDecider"), serde_json::Value::from("ZitadelObjectRef"), serde_json::Value::from("ZitadelQuestion"), serde_json::Value::from("ZitadelRoleDecider"), serde_json::Value::from("ZitadelScopeDecider"), serde_json::Value::from("ZitadelSubject")]), "poem": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelPoemEndpoint"), serde_json::Value::from("ZitadelPoemMcp"), serde_json::Value::from("ZitadelPoemPrincipal"), serde_json::Value::from("ZitadelPoemRefusal"), serde_json::Value::from("ZitadelPoemRequire"), serde_json::Value::from("ZitadelPoemRoutes"), serde_json::Value::from("ZitadelPoemSession"), serde_json::Value::from("ZitadelPoemSessionEndpoint")]), "salvo": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelSalvoDepotExt"), serde_json::Value::from("ZitadelSalvoMcp"), serde_json::Value::from("ZitadelSalvoPrincipal"), serde_json::Value::from("ZitadelSalvoRequire"), serde_json::Value::from("ZitadelSalvoRoutes"), serde_json::Value::from("ZitadelSalvoSession")]), "policy": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelConsentPrompt"), serde_json::Value::from("ZitadelLoginRule"), serde_json::Value::from("ZitadelMcpDocument"), serde_json::Value::from("ZitadelMcpEndpoint"), serde_json::Value::from("ZitadelMcpEndpointBuilder"), serde_json::Value::from("ZitadelMcpEndpointService"), serde_json::Value::from("ZitadelMcpServer"), serde_json::Value::from("ZitadelPolicy"), serde_json::Value::from("ZitadelProof"), serde_json::Value::from("ZitadelServerCard"), serde_json::Value::from("ZitadelTeamRule"), serde_json::Value::from("ZitadelUrlAnswer"), serde_json::Value::from("ZitadelUrlQuestion"), serde_json::Value::from("ZitadelUrlQuestionState"), serde_json::Value::from("caller"), serde_json::Value::from("create"), serde_json::Value::from("fuzz_json_rpc"), serde_json::Value::from("mcp"), serde_json::Value::from("roles"), serde_json::Value::from("scopes")]), "port": serde_json::Value::Array(vec![serde_json::Value::from("BoxError"), serde_json::Value::from("ZitadelAddOutcome"), serde_json::Value::from("ZitadelBody"), serde_json::Value::from("ZitadelCache"), serde_json::Value::from("ZitadelClock"), serde_json::Value::from("ZitadelHttpClient"), serde_json::Value::from("ZitadelLease"), serde_json::Value::from("ZitadelLocker"), serde_json::Value::from("ZitadelMemoryCache"), serde_json::Value::from("ZitadelMemoryLocker"), serde_json::Value::from("ZitadelPinnedAddress"), serde_json::Value::from("ZitadelQuota"), serde_json::Value::from("ZitadelRandom"), serde_json::Value::from("ZitadelReqwestClient"), serde_json::Value::from("ZitadelRuntime"), serde_json::Value::from("ZitadelServices"), serde_json::Value::from("ZitadelSystemClock"), serde_json::Value::from("ZitadelSystemRandom"), serde_json::Value::from("ZitadelTokioRuntime")]), "proof": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelDPoPChecker"), serde_json::Value::from("ZitadelDPoPSender"), serde_json::Value::from("ZitadelHttpSignatureChecker"), serde_json::Value::from("ZitadelHttpSignatureSender"), serde_json::Value::from("ZitadelProofChecker"), serde_json::Value::from("ZitadelProofSender"), serde_json::Value::from("ZitadelReplayGuard")]), "proxy": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelHostedProxy"), serde_json::Value::from("ZitadelProxyHeaders")]), "resource": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelLocalVerifier"), serde_json::Value::from("ZitadelProtectedResource"), serde_json::Value::from("ZitadelRemoteVerifier"), serde_json::Value::from("ZitadelResourceDocument")]), "rocket": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelRocketFairing"), serde_json::Value::from("ZitadelRocketPrincipal"), serde_json::Value::from("ZitadelRocketRequire"), serde_json::Value::from("ZitadelRocketSetupError"), serde_json::Value::from("metadata"), serde_json::Value::from("mcp"), serde_json::Value::from("routes")]), "session": serde_json::Value::Array(vec![serde_json::Value::from("SESSION_COOKIE"), serde_json::Value::from("ZitadelCookieSession"), serde_json::Value::from("ZitadelHostedSession"), serde_json::Value::from("ZitadelMe"), serde_json::Value::from("ZitadelMemoryStore"), serde_json::Value::from("ZitadelRenewedSession"), serde_json::Value::from("ZitadelSessionIndex"), serde_json::Value::from("ZitadelSessions"), serde_json::Value::from("ZitadelStoredSession"), serde_json::Value::from("ZitadelUserSession"), serde_json::Value::from("ZitadelUserSessionRecord"), serde_json::Value::from("ZitadelUserSessionSource"), serde_json::Value::from("ZitadelUserSessionStore")]), "testkit": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelFakeIssuer"), serde_json::Value::from("ZitadelFakeUser"), serde_json::Value::from("ZitadelFixedClock"), serde_json::Value::from("ZitadelFixedRandom"), serde_json::Value::from("ZitadelIndexedStore"), serde_json::Value::from("ZitadelScriptedTransport"), serde_json::Value::from("ec_signer"), serde_json::Value::from("services"), serde_json::Value::from("test_algorithm"), serde_json::Value::from("test_authorize_step"), serde_json::Value::from("test_cache"), serde_json::Value::from("test_clock"), serde_json::Value::from("test_credential"), serde_json::Value::from("test_decider"), serde_json::Value::from("test_decrypter"), serde_json::Value::from("test_dialect"), serde_json::Value::from("test_grant"), serde_json::Value::from("test_guard"), serde_json::Value::from("test_locker"), serde_json::Value::from("test_login_hook"), serde_json::Value::from("test_logout_receiver"), serde_json::Value::from("test_proof_checker"), serde_json::Value::from("test_proof_sender"), serde_json::Value::from("test_registration"), serde_json::Value::from("test_session_index"), serde_json::Value::from("test_session_source"), serde_json::Value::from("test_session_store"), serde_json::Value::from("test_signer"), serde_json::Value::from("test_token_source"), serde_json::Value::from("test_token_store"), serde_json::Value::from("test_token_verifier")]), "token": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelAuthorizedClient"), serde_json::Value::from("ZitadelResourceTokenError"), serde_json::Value::from("ZitadelServiceTokenSource"), serde_json::Value::from("ZitadelTokenSource"), serde_json::Value::from("ZitadelTokens")]), "warp": serde_json::Value::Array(vec![serde_json::Value::from("ZitadelWarpPrincipal"), serde_json::Value::from("ZitadelWarpRefusal"), serde_json::Value::from("ZitadelWarpRequire"), serde_json::Value::from("mcp"), serde_json::Value::from("routes")]), "webhook": serde_json::Value::Array(vec![serde_json::Value::from("SIGNATURE_HEADER"), serde_json::Value::from("ZitadelWebhookVerifier")]) }) })
}

fn json_errors() -> serde_json::Value {
    serde_json::json!({ "codes": serde_json::Value::Array(vec![serde_json::json!({ "code": serde_json::Value::from("assurance_required"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("The login is too weak or too old for the rule (RFC 9470). The rule needs mfa, an acr value, or a login that is newer than maxAgeSeconds. For mfa, the acr of the login must be one of mfaAcrValues, or the amr claim must contain mfa (RFC 8176)"), "guard": serde_json::json!({ "status": serde_json::Value::from(401), "challenge": serde_json::Value::from("insufficient_user_authentication") }) }), serde_json::json!({ "code": serde_json::Value::from("callback_invalid"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(400), "meaning": serde_json::Value::from("The login answer does not match a login attempt: unknown or used state, an attempt older than 10 minutes, or no code"), "guard": serde_json::json!({ "status": serde_json::Value::from(400) }) }), serde_json::json!({ "code": serde_json::Value::from("config_invalid"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(500), "meaning": serde_json::Value::from("A setting or a part is wrong or missing, or a question about an object has no decider. field names the value"), "guard": serde_json::json!({ "status": serde_json::Value::from(500) }) }), serde_json::json!({ "code": serde_json::Value::from("credential_failed"), "temporary": serde_json::Value::Bool(true), "httpStatus": serde_json::Value::from(503), "meaning": serde_json::Value::from("A signer or a key service of the application failed, so the library cannot prove the identity of the application"), "guard": serde_json::json!({ "status": serde_json::Value::from(503), "retryAfterSeconds": serde_json::Value::from(5) }) }), serde_json::json!({ "code": serde_json::Value::from("issuer_mismatch"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(400), "meaning": serde_json::Value::from("The metadata or the login answer names another issuer (RFC 9207)"), "guard": serde_json::json!({ "status": serde_json::Value::from(400) }) }), serde_json::json!({ "code": serde_json::Value::from("issuer_not_allowed"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(500), "meaning": serde_json::Value::from("An MCP server names a login server that the application does not accept"), "guard": serde_json::json!({ "status": serde_json::Value::from(500) }) }), serde_json::json!({ "code": serde_json::Value::from("login_refused"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(403), "meaning": serde_json::Value::from("ZITADEL refused the login, such as with access_denied or invalid_scope, or the login hook refused it"), "guard": serde_json::json!({ "status": serde_json::Value::from(403) }) }), serde_json::json!({ "code": serde_json::Value::from("login_required"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("There is no session, or it ended. loginUrl starts a new login"), "guard": serde_json::json!({ "status": serde_json::Value::from(401) }) }), serde_json::json!({ "code": serde_json::Value::from("permission_missing"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(403), "meaning": serde_json::Value::from("The caller lacks a scope, a role or a team, the caller is of the wrong kind, or the decider said no"), "guard": serde_json::json!({ "status": serde_json::Value::from(403), "challenge": serde_json::Value::from("insufficient_scope") }) }), serde_json::json!({ "code": serde_json::Value::from("proof_invalid"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("A DPoP proof or an HTTP signature does not match the token or the request"), "guard": serde_json::json!({ "status": serde_json::Value::from(401) }) }), serde_json::json!({ "code": serde_json::Value::from("proof_limit_reached"), "temporary": serde_json::Value::Bool(true), "httpStatus": serde_json::Value::from(429), "meaning": serde_json::Value::from("One user and client hold too many unexpired proofs"), "guard": serde_json::json!({ "status": serde_json::Value::from(429), "retryAfterSeconds": serde_json::Value::from(5) }) }), serde_json::json!({ "code": serde_json::Value::from("proof_repeated"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("A proof or a message was already used"), "guard": serde_json::json!({ "status": serde_json::Value::from(401) }) }), serde_json::json!({ "code": serde_json::Value::from("renewal_refused"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(500), "meaning": serde_json::Value::from("ZITADEL refused the renewal of a session. ZITADEL v4 sends invalid_request for this, and the library treats it like invalid_grant"), "guard": serde_json::json!({ "status": serde_json::Value::from(500) }) }), serde_json::json!({ "code": serde_json::Value::from("server_refused"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(502), "meaning": serde_json::Value::from("The server refused a standard that the application uses, such as PAR or a client credential, or its metadata lacks a required address. The library never retries with less security"), "guard": serde_json::json!({ "status": serde_json::Value::from(502) }) }), serde_json::json!({ "code": serde_json::Value::from("server_unavailable"), "temporary": serde_json::Value::Bool(true), "httpStatus": serde_json::Value::from(503), "meaning": serde_json::Value::from("The server did not answer in time, the network failed, or the server answered 429 or 5xx"), "guard": serde_json::json!({ "status": serde_json::Value::from(503), "retryAfterSeconds": serde_json::Value::from(5) }) }), serde_json::json!({ "code": serde_json::Value::from("session_too_large"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(500), "meaning": serde_json::Value::from("The sealed session is larger than a browser accepts in a cookie. The application must keep the session in a store with ZitadelStoredSession"), "guard": serde_json::json!({ "status": serde_json::Value::from(500) }) }), serde_json::json!({ "code": serde_json::Value::from("store_unavailable"), "temporary": serde_json::Value::Bool(true), "httpStatus": serde_json::Value::from(503), "meaning": serde_json::Value::from("The session store, the cache or the locker failed"), "guard": serde_json::json!({ "status": serde_json::Value::from(503), "retryAfterSeconds": serde_json::Value::from(5) }) }), serde_json::json!({ "code": serde_json::Value::from("token_expired"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("The token is no longer valid in time, also after leeway"), "guard": serde_json::json!({ "status": serde_json::Value::from(401), "challenge": serde_json::Value::from("invalid_token") }) }), serde_json::json!({ "code": serde_json::Value::from("token_invalid"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("The signature, the issuer, the audience, the kind or the algorithm of the token is wrong, or the token cannot be opened"), "guard": serde_json::json!({ "status": serde_json::Value::from(401), "challenge": serde_json::Value::from("invalid_token") }) }), serde_json::json!({ "code": serde_json::Value::from("try_again"), "temporary": serde_json::Value::Bool(true), "httpStatus": serde_json::Value::from(503), "meaning": serde_json::Value::from("Another worker renews the same session at this moment, or the rule of FR-028 applies after a refused renewal. The same request can work a moment later"), "guard": serde_json::json!({ "status": serde_json::Value::from(503), "retryAfterSeconds": serde_json::Value::from(5) }) }), serde_json::json!({ "code": serde_json::Value::from("webhook_invalid"), "temporary": serde_json::Value::Bool(false), "httpStatus": serde_json::Value::from(401), "meaning": serde_json::Value::from("The signature or the time of a webhook from ZITADEL is wrong"), "guard": serde_json::json!({ "status": serde_json::Value::from(401) }) })]) })
}

fn json_cookie() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "plaintext": serde_json::Value::from("{\"sub\":\"ada\"}"), "purpose": serde_json::Value::from("session"), "sealed": serde_json::Value::from("AUxfJC7N6y0tYWgcSb3-CcspwFhbIwjiGeFetuN_5oAxc0kdjppI1R66") }), serde_json::json!({ "plaintext": serde_json::Value::from(""), "purpose": serde_json::Value::from("attempt"), "sealed": serde_json::Value::from("AWZaYLthVHMP27S74jkmp2JMc15BfIuhVG2GCFo") })]), "secret": serde_json::Value::from("0123456789abcdef0123456789abcdef"), "names": serde_json::json!({ "session": serde_json::Value::from("__Host-zitadel-session"), "chunk": serde_json::Value::from("__Host-zitadel-session.{1..9}"), "attempt": serde_json::Value::from("__Host-zitadel-attempt"), "logout": serde_json::Value::from("__Host-zitadel-logout") }), "chunkSize": serde_json::Value::from(4000), "maxChunks": serde_json::Value::from(9), "loopbackDropsPrefix": serde_json::Value::Bool(true), "purposes": serde_json::Value::Array(vec![serde_json::Value::from("session"), serde_json::Value::from("session-id"), serde_json::Value::from("attempt"), serde_json::Value::from("logout"), serde_json::Value::from("renewal"), serde_json::Value::from("service-token"), serde_json::Value::from("mcp-question"), serde_json::Value::from("mcp-client"), serde_json::Value::from("dpop-nonce")]), "payloads": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("session"), "purpose": serde_json::Value::from("session"), "now": serde_json::Value::from(1700000000), "sealed": serde_json::Value::from("AYnhwmiAynDDpC3TNcsLVpq0RgtqWdrZGPNhlOTGM4OCbvrJ_I57qF6WuitYL4DEm_0jUXjWUANpkWC41R7fbQH1CwDXyxgdM77USQxfE4C08ZM1Y1SwDhGTi2NDdizXScfFNlVtUXsBVf20dlvjdMa9RrswJeRgU0hlC-iI5vatDcjGvwRrLoeUVi2DU3SrjT5Nf0px34dngMOQcNHzsyyvWc94BRBLJV5D85V4TYRH50npnQM7jbIlYyyQEihoF_AnmnjUNzzFcVMyIwy1UKMcE1HcpIUMmNo8U2AXaPLnFiswUE_BRjuYDAkJYoAcu5nykWXtDBCPR5wMK8LFC80mWVwWPkRcVdGW-PDSySguDHrYhcxUq59fsJuFMS5tsVHAyFYGykKhWt-xEKSUBlc8kd-d8cvlNj40r0UCXt1e1xfUwbGiajCrj0dslIr3FY8gok7KZx5XwfUx84pRugvUe1h6lGm_Gic8h18iEq6YZMb7euHJn3Qe0O_GljlECo6C6Xsj1LKb_3uNloGBmqx733IU9T3Mo0gLfoDWx_gSlconfseiiycOluhvTp76gLWsVn5u5Q6zNm0g50YRM-r1_xR-AmwK1u3lB1xNlIfV"), "json": serde_json::json!({ "id": serde_json::Value::from("s1"), "user_id": serde_json::Value::from("ada"), "server_session_id": serde_json::Value::from("z1"), "team": serde_json::Value::from("acme"), "auth_time": serde_json::Value::from(1700000000), "acr": serde_json::Value::from("mfa"), "amr": serde_json::Value::Array(vec![serde_json::Value::from("pwd"), serde_json::Value::from("mfa")]), "claims": serde_json::json!({ "sub": serde_json::Value::from("ada") }), "tokens": serde_json::json!({ "access_token": serde_json::Value::from("access-1"), "expires_at": serde_json::Value::from(1700003600), "refresh_token": serde_json::Value::from("refresh-1"), "id_token": serde_json::Value::from("id-1") }), "resources": serde_json::json!({ "https://api.example.com": serde_json::json!({ "access_token": serde_json::Value::from("access-1"), "expires_at": serde_json::Value::from(1700003600), "refresh_token": serde_json::Value::from("refresh-1"), "id_token": serde_json::Value::from("id-1") }) }), "created_at": serde_json::Value::from(1700000000), "last_used": serde_json::Value::from(1700000000) }) }), serde_json::json!({ "name": serde_json::Value::from("login attempts"), "purpose": serde_json::Value::from("attempt"), "now": serde_json::Value::from(1700000000), "sealed": serde_json::Value::from("ATP4Vf3MobtzuxuSgz8KgEaUItiCIr8heDT2QtC-oSMqt1P_jFy5H_CQ3MPkUqcSq3AeGwYW_ZsDIUOrcpHwq6FFw4EaiDN2Xlu6kMFKU8wdaHti32TWxKfZce96n9_tH4rUrhwSOJS0Nfkl8ABODUzfeuBbUtEcQ6I7Un9qiS0ReiAPd6Gfq_W_nJr2K_XGMwu0sxDUPI0x-6-bOTpkIuQLYTQD1I-vQyrlP0iCyrDrW_VY7oRdU2XblKhIpp40seWWUauJcC5rihyl4hPr_dlB-8DYJzhbuxGWP1MPrFr1q49JUYu_lFtMgej9mVyi0RoN6ZtEM3iojsZX"), "json": serde_json::Value::Array(vec![serde_json::json!({ "state": serde_json::Value::from("state-1"), "nonce": serde_json::Value::from("nonce-1"), "verifier": serde_json::Value::from("verifier-1"), "return_to": serde_json::Value::from("/home"), "scopes": serde_json::Value::Array(vec![serde_json::Value::from("openid"), serde_json::Value::from("offline_access")]), "created_at": serde_json::Value::from(1700000000), "team": serde_json::Value::from("acme"), "assurance": serde_json::json!({ "mfa": serde_json::Value::Bool(true), "maxAgeSeconds": serde_json::Value::from(300), "acrValues": serde_json::Value::Array(vec![serde_json::Value::from("mfa")]) }) })]) })]) })
}
