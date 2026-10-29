// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"net/http"
	"os"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// These need the catalogues to hold an IDS threat class "recon", fleet-ban
// sources "waf" and "geoip", and a managed WAF rule named
// GEN0SEC_TEST_MANAGED_WAF_RULE (default "WP-01 Login").

func managedWafRuleName() string {
	if v := os.Getenv("GEN0SEC_TEST_MANAGED_WAF_RULE"); v != "" {
		return v
	}
	return "WP-01 Login"
}

func TestAccManagedWafRule(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	const name = "gen0sec_managed_waf_rule.wp"
	var path string
	config := func(enabled bool) string {
		return fmt.Sprintf(`
data "gen0sec_managed_waf_rules" "wp" {
  workspace_id = %[1]q
  name         = %[3]q
}

resource "gen0sec_managed_waf_rule" "wp" {
  workspace_id    = %[1]q
  managed_rule_id = data.gen0sec_managed_waf_rules.wp.ids[0]
  enabled         = %[2]t
}
`, ws, enabled, managedWafRuleName())
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             goneAfterDestroy(key, &path),
		Steps: []resource.TestStep{
			{
				Config: config(true),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.gen0sec_managed_waf_rules.wp", "rules.#", "1"),
					resource.TestCheckResourceAttrPair(name, "id", "data.gen0sec_managed_waf_rules.wp", "ids.0"),
					resource.TestCheckResourceAttr(name, "enabled", "true"),
					resource.TestCheckResourceAttr(name, "name", managedWafRuleName()),
					resource.TestCheckResourceAttrSet(name, "action"),
					func(s *terraform.State) (err error) { path, err = itemPath("managed-waf-rules")(s, name); return err },
				),
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return ws + "/" + s.RootModule().Resources[name].Primary.ID, nil
				},
			},
			{
				Config: config(false),
				Check:  resource.TestCheckResourceAttr(name, "enabled", "false"),
			},
			// Switched on in the dashboard: planned and put back.
			{
				PreConfig: func() {
					mustDo(t, key, http.MethodPut, path, map[string]any{"managed_rule_id": pathID(path), "enabled": true})
				},
				Config:             config(false),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: config(false),
				Check:  resource.TestCheckResourceAttr(name, "enabled", "false"),
			},
		},
	})
}

func pathID(path string) string { return path[len(path)-36:] }

