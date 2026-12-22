package certs_test

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/certs"
	"github.com/zitadel/nextgen/internal/certs/certstest"
)

// commonName is the name on the certificate the reloader serves now.
func commonName(t *testing.T, r *certs.Reloader) string {
	t.Helper()
	cert, err := r.GetCertificate(&tls.ClientHelloInfo{})
	require.NoError(t, err)
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	require.NoError(t, err)
	return leaf.Subject.CommonName
}

// replace puts the pair written in a new directory over certFile and keyFile,
// each stamped at when.
func replace(t *testing.T, certFile, keyFile, name string, when time.Time) {
	t.Helper()
	newCert, newKey := certstest.Write(t, t.TempDir(), name)
	for from, to := range map[string]string{newCert: certFile, newKey: keyFile} {
		content, err := os.ReadFile(from)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(to, content, 0o600))
		require.NoError(t, os.Chtimes(to, when, when))
	}
}

func TestReloaderServesARenewedCertificate(t *testing.T) {
	t.Parallel()
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	r, err := certs.NewReloader(certFile, keyFile)
	require.NoError(t, err)
	assert.Equal(t, "first", commonName(t, r))

	replace(t, certFile, keyFile, "second", time.Now().Add(time.Minute))

	assert.Equal(t, "second", commonName(t, r))
}

func TestReloaderFollowsASymlinkSwap(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// A Kubernetes Secret volume: the files are links into `..data`, a link to
	// a directory that is replaced as a whole.
	first, second := filepath.Join(dir, "v1"), filepath.Join(dir, "v2")
	require.NoError(t, os.Mkdir(first, 0o700))
	require.NoError(t, os.Mkdir(second, 0o700))
	certstest.Write(t, first, "first")
	certstest.Write(t, second, "second")
	later := time.Now().Add(time.Minute)
	for _, name := range []string{"tls.crt", "tls.key"} {
		require.NoError(t, os.Chtimes(filepath.Join(second, name), later, later))
	}
	data := filepath.Join(dir, "..data")
	require.NoError(t, os.Symlink("v1", data))
	require.NoError(t, os.Symlink(filepath.Join("..data", "tls.crt"), filepath.Join(dir, "tls.crt")))
	require.NoError(t, os.Symlink(filepath.Join("..data", "tls.key"), filepath.Join(dir, "tls.key")))
	r, err := certs.NewReloader(filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"))
	require.NoError(t, err)
	require.Equal(t, "first", commonName(t, r))

	require.NoError(t, os.Remove(data))
	require.NoError(t, os.Symlink("v2", data))

	assert.Equal(t, "second", commonName(t, r))
}

func TestReloaderSeesAReplacementThatKeepsItsTime(t *testing.T) {
	t.Parallel()
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	r, err := certs.NewReloader(certFile, keyFile)
	require.NoError(t, err)
	info, err := os.Stat(certFile)
	require.NoError(t, err)
	keyInfo, err := os.Stat(keyFile)
	require.NoError(t, err)

	// The size changes too, as a renewal's does, but each file keeps its time.
	replace(t, certFile, keyFile, "a much longer name than the first one had", info.ModTime())
	require.NoError(t, os.Chtimes(keyFile, keyInfo.ModTime(), keyInfo.ModTime()))
	infoAfter, err := os.Stat(certFile)
	require.NoError(t, err)
	require.True(t, info.ModTime().Equal(infoAfter.ModTime()))

	assert.Equal(t, "a much longer name than the first one had", commonName(t, r))
}

func TestReloaderKeepsTheLastGoodCertificate(t *testing.T) {
	t.Parallel()
	for name, bad := range map[string]func(t *testing.T, certFile, keyFile string){
		"a file that is not a certificate": func(t *testing.T, certFile, _ string) {
			require.NoError(t, os.WriteFile(certFile, []byte("not a certificate"), 0o600))
		},
		"a certificate that has expired": func(t *testing.T, certFile, keyFile string) {
			expiredCert, expiredKey := certstest.WriteExpired(t, t.TempDir(), "expired")
			for from, to := range map[string]string{expiredCert: certFile, expiredKey: keyFile} {
				content, err := os.ReadFile(from)
				require.NoError(t, err)
				require.NoError(t, os.WriteFile(to, content, 0o600))
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
			r, err := certs.NewReloader(certFile, keyFile)
			require.NoError(t, err)

			bad(t, certFile, keyFile)
			future := time.Now().Add(time.Minute)
			require.NoError(t, os.Chtimes(certFile, future, future))

			assert.Equal(t, "first", commonName(t, r))
		})
	}
}

func TestNewReloaderRefusesWhatCannotBeServed(t *testing.T) {
	t.Parallel()
	expiredCert, expiredKey := certstest.WriteExpired(t, t.TempDir(), "expired")
	for name, files := range map[string][2]string{
		"missing files":       {"/nonexistent/tls.crt", "/nonexistent/tls.key"},
		"an expired pair":     {expiredCert, expiredKey},
		"a certificate alone": {expiredCert, "/nonexistent/tls.key"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := certs.NewReloader(files[0], files[1])
			assert.Error(t, err)
		})
	}
}

