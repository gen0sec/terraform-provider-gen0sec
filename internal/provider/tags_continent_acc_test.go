// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func taggedRule(ws, tags string) string {
	return fmt.Sprintf(`
resource "gen0sec_access_rule" "tagged" {
  workspace_id = %q
  type         = "ipv4"
  value        = "192.0.2.0/24"
  action       = "block"
  %s
}
`, ws, tags)
}

func hcl(names ...string) string {
	return `tags = ["` + strings.Join(names, `", "`) + `"]`
}

func TestAccAccessRuleTags(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	// A fresh name each run, so the "creates the tag" path is exercised.
	fresh := fmt.Sprintf("tf-acc-%d", time.Now().UnixNano())
	const name = "gen0sec_access_rule.tagged"
	var firstID, path string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			// Tag names; one that doesn't exist yet is created.
			{
				Config: taggedRule(ws, hcl("edge", fresh)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "tags.#", "2"),
					resource.TestCheckTypeSetElemAttr(name, "tags.*", "edge"),
					resource.TestCheckTypeSetElemAttr(name, "tags.*", fresh),
					resource.TestCheckResourceAttrWith(name, "id", func(v string) error { firstID = v; return nil }),
					func(s *terraform.State) (err error) { path, err = rulePath(s, name); return err },
				),
			},
			// Order does not matter: a set, so reordering plans nothing.
			{Config: taggedRule(ws, hcl(fresh, "edge")), PlanOnly: true},
			// Import brings the tags along.
			{
				ResourceName:      name,
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return ws + "/" + s.RootModule().Resources[name].Primary.ID, nil
				},
			},
			// Changed in place.
			{
				Config: taggedRule(ws, hcl("scanners")),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "tags.#", "1"),
					resource.TestCheckTypeSetElemAttr(name, "tags.*", "scanners"),
					resource.TestCheckResourceAttrWith(name, "id", sameAs(&firstID)),
				),
			},
			// An explicit empty set stays empty (and plans nothing after).
			{
				Config: taggedRule(ws, `tags = []`),
				Check:  resource.TestCheckResourceAttr(name, "tags.#", "0"),
			},
			// Left out: no tags.
			{
				Config: taggedRule(ws, ""),
				Check:  resource.TestCheckNoResourceAttr(name, "tags.#"),
			},
			// Tagged in the dashboard: the plan shows it...
			{
				PreConfig: func() {
					mustDo(t, key, http.MethodPut, path, map[string]any{
						"type": "ipv4", "value": "192.0.2.0/24", "action": "block", "tags": []string{"edge"},
					})
				},
				Config:             taggedRule(ws, ""),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			// ...and the apply takes it off again.
			{
				Config: taggedRule(ws, ""),
				Check: func(s *terraform.State) error {
					res, err := apiClient(key).Do(context.Background(), http.MethodGet, path, nil, nil)
					if err != nil {
						return err
					}
					if tags, ok := res.Body["tags"]; ok {
						return fmt.Errorf("tags still on the rule: %v", tags)
					}
					return nil
				},
			},
			// A name that differs from an existing tag only in case is
			// refused, naming the tag to use.
			{
				Config:      taggedRule(ws, hcl("EDGE")),
				ExpectError: regexp.MustCompile(`use "edge"`),
			},
		},
	})
}

func TestAccContinent(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	config := fmt.Sprintf(`
data "gen0sec_continent" "oceania" {
  code = "OC"
}

# count, not for_each: the test harness cannot read for_each instances.
# scripts/e2e.sh covers for_each with the real CLI (examples/two-workspaces).
resource "gen0sec_access_rule" "oceania" {
  count        = length(data.gen0sec_continent.oceania.countries)
  workspace_id = %q
  type         = "country"
  value        = data.gen0sec_continent.oceania.countries[count.index]
  action       = "block"
  description  = "Oceania"
}
`, ws)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{
			{
				Config: config,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("data.gen0sec_continent.oceania", "name", "Oceania"),
					// One country rule per country the API lists.
					func(s *terraform.State) error {
						ds := s.RootModule().Resources["data.gen0sec_continent.oceania"].Primary.Attributes
						values := map[string]string{}
						for addr, rs := range s.RootModule().Resources {
							if strings.HasPrefix(addr, "gen0sec_access_rule.oceania") {
								values[rs.Primary.Attributes["value"]] = rs.Primary.Attributes["type"]
							}
						}
						if fmt.Sprint(len(values)) != ds["countries.#"] || values["AU"] != "country" {
							return fmt.Errorf("want one country rule per listed country (%s) incl. AU, got %v", ds["countries.#"], values)
						}
						return nil
					},
				),
			},
		},
	})
}

// Its own test case: the harness destroys with the last configuration, which
// must therefore be valid.
func TestAccContinentInvalidCode(t *testing.T) {
	env(t, "GEN0SEC_ENDPOINT")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: `
data "gen0sec_continent" "nope" {
  code = "XX"
}`,
			// Validated by the API, not the provider, so an older provider
			// never refuses a value a newer API accepts.
			ExpectError: regexp.MustCompile(`validation_failed`),
		}},
	})
}
