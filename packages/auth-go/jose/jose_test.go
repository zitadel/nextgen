package jose_test

import (
	"bytes"
	"cmp"
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"errors"
	"maps"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/jwk"
	"go.zitadel.com/auth/jose"
)

func ecKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func pemOf(t *testing.T, key any) []byte {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

func publicKeyOf(t *testing.T, raw []byte) crypto.PublicKey {
	t.Helper()
	var members map[string]any
	if err := json.Unmarshal(raw, &members); err != nil {
		t.Fatal(err)
	}
	key, ok := jwk.Parse(members)
	if !ok {
		t.Fatal("bad key", members)
	}
	return key
}

func TestSignAndVerifyEveryAlgorithm(t *testing.T) {
	t.Parallel()
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for alg, key := range map[string]crypto.Signer{jose.RS256: rsaKey, jose.PS256: rsaKey, jose.ES256: ecKey(t), jose.ES384: p384, jose.EdDSA: ed} {
		signer, err := jose.FromCryptoSigner(key, alg, "k1")
		if err != nil {
			t.Fatal(alg, err)
		}
		token, err := jose.Sign(t.Context(), signer, nil, map[string]any{"sub": "ada"})
		if err != nil {
			t.Fatal(alg, err)
		}
		parsed, err := jose.Parse(token)
		if err != nil {
			t.Fatal(alg, err)
		}
		if err := parsed.Verify(signer.PublicKey(), jose.StandardAlgorithms()); err != nil {
			t.Error(alg, err)
		}
		other, _ := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
		if err := parsed.Verify(other.PublicKey(), jose.StandardAlgorithms()); !errors.Is(err, failure.CodeTokenInvalid) {
			t.Error(alg, "accepted another key", err)
		}
	}
}

func TestVerifyRefusesNoneAndCritical(t *testing.T) {
	t.Parallel()
	signer, _ := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
	encode := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	none, err := jose.Parse(encode(`{"alg":"none"}`) + "." + encode(`{}`) + ".")
	if err != nil {
		t.Fatal(err)
	}
	if none.Verify(signer.PublicKey(), jose.StandardAlgorithms()) == nil {
		t.Error("accepted none")
	}
	token, _ := jose.Sign(t.Context(), signer, map[string]any{"crit": []string{"x"}}, map[string]any{})
	crit, _ := jose.Parse(token)
	if crit.Verify(signer.PublicKey(), jose.StandardAlgorithms()) == nil {
		t.Error("accepted crit")
	}
}

func TestParseRefusesBadTokens(t *testing.T) {
	t.Parallel()
	for _, token := range []string{"", "a.b", "a.b.c", "e30.bnVsbA.x"} {
		if _, err := jose.Parse(token); !errors.Is(err, failure.CodeTokenInvalid) {
			t.Error(token, err)
		}
	}
}

func TestCheckTime(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	for name, c := range map[string]struct {
		claims jose.ZitadelClaims
		want   error
	}{
		"ok":                  {jose.ZitadelClaims{"exp": 1100.0}, nil},
		"leeway":              {jose.ZitadelClaims{"exp": 990.0}, nil},
		"expired":             {jose.ZitadelClaims{"exp": 900.0}, failure.CodeTokenExpired},
		"no exp":              {jose.ZitadelClaims{}, failure.CodeTokenInvalid},
		"not before":          {jose.ZitadelClaims{"exp": 2000.0, "nbf": 1500.0}, failure.CodeTokenInvalid},
		"future iat":          {jose.ZitadelClaims{"exp": 2000.0, "iat": 1500.0}, failure.CodeTokenInvalid},
		"slightly future iat": {jose.ZitadelClaims{"exp": 990.0, "iat": 1010.0}, nil},
	} {
		if err := c.claims.CheckTime(now, time.Minute); !errors.Is(err, c.want) {
			t.Error(name, err)
		}
	}
}

func TestClaims(t *testing.T) {
	t.Parallel()
	c := jose.ZitadelClaims{"aud": []any{"a", "b"}, "sub": "x", "one": "y"}
	if len(c.Strings("aud")) != 2 || c.String("sub") != "x" || c.Strings("one")[0] != "y" || c.Strings("none") != nil {
		t.Fatal(c)
	}
	if _, ok := jose.Claim[int](c, "sub"); ok {
		t.Fatal("wrong type matched")
	}
}

func TestAudienceIsTextOrList(t *testing.T) {
	t.Parallel()
	text := jose.ZitadelClaims{"aud": "a"}
	list := jose.ZitadelClaims{"aud": []any{"b", "a"}}
	if !slices.Equal(text.Strings("aud"), []string{"a"}) || !slices.Equal(list.Strings("aud"), []string{"b", "a"}) {
		t.Fatal(text.Strings("aud"), list.Strings("aud"))
	}
}

func TestSignerRefusesWrongAlgorithm(t *testing.T) {
	t.Parallel()
	if _, err := jose.FromCryptoSigner(ecKey(t), jose.RS256, "k"); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

func TestKeyFileSigner(t *testing.T) {
	t.Parallel()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := json.Marshal(map[string]string{"type": "serviceaccount", "keyId": "7", "userId": "42", "key": string(pemOf(t, key))})
	signer, err := jose.NewKeyFileSigner(file)
	if err != nil {
		t.Fatal(err)
	}
	if signer.Subject() != "42" || signer.PublicKey().KeyID != "7" {
		t.Fatal(signer.Subject(), signer.PublicKey().KeyID)
	}
	for _, bad := range []string{`{`, `{}`, `no json`, `null`, `{"key":"k","keyId":"1"}`, `{"keyId":"1","userId":"2","key":"x"}`} {
		if _, err := jose.NewKeyFileSigner([]byte(bad)); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(bad, err)
		}
	}
	if _, err := jose.OpenKeyFile("does-not-exist.json"); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error(err)
	}
}

