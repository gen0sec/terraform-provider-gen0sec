// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func smartFirewallConfig(ws, action, extra string) string {
	return fmt.Sprintf(`
resource "gen0sec_smart_firewall_rule" "ssh" {
  workspace_id = %q
  name         = "tf-acc ssh"
  expression   = "tcp.dst_port == 22"
  action       = %q
  %s
}
`, ws, action, extra)
}

func TestAccSmartFirewallRule(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	const name = "gen0sec_smart_firewall_rule.ssh"
	tag := fmt.Sprintf("tf-acc-sfw-%d", time.Now().UnixNano())
	var firstID, path string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             goneAfterDestroy(key, &path),
		Steps: []resource.TestStep{
			{
				Config: smartFirewallConfig(ws, "block", fmt.Sprintf("tags = [%q]", tag)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "enabled", "true"),
					resource.TestCheckResourceAttrSet(name, "order"),
					resource.TestCheckTypeSetElemAttr(name, "tags.*", tag),
					resource.TestCheckResourceAttrWith(name, "id", func(v string) error { firstID = v; return nil }),
					func(s *terraform.State) (err error) {
						path, err = itemPath("smart-firewall-rules")(s, name)
						return err
					},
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
				Config: smartFirewallConfig(ws, "log", `enabled = false`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "action", "log"),
					resource.TestCheckResourceAttr(name, "enabled", "false"),
					resource.TestCheckNoResourceAttr(name, "tags.#"),
					resource.TestCheckResourceAttrWith(name, "id", sameAs(&firstID)),
				),
			},
			// Drift from the dashboard is planned and put back.
			{
				PreConfig: func() {
					mustDo(t, key, http.MethodPut, path, map[string]any{
						"name": "tf-acc ssh", "expression": "tcp.dst_port == 22", "action": "block",
					})
				},
				Config:             smartFirewallConfig(ws, "log", `enabled = false`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: smartFirewallConfig(ws, "log", `enabled = false`),
				Check:  resource.TestCheckResourceAttr(name, "action", "log"),
			},
		},
	})
}

func TestAccSmartFirewallRuleInvalidExpression(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "gen0sec_smart_firewall_rule" "bad" {
  workspace_id = %q
  name         = "tf-acc bad"
  expression   = "invalid =="
  action       = "block"
}
`, ws),
			ExpectError: regexp.MustCompile(`(?s)expression.*expected a field name`),
		}},
	})
}

func TestAccSmartFirewallRulesDataSource(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	tag := fmt.Sprintf("tf-acc-sfwds-%d", time.Now().UnixNano())
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "gen0sec_smart_firewall_rule" "a" {
  workspace_id = %[1]q
  name         = "tf-acc a"
  expression   = "tcp.dst_port == 22"
  action       = "block"
  tags         = [%[2]q]
}

resource "gen0sec_smart_firewall_rule" "b" {
  workspace_id = %[1]q
  name         = "tf-acc b"
  expression   = "tcp.dst_port == 23"
  action       = "log"
  tags         = [%[2]q]
}

data "gen0sec_smart_firewall_rules" "logged" {
  workspace_id = %[1]q
  action       = "log"
  tags         = [%[2]q]
  depends_on   = [gen0sec_smart_firewall_rule.a, gen0sec_smart_firewall_rule.b]
}
`, ws, tag),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.gen0sec_smart_firewall_rules.logged", "rules.#", "1"),
				resource.TestCheckResourceAttrPair("data.gen0sec_smart_firewall_rules.logged", "ids.0", "gen0sec_smart_firewall_rule.b", "id"),
			),
		}},
	})
}
