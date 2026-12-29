package websource_test

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// selfSigned starts a server at 127.0.0.1 with a certificate of its own that nobody trusts, and returns it with the certificate's DER form.
func selfSigned(t *testing.T, serial int64) (*httptest.Server, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "127.0.0.1"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)}, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<!doctype html><title>secure</title><body>secure</body>`)
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, der
}

// TestWebViewTrustsOneCertificate loads a page with a certificate the platform refuses, once refused, once with another certificate accepted and once with its own, and then a page of the same host with a certificate nobody accepted.
func TestWebViewTrustsOneCertificate(t *testing.T) {
	switch nsgotest.Target() {
	case "macos", "ios", "ios_simulator", "linux", "windows":
	default:
		t.Skip("checks the web views that report a refused certificate")
	}
	server, certificate := selfSigned(t, 1)
	second, other := selfSigned(t, 2)
	app, page := startPage(t, core.WebSrc(server.URL+"/"))
	loaded := func(e webEvent) bool { return e.kind == "load" }
	wait := func() error {
		t.Helper()
		app.WaitUntil(30*time.Second, func() bool {
			page.mu.Lock()
			defer page.mu.Unlock()
			return page.lastErr != nil || slices.ContainsFunc(page.events, loaded)
		})
		page.mu.Lock()
		defer page.mu.Unlock()
		err := page.lastErr
		page.lastErr, page.errors, page.events = nil, nil, nil
		return err
	}
	refused := func(url string, want []byte) {
		t.Helper()
		err := wait()
		var web *core.WebError
		if !errors.As(err, &web) {
			t.Fatalf("%s loaded, err %v; want its certificate refused", url, err)
		}
		if !bytes.Equal(web.Certificate, want) {
			t.Fatalf("%s failed with %+v; want the %d bytes of its certificate, not %d", url, web, len(want), len(web.Certificate))
		}
	}
	refused(server.URL, certificate)
	app.Post(func() {
		page.ref.TrustCertificate("127.0.0.1", other)
		page.ref.Load(core.WebSrc(server.URL + "/other"))
	})
	refused(server.URL, certificate)
	app.Post(func() {
		page.ref.TrustCertificate("127.0.0.1", certificate)
		page.ref.Load(core.WebSrc(server.URL + "/own"))
	})
	if err := wait(); err != nil {
		t.Fatalf("the accepted certificate was refused: %v", err)
	}
	if nsgotest.Target() == "linux" {
		return // WebKitGTK's session accepts both by now
	}
	app.Post(func() { page.ref.Load(core.WebSrc(second.URL + "/")) })
	refused(second.URL, other)
}
