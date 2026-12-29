#![allow(clippy::unreadable_literal)]
use super::*;
use crate::testkit::{ec_signer, keys, rsa_signer};

fn p384_signer() -> ZitadelPemSigner {
    keys::signer("p384")
}

fn ed25519_signer() -> ZitadelPemSigner {
    // PKCS#8 of an Ed25519 key: a fixed prefix, then the 32 bytes of the key.
    let mut der = vec![
        0x30, 0x2e, 2, 1, 0, 0x30, 5, 6, 3, 0x2b, 0x65, 0x70, 4, 0x22, 4, 0x20,
    ];
    der.extend(keys::ed25519_secret("ed").to_bytes());
    ZitadelPemSigner::from_pem(&pem("PRIVATE KEY", &der)).unwrap()
}

fn pem(label: &str, der: &[u8]) -> String {
    let text = crate::jose::encode_standard(der);
    // A PEM body has lines of 64 characters.
    let (first, rest) = text.split_at(text.len().min(64));
    let body = [first, rest].join("\n");
    format!(
        "-----BEGIN {label}-----\n{}\n-----END {label}-----\n",
        body.trim_end()
    )
}

/// The SEC 1 form of a P-256 key, as `openssl ecparam -genkey` writes it.
fn sec1_pem(name: &str) -> String {
    // SEQUENCE { version 1, the key, [0] the ID of the curve }
    let mut der = vec![0x30, 0x31, 2, 1, 1, 4, 0x20];
    der.extend(keys::p256_secret(name).to_bytes());
    der.extend([0xa0, 0x0a, 6, 8, 0x2a, 0x86, 0x48, 0xce, 0x3d, 3, 1, 7]);
    pem("EC PRIVATE KEY", &der)
}

fn code<T>(result: Result<T>) -> Option<&'static str> {
    result.err().map(|e| e.code().as_str())
}

fn token(header: &str, payload: &str) -> String {
    format!(
        "{}.{}.",
        encode(header.as_bytes()),
        encode(payload.as_bytes())
    )
}

/// Signs with the key, and verifies with its own key only.
async fn signs_and_verifies(signer: ZitadelPemSigner, name: &str) {
    let algorithms = ZitadelStandardAlgorithms::all();
    assert_eq!(signer.public_key().algorithm(), name);
    let token = ZitadelJwt::sign(&signer, json!({}), &json!({"sub": "ada"}))
        .await
        .unwrap();
    let jwt = ZitadelJwt::parse(&token).unwrap();
    let key = ZitadelPublicKey::from_jwk(&signer.public_key().to_jwk()).unwrap();
    let claims = jwt.verify(&key, &algorithms).unwrap();
    assert_eq!(claims.string("sub"), Some("ada"));
    let other = keys::signer("other-ec");
    let refused = jwt.verify(other.public_key(), &algorithms);
    assert_eq!(code(refused), Some("token_invalid"));
}
mod sign_and_verify_every_algorithm {
    use super::*;

    #[tokio::test]
    async fn rs256() {
        signs_and_verifies(rsa_signer(), "RS256").await;
    }

    #[tokio::test]
    async fn ps256() {
        signs_and_verifies(rsa_signer().with_algorithm("PS256").unwrap(), "PS256").await;
    }

    #[tokio::test]
    async fn es256() {
        signs_and_verifies(ec_signer(), "ES256").await;
    }

    #[tokio::test]
    async fn es384() {
        signs_and_verifies(p384_signer(), "ES384").await;
    }

    #[tokio::test]
    async fn eddsa() {
        signs_and_verifies(ed25519_signer(), "EdDSA").await;
    }

    #[test]
    fn a_sec1_p384_key_is_refused() {
        // SEQUENCE { version 1, the key, [0] the ID of the curve }
        let mut der = vec![0x30, 0x3e, 2, 1, 1, 4, 0x30];
        let key = p384::SecretKey::from_pkcs8_pem(&keys::pem("p384")).unwrap();
        der.extend(key.to_bytes());
        der.extend([0xa0, 7, 6, 5, 0x2b, 0x81, 4, 0, 0x22]);
        let got = ZitadelPemSigner::from_pem(&pem("EC PRIVATE KEY", &der));
        assert_eq!(code(got), Some("config_invalid"));
    }

