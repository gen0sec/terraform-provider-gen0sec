// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"net/http"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// managedSmartFirewallRuleName is the name of the first managed smart
// firewall rule in the catalogue. An installation may ship that catalogue
// empty, and then the test is skipped.
func managedSmartFirewallRuleName(t *testing.T, key, ws string) string {
	t.Helper()
	res, err := apiClient(key).Do(context.Background(), http.MethodGet,
		"/management/v1/workspaces/"+ws+"/managed-smart-firewall-rules?page_size=1", nil, nil)
	if err != nil {
		t.Fatalf("listing the managed smart firewall rules: %v", err)
	}
	items, _ := res.Body["items"].([]any)
	if len(items) == 0 {
		t.Skip("the managed smart firewall rule catalogue is empty")
	}
	first, _ := items[0].(map[string]any)
	name, _ := first["name"].(string)
	if name == "" {
		t.Fatalf("a managed smart firewall rule without a name: %v", first)
	}
	return name
}

func TestAccManagedSmartFirewallRule(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	env(t, "TF_ACC") // before asking the API for the catalogue
	ruleName := managedSmartFirewallRuleName(t, key, ws)
	const name = "gen0sec_managed_smart_firewall_rule.test"
	var path string
	config := func(enabled bool, extra string) string {
		return fmt.Sprintf(`
data "gen0sec_managed_smart_firewall_rules" "test" {
  workspace_id = %[1]q
  name         = %[2]q
}

resource "gen0sec_managed_smart_firewall_rule" "test" {
  workspace_id    = %[1]q
  managed_rule_id = data.gen0sec_managed_smart_firewall_rules.test.ids[0]
  enabled         = %[3]t
}
%[4]s`, ws, ruleName, enabled, extra)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		// Destroyed, the workspace has no setting for the rule: it is off
		// again, as by default.
		CheckDestroy: goneAfterDestroy(key, &path),
		Steps: []resource.TestStep{
			{
				Config: config(true, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.gen0sec_managed_smart_firewall_rules.test", "rules.#", "1"),
					resource.TestCheckResourceAttrPair(name, "id", "data.gen0sec_managed_smart_firewall_rules.test", "ids.0"),
					resource.TestCheckResourceAttrPair(name, "managed_rule_id", "data.gen0sec_managed_smart_firewall_rules.test", "rules.0.managed_rule_id"),
					resource.TestCheckResourceAttr(name, "enabled", "true"),
					resource.TestCheckResourceAttr(name, "name", ruleName),
					resource.TestCheckResourceAttrSet(name, "action"),
					resource.TestCheckResourceAttrSet(name, "expression"),
					func(s *terraform.State) (err error) {
						path, err = itemPath("managed-smart-firewall-rules")(s, name)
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
			// Switched off, it is listed with the rules that are off.
			{
				Config: config(false, fmt.Sprintf(`
data "gen0sec_managed_smart_firewall_rules" "off" {
  workspace_id = %q
  enabled      = false
  depends_on   = [gen0sec_managed_smart_firewall_rule.test]
}
`, ws)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "enabled", "false"),
					resource.TestCheckTypeSetElemAttrPair("data.gen0sec_managed_smart_firewall_rules.off", "ids.*", name, "id"),
				),
			},
			// Switched on in the dashboard: planned and put back.
			{
				PreConfig: func() {
					mustDo(t, key, http.MethodPut, path, map[string]any{"managed_rule_id": pathID(path), "enabled": true})
				},
				Config:             config(false, ""),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: config(false, ""),
				Check:  resource.TestCheckResourceAttr(name, "enabled", "false"),
			},
		},
	})
}
