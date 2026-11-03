# Every managed smart firewall rule that blocks, on.
data "gen0sec_managed_smart_firewall_rules" "block" {
  workspace_id = var.workspace_id
  action       = "block"
}

resource "gen0sec_managed_smart_firewall_rule" "block" {
  for_each        = toset(data.gen0sec_managed_smart_firewall_rules.block.ids)
  workspace_id    = var.workspace_id
  managed_rule_id = each.value
}