func TestPEMDecrypter(t *testing.T) {
	t.Parallel()
	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for name, key := range map[string][]byte{"weak": pemOf(t, weak), "Ed25519": pemOf(t, ed), "P-384": pemOf(t, p384), "junk": []byte("x")} {
		if _, err := jose.NewPEMDecrypter(key); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error("accepted", name, err)
		}
	}
	d, err := jose.NewPEMDecrypter(pemOf(t, ecKey(t)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Decrypt(t.Context(), []byte("junk")); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
}

func TestKeyFileSignerReadsAPKCS1Key(t *testing.T) {
	t.Parallel()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	block := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
	file, _ := json.Marshal(map[string]string{"keyId": "7", "userId": "svc", "key": string(block)})
	signer, err := jose.NewKeyFileSigner(file)
	if err != nil {
		t.Fatal(err)
	}
	if signer.Subject() != "svc" {
		t.Fatal(signer.Subject())
	}
	token, err := jose.Sign(t.Context(), signer, nil, map[string]any{"sub": "svc"})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := jose.Parse(token)
	if err != nil {
		t.Fatal(err)
	}
	if err := parsed.Verify(signer.PublicKey(), jose.StandardAlgorithms()); err != nil {
		t.Fatal(err)
	}
}

func TestPEMSignerRefusesWhatIsNoPrivateKey(t *testing.T) {
	t.Parallel()
	if _, err := jose.NewPEMSigner([]byte("hello"), jose.ES256, "k1"); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

func TestPEMKeysThatCannotBeReadAreRefused(t *testing.T) {
	t.Parallel()
	bad := []byte("-----BEGIN PRIVATE KEY-----\nAAAA\n-----END PRIVATE KEY-----")
	if _, err := jose.NewPEMSigner(bad, jose.ES256, "k1"); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("signer", err)
	}
	if _, err := jose.NewPEMDecrypter(bad); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("decrypter", err)
	}
}

