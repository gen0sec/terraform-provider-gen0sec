// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"

	"github.com/gen0sec/terraform-provider-gen0sec/internal/crud"
)

const wafExpression = `http.request.path contains "/wp-admin"`

func wafConfig(ws, action, extra string) string {
	return fmt.Sprintf(`
resource "gen0sec_waf_rule" "test" {
  workspace_id = %q
  name         = "tf-acc wp-admin"
  expression   = %q
  action       = %q
  %s
}
`, ws, wafExpression, action, extra)
}

func itemPath(kind string) func(s *terraform.State, name string) (string, error) {
	return func(s *terraform.State, name string) (string, error) {
		rs, ok := s.RootModule().Resources[name]
		if !ok {
			return "", fmt.Errorf("%s not in state", name)
		}
		return fmt.Sprintf("/management/v1/workspaces/%s/%s/%s", rs.Primary.Attributes["workspace_id"], kind, rs.Primary.ID), nil
	}
}

func goneAfterDestroy(key string, path *string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		if *path == "" {
			return nil
		}
		_, err := apiClient(key).Do(context.Background(), http.MethodGet, *path, nil, nil)
		if !crud.IsNotFound(err) {
			return fmt.Errorf("%s still exists after destroy (err=%v)", *path, err)
		}
		return nil
	}
}

func TestAccWafRule(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	const name = "gen0sec_waf_rule.test"
	tag := fmt.Sprintf("tf-acc-waf-%d", time.Now().UnixNano())
	var firstID, path string

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             goneAfterDestroy(key, &path),
		Steps: []resource.TestStep{
			// Defaults: enabled, and the server picks the order.
			{
				Config: wafConfig(ws, "block", ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "enabled", "true"),
					resource.TestCheckResourceAttrSet(name, "order"),
					resource.TestCheckNoResourceAttr(name, "description"),
					resource.TestCheckResourceAttr(name, "version", "1"),
					resource.TestCheckResourceAttrWith(name, "id", func(v string) error { firstID = v; return nil }),
					func(s *terraform.State) (err error) { path, err = itemPath("waf-rules")(s, name); return err },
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
			// Update in place: disable, pin the order, tag it.
			{
				Config: wafConfig(ws, "allow", fmt.Sprintf(`
  description = "admin paths"
  enabled     = false
  order       = 7
  tags        = [%q]`, tag)),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "action", "allow"),
					resource.TestCheckResourceAttr(name, "enabled", "false"),
					resource.TestCheckResourceAttr(name, "order", "7"),
					resource.TestCheckTypeSetElemAttr(name, "tags.*", tag),
					resource.TestCheckResourceAttrWith(name, "id", sameAs(&firstID)),
				),
			},
			// Drift: switched back on in the dashboard. The plan shows it...
			{
				PreConfig: func() {
					mustDo(t, key, http.MethodPut, path, map[string]any{
						"name": "tf-acc wp-admin", "expression": wafExpression, "action": "allow",
						"description": "admin paths", "order": 7, "tags": []string{tag},
					})
				},
				Config: wafConfig(ws, "allow", fmt.Sprintf(`
  description = "admin paths"
  enabled     = false
  order       = 7
  tags        = [%q]`, tag)),
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
			},
			// ...and the apply puts it back.
			{
				Config: wafConfig(ws, "allow", fmt.Sprintf(`
  description = "admin paths"
  enabled     = false
  order       = 7
  tags        = [%q]`, tag)),
				Check: resource.TestCheckResourceAttr(name, "enabled", "false"),
			},
		},
	})
}