    #[test]
    fn a_sec1_p256_key_is_refused() {
        let got = ZitadelPemSigner::from_pem(&sec1_pem("ec"));
        assert_eq!(code(got), Some("config_invalid"));
    }
}

/// An own algorithm that accepts every signature.
struct Trusts(&'static str);

impl ZitadelAlgorithm for Trusts {
    fn name(&self) -> &'static str {
        self.0
    }

    fn verify(&self, _: &ZitadelPublicKey, _: &[u8], _: &[u8]) -> Result<()> {
        Ok(())
    }
}

fn blocks_the_own_algorithm(name: &'static str) {
    let jwt = ZitadelJwt::parse(&token(&format!(r#"{{"alg":"{name}"}}"#), "{}")).unwrap();
    let algorithms: [Arc<dyn ZitadelAlgorithm>; 1] = [Arc::new(Trusts(name))];
    let got = jwt.verify(ec_signer().public_key(), &algorithms);
    assert_eq!(code(got), Some("token_invalid"));
}

mod own_algorithms_named_none_or_hmac_are_blocked {
    use super::*;

    #[test]
    fn none() {
        blocks_the_own_algorithm("none");
    }

    #[test]
    fn none_in_capitals() {
        blocks_the_own_algorithm("None");
    }

    #[test]
    fn hs256() {
        blocks_the_own_algorithm("HS256");
    }
}

#[test]
fn an_rsa_key_of_more_than_8192_bits_is_read() {
    let mut n = [0_u8; 1125];
    getrandom::fill(&mut n).unwrap();
    n[0] |= 0x80;
    n[1124] |= 1;
    let jwk = json!({"kty": "RSA", "e": "AQAB", "n": encode(&n)});
    ZitadelPublicKey::from_jwk(&jwk).unwrap();
}

#[test]
fn an_rsa_key_of_2047_bits_is_refused() {
    use rsa::pkcs8::EncodePrivateKey as _;
    let mut rng = getrandom::rand_core::UnwrapErr(getrandom::SysRng);
    let key = rsa::PrivateKey::new(&mut rng, 2047).unwrap();
    let pem = key.to_pkcs8_pem(rsa::pkcs8::LineEnding::LF).unwrap();
    assert_eq!(
        code(ZitadelPemSigner::from_pem(&pem)),
        Some("config_invalid")
    );
    assert_eq!(
        code(ZitadelPemDecrypter::from_pem(&pem)),
        Some("config_invalid")
    );
    let jwk = json!({"kty": "RSA", "e": encode(&key.e_bytes()), "n": encode(&key.n_bytes())});
    assert_eq!(
        code(ZitadelPublicKey::from_jwk(&jwk)),
        Some("config_invalid")
    );
}

mod verify_refuses_none_and_critical {
    use super::*;

    #[test]
    fn another_algorithm_than_the_one_of_an_rsa_key() {
        let mut jwk = crate::testkit::rsa_signer().public_key().to_jwk();
        jwk.as_object_mut().unwrap().remove("alg");
        let key = ZitadelPublicKey::from_jwk(&jwk).unwrap();
        assert!(key.allows("RS256"));
        assert!(!key.allows("PS256"));
    }

    #[test]
    fn none() {
        let none = ZitadelJwt::parse(&token(r#"{"alg":"none"}"#, "{}")).unwrap();
        let algorithms = ZitadelStandardAlgorithms::all();
        let got = none.verify(ec_signer().public_key(), &algorithms);
        assert_eq!(code(got), Some("token_invalid"));
    }

    #[tokio::test]
    async fn critical_header() {
        let critical = ZitadelJwt::sign(&ec_signer(), json!({"crit": ["x"]}), &json!({}))
            .await
            .unwrap();
        assert_eq!(code(ZitadelJwt::parse(&critical)), Some("token_invalid"));
    }

    #[tokio::test]
    async fn every_key_that_can_be_meant_is_tried() {
        let signer = crate::testkit::rsa_signer();
        let token = ZitadelJwt::sign(&signer, json!({}), &json!({"sub": "ada"}))
            .await
            .unwrap();
        let jwt = ZitadelJwt::parse(&token).unwrap();
        let other = crate::testkit::ec_signer().public_key().clone();
        let keys = [other, signer.public_key().clone()];
        let algorithms = ZitadelStandardAlgorithms::all();
        assert!(jwt.verify_any(&keys, &algorithms).is_ok());
        assert!(jwt.verify_any(&keys[..1], &algorithms).is_err());
    }
}

fn refuses_to_parse(bad: &str) {
    assert_eq!(code(ZitadelJwt::parse(bad)), Some("token_invalid"));
}
mod parse_refuses_bad_tokens {
    use super::*;

    #[test]
    fn empty() {
        refuses_to_parse("");
    }

    #[test]
    fn two_parts() {
        refuses_to_parse("a.b");
    }

    #[test]
    fn not_base64() {
        // The vectors of RFC 4648.
        for (plain, text) in [
            ("", ""),
            ("f", "Zg=="),
            ("fo", "Zm8="),
            ("foobar", "Zm9vYmFy"),
        ] {
            assert_eq!(crate::jose::encode_standard(plain.as_bytes()), text);
            assert_eq!(
                crate::jose::decode_standard(text),
                Some(plain.as_bytes().to_vec())
            );
        }
        for text in ["Zg", "Zg=", "Zh==", "Zm9v====", "Zm9-", "Zm 9"] {
            assert_eq!(crate::jose::decode_standard(text), None, "{text}");
        }
        for text in ["A", "Zh", "Zg==", "Zm+v", "Zm9v\n"] {
            assert!(crate::jose::decode(text).is_err(), "{text}");
        }
        assert_eq!(crate::jose::encode(&[0xfb, 0xff]), "-_8");
        refuses_to_parse("a.b.c");
    }

    #[test]
    fn claims_not_an_object() {
        refuses_to_parse("e30.bnVsbA.x");
    }
}

/// Checks the claims at the time 1000 with a leeway of 60 seconds.
fn checked(claims: serde_json::Value, want: Option<&str>) {
    let claims: ZitadelClaims = serde_json::from_value(claims).unwrap();
    assert_eq!(code(claims.check_time(1000, 60)), want);
}
mod check_time {
    use super::*;

    #[test]
    fn ok() {
        checked(json!({"exp": 1100}), None);
    }

    #[test]
    fn within_the_leeway() {
        checked(json!({"exp": 990}), None);
    }

    #[test]
    fn expired() {
        checked(json!({"exp": 900}), Some("token_expired"));
    }

    #[test]
    fn at_the_end_of_the_leeway() {
        checked(json!({"exp": 940}), Some("token_expired"));
    }

    #[test]
    fn without_expiry() {
        checked(json!({}), Some("token_invalid"));
    }

    #[test]
    fn not_yet_valid() {
        checked(json!({"exp": 2000, "nbf": 1500}), Some("token_invalid"));
    }

    #[test]
    fn issued_at_the_leeway() {
        checked(json!({"exp": 5000, "iat": 1060}), None);
    }

    #[test]
    fn issued_past_the_leeway() {
        checked(json!({"exp": 5000, "iat": 1061}), Some("token_invalid"));
    }

    #[test]
    fn issued_in_the_future() {
        checked(json!({"exp": 2000, "iat": 1500}), Some("token_invalid"));
    }
}

mod check_time_reads_numbers_as_node_does {
    use super::*;

    #[test]
    fn an_integer_past_the_limit_is_refused() {
        checked(
            json!({"exp": 10_000_000_000_000_000_u64}),
            Some("token_invalid"),
        );
    }

    #[test]
    fn a_negative_not_before_is_accepted() {
        checked(json!({"exp": 1100, "nbf": -1, "iat": -1}), None);
    }

    #[test]
    fn a_negative_expiry_is_expired() {
        checked(json!({"exp": -1}), Some("token_expired"));
    }

    #[test]
    fn a_fraction_of_a_second_is_kept() {
        checked(json!({"exp": 1100, "nbf": 1060.5}), Some("token_invalid"));
    }

    #[test]
    fn an_expired_token_for_another_audience_is_expired() {
        let claims: ZitadelClaims =
            serde_json::from_value(json!({"iss": "a", "aud": "b", "exp": 1})).unwrap();
        let got = claims.check("x", &["y"], 1000, 60);
        assert_eq!(code(got), Some("token_expired"));
    }
}

mod claims {
    use super::*;

    fn read() -> ZitadelClaims {
        serde_json::from_value(json!({"aud": ["a", "b"], "sub": "x", "one": "y"})).unwrap()
    }

    #[test]
    fn a_list() {
        assert_eq!(read().strings("aud"), ["a", "b"]);
    }

    #[test]
    fn a_string() {
        assert_eq!(read().string("sub"), Some("x"));
    }

    #[test]
    fn one_string_as_a_list() {
        assert_eq!(read().strings("one"), ["y"]);
    }

    #[test]
    fn a_missing_claim() {
        assert_eq!(read().strings("none").len(), 0);
    }

    #[test]
    fn a_string_that_is_no_number() {
        assert_eq!(read().number("sub"), None);
    }
}

#[test]
fn signer_refuses_wrong_algorithm() {
    assert_eq!(
        code(ec_signer().with_algorithm("RS256")),
        Some("config_invalid")
    );
}

fn key_file() -> serde_json::Value {
    json!({"type": "serviceaccount", "keyId": "7", "userId": "42", "key": keys::pem("ec")})
}

fn refuses_the_key_file(bad: &str) {
    let got = ZitadelKeyFileSigner::from_json(bad);
    assert_eq!(code(got), Some("config_invalid"));
}
mod key_file_signer {
    use super::*;

    #[tokio::test]
    async fn of_a_service_account() {
        let signer = ZitadelKeyFileSigner::from_json(&key_file().to_string()).unwrap();
        assert_eq!(signer.subject(), "42");
        assert_eq!(signer.public_key().key_id().unwrap().as_str(), "7");
        assert_ne!(signer.sign(b"x").await.unwrap().len(), 0);
    }

    #[test]
    fn of_an_application() {
        let file = json!({"keyId": "7", "clientId": "app", "key": keys::pem("ec")});
        let signer = ZitadelKeyFileSigner::from_json(&file.to_string()).unwrap();
        assert_eq!(signer.subject(), "app");
    }

    #[test]
    fn not_json() {
        refuses_the_key_file("{");
    }

    #[test]
    fn empty() {
        refuses_the_key_file("{}");
    }

    #[test]
    fn bad_key() {
        refuses_the_key_file(r#"{"keyId":"1","userId":"2","key":"x"}"#);
    }

    #[test]
    fn from_a_file() {
        let path = std::env::temp_dir().join(format!("zitadel-key-{}.json", std::process::id()));
        std::fs::write(&path, key_file().to_string()).unwrap();
        let opened = ZitadelKeyFileSigner::open(&path);
        std::fs::remove_file(&path).unwrap();
        assert_eq!(opened.unwrap().subject(), "42");
    }

    #[test]
    fn missing_file() {
        let got = ZitadelKeyFileSigner::open("does-not-exist.json");
        assert_eq!(code(got), Some("config_invalid"));
    }
}

/// A compact JWE with `ECDH-ES+A256KW` and `A256GCM` for the key `ec`.
fn encrypted(plaintext: &[u8]) -> String {
    let header = r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}"#;
    keys::jwe("ec", header, plaintext, keys::Jwe::default())
}

async fn refuses_to_decrypt(body: &[u8]) {
    let decrypter = ZitadelPemDecrypter::from_pem(&keys::pem("ec")).unwrap();
    let opened = decrypter.decrypt(body).await;
    assert_eq!(code(opened), Some("token_invalid"));
}
mod pem_decrypter {
    use super::*;

    #[tokio::test]
    async fn opens() {
        let decrypter = ZitadelPemDecrypter::from_pem(&keys::pem("ec")).unwrap();
        let opened = decrypter.decrypt(encrypted(b"body").as_bytes()).await;
        assert_eq!(opened.unwrap(), b"body");
    }

    #[test]
    fn a_sec1_key_is_refused() {
        let got = ZitadelPemDecrypter::from_pem(&sec1_pem("ec"));
        assert_eq!(code(got), Some("config_invalid"));
    }

    #[tokio::test]
    async fn junk() {
        refuses_to_decrypt(b"junk").await;
    }

    #[tokio::test]
    async fn empty_parts() {
        refuses_to_decrypt(b"a.b.c.d.e").await;
    }

    #[test]
    fn bad_key() {
        let got = ZitadelPemDecrypter::from_pem("x");
        assert_eq!(code(got), Some("config_invalid"));
    }

    #[test]
    fn weak_key() {
        let vectors = json_jwe();
        let pem = vectors["weakPrivateKeyPem"].as_str().unwrap();
        assert_eq!(
            code(ZitadelPemDecrypter::from_pem(pem)),
            Some("config_invalid")
        );
        assert_eq!(
            code(ZitadelPemSigner::from_pem(pem)),
            Some("config_invalid")
        );
    }
}

#[test]
fn thumbprint_rfc7638_vector() {
    let jwk = json!({"kty": "RSA", "e": "AQAB", "n": "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw"});
    let key = ZitadelPublicKey::from_jwk(&jwk).unwrap();
    assert_eq!(
        key.thumbprint().as_str(),
        "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs"
    );
}

#[test]
fn thumbprint_vectors() {
    for case in json_thumbprint()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let key = ZitadelPublicKey::from_jwk(&case["jwk"]).unwrap();
        assert_eq!(
            key.thumbprint().as_str(),
            case["thumbprint"].as_str().unwrap()
        );
    }
}

#[tokio::test]
async fn jwe_vectors() {
    let vectors = json_jwe();
    let pem = |name: &str| ZitadelPemDecrypter::from_pem(vectors[name].as_str().unwrap()).unwrap();
    let (rsa, ec) = (pem("privateKeyPem"), pem("ecPrivateKeyPem"));
    for case in json_jwe()
        .pointer("/cases")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        let decrypter = if case["key"] == "ec" { &ec } else { &rsa };
        let token = case["token"].as_str().unwrap();
        let plain = decrypter.decrypt(token.as_bytes()).await.ok();
        let want = case["plaintext"].as_str().map(|t| t.as_bytes().to_vec());
        assert_eq!(plain, want, "{}", case["name"]);
    }
}

#[test]
fn refused_keys() {
    for case in json_jwt()
        .pointer("/refusedKeys")
        .expect("a section")
        .as_array()
        .expect("a list")
        .clone()
    {
        assert!(
            ZitadelPublicKey::from_jwk(&case["jwk"]).is_err(),
            "{}",
            case["name"]
        );
    }
}

fn json_thumbprint() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "jwk": serde_json::json!({ "kty": serde_json::Value::from("RSA"), "n": serde_json::Value::from("0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw"), "e": serde_json::Value::from("AQAB"), "alg": serde_json::Value::from("RS256"), "kid": serde_json::Value::from("2011-04-29") }), "thumbprint": serde_json::Value::from("NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs") })]) })
}

