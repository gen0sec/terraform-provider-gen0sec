// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func rulesetConfig(ws, name string, rules ...string) string {
	return fmt.Sprintf(`
resource "gen0sec_firewall_ruleset" "test" {
  workspace_id = %q
  name         = %q
  rules        = [%s]
}
`, ws, name, strings.Join(rules, ",\n"))
}

func fwMember(priority int, action, ports string) string {
	return fmt.Sprintf(`{
    direction = "ingress", ip_version = 4, protocol = "tcp",
    source = "198.51.100.0/24", destination_ports = %q, action = %q, priority = %d
  }`, ports, action, priority)
}

// rulesNamed lists the firewall rules with name in the workspace.
func rulesNamed(t *testing.T, key, ws, name string) []map[string]any {
	t.Helper()
	q := url.Values{"name": {name}, "page_size": {"100"}}
	res, err := apiClient(key).Do(context.Background(), http.MethodGet,
		"/management/v1/workspaces/"+ws+"/firewall-rules?"+q.Encode(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	items, _ := res.Body["items"].([]any)
	for _, it := range items {
		if obj, ok := it.(map[string]any); ok && obj["name"] == name {
			out = append(out, obj)
		}
	}
	return out
}

func TestAccFirewallRuleset(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	const res = "gen0sec_firewall_ruleset.test"
	name := fmt.Sprintf("tf-acc ruleset %d", time.Now().UnixNano())
	var allowID string
	count := func(want int) resource.TestCheckFunc {
		return func(*terraform.State) error {
			if got := len(rulesNamed(t, key, ws, name)); got != want {
				return fmt.Errorf("%d rules named %q in the workspace, want %d", got, name, want)
			}
			return nil
		}
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy: func(*terraform.State) error {
			if n := len(rulesNamed(t, key, ws, name)); n != 0 {
				return fmt.Errorf("%d rules named %q left after destroy", n, name)
			}
			return nil
		},
		Steps: []resource.TestStep{
			{
				Config: rulesetConfig(ws, name, fwMember(20, "allow", "22"), fwMember(21, "allow", "443"), fwMember(29, "drop", "1-65535")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(res, "id", ws+"/"+name),
					resource.TestCheckResourceAttr(res, "rules.#", "3"),
					resource.TestCheckResourceAttr(res, "rules.0.name", name),
					resource.TestCheckResourceAttr(res, "rules.2.action", "drop"),
					resource.TestCheckResourceAttr(res, "rules.0.version", "1"),
					resource.TestCheckResourceAttrWith(res, "rules.0.id", func(v string) error { allowID = v; return nil }),
					count(3),
				),
			},
			{
				ResourceName:      res,
				ImportState:       true,
				ImportStateId:     ws + "/" + name,
				ImportStateVerify: true,
			},
			// One rule changed, one removed: one change, and the unchanged
			// first rule keeps its id and version.
			{
				Config: rulesetConfig(ws, name, fwMember(20, "allow", "22"), fwMember(29, "drop", "1-65535")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(res, "rules.#", "2"),
					resource.TestCheckResourceAttrWith(res, "rules.0.id", sameAs(&allowID)),
					resource.TestCheckResourceAttr(res, "rules.0.version", "1"),
					resource.TestCheckResourceAttr(res, "rules.1.action", "drop"),
					count(2),
				),
			},
			// A rule added with the ruleset's name outside Terraform is planned
			// away: the ruleset owns its name.
			{
				PreConfig: func() {
					mustDo(t, key, http.MethodPost, "/management/v1/workspaces/"+ws+"/firewall-rules", map[string]any{
						"name": name, "direction": "ingress", "ip_version": 4, "protocol": "tcp",
						"source": "198.51.100.0/24", "destination_ports": "8080", "action": "allow", "priority": 22,
					})
				},
				Config:             rulesetConfig(ws, name, fwMember(20, "allow", "22"), fwMember(29, "drop", "1-65535")),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			{
				Config: rulesetConfig(ws, name, fwMember(20, "allow", "22"), fwMember(29, "drop", "1-65535")),
				Check:  count(2),
			},
		},
	})
}

// A rule the API refuses fails the whole ruleset: nothing is written.
func TestAccFirewallRulesetAllOrNothing(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	name := fmt.Sprintf("tf-acc ruleset bad %d", time.Now().UnixNano())
	bad := strings.Replace(fwMember(29, "drop", "1-65535"), `"198.51.100.0/24"`, `"198.51.100.7/24"`, 1)
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy: func(*terraform.State) error {
			if n := len(rulesNamed(t, key, ws, name)); n != 0 {
				return fmt.Errorf("%d rules were written although the ruleset failed", n)
			}
			return nil
		},
		Steps: []resource.TestStep{{
			Config:      rulesetConfig(ws, name, fwMember(20, "allow", "22"), bad),
			ExpectError: regexp.MustCompile(`operations\[1\]`),
		}},
	})
}

// Rules that already exist with the name are not adopted by a create.
func TestAccFirewallRulesetRefusesExistingRules(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	name := fmt.Sprintf("tf-acc ruleset taken %d", time.Now().UnixNano())
	mustDo(t, key, http.MethodPost, "/management/v1/workspaces/"+ws+"/firewall-rules", map[string]any{
		"name": name, "direction": "ingress", "ip_version": 4, "protocol": "tcp",
		"source": "198.51.100.0/24", "destination_ports": "22", "action": "allow",
	})
	t.Cleanup(func() {
		for _, r := range rulesNamed(t, key, ws, name) {
			_, _ = apiClient(key).Do(context.Background(), http.MethodDelete,
				"/management/v1/workspaces/"+ws+"/firewall-rules/"+r["id"].(string), nil, nil)
		}
	})
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config:      rulesetConfig(ws, name, fwMember(20, "allow", "22")),
			ExpectError: regexp.MustCompile(`terraform import`),
		}},
	})
}
