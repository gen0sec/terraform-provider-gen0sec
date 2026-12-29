// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// ruleCount checks the data source's entry for the rule named name: it applies
// to no agent and carries tag.
func ruleCount(address, name, tag string) resource.TestCheckFunc {
	return func(s *terraform.State) error {
		rs, ok := s.RootModule().Resources[address]
		if !ok {
			return fmt.Errorf("%s not in state", address)
		}
		attrs := rs.Primary.Attributes
		n, err := strconv.Atoi(attrs["counts.#"])
		if err != nil {
			return fmt.Errorf("counts.#: %w", err)
		}
		for i := 0; i < n; i++ {
			p := fmt.Sprintf("counts.%d.", i)
			if attrs[p+"name"] != name {
				continue
			}
			if got := attrs[p+"applies_to_agents"]; got != "0" {
				return fmt.Errorf("%s applies_to_agents = %s, want 0", name, got)
			}
			tags, _ := strconv.Atoi(attrs[p+"tags.#"])
			for j := 0; j < tags; j++ {
				if attrs[fmt.Sprintf("%stags.%d", p, j)] == tag {
					return nil
				}
			}
			return fmt.Errorf("%s does not carry tag %s", name, tag)
		}
		return fmt.Errorf("no entry named %s among %d", name, n)
	}
}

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
				ruleCount("data.gen0sec_rule_agent_counts.access", "192.0.2.88", tag),
			),
		}},
	})
}
