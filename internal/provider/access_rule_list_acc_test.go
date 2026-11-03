// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func listConfig(ws, list string) string {
	return fmt.Sprintf(`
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
  %[2]s
}
`, ws, list)
}

func TestAccAccessRuleList(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	const name = "gen0sec_access_rule_list.edge"
	var firstID, path, ruleA, ruleB string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Name only: the slug comes from the name, feed settings default.
			{
				Config: listConfig(ws, `
  name     = "Edge blocklist"
  rule_ids = [gen0sec_access_rule.a.id, gen0sec_access_rule.b.id]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "slug", "edge-blocklist"),
					resource.TestCheckResourceAttr(name, "feed_format", "plain"),
					resource.TestCheckResourceAttr(name, "feed_family", "both"),
					resource.TestCheckResourceAttr(name, "feed_action", "block"),
					resource.TestCheckResourceAttr(name, "rule_ids.#", "2"),
					resource.TestCheckTypeSetElemAttrPair(name, "rule_ids.*", "gen0sec_access_rule.a", "id"),
					resource.TestCheckTypeSetElemAttrPair(name, "rule_ids.*", "gen0sec_access_rule.b", "id"),
					resource.TestCheckResourceAttrWith(name, "id", func(v string) error { firstID = v; return nil }),
					resource.TestCheckResourceAttrWith("gen0sec_access_rule.a", "id", func(v string) error { ruleA = v; return nil }),
					resource.TestCheckResourceAttrWith("gen0sec_access_rule.b", "id", func(v string) error { ruleB = v; return nil }),
					func(s *terraform.State) error {
						path = fmt.Sprintf("/management/v1/workspaces/%s/access-rule-lists/%s", ws, s.RootModule().Resources[name].Primary.ID)
						return nil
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
			// Renamed: the slug (left out) is kept, so the feed URL does not
			// move. In place.
			{
				Config: listConfig(ws, `
  name        = "Edge"
  description = "edge firewalls"
  feed_format = "cisco"
  rule_ids    = [gen0sec_access_rule.a.id, gen0sec_access_rule.b.id]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "slug", "edge-blocklist"),
					resource.TestCheckResourceAttr(name, "feed_format", "cisco"),
					resource.TestCheckResourceAttrWith(name, "id", sameAs(&firstID)),
				),
			},
			// An explicit slug, and a member removed.
			{
				Config: listConfig(ws, `
  name     = "Edge"
  slug     = "edge"
  rule_ids = [gen0sec_access_rule.a.id]`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "slug", "edge"),
					resource.TestCheckResourceAttr(name, "rule_ids.#", "1"),
					resource.TestCheckNoResourceAttr(name, "description"),
					resource.TestCheckResourceAttr(name, "feed_format", "plain"),
				),
			},
			// Added to the list in the dashboard: the plan shows it...
			{
				PreConfig: func() {
					mustDo(t, key, http.MethodPut, path, map[string]any{
						"name": "Edge", "slug": "edge", "rule_ids": []string{ruleA, ruleB},
					})
				},
				Config: listConfig(ws, `
  name     = "Edge"
  slug     = "edge"
  rule_ids = [gen0sec_access_rule.a.id]`),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			// ...and the apply takes it out again.
			{
				Config: listConfig(ws, `
  name     = "Edge"
  slug     = "edge"
  rule_ids = [gen0sec_access_rule.a.id]`),
				Check: resource.TestCheckResourceAttr(name, "rule_ids.#", "1"),
			},
			// A bad slug or an unknown rule is refused by the API, naming it.
			{
				Config: listConfig(ws, `
  name = "Edge"
  slug = "Edge_List"`),
				ExpectError: regexp.MustCompile(`(?s)slug.*must match`),
			},
			{
				Config: listConfig(ws, `
  name     = "Edge"
  rule_ids = ["00000000-0000-4000-8000-000000000000"]`),
				ExpectError: regexp.MustCompile(`no such access rule`),
			},
		},
	})
}

func memberConfig(ws string, names ...string) string {
	cfg, ids := "", ""
	for _, name := range names {
		cfg += fmt.Sprintf(`
resource "gen0sec_access_rule" %[2]q {
  workspace_id = %[1]q
  type         = "ipv4"
  value        = "198.18.0.1%[3]s"
  action       = "block"
}
`, ws, name, strings.TrimPrefix(name, "m"))
		ids += fmt.Sprintf("gen0sec_access_rule.%s.id, ", name)
	}
	return cfg + fmt.Sprintf(`
resource "gen0sec_access_rule_list" "members" {
  workspace_id = %q
  name         = "Members"
  rule_ids     = [%s]
}
`, ws, ids)
}

// Removing a member rule from the configuration destroys it before the list
// is updated; the update goes through in the same apply.
func TestAccAccessRuleListMemberDestroyed(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	const name = "gen0sec_access_rule_list.members"
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: memberConfig(ws, "m1", "m2", "m3"),
				Check:  resource.TestCheckResourceAttr(name, "rule_ids.#", "3"),
			},
			{
				Config: memberConfig(ws, "m1", "m3"),
				Check:  resource.TestCheckResourceAttr(name, "rule_ids.#", "2"),
			},
		},
	})
}