fn json_jwe() -> serde_json::Value {
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("RSA-OAEP-256 with A256GCM"), "token": serde_json::Value::from(keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#, b"hello", keys::Jwe::default())), "plaintext": serde_json::Value::from("hello") }), serde_json::json!({ "name": serde_json::Value::from("RSA-OAEP-256 with A128CBC-HS256"), "token": serde_json::Value::from(keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A128CBC-HS256"}"#, b"hello", keys::Jwe::default())), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("changed"), "token": serde_json::Value::from(keys::changed(&keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#, b"hello", keys::Jwe::default()), 4)), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("RSA1_5"), "token": serde_json::Value::from(keys::jwe("rsa", r#"{"alg":"RSA1_5","enc":"A256GCM"}"#, b"hello", keys::Jwe { pkcs1: true, ..Default::default() })), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("not encrypted"), "token": serde_json::Value::from("a.b.c"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("ECDH-ES+A256KW with A256GCM"), "key": serde_json::Value::from("ec"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}"#, b"hello", keys::Jwe::default())), "plaintext": serde_json::Value::from("hello") }), serde_json::json!({ "name": serde_json::Value::from("ECDH-ES without key wrap"), "key": serde_json::Value::from("ec"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES","enc":"A256GCM","epk":{epk}}"#, b"hello", keys::Jwe { direct: true, ..Default::default() })), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("ECDH-ES+A256KW with A128GCM"), "key": serde_json::Value::from("ec"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A128GCM","epk":{epk}}"#, b"hello", keys::Jwe { cek: Some(16), ..Default::default() })), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("apu and apv"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk},"apu":"c2VuZGVy","apv":"cmVjZWl2ZXI"}"#, b"hello", keys::Jwe { apu: "sender", apv: "receiver", ..Default::default() })), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::from("hello") }), serde_json::json!({ "name": serde_json::Value::from("white space around the token"), "token": serde_json::Value::from(format!("\n {} \r\n", keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#, b"hello", keys::Jwe::default()))), "plaintext": serde_json::Value::from("hello") }), serde_json::json!({ "name": serde_json::Value::from("crit that is null"), "token": serde_json::Value::from(keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM","crit":null}"#, b"hello", keys::Jwe::default())), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("crit that names a header"), "token": serde_json::Value::from(keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM","crit":["x"],"x":1}"#, b"hello", keys::Jwe::default())), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("zip"), "token": serde_json::Value::from(keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM","zip":"DEF"}"#, b"hello", keys::Jwe::default())), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("zip that is null"), "token": serde_json::Value::from(keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM","zip":null}"#, b"hello", keys::Jwe::default())), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("tag of 12 bytes"), "token": serde_json::Value::from({ let token = keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#, b"hello", keys::Jwe::default()); token[..token.len() - 6].to_owned() }), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("initial value of 16 bytes"), "token": serde_json::Value::from(keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#, b"hello", keys::Jwe { iv: Some(16), ..Default::default() })), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("content key of 16 bytes"), "token": serde_json::Value::from(keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#, b"hello", keys::Jwe { cek: Some(16), ..Default::default() })), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("alg in lower case"), "token": serde_json::Value::from(keys::jwe("rsa", r#"{"alg":"rsa-oaep-256","enc":"A256GCM"}"#, b"hello", keys::Jwe::default())), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("enc in upper case"), "token": serde_json::Value::from(keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","ENC":"A256GCM"}"#, b"hello", keys::Jwe::default())), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("four parts"), "token": serde_json::Value::from({ let token = keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#, b"hello", keys::Jwe::default()); token.rsplit_once('.').unwrap().0.to_owned() }), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("six parts"), "token": serde_json::Value::from(format!("{}.AAAA", keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#, b"hello", keys::Jwe::default()))), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("header that is a list"), "token": serde_json::Value::from(keys::jwe("rsa", "[]", b"hello", keys::Jwe::default())), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("padding"), "token": serde_json::Value::from(format!("{}==", keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#, b"hello", keys::Jwe::default()))), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("line break in a part"), "token": serde_json::Value::from(keys::split_ciphertext(&keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#, b"hello", keys::Jwe::default()))), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("unused bits set"), "token": serde_json::Value::from(keys::unused_bits(&keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#, b"hello", keys::Jwe::default()))), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("RSA algorithm for an EC key"), "token": serde_json::Value::from(keys::jwe("rsa", r#"{"alg":"RSA-OAEP-256","enc":"A256GCM"}"#, b"hello", keys::Jwe::default())), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("EC algorithm for an RSA key"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}"#, b"hello", keys::Jwe::default())), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk that is missing"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM"}"#, b"hello", keys::Jwe::default())), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk of another key type"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}"#, b"hello", keys::Jwe { epk: Some(json!({"kty": "RSA"})), ..Default::default() })), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk that names another curve"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}"#, b"hello", keys::Jwe { epk: Some(json!({"crv": "P-384"})), ..Default::default() })), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk on P-384"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}"#, b"hello", keys::Jwe { epk: Some(keys::p384_members()), ..Default::default() })), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk with a private member"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}"#, b"hello", keys::Jwe { epk: Some(json!({"d": keys::private_member("other-ec")})), ..Default::default() })), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk with a coordinate that is a list"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}"#, b"hello", keys::Jwe { epk: Some(json!({"x": [keys::private_member("other-ec")]})), ..Default::default() })), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk that is not on the curve"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}"#, b"hello", keys::Jwe { epk: Some(json!({"y": crate::jose::encode(&[1; 32])})), ..Default::default() })), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("wrapped key changed"), "token": serde_json::Value::from(keys::changed(&keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk}}"#, b"hello", keys::Jwe::default()), 1)), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("apu that is a number"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk},"apu":1}"#, b"hello", keys::Jwe::default())), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("apu that is not base64url"), "token": serde_json::Value::from(keys::jwe("ec", r#"{"alg":"ECDH-ES+A256KW","enc":"A256GCM","epk":{epk},"apu":"!"}"#, b"hello", keys::Jwe::default())), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null })]), "privateKeyPem": serde_json::Value::from(keys::pem("rsa")), "ecPrivateKeyPem": serde_json::Value::from(keys::pem("ec")), "weakPrivateKeyPem": serde_json::Value::from(keys::pem("weak")) })
}

fn json_jwt() -> serde_json::Value {
    serde_json::json!({ "refusedKeys": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("private member"), "jwk": keys::jwk_with("ec", serde_json::json!({ "d": serde_json::Value::from(keys::private_member("ec")) })) }), serde_json::json!({ "name": serde_json::Value::from("coordinates of the wrong length"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("EC"), "x": serde_json::Value::from("NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxww"), "y": serde_json::Value::from("4W_E7oZatcQ4JP1lF9GjK6l0fHQ5NLW1NvP7Iy3cq9vY"), "crv": serde_json::Value::from("P-256") }) }), serde_json::json!({ "name": serde_json::Value::from("padded coordinate"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("EC"), "x": serde_json::Value::from("NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxw-E="), "y": serde_json::Value::from("b8Tuhlq1xDgk_WUX0aMrqXR8dDk0tbU28_sjLdyr29g"), "crv": serde_json::Value::from("P-256") }) }), serde_json::json!({ "name": serde_json::Value::from("RSA exponent of one"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("RSA"), "n": serde_json::Value::from("prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw"), "e": serde_json::Value::from("AQ") }) }), serde_json::json!({ "name": serde_json::Value::from("RSA exponent that is even"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("RSA"), "n": serde_json::Value::from("prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw"), "e": serde_json::Value::from("BA") }) })]) })
}

