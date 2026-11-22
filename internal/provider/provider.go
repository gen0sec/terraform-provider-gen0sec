// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

// Package provider is the gen0sec Terraform / OpenTofu provider. The
// provider holds only the connection: the organization comes from the API
// key, and every workspace-level resource names its workspace_id.
package provider

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/provider"
	"github.com/hashicorp/terraform-plugin-framework/provider/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/gen0sec/terraform-provider-gen0sec/internal/crud"
)

// defaultEndpoint is Gen0Sec's hosted service.
const defaultEndpoint = "https://api.gen0sec.com"

const (
	envEndpoint      = "GEN0SEC_ENDPOINT"
	envAPIKey        = "GEN0SEC_API_KEY"
	envCACertificate = "GEN0SEC_CA_CERTIFICATE"
)

type gen0secProvider struct {
	version string
}

type providerModel struct {
	Endpoint      types.String `tfsdk:"endpoint"`
	APIKey        types.String `tfsdk:"api_key"`
	CACertificate types.String `tfsdk:"ca_certificate"`
}

// New returns the provider factory for providerserver.
func New(version string) func() provider.Provider {
	return func() provider.Provider { return &gen0secProvider{version: version} }
}

func (p *gen0secProvider) Metadata(_ context.Context, _ provider.MetadataRequest, resp *provider.MetadataResponse) {
	resp.TypeName = "gen0sec"
	resp.Version = p.version
}

func (p *gen0secProvider) Schema(_ context.Context, _ provider.SchemaRequest, resp *provider.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Manage Gen0Sec resources. The organization is the API key's; resources name their workspace.",
		Attributes: map[string]schema.Attribute{
			"endpoint": schema.StringAttribute{
				Optional:    true,
				Description: "Base URL of the Gen0Sec API. Defaults to " + defaultEndpoint + "; for a self-hosted install, its API host (the one agents use), e.g. https://gen0sec.example.com. https only: plain http is taken for localhost alone. Can also be set with " + envEndpoint + ".",
			},
			"api_key": schema.StringAttribute{
				Optional:    true,
				Sensitive:   true,
				Description: "API key. Can also be set with " + envAPIKey + ".",
			},
			"ca_certificate": schema.StringAttribute{
				Optional:    true,
				Description: "PEM-encoded CA certificate(s) to trust for endpoint, in addition to the system roots. For self-hosted installs behind a private CA, e.g. file(\"ca.pem\"). Can also be set with " + envCACertificate + ".",
			},
		},
	}
}

func (p *gen0secProvider) Configure(ctx context.Context, req provider.ConfigureRequest, resp *provider.ConfigureResponse) {
	var cfg providerModel
	if resp.Diagnostics.Append(req.Config.Get(ctx, &cfg)...); resp.Diagnostics.HasError() {
		return
	}
	// A value not known until apply (from a resource not created yet) must
	// not fall back to the environment or the hosted service.
	for _, a := range []struct {
		name, env string
		value     types.String
	}{
		{"endpoint", envEndpoint, cfg.Endpoint},
		{"api_key", envAPIKey, cfg.APIKey},
		{"ca_certificate", envCACertificate, cfg.CACertificate},
	} {
		if a.value.IsUnknown() {
			resp.Diagnostics.AddAttributeError(path.Root(a.name), "Unknown "+a.name,
				a.name+" depends on a value that is not known yet, so the provider cannot connect. "+
					"Apply what it depends on first (-target), set it to a known value, or use "+a.env+" instead.")
		}
	}
	if resp.Diagnostics.HasError() {
		return
	}
	endpoint := valueOrEnv(cfg.Endpoint, envEndpoint)
	if endpoint == "" {
		endpoint = defaultEndpoint
	}
	apiKey := valueOrEnv(cfg.APIKey, envAPIKey)
	if err := checkEndpoint(endpoint); err != nil {
		resp.Diagnostics.AddError("Invalid endpoint", err.Error())
	}
	httpClient, err := newHTTPClient(valueOrEnv(cfg.CACertificate, envCACertificate))
	if err != nil {
		resp.Diagnostics.AddError("Invalid ca_certificate", err.Error())
	}
	if apiKey == "" {
		resp.Diagnostics.AddError("Missing API key", "Set api_key in the provider block or "+envAPIKey+".")
	}
	if resp.Diagnostics.HasError() {
		return
	}
	client := &crud.Client{
		Endpoint:  endpoint,
		APIKey:    apiKey,
		UserAgent: "terraform-provider-gen0sec/" + p.version,
		HTTP:      httpClient,
	}
	resp.ResourceData = client
	resp.DataSourceData = client
}

func (p *gen0secProvider) Resources(context.Context) []func() resource.Resource {
	return append(generatedResources(), rulesetResources()...)
}

func (p *gen0secProvider) DataSources(context.Context) []func() datasource.DataSource {
	return generatedDataSources()
}

func valueOrEnv(v types.String, env string) string {
	if !v.IsNull() && !v.IsUnknown() && v.ValueString() != "" {
		return v.ValueString()
	}
	return os.Getenv(env)
}

// checkEndpoint catches the common mistakes (no scheme, a typo'd scheme) with
// a clear message instead of a transport error on the first request. Plain
// http would send the API key unencrypted, so it is taken for this machine
// only (a local install, or a tunnel).
func checkEndpoint(endpoint string) error {
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("%q is not an http(s) URL; use the full URL, e.g. https://gen0sec.example.com", endpoint)
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return fmt.Errorf("%q: the endpoint must not have a query or fragment", endpoint)
	}
	if u.Scheme == "http" && !loopback(u.Hostname()) {
		return fmt.Errorf("%q: plain http would send the API key unencrypted; use https (http is taken only for localhost)", endpoint)
	}
	return nil
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// sameOrigin refuses a redirect to another scheme or host: following one
// would send the API key in clear (to http), or the request where the
// endpoint does not point.
func sameOrigin(req *http.Request, via []*http.Request) error {
	first := via[0].URL
	if req.URL.Scheme != first.Scheme || req.URL.Host != first.Host {
		return fmt.Errorf("the API redirected to %s://%s; set endpoint to the URL it should be reached at", req.URL.Scheme, req.URL.Host)
	}
	if len(via) >= 10 {
		return fmt.Errorf("stopped after 10 redirects")
	}
	return nil
}

// newHTTPClient trusts the system roots plus caPEM, if given. Proxies come
// from HTTPS_PROXY / NO_PROXY as usual.
func newHTTPClient(caPEM string) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if strings.TrimSpace(caPEM) != "" {
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(caPEM)) {
			return nil, fmt.Errorf("no PEM certificate found; pass the certificate's content (e.g. file(\"ca.pem\")), not its path")
		}
		transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return &http.Client{Timeout: 60 * time.Second, Transport: transport, CheckRedirect: sameOrigin}, nil
}
