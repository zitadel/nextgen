package certs

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

// Reloader serves the certificate in a pair of files and swaps it when either
// file changes. A pair that fails to load, or has expired, leaves the last
// good certificate in service.
//
// Each handshake compares the files' stamps with the ones the certificate was
// read at, two stats that follow symlinks, so it sees the new target of a
// Kubernetes Secret volume's `..data` swap and works on network file systems
// that send no change events.
type Reloader struct {
	certFile string
	keyFile  string

	current atomic.Pointer[loaded]
	// reloading lets one handshake reload at a time.
	reloading sync.Mutex
	// unreadable is set while the files cannot be read, so that is logged once.
	unreadable atomic.Bool
}

// loaded is the certificate in service and the stamps of the files it was
// read from. It is never changed once published.
type loaded struct {
	cert  *tls.Certificate
	stamp stamp
}

// stamp identifies the content of the two files without reading it: a file
// that is replaced, rewritten or resized normally has another size or
// modification time. A rewrite of the same size within one timestamp tick of
// the file system goes unseen until the next change.
type stamp struct {
	certSize, keySize int64
	certTime, keyTime int64
}

// stampOf takes the stamps of the two files.
func stampOf(certInfo, keyInfo os.FileInfo) stamp {
	return stamp{
		certSize: certInfo.Size(),
		keySize:  keyInfo.Size(),
		certTime: certInfo.ModTime().UnixNano(),
		keyTime:  keyInfo.ModTime().UnixNano(),
	}
}

// NewReloader loads the pair once and fails when it cannot, so a wrong path or
// an expired certificate stops the start.
func NewReloader(certFile, keyFile string) (*Reloader, error) {
	r := &Reloader{certFile: certFile, keyFile: keyFile}
	if err := r.load(); err != nil {
		return nil, err
	}
	return r, nil
}

// GetCertificate is tls.Config.GetCertificate, for a listener.
func (r *Reloader) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	return r.certificate(), nil
}

// GetClientCertificate is tls.Config.GetClientCertificate, for a client that
// presents the certificate, such as a database connection. A connection that
// is already open keeps the certificate it opened with, so a pool should cap
// the life of its connections to take up a renewal.
func (r *Reloader) GetClientCertificate(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
	return r.certificate(), nil
}

// certificate is the certificate in service, reloaded first when a file
// changed.
func (r *Reloader) certificate() *tls.Certificate {
	if r.changed() {
		r.refresh()
	}
	return r.current.Load().cert
}

// changed reports whether a file differs from the one the certificate in
// service was read from.
func (r *Reloader) changed() bool {
	now, err := r.stat()
	if err != nil {
		// Files that cannot be read keep the certificate in service. Say so once
		// when they vanish, not on every handshake.
		if r.unreadable.CompareAndSwap(false, true) {
			slog.Warn("certificate files cannot be read, keeping the last good one",
				slog.String("cert_file", r.certFile), slog.String("key_file", r.keyFile), slog.Any("error", err))
		}
		return false
	}
	r.unreadable.Store(false)
	return now != r.current.Load().stamp
}

// refresh reloads the pair, once for all the handshakes that saw it change.
func (r *Reloader) refresh() {
	r.reloading.Lock()
	defer r.reloading.Unlock()
	if !r.changed() {
		return
	}
	if err := r.load(); err != nil {
		slog.Warn("certificate not reloaded, keeping the last good one",
			slog.String("cert_file", r.certFile), slog.String("key_file", r.keyFile), slog.Any("error", err))
	}
}

// stat takes the stamps of both files.
func (r *Reloader) stat() (stamp, error) {
	certInfo, err := os.Stat(r.certFile)
	if err != nil {
		return stamp{}, fmt.Errorf("read certificate file: %w", err)
	}
	keyInfo, err := os.Stat(r.keyFile)
	if err != nil {
		return stamp{}, fmt.Errorf("read key file: %w", err)
	}
	return stampOf(certInfo, keyInfo), nil
}

// load reads the pair and puts it in service. The stamps are taken before the
// read and kept even when the read fails, so a pair that does not load is tried
// again only after a file changes, and a write that lands during the read
// still counts as a change.
func (r *Reloader) load() error {
	taken, err := r.stat()
	if err != nil {
		return err
	}
	cert, err := tls.LoadX509KeyPair(r.certFile, r.keyFile)
	if err == nil {
		err = notExpired(&cert)
	}
	if err != nil {
		if previous := r.current.Load(); previous != nil {
			r.current.Store(&loaded{cert: previous.cert, stamp: taken})
		}
		return fmt.Errorf("load certificate and key: %w", err)
	}
	r.current.Store(&loaded{cert: &cert, stamp: taken})
	slog.Info("certificate loaded", slog.String("cert_file", r.certFile),
		slog.Time("not_after", cert.Leaf.NotAfter))
	return nil
}

// notExpired refuses a certificate that has expired, so a renewal that arrives
// unusable does not replace one that still works. It sets the leaf. A start
// date in the future is not refused: it depends on the clock, which a load
// does not retry, and a peer with the right time accepts the certificate once
// its time has come.
func notExpired(cert *tls.Certificate) error {
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return err
	}
	cert.Leaf = leaf
	if time.Now().After(leaf.NotAfter) {
		return errors.New("certificate expired " + leaf.NotAfter.UTC().Format(time.RFC3339))
	}
	return nil
}