func TestAccManagedIdsRule(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	const name = "gen0sec_managed_ids_rule.recon"
	var path string
	config := func(settings string) string {
		return fmt.Sprintf(`
data "gen0sec_managed_ids_rules" "recon" {
  workspace_id = %[1]q
  threat_class = "recon"
}

resource "gen0sec_managed_ids_rule" "recon" {
  workspace_id    = %[1]q
  managed_rule_id = data.gen0sec_managed_ids_rules.recon.ids[0]
  %[2]s
}
`, ws, settings)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             goneAfterDestroy(key, &path),
		Steps: []resource.TestStep{
			// No override: the class's default tier applies.
			{
				Config: config(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr(name, "tier_override"),
					resource.TestCheckResourceAttrPair(name, "tier", name, "default_tier"),
					resource.TestCheckResourceAttr(name, "threat_class", "recon"),
					func(s *terraform.State) (err error) { path, err = itemPath("managed-ids-rules")(s, name); return err },
				),
			},
			{
				Config: config(`tier_override = "block"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "tier_override", "block"),
					resource.TestCheckResourceAttr(name, "tier", "block"),
				),
			},
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return ws + "/" + s.RootModule().Resources[name].Primary.ID, nil
				},
			},
			// Switching the class off keeps the override.
			{
				Config: config(`tier_override = "block"
  enabled       = false`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "enabled", "false"),
					resource.TestCheckResourceAttr(name, "tier_override", "block"),
					resource.TestCheckResourceAttr(name, "tier", "block"),
				),
			},
			// Removing the override puts the default tier back.
			{
				Config: config(`enabled = false`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckNoResourceAttr(name, "tier_override"),
					resource.TestCheckResourceAttrPair(name, "tier", name, "default_tier"),
				),
			},
		},
	})
}

func TestAccManagedFleetBanSourceAndPolicy(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	const source = "gen0sec_managed_fleet_ban_source.waf"
	var path, sourcePath string
	config := fmt.Sprintf(`
data "gen0sec_managed_fleet_ban_sources" "waf" {
  workspace_id = %[1]q
  source       = "waf"
}

# Bans from the WAF need four agents to agree in this workspace.
resource "gen0sec_managed_fleet_ban_source" "waf" {
  workspace_id        = %[1]q
  managed_source_id   = data.gen0sec_managed_fleet_ban_sources.waf.ids[0]
  min_agents_override = 4
}

# GeoIP bans, which the platform does not promote, are promoted here.
resource "gen0sec_fleet_ban_policy" "geoip" {
  workspace_id = %[1]q
  source       = "geoip"
  eligible     = true
  min_agents   = 5
}
`, ws)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		// The policy is gone, and the source has no setting of the
		// workspace's own left: the platform's applies again.
		CheckDestroy: resource.ComposeTestCheckFunc(goneAfterDestroy(key, &path), goneAfterDestroy(key, &sourcePath)),
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(source, "enabled", "true"),
					resource.TestCheckResourceAttr(source, "min_agents_override", "4"),
					// The platform's threshold, whatever this installation's is.
					resource.TestCheckResourceAttrPair(source, "min_agents", "data.gen0sec_managed_fleet_ban_sources.waf", "sources.0.min_agents"),
					resource.TestCheckResourceAttr("gen0sec_fleet_ban_policy.geoip", "min_agents", "5"),
					func(s *terraform.State) (err error) {
						path, err = itemPath("fleet-ban-policies")(s, "gen0sec_fleet_ban_policy.geoip")
						return err
					},
					func(s *terraform.State) (err error) {
						sourcePath, err = itemPath("managed-fleet-ban-sources")(s, source)
						return err
					},
				),
			},
			{
				ResourceName:      "gen0sec_fleet_ban_policy.geoip",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return ws + "/" + s.RootModule().Resources["gen0sec_fleet_ban_policy.geoip"].Primary.ID, nil
				},
			},
			{
				ResourceName:      source,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return ws + "/" + s.RootModule().Resources[source].Primary.ID, nil
				},
			},
			// gen0sec_fleet_ban_policies finds the policy by source, and
			// filters on eligible.
			{
				Config: config + fmt.Sprintf(`
data "gen0sec_fleet_ban_policies" "geoip" {
  workspace_id = %[1]q
  source       = "geoip"
  depends_on   = [gen0sec_fleet_ban_policy.geoip]
}

data "gen0sec_fleet_ban_policies" "geoip_not_eligible" {
  workspace_id = %[1]q
  source       = "geoip"
  eligible     = false
  depends_on   = [gen0sec_fleet_ban_policy.geoip]
}
`, ws),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.gen0sec_fleet_ban_policies.geoip", "policies.#", "1"),
					resource.TestCheckResourceAttrPair("data.gen0sec_fleet_ban_policies.geoip", "ids.0", "gen0sec_fleet_ban_policy.geoip", "id"),
					resource.TestCheckResourceAttr("data.gen0sec_fleet_ban_policies.geoip", "policies.0.eligible", "true"),
					resource.TestCheckResourceAttr("data.gen0sec_fleet_ban_policies.geoip", "policies.0.min_agents", "5"),
					resource.TestCheckResourceAttr("data.gen0sec_fleet_ban_policies.geoip_not_eligible", "policies.#", "0"),
				),
			},
			// A second policy for the same source names the existing one.
			{
				Config: config + fmt.Sprintf(`
resource "gen0sec_fleet_ban_policy" "geoip_again" {
  workspace_id = %q
  source       = "geoip"
  eligible     = false
}
`, ws),
				ExpectError: regexp.MustCompile(`already has a policy for geoip`),
			},
		},
	})
}
