package qemulab

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  []byte
}

func newCA(t *testing.T, name string) testCA {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	return testCA{cert, key, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}
}

// issue returns a PEM certificate and key signed by ca.
func (ca testCA) issue(t *testing.T, cn string, usage x509.ExtKeyUsage) (certPEM, keyPEM []byte) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: cn},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage},
		IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	kb, _ := x509.MarshalECPrivateKey(key)
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})
}

func writeFile(t *testing.T, dir, name string, b []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// labdTLS starts a server shaped like labd with LABD_TLS_CLIENT_CA set:
// TLS 1.3, and a client certificate from clientCA is required.
func labdTLS(t *testing.T, serverCA, clientCA testCA, token string) *httptest.Server {
	t.Helper()
	certPEM, keyPEM := serverCA.issue(t, "lab", x509.ExtKeyUsageServerAuth)
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(clientCA.cert)
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+token {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	srv.TLS = &tls.Config{
		Certificates: []tls.Certificate{pair},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pool,
		MinVersion:   tls.VersionTLS13,
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestLabLink_MutualTLS(t *testing.T) {
	token := strings.Repeat("k", 40)
	serverCA, clientCA, otherCA := newCA(t, "lab-ca"), newCA(t, "control-plane-ca"), newCA(t, "attacker-ca")
	srv := labdTLS(t, serverCA, clientCA, token)
	url := srv.URL
	dir := t.TempDir()
	caFile := writeFile(t, dir, "lab-ca.pem", serverCA.pem)
	cert, key := clientCA.issue(t, "control-plane", x509.ExtKeyUsageClientAuth)
	certFile, keyFile := writeFile(t, dir, "client.pem", cert), writeFile(t, dir, "client-key.pem", key)
	ctx := context.Background()

	t.Run("the control plane's certificate is accepted", func(t *testing.T) {
		p, err := NewWithTLS(url, token, filepath.Join(dir, "a.key"), TLSFiles{CA: caFile, Cert: certFile, Key: keyFile}, quiet())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Health(ctx); err != nil {
			t.Fatalf("health over mTLS: %v", err)
		}
	})

	t.Run("no client certificate is refused", func(t *testing.T) {
		p, err := NewWithTLS(url, token, filepath.Join(dir, "b.key"), TLSFiles{CA: caFile}, quiet())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Health(ctx); err == nil {
			t.Fatal("labd accepted a client without a certificate")
		}
	})

	t.Run("a certificate from another CA is refused", func(t *testing.T) {
		c, k := otherCA.issue(t, "intruder", x509.ExtKeyUsageClientAuth)
		p, err := NewWithTLS(url, token, filepath.Join(dir, "c.key"),
			TLSFiles{CA: caFile, Cert: writeFile(t, dir, "x.pem", c), Key: writeFile(t, dir, "x-key.pem", k)}, quiet())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Health(ctx); err == nil {
			t.Fatal("labd accepted a certificate from an untrusted CA")
		}
	})

	t.Run("a lab with an untrusted server certificate is refused", func(t *testing.T) {
		p, err := NewWithTLS(url, token, filepath.Join(dir, "d.key"),
			TLSFiles{CA: writeFile(t, dir, "wrong-ca.pem", otherCA.pem), Cert: certFile, Key: keyFile}, quiet())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Health(ctx); err == nil {
			t.Fatal("the control plane trusted a lab it has no CA for")
		}
	})
}