func TestReloaderTriesABadPairOncePerChange(t *testing.T) {
	t.Parallel()
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	r, err := certs.NewReloader(certFile, keyFile)
	require.NoError(t, err)

	// The renewed certificate arrives with the wrong key, so the load fails.
	// Its bad stand-in has the renewed certificate's size, and both are stamped
	// at the same time.
	secondCert, secondKey := certstest.Write(t, t.TempDir(), "second")
	second, err := os.ReadFile(secondCert)
	require.NoError(t, err)
	secondKeyPEM, err := os.ReadFile(secondKey)
	require.NoError(t, err)
	at := time.Now().Add(time.Minute)
	require.NoError(t, os.WriteFile(certFile, make([]byte, len(second)), 0o600))
	require.NoError(t, os.Chtimes(certFile, at, at))
	require.NoError(t, os.WriteFile(keyFile, secondKeyPEM, 0o600))
	require.NoError(t, os.Chtimes(keyFile, at, at))
	require.Equal(t, "first", commonName(t, r))

	// The renewed certificate now replaces the stand-in without changing its
	// size or time. The pair was tried at those stamps, so it is not tried again
	// until a file changes.
	require.NoError(t, os.WriteFile(certFile, second, 0o600))
	require.NoError(t, os.Chtimes(certFile, at, at))
	assert.Equal(t, "first", commonName(t, r))
}

func TestReloaderServesACertificateThatIsNotValidYet(t *testing.T) {
	t.Parallel()
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	r, err := certs.NewReloader(certFile, keyFile)
	require.NoError(t, err)

	// An issuer whose clock is ahead gives a start date still to come. Refusing
	// it would not be retried, as the files do not change when the time passes.
	soonCert, soonKey := certstest.WriteNotYetValid(t, t.TempDir(), "soon")
	for from, to := range map[string]string{soonCert: certFile, soonKey: keyFile} {
		content, err := os.ReadFile(from)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(to, content, 0o600))
		later := time.Now().Add(time.Minute)
		require.NoError(t, os.Chtimes(to, later, later))
	}

	assert.Equal(t, "soon", commonName(t, r))
}

func TestReloaderLoadsAPairWrittenDuringAFailedLoad(t *testing.T) {
	t.Parallel()
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	r, err := certs.NewReloader(certFile, keyFile)
	require.NoError(t, err)

	// The certificate is renewed but the key is not yet, so the load fails.
	renewedCert, renewedKey := certstest.Write(t, t.TempDir(), "second")
	renewed, err := os.ReadFile(renewedCert)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(certFile, renewed, 0o600))
	require.NoError(t, os.Chtimes(certFile, time.Now().Add(time.Minute), time.Now().Add(time.Minute)))
	require.Equal(t, "first", commonName(t, r))

	// The key lands afterwards and is picked up.
	renewedKeyPEM, err := os.ReadFile(renewedKey)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(keyFile, renewedKeyPEM, 0o600))
	later := time.Now().Add(2 * time.Minute)
	require.NoError(t, os.Chtimes(keyFile, later, later))

	assert.Equal(t, "second", commonName(t, r))
}

func TestReloaderServesAClientCertificateToo(t *testing.T) {
	t.Parallel()
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	r, err := certs.NewReloader(certFile, keyFile)
	require.NoError(t, err)
	replace(t, certFile, keyFile, "second", time.Now().Add(time.Minute))

	cert, err := r.GetClientCertificate(&tls.CertificateRequestInfo{})
	require.NoError(t, err)
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	require.NoError(t, err)
	assert.Equal(t, "second", leaf.Subject.CommonName)
}

func TestReloaderIsSafeForConcurrentHandshakes(t *testing.T) {
	t.Parallel()
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	r, err := certs.NewReloader(certFile, keyFile)
	require.NoError(t, err)
	replace(t, certFile, keyFile, "second", time.Now().Add(time.Minute))

	var wg sync.WaitGroup
	served := make([]*tls.Certificate, 16)
	errs := make([]error, len(served))
	for i := range served {
		wg.Go(func() {
			served[i], errs[i] = r.GetCertificate(&tls.ClientHelloInfo{})
		})
	}
	wg.Wait()

	for i := range served {
		require.NoError(t, errs[i])
		leaf, err := x509.ParseCertificate(served[i].Certificate[0])
		require.NoError(t, err)
		assert.Equal(t, "second", leaf.Subject.CommonName)
	}
}

// logged captures what the process logs until the test ends. It swaps the
// default logger, so a test that uses it must not run in parallel: the
// parallel tests wait until the serial ones are done.
func logged(t *testing.T) *bytes.Buffer {
	t.Helper()
	var out bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&out, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &out
}

func TestReloaderSaysOnceThatTheFilesCannotBeRead(t *testing.T) {
	out := logged(t)
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	r, err := certs.NewReloader(certFile, keyFile)
	require.NoError(t, err)

	require.NoError(t, os.Remove(certFile))
	require.NoError(t, os.Remove(keyFile))
	for range 3 {
		assert.Equal(t, "first", commonName(t, r))
	}
	assert.Equal(t, 1, strings.Count(out.String(), "certificate files cannot be read"))

	replace(t, certFile, keyFile, "second", time.Now().Add(time.Minute))
	assert.Equal(t, "second", commonName(t, r))
	require.NoError(t, os.Remove(certFile))
	assert.Equal(t, "second", commonName(t, r))
	assert.Equal(t, 2, strings.Count(out.String(), "certificate files cannot be read"))
}

func TestReloaderSaysThatAPairWasNotReloaded(t *testing.T) {
	out := logged(t)
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	r, err := certs.NewReloader(certFile, keyFile)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(certFile, []byte("not a certificate"), 0o600))
	future := time.Now().Add(time.Minute)
	require.NoError(t, os.Chtimes(certFile, future, future))
	assert.Equal(t, "first", commonName(t, r))
	assert.Equal(t, "first", commonName(t, r))

	assert.Equal(t, 1, strings.Count(out.String(), "certificate not reloaded"))
}
