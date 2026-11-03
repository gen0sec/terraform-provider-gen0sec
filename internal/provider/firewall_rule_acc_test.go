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

func firewallConfig(ws, body string) string {
	return fmt.Sprintf(`
resource "gen0sec_firewall_rule" "ssh" {
  workspace_id = %q
  name         = "tf-acc ssh"
  direction    = "ingress"
  ip_version   = 4
  %s
}
`, ws, body)
}

func TestAccFirewallRule(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	const name = "gen0sec_firewall_rule.ssh"
	tag := fmt.Sprintf("tf-acc-fw-%d", time.Now().UnixNano())
	var firstID, path string
	updated := `
  protocol          = "tcp"
  source            = "203.0.113.0/24"
  destination_ports = "22"
  tcp_flags         = "syn,ack/ack"
  action            = "reject"
  enabled           = false
  priority          = 3`

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             goneAfterDestroy(key, &path),
		Steps: []resource.TestStep{
			{
				Config: firewallConfig(ws, fmt.Sprintf(`action = "drop"
  conn_state = "new"
  tags       = [%q]`, tag)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "protocol", "any"),
					resource.TestCheckResourceAttr(name, "conn_state", "new"),
					resource.TestCheckResourceAttr(name, "enabled", "true"),
					resource.TestCheckResourceAttrSet(name, "priority"),
					resource.TestCheckNoResourceAttr(name, "source"),
					resource.TestCheckResourceAttrWith(name, "id", func(v string) error { firstID = v; return nil }),
					func(s *terraform.State) (err error) { path, err = itemPath("firewall-rules")(s, name); return err },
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
				Config: firewallConfig(ws, updated),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "source", "203.0.113.0/24"),
					resource.TestCheckResourceAttr(name, "destination_ports", "22"),
					resource.TestCheckResourceAttr(name, "tcp_flags", "syn,ack/ack"),
					resource.TestCheckResourceAttr(name, "priority", "3"),
					resource.TestCheckNoResourceAttr(name, "conn_state"),
					resource.TestCheckNoResourceAttr(name, "tags.#"),
					resource.TestCheckResourceAttrWith(name, "id", sameAs(&firstID)),
				),
			},
			// Drift: widened in the dashboard, planned and put back.
			{
				PreConfig: func() {
					mustDo(t, key, http.MethodPut, path, map[string]any{
						"name": "tf-acc ssh", "direction": "ingress", "ip_version": 4, "protocol": "tcp",
						"source": "203.0.0.0/16", "destination_ports": "22", "action": "reject", "enabled": false, "priority": 3,
					})
				},
				Config:             firewallConfig(ws, updated),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: firewallConfig(ws, updated),
				Check:  resource.TestCheckResourceAttr(name, "source", "203.0.113.0/24"),
			},
		},
	})
}

// Values the API would store differently are rejected with the canonical
// form, rather than read back as permanent drift.
func TestAccFirewallRuleCanonicalForm(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config:      firewallConfig(ws, `action = "drop"`+"\n  source = \"203.0.113.7/24\""),
				ExpectError: regexp.MustCompile(`use "203.0.113.0/24"`),
			},
			{
				Config:      firewallConfig(ws, `action = "drop"`+"\n  source = \"203.0.113.0/24\"\n  protocol = \"tcp\"\n  tcp_flags = \"SYN & ACK\""),
				ExpectError: regexp.MustCompile(`use "syn & ack"`),
			},
		},
	})
}

func TestAccFirewallRulesDataSource(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	tag := fmt.Sprintf("tf-acc-fwds-%d", time.Now().UnixNano())
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "gen0sec_firewall_rule" "in" {
  workspace_id = %[1]q
  name         = "tf-acc in"
  direction    = "ingress"
  ip_version   = 4
  protocol     = "udp"
  destination  = "198.51.100.0/24"
  action       = "drop"
  tags         = [%[2]q]
}

resource "gen0sec_firewall_rule" "out" {
  workspace_id = %[1]q
  name         = "tf-acc out"
  direction    = "egress"
  ip_version   = 6
  destination  = "2001:db8::/32"
  action       = "reject"
  tags         = [%[2]q]
}

data "gen0sec_firewall_rules" "egress" {
  workspace_id = %[1]q
  direction    = "egress"
  tags         = [%[2]q]
  depends_on   = [gen0sec_firewall_rule.in, gen0sec_firewall_rule.out]
}
`, ws, tag),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.gen0sec_firewall_rules.egress", "rules.#", "1"),
				resource.TestCheckResourceAttrPair("data.gen0sec_firewall_rules.egress", "ids.0", "gen0sec_firewall_rule.out", "id"),
				resource.TestCheckResourceAttr("data.gen0sec_firewall_rules.egress", "rules.0.ip_version", "6"),
			),
		}},
	})
}
