// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// Needs two agents in the workspace: edge-1 running, edge-2 not.
func TestAccAgentsDataSource(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
data "gen0sec_agents" "all" {
  workspace_id = %[1]q
}

data "gen0sec_agents" "online" {
  workspace_id = %[1]q
  online       = true
}
`, ws),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.gen0sec_agents.all", "agents.#", "2"),
				resource.TestCheckResourceAttr("data.gen0sec_agents.online", "agents.#", "1"),
				resource.TestCheckResourceAttr("data.gen0sec_agents.online", "ids.0", "edge-1"),
				resource.TestCheckResourceAttr("data.gen0sec_agents.online", "agents.0.hostname", "edge-1.example"),
				resource.TestCheckResourceAttr("data.gen0sec_agents.online", "agents.0.ip_addresses.0", "203.0.113.10"),
			),
		}},
	})
}
