// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"testing"
	"time"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

func TestAccTag(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	name := fmt.Sprintf("tf-acc-tag-%d", time.Now().UnixNano())
	var path string
	// The rule refers to the tag, so a rename reaches it in the same apply.
	config := func(tagName, color string) string {
		return fmt.Sprintf(`
resource "gen0sec_tag" "edge" {
  workspace_id = %[1]q
  name         = %[2]q
  description  = "edge nodes"
  %[3]s
}

resource "gen0sec_access_rule" "tagged" {
  workspace_id = %[1]q
  type         = "ipv4"
  value        = "192.0.2.77"
  action       = "block"
  tags         = [gen0sec_tag.edge.name]
}

data "gen0sec_tags" "edge" {
  workspace_id = %[1]q
  name         = gen0sec_tag.edge.name
}
`, ws, tagName, color)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             goneAfterDestroy(key, &path),
		Steps: []resource.TestStep{
			{
				Config: config(name, ""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("gen0sec_tag.edge", "color"),
					resource.TestCheckResourceAttr("gen0sec_tag.edge", "slug", name),
					resource.TestCheckTypeSetElemAttr("gen0sec_access_rule.tagged", "tags.*", name),
					resource.TestCheckResourceAttr("data.gen0sec_tags.edge", "tags.#", "1"),
					func(s *terraform.State) (err error) { path, err = itemPath("tags")(s, "gen0sec_tag.edge"); return err },
				),
			},
			{
				ResourceName:      "gen0sec_tag.edge",
				ImportState:       true,
				ImportStateVerify: true,
				ImportStateIdFunc: func(s *terraform.State) (string, error) {
					return ws + "/" + s.RootModule().Resources["gen0sec_tag.edge"].Primary.ID, nil
				},
			},
			{
				Config: config(name+"-renamed", `color = "#112233"`),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("gen0sec_tag.edge", "color", "#112233"),
					resource.TestCheckTypeSetElemAttr("gen0sec_access_rule.tagged", "tags.*", name+"-renamed"),
				),
			},
		},
	})
}

func TestAccTagSegment(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	name := fmt.Sprintf("tf-acc-seg-%d", time.Now().UnixNano())
	var path string
	config := func(segment string) string {
		return fmt.Sprintf(`
resource "gen0sec_tag" "seg" {
  workspace_id = %[1]q
  name         = %[2]q
  %[3]s
}

data "gen0sec_tags" "seg" {
  workspace_id = %[1]q
  name         = gen0sec_tag.seg.name
}
`, ws, name, segment)
	}

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             goneAfterDestroy(key, &path),
		Steps: []resource.TestStep{
			{
				Config: config("segment = true"),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("gen0sec_tag.seg", "segment", "true"),
					resource.TestCheckResourceAttr("data.gen0sec_tags.seg", "tags.0.segment", "true"),
					func(s *terraform.State) (err error) { path, err = itemPath("tags")(s, "gen0sec_tag.seg"); return err },
				),
			},
			{
				// Left out, an existing tag keeps its setting; the plan after the
				// apply must be empty.
				Config: config(""),
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttr("gen0sec_tag.seg", "segment", "true"),
					resource.TestCheckResourceAttr("data.gen0sec_tags.seg", "tags.0.segment", "true"),
				),
			},
			{
				Config: config("segment = false"),
				Check:  resource.TestCheckResourceAttr("gen0sec_tag.seg", "segment", "false"),
			},
		},
	})
}

// Left out on create, a tag is not a segment.
func TestAccTagSegmentOmitted(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	key := env(t, "GEN0SEC_API_KEY")
	name := fmt.Sprintf("tf-acc-seg-%d", time.Now().UnixNano())
	var path string
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		CheckDestroy:             goneAfterDestroy(key, &path),
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
resource "gen0sec_tag" "seg" {
  workspace_id = %[1]q
  name         = %[2]q
}
`, ws, name),
			Check: resource.ComposeAggregateTestCheckFunc(
				resource.TestCheckResourceAttr("gen0sec_tag.seg", "segment", "false"),
				func(s *terraform.State) (err error) { path, err = itemPath("tags")(s, "gen0sec_tag.seg"); return err },
			),
		}},
	})
}
