// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// A rule whose segment tag no agent carries applies to no agent; the
// workspace's agents are the denominator.
func TestAccRuleAgentCountsDataSource(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	tag := fmt.Sprintf("tf-acc-seg-%d", time.Now().UnixNano())
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "gen0sec_tag" "seg" {
  workspace_id = %[1]q
  name         = %[2]q
  segment      = true
}

resource "gen0sec_access_rule" "scoped" {
  workspace_id = %[1]q
  type         = "ipv4"
  value        = "192.0.2.88"
  action       = "block"
  tags         = [gen0sec_tag.seg.name]
}

data "gen0sec_rule_agent_counts" "access" {
  workspace_id = %[1]q
  kind         = "access_rule"
  depends_on   = [gen0sec_access_rule.scoped]
}
`, ws, tag),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("gen0sec_tag.seg", "segment", "true"),
				resource.TestCheckResourceAttrSet("data.gen0sec_rule_agent_counts.access", "counts.#"),
			),
		}},
	})
}
