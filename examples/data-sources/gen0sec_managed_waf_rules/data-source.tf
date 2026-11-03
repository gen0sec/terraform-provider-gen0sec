# Managed WAF rules still off in the workspace.
data "gen0sec_managed_waf_rules" "off" {
  workspace_id = var.workspace_id
  enabled      = false
}

output "managed_waf_rules_off" {
  value = data.gen0sec_managed_waf_rules.off.rules[*].name
}
