package webhook

import (
	"crypto/tls"
	"fmt"
	"os"
	"sync"
	"time"
)

// CertReloader loads a TLS certificate/key pair from disk and transparently
// reloads it when either file's modification time changes.
type CertReloader struct {
	certPath string
	keyPath  string

	mu          sync.RWMutex
	cert        *tls.Certificate
	certModTime time.Time
	keyModTime  time.Time
}

// NewCertReloader creates a CertReloader and performs an initial load so
// misconfigured paths or invalid keypairs fail fast at startup.
func NewCertReloader(certPath, keyPath string) (*CertReloader, error) {
	r := &CertReloader{
		certPath: certPath,
		keyPath:  keyPath,
	}
	if err := r.reload(); err != nil {
		return nil, err
	}

	return r, nil
}

// GetCertificate implements tls.Config.GetCertificate. It returns the cached
// certificate, reloading from disk if either file was updated.
func (r *CertReloader) GetCertificate(_ *tls.ClientHelloInfo) (*tls.Certificate, error) {
	certStat, err := os.Stat(r.certPath)
	if err != nil {
		return nil, fmt.Errorf("stat TLS cert %q: %w", r.certPath, err)
	}

	keyStat, err := os.Stat(r.keyPath)
	if err != nil {
		return nil, fmt.Errorf("stat TLS key %q: %w", r.keyPath, err)
	}

	r.mu.RLock()
	unchanged := r.cert != nil &&
		certStat.ModTime().Equal(r.certModTime) &&
		keyStat.ModTime().Equal(r.keyModTime)
	cached := r.cert
	r.mu.RUnlock()

	if unchanged {
		return cached, nil
	}

	if err := r.reload(); err != nil {
		return nil, err
	}

	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.cert, nil
}

// Ready reports whether a valid TLS certificate is currently loaded.
func (r *CertReloader) Ready() bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.cert != nil
}

// reload reads and parses the certificate and private key from disk and
// atomically updates the cached pair and file modification timestamps.
func (r *CertReloader) reload() error {
	certStat, err := os.Stat(r.certPath)
	if err != nil {
		return fmt.Errorf("stat TLS cert %q: %w", r.certPath, err)
	}

	keyStat, err := os.Stat(r.keyPath)
	if err != nil {
		return fmt.Errorf("stat TLS key %q: %w", r.keyPath, err)
	}

	pair, err := tls.LoadX509KeyPair(r.certPath, r.keyPath)
	if err != nil {
		return fmt.Errorf("load TLS key pair: %w", err)
	}

	r.mu.Lock()
	r.cert = &pair
	r.certModTime = certStat.ModTime()
	r.keyModTime = keyStat.ModTime()
	r.mu.Unlock()

	return nil
}
