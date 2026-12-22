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

// pair is a certificate and key on disk with a Reloader serving them. The
// tests change the files and then ask the reloader what it serves.
type pair struct {
	t                 *testing.T
	certFile, keyFile string
	reloader          *certs.Reloader
}

// newPair writes a certificate named name and starts a reloader on it.
func newPair(t *testing.T, name string) *pair {
	t.Helper()
	certFile, keyFile := certstest.Write(t, t.TempDir(), name)
	reloader, err := certs.NewReloader(certFile, keyFile)
	require.NoError(t, err)
	return &pair{t: t, certFile: certFile, keyFile: keyFile, reloader: reloader}
}

// served is the name on the certificate the reloader serves now.
func (p *pair) served() string {
	p.t.Helper()
	cert, err := p.reloader.GetCertificate(&tls.ClientHelloInfo{})
	require.NoError(p.t, err)
	return commonName(p.t, cert)
}

// commonName is the name on a served certificate.
func commonName(t *testing.T, cert *tls.Certificate) string {
	t.Helper()
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	require.NoError(t, err)
	return leaf.Subject.CommonName
}

// overwrite puts content in a file and stamps it at when. The reloader decides
// that a file changed by its size and time, so the tests set the time
// themselves instead of relying on the clock of the file system.
func overwrite(t *testing.T, file string, content []byte, when time.Time) {
	t.Helper()
	require.NoError(t, os.WriteFile(file, content, 0o600))
	require.NoError(t, os.Chtimes(file, when, when))
}

// renew replaces both files with a new pair named name, stamped at when.
func (p *pair) renew(name string, when time.Time) {
	p.t.Helper()
	newCert, newKey := certstest.Write(p.t, p.t.TempDir(), name)
	p.replaceWith(newCert, newKey, when)
}

// replaceWith copies a written pair over both files, stamped at when.
func (p *pair) replaceWith(certFile, keyFile string, when time.Time) {
	p.t.Helper()
	for from, to := range map[string]string{certFile: p.certFile, keyFile: p.keyFile} {
		content, err := os.ReadFile(from)
		require.NoError(p.t, err)
		overwrite(p.t, to, content, when)
	}
}

// soon is a time after anything the tests wrote, so a file stamped with it
// always counts as changed.
func soon() time.Time {
	return time.Now().Add(time.Minute)
}

func TestReloaderServesARenewedCertificate(t *testing.T) {
	t.Parallel()
	p := newPair(t, "first")
	require.Equal(t, "first", p.served())

	p.renew("second", soon())

	assert.Equal(t, "second", p.served())
}

func TestReloaderFollowsASymlinkSwap(t *testing.T) {
	t.Parallel()
	// A Kubernetes Secret volume: the files are links into `..data`, which is
	// a link to a directory that the kubelet replaces as a whole.
	dir := t.TempDir()
	first, second := filepath.Join(dir, "v1"), filepath.Join(dir, "v2")
	require.NoError(t, os.Mkdir(first, 0o700))
	require.NoError(t, os.Mkdir(second, 0o700))
	certstest.Write(t, first, "first")
	certstest.Write(t, second, "second")
	// Stamp the new directory later, so the test does not depend on the clock
	// of the file system telling two writes apart.
	for _, name := range []string{"tls.crt", "tls.key"} {
		require.NoError(t, os.Chtimes(filepath.Join(second, name), soon(), soon()))
	}
	data := filepath.Join(dir, "..data")
	require.NoError(t, os.Symlink("v1", data))
	require.NoError(t, os.Symlink(filepath.Join("..data", "tls.crt"), filepath.Join(dir, "tls.crt")))
	require.NoError(t, os.Symlink(filepath.Join("..data", "tls.key"), filepath.Join(dir, "tls.key")))
	reloader, err := certs.NewReloader(filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"))
	require.NoError(t, err)

	// Swap the directory the link points to, as the kubelet does.
	require.NoError(t, os.Remove(data))
	require.NoError(t, os.Symlink("v2", data))

	cert, err := reloader.GetCertificate(&tls.ClientHelloInfo{})
	require.NoError(t, err)
	assert.Equal(t, "second", commonName(t, cert))
}

func TestReloaderSeesAReplacementThatKeepsItsTime(t *testing.T) {
	t.Parallel()
	p := newPair(t, "first")
	certInfo, err := os.Stat(p.certFile)
	require.NoError(t, err)
	keyInfo, err := os.Stat(p.keyFile)
	require.NoError(t, err)

	// A renewal that is longer than the old certificate and gets its time back.
	// Each file keeps its own time, so only the certificate's size can tell.
	newCert, newKey := certstest.Write(t, t.TempDir(), "a much longer name than the first one had")
	p.replaceWith(newCert, newKey, certInfo.ModTime())
	require.NoError(t, os.Chtimes(p.keyFile, keyInfo.ModTime(), keyInfo.ModTime()))

	assert.Equal(t, "a much longer name than the first one had", p.served())
}

func TestReloaderKeepsTheLastGoodCertificate(t *testing.T) {
	t.Parallel()
	// What a bad renewal can look like. The reloader refuses each one and
	// keeps serving the certificate it has.
	expiredCert, expiredKey := certstest.WriteExpired(t, t.TempDir(), "expired")
	tests := map[string]func(t *testing.T, p *pair){
		"a file that is not a certificate": func(t *testing.T, p *pair) {
			overwrite(t, p.certFile, []byte("not a certificate"), soon())
		},
		"a certificate that has expired": func(t *testing.T, p *pair) {
			p.replaceWith(expiredCert, expiredKey, soon())
		},
	}
	for name, breakIt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := newPair(t, "first")

			breakIt(t, p)

			assert.Equal(t, "first", p.served())
		})
	}
}