func TestPEMSignerRefusesRSAOfFewerThan2048Bits(t *testing.T) {
	t.Parallel()
	weak, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := jose.NewPEMSigner(pemOf(t, weak), jose.RS256, "k1"); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

func TestPEMSignerAndDecrypterReadTheirKeys(t *testing.T) {
	t.Parallel()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewPEMSigner(pemOf(t, key), jose.RS256, "k1")
	if err != nil {
		t.Fatal(err)
	}
	if signer.PublicKey().Algorithm != jose.RS256 {
		t.Fatal(signer.PublicKey().Algorithm)
	}
	if _, err := jose.NewPEMDecrypter(pemOf(t, key)); err != nil {
		t.Fatal(err)
	}
}

func TestPEMSignerShowsOnlyThePublicKey(t *testing.T) {
	t.Parallel()
	signer, err := jose.NewPEMSigner(pemOf(t, ecKey(t)), jose.ES256, "k1")
	if err != nil {
		t.Fatal(err)
	}
	token, err := jose.Sign(t.Context(), signer, nil, map[string]any{"sub": "ada"})
	if err != nil {
		t.Fatal(err)
	}
	public := signer.PublicKey()
	if _, ok := public.Key.(*ecdsa.PublicKey); !ok {
		t.Fatalf("the signer shows %T", public.Key)
	}
	parsed, err := jose.Parse(token)
	if err != nil {
		t.Fatal(err)
	}
	if err := parsed.Verify(public, jose.StandardAlgorithms()); err != nil {
		t.Fatal(err)
	}
}

func TestChangedTokenOrAnotherKeyIsRefused(t *testing.T) {
	t.Parallel()
	signer, err := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
	if err != nil {
		t.Fatal(err)
	}
	token, err := jose.Sign(t.Context(), signer, nil, map[string]any{"exp": 1000000})
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(token, ".")
	changed := parts[0] + "." + encoded([]byte(`{"sub":"mallory"}`)) + "." + parts[2]
	parsed, err := jose.Parse(changed)
	if err != nil {
		t.Fatal(err)
	}
	if err := parsed.Verify(signer.PublicKey(), jose.StandardAlgorithms()); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Error("changed", err)
	}
	other, err := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := jose.Sign(t.Context(), other, nil, map[string]any{"exp": 1000000})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err = jose.Parse(foreign)
	if err != nil {
		t.Fatal(err)
	}
	if err := parsed.Verify(signer.PublicKey(), jose.StandardAlgorithms()); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Error("another key", err)
	}
}

func TestStandardAlgorithmsAreAsymmetric(t *testing.T) {
	t.Parallel()
	var names []string
	for _, alg := range jose.StandardAlgorithms() {
		names = append(names, alg.Name())
	}
	if !slices.Equal(names, []string{jose.RS256, jose.PS256, jose.ES256, jose.ES384, jose.EdDSA}) {
		t.Fatal(names)
	}
}

func TestThumbprintRFC7638Vector(t *testing.T) {
	t.Parallel()
	key := publicKeyOf(t, []byte(`{"kty":"RSA","n":"0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw","e":"AQAB"}`))
	got, err := jose.Thumbprint(jose.ZitadelPublicKey{Key: key})
	if err != nil || got != "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs" {
		t.Fatal(got, err)
	}
}

func TestThumbprintVectors(t *testing.T) {
	t.Parallel()
	type thumbprintCase struct {
		JWK        json.RawMessage
		Thumbprint jose.ZitadelThumbprint
	}
	for i, c := range []thumbprintCase{
		{
			JWK:        json.RawMessage(`{"kty":"RSA","n":"0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw","e":"AQAB","alg":"RS256","kid":"2011-04-29"}`),
			Thumbprint: "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs",
		},
	} {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			got, err := jose.Thumbprint(jose.ZitadelPublicKey{Key: publicKeyOf(t, c.JWK)})
			if err != nil || got != c.Thumbprint {
				t.Error(got, err)
			}
		})
	}
}

type jweKeys struct {
	rsa *rsa.PrivateKey
	ec  *ecdsa.PrivateKey
}

func newJWEKeys(t *testing.T) jweKeys {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return jweKeys{rsa: key, ec: ecKey(t)}
}

type jweOf struct {
	Raw                            func([]byte) []byte
	Plaintext                      string
	Alg, Enc, APU, APV, Without    string
	Header                         map[string]any
	List                           bool
	KeyLength, IVLength, TagLength int
	EPK                            func(map[string]any, *ecdh.PrivateKey)
	WrappedKey                     func([]byte)
}

func encoded(b []byte) string {
	return base64.RawURLEncoding.EncodeToString(b)
}

func random(t *testing.T, length int) []byte {
	t.Helper()
	b := make([]byte, length)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	return b
}

