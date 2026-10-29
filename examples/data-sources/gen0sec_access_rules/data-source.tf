# Blocking rules tagged "scanners", whoever made them.
data "gen0sec_access_rules" "scanners" {
  workspace_id = var.workspace_id
  action       = "block"
  tags         = ["scanners"]
}

output "scanner_values" {
  value = data.gen0sec_access_rules.scanners.rules[*].value
}
