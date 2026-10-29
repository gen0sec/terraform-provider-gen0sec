# Custom WAF rules switched off in the dashboard.
data "gen0sec_waf_rules" "disabled" {
  workspace_id = var.workspace_id
  enabled      = false
}

output "disabled_waf_rules" {
  value = data.gen0sec_waf_rules.disabled.rules[*].name
}