func pointMembers(key *ecdh.PublicKey, curve string) map[string]any {
	point := key.Bytes()[1:]
	return map[string]any{"kty": "EC", "crv": curve, "x": encoded(point[:len(point)/2]), "y": encoded(point[len(point)/2:])}
}

func p384Members(t *testing.T) func(map[string]any, *ecdh.PrivateKey) {
	t.Helper()
	other, err := ecdh.P384().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return func(members map[string]any, _ *ecdh.PrivateKey) {
		maps.Copy(members, pointMembers(other.PublicKey(), "P-384"))
	}
}

func (k jweKeys) token(t *testing.T, how jweOf) string {
	t.Helper()
	alg, enc := cmp.Or(how.Alg, "RSA-OAEP-256"), cmp.Or(how.Enc, "A256GCM")
	keyLength := 32
	if enc == "A128GCM" {
		keyLength = 16
	}
	keyLength = cmp.Or(how.KeyLength, keyLength)
	ephemeral, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	header := map[string]any{"alg": alg, "enc": enc}
	if !strings.HasPrefix(alg, "RSA") {
		members := pointMembers(ephemeral.PublicKey(), "P-256")
		if how.EPK != nil {
			how.EPK(members, ephemeral)
		}
		header["epk"] = members
	}
	maps.Copy(header, how.Header)
	delete(header, how.Without)
	var document any = header
	if how.List {
		document = []any{}
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if how.Raw != nil {
		raw = how.Raw(raw)
	}
	head := encoded(raw)
	key := random(t, keyLength)
	var wrapped []byte
	switch {
	case alg == "RSA1_5":
		wrapped = pkcs1v15(t, &k.rsa.PublicKey, key)
	case strings.HasPrefix(alg, "RSA"):
		wrapped, err = rsa.EncryptOAEP(sha256.New(), rand.Reader, &k.rsa.PublicKey, key, nil)
		if err != nil {
			t.Fatal(err)
		}
	default:
		recipient, err := k.ec.PublicKey.ECDH()
		if err != nil {
			t.Fatal(err)
		}
		shared, err := ephemeral.ECDH(recipient)
		if err != nil {
			t.Fatal(err)
		}
		wraps := strings.HasSuffix(alg, "KW")
		algorithm, length := enc, keyLength
		if wraps {
			algorithm, length = alg, 32
		}
		derived := concatKDF(shared, algorithm, how.APU, how.APV, length)
		if wraps {
			wrapped = keyWrap(t, derived, key)
		} else {
			key = derived
		}
	}
	if how.WrappedKey != nil {
		how.WrappedKey(wrapped)
	}
	encryption := key
	if enc == "A128CBC-HS256" {
		encryption = key[16:]
	}
	block, err := aes.NewCipher(encryption)
	if err != nil {
		t.Fatal(err)
	}
	var iv, sealed, tag []byte
	if enc == "A128CBC-HS256" {
		iv = random(t, 16)
		sealed = append([]byte("hello"), bytes.Repeat([]byte{11}, 11)...)
		cipher.NewCBCEncrypter(block, iv).CryptBlocks(sealed, sealed)
		mac := hmac.New(sha256.New, key[:16])
		mac.Write(slices.Concat([]byte(head), iv, sealed, binary.BigEndian.AppendUint64(nil, uint64(len(head))*8)))
		tag = mac.Sum(nil)[:16]
	} else {
		iv = random(t, cmp.Or(how.IVLength, 12))
		var gcm cipher.AEAD
		if how.TagLength != 0 {
			gcm, err = cipher.NewGCMWithTagSize(block, how.TagLength)
		} else {
			gcm, err = cipher.NewGCMWithNonceSize(block, len(iv))
		}
		if err != nil {
			t.Fatal(err)
		}
		out := gcm.Seal(nil, iv, []byte(cmp.Or(how.Plaintext, "hello")), []byte(head))
		sealed, tag = out[:len(out)-gcm.Overhead()], out[len(out)-gcm.Overhead():]
	}
	return strings.Join([]string{head, encoded(wrapped), encoded(iv), encoded(sealed), encoded(tag)}, ".")
}

func pkcs1v15(t *testing.T, key *rsa.PublicKey, message []byte) []byte {
	t.Helper()
	block := make([]byte, key.Size())
	block[1] = 2
	padding := block[2 : len(block)-len(message)-1]
	for i, b := range random(t, len(padding)) {
		padding[i] = max(b, 1)
	}
	copy(block[len(block)-len(message):], message)
	out := new(big.Int).Exp(new(big.Int).SetBytes(block), big.NewInt(int64(key.E)), key.N)
	return out.FillBytes(make([]byte, key.Size()))
}

func concatKDF(shared []byte, algorithm, apu, apv string, length int) []byte {
	input := binary.BigEndian.AppendUint32(nil, 1)
	input = append(input, shared...)
	for _, part := range []string{algorithm, apu, apv} {
		input = binary.BigEndian.AppendUint32(input, uint32(len(part)))
		input = append(input, part...)
	}
	input = binary.BigEndian.AppendUint32(input, uint32(length*8))
	sum := sha256.Sum256(input)
	return sum[:length]
}

func keyWrap(t *testing.T, wrapping, key []byte) []byte {
	t.Helper()
	block, err := aes.NewCipher(wrapping)
	if err != nil {
		t.Fatal(err)
	}
	a := bytes.Repeat([]byte{0xa6}, 8)
	r := slices.Clone(key)
	blocks := len(key) / 8
	buffer := make([]byte, aes.BlockSize)
	for j := range 6 {
		for i := range blocks {
			copy(buffer, a)
			copy(buffer[8:], r[i*8:])
			block.Encrypt(buffer, buffer)
			binary.BigEndian.PutUint64(a, binary.BigEndian.Uint64(buffer)^uint64(blocks*j+i+1))
			copy(r[i*8:], buffer[8:])
		}
	}
	return append(a, r...)
}

func changed(token string) string {
	return token[:len(token)-4] + "AAAA"
}

func brokenLine(token string) string {
	parts := strings.Split(token, ".")
	parts[3] = parts[3][:4] + "\n" + parts[3][4:]
	return strings.Join(parts, ".")
}

func unusedBitsSet(token string) string {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	next := strings.IndexByte(alphabet, token[len(token)-1]) + 1
	return token[:len(token)-1] + alphabet[next:next+1]
}

func TestJWEVectors(t *testing.T) {
	t.Parallel()
	keys := newJWEKeys(t)
	decrypter, err := jose.NewPEMDecrypter(pemOf(t, keys.rsa))
	if err != nil {
		t.Fatal(err)
	}
	ec, err := jose.NewPEMDecrypter(pemOf(t, keys.ec))
	if err != nil {
		t.Fatal(err)
	}
	type jweCase struct {
		Name, Token, Key string
		Plaintext        *string
	}
	for _, c := range []jweCase{
		{
			Name:      "RSA-OAEP-256 with A256GCM",
			Token:     keys.token(t, jweOf{}),
			Plaintext: new("hello"),
		},
		{
			Name: "header that is not UTF-8",
			Token: keys.token(t, jweOf{Raw: func(raw []byte) []byte {
				return append(raw[:len(raw)-1], []byte(",\"x\":\"\xff\"}")...)
			}}),
		},
		{
			Name:  "plaintext that is not UTF-8",
			Token: keys.token(t, jweOf{Plaintext: "\xff"}),
		},
		{
			Name: "epk with a member of a symmetric key",
			Key:  "ec",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", EPK: func(epk map[string]any, _ *ecdh.PrivateKey) {
				epk["k"] = "AA"
			}}),
			Plaintext: new("hello"),
		},
		{
			Name:  "RSA-OAEP-256 with A128CBC-HS256",
			Token: keys.token(t, jweOf{Enc: "A128CBC-HS256"}),
		},
		{
			Name:  "changed",
			Token: changed(keys.token(t, jweOf{})),
		},
		{
			Name:  "RSA1_5",
			Token: keys.token(t, jweOf{Alg: "RSA1_5"}),
		},
		{
			Name:  "not encrypted",
			Token: "a.b.c",
		},
		{
			Name:      "ECDH-ES+A256KW with A256GCM",
			Key:       "ec",
			Token:     keys.token(t, jweOf{Alg: "ECDH-ES+A256KW"}),
			Plaintext: new("hello"),
		},
		{
			Name:  "ECDH-ES without key wrap",
			Key:   "ec",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES"}),
		},
		{
			Name:  "ECDH-ES+A256KW with A128GCM",
			Key:   "ec",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", Enc: "A128GCM"}),
		},
		{
			Name:      "apu and apv",
			Token:     keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", APU: "sender", APV: "receiver", Header: map[string]any{"apu": encoded([]byte("sender")), "apv": encoded([]byte("receiver"))}}),
			Key:       "ec",
			Plaintext: new("hello"),
		},
		{
			Name:      "white space around the token",
			Token:     "\n " + keys.token(t, jweOf{}) + " \r\n",
			Plaintext: new("hello"),
		},
		{
			Name:  "crit that is null",
			Token: keys.token(t, jweOf{Header: map[string]any{"crit": nil}}),
		},
		{
			Name:  "crit that names a header",
			Token: keys.token(t, jweOf{Header: map[string]any{"crit": []string{"x"}, "x": 1}}),
		},
		{
			Name:  "zip",
			Token: keys.token(t, jweOf{Header: map[string]any{"zip": "DEF"}}),
		},
		{
			Name:  "zip that is null",
			Token: keys.token(t, jweOf{Header: map[string]any{"zip": nil}}),
		},
		{
			Name:  "tag of 12 bytes",
			Token: keys.token(t, jweOf{TagLength: 12}),
		},
		{
			Name:  "initial value of 16 bytes",
			Token: keys.token(t, jweOf{IVLength: 16}),
		},
		{
			Name:  "content key of 16 bytes",
			Token: keys.token(t, jweOf{KeyLength: 16}),
		},
		{
			Name:  "alg in lower case",
			Token: keys.token(t, jweOf{Header: map[string]any{"alg": "rsa-oaep-256"}}),
		},
		{
			Name:  "enc in upper case",
			Token: keys.token(t, jweOf{Without: "enc", Header: map[string]any{"ENC": "A256GCM"}}),
		},
		{
			Name:  "four parts",
			Token: strings.Join(strings.Split(keys.token(t, jweOf{}), ".")[:4], "."),
		},
		{
			Name:  "six parts",
			Token: keys.token(t, jweOf{}) + ".AAAA",
		},
		{
			Name:  "header that is a list",
			Token: keys.token(t, jweOf{List: true}),
		},
		{
			Name:  "padding",
			Token: keys.token(t, jweOf{}) + "==",
		},
		{
			Name:  "line break in a part",
			Token: brokenLine(keys.token(t, jweOf{})),
		},
		{
			Name:  "unused bits set",
			Token: unusedBitsSet(keys.token(t, jweOf{})),
		},
		{
			Name:  "RSA algorithm for an EC key",
			Token: keys.token(t, jweOf{}),
			Key:   "ec",
		},
		{
			Name:  "EC algorithm for an RSA key",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW"}),
		},
		{
			Name:  "epk that is missing",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", Without: "epk"}),
			Key:   "ec",
		},
		{
			Name:  "epk of another key type",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", EPK: func(m map[string]any, _ *ecdh.PrivateKey) { m["kty"] = "RSA" }}),
			Key:   "ec",
		},
		{
			Name:  "epk that names another curve",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", EPK: func(m map[string]any, _ *ecdh.PrivateKey) { m["crv"] = "P-384" }}),
			Key:   "ec",
		},
		{
			Name:  "epk on P-384",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", EPK: p384Members(t)}),
			Key:   "ec",
		},
		{
			Name:  "epk with a private member",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", EPK: func(m map[string]any, ephemeral *ecdh.PrivateKey) { m["d"] = encoded(ephemeral.Bytes()) }}),
			Key:   "ec",
		},
		{
			Name:  "epk with a coordinate that is a list",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", EPK: func(m map[string]any, _ *ecdh.PrivateKey) { m["x"] = []any{m["x"]} }}),
			Key:   "ec",
		},
		{
			Name:  "epk that is not on the curve",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", EPK: func(m map[string]any, _ *ecdh.PrivateKey) { m["y"] = encoded(bytes.Repeat([]byte{1}, 32)) }}),
			Key:   "ec",
		},
		{
			Name:  "wrapped key changed",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", WrappedKey: func(b []byte) { b[0] ^= 1 }}),
			Key:   "ec",
		},
		{
			Name:  "apu that is a number",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", Header: map[string]any{"apu": 1}}),
			Key:   "ec",
		},
		{
			Name:  "apu that is not base64url",
			Token: keys.token(t, jweOf{Alg: "ECDH-ES+A256KW", Header: map[string]any{"apu": "!"}}),
			Key:   "ec",
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			opener := decrypter
			if c.Key == "ec" {
				opener = ec
			}
			plain, err := opener.Decrypt(t.Context(), []byte(c.Token))
			if c.Plaintext == nil && err == nil || c.Plaintext != nil && (err != nil || string(plain) != *c.Plaintext) {
				t.Error(c.Name, err)
			}
		})
	}
}

