// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckEndpoint(t *testing.T) {
	for endpoint, ok := range map[string]bool{
		"https://gen0sec.example.com":          true,
		"https://gen0sec.example.com/":         true,
		"https://gen0sec.example.com/gen0sec":  true,
		"http://localhost:8080":                true,
		"gen0sec.example.com":                  false,
		"localhost:8080":                       false,
		"htps://gen0sec.example.com":           false,
		"https://":                             false,
		"https://gen0sec.example.com/?debug=1": false,
	} {
		if err := checkEndpoint(endpoint); (err == nil) != ok {
			t.Errorf("checkEndpoint(%q) = %v, want ok=%v", endpoint, err, ok)
		}
	}
}

// A self-hosted install behind a private CA: untrusted by default, trusted
// once its CA is passed as ca_certificate.
func TestCACertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer srv.Close()
	caPEM := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: srv.Certificate().Raw}))

	plain, err := newHTTPClient("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plain.Get(srv.URL); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Fatalf("without ca_certificate: err = %v, want a certificate error", err)
	}

	withCA, err := newHTTPClient(caPEM)
	if err != nil {
		t.Fatal(err)
	}
	res, err := withCA.Get(srv.URL)
	if err != nil {
		t.Fatalf("with ca_certificate: %v", err)
	}
	res.Body.Close()

	if _, err := newHTTPClient("/etc/ssl/ca.pem"); err == nil || !strings.Contains(err.Error(), "not its path") {
		t.Fatalf("a path instead of PEM: err = %v", err)
	}
}
