// Package certstest writes throwaway certificates for tests.
package certstest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Write writes a self-signed certificate for localhost and 127.0.0.1, valid
// now, named commonName, into dir as tls.crt and tls.key, and returns their
// paths. It serves both as a server and as a client certificate.
func Write(t *testing.T, dir, commonName string) (certFile, keyFile string) {
	t.Helper()
	return write(t, dir, commonName, time.Now().Add(-time.Hour), time.Now().Add(time.Hour))
}

// WriteExpired is Write for a certificate that expired an hour ago.
func WriteExpired(t *testing.T, dir, commonName string) (certFile, keyFile string) {
	t.Helper()
	return write(t, dir, commonName, time.Now().Add(-2*time.Hour), time.Now().Add(-time.Hour))
}

// WriteNotYetValid is Write for a certificate that becomes valid in an hour,
// as one does when the issuer's clock is ahead of this one's.
func WriteNotYetValid(t *testing.T, dir, commonName string) (certFile, keyFile string) {
	t.Helper()
	return write(t, dir, commonName, time.Now().Add(time.Hour), time.Now().Add(2*time.Hour))
}

func write(t *testing.T, dir, commonName string, notBefore, notAfter time.Time) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: commonName},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:    notBefore,
		NotAfter:     notAfter,
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	certFile := filepath.Join(dir, "tls.crt")
	keyFile := filepath.Join(dir, "tls.key")
	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))
	return certFile, keyFile
}