func TestNewReloaderRefusesWhatCannotBeServed(t *testing.T) {
	t.Parallel()
	expiredCert, expiredKey := certstest.WriteExpired(t, t.TempDir(), "expired")
	tests := map[string][2]string{
		"missing files":       {"/nonexistent/tls.crt", "/nonexistent/tls.key"},
		"an expired pair":     {expiredCert, expiredKey},
		"a certificate alone": {expiredCert, "/nonexistent/tls.key"},
	}
	for name, files := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := certs.NewReloader(files[0], files[1])
			assert.Error(t, err)
		})
	}
}

func TestReloaderTriesABadPairOncePerChange(t *testing.T) {
	t.Parallel()
	p := newPair(t, "first")
	renewedCert, renewedKey := certstest.Write(t, t.TempDir(), "second")
	renewed, err := os.ReadFile(renewedCert)
	require.NoError(t, err)
	renewedKeyPEM, err := os.ReadFile(renewedKey)
	require.NoError(t, err)
	at := soon()

	// The renewal arrives with the wrong certificate: a stand-in of the right
	// size, so the load fails.
	overwrite(t, p.certFile, make([]byte, len(renewed)), at)
	overwrite(t, p.keyFile, renewedKeyPEM, at)
	require.Equal(t, "first", p.served())

	// The real certificate then lands with the same size and time. The pair was
	// already tried at those stamps, so it is not tried again until a file
	// changes. This is the rule that keeps a bad pair from being parsed on
	// every handshake.
	overwrite(t, p.certFile, renewed, at)
	assert.Equal(t, "first", p.served())
}

func TestReloaderServesACertificateThatIsNotValidYet(t *testing.T) {
	t.Parallel()
	p := newPair(t, "first")

	// An issuer whose clock is ahead gives a start date still to come. Refusing
	// it would not be retried, because the files do not change as time passes.
	soonCert, soonKey := certstest.WriteNotYetValid(t, t.TempDir(), "soon")
	p.replaceWith(soonCert, soonKey, soon())

	assert.Equal(t, "soon", p.served())
}

func TestReloaderLoadsAKeyThatLandsAfterAFailedLoad(t *testing.T) {
	t.Parallel()
	p := newPair(t, "first")
	renewedCert, renewedKey := certstest.Write(t, t.TempDir(), "second")
	renewed, err := os.ReadFile(renewedCert)
	require.NoError(t, err)
	renewedKeyPEM, err := os.ReadFile(renewedKey)
	require.NoError(t, err)

	// The certificate is renewed before the key is, so the load fails.
	overwrite(t, p.certFile, renewed, soon())
	require.Equal(t, "first", p.served())

	// The key lands afterwards and is picked up, because the failed load kept
	// the stamps it read at, so the key's change still counts.
	overwrite(t, p.keyFile, renewedKeyPEM, time.Now().Add(2*time.Minute))

	assert.Equal(t, "second", p.served())
}

func TestReloaderServesAClientCertificateToo(t *testing.T) {
	t.Parallel()
	p := newPair(t, "first")
	p.renew("second", soon())

	// A database connection asks for the certificate it presents the same way.
	cert, err := p.reloader.GetClientCertificate(&tls.CertificateRequestInfo{})
	require.NoError(t, err)

	assert.Equal(t, "second", commonName(t, cert))
}

func TestReloaderIsSafeForConcurrentHandshakes(t *testing.T) {
	t.Parallel()
	p := newPair(t, "first")
	p.renew("second", soon())

	// Sixteen handshakes meet the renewal at once. The workers only collect
	// what they got: asserting from another goroutine would not stop the test.
	var wg sync.WaitGroup
	served := make([]*tls.Certificate, 16)
	errs := make([]error, len(served))
	for i := range served {
		wg.Go(func() {
			served[i], errs[i] = p.reloader.GetCertificate(&tls.ClientHelloInfo{})
		})
	}
	wg.Wait()

	for i := range served {
		require.NoError(t, errs[i])
		assert.Equal(t, "second", commonName(t, served[i]))
	}
}

// logged captures what the process logs until the test ends. It swaps the
// default logger, so the tests that use it do not run in parallel: the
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
	p := newPair(t, "first")

	// The files vanish. The reloader keeps serving the last certificate and
	// says so once, not on every handshake.
	require.NoError(t, os.Remove(p.certFile))
	require.NoError(t, os.Remove(p.keyFile))
	for range 3 {
		assert.Equal(t, "first", p.served())
	}
	assert.Equal(t, 1, strings.Count(out.String(), "certificate files cannot be read"))

	// They come back and go again: that is worth a second line.
	p.renew("second", soon())
	require.Equal(t, "second", p.served())
	require.NoError(t, os.Remove(p.certFile))
	require.Equal(t, "second", p.served())
	assert.Equal(t, 2, strings.Count(out.String(), "certificate files cannot be read"))
}

func TestReloaderSaysThatAPairWasNotReloaded(t *testing.T) {
	out := logged(t)
	p := newPair(t, "first")

	// A bad file is tried once, so it is logged once, however many handshakes
	// follow.
	overwrite(t, p.certFile, []byte("not a certificate"), soon())
	require.Equal(t, "first", p.served())
	require.Equal(t, "first", p.served())

	assert.Equal(t, 1, strings.Count(out.String(), "certificate not reloaded"))
}
