// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"encoding/pem"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-go/tftypes"

	"github.com/gen0sec/terraform-provider-gen0sec/internal/crud"
)

func TestCheckEndpoint(t *testing.T) {
	for endpoint, ok := range map[string]bool{
		"https://gen0sec.example.com":          true,
		"https://gen0sec.example.com/":         true,
		"https://gen0sec.example.com/gen0sec":  true,
		"http://localhost:8080":                true,
		"http://127.0.0.1:8080":                true,
		"http://[::1]:8080":                    true,
		"http://gen0sec.example.com":           false,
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

// A redirect to another scheme or host is refused, so the API key never
// follows one to http or elsewhere; one within the endpoint is followed.
func TestRedirects(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	defer other.Close()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, other.URL+"/x", http.StatusTemporaryRedirect)
		case "/here":
			http.Redirect(w, r, "/x", http.StatusTemporaryRedirect)
		}
	}))
	defer srv.Close()
	c, err := newHTTPClient("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Get(srv.URL + "/away"); err == nil || !strings.Contains(err.Error(), "redirected to") {
		t.Fatalf("redirect to another host: err = %v", err)
	}
	res, err := c.Get(srv.URL + "/here")
	if err != nil {
		t.Fatalf("redirect within the endpoint: %v", err)
	}
	res.Body.Close()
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

// configure runs the provider's Configure with the given attribute values;
// the others are null (left out).
func configure(t *testing.T, values map[string]tftypes.Value) provider.ConfigureResponse {
	t.Helper()
	ctx := context.Background()
	p := New("test")()
	var s provider.SchemaResponse
	p.Schema(ctx, provider.SchemaRequest{}, &s)
	attrs := map[string]tftypes.Value{}
	for name := range s.Schema.Attributes {
		attrs[name] = tftypes.NewValue(tftypes.String, nil)
	}
	maps.Copy(attrs, values)
	var resp provider.ConfigureResponse
	p.Configure(ctx, provider.ConfigureRequest{
		Config: tfsdk.Config{Schema: s.Schema, Raw: tftypes.NewValue(s.Schema.Type().TerraformType(ctx), attrs)},
	}, &resp)
	return resp
}

func TestConfigure(t *testing.T) {
	t.Setenv(envEndpoint, "https://env.example.com")
	t.Setenv(envAPIKey, "env-key")
	t.Setenv(envCACertificate, "")

	resp := configure(t, map[string]tftypes.Value{"endpoint": tftypes.NewValue(tftypes.String, "https://gen0sec.example.com")})
	if resp.Diagnostics.HasError() {
		t.Fatal(resp.Diagnostics)
	}
	c, ok := resp.ResourceData.(*crud.Client)
	if !ok || c.Endpoint != "https://gen0sec.example.com" || c.APIKey != "env-key" {
		t.Errorf("client = %+v, want the configured endpoint and the key from the environment", resp.ResourceData)
	}
}

// An attribute not known yet during plan (e.g. set from a resource that is
// still to be created) is an error, rather than falling back to the
// environment or the hosted service with the environment's key.
func TestConfigureUnknown(t *testing.T) {
	t.Setenv(envEndpoint, "https://env.example.com")
	t.Setenv(envAPIKey, "env-key")
	t.Setenv(envCACertificate, "")

	for _, name := range []string{"endpoint", "api_key", "ca_certificate"} {
		t.Run(name, func(t *testing.T) {
			resp := configure(t, map[string]tftypes.Value{name: tftypes.NewValue(tftypes.String, tftypes.UnknownValue)})
			if resp.ResourceData != nil || resp.DataSourceData != nil {
				t.Errorf("configured a client: %+v", resp.ResourceData)
			}
			if len(resp.Diagnostics) != 1 {
				t.Fatalf("diagnostics = %v, want one error", resp.Diagnostics)
			}
			d, ok := resp.Diagnostics[0].(diag.DiagnosticWithPath)
			if !ok || d.Severity() != diag.SeverityError || !d.Path().Equal(path.Root(name)) {
				t.Errorf("diagnostic = %v, want an error on %s", resp.Diagnostics[0], name)
			}
		})
	}
}
