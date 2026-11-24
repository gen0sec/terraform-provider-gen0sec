// Copyright Gen0Sec 2026
// SPDX-License-Identifier: MPL-2.0

package provider

import (
	"fmt"
	"testing"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
)

// The workspace may have no open detection, so the list may be empty: this
// only shows that the data source reads and decodes, a smoke test.
func TestAccLateralDetectionsDataSource(t *testing.T) {
	ws := env(t, "GEN0SEC_TEST_WORKSPACE_ID")
	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: factories,
		Steps: []resource.TestStep{{
			Config: fmt.Sprintf(`
data "gen0sec_lateral_detections" "open" {
  workspace_id = %[1]q
  status       = "open"
}
`, ws),
			Check: resource.TestCheckResourceAttrSet("data.gen0sec_lateral_detections.open", "detections.#"),
		}},
	})
}
