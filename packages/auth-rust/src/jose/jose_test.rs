#![allow(clippy::unreadable_literal)]
use super::*;
use crate::testkit::{ec_signer, rsa_signer};
use p256::pkcs8::EncodePrivateKey;

fn ec_pem(seed: u8) -> String {
    p256::SecretKey::from_slice(&[seed; 32])
        .unwrap()
        .to_pkcs8_pem(p256::pkcs8::LineEnding::LF)
        .unwrap()
        .to_string()
}

fn p384_signer() -> ZitadelPemSigner {
    let key = p384::SecretKey::from_slice(&[5; 48]).unwrap();
    let pem = key.to_pkcs8_pem(p256::pkcs8::LineEnding::LF).unwrap();
    ZitadelPemSigner::from_pem(&pem).unwrap()
}

fn ed25519_signer() -> ZitadelPemSigner {
    // PKCS#8 of an Ed25519 key: a fixed prefix, then the 32 bytes of the key.
    let mut der = vec![
        0x30, 0x2e, 2, 1, 0, 0x30, 5, 6, 3, 0x2b, 0x65, 0x70, 4, 0x22, 4, 0x20,
    ];
    der.extend([6; 32]);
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
fn sec1_pem(seed: u8) -> String {
    // SEQUENCE { version 1, the key, [0] the ID of the curve }
    let mut der = vec![0x30, 0x31, 2, 1, 1, 4, 0x20];
    der.extend([seed; 32]);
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
    let other = ZitadelPemSigner::from_pem(&ec_pem(11)).unwrap();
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

    #[tokio::test]
    async fn es384_with_a_sec1_key() {
        // SEQUENCE { version 1, the key, [0] the ID of the curve }
        let mut der = vec![0x30, 0x3e, 2, 1, 1, 4, 0x30];
        der.extend([5; 48]);
        der.extend([0xa0, 7, 6, 5, 0x2b, 0x81, 4, 0, 0x22]);
        let signer = ZitadelPemSigner::from_pem(&pem("EC PRIVATE KEY", &der)).unwrap();
        signs_and_verifies(signer, "ES384").await;
    }

    #[tokio::test]
    async fn es256_with_a_sec1_key() {
        let signer = ZitadelPemSigner::from_pem(&sec1_pem(12)).unwrap();
        signs_and_verifies(signer, "ES256").await;
    }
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
    json!({"type": "serviceaccount", "keyId": "7", "userId": "42", "key": ec_pem(3)})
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
        let file = json!({"keyId": "7", "clientId": "app", "key": ec_pem(3)});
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

/// A compact JWE with `ECDH-ES+A256KW` and `A256GCM` for the key of the seed 7.
fn encrypted(plaintext: &[u8]) -> String {
    use aes_gcm::aead::{Aead, KeyInit as _, Payload};
    let secret = p256::SecretKey::from_slice(&[7; 32]).unwrap();
    let ephemeral = p256::SecretKey::from_slice(&[9; 32]).unwrap();
    let public = ephemeral.public_key();
    let point = p256::elliptic_curve::sec1::ToSec1Point::to_sec1_point(&public, false);
    let point = point.as_bytes();
    let header = json!({"alg": "ECDH-ES+A256KW", "enc": "A256GCM",
        "epk": {"kty": "EC", "crv": "P-256",
                "x": encode(&point[1..33]), "y": encode(&point[33..])}});
    let header = encode(header.to_string().as_bytes());
    let shared = p256::ecdh::diffie_hellman(
        ephemeral.to_nonzero_scalar(),
        secret.public_key().as_affine(),
    );
    let kek = concat_kdf(shared.raw_secret_bytes(), "ECDH-ES+A256KW", &[], &[]);
    let content = [3_u8; 32];
    let mut wrapped = [0_u8; 40];
    aes_kw::KwAes256::new_from_slice(&kek)
        .unwrap()
        .wrap_key(&content, &mut wrapped)
        .unwrap();
    let sealed = aes_gcm::Aes256Gcm::new_from_slice(&content)
        .unwrap()
        .encrypt(
            &[1_u8; 12].into(),
            Payload {
                msg: plaintext,
                aad: header.as_bytes(),
            },
        )
        .unwrap();
    let (text, tag) = sealed.split_at(sealed.len() - 16);
    format!(
        "{header}.{}.{}.{}.{}",
        encode(&wrapped),
        encode(&[1; 12]),
        encode(text),
        encode(tag)
    )
}

async fn refuses_to_decrypt(body: &[u8]) {
    let decrypter = ZitadelPemDecrypter::from_pem(&ec_pem(7)).unwrap();
    let opened = decrypter.decrypt(body).await;
    assert_eq!(code(opened), Some("token_invalid"));
}
mod pem_decrypter {
    use super::*;

    #[tokio::test]
    async fn opens() {
        let decrypter = ZitadelPemDecrypter::from_pem(&ec_pem(7)).unwrap();
        let opened = decrypter.decrypt(encrypted(b"body").as_bytes()).await;
        assert_eq!(opened.unwrap(), b"body");
    }

    #[tokio::test]
    async fn opens_with_a_sec1_key() {
        let decrypter = ZitadelPemDecrypter::from_pem(&sec1_pem(7)).unwrap();
        let opened = decrypter.decrypt(encrypted(b"body").as_bytes()).await;
        assert_eq!(opened.unwrap(), b"body");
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
    serde_json::json!({ "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("RSA-OAEP-256 with A256GCM"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.lNWKiho2zRMLOY7SpItfwKMpCv__2hVgbCUDYiPW-29M_aYNhSt9G67oLkmOK49_Ieg0UM0dQOkDT1KbHLE76sRR01gpdevySY-Hp9G_XRhCLIbBsvBWDy1ude8K-IOhgX3EAuvmi5GtjJkMkI48U4fGEfyljjKVdtYsu80PMpR2Z1KzMgYHBrG9QUTqxonSv6u3eUGASjxnCW0ibXTn-IAf_9DM6_wStG1k1z3l-oIfoz1Fi4SzsxHoPnv9nkFlIr2llCFLFDYqgl9G1n-_xUkF1MwnCfng4oDenqm5QBVhH68CL89K34RbNE7p2R14xH7aIUi1gGNc8gGBLaqFUQ.hlwyyiApf4dO4vSQ.DakDlCE.6WI-Z0YP15eP72Ya_YbDtA"), "plaintext": serde_json::Value::from("hello") }), serde_json::json!({ "name": serde_json::Value::from("RSA-OAEP-256 with A128CBC-HS256"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMTI4Q0JDLUhTMjU2In0.XSsbf__dvzJGZX14Cy4lsLVCr_IHzBTh1C6VT3t6hnX_47P2tb0q2JngBvNEqgsxLcFGyv6YemR4FfC5mLIyY3pnuRmzhaJ0UGYvu5D8iGdZDX8pBYkWgxJwA0YE0v1iGcKZBjkPtcdDJIjoo9PzXRfKPhSZzu-ptMB1nPUtppiO1S1zzNJ7ZBWk9S5m303wDurBLUB1A82WRgsip_4e5lM6cHwEf_7pARHYHFJBzmzEPmEhcAdmaooV1-Wh8TYFLLiOF1IReiVoHG3gmhVuWuNrZkLn_IZXxAIb5_giYmcM0YH-46WqTaVq8H9_rxMkG7cLDS1alXMMr1iM7FO41A.MR6crpHmnFWhSt5M0WInsQ.2S-j2sLBSvqNMK_7udxFAQ.2jq2X2sj_6kP4nV9uL-7QQ"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("changed"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.lNWKiho2zRMLOY7SpItfwKMpCv__2hVgbCUDYiPW-29M_aYNhSt9G67oLkmOK49_Ieg0UM0dQOkDT1KbHLE76sRR01gpdevySY-Hp9G_XRhCLIbBsvBWDy1ude8K-IOhgX3EAuvmi5GtjJkMkI48U4fGEfyljjKVdtYsu80PMpR2Z1KzMgYHBrG9QUTqxonSv6u3eUGASjxnCW0ibXTn-IAf_9DM6_wStG1k1z3l-oIfoz1Fi4SzsxHoPnv9nkFlIr2llCFLFDYqgl9G1n-_xUkF1MwnCfng4oDenqm5QBVhH68CL89K34RbNE7p2R14xH7aIUi1gGNc8gGBLaqFUQ.hlwyyiApf4dO4vSQ.DakDlCE.6WI-Z0YP15eP72Ya_YAAAA"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("RSA1_5"), "token": serde_json::Value::from("eyJhbGciOiJSU0ExXzUiLCJlbmMiOiJBMjU2R0NNIn0.oSzRwxjnm7UNw2i2x_Pp9jf6OffHSODfXjN2AICZJQoYKk-JWjo3GC-WiJ4YIQTHTNo9rFn6AyeDTph1ia07ACj0RI6Va_iLFq8L0ZYucxldKJpzm88Os1cAyxaI9WonehlJvPLlh5JPNaTBhSQ2RTScmJU5paTH50hk1O0WfcsT79v-MOwc3-6htUvkxV9IWZ-SvN9ned2p2WPhjJQ6dbcrQAG4UwuJ8P8L7SUt5oenRdxSLUtYLXfd24dCxao4vzIiFqc1ezDZKRSDPNKBGkIR_c2msMxU-GDBZdlaG1Lx2TKDgYqnQGYtEV-BeKZV4a54a4q2yzCgzxHnbczxUQ.OnjuTllcOCjWGncM.mVVlRK4.P49meSu4hYS99mkdV5Otjw"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("not encrypted"), "token": serde_json::Value::from("a.b.c"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("ECDH-ES+A256KW with A256GCM"), "key": serde_json::Value::from("ec"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiI2czliRXotVTFOT0pSRUZfekx3Tnk3cExFWkZnNXNmVlJHc3NIVlN2TGpvIiwieSI6InpPaFhBcEtaN3N0Q0FtWlVlYnVmWEdZRXNsZ0Z5WmFSbXMzaEtLelFsRFEifX0.294L1YwGWMjaQMKIyYpmfT2kqkPlZcq9cZRXubGiWAoz1stzMHcSSw.AkFiC6mQIfd7GpLM.ea8SCE4.xaZKg47d0_fnqLycliMs5g"), "plaintext": serde_json::Value::from("hello") }), serde_json::json!({ "name": serde_json::Value::from("ECDH-ES without key wrap"), "key": serde_json::Value::from("ec"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTIiwiZW5jIjoiQTI1NkdDTSIsImVwayI6eyJrdHkiOiJFQyIsImNydiI6IlAtMjU2IiwieCI6Inh0VHZaM1QzZnJadDNEVGo4QndpMUxVczJGTjVpU1pMT2tiSUk2MVpCUkUiLCJ5IjoiQ2dzQVNXc2t5XzlfY0stZUpieEZjR3VjRXR4b25WaGtQMWtObzFjX05DNCJ9fQ..5-iJhvN_BsfuIxRV.ZtvQtgE.d2_eh1_1QpWL5oQhiaykpw"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("ECDH-ES+A256KW with A128GCM"), "key": serde_json::Value::from("ec"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkExMjhHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJ4YnFaZXdLWDAzNklhZlh6SVBSQmlMcU1sTnlXa0ZMQWNza0xIWmVoWFhZIiwieSI6InRiRF9qOHpCTFJzYzR3bWxDM2M4Y0ZFejl1M0U5VlhraUd2VGdvWjcxeXcifX0.9Sfjo6_u31aX1p0ofP9sExh9d93QtAlw.IOUPa3hnRTUNJCtM.rlqe-e0.KdHv2U9xwwxU35bN9Wz62g"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("apu and apv"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiI2OVoxU0hVMEdXbEFZdEVrY3VMRXZCRWZia2tOOWdwaU5iRWlXbEdrUzJBIiwieSI6Ik5zUklrYkswN3VSaDdtSTRSS3ZlLTB5N2N1ZFl4VnMzTW1fODc2b0ktc0kifSwiYXB1IjoiYzJWdVpHVnkiLCJhcHYiOiJjbVZqWldsMlpYSSJ9.-w0b_VoBI-d_T9Cr_WQdEuKDI6WCt8yOnM6jDx0OU3yaiNKGSzIVOw.73kTh1yBFcJe2k4E.yBGFh7I.d2ODFTcqaAXIXarqbA-KHA"), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::from("hello") }), serde_json::json!({ "name": serde_json::Value::from("white space around the token"), "token": serde_json::Value::from("\n eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.HwmDfYYNuTH3bAyx1wpk6GpA6xoSrxQJYytUol6MOYCL8xXjgizbTcpENjsmkOaJ8KD3Q2nnM8VQhSe_HsMiBJIwnsqeSQN2aoMxEO_ckQfyQcirYhV-tUaoOMXg2pbCfBN3n32vPCOh2GZio48N2KF99Y6pN3O_lbDhVp-5eV8tCg0iCysI04bh9aqSvoD9mRGcEhdNBeXJGwejN0kyaz6iqHxylj30HP40SamzHtIT2KtBEGV82PRCjM6j-HZochZypIVDRWGbIpj-E1vyI66f9hHw97CHMxWlw0Z5q2TYNIp9J0Z6C6S3cbGEeF2xZge75Z8mIIsYbBIqoeL-OQ.dokcqlZ-Psxedngk.HJUEnM4.XTO8mC7IWm9tkO-oSGL0qw \r\n"), "plaintext": serde_json::Value::from("hello") }), serde_json::json!({ "name": serde_json::Value::from("crit that is null"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIiwiY3JpdCI6bnVsbH0.tImiGm7DHwbdt_kdCRqNPi0vvjoHDv-P2qD3N-zgM79rUZATjckAqnFjPOVRfXyMp9UnuMl--GZkgfaUwjLm19ykYjBdz5izffspz9S7it6yeovxCQhcft24wqK3HF_tWnZOGRvAYRC28hzDtyGHxd4FmkYiylb2RcURMORoejUtlGSsLIF3XBV2DyJlCPBgrX9vLrk6-iWzlYuqoZI4J70uqixGib8iexlnDRL4TFWQbZ1-kwsunI9L9it0Ph7MjLANhChd8CW5UJOX9RVcJwF61sZRjL_f51vQ-gK6B7TXCWF0fqjM62h5bwVUdO-Y1JcNSopUxrZt7TIT0SlMFw.-sNh8j5BNRPBTiTM.YpNCCUU.bmFzOKPXqwn3g7F-usWv5w"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("crit that names a header"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIiwiY3JpdCI6WyJ4Il0sIngiOjF9.TdjrhUjHjCLmNNeUzFxhVl9x_bFPzeeym0gd84Yw-0a-inG8Lgqd5XKNsJvA0sji-4VV_fXx1d99JaNMV6hmjy4lDM-5bXKlIF36VM7KLinsIMr5szsDAsjPXSntApf_rex4pASRSUguct1b7Wgk7UbNRE394ozCjagAEQX68FOcsGu2M2CZXPi8bVxMy2NX30PkoRfIeC-_3Zg4yTmblvial5jfvKqVXkgYWwLRRao2x1mHfP9iPo2PUMyUb6bp8egE02C1MpnrjrJ6iPR5tYqUTrQEWTioCxNiiF5btkKx3GNQ5XxqUBMowleECcaRgDrp4SY7vdAlzwSFdQ2crg.Xq7tgE2Via72l_e9.WAK_yOU.ros4cKKMO8rOPK0M94PmqA"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("zip"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIiwiemlwIjoiREVGIn0.PCyWOwkhqoBZA0rip-7NhdcM1e_qlWD8QwJXbRBiq5IOBDSv3KLzLeONu3mE50pAJqZfE-ifXrBYCKUMzkEFgjplbWw9uPZ_7bk0-IgTxRVaLCkSef18mSyxjUx3SDgFWH1BFUtWFVUv7MfTwjx97MUCxtcSN8e_psAtrCOzBCNNX9sG_WmrO1dnQAz-mguLw4K94J3TxwxP6dwyfmW2v5qseVouKEIPe08GmJmtpOVTMgG3RAF-QEaaH8fGNR3ZhotmIEUXpb4vBEPOy0kXNzjdaz3SYwU_blcbNxW0oCnFaFX3muUzWaaw8OJKDYt9EjUbpMrDkl3Rq6mshZbJbQ.XAjsNo6llXb2m86k.iHKxjdI.qKII36OtLDxSkx6EmPY3MA"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("zip that is null"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIiwiemlwIjpudWxsfQ.ZvSXXnlCO228wwhiWZO4JHIiiKHCghDfXTW-ZfWFniXYhZpPyir5PelaDvUTbwhHp5DybqclY4DwD6wSGlYPMwSz5wxFfxPE91UsA9wnXZXmGm9UBADCAVm2U-ce9iaWTnA2rlCw0grXzY2ham8TaXPZBV1CBnZrHmFCTbpNJ6jopiS-xQmImVJeRzoIxd7BeajBHvhrVsM6Sve6_B4orvG5XaokgjEu12V_0i3JbTVKbkPSA51SJAkQJkoSuy-UQzilDcEwFBzVZOz0RlRj1ALIUUBqyWkiPc7W-S56IzlPbOlB8JaNw8F4h33XLtnotnQZZKEAoMgEj1orPBRy8A.6dJOLoQhL_ibmh5v.2kPDO3I.AgONRzx4V140i_hktPjSBA"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("tag of 12 bytes"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.B2k7v8E1Lmu3wlJHO7EMqQRK3fyv8CnZDo2NopVHKc-GQItee8bSGV-LZuJKtp3DhdAIu3C1tKIwVlgD6CP1EgQwO6eWc7jDwRFPwFDp0vR1aURVwvQBkU2MfWRTyyZCSnvRpXbfoYcQWpC_eo_o1752a-cfuN75TpffnjNZ9ugpSK87Lq7miorAqcsKqXdy82svz0qa8PcOYzUJtkpr7WJH65LWXGDWxqCRDOCnYpNChjDdR0YHQpWbbQwPDdJwHs0vI0sn7gzgSiBiDY-tPYm7l6mqnZDjm7YcjRunA_ZmjyYcqcRnMziUWtkqC5TiTYkipE9WqQncSwLsbXph4A.EDUym0TblaFpKzOu.MXbTvWg.TqtUBYVnbjQn0fs4"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("initial value of 16 bytes"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.oBfpAWd7OabrDkhpN4D5p_AZRmGTUsJ2X1dXX7jHR97J5-8zk13g_CFZhVVB1b1ivuk0hKzs3xdnv0fc76XkWdr4ZmQfzIXUOQs90WZXVqKAAy_2Xl17ttqv49VqYb-uGky2ixEc4l-bPYmB1x_6XwRFxz8QJaqMAizsbkDjZ4KcV-LIvbfw85_Cc-Jz5rnEZqJsH8jI-hQYd0ho746959x66FV8kaSopVDXskWNzvsugLW9hzYEFRePnkdApdK5ZMu5J87JgntnGhoeaKLhBfEfzULbrQtGwvYPvhEn5QVc83QWB7iA3TjFSWMUDZlAwKpGvVvEmEqBdsDkzRvYqg.Ukv5QUOSq9oZw_XivvykhA.OafKOXo.QKSjXD6TQ8nAGtTZLdhRBg"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("content key of 16 bytes"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.Eo97ILvKwZyzwSJBUE2QHuHdyFVp5S3auaDx2CoJFlACfvDcI8fgJa5b1GVuJVXlMT9fH60gVT0HoYpWrUb1TQ2LbadFNZvdcrsHy1S_6aDTPo1eEg0Vn33SLCQIGsIKtdXZcoOOR3o7QS7xpY2w6kVRewUVYMM4QiBN3rubB0_jhbSNoz7wRwBNMZG1J2coEyAQ9qvrlZjU0TOscILWNJlgc6D82MOS5svvqEk44mbeeAs8nPkKC4StCOMAuyMCxcjnj1ebFvkHSjIHVUg9prWCRJhhtpPxOp5t3uyZ-Cvb8EUG91jvJWxEdk_YGyKbSBCXspUOgnKJsC6wLPhqTA.AaAANc384bMyL-4X.yTDayqM.hAy4tmpwKMjwlQpnE-64CQ"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("alg in lower case"), "token": serde_json::Value::from("eyJhbGciOiJyc2Etb2FlcC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.0m4YxAYpIIjD3B9PlOXofZoDZtX2PFX_7bJvzKc52U-3gsA5Kz0Bc5807qwNOP1p7v5svaLL2r-QBdYaYuyRf_YvsGysoTR1PL1Bvjj03j43Pcd4jH9osNoyUOHCSjf6KNom2g7yruEBxkGiACfrFajeQTMPYS6i8Qp3jDraTYABjHg30W2-05-k2dsj_DUh5jvUA-knBTSlljtXvUc8Z-AVjORwc1_JXgGcoXTad5CaEWDi4yMQZ9Fr-B_fQSzkHL3AdE9Vxbsi-H0OfruAzmgirmnZ1jTIUEKy89JOdhQhnJZVObCAt-FosXTt6m5NuW0TQ3TRMPNCDA8rgjYpZw.Omjp7WkNNcBCUD1O.9CnpYpM.-JjRMekkuyTzVYWGwKjKow"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("enc in upper case"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJFTkMiOiJBMjU2R0NNIn0.sZDLIJ6LxtjZXmDgpB7qTJe0DZaQTcZ9aE3MCbQb2ENreWTqx05OW7Y88-YiKMdhHbhZMtfyHS__iD07cHSlNiIoOBnAds6mjw1sV8aYFp2G5Ds0FoqLdi3tPFXzSMyxw-ftGec5U22mcNtlbNobzCtaO8Yyjgk4dTllHm7LQeIhrJNJs9Ip98OhxpFBTKMo-BLr-jrD_PeBBsndFo-yH68k_bCIY7N9KUpvkVnZ9Zg3xYekKCDJ6UX9cM-0vBqYSjI2KovWMHfxKKnoCEYb4hifJ3iBAi7RMTUk_rcNBtHPkM1n5xTNMpXWdhzpr6nfmO44abtncG_eUCBrRoi28g._UwVhBOttaI1A-8s.P-iXdzU.x2GErtaMvqye5a3GSooejw"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("four parts"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.b9bJw6tea_AT2TrUNL-jmeJliRQdd9l_cVsMjdb-ml1VW4s1Ky--SkWWpjAdd0pNTPGpt1FUeKDmN7O2p-mNXQtllcvEcIh0v3XQAXWe1vzqt3dOdOaaRmg5GjIcqtubxmhgjaILHkchIqPMnxG7KPWcDUMUFBRlRYmk7tNe5ssc7SRZFkAEPbAoUcqOZXBP0qXLZIuECJ3Zp0BNwZ2AypM7ywyu4vBldzM3XqZMLbwszVHmy0ZtOVhJ9UL2HaNh446fmqUsM7Fzw-VZs-3z065Zgz-rOylYdKXfnveuOM_O0sLbqRORqsmAudtwvLQIrfYOK49jEgHbSvSpaZ4i2g.0xZaLzOEHQjlmdrj.fpkti2Y"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("six parts"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.oP6qkUW6Lrq5aQAbLayrZGgYBEQBQ43n7kZBsP8FAjK6TjLrEFUAvrTa2XmK846oLmu2w_TcaKEpzxqNuNx1tR8MUVUbBDwysu2YgnxndFUhcCYRYvVi8eHzF_yGR9ETCvt_da0yQ9H-Z3GDtzekBgU0l488At1CV9eVyUtpCCAenhqIyS_YH1PDQ1KGxHn9qt2f09i52jTM0qoSgqlb-wAg_RFHdg4yw4Uv31ruUAbLcIsvjtu5h_S5j7MuRJdtGzeq0qV0v9rJ4OErBAmX0RjdTnBXM8Cj_hvYJy71-ibrjzZBTDo7dqVZzf6mau5ydZ5d1u4FRsTJ9naPEGT0wQ.MTNiAhDqx31j4Y6u.8mIox0Q.bFWyATC8P3uyYyzGxP1qnw.AAAA"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("header that is a list"), "token": serde_json::Value::from("W10.27KPwVMxDUWNi3YjV8SD35q2HqD6UFDHN4meIMAFMDfAltYwWJ7VcyJVa9SY56uTQ6ngUBh3jysZbBPsjrfioVbXvD5IX2NUtmiPolXYcHxatM70nUYPhf9bMpcE_ZO4xTsqKH-Fgltb1C6Ye-G6p2QgwhY-8jtvqgnVvmSFR5zeRe0cv4DLqLxhKgMajVCrchwGvenUJhYQal-OT0TI2da9dHEp9I2x9iXz5WDvyVo7bDxAEc_JmkyxoysfZam3QU6owEREva6f3QAkIIZhxJIAuO_8ydToj0BeAwdRP2p7t5ebn8Dz9E2Wub6g7AvxE9Y5EAo6aUVa8h4tKHjNJA.hCVD125BMpGdXIxz.AqfTrzE.UfIBQI-7rb-ATEmAXMbZRg"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("padding"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.QR9YmYF0kQhBtegy5A9qwVFuq_lErwKObRsNV75fYhnGFZLMYKGMy3g3FGtjqfvRqSuXiNU6YHWkV7MYvKRizlae4tSzOSJpSHnoIGBGHV7j8C2Py_n0nfQrlhcJz-vsKdVeVwTGwFHFF1F3DOPv6KYsFFM4EwWapAooiFDn5dsTxmrrZI5Xih5KACmaEBtGs1gnxGL1wfJvxuvHlZIwr-bAvMHUAynDo1yjxVEmYluuhjzSs24myCp_pYjAguQb6YzrrDA8JeabhIm78cYmGv-2b08Q_RPkBc6QQ_2K9KcqhMByUi2seGOhWiG57U2gjsIONHjlbARwCLD2Ik4OWw.tEdUVgDyEpdZ9eWV.mbhxKu0.RSr1yqndMyyCg2MM4z_90g=="), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("line break in a part"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.4WG7zGl1oIHJoKiSJWN7EexZtgNLjZdws0TgN4-YYYPdMtYKfo6aF06OwV90XpKnXocs5M9MruHUMP-Y4G_Hrd-GjcI0bBrTwQQugsOWtprLYARhEMWkuxtgwhzrlfC1_HlaztuN3msOBPj2a6kNY1M8XeodYeBAiAyDDBXWDMvXRgXlYP1xDl2sR78Zo2iDYZ1Md8ZhUt3Yr4dQlfw5Jl_zza4LQjFTyaIplRc5qYInAbgm8x8s51cy3WhLKiI5hJ89_mp07hAWzV3gxkI8Z62p0lPrg8T35kJxEESmxDDJLN49d_kVOTtUfk1K7dQiQsGw8pn1FNwhvxuOMjjGMg.AHzwGt1_Xc9w5y2L.cE\nz29Zc.XpG7iTtD8pxZQK8a-BPCSg"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("unused bits set"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.N8vw54YrL7jRlDZmeBq8BvceUQyOIHpO9E-Dj4cWyRm85_bzuCRqWIqULXlhcy-RsvFMZyEfsG5_oQyxGJhegP0TP6LWDxCuv9-0ujysFEIgxnoMeWgn8ewzZDrl1pB863YJNaqSC9RB29QXGMAwoz1U4803bF82EW1XVPWymwsznadCtu8gL0su-IwfJknwbJ6z0050lKwlugJZ54aTkhG5RLf28rx_SbvAaSb2l6uWW4edo7CPduqT2ZElghB1fK6b2SAcrLJ53-nJgE56vCS3fnaOC_KQmiWYjgfw56VDMWLkvpWmQGUL8cWnHB1BKz1-8SSu5lQt4NTS62q_3w.RoKD57fJHYNJPgyW.FkUUKRI.PjOMhnh5XvSRLZsyJeCTrB"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("RSA algorithm for an EC key"), "token": serde_json::Value::from("eyJhbGciOiJSU0EtT0FFUC0yNTYiLCJlbmMiOiJBMjU2R0NNIn0.AZqXkJTuza4p2xC-zQ0ZADoi6fxmsThZWf8_ojzeb3_PoVGt2ugsJQMpUt1rpymqq0bHSBZ_8ItgbSaucEJow0kO15iXVf90gNI3K5ru6nYp-Ktj-5V6pnaGMph1uzq6wcqPWcwsriEVdD8ANxV21vQcLoD_EkncMrWW9I0M2N0jsMqq6J20WTgjBqy5QMYozd6Lg6Has0tarhMqUI1Ap4akqhFY59wRyHrV-5jaDMvIhveZnTNCSw7J7GIIFEvJIgq4rMsq3kzUaAadLBLMexMARU3rRl9sONElDkA1OO7waPrNi50321rkt35P9GOx0gxMx6KOEWYDEDhyRiIJlg.e-RfOvalKFqzI7hX.wNuagMQ.RZdE5AoN4RM8NHVR7lLSOg"), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("EC algorithm for an RSA key"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJST1JSVUdQZ25zOUZMdFdzYXNEakFfS2twdEJHUTd6UlE0bFJUcmR0UDFVIiwieSI6IlpTVVBkM3VpQTNaYk5qWWVCYnNBYndfbDV4V1JHSTZrb1Z4MHgzSjhKLWsifX0.mc7lPCXMieMUHnqvufsq4166Ja6iVY2DSjaOVtMY3CzSiiDQRZWEQA.20g1c4dRYrJBBRew.jQydw9Q.xEyQd8pxRMOeCeeerU4JdA"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk that is missing"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00ifQ.uby8wMDHnBRcUDuEV_x7wABJ2XnBEjVSLpoR0s2L1eHe_qwoxKnp6g.XXvtSorxu-L_GDe7.4Yuus20.aw-SuphOjDyl2Y_O0Mw83Q"), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk of another key type"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiUlNBIiwiY3J2IjoiUC0yNTYiLCJ4IjoiTzJpdHFPcXNBTDVhMDhqVlZ6QzRHZHJmVW42VUwza2xLRGFlMHNNYU5HSSIsInkiOiI4Uk1udzlESURkLVo2T0lHcUxmSHpLZTlBMGotbG9KTjFxUWZlZzIwZ0pjIn19.Hh5PriiJOVD_lmmbdj1FQv7WBwiuAx1B7FyBAKjbBX1bNyV-ggVxVA.z_60rw2FjWoKPxR4.lAAQ9qc.JjWOnEi_NERHjrG8HIYwmw"), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk that names another curve"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTM4NCIsIngiOiI5d205MWNBbWZyZmZWQ3VMWmZOR1JOUThpcE5Ed2l6ZTNfeTRKN2tRMHNBIiwieSI6Il9HSU45MGpjaGZkb3ZmYUNfNkxldzdRWkQxUThZWmkyRTg0eUZhSlI5R1kifX0._e9011afPYHhtZDj291ODbedHPKpisKY_rykwPYNn-k7S4m32Yvxkg.Xm5Q9BY5GV6Irdem.8R2t6KU.5630i55aGpyiUkWUfdTmRA"), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk on P-384"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTM4NCIsIngiOiJsMUFFczRYcER1NTV4UGNFdVlvemI3dUl3V2xPT25lTE9WbXNwZGM4SE9CbTFJeGU1NWtvb2EyVzN1TDN1am5DIiwieSI6InkxZWszQ2pjaTIzOS0wSzgyaXlIWjdseWVTbHVCQ1Q5R3Ita1VRYmZzdmtqaFdGSF9wRmhPSm9CYzY1OGFBU3IifX0.IzXVxCIIYfJZ61z_nIHxoXy7wbsDUlbo5c_jAeylZa5BIp0kiq-BLQ.B6ja07CKktmiB3kc.EGd1e2g.ctNuaSmpNtNq9aVrW4AdMg"), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk with a private member"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJpMjVJMk14cXZTbW9LTEN2azFVbVIzekY2TmprSGxONjhYVnRDWThCSjRBIiwieSI6Im81ZlpJNDJSR09PUXZlV2RnMDgyLUFUU1hOajVDUDg0YTVtWHVmdTFuU3MiLCJkIjoiQVEifX0.Si511D4ROFiPK4N6Q9yVcfJtNjLPEm0Kuhsv935jATKYQK4q2Zk7PA.PM1VYzJ765SmEVyv.HEl19Go.2q0M9Ml_fdAnIeVz8MkOpg"), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk with a coordinate that is a list"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOlsiS0cyMGxHV09VRFl0dEV3S3IyS2pRVlFPdUxlZU50N1JHckxDZnNwU05hSSJdLCJ5IjoiSXJWcTZ6RnJGel9oS1FwNVNPQU9jY21WV2FqLVRfSHd3alBCbURJQmZKVSJ9fQ.e3MYiIysw10BCfnOg-K8yGSj9Bfqrg12zfjVpIeASQct0ovfk5FA-Q.OzDJo_BoS81gL0FL.Ows2f0o.3XezDFBvyLUCxFf8--g7Lg"), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("epk that is not on the curve"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJrWUVDUFBPR0NFb1BxMXJ2aUl5TWthQzZzcnBoWFZiX1Z6LUdUVUNCSXI4IiwieSI6IkFRRUJBUUVCQVFFQkFRRUJBUUVCQVFFQkFRRUJBUUVCQVFFQkFRRUJBUUUifX0.ocEwMFgtHT6sSwSIKvPNphyQdFFoocKqJeji56SuUFy0qS9incol0Q.ecIedGNkUApzQ2c9.iY3pOY8.hD8sVcqC7V82W3Hlg10_Fg"), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("wrapped key changed"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJiakpTZGoxT3hvY0EtdUpJMHBCR0xqTEFoNXZrUFhNNk9vSW1WekhwRE1rIiwieSI6InhuNk0xRGpuWHlnMkNIWmhBZjlRU0tOd0xDeHBWcDdvaGEwUGJkTEpLLUUifX0.ATexuOd9VABEbCqGsBREhwtcMYBsxYNME87hdAuAsGK3efRsNkXDUA.B-GSY9uIGh_3NRkD.Jk6wygo.ZlPW0k6JcFxxTWSfO7ipdw"), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("apu that is a number"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiI0dGVEQk1udmVmcUY2ZHAxbkFlTjE0aWtpWnV0OUplcHYwZkkzSVc4YUJrIiwieSI6IlhNOVc3NG9qbFhpWGVDUnRiRHZPZm1mVjBZVnJseGtSY2c1ZzAycmgxNUkifSwiYXB1IjoxfQ.9hwWwqLYSw9dAnktiZc0GEzCzcJkAAZK-7SP14ywTmkpIp2v0QILjA.PwNh2K0IUsv6_t1L.RAW83LE.a3SC4mwUOFqQq1M4fgoqfA"), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("apu that is not base64url"), "token": serde_json::Value::from("eyJhbGciOiJFQ0RILUVTK0EyNTZLVyIsImVuYyI6IkEyNTZHQ00iLCJlcGsiOnsia3R5IjoiRUMiLCJjcnYiOiJQLTI1NiIsIngiOiJUYk9NVTJ3NmZ1cW1PYVdDZGNGNVJzM3A4NU5Fb21ZRW80ZmpteEdXSGxNIiwieSI6Ikdndnhya3prS0NSNWFUUk54a2t0UWRrU2M5QVhLbHh1c2t1RnFLcXU5eFkifSwiYXB1IjoiISJ9.127ap0PI2Uo-R-bJsKS1b2T4y0fFXYHgSZH4vx9qjBcWRyHGhDoyJQ.-a4R9S4_Kh_KCzBl.ffaaSzQ.ymxtIrFDjBvpIou7KGJD3g"), "key": serde_json::Value::from("ec"), "plaintext": serde_json::Value::Null })]), "privateKeyPem": serde_json::Value::from("-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQDhsvRvmAqU/WfV\nYAAUTL/IAxriV2B1qRbLSULfA7FQafWrOQo35/HZ1x5SGjZkEJE/4DO51pFBcvo2\n++vBwbY2DZq4xerSjHiRivAJFWxg0dnp+VRTMzNMA2d2DQpepclv6BluSHLOxep4\n0Y/KOJcFQ9hQ8nq2oi0NQ20Z225P122DiX/SR6myhkp0tJgtf5ONRZl8FMTP2Bh0\n0/KuK+S98O5H324CTWYuHfF2tv9wDELeZY9YUnyiiSOstgOZ5MOOLOQspYY+rxf6\nox9Ga9GtqhuDwCOxkmg9clyPzSYd6Qi6wSElnozF7nuiugDn8ZwMPn90Wc3L9usC\nK6FU4MmxAgMBAAECggEAFiP1AKF8oEL/lZn2SAeDZL6RO5TwvHoa51RHgBMfqNDM\nLcDJtNRHEGSe79TscwKBDTAUQu2+kBoUW6J47SfwlPreq7OWppLrHPPxOiLk39aW\nNvKjiAnkxVcsJhN/aet/iD/PhtcKlCgsKS/9mAvXHMgcB0zSJupf2wY7RKcW+jPr\nt6RMLs2AKYox5rfop+vj9ImWtjqCVl9HsjD6Sj4982WRCvw+hHWXOeP91bXo537c\nTG/8kCG2K2//USdmu+lCOFLPLAiRO9fY2eNsXz4bW85k5QLfEHzINNMxBCcc/Ekn\nEuKAhqsThYifjGyP7ZUMB91a8daGasnmg/nqxSmwFQKBgQD3Gia57oSncKJtijWt\nOFUXPLcfM4WI3QxPN06NRqnVJcYJQriSt7iLrKjLsHYAJ4gnxCv9BysBCU9xDPZJ\nDrX8X1Y0xncv5vUi11yljck2ToIZRFRyezoc/luxATDzItOovjduJs1U0Qk+KXCa\nuE+pE1cZJnq7cGxcc9h64wzRVwKBgQDp04EfXDqCPGF542AphV7kn/mVFtsblHBb\njvcP0sLCjtRFAMzN9q1lGTOJLQnSlu4dHxJPN2FJ8AZ/40tM/NP79eU9SFOjN8my\nzxX3AcPAr6Q3yfZXSRDzD86QL/Qx48iWqEG6mBk+nzzhNb+R0pNFZv1ZCVzuY1VO\nVPenp+ywNwKBgEypBFKyuNzpiLrLIhP3Yg6ve3Bmn4ryaRs6YVhbD91ctq+wz2pV\nLR/IFSX8PN+XZBpSNgNt8d2Ecez0xIOt2K/PNANzfw6RbIO+pLOH5WC/woTsOfa6\nXDEaiH/FitYje97iBHhb+V/S6jcqzBB0FeKyaVcYJQN5wWR9XC/juNpJAoGBANiK\nOoXkT3rUmCDc5O0OyjZHwEbFh9wet37TAxHwSNUMmJ/egcwrqaB6mjNrNjGD/LeT\nUs1xp/NlCV/eCpodeeNYcRczp+D7hRrGlLzPMY18G0RfEHb8/2lZNh5pime5XsXG\nxDgdKyPHLAYUVHii3ifjnLOb7CgIbbPBFCh7ZsI5AoGAHNFetSNcRzQ542aY6L5B\n91IJnurhbNuF2E+t5jo4hBP2Ced4SSJAdqrZUZP1EO6xT0rV32C4hw46wFeIQBmc\nTXCtZ12XooRKOw1clnb1TzJZPC58+j3rW3Dxvq8qpaez4met0ZYSx4oYic9hg/8h\nRn2g69lia6pzpn8YKu87Ap8=\n-----END PRIVATE KEY-----\n"), "ecPrivateKeyPem": serde_json::Value::from("-----BEGIN PRIVATE KEY-----\nMIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgY4zq4VEmWxS40SUV\ns4bwqu/MtxjflMDDcQkCGqFe0OChRANCAAT8R6r+7EQA8mpYDrXxKteQU62Wo5ZD\nfAnaJHexKVcwFK0VRDXti/s3aRfpBU3HO/wK6M9Qw0vGSWtIxsyNAp0a\n-----END PRIVATE KEY-----\n"), "weakPrivateKeyPem": serde_json::Value::from("-----BEGIN PRIVATE KEY-----\nMIICdgIBADANBgkqhkiG9w0BAQEFAASCAmAwggJcAgEAAoGBALh+UuP+F01yA5p7\nnaTNShEqS40Ox7z1zO3j/3HKUYTI63C14+TaUI4E4bXf/8U85libpjXK+dVY1kfF\nJvRYO7LJlL+2B/1mj86RUsFCcPKozCXqHnIk/2JNHI9KoQZ20y0/HK/A5hMFJjcs\nbRRPdUkZSQLiG80f/l0Y6q7PdI09AgMBAAECgYBoT5QSMBGAyhvbdlT1XtSny+AX\niunHnroVLrm43okkqGzltxF4zS6KfZwYNuPn4rziEG7zLyX+SFIvFfsmX9SwFHQk\nnJo1/HejeSR9sC0eSzIs1Hcoo1amPoBR6HnOxVsABJ98rpemoyQxkUn41JJ0c9pJ\n38YoQNmA4oSNGIaFCQJBAO/Ljo6vQrVkf1G9NosCD5Dhim9YeSnOgT4UAFgVcgaR\nJW2kJZrTVRw7EyGmu/NzT3LuKpo+FZacAhq9/k+5Rp8CQQDE9gz1xuS8C9jd8t/e\nx8JUXZH39iWtjeqZSgYQaD1L1gy9bMIKaG43xS3CbbtKSNpPKQUshUwnDzBPV+14\nCaqjAkEAx1w+2xWOqmwxBe3/aLZ/5n38r/GoWj+bZ9cNKi46LIeDzJHJydylR+E9\nWJ7cZ9yYUv77YFz5acuuXDlVM0bgFQJAKNMXPJpNLu0FtntxC6w8C2CZsNvEU4Tm\n6378Yso4ak+jtF+mmKGstsKYCYTVHUCcf2vxNpkqf64WRVvkTM00IQJAMRKUG6ky\nTdJZwr+QrGVNiRKuQNJqqC9Vw7kIrNy6xxSw6aWlnQNKcafM2W+LnUybZmG4jrYp\nTtIaRPtsOIoq4g==\n-----END PRIVATE KEY-----\n") })
}

fn json_jwt() -> serde_json::Value {
    serde_json::json!({ "audience": serde_json::Value::from("https://api.example.com"), "cases": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("RS256"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.dF_RCsb9ruJ5Aj-meCDa8dxo9uGU7VmxoHP69U3M5Oi5_OvwzT6qKX_NOnW8c5pVeXICSvMEQsyd89gSPJwh7UL8Q6KOuYfLe8AZVoHKZPYjcjKao4raCyrIZKLD75_hwI8TNuewzxWZWIHBAafGcjjuzm7RmRcKHuHpP9QrjLHX4YGQkNLBRrc6Xspxnsf0Uk5npnQdoOT2dAUNHmVcqgjSpImcT85W1011Ei5gxwHbfjVuo7RpeV6YwNqzerx4hvlYFiADYfce86uBm0-_XK8I3cSR4CCCJf6AncaG8rZuQTvqrMJVfChrZc7WT_diw2GfGhHgikQMa1QvFhEpeg"), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("ES256"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLTEiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.tK695EuLDt43C_WLGFkudOYUlmKdQKeni8w-yZ7hw2l1_sg20c24rQXixoVzfXG-uVF0ZR6uFZs3pV8v5MXLFQ"), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("v4 type JWT"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.MHaHi5OB-pOhWsTM3lJ0t-soiusMvyVDYJWuMnUh_yzRf-5MtVV78DqfvGB4cvsI3CMQqXSPOycXvC0s6LUAk7Ob8DOr1H9VlXxOaTMokRFf46yje4MeTxNRzh9oMfd0cxBnQ-TztDfjRDGxWMdelXNT1LIjJOYW8fDVmWlLUyXehjgeo_HNZ-TEXMtlnDNL9WIvUv_4KH_nnHC55kTtBKjzPm_xUlS_1xSC_Islhp8vQPBe_eCLIRUWPSwZbbGsObxGHufJkRSpPfuVg6GVDVj-UPad4HflxQ55jjCykVlkWXCnksWSQHQ0FeiAhvIQrDn7oQDIGLU9Ti1pli6-Fw"), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("expired"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxNzk5OTk2NDAwLCJpYXQiOjE3OTk5OTI4MDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.mn0vLDaWdEL8naotS4qekD9qADaJcs6KmYV57RMAmLw7BeEFp8vKOHOcgLD-aBalxTmGsEyjiIqZsAHrUrQjo7dyVj1_y6FuvIEOIqqHHAe96N0k_lj7fhKWWMcEJdX5NQYrsEWsigqScQ-0-h4ecLGZrpro2xoVQ9m6tfgxnsUxHS8mDvVnfKreEH58DNKcavoNOIZ3PYYaYZM5nbpRUAthw88iIGe4WXWpyBL0vmrpKFSg40-KSQqquJSfeqY3HNDJEpIqni_1BsBEFnA4EuZjWsG5j4PaCv3A7pwdXmFTYGnB66wFYe_6f6ZJYf93H9tf__fQgmwgS69_6HlNug"), "error": serde_json::Value::from("token_expired") }), serde_json::json!({ "name": serde_json::Value::from("not yet valid"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwibmJmIjoxODAwMDAzNjAwLCJzdWIiOiJhZGEifQ.Gc235ZhxkDAE9x2YtudtROajqx-OxV5Jl7ASWRsU2h-utEdCyBguMtl7wFuPxf4z5UauPRBhFsaOAfu3D38YtFaAZ0njI0j61uq_PC6f5_E1a8laeYAXsnZZHdufgRVMFeBZyUDfzGKg4P07oiXKGgFcUM5fe93EISrJZ1W-IhVJNMEoYs-GL7vX4Bh6BClifL8Ur9_syB8pan4LqAcbkL4HgZ4LWXKpBy_W3o-NwtKmqfJtnbGRNnOrXKiX2gEnR2823ForaEzlDEOISgMM-G0nqWREherhglREr9rf6D2jx0DiXcxIXKZ4Y0v-p0JOWaiQE8jLDJaW8B85_u66qQ"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("changed claims"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiZXZlIn0.dF_RCsb9ruJ5Aj-meCDa8dxo9uGU7VmxoHP69U3M5Oi5_OvwzT6qKX_NOnW8c5pVeXICSvMEQsyd89gSPJwh7UL8Q6KOuYfLe8AZVoHKZPYjcjKao4raCyrIZKLD75_hwI8TNuewzxWZWIHBAafGcjjuzm7RmRcKHuHpP9QrjLHX4YGQkNLBRrc6Xspxnsf0Uk5npnQdoOT2dAUNHmVcqgjSpImcT85W1011Ei5gxwHbfjVuo7RpeV6YwNqzerx4hvlYFiADYfce86uBm0-_XK8I3cSR4CCCJf6AncaG8rZuQTvqrMJVfChrZc7WT_diw2GfGhHgikQMa1QvFhEpeg"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("wrong key"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.RoPTK5Fc_tjRyB3S1vJtKbqC4DYQNelZqjcs5fCwMVmfwykXOBQw406BZmGQgHFWKeuRJGycwV3PjoiCzL5myGmuNtfHuudN-hvNRflrtHbFgHbF0hPSBj2oFZM7hwQnsQYNaWhhKIQgvAZEQErKDXcHSydEapzp5Pa-ArnmQ_LBLezoxVVxqVI_jr22Gt666v489H9P4wpZZ_NtjbSmMmJL9t0vPLhmPArQeQTOJX4kZ49XRgcdTxx2kRQweBzfC6FFQ7knLGzcgIw73J9JmzuKxzpS_AQD75Oh-FG0khQzA2cmBUxFnFNqD-RzvrUfXlmw5_GhwGZnieAxo6lJdA"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("wrong issuer"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8vZXZpbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.dR4KE7nRf_88Rw9K_FyRr_v0Tq07kZ-hlT9F8cYcT0dvDTJUK7MIomz1YImQHsq1KiDzm7AzOK1kq6yKDUpZrNMChxoMyF3XVarCu0t3owYzoREug94BDw_s1udPPalmXwG9MzDuuSbkyd-TS-KlYa8wP8DPOiOcvvxkqbK8hvkh6cT-p2Qv4n0cPIl8I-U3k9NP1MrFDK4OsXHQtxfb8XEjBI3cprs1c5-4OeJKjAbv_lx49LBQibesRBCDbaogQWSNzlhr79dP17i7KvY6s0GnEIXshpzwtd0lnBVgv3wISPSLUfsLKaBim4O0UlTGeBybj1u14DBA3SPw2Sx7Cg"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("wrong audience"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOiJodHRwczovL290aGVyLmV4YW1wbGUuY29tIiwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.ZI4_56ZwlmiTgBdAWi778Y9uWZkRO7BOIO2sf_UE0ln_PhAOf5vpts4VnqqB8oVKPgF4wZjjEElQzW_TiOFj47VVAVMw_OAXYfRkqXGh6pnfBWD9h3bm2X4LaR8-Fy-n8-9yN5f-RI7D73cu5Ji8X6yPO2fRnE9SEJEz7t7y6kKHfdy2IToSbjFswx9okZBE1t7z5UZ0GHWib-7esvGUb5onENIoHkmXXBZ4raK2xgH4olzf0YiBbHMsAQLdtsYjYRbs55tmoiF7TB0YAViH7RP1oF_EnoKkhah7v9gORapLnujIhjRHzNsqA0AmIvYmGWfxYDaKgNipud33BDBZdg"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("ID token"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiSldUIn0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwibm9uY2UiOiJuIiwic3ViIjoiYWRhIn0.FQawvjFLXzVt8smtuzDYN_2inY_iF2BdsefqC9JhDCpW_9BuAu8gM_4oe_Hy0zeU_IfhfyfStbLbEoBuLAyxriOzOd0_tfTkRJPJrg_8nPw_IurIdkFlnZ3heohQhGQArLaa5zV2LxPUtk197u4FGZr7FHSHVSkzgxPaGWXAC2ydJgWfu8nPe-TnTOLjJeKqQJaFxBNVl_QakIUwJeDQLZcsxMJzZ1P3DQ5-oA7tsi2q2JoAw87TnLkB728uk7PsfIvDLFPcBVotAtsuKdCTKYl_VdJ8JyzsQaq0qT57XjMMLcEwjSU4gIiwbM0WLBPIYhbuxJJqh4koDkWh4K-ytQ"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("logout token"), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoibG9nb3V0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.JbxWkjk2GVvhaUCTN9-Q_wHaL8zlUsllTxLVmwy4f6EAVKwVCXfa9cVvMFDItEX7hwCrTGKNd9cvyA4T0lP0KU1TZ6lufFmm9W6DfYsVYjCfqx0JJCQaBvEG9hyuPPQ5NrPoyaDPmr2FupZB5J4SyJ-YH6_LvAuGXawh0iKPoCGa_BtPm43MAt0_P5P7InlHvfzMrMSIN7JU5uK9feKGOQeOP5mBYFZ1uzaKh0Fu-NBgoPErNRotoUiFa-xacGy_OlzKwgCUmvLKZm5Rz9bEcebfKrw0oa4Ahlj7oQ09vW1qxfKCrp1HqiDgMOwvDcuAu13bQcjo2jPaR6N1Zea-RQ"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("no algorithm"), "token": serde_json::Value::from("eyJhbGciOiJub25lIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0."), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("public key as HMAC secret"), "token": serde_json::Value::from("eyJhbGciOiJIUzI1NiIsImtpZCI6InJzYS0xIiwidHlwIjoiYXQrand0In0.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.ffSXO6NGN1XBd5Cs8c4fmehcjLOrmtrUrV-JsGek-N4"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("not a token"), "token": serde_json::Value::from("abc"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("strict baseline"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.nTbk9OOnYJ0jvnurSd3BYrRGI61N-sP8nogFGkOI8KGjooSMLnDOKPlHmrS1OFIQQliKSk2Do9wK5GfVMyuSSQ"), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("crit that is null"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCIsImNyaXQiOm51bGx9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0._7Y4Zpe8JQPZ4Ua6XYroX3u46ErH-dpTsSyaDpXXwgemo7HIASzjy7ste7IETnad_nU4qcdv9oD-4gE6pIn9ow"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("alg in upper case"), "token": serde_json::Value::from("eyJraWQiOiJlYy1zdHJpY3QiLCJ0eXAiOiJhdCtqd3QiLCJBTEciOiJFUzI1NiJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.YjKLn4WZ9D8GTr7xCWthDsOvtHkW4shrOHDVLyiWN84I_bUc6RvTqOD_mHkTFEkHwMctjWSp_zu75mTZ7buGHQ"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("padded signature"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.hWsYmI6d-aUwV_wSQKSTNWtAyFVNggwuDljhf3FEh_kvrIYv336xi5NfYcs_bSJYJUjV2zH-O2k1zb-hEe4wZg=="), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("line break in the signature"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.hgQutUrKo8DjL3ZmUmYrtm1A5vrfjm6X2N8uKGZVZE4l3WFnftLBihjjbz__whzumVl5HJOPdtA9HeM_ix\n1DzQ"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("unused bits set in the signature"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.IZDec89YGD9efmUXcDGW42Yq11DJT8IrTBPeseWNvpOfsUZSqdlAPzmZBuOtUwYts3i7RhneSM6O7C83X19wzh"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("nbf that is a string"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjoiMSJ9.ai_Mp53Vp0dKbk3J-svsXbPkANhlzycjKaOP590ccefczk0LnUw1e4AtpO5HL-fcV-N3mhk8K-kRt2gtQNOHTg"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("iat that is a string"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOiIxIiwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiajEiLCJzdWIiOiJhZGEifQ.Y8v0SgabviJGbwrT8L2o77Fk2frM26G4TMMjsudvOisagCJRshvfOx05-VF1oqnAZsvghvsH4Z0MbQwoL67IGQ"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("four parts"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.9GIx-ICZJ8PZNoUtQ4ClkHauDu08fXcE8uR1WS4FgY8QtSX1-FloEKzkJkt8OotEr_cEY4jlXZg6rlJgNLNVgw.AAAA"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("nbf that is null"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjpudWxsfQ.zt24t0awf7F7X248ABsg-RRnGo4iNUyVjo4FwgYimkEwny_tApvTXLzzWb5Gbd3t3H4N66yepjX7ZhMFrdeW8Q"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("PS256"), "token": serde_json::Value::from("eyJhbGciOiJQUzI1NiIsImtpZCI6InJzYS1wc3MiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.i8akhCCTddl1ifs9SQUK_nIvtMOFn0LlBip1ekHBA-ukf8c0S1PSRQnN8aVxzBBywcgniYJnMfpOUkmfyxtJvVGGl9tZc8_qzPr275h9BYs9DL9zQhoJowRzIWTcYrQjvXxuW9813TPYcN2jeSfHB4L5hO-B1AoIkThf6lDekwKD6FimoUxXGlS2NkHhIJrEIak9-UOfSqPMtr-1MDHHJFxlkn-Qjnx3h4C0tyGUPVy4PwzL5MSkp19K7PT2sTEQqdgXVmMP52Z_a30sklQ_OGV60X5Wjh29vms7XZaXh2MDYdOkFZIYd6ATIU9YrWS1d-xYIrxcgdFqPnTmKVECfQ"), "error": serde_json::Value::Null }), serde_json::json!({ "name": serde_json::Value::from("exp that is too large"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxZSszMDAsImlhdCI6MTgwMDAwMDAwMCwiaXNzIjoiaHR0cHM6Ly96aXRhZGVsLmV4YW1wbGUuY29tIiwianRpIjoiajEiLCJzdWIiOiJhZGEifQ.91Ns8FrXv02ExlWq6jzseuDzrQ6dmgQU3uNnIJC3YRqQ2bfsSP0jOKjXb-_dmyyX3jj4in3cyZXw0lBlQLnRtw"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("nbf that is too large"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwibmJmIjoxMDAwMDAwMDAwMDAwMDAwMDAwMH0.YI1pswdm4FW0eXmFs7FsiNl95QKGpm5Ysmq5tFVAPgpsaZU4-kmvP77ZPSoIUnk-np89HquKtnW5VeeDZOCzgw"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("byte order mark before the claims"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.77u_eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.HHctSmqGc7HX3JbE_hzanaFmpLoA8viY9v7oGWj1ULVJb1CksXDTk1Ph7cgRdy2EuoGHqQiWg_tUvH_fuhTyNA"), "error": serde_json::Value::from("token_invalid") }), serde_json::json!({ "name": serde_json::Value::from("claims that are not UTF-8"), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6ImVjLXN0cmljdCIsInR5cCI6ImF0K2p3dCJ9.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIiwieCI6Iv8ifQ.Npk5xOu3W7LwfY1KgdoGxwiR-cmlnaCo_XgJwMJDAmAj9I3wvAJVGMDbacZDEx9elWAiYrGUxdUwOhWzNqXwsA"), "error": serde_json::Value::from("token_invalid") })]), "issuer": serde_json::Value::from("https://zitadel.example.com"), "jwks": serde_json::json!({ "keys": serde_json::Value::Array(vec![serde_json::json!({ "use": serde_json::Value::from("sig"), "kty": serde_json::Value::from("RSA"), "kid": serde_json::Value::from("rsa-1"), "alg": serde_json::Value::from("RS256"), "n": serde_json::Value::from("nf7y-_42UTIBM4EsjFew0fAJaHSI0zBXZoQVJI7jA73YHN_n3PwTE4y-I0qbNwW4fskPVMd_E5CYYvewjo5bMekwhMru-4Sr0UsSTB1KCTmJFaQj9iGwo1q1QK1J-78LjBx2pYfLEKoANiTqbeB5jctAJTXXrJR6dQ2G_Z9RidYGw95qoPOTf6aXOWI1LM7Runk0nYaB5c2SG1k3zAVNwNZzf1tSCF0HRenlMgPwCqyJ9SMZBptJQ7mmu__5IyfcdeHzd8ghiEDXUk0LORidBnBlP4DCm20uglhl1x9YDc_bC_1JDEvVzvicXtLbPKMCD0TFdtS_2rYFx5pnytiT6Q"), "e": serde_json::Value::from("AQAB") }), serde_json::json!({ "use": serde_json::Value::from("sig"), "kty": serde_json::Value::from("EC"), "kid": serde_json::Value::from("ec-1"), "crv": serde_json::Value::from("P-256"), "alg": serde_json::Value::from("ES256"), "x": serde_json::Value::from("DB39wf8werXn6Yahl3T5FmjUe6EJwF3y628cx3TqfOM"), "y": serde_json::Value::from("sSIig7XdNunVc1l-ok3zhfTzWg5gr-Uvl4qnP-PBOzM") }), serde_json::json!({ "kty": serde_json::Value::from("EC"), "x": serde_json::Value::from("tXGKNghAtNU_Bo7WnaYnWhtyHK_KNw_vj8oBF2SGsQw"), "y": serde_json::Value::from("RW4Ty--PcMd2HgXU9a1lLjvlA_DAqizbj5lhxIDFi0A"), "crv": serde_json::Value::from("P-256"), "kid": serde_json::Value::from("ec-strict"), "alg": serde_json::Value::from("ES256"), "use": serde_json::Value::from("sig") }), serde_json::json!({ "kty": serde_json::Value::from("RSA"), "n": serde_json::Value::from("xogdEgqp_-mAuiv-uFZIHTyxulbtlF-YwisC7yRliTFR2SbwEWO0YUcBL4H5a7OhLXpbPbMprPirsOUiDC6yLqxyQqS1MktmVImkBFhCASlmcpJ1MlPEnNzlRnmueMIy0qZUSEpEjdpv58ZovnoxXTNdOvL4Xm-jxIgWrL7dFWoEsZPOGbkQy4nMgyeeGJ1k5Ioq7VmCZjXOwuR222V1buat0ZIsVxvJRC5e7lu4ZkFOA1Z8lwi5Aa5WtzZJg0c8nqX79ov3sUruEF10O1xgE9VsA26_WtFYFHdyje_AoHc_Dezga3scUvQndZtzFfArKTImVRF8iEzgVeaynOlllw"), "e": serde_json::Value::from("AQAB"), "kid": serde_json::Value::from("rsa-pss"), "alg": serde_json::Value::from("PS256"), "use": serde_json::Value::from("sig") })]) }), "now": serde_json::Value::from(1800000000), "refusedKeys": serde_json::Value::Array(vec![serde_json::json!({ "name": serde_json::Value::from("private member"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("EC"), "x": serde_json::Value::from("NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxw-E"), "y": serde_json::Value::from("b8Tuhlq1xDgk_WUX0aMrqXR8dDk0tbU28_sjLdyr29g"), "crv": serde_json::Value::from("P-256"), "d": serde_json::Value::from("SeQco22dzKIv4TDhOk-VKHTg0QBZDnPIdKs_0-S4rUA") }), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0gNGg") }), serde_json::json!({ "name": serde_json::Value::from("coordinates of the wrong length"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("EC"), "x": serde_json::Value::from("NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxww"), "y": serde_json::Value::from("4W_E7oZatcQ4JP1lF9GjK6l0fHQ5NLW1NvP7Iy3cq9vY"), "crv": serde_json::Value::from("P-256") }), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0gNGg") }), serde_json::json!({ "name": serde_json::Value::from("padded coordinate"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("EC"), "x": serde_json::Value::from("NzIthIA7-RlVfp8-7yiAC2Jn9eQoZbLjwiYUBChxw-E="), "y": serde_json::Value::from("b8Tuhlq1xDgk_WUX0aMrqXR8dDk0tbU28_sjLdyr29g"), "crv": serde_json::Value::from("P-256") }), "token": serde_json::Value::from("eyJhbGciOiJFUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.D7w5vWkOWi80pRcarfqBjvbH6zeoIzyj9mEzTlBWueoA5asuo_Ne1DLQ6p1j2E1OA66HaofmDA3HDPDJj0gNGg") }), serde_json::json!({ "name": serde_json::Value::from("RSA exponent of one"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("RSA"), "n": serde_json::Value::from("prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw"), "e": serde_json::Value::from("AQ") }), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH_____________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg") }), serde_json::json!({ "name": serde_json::Value::from("RSA exponent that is even"), "jwk": serde_json::json!({ "kty": serde_json::Value::from("RSA"), "n": serde_json::Value::from("prKx-hleSEya5DbtkTAnfBaqXtD7H3QFrZY2xe40BL8wSaUBDaszmVN7dzasIlUPxjtbHquSHgSW0bsiy3Am_nb--58cwGn7gI6rFaCdDdtlOL88kAwHYxl-e45ILngNVFxobBZZ0Gmiip0_A3ehcxUmLzj7CQU9QnchiOQok39YpeGGumndgNi2yTKA5EOBfMVwRXVOh8X1MQn8Lv1Hjc8R0I2CXYFwyATYmFU9vBkT9E_S4aKaJlNF4fE2v5NDyLSY9y7e0BkV3UrXremgg9V_A1Lpk68_VRlgemythjUboWbgp959twWZuoZitJRHPisaP9_RUvrnxmgDSUjOvw"), "e": serde_json::Value::from("BA") }), "token": serde_json::Value::from("eyJhbGciOiJSUzI1NiIsImtpZCI6InJlZnVzZWQiLCJ0eXAiOiJhdCtqd3QifQ.eyJhdWQiOlsiaHR0cHM6Ly9hcGkuZXhhbXBsZS5jb20iXSwiY2xpZW50X2lkIjoiYXBwIiwiZXhwIjoxODAwMDAzNjAwLCJpYXQiOjE4MDAwMDAwMDAsImlzcyI6Imh0dHBzOi8veml0YWRlbC5leGFtcGxlLmNvbSIsImp0aSI6ImoxIiwic3ViIjoiYWRhIn0.AAH_____________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________________ADAxMA0GCWCGSAFlAwQCAQUABCBEhJAa2eiOmkkJ8jm9_sDP709ervKgmRDGwXJSWqFuPg") })]) })
}