func TestRefusedKeys(t *testing.T) {
	type refusedKey struct {
		Name string
		JWK  map[string]any
	}
	private := ecKey(t)
	point, err := private.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	scalar, err := private.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	modulus, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	x, y := point[1:33], point[33:]
	n := encoded(modulus.N.Bytes())
	for _, c := range []refusedKey{
		{
			Name: "private member",
			JWK:  map[string]any{"kty": "EC", "crv": "P-256", "x": encoded(x), "y": encoded(y), "d": encoded(scalar)},
		},
		{
			Name: "coordinates of the wrong length",
			JWK:  map[string]any{"kty": "EC", "crv": "P-256", "x": encoded(x[:31]), "y": encoded(point[32:])},
		},
		{
			Name: "padded coordinate",
			JWK:  map[string]any{"kty": "EC", "crv": "P-256", "x": encoded(x) + "=", "y": encoded(y)},
		},
		{
			Name: "RSA exponent of one",
			JWK:  map[string]any{"kty": "RSA", "n": n, "e": "AQ"},
		},
		{
			Name: "RSA exponent that is even",
			JWK:  map[string]any{"kty": "RSA", "n": n, "e": "BA"},
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			if _, ok := jwk.Parse(c.JWK); ok {
				t.Fatal("the key was read")
			}
		})
	}
}

