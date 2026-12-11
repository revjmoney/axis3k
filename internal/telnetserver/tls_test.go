package telnetserver

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeTestCert writes a self-signed certificate for 127.0.0.1 named cn.
func writeTestCert(t *testing.T, certFile, keyFile, cn string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTelnetPortAnswersTLS(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	writeTestCert(t, certFile, keyFile, "first")
	rl, err := newCertReloader(certFile, keyFile)
	if err != nil {
		t.Fatal(err)
	}
	cfg := rl.config()
	file := filepath.Join(dir, "page.txt")
	if err := os.WriteFile(file, []byte("hello over tls"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Server{config: Config{
		HTTPFiles:      []HTTPFile{{Path: "/", File: file, ContentType: "text/plain"}},
		TLS:            cfg,
		SessionHandler: func(*TelnetSessionAdapter) {},
	}}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go s.handleConnection(c)
		}
	}()

	get := func() (string, string) {
		c, err := tls.Dial("tcp", l.Addr().String(), &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // self-signed test cert
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close() }()
		_, _ = c.Write([]byte("GET / HTTP/1.1\r\nHost: x\r\n\r\n"))
		_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
		b, _ := io.ReadAll(c)
		return string(b), c.ConnectionState().PeerCertificates[0].Subject.CommonName
	}
	body, cn := get()
	if !strings.HasPrefix(body, "HTTP/1.1 200 OK\r\n") || !strings.HasSuffix(body, "hello over tls") || cn != "first" {
		t.Fatalf("https GET = %q from %q", body, cn)
	}

	// A plain web request on the same port still works.
	if got := httpGet(t, l.Addr().String(), "GET / HTTP/1.1\r\nHost: x\r\n\r\n"); !strings.HasSuffix(got, "hello over tls") {
		t.Errorf("plain GET = %q", got)
	}

	// A renewed certificate is served once the recheck is due.
	time.Sleep(20 * time.Millisecond)
	writeTestCert(t, certFile, keyFile, "renewed")
	rl.mu.Lock()
	rl.checked = time.Time{}
	rl.mu.Unlock()
	if _, cn = get(); cn != "renewed" {
		t.Errorf("after renewal served %q", cn)
	}
}

func TestTLSFromFilesRejectsMissingCert(t *testing.T) {
	dir := t.TempDir()
	if _, err := TLSFromFiles(filepath.Join(dir, "no.pem"), filepath.Join(dir, "no.key")); err == nil {
		t.Error("missing certificate loaded")
	}
}
