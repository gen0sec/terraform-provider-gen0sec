# Every managed WAF rule on.
data "gen0sec_managed_waf_rules" "all" {
  workspace_id = var.workspace_id
}

resource "gen0sec_managed_waf_rule" "all" {
  for_each        = toset(data.gen0sec_managed_waf_rules.all.ids)
  workspace_id    = var.workspace_id
  managed_rule_id = each.value
}