func TestASEC1ECKeyIsRefused(t *testing.T) {
	t.Parallel()
	der, err := x509.MarshalECPrivateKey(ecKey(t))
	if err != nil {
		t.Fatal(err)
	}
	data := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
	if _, err := jose.NewPEMSigner(data, jose.ES256, "k"); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("signer", err)
	}
	if _, err := jose.NewPEMDecrypter(data); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error("decrypter", err)
	}
}

func TestAnEmptyUserIDIsTheSubjectOfAKeyFile(t *testing.T) {
	t.Parallel()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := json.Marshal(map[string]string{"keyId": "7", "userId": "", "clientId": "app", "key": string(pemOf(t, key))})
	signer, err := jose.NewKeyFileSigner(file)
	if err != nil || signer.Subject() != "" {
		t.Fatal(err)
	}
}

func TestSignKeepsTheAlgorithmAndKeyOfTheSigner(t *testing.T) {
	t.Parallel()
	signer, _ := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
	token, err := jose.Sign(t.Context(), signer, map[string]any{"alg": "none", "kid": "other"}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := jose.Parse(token)
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Header.String("alg") != jose.ES256 || parsed.Header.String("kid") != "k1" || parsed.Header.String("typ") != "JWT" {
		t.Fatal(parsed.Header)
	}
}

type named string

func (n named) Name() string { return string(n) }

func (named) Verify(jose.ZitadelPublicKey, []byte, []byte) error { return nil }

func TestCustomAlgorithmsNamedNoneOrHSAreRefused(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"none", "HS256"} {
		head := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"` + name + `"}`))
		parsed, err := jose.Parse(head + ".e30.")
		if err != nil {
			t.Fatal(err)
		}
		if err := parsed.Verify(jose.ZitadelPublicKey{}, []jose.ZitadelAlgorithm{named(name)}); !errors.Is(err, failure.CodeTokenInvalid) {
			t.Error(name, err)
		}
	}
}

func TestClaimsKeepTheFractionOfATime(t *testing.T) {
	t.Parallel()
	claims := jose.ZitadelClaims{"exp": 2000.0, "nbf": 1060.5}
	if err := claims.CheckTime(time.Unix(1000, 0), time.Minute); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
}
