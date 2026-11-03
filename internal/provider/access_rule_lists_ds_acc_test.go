// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccAccessRuleListsDataSource(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	run := fmt.Sprintf("tf-acc-lists-%d", time.Now().UnixNano())
	config := fmt.Sprintf(`
resource "gen0sec_access_rule" "a" {
  workspace_id = %[1]q
  type         = "ipv4"
  value        = "192.0.2.0/24"
  action       = "block"
}

resource "gen0sec_access_rule" "b" {
  workspace_id = %[1]q
  type         = "ipv4"
  value        = "198.51.100.0/24"
  action       = "block"
}

resource "gen0sec_access_rule_list" "edge" {
  workspace_id = %[1]q
  name         = "%[2]s-edge"
  feed_format  = "cisco"
  rule_ids     = [gen0sec_access_rule.a.id, gen0sec_access_rule.b.id]
}

resource "gen0sec_access_rule_list" "fw" {
  workspace_id = %[1]q
  name         = "%[2]s-fw"
  rule_ids     = [gen0sec_access_rule.a.id]
}

# By name, e.g. to reference a list someone made in the dashboard.
data "gen0sec_access_rule_lists" "by_name" {
  workspace_id = %[1]q
  name         = "%[2]s-edge"
  depends_on   = [gen0sec_access_rule_list.edge, gen0sec_access_rule_list.fw]
}

# Every list a rule is in.
data "gen0sec_access_rule_lists" "with_a" {
  workspace_id = %[1]q
  rule_ids     = [gen0sec_access_rule.a.id]
  depends_on   = [gen0sec_access_rule_list.edge, gen0sec_access_rule_list.fw]
}

data "gen0sec_access_rule_lists" "with_both" {
  workspace_id = %[1]q
  rule_ids     = [gen0sec_access_rule.a.id, gen0sec_access_rule.b.id]
  depends_on   = [gen0sec_access_rule_list.edge, gen0sec_access_rule_list.fw]
}

data "gen0sec_access_rule_lists" "cisco" {
  workspace_id = %[1]q
  feed_format  = "cisco"
  slug         = gen0sec_access_rule_list.edge.slug
}
`, ws, run)

	const ds = "data.gen0sec_access_rule_lists."
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: config,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(ds+"by_name", "lists.#", "1"),
				resource.TestCheckResourceAttrPair(ds+"by_name", "lists.0.id", "gen0sec_access_rule_list.edge", "id"),
				resource.TestCheckResourceAttr(ds+"by_name", "lists.0.slug", run+"-edge"),
				resource.TestCheckResourceAttr(ds+"by_name", "lists.0.feed_format", "cisco"),
				resource.TestCheckResourceAttr(ds+"by_name", "lists.0.rule_ids.#", "2"),
				resource.TestCheckTypeSetElemAttrPair(ds+"by_name", "lists.0.rule_ids.*", "gen0sec_access_rule.b", "id"),

				resource.TestCheckResourceAttr(ds+"with_a", "ids.#", "2"),
				resource.TestCheckResourceAttr(ds+"with_both", "ids.#", "1"),
				resource.TestCheckResourceAttrPair(ds+"with_both", "ids.0", "gen0sec_access_rule_list.edge", "id"),

				resource.TestCheckResourceAttr(ds+"cisco", "lists.#", "1"),
			),
		}},
	})
}