mod issuer_audience_and_text {
    use super::*;

    fn checked_for(claims: serde_json::Value) -> Option<&'static str> {
        let claims: ZitadelClaims = serde_json::from_value(claims).unwrap();
        code(claims.check("https://issuer.test", &["api"], 1000, 60))
    }

    #[test]
    fn a_token_of_the_issuer_and_audience_passes() {
        assert_eq!(
            checked_for(json!({"exp": 1100, "iss": "https://issuer.test", "aud": "api"})),
            None
        );
    }

    #[test]
    fn another_issuer_is_refused() {
        assert_eq!(
            checked_for(json!({"exp": 1100, "iss": "https://other.test", "aud": "api"})),
            Some("token_invalid")
        );
    }

    #[test]
    fn another_audience_is_refused() {
        assert_eq!(
            checked_for(json!({"exp": 1100, "iss": "https://issuer.test", "aud": ["other"]})),
            Some("token_invalid")
        );
    }

    #[test]
    fn an_audience_as_text_is_read() {
        assert_eq!(
            checked_for(json!({"exp": 1100, "iss": "https://issuer.test", "aud": "api"})),
            None
        );
    }

    #[test]
    fn an_audience_as_a_list_is_read() {
        assert_eq!(
            checked_for(json!({"exp": 1100, "iss": "https://issuer.test", "aud": ["x", "api"]})),
            None
        );
    }

    #[test]
    fn a_base64url_value_decodes_to_its_bytes() {
        let bytes = crate::jose::decode("-_8").unwrap();
        assert_eq!(bytes, vec![0xfb, 0xff]);
        assert_eq!(encode(&bytes), "-_8");
    }

    #[test]
    fn the_public_jwk_of_a_pem_signer_has_no_private_member() {
        assert!(ec_signer().public_key().to_jwk().get("d").is_none());
        assert!(rsa_signer().public_key().to_jwk().get("d").is_none());
    }

    #[test]
    fn a_pem_signer_refuses_text_that_is_not_a_key() {
        let got = ZitadelPemSigner::from_pem("x");
        assert_eq!(code(got), Some("config_invalid"));
    }

    #[test]
    fn a_pem_signer_refuses_a_malformed_body() {
        let got = ZitadelPemSigner::from_pem(
            "-----BEGIN PRIVATE KEY-----\n!!!\n-----END PRIVATE KEY-----\n",
        );
        assert_eq!(code(got), Some("config_invalid"));
    }

    #[tokio::test]
    async fn a_token_with_a_changed_payload_is_refused() {
        let signer = ec_signer();
        let token = ZitadelJwt::sign(&signer, json!({}), &json!({"sub": "ada"}))
            .await
            .unwrap();
        let changed = encode(json!({"sub": "eve"}).to_string().as_bytes());
        let mut parts: Vec<&str> = token.split('.').collect();
        parts[1] = changed.as_str();
        let jwt = ZitadelJwt::parse(&parts.join(".")).unwrap();
        let algorithms = ZitadelStandardAlgorithms::all();
        let got = jwt.verify(signer.public_key(), &algorithms);
        assert_eq!(code(got), Some("token_invalid"));
    }

    #[test]
    fn only_asymmetric_algorithms_are_listed() {
        let names: Vec<&str> = ZitadelStandardAlgorithms::all()
            .iter()
            .map(|algorithm| algorithm.name())
            .collect();
        assert_eq!(names, ["RS256", "PS256", "ES256", "ES384", "EdDSA"]);
    }
}

