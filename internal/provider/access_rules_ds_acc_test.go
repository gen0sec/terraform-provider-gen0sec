// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

func TestAccAccessRulesDataSource(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	// A tag of this run's own, so other rules in the workspace never match.
	tag := fmt.Sprintf("tf-acc-ds-%d", time.Now().UnixNano())
	config := fmt.Sprintf(`
resource "gen0sec_access_rule" "scanner" {
  workspace_id = %[1]q
  type         = "ipv4"
  value        = "192.0.2.0/24"
  action       = "block"
  tags         = [%[2]q, "edge"]
}

resource "gen0sec_access_rule" "office" {
  workspace_id = %[1]q
  type         = "ipv4"
  value        = "198.51.100.0/24"
  action       = "allow"
  tags         = [%[2]q]
}

resource "gen0sec_access_rule" "kp" {
  workspace_id = %[1]q
  type         = "country"
  value        = "KP"
  action       = "block"
  tags         = [%[2]q]
}

data "gen0sec_access_rules" "tagged" {
  workspace_id = %[1]q
  tags         = [%[2]q]
  depends_on   = [gen0sec_access_rule.scanner, gen0sec_access_rule.office, gen0sec_access_rule.kp]
}

data "gen0sec_access_rules" "tagged_blocks" {
  workspace_id = %[1]q
  action       = "block"
  tags         = [%[2]q]
  depends_on   = [gen0sec_access_rule.scanner, gen0sec_access_rule.office, gen0sec_access_rule.kp]
}

data "gen0sec_access_rules" "both_tags_ipv4" {
  workspace_id = %[1]q
  type         = "ipv4"
  tags         = [%[2]q, "edge"]
  depends_on   = [gen0sec_access_rule.scanner, gen0sec_access_rule.office, gen0sec_access_rule.kp]
}

data "gen0sec_access_rules" "kp" {
  workspace_id = %[1]q
  value        = "KP"
  depends_on   = [gen0sec_access_rule.kp]
}

# The point of the data source: build a list from whatever matches.
resource "gen0sec_access_rule_list" "blocks" {
  workspace_id = %[1]q
  name         = %[2]q
  rule_ids     = data.gen0sec_access_rules.tagged_blocks.ids
}
`, ws, tag)

	const ds = "data.gen0sec_access_rules."
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: config,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr(ds+"tagged", "rules.#", "3"),
				resource.TestCheckResourceAttr(ds+"tagged", "ids.#", "3"),

				resource.TestCheckResourceAttr(ds+"tagged_blocks", "rules.#", "2"),
				resource.TestCheckTypeSetElemAttrPair(ds+"tagged_blocks", "ids.*", "gen0sec_access_rule.scanner", "id"),
				resource.TestCheckTypeSetElemAttrPair(ds+"tagged_blocks", "ids.*", "gen0sec_access_rule.kp", "id"),

				// Every one of the tags; and the full rule comes back.
				resource.TestCheckResourceAttr(ds+"both_tags_ipv4", "rules.#", "1"),
				resource.TestCheckResourceAttrPair(ds+"both_tags_ipv4", "rules.0.id", "gen0sec_access_rule.scanner", "id"),
				resource.TestCheckResourceAttr(ds+"both_tags_ipv4", "rules.0.value", "192.0.2.0/24"),
				resource.TestCheckResourceAttr(ds+"both_tags_ipv4", "rules.0.status", "active"),
				resource.TestCheckTypeSetElemAttr(ds+"both_tags_ipv4", "rules.0.tags.*", "edge"),
				resource.TestCheckTypeSetElemAttr(ds+"both_tags_ipv4", "rules.0.tags.*", tag),

				resource.TestCheckResourceAttr(ds+"kp", "rules.0.type", "country"),

				resource.TestCheckResourceAttr("gen0sec_access_rule_list.blocks", "rule_ids.#", "2"),
			),
		}},
	})
}

// Its own test case: the harness destroys with the last configuration, which
// must therefore be valid.
func TestAccAccessRulesDataSourceBadFilter(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
data "gen0sec_access_rules" "bad" {
  workspace_id = %q
  type         = "ipv5"
}`, ws),
			ExpectError: regexp.MustCompile(`must be one of`),
		}},
	})
}

// More rules than one API page (100): the data source reads every page.
func TestAccAccessRulesDataSourcePaging(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	tag := fmt.Sprintf("tf-acc-paging-%d", time.Now().UnixNano())
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "gen0sec_access_rule" "many" {
  count        = 105
  workspace_id = %[1]q
  type         = "ipv4"
  value        = "10.%[3]s.${floor(count.index / 256)}.${count.index %% 256}"
  action       = "block"
  tags         = [%[2]q]
}

data "gen0sec_access_rules" "many" {
  workspace_id = %[1]q
  tags         = [%[2]q]
  depends_on   = [gen0sec_access_rule.many]
}
`, ws, tag, "77"),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.gen0sec_access_rules.many", "rules.#", "105"),
				resource.TestCheckResourceAttr("data.gen0sec_access_rules.many", "ids.#", "105"),
			),
		}},
	})
}