// An expression the API's validator rejects fails the plan's apply with the
// parser's message, and creates nothing.
func TestAccWafRuleInvalidExpression(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "gen0sec_waf_rule" "bad" {
  workspace_id = %q
  name         = "tf-acc bad"
  expression   = "invalid =="
  action       = "block"
}
`, ws),
			ExpectError: regexp.MustCompile(`(?s)expression.*expected a field name`),
		}},
	})
}

func TestAccWafRateLimitRule(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	const name = "gen0sec_waf_rate_limit_rule.login"
	var path string
	config := func(requests int) string {
		return fmt.Sprintf(`
resource "gen0sec_waf_rate_limit_rule" "login" {
  workspace_id = %q
  name         = "tf-acc login"
  expression   = "http.request.path eq \"/login\""
  action       = "block"
  requests     = %d
  period       = 60
  duration     = 600
}
`, ws, requests)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             goneAfterDestroy(key, &path),
		Steps: []resource.TestStep{
			{
				Config: config(5),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr(name, "requests", "5"),
					resource.TestCheckResourceAttr(name, "period", "60"),
					resource.TestCheckResourceAttr(name, "duration", "600"),
					resource.TestCheckResourceAttr(name, "enabled", "true"),
					func(s *terraform.State) (err error) {
						path, err = itemPath("waf-rate-limit-rules")(s, name)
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
			{
				Config: config(20),
				Check:  resource.TestCheckResourceAttr(name, "requests", "20"),
			},
		},
	})
}

func TestAccWafRulesDataSource(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	tag := fmt.Sprintf("tf-acc-wafds-%d", time.Now().UnixNano())
	config := fmt.Sprintf(`
resource "gen0sec_waf_rule" "on" {
  workspace_id = %[1]q
  name         = "tf-acc on"
  expression   = %[3]q
  action       = "block"
  tags         = [%[2]q]
}

resource "gen0sec_waf_rule" "off" {
  workspace_id = %[1]q
  name         = "tf-acc off"
  expression   = %[3]q
  action       = "block"
  enabled      = false
  tags         = [%[2]q]
}

data "gen0sec_waf_rules" "tagged" {
  workspace_id = %[1]q
  tags         = [%[2]q]
  depends_on   = [gen0sec_waf_rule.on, gen0sec_waf_rule.off]
}

data "gen0sec_waf_rules" "disabled" {
  workspace_id = %[1]q
  tags         = [%[2]q]
  enabled      = false
  depends_on   = [gen0sec_waf_rule.on, gen0sec_waf_rule.off]
}
`, ws, tag, wafExpression)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: config,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.gen0sec_waf_rules.tagged", "rules.#", "2"),
				resource.TestCheckResourceAttr("data.gen0sec_waf_rules.disabled", "rules.#", "1"),
				resource.TestCheckResourceAttrPair("data.gen0sec_waf_rules.disabled", "ids.0", "gen0sec_waf_rule.off", "id"),
				resource.TestCheckResourceAttr("data.gen0sec_waf_rules.disabled", "rules.0.name", "tf-acc off"),
			),
		}},
	})
}

func TestAccWafRateLimitRulesDataSource(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	tag := fmt.Sprintf("tf-acc-wafrlds-%d", time.Now().UnixNano())
	config := fmt.Sprintf(`
resource "gen0sec_waf_rate_limit_rule" "on" {
  workspace_id = %[1]q
  name         = "tf-acc rl on"
  expression   = %[3]q
  action       = "block"
  requests     = 5
  period       = 60
  duration     = 600
  tags         = [%[2]q]
}

resource "gen0sec_waf_rate_limit_rule" "off" {
  workspace_id = %[1]q
  name         = "tf-acc rl off"
  expression   = %[3]q
  action       = "block"
  requests     = 10
  period       = 60
  duration     = 600
  enabled      = false
  tags         = [%[2]q]
}

data "gen0sec_waf_rate_limit_rules" "tagged" {
  workspace_id = %[1]q
  tags         = [%[2]q]
  depends_on   = [gen0sec_waf_rate_limit_rule.on, gen0sec_waf_rate_limit_rule.off]
}

data "gen0sec_waf_rate_limit_rules" "disabled" {
  workspace_id = %[1]q
  tags         = [%[2]q]
  enabled      = false
  depends_on   = [gen0sec_waf_rate_limit_rule.on, gen0sec_waf_rate_limit_rule.off]
}

data "gen0sec_waf_rate_limit_rules" "by_name" {
  workspace_id = %[1]q
  tags         = [%[2]q]
  name         = "tf-acc rl on"
  depends_on   = [gen0sec_waf_rate_limit_rule.on, gen0sec_waf_rate_limit_rule.off]
}
`, ws, tag, wafExpression)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: config,
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("data.gen0sec_waf_rate_limit_rules.tagged", "rules.#", "2"),
				resource.TestCheckResourceAttr("data.gen0sec_waf_rate_limit_rules.disabled", "rules.#", "1"),
				resource.TestCheckResourceAttrPair("data.gen0sec_waf_rate_limit_rules.disabled", "ids.0", "gen0sec_waf_rate_limit_rule.off", "id"),
				resource.TestCheckResourceAttr("data.gen0sec_waf_rate_limit_rules.disabled", "rules.0.requests", "10"),
				resource.TestCheckResourceAttr("data.gen0sec_waf_rate_limit_rules.by_name", "rules.#", "1"),
				resource.TestCheckResourceAttrPair("data.gen0sec_waf_rate_limit_rules.by_name", "ids.0", "gen0sec_waf_rate_limit_rule.on", "id"),
			),
		}},
	})
}
