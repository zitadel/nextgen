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
        let vectors = crate::vectors::load("jwe.json");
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
    for case in crate::vectors::cases("thumbprint.json", "cases") {
        let key = ZitadelPublicKey::from_jwk(&case["jwk"]).unwrap();
        assert_eq!(
            key.thumbprint().as_str(),
            case["thumbprint"].as_str().unwrap()
        );
        case.passed();
    }
}

#[tokio::test]
async fn jwe_vectors() {
    let vectors = crate::vectors::load("jwe.json");
    let pem = |name: &str| ZitadelPemDecrypter::from_pem(vectors[name].as_str().unwrap()).unwrap();
    let (rsa, ec) = (pem("privateKeyPem"), pem("ecPrivateKeyPem"));
    for case in crate::vectors::cases("jwe.json", "cases") {
        let decrypter = if case["key"] == "ec" { &ec } else { &rsa };
        let token = case["token"].as_str().unwrap();
        let plain = decrypter.decrypt(token.as_bytes()).await.ok();
        let want = case["plaintext"].as_str().map(|t| t.as_bytes().to_vec());
        assert_eq!(plain, want, "{}", case["name"]);
        case.passed();
    }
}

#[test]
fn refused_keys() {
    for case in crate::vectors::cases("jwt.json", "refusedKeys") {
        assert!(
            ZitadelPublicKey::from_jwk(&case["jwk"]).is_err(),
            "{}",
            case["name"]
        );
        case.passed();
    }
}
