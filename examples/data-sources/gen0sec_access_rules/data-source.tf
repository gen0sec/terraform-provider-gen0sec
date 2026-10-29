# Blocking rules tagged "scanners", whoever made them.
data "gen0sec_access_rules" "scanners" {
  workspace_id = var.workspace_id
  action       = "block"
  tags         = ["scanners"]
}

resource "gen0sec_access_rule_list" "scanners" {
  workspace_id = var.workspace_id
  name         = "Scanners"
  rule_ids     = data.gen0sec_access_rules.scanners.ids
}
