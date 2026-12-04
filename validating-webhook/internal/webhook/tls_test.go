package webhook

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestCertReloader(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	certPath := filepath.Join(dir, "tls.crt")
	keyPath := filepath.Join(dir, "tls.key")

	writeSelfSigned(t, certPath, keyPath, big.NewInt(1))

	reloader, err := NewCertReloader(certPath, keyPath)
	require.NoError(t, err)
	require.True(t, reloader.Ready())

	first, err := reloader.GetCertificate(nil)
	require.NoError(t, err)
	require.NotNil(t, first)
	firstParsed, err := x509.ParseCertificate(first.Certificate[0])
	require.NoError(t, err)
	require.Equal(t, int64(1), firstParsed.SerialNumber.Int64())

	// Rotate certificate and advance mtime so the reloader detects the change.
	writeSelfSigned(t, certPath, keyPath, big.NewInt(2))

	future := time.Now().Add(2 * time.Second)
	require.NoError(t, os.Chtimes(certPath, future, future))
	require.NoError(t, os.Chtimes(keyPath, future, future))

	second, err := reloader.GetCertificate(nil)
	require.NoError(t, err)
	require.NotNil(t, second)
	secondParsed, err := x509.ParseCertificate(second.Certificate[0])
	require.NoError(t, err)
	require.Equal(t, int64(2), secondParsed.SerialNumber.Int64())
}

func writeSelfSigned(t *testing.T, certPath, keyPath string, serial *big.Int) {
	t.Helper()

	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "validating-webhook.validating-webhook.svc"},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	require.NoError(t, err)

	keyDER, err := x509.MarshalECPrivateKey(priv)
	require.NoError(t, err)

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})

	require.NoError(t, os.WriteFile(certPath, certPEM, 0o600))
	require.NoError(t, os.WriteFile(keyPath, keyPEM, 0o600))
}