mod key_file_and_decrypter_keys {
    use super::*;

    #[test]
    fn a_key_file_with_a_pkcs1_key_is_read() {
        use rsa::pkcs1::EncodeRsaPrivateKey as _;
        use rsa::pkcs8::DecodePrivateKey as _;
        let key = rsa::RsaPrivateKey::from_pkcs8_pem(&keys::pem("rsa")).unwrap();
        let pkcs1 = key.to_pkcs1_pem(rsa::pkcs8::LineEnding::LF).unwrap();
        let file = json!({"type": "serviceaccount", "keyId": "7", "userId": "42", "key": &*pkcs1});
        let signer = ZitadelKeyFileSigner::from_json(&file.to_string()).unwrap();
        assert_eq!(signer.subject(), "42");
    }

    #[test]
    fn a_key_file_that_is_null_is_refused() {
        refuses_the_key_file("null");
    }

    #[test]
    fn a_key_file_without_a_subject_is_refused() {
        refuses_the_key_file(&json!({"keyId": "7", "key": keys::pem("ec")}).to_string());
    }

    #[tokio::test]
    async fn an_rsa_decrypter_opens_a_token_from_pem() {
        let header = r#"{"alg":"RSA1_5","enc":"A256GCM"}"#;
        let options = keys::Jwe {
            pkcs1: true,
            ..keys::Jwe::default()
        };
        let body = keys::jwe("rsa", header, b"body", options);
        let decrypter = ZitadelPemDecrypter::from_pem(&keys::pem("rsa")).unwrap();
        let opened = decrypter.decrypt(body.as_bytes()).await;
        assert_eq!(opened.unwrap(), b"body");
    }
}
