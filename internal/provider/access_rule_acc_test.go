// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/providerserver"
	"github.com/hashicorp/terraform-plugin-go/tfprotov6"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/gen0sec/terraform-provider-gen0sec/internal/crud"
)

// Acceptance tests run real applies (Terraform or OpenTofu) against a running
// management API. They need:
//
//	TF_ACC=1
//	TF_ACC_TERRAFORM_PATH=/path/to/terraform-or-tofu   (optional)
//	GEN0SEC_API_KEY
//	GEN0SEC_ENDPOINT, GEN0SEC_CA_CERTIFICATE   (optional, as for the provider)
//	GEN0SEC_TEST_WORKSPACE_ID        the API key's workspace
//	GEN0SEC_TEST_STAGING_WORKSPACE_ID
//	                                 a workspace the key is NOT bound to

var factories = map[string]func() (tfprotov6.ProviderServer, error){
	"gen0sec": providerserver.NewProtocol6WithError(New("test")()),
}

func env(t *testing.T, name string) string {
	t.Helper()
	v := os.Getenv(name)
	if v == "" {
		t.Skipf("%s is not set", name)
	}
	return v
}

// apiClient reaches the API the way the provider does: GEN0SEC_ENDPOINT or
// the hosted service, trusting GEN0SEC_CA_CERTIFICATE.
func apiClient(key string) *crud.Client {
	endpoint := os.Getenv(envEndpoint)
	if endpoint == "" {
		endpoint = defaultEndpoint
	}
	httpClient, err := newHTTPClient(os.Getenv(envCACertificate))
	if err != nil {
		panic(envCACertificate + ": " + err.Error())
	}
	return &crud.Client{Endpoint: endpoint, APIKey: key, UserAgent: "acceptance-test", HTTP: httpClient}
}

func ruleConfig(ws, value, action, extra string) string {
	return fmt.Sprintf(`
resource "gen0sec_access_rule" "test" {
  workspace_id = %q
  type         = "ipv4"
  value        = %q
  action       = %q
  %s
}
`, ws, value, action, extra)
}

func rulePath(s *terraform.State, name string) (string, error) {
	rs, ok := s.RootModule().Resources[name]
	if !ok {
		return "", fmt.Errorf("%s not in state", name)
	}
	return fmt.Sprintf("/management/v1/workspaces/%s/access-rules/%s", rs.Primary.Attributes["workspace_id"], rs.Primary.ID), nil
}

func TestAccAccessRule(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	otherWS := env(t, "GEN0SEC_TEST_STAGING_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	const name = "gen0sec_access_rule.test"
	var firstID, path string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy: func(s *terraform.State) error {
			if path == "" {
				return nil
			}
			_, err := apiClient(key).Do(context.Background(), http.MethodGet, path, nil, nil)
			if !crud.IsNotFound(err) {
				return fmt.Errorf("rule still exists after destroy (err=%v)", err)
			}
			return nil
		},
		Steps: []resource.TestStep{
			// Create. The framework also asserts the follow-up plan is empty,
			// which is the round-trip fidelity check: every field reads back
			// exactly as written.
			{
				Config: ruleConfig(ws, "203.0.113.0/24", "block", `description = "scanner range"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "workspace_id", ws),
					resource.TestCheckResourceAttr(name, "description", "scanner range"),
					resource.TestCheckResourceAttr(name, "status", "active"),
					resource.TestCheckResourceAttr(name, "version", "1"),
					resource.TestCheckResourceAttrWith(name, "id", func(v string) error { firstID = v; return nil }),
					func(s *terraform.State) (err error) { path, err = rulePath(s, name); return err },
				),
			},
			// Import with <workspace_id>/<id>, and every attribute matches.
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return ws + "/" + s.RootModule().Resources[name].Primary.ID, nil
				},
			},
			// Update in place; removing an optional attribute unsets it.
			{
				Config: ruleConfig(ws, "203.0.113.0/24", "allow", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "action", "allow"),
					resource.TestCheckNoResourceAttr(name, "description"),
					resource.TestCheckResourceAttr(name, "version", "2"),
					resource.TestCheckResourceAttrWith(name, "id", sameAs(&firstID)),
				),
			},
			// Drift: changed in the dashboard. The plan shows it...
			{
				PreConfig: func() {
					mustDo(t, key, http.MethodPut, path, map[string]any{"type": "ipv4", "value": "203.0.113.0/24", "action": "block"})
				},
				Config:             ruleConfig(ws, "203.0.113.0/24", "allow", ""),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			// ...and the next apply puts it back, in place.
			{
				Config: ruleConfig(ws, "203.0.113.0/24", "allow", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "action", "allow"),
					resource.TestCheckResourceAttr(name, "version", "4"),
					resource.TestCheckResourceAttrWith(name, "id", sameAs(&firstID)),
				),
			},
			// Deleted in the dashboard: the next apply recreates it.
			{
				PreConfig: func() { mustDo(t, key, http.MethodDelete, path, nil) },
				Config:    ruleConfig(ws, "203.0.113.0/24", "allow", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "version", "1"),
					resource.TestCheckResourceAttrWith(name, "id", func(v string) error {
						if v == firstID {
							return fmt.Errorf("expected a new rule, got the deleted one")
						}
						return nil
					}),
					func(s *terraform.State) (err error) { path, err = rulePath(s, name); return err },
				),
			},
			// Non-canonical input fails at plan/apply with the canonical form.
			{
				Config:      ruleConfig(ws, "203.0.113.7/24", "allow", ""),
				ExpectError: regexp.MustCompile(`use "203\.0\.113\.0/24"`),
			},
			// A workspace the key is not bound to is refused.
			{
				Config:      ruleConfig(otherWS, "203.0.113.0/24", "allow", ""),
				ExpectError: regexp.MustCompile(`scope_mismatch`),
			},
		},
	})
}

// Aliased providers are covered by scripts/e2e.sh rather than here: the test
// harness serves every alias from one in-process provider instance, so the
// last configured alias's API key wins. Real Terraform / OpenTofu runs one
// plugin process per alias, which is what the script exercises.

func sameAs(want *string) func(string) error {
	return func(got string) error {
		if got != *want {
			return fmt.Errorf("id changed from %s to %s: the update replaced the resource", *want, got)
		}
		return nil
	}
}

func mustDo(t *testing.T, key, method, path string, body any) {
	t.Helper()
	if _, err := apiClient(key).Do(context.Background(), method, path, body, nil); err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
}
